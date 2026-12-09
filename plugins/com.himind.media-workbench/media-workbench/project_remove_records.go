package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"himind-plugin/media-workbench/internal/himindjsonrpc"
)

func removeProjectRecords(id, library, root, createdAt string, links []discoveredProjectLink) (any, *himindjsonrpc.Error) {
	roots := discoverProjectRoots(library)
	local := false
	for _, candidate := range roots {
		local = local || sameProjectPath(candidate, root)
	}
	resolved, err := validateProjectLocation(root)
	if err != nil || !local || !sameProjectPath(resolved, root) {
		return nil, himindjsonrpc.InvalidParams("项目目录已变动，请刷新项目库后重试")
	}
	projectFolder := filepath.Join(root, metadataDir, projectDir, id)
	identity := filepath.Join(projectFolder, "project.json")
	if err := requireUnredirectedProjectPath(identity); err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	item, err := loadProject(root, id)
	if err != nil || (item.ID != "" && item.ID != id) || item.CreatedAt != createdAt {
		return nil, himindjsonrpc.InvalidParams("项目已变动，请刷新项目库后重试")
	}
	if err := checkProjectRemovalJobs(root, id); err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	for _, link := range links {
		roots = append(roots, link.sourceRoot())
	}
	references, uncertain := projectRemovalReferences(roots, root, id)
	// Keep the file which makes this project discoverable until all the other
	// moves succeed. If another timeline uses a file under the project record
	// directory, keep that directory in place and detach only its identity.
	var paths []string
	if !uncertain && !removalTreeReferenced(projectFolder, references) && regularRemovalTree(projectFolder) {
		identity = projectFolder
	}
	for _, link := range links {
		if link.ProjectID == id && sameProjectPath(link.sourceRoot(), root) {
			paths = append(paths, filepath.Join(projectLinksFolder(link.AlbumRoot), id+".json"))
		}
	}
	paths = append(paths, projectOwnedSidecars(root, id, references, uncertain)...)
	staging, err := stageProjectRecords(root, append(paths, identity))
	if err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	result := projectRemovalResult{Kind: removeProjectRecordsKind}
	if err := os.RemoveAll(staging); err != nil {
		result.CleanupPath = staging
	}
	return result, nil
}

// Reference paths are compared as absolute names, including links resolved by
// the operating system. Other projects may use output from a neighbor as media.
func recordRemovalReference(refs map[string]string, root, path string) {
	if path == "" {
		return
	}
	if !filepath.IsAbs(path) {
		path = filepath.Join(root, filepath.FromSlash(path))
	}
	refs[projectRootKey(path, "")] = path
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		refs[projectRootKey(resolved, "")] = resolved
	}
}

func artifactRemovalPaths(item artifact) []coverOutput {
	paths := []coverOutput{{Path: item.Path, SHA256: item.SHA256}}
	if item.Cover != nil {
		paths = append(paths, item.Cover.Outputs...)
	}
	return paths
}

func projectRemovalReferences(roots []string, targetRoot, targetID string) (map[string]string, bool) {
	refs, seen := map[string]string{}, map[string]bool{}
	uncertain := false
	for _, root := range roots {
		key := projectRootKey(root, "")
		if seen[key] {
			continue
		}
		seen[key] = true
		projects, err := os.ReadDir(filepath.Join(root, metadataDir, projectDir))
		if err != nil && !os.IsNotExist(err) {
			uncertain = true
		}
		for _, entry := range projects {
			if !entry.IsDir() || (sameProjectPath(root, targetRoot) && entry.Name() == targetID) {
				continue
			}
			var timeline timelineDoc
			err := readJSON(timelineStorePath(root, entry.Name()), &timeline)
			if err != nil && !os.IsNotExist(err) {
				uncertain = true
			}
			for _, media := range timeline.Media {
				recordRemovalReference(refs, root, media.URI)
				recordRemovalReference(refs, root, media.ProxyURI)
			}
		}
		dir := filepath.Join(root, metadataDir, artifactDir)
		indexes, err := os.ReadDir(dir)
		if err != nil && !os.IsNotExist(err) {
			uncertain = true
		}
		for _, entry := range indexes {
			if entry.IsDir() || filepath.Ext(entry.Name()) != ".json" {
				continue
			}
			var artifact artifact
			if readArtifactIndex(root, filepath.Join(dir, entry.Name()), &artifact) != nil {
				uncertain = true
				continue
			}
			if !sameProjectPath(root, targetRoot) || artifact.ProjectID != targetID {
				for _, output := range artifactRemovalPaths(artifact) {
					recordRemovalReference(refs, root, output.Path)
				}
			}
			for _, publication := range artifact.Publications {
				recordRemovalReference(refs, root, publication.PublishedPath)
				recordRemovalReference(refs, root, publication.ManifestPath)
				for _, cover := range publication.CoverOutputs {
					recordRemovalReference(refs, root, cover.Path)
				}
			}
		}
	}
	return refs, uncertain
}

