package main

import (
	"encoding/json"
	"himind-plugin/media-workbench/internal/himindjsonrpc"
	"os"
	"path/filepath"
	"time"
)

func uiDiagnosticsSave(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	if len(in.Content) > 2*1024*1024 {
		return nil, himindjsonrpc.InvalidParams("界面诊断超过大小限制")
	}
	var payload map[string]any
	if json.Unmarshal([]byte(in.Content), &payload) != nil || payload["schema"] != "himind.media.ui-diagnostics.v1" {
		return nil, himindjsonrpc.InvalidParams("界面诊断格式无效")
	}
	dir := filepath.Join(root, ".himind", "ui-diagnostics")
	if err := os.MkdirAll(dir, 0755); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	path := filepath.Join(dir, time.Now().UTC().Format("20060102T150405.000000000")+".json")
	if err := writeJSON(path, payload); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	return map[string]any{"state": "ready", "path": path}, nil
}
