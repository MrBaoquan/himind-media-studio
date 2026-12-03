package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"himind-plugin/media-workbench/internal/himindjsonrpc"
)

func TestCreativeAssetAnchorUpdatePersists(t *testing.T) {
	root := t.TempDir()
	created, rpcErr := handle(himindjsonrpc.Request{Method: "media.workbench.creative.create", Params: mustJSON(t, map[string]any{
		"workspace_root": root,
		"title":          "资产锚点测试",
		"brief":          map[string]any{"goal": "验证锚点持久化"},
	})})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	item := created.(map[string]any)["creative"].(creativePackage)
	anchors := map[string]any{
		"schema": assetAnchorSchemaVersion,
		"items": []any{map[string]any{
			"id": "anchor-worker", "anchor_type": "character", "name": "麦地务工者",
			"status": "draft", "canonical_asset_ids": []any{},
			"continuity_key": "worker-main",
			"constraints":    map[string]any{"must_keep": []any{"短发", "旧工装"}},
		}},
	}
	updated, rpcErr := handle(himindjsonrpc.Request{Method: "media.workbench.creative.update", Params: mustJSON(t, map[string]any{
		"workspace_root": root, "creative_id": item.ID, "section": "asset_anchors", "value": anchors,
	})})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	persisted := updated.(map[string]any)["creative"].(creativePackage)
	if len(asMapSlice(persisted.AssetAnchors["items"])) != 1 {
		t.Fatalf("asset anchors not updated: %#v", persisted.AssetAnchors)
	}
	if !fileExists(filepath.Join(creativeRoot(root, item.ID), "asset-anchors.json")) {
		t.Fatal("asset-anchors.json was not persisted")
	}
	loaded, err := loadCreative(root, item.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(asMapSlice(loaded.AssetAnchors["items"])) != 1 {
		t.Fatalf("asset anchors not loaded: %#v", loaded.AssetAnchors)
	}
}

func TestAssetAnchorValidationDetectsMissingExpiredAndConflicts(t *testing.T) {
	root := t.TempDir()
	writeCreativeTestJSON(t, filepath.Join(root, metadataDir, "sources", "manifests", "src-demo.json"), map[string]any{
		"schema": "himind.source-manifest.v1", "status": "ready",
	})
	item := creativePackage{
		Assets: map[string]any{"items": []any{
			map[string]any{"id": "asset-worker", "type": "character_ref", "path": "assets/worker.png", "source": "local", "license": "own", "sha256": "abc123"},
		}},
		AssetAnchors: map[string]any{"schema": assetAnchorSchemaVersion, "items": []any{
			map[string]any{"id": "anchor-worker", "anchor_type": "character", "name": "务工者", "status": "approved", "canonical_asset_ids": []any{"asset-worker"}, "source_manifest_ref": "src-demo", "continuity_key": "worker-main", "constraints": map[string]any{"must_keep": []any{"短发", "旧工装"}}},
			map[string]any{"id": "anchor-worker-duplicate", "anchor_type": "character", "name": "务工者副本", "status": "approved", "canonical_asset_ids": []any{"asset-worker"}, "source_manifest_ref": "src-demo", "continuity_key": "worker-main", "constraints": map[string]any{"must_keep": []any{"短发"}}},
			map[string]any{"id": "anchor-expired", "anchor_type": "location", "name": "旧站台", "status": "draft", "canonical_asset_ids": []any{"asset-missing"}, "expires_at": time.Now().Add(-time.Hour).UTC().Format(time.RFC3339)},
		}},
	}
	shots := []map[string]any{{"id": "shot-1", "anchor_ids": []any{"anchor-missing"}}}
	codes := issueCodes(validateAssetAnchors(root, item, shots))
	for _, code := range []string{"CREATIVE_ASSET_ANCHOR_ASSET_MISSING", "CREATIVE_ASSET_ANCHOR_EXPIRED", "CREATIVE_ASSET_ANCHOR_CONFLICT", "CREATIVE_SHOT_ANCHOR_MISSING"} {
		if !codes[code] {
			t.Fatalf("expected %s, got %#v", code, codes)
		}
	}
}

func TestApprovedAssetAnchorRequiresSourceAndCanonicalAsset(t *testing.T) {
	root := t.TempDir()
	item := creativePackage{
		Assets: map[string]any{"items": []any{}},
		AssetAnchors: map[string]any{"schema": assetAnchorSchemaVersion, "items": []any{
			map[string]any{"id": "anchor-style", "anchor_type": "style", "name": "皖北麦地", "status": "approved", "canonical_asset_ids": []any{}},
		}},
	}
	codes := issueCodes(validateAssetAnchors(root, item, nil))
	for _, code := range []string{"CREATIVE_ASSET_ANCHOR_CANONICAL_MISSING", "CREATIVE_ASSET_ANCHOR_SOURCE_MISSING", "CREATIVE_ASSET_ANCHOR_CONSTRAINTS_MISSING"} {
		if !codes[code] {
			t.Fatalf("expected %s, got %#v", code, codes)
		}
	}
}

func TestAssetAnchorSchemasDocumentRequiredFields(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(pluginRoot(), "schemas", "asset-anchor.schema.json"))
	if err != nil {
		t.Fatal(err)
	}
	var schema map[string]any
	if err := json.Unmarshal(raw, &schema); err != nil {
		t.Fatal(err)
	}
	if schema["title"] == nil || schema["$schema"] == nil {
		t.Fatalf("asset anchor schema missing title/$schema: %#v", schema)
	}
	creativeRaw, err := os.ReadFile(filepath.Join(pluginRoot(), "schemas", "creative-package.json"))
	if err != nil {
		t.Fatal(err)
	}
	var creative map[string]any
	if err := json.Unmarshal(creativeRaw, &creative); err != nil {
		t.Fatal(err)
	}
	properties := asMap(asMap(creative["properties"])["asset_anchors"])
	if properties["$ref"] == nil {
		t.Fatalf("creative package schema is missing asset_anchors ref: %#v", properties)
	}
}
