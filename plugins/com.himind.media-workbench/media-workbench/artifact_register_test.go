package main

import (
	"os"
	"path/filepath"
	"testing"

	"himind-plugin/media-workbench/internal/himindjsonrpc"
)

func TestArtifactRegisterCopiesIntoProjectArtifacts(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, ".himind-media", "source.png")
	if err := os.MkdirAll(filepath.Dir(source), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(source, []byte("fake-png"), 0644); err != nil {
		t.Fatal(err)
	}
	stubMediaLibraryConsume(t, source, "lib-1", "asset-1")
	result, rpcErr := handle(himindjsonrpc.Request{Method: "media.workbench.artifact.register", Params: mustJSON(t, map[string]any{
		"workspace_root": root, "project_id": "project1", "path": source, "artifact_id": "shot01-media", "type": "image/png", "title": "角色参考图", "artifact_role": "source",
		"external_asset_ref": map[string]any{"source_library_id": "lib-1", "source_asset_id": "asset-1", "source_kind": "image", "license_name": "CC BY 4.0", "redistribution_allowed": true},
	})})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	payload := result.(map[string]any)
	if payload["state"] != "registered" {
		t.Fatalf("unexpected payload: %#v", payload)
	}
	items := projectArtifacts(root, "project1")
	if len(items) != 1 || items[0].ID != "shot01-media" || items[0].Kind != "image/png" || items[0].Title != "角色参考图" || items[0].Role != "source" {
		t.Fatalf("artifact not registered: %#v", items)
	}
	ref := items[0].ExternalAssetRef
	if ref == nil || ref.SourceLibraryID != "lib-1" || ref.SourceAssetID != "asset-1" || ref.SHA256 != items[0].SHA256 || ref.MaterializedPath == "" || ref.RightsSnapshotAt == "" {
		t.Fatalf("external asset ref not persisted: %#v", ref)
	}
	again, rpcErr := handle(himindjsonrpc.Request{Method: "media.workbench.artifact.register", Params: mustJSON(t, map[string]any{
		"workspace_root": root, "project_id": "project1", "path": source, "artifact_id": "shot01-media-copy", "type": "image/png", "title": "重复素材", "artifact_role": "source",
		"external_asset_ref": map[string]any{"source_library_id": "lib-1", "source_asset_id": "asset-1", "source_kind": "image"},
	})})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	if again.(map[string]any)["deduplicated"] != true || len(projectArtifacts(root, "project1")) != 1 {
		t.Fatalf("external asset should deduplicate: %#v", again)
	}
}
