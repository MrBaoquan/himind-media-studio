package main

import (
	"os"
	"path/filepath"
	"strconv"

	"himind-plugin/media-workbench/internal/himindjsonrpc"
)

func lockTimelineMutation(root, projectID string) (func(), error) {
	path := filepath.Join(root, metadataDir, projectDir, projectID, ".mutation.lock")
	return acquireFilePathLock(path, creativeLockTimeout)
}
func timelineStorePath(root, projectID string) string {
	return filepath.Join(root, metadataDir, projectDir, projectID, "timeline.json")
}

func timelineGetCapability(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	item, err := loadProject(root, in.ProjectID)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	path := timelineStorePath(root, item.ID)
	if _, statErr := os.Stat(path); statErr != nil {
		return map[string]any{"state": "missing", "project_id": item.ID, "timeline": nil}, nil
	}
	var doc timelineDoc
	if err := readJSON(path, &doc); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	return map[string]any{"state": "ready", "project_id": item.ID, "timeline": doc, "path": filepath.ToSlash(path)}, nil
}

func timelineSaveCapability(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	item, err := loadProject(root, in.ProjectID)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	unlock, lockErr := lockTimelineMutation(root, item.ID)
	if lockErr != nil {
		return nil, himindjsonrpc.InternalError(lockErr.Error())
	}
	defer unlock()
	if blockers := validateTimeline(in.Timeline); len(blockers) > 0 {
		return map[string]any{"state": "blocked", "ok": false, "blockers": blockers}, nil
	}
	path := timelineStorePath(root, item.ID)
	existing := timelineDoc{}
	existingErr := readJSON(path, &existing)
	if existingErr != nil && !os.IsNotExist(existingErr) {
		return nil, himindjsonrpc.InternalError(existingErr.Error())
	}
	if in.ExpectEmptyTimeline && existingErr == nil {
		return map[string]any{"state": "blocked", "ok": false, "blockers": []string{"REVISION_CONFLICT: timeline already exists"}}, nil
	}
	if in.ExpectedRevision > 0 && existing.Revision != in.ExpectedRevision {
		return map[string]any{"state": "blocked", "ok": false, "blockers": []string{"REVISION_CONFLICT: expected " + strconv.Itoa(in.ExpectedRevision) + ", current " + strconv.Itoa(existing.Revision)}}, nil
	}
	doc := in.Timeline
	doc.Media = append([]timelineMediaRef(nil), doc.Media...)
	for i := range doc.Media {
		ref := &doc.Media[i]
		for _, uri := range []*string{&ref.URI, &ref.ProxyURI} {
			if *uri == "" {
				continue
			}
			path, err := workspaceFile(root, *uri)
			if err != nil {
				return nil, himindjsonrpc.InvalidParams("timeline media " + ref.ID + ": " + err.Error())
			}
			relative, err := filepath.Rel(root, path)
			if err != nil {
				return nil, himindjsonrpc.InvalidParams(err.Error())
			}
			*uri = filepath.ToSlash(relative)
		}
	}
	if doc.Revision <= existing.Revision {
		doc.Revision = existing.Revision + 1
	}
	originalTimeline, readErr := os.ReadFile(path)
	hadTimeline := readErr == nil
	if readErr != nil && !os.IsNotExist(readErr) {
		return nil, himindjsonrpc.InternalError(readErr.Error())
	}
	logPath := timelineCommandLogPath(root, item.ID)
	originalLog, readLogErr := os.ReadFile(logPath)
	hadLog := readLogErr == nil
	if readLogErr != nil && !os.IsNotExist(readLogErr) {
		return nil, himindjsonrpc.InternalError(readLogErr.Error())
	}
	rollback := func() {
		if hadTimeline {
			_ = os.WriteFile(path, originalTimeline, 0644)
		} else {
			_ = os.Remove(path)
		}
		if hadLog {
			_ = os.WriteFile(logPath, originalLog, 0644)
		} else {
			_ = os.Remove(logPath)
		}
	}
	if err := writeJSON(path, doc); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	commands := in.Commands
	if len(commands) > 0 {
		if err := appendTimelineCommandLog(root, item.ID, commands, doc.Revision); err != nil {
			rollback()
			return nil, himindjsonrpc.InternalError("append timeline command log: " + err.Error())
		}
	}
	return map[string]any{"state": "ready", "ok": true, "revision": doc.Revision, "timeline": doc, "path": filepath.ToSlash(path), "command_count": len(commands)}, nil
}