func removalTreeReferenced(dir string, references map[string]string) bool {
	for _, path := range references {
		if removalPathWithin(dir, path) {
			return true
		}
	}
	return false
}

func removalPathWithin(dir, path string) bool {
	rel, err := filepath.Rel(dir, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func regularRemovalTree(dir string) bool {
	return filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !entry.IsDir() && !entry.Type().IsRegular() {
			return fmt.Errorf("special entry: %s", path)
		}
		return nil
	}) == nil
}

func projectOwnedSidecars(root, id string, references map[string]string, uncertain bool) []string {
	var paths []string
	jobs := filepath.Join(root, metadataDir, jobDir)
	for _, item := range projectJobs(root, id) {
		if !idPattern.MatchString(item.ID) {
			continue
		}
		var stored job
		if readJSON(filepath.Join(jobs, item.ID+".json"), &stored) != nil || stored.ID != item.ID || stored.ProjectID != id {
			continue
		}
		for _, suffix := range []string{".json", ".recipe.json", ".worker.json", ".creation.json", ".log", ".json.cancel", ".json.worker-lock"} {
			paths = append(paths, filepath.Join(jobs, item.ID+suffix))
		}
	}
	candidates := filepath.Join(root, metadataDir, "candidates")
	entries, _ := os.ReadDir(candidates)
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".json" {
			continue
		}
		path := filepath.Join(candidates, entry.Name())
		var item candidate
		if readJSON(path, &item) == nil && item.ProjectID == id && entry.Name() == item.ID+".json" {
			paths = append(paths, path)
		}
	}
	artifacts := filepath.Join(root, metadataDir, artifactDir)
	entries, _ = os.ReadDir(artifacts)
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".json" {
			continue
		}
		sidecar := filepath.Join(artifacts, entry.Name())
		var item artifact
		if readArtifactIndex(root, sidecar, &item) != nil || item.ProjectID != id {
			continue
		}
		paths = append(paths, sidecar)
		if uncertain || item.ExternalAssetRef != nil {
			continue
		}
		for _, output := range artifactRemovalPaths(item) {
			path, err := resolveArtifactFile(root, output.Path)
			// Generated payloads must be in a known output location and match
			// the recorded digest. User export destinations may be anywhere.
			if err != nil || references[projectRootKey(path, "")] != "" || output.SHA256 == "" || requireUnredirectedProjectPath(path) != nil {
				continue
			}
			coverDir := filepath.Join(root, metadataDir, "workbench-covers", id)
			if !sameProjectPath(path+".json", sidecar) && (item.Cover == nil || !removalPathWithin(coverDir, path)) {
				continue
			}
			if verifyArtifactDigest(path, output.SHA256) == nil {
				paths = append(paths, path)
			}
		}
	}
	return paths
}

func stageProjectRecords(root string, paths []string) (string, error) {
	staging, err := os.MkdirTemp(filepath.Join(root, metadataDir), removedProjectPrefix)
	if err != nil {
		return "", fmt.Errorf("无法创建清理目录，请检查文件夹权限后重试")
	}
	type stagedFile struct{ source, target string }
	var moved []stagedFile
	seen := map[string]bool{}
	for _, source := range paths {
		key := projectRootKey(source, "")
		if seen[key] {
			continue
		}
		seen[key] = true
		if _, err = os.Lstat(source); os.IsNotExist(err) {
			continue
		}
		if err == nil {
			err = requireUnredirectedProjectPath(source)
		}
		target := filepath.Join(staging, fmt.Sprintf("%06d-%s", len(moved), filepath.Base(source)))
		if err == nil {
			err = os.Rename(source, target)
		}
		if err != nil {
			var rollback error
			for i := len(moved) - 1; i >= 0; i-- {
				rollback = errors.Join(rollback, os.Rename(moved[i].target, moved[i].source))
			}
			if rollback != nil {
				return "", fmt.Errorf("部分文件恢复失败，请检查清理暂存目录 %s", staging)
			}
			_ = os.Remove(staging)
			return "", fmt.Errorf("无法移出工程记录，请关闭占用文件的应用后重试")
		}
		moved = append(moved, stagedFile{source, target})
	}
	return staging, nil
}
