package main

import (
	"os"
	"path/filepath"
	"testing"

	"himind-plugin/media-workbench/internal/himindjsonrpc"
)

func TestCanvasV2RestoreCreatesBackupAndNewRevision(t *testing.T) {
	root := t.TempDir()
	created, rpcErr := handle(himindjsonrpc.Request{Method: "media.workbench.creative.create", Params: mustJSON(t, map[string]any{"workspace_root": root, "title": "Canvas restore", "brief": map[string]any{"goal": "restore"}})})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	item := created.(map[string]any)["creative"].(creativePackage)
	docA := defaultCanvasV2(item)
	docA["metadata"] = map[string]any{"version": "A"}
	savedA, rpcErr := handle(himindjsonrpc.Request{Method: "media.workbench.canvas.v2.save", Params: mustJSON(t, map[string]any{"workspace_root": root, "creative_id": item.ID, "expected_updated_at": item.UpdatedAt, "document": docA})})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	afterA := savedA.(map[string]any)["creative"].(creativePackage)
	docB := defaultCanvasV2(afterA)
	docB["metadata"] = map[string]any{"version": "B"}
	savedB, rpcErr := handle(himindjsonrpc.Request{Method: "media.workbench.canvas.v2.save", Params: mustJSON(t, map[string]any{"workspace_root": root, "creative_id": item.ID, "expected_updated_at": afterA.UpdatedAt, "document": docB})})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	afterB := savedB.(map[string]any)["creative"].(creativePackage)
	restored, rpcErr := canvasV2RestoreCapability(requestInput{WorkspaceRoot: root, CreativeID: item.ID, ExpectedUpdatedAt: afterB.UpdatedAt, TargetRevision: afterA.Revision})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	payload := restored.(map[string]any)
	if payload["state"] != "restored" {
		t.Fatalf("unexpected restore state: %#v", payload)
	}
	got := asMap(payload["document"])
	if asString(asMap(got["metadata"])["version"]) != "A" {
		t.Fatalf("restored wrong document: %#v", got)
	}
	creative := payload["creative"].(creativePackage)
	if creative.Revision != afterB.Revision+1 {
		t.Fatalf("restore revision = %d", creative.Revision)
	}
	backup := filepath.Join(root, filepath.FromSlash(asString(payload["backup_path"])))
	if info, err := os.Stat(backup); err != nil || info.IsDir() {
		t.Fatalf("backup file missing: %v", err)
	}
}
