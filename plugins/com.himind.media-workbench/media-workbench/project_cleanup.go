package main

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"himind-plugin/media-workbench/internal/himindjsonrpc"
)

type projectCleanupCategory struct {
	ID        string   `json:"id"`
	Label     string   `json:"label"`
	Files     int      `json:"files"`
	Bytes     int64    `json:"bytes"`
	Artifacts []string `json:"artifacts,omitempty"`
}

type projectCleanupPlan struct {
	ProjectID       string                   `json:"project_id"`
	CurrentArtifact string                   `json:"current_artifact_id,omitempty"`
	Categories      []projectCleanupCategory `json:"categories"`
	TotalFiles      int                      `json:"total_files"`
	TotalBytes      int64                    `json:"total_bytes"`
	StaleCovers     int                      `json:"stale_covers,omitempty"`
	Blockers        []string                 `json:"blockers,omitempty"`
}

func projectCleanupPlanCapability(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	if !idPattern.MatchString(in.ProjectID) {
		return nil, himindjsonrpc.InvalidParams("project_id is required")
	}
	if _, err := loadProject(root, in.ProjectID); err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	plan, err := buildProjectCleanupPlan(root, in.ProjectID)
	if err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	return plan, nil
}

func projectCleanupApplyCapability(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	if !idPattern.MatchString(in.ProjectID) {
		return nil, himindjsonrpc.InvalidParams("project_id is required")
	}
	if in.Confirmed == nil || !*in.Confirmed {
		return nil, himindjsonrpc.InvalidParams("清理前需要用户确认")
	}
	projectItem, err := loadProject(root, in.ProjectID)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	unlock, lockErr := acquireFilePathLock(filepath.Join(root, metadataDir, projectDir, in.ProjectID, ".cleanup.lock"), 5*time.Second)
	if lockErr != nil {
		return nil, himindjsonrpc.InternalError("项目正在清理，请稍后重试。")
	}
	defer unlock()

	plan, err := buildProjectCleanupPlan(root, in.ProjectID)
	if err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	if len(plan.Blockers) > 0 {
		return map[string]any{"state": "blocked", "plan": plan, "blockers": plan.Blockers}, nil
	}

	removedFiles, removedBytes := 0, int64(0)
	staleCovers := 0
	warnings := make([]string, 0)
	if plan.CurrentArtifact != "" {
		cleanup := pruneSupersededTimelineRenders(root, in.ProjectID, plan.CurrentArtifact)
		removedFiles += cleanup.RemovedArtifacts
		removedBytes += cleanup.RemovedBytes
		staleCovers += cleanup.StaleCovers
		warnings = append(warnings, cleanup.Warnings...)
	}
	cachePaths := projectCleanupCachePaths(root, projectItem, projectHasReadyVideo(root, in.ProjectID))
	for _, category := range plan.Categories {
		path, ok := cachePaths[category.ID]
		if !ok {
			continue
		}
		files, bytes, removeErr := removeCleanupDirectory(root, path)
		if removeErr != nil {
			warnings = append(warnings, fmt.Sprintf("%s清理失败: %v", category.Label, removeErr))
			continue
		}
		removedFiles += files
		removedBytes += bytes
	}
	state := "cleaned"
	if len(warnings) > 0 {
		state = "partial"
	}
	return map[string]any{
		"state": state, "project_id": in.ProjectID, "removed_files": removedFiles,
		"removed_bytes": removedBytes, "stale_covers": staleCovers, "warnings": warnings,
		"remaining_blockers": plan.Blockers,
	}, nil
}

func buildProjectCleanupPlan(root, projectID string) (projectCleanupPlan, error) {
	projectItem, err := loadProject(root, projectID)
	if err != nil {
		return projectCleanupPlan{}, err
	}
	plan := projectCleanupPlan{ProjectID: projectID, Categories: make([]projectCleanupCategory, 0)}
	for _, item := range projectJobs(root, projectID) {
		switch item.Status {
		case "completed", "failed", "cancelled":
		default:
			plan.Blockers = append(plan.Blockers, "项目还有未结束的任务，请等待任务结束后再清理。")
			break
		}
		if len(plan.Blockers) > 0 {
			break
		}
	}
	for _, item := range projectArtifacts(root, projectID) {
		if strings.HasPrefix(item.Kind, "video/") && item.RenderDraftJob != "" {
			plan.CurrentArtifact = item.ID
			break
		}
	}
	records, err := indexedProjectArtifacts(root, projectID)
	if err != nil {
		return plan, err
	}
	drafts := make([]artifact, 0)
	draftIDs := make(map[string]bool)
	if plan.CurrentArtifact != "" {
		for _, record := range records {
			item := record.Item
			if strings.HasPrefix(item.Kind, "video/") && item.RenderDraftJob != "" && item.ID != plan.CurrentArtifact && !hasRetainedPublication(item) {
				drafts = append(drafts, item)
				draftIDs[item.ID] = true
			}
		}
	}
	if len(drafts) > 0 {
		category := projectCleanupCategory{ID: "superseded_drafts", Label: "旧工作稿", Files: len(drafts)}
		for _, item := range drafts {
			category.Bytes += item.Size
			category.Artifacts = append(category.Artifacts, item.ID)
		}
		for _, record := range records {
			item := record.Item
			if item.Role == "cover" && item.Cover != nil && item.Cover.State == "approved" && draftIDs[item.Cover.VideoArtifactID] {
				plan.StaleCovers++
			}
		}
		plan.Categories = append(plan.Categories, category)
	}
	for id, path := range projectCleanupCachePaths(root, projectItem, projectHasReadyVideo(root, projectID)) {
		files, bytes, err := cleanupDirectoryUsage(path)
		if err != nil {
			return plan, err
		}
		if files == 0 && bytes == 0 {
			continue
		}
		label := map[string]string{
			"code_render_cache": "代码渲染中间帧",
			"range_previews":    "区间预览缓存",
			"timeline_frames":   "时间线缩略图缓存",
			"proxies":           "代理视频缓存",
			"cover_previews":    "封面预览缓存",
		}[id]
		plan.Categories = append(plan.Categories, projectCleanupCategory{ID: id, Label: label, Files: files, Bytes: bytes})
	}
	order := map[string]int{"superseded_drafts": 0, "code_render_cache": 1, "range_previews": 2, "timeline_frames": 3, "proxies": 4, "cover_previews": 5}
	sort.SliceStable(plan.Categories, func(i, j int) bool { return order[plan.Categories[i].ID] < order[plan.Categories[j].ID] })
	for _, category := range plan.Categories {
		plan.TotalFiles += category.Files
		plan.TotalBytes += category.Bytes
	}
	return plan, nil
}

