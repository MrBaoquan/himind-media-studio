package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"himind-plugin/media-workbench/internal/himindjsonrpc"
)

func productionRecordCapability(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	if len(in.Document) == 0 {
		return nil, himindjsonrpc.InvalidParams("document is required")
	}
	issues := validateProductionRecord(in.Document)
	if len(issues) > 0 {
		return map[string]any{"state": "blocked", "valid": false, "blockers": issues}, nil
	}
	id := strings.TrimSpace(asString(in.Document["id"]))
	if !idPattern.MatchString(id) {
		return nil, himindjsonrpc.InvalidParams("document.id is invalid")
	}
	revision := asInt(in.Document["revision"])
	dir := filepath.Join(root, metadataDir, "productions", id)
	revisionPath := filepath.Join(dir, "revisions", fmt.Sprintf("r%04d.json", revision))
	if _, statErr := os.Stat(revisionPath); statErr == nil {
		return nil, himindjsonrpc.InvalidParams("production revision already exists")
	}
	if err := writeJSON(revisionPath, in.Document); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	currentPath := filepath.Join(dir, "production.json")
	if err := writeJSON(currentPath, in.Document); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	return map[string]any{
		"state": "recorded", "valid": true, "production_id": id, "revision": revision,
		"production_path": relativeWorkspacePath(root, currentPath),
		"revision_path":   relativeWorkspacePath(root, revisionPath),
	}, nil
}

func productionGetCapability(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	id := strings.TrimSpace(in.ProductionID)
	if !idPattern.MatchString(id) {
		return nil, himindjsonrpc.InvalidParams("production_id is required")
	}
	path := filepath.Join(root, metadataDir, "productions", id, "production.json")
	var document map[string]any
	if err := readJSON(path, &document); err != nil {
		return nil, himindjsonrpc.InvalidParams("production record not found")
	}
	return map[string]any{"production": document, "production_path": relativeWorkspacePath(root, path)}, nil
}

func relativeWorkspacePath(root, path string) string {
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return filepath.ToSlash(path)
	}
	return filepath.ToSlash(rel)
}
