package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"himind-plugin/media-workbench/internal/himindjsonrpc"
)

func TestShotAttachAssetCopiesExternalFile(t *testing.T) {
	root := t.TempDir()
	item := seedShotCreative(t, root)
	if _, rpcErr := handle(himindjsonrpc.Request{Method: "media.workbench.shot.assign", Params: mustJSON(t, map[string]any{
		"workspace_root": root, "creative_id": item.ID, "shot_id": "shot1", "provider": "ai.image", "prompt": "real image",
	})}); rpcErr != nil {
		t.Fatal(rpcErr)
	}
	sourceDir := t.TempDir()
	source := filepath.Join(sourceDir, "real.svg")
	if err := os.WriteFile(source, []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="10" height="10"><rect width="10" height="10" fill="#123456"/></svg>`), 0644); err != nil {
		t.Fatal(err)
	}
	result, rpcErr := handle(himindjsonrpc.Request{Method: "media.workbench.shot.attach-asset", Params: mustJSON(t, map[string]any{
		"workspace_root": root, "creative_id": item.ID, "shot_id": "shot1", "path": source,
		"provider": "ai.image", "model": "doubao-seedream-5.0-pro", "width": 1024, "height": 1024,
		"prompt": "real image", "reference_assets": []any{"asset-char1-front"},
		"manifest": map[string]any{"service_id": "ark-agent-plan", "seed": 42, "license": "original", "source_manifest_refs": []any{"src-parent-a", "src-parent-b"}},
	})})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	payload := result.(map[string]any)
	if payload["state"] != "attached" {
		t.Fatalf("attach should succeed: %#v", payload)
	}
	asset := payload["asset"].(map[string]any)
	if asset["exists"] != true || !strings.HasPrefix(asString(asset["preview_data_url"]), "data:image/svg+xml;base64,") {
		t.Fatalf("asset preview missing: %#v", asset)
	}
	rel := asString(asset["path"])
	if !strings.HasPrefix(rel, ".himind-media/creatives/") {
		t.Fatalf("asset should be copied into creative assets: %s", rel)
	}
	if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(rel))); err != nil {
		t.Fatalf("copied asset missing: %v", err)
	}
	updated := payload["creative"].(creativePackage)
	shots := asMapSlice(asMap(updated.Storyboard)["shots"])
	if len(shots) != 1 || asString(shots[0]["status"]) != "generated" || len(asStringSlice(shots[0]["asset_refs"])) == 0 {
		t.Fatalf("shot not updated: %#v", shots)
	}
	if shots[0]["mock"] == true {
		t.Fatalf("real asset should not be marked mock: %#v", shots[0])
	}
	manifest := asMap(shots[0]["generation_manifest"])
	if asString(manifest["service_id"]) != "ark-agent-plan" || asString(manifest["prompt"]) != "real image" || asInt(manifest["seed"]) != 42 {
		t.Fatalf("generation manifest not persisted: %#v", manifest)
	}
	takes := asMapSlice(shots[0]["takes"])
	if len(takes) != 1 || len(asStringSlice(asMap(takes[0]["generation_manifest"])["source_manifest_refs"])) != 2 {
		t.Fatalf("Take should retain its source manifest list: %#v", takes)
	}
}

func TestShotAttachAssetRejectsMismatchedSHA256(t *testing.T) {
	root := t.TempDir()
	item := seedShotCreative(t, root)
	source := filepath.Join(t.TempDir(), "real.svg")
	if err := os.WriteFile(source, []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="10" height="10"/>`), 0644); err != nil {
		t.Fatal(err)
	}
	_, rpcErr := handle(himindjsonrpc.Request{Method: "media.workbench.shot.attach-asset", Params: mustJSON(t, map[string]any{
		"workspace_root": root, "creative_id": item.ID, "shot_id": "shot1", "path": source,
		"sha256": strings.Repeat("0", 64),
	})})
	if rpcErr == nil || !strings.Contains(rpcErr.Message, "sha256 does not match") {
		t.Fatalf("mismatched hash should be rejected: %#v", rpcErr)
	}
	loaded, err := loadCreative(root, item.ID)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Revision != item.Revision {
		t.Fatalf("rejected attachment changed revision: before=%d after=%d", item.Revision, loaded.Revision)
	}
}
func TestShotAttachAssetRejectsUnsupportedExtension(t *testing.T) {
	root := t.TempDir()
	item := seedShotCreative(t, root)
	sourceDir := t.TempDir()
	source := filepath.Join(sourceDir, "notes.txt")
	if err := os.WriteFile(source, []byte("not an asset"), 0644); err != nil {
		t.Fatal(err)
	}
	if _, rpcErr := handle(himindjsonrpc.Request{Method: "media.workbench.shot.attach-asset", Params: mustJSON(t, map[string]any{
		"workspace_root": root, "creative_id": item.ID, "shot_id": "shot1", "path": source,
	})}); rpcErr == nil {
		t.Fatal("unsupported asset extension should be rejected")
	}
}

func TestShotAttachAssetRejectsStaleCreativeSnapshotBeforeWriting(t *testing.T) {
	root := t.TempDir()
	item := seedShotCreative(t, root)
	source := filepath.Join(t.TempDir(), "stale.svg")
	if err := os.WriteFile(source, []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="10" height="10"/>`), 0644); err != nil {
		t.Fatal(err)
	}
	_, rpcErr := handle(himindjsonrpc.Request{Method: "media.workbench.shot.attach-asset", Params: mustJSON(t, map[string]any{
		"workspace_root": root, "creative_id": item.ID, "shot_id": "shot1", "path": source,
		"expected_updated_at": "2000-01-01T00:00:00Z",
	})})
	if rpcErr == nil || !strings.Contains(rpcErr.Message, "creative was changed") {
		t.Fatalf("stale attachment should be rejected: %#v", rpcErr)
	}
	loaded, err := loadCreative(root, item.ID)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Revision != item.Revision || loaded.UpdatedAt != item.UpdatedAt {
		t.Fatalf("stale attachment changed creative: before=%d/%s after=%d/%s", item.Revision, item.UpdatedAt, loaded.Revision, loaded.UpdatedAt)
	}
}