func projectCleanupCachePaths(root string, projectItem project, hasReadyVideo bool) map[string]string {
	paths := map[string]string{
		"cover_previews": filepath.Join(root, metadataDir, "workbench-covers", projectItem.ID, "preview"),
	}
	if projectItem.IndependentWorkspace {
		paths["range_previews"] = filepath.Join(root, metadataDir, "timeline", "range-previews")
		paths["timeline_frames"] = filepath.Join(root, metadataDir, "timeline", "frames")
		paths["proxies"] = filepath.Join(root, metadataDir, "proxies")
	}
	if hasReadyVideo && strings.EqualFold(projectItem.Renderer, "browser-code") && strings.TrimSpace(projectItem.SourceDir) != "" {
		sourceRoot, err := workspaceFile(root, projectItem.SourceDir)
		if err == nil && sourceRoot != "" {
			paths["code_render_cache"] = filepath.Join(sourceRoot, "out")
		}
	}
	return paths
}

func projectHasReadyVideo(root, projectID string) bool {
	for _, item := range projectArtifacts(root, projectID) {
		if item.Ready && strings.HasPrefix(item.Kind, "video/") && item.Role != "source" {
			return true
		}
	}
	return false
}

func cleanupDirectoryUsage(path string) (int, int64, error) {
	files, bytes := 0, int64(0)
	err := filepath.WalkDir(path, func(_ string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			if os.IsNotExist(walkErr) {
				return nil
			}
			return walkErr
		}
		if entry.IsDir() {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		files++
		bytes += info.Size()
		return nil
	})
	if os.IsNotExist(err) {
		return 0, 0, nil
	}
	return files, bytes, err
}

func removeCleanupDirectory(root, path string) (int, int64, error) {
	files, bytes, err := cleanupDirectoryUsage(path)
	if err != nil {
		return 0, 0, err
	}
	if files == 0 && bytes == 0 {
		return 0, 0, nil
	}
	resolved, err := workspaceFile(root, path)
	if err != nil {
		return 0, 0, err
	}
	filePaths := make([]string, 0, files)
	dirPaths := make([]string, 0)
	err = filepath.WalkDir(resolved, func(current string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			if current != resolved {
				dirPaths = append(dirPaths, current)
			}
			return nil
		}
		filePaths = append(filePaths, current)
		return nil
	})
	if err != nil {
		return 0, 0, err
	}
	if err := removeFilesParallel(filePaths, 16); err != nil {
		return 0, 0, err
	}
	sort.Slice(dirPaths, func(i, j int) bool { return len(dirPaths[i]) > len(dirPaths[j]) })
	for _, directory := range dirPaths {
		if err := os.Remove(directory); err != nil && !os.IsNotExist(err) {
			return 0, 0, err
		}
	}
	if err := os.Remove(resolved); err != nil && !os.IsNotExist(err) {
		return 0, 0, err
	}
	return files, bytes, nil
}

func removeFilesParallel(paths []string, workers int) error {
	if len(paths) == 0 {
		return nil
	}
	if workers < 1 {
		workers = 1
	}
	work := make(chan string, len(paths))
	errs := make(chan error, 1)
	var wait sync.WaitGroup
	for range workers {
		wait.Add(1)
		go func() {
			defer wait.Done()
			for path := range work {
				if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
					select {
					case errs <- err:
					default:
					}
					return
				}
			}
		}()
	}
	for _, path := range paths {
		work <- path
	}
	close(work)
	wait.Wait()
	select {
	case err := <-errs:
		return err
	default:
		return nil
	}
}
