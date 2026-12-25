package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func writeArtifactRecord(sidecar string, item artifact) error {
	indexDir := filepath.Dir(sidecar)
	root := filepath.Dir(filepath.Dir(indexDir))
	if !sameArtifactFile(indexDir, filepath.Join(root, metadataDir, artifactDir)) {
		return fmt.Errorf("artifact index must be in the project artifact directory")
	}
	if err := resolveArtifactRecord(root, &item); err != nil {
		return err
	}
	path, err := workspaceFile(root, sidecar)
	if err != nil {
		return err
	}
	relative, err := filepath.Rel(root, item.Path)
	if err != nil {
		return err
	}
	item.DisplayName, item.ResolvedNaming = "", nil
	item.Path = filepath.ToSlash(relative)
	return writeJSON(path, item)
}

func readArtifactIndex(root, sidecar string, item *artifact) error {
	path, err := workspaceFile(root, sidecar)
	if err != nil {
		return err
	}
	return readJSON(path, item)
}

func resolveArtifactRecord(root string, item *artifact) error {
	path, err := resolveArtifactFile(root, item.Path)
	if err != nil {
		return err
	}
	item.Path = path
	if item.Cover != nil {
		cover := *item.Cover
		cover.Outputs = append([]coverOutput(nil), cover.Outputs...)
		for i := range cover.Outputs {
			output := &cover.Outputs[i]
			path, err := resolveArtifactFile(root, output.Path)
			if err != nil {
				return fmt.Errorf("cover output %dx%d: %w", output.Width, output.Height, err)
			}
			relative, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}
			output.Path = filepath.ToSlash(relative)
		}
		item.Cover = &cover
	}
	return nil
}

func resolveArtifactFile(root, stored string) (string, error) {
	resolved, err := workspaceFile(root, stored)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(resolved)
	if err != nil || !info.Mode().IsRegular() {
		return "", fmt.Errorf("artifact file is missing or unavailable: %s", resolved)
	}
	return resolved, nil
}

func sameArtifactFile(left, right string) bool {
	rel, err := filepath.Rel(left, right)
	return err == nil && rel == "."
}

func verifyArtifactDigest(path, digest string) error {
	actual, err := fileSHA256Stream(path)
	if err != nil {
		return err
	}
	if !strings.EqualFold(actual, digest) {
		return fmt.Errorf("artifact digest does not match the indexed file: %s", path)
	}
	return nil
}

func findArtifactRecord(root, projectID, artifactID string) (artifact, string, error) {
	dir := filepath.Join(root, metadataDir, artifactDir)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return artifact{}, "", err
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		sidecar := filepath.Join(dir, entry.Name())
		var item artifact
		if readArtifactIndex(root, sidecar, &item) != nil || item.ID != artifactID ||
			(projectID != "" && item.ProjectID != projectID) {
			continue
		}
		if err := resolveArtifactRecord(root, &item); err != nil {
			return artifact{}, sidecar, err
		}
		return item, sidecar, nil
	}
	return artifact{}, "", os.ErrNotExist
}
