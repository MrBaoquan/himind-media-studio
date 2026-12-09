package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const renderWorkingDraft = "working_draft"

type renderCleanup struct {
	RemovedArtifacts int      `json:"removed_artifacts,omitempty"`
	RemovedBytes     int64    `json:"removed_bytes,omitempty"`
	StaleCovers      int      `json:"stale_covers,omitempty"`
	Warnings         []string `json:"warnings,omitempty"`
}

type indexedArtifact struct {
	Item    artifact
	Sidecar string
}

// A project exposes one current main render. Independent renders remain
// visible because they are explicit user choices. Older working drafts stay
// addressable only while they have an external publication, and are no longer
// projected as project versions.
func visibleTimelineRenders(root string, items []artifact) []artifact {
	var latestID string
	var latestTime time.Time
	completed := make(map[string]bool)
	for _, item := range items {
		if !item.Ready || !idPattern.MatchString(item.RenderDraftJob) {
			continue
		}
		var receipt job
		path := filepath.Join(root, metadataDir, jobDir, item.RenderDraftJob+".json")
		if readJSON(path, &receipt) != nil || receipt.ID != item.RenderDraftJob ||
			receipt.Adapter != "timeline-ffmpeg" || receipt.Status != "completed" ||
			receipt.ArtifactID != item.ID || receipt.ProjectID != item.ProjectID {
			continue
		}
		submitted, err := time.Parse(time.RFC3339Nano, receipt.CreatedAt)
		if err != nil {
			continue
		}
		completed[item.ID] = true
		if latestID == "" || submitted.After(latestTime) || (submitted.Equal(latestTime) && strings.Compare(item.ID, latestID) > 0) {
			latestID, latestTime = item.ID, submitted
		}
	}

	visible := items[:0]
	for _, item := range items {
		if item.RenderDraftJob != "" && (!completed[item.ID] || item.ID != latestID) {
			continue
		}
		visible = append(visible, item)
	}
	return visible
}

// pruneSupersededTimelineRenders removes working drafts that were replaced by
// keepArtifactID after the new artifact and job receipt were committed.
// Published artifacts are retained for delivery provenance. Approved covers
// tied only to a removed draft become stale before the video is deleted.
func pruneSupersededTimelineRenders(root, projectID, keepArtifactID string) renderCleanup {
	cleanup := renderCleanup{}
	records, err := indexedProjectArtifacts(root, projectID)
	if err != nil {
		cleanup.Warnings = append(cleanup.Warnings, "读取旧工作稿失败: "+err.Error())
		return cleanup
	}
	artifactRoot := filepath.Join(root, metadataDir, artifactDir)
	for _, record := range records {
		item := record.Item
		if item.ID == keepArtifactID || !strings.HasPrefix(item.Kind, "video/") || item.RenderDraftJob == "" || hasRetainedPublication(item) {
			continue
		}
		stale, warnings := markCoversStale(records, item.ID)
		cleanup.Warnings = append(cleanup.Warnings, warnings...)
		if len(warnings) > 0 {
			continue
		}
		resolved := item
		if err := resolveArtifactRecord(root, &resolved); err != nil {
			cleanup.Warnings = append(cleanup.Warnings, fmt.Sprintf("旧工作稿无法读取，未清理: %s", item.ID))
			continue
		}
		if !sameArtifactFile(filepath.Dir(resolved.Path), artifactRoot) {
			cleanup.Warnings = append(cleanup.Warnings, fmt.Sprintf("旧工作稿路径越界，未清理: %s", item.ID))
			continue
		}
		info, statErr := os.Stat(resolved.Path)
		if statErr != nil && !os.IsNotExist(statErr) {
			cleanup.Warnings = append(cleanup.Warnings, fmt.Sprintf("旧工作稿无法读取，未清理: %s", item.ID))
			continue
		}
		if removeErr := os.Remove(resolved.Path); removeErr != nil && !os.IsNotExist(removeErr) {
			cleanup.Warnings = append(cleanup.Warnings, fmt.Sprintf("旧工作稿文件删除失败: %s", item.ID))
			continue
		}
		if removeErr := os.Remove(record.Sidecar); removeErr != nil && !os.IsNotExist(removeErr) {
			cleanup.Warnings = append(cleanup.Warnings, fmt.Sprintf("旧工作稿索引删除失败: %s", item.ID))
		}
		cleanup.RemovedArtifacts++
		cleanup.StaleCovers += stale
		if info != nil {
			cleanup.RemovedBytes += info.Size()
		}
	}
	return cleanup
}

func indexedProjectArtifacts(root, projectID string) ([]indexedArtifact, error) {
	dir := filepath.Join(root, metadataDir, artifactDir)
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	items := make([]indexedArtifact, 0)
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".json" {
			continue
		}
		sidecar := filepath.Join(dir, entry.Name())
		var item artifact
		if readArtifactIndex(root, sidecar, &item) == nil && item.ProjectID == projectID {
			items = append(items, indexedArtifact{Item: item, Sidecar: sidecar})
		}
	}
	sort.SliceStable(items, func(i, j int) bool { return items[i].Item.CreatedAt < items[j].Item.CreatedAt })
	return items, nil
}

func markCoversStale(records []indexedArtifact, videoArtifactID string) (int, []string) {
	stale := 0
	warnings := make([]string, 0)
	for _, record := range records {
		item := record.Item
		if item.Role != "cover" || item.Cover == nil || item.Cover.State != "approved" || item.Cover.VideoArtifactID != videoArtifactID {
			continue
		}
		cover := *item.Cover
		cover.State = "stale"
		item.Cover = &cover
		if err := writeArtifactRecord(record.Sidecar, item); err != nil {
			warnings = append(warnings, fmt.Sprintf("旧封面无法标记为过期: %s", item.ID))
			continue
		}
		stale++
	}
	return stale, warnings
}

func hasRetainedPublication(item artifact) bool {
	for _, publication := range item.Publications {
		if publication.State == "published" || publication.PublishedPath != "" {
			return true
		}
	}
	return false
}
