package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"himind-plugin/media-workbench/internal/himindjsonrpc"
)

func TestStoryboardGridUpdateReordersShotsAndPersistsComparison(t *testing.T) {
	root := t.TempDir()
	created, rpcErr := handle(himindjsonrpc.Request{Method: "media.workbench.creative.create", Params: mustJSON(t, map[string]any{
		"workspace_root": root,
		"title":          "宫格测试",
		"brief":          map[string]any{"goal": "验证宫格重排和比较"},
	})})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	item := created.(map[string]any)["creative"].(creativePackage)
	storyboard := map[string]any{"shots": []any{
		map[string]any{"id": "s1", "shot": "title", "duration_seconds": 2, "title": "开场", "takes": []any{map[string]any{"id": "take-1", "path": "a.mp4", "kind": "video"}}},
		map[string]any{"id": "s2", "shot": "detail", "duration_seconds": 3, "title": "推进"},
		map[string]any{"id": "s3", "shot": "ending", "duration_seconds": 2, "title": "收束"},
	}}
	updated, rpcErr := handle(himindjsonrpc.Request{Method: "media.workbench.creative.update", Params: mustJSON(t, map[string]any{
		"workspace_root": root, "creative_id": item.ID, "section": "storyboard", "value": storyboard,
	})})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	item = updated.(map[string]any)["creative"].(creativePackage)
	grid := map[string]any{
		"schema": storyboardGridSchemaVersion, "layout": 9,
		"shot_order": []any{"s3", "s1", "s2"},
		"cell_map": []any{
			map[string]any{"shot_id": "s3", "row": 0, "column": 0},
			map[string]any{"shot_id": "s1", "row": 0, "column": 1},
			map[string]any{"shot_id": "s2", "row": 0, "column": 2},
		},
		"selected_shot_id": "s1", "compare_shot_ids": []any{"s1", "s3"}, "compare_take_ids": []any{"take-1"},
	}
	result, rpcErr := handle(himindjsonrpc.Request{Method: "media.workbench.storyboard.grid.update", Params: mustJSON(t, map[string]any{
		"workspace_root": root, "creative_id": item.ID, "expected_updated_at": item.UpdatedAt, "grid": grid,
	})})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	payload := result.(map[string]any)
	if payload["state"] != "ready" {
		t.Fatalf("grid update should be ready: %#v", payload)
	}
	loaded, err := loadCreative(root, item.ID)
	if err != nil {
		t.Fatal(err)
	}
	shots := asMapSlice(loaded.Storyboard["shots"])
	if len(shots) != 3 || asString(shots[0]["id"]) != "s3" || asString(shots[1]["id"]) != "s1" || asString(shots[2]["id"]) != "s2" {
		t.Fatalf("storyboard order was not updated: %#v", shots)
	}
	if !fileExists(filepath.Join(creativeRoot(root, item.ID), "storyboard-grid.json")) {
		t.Fatal("storyboard-grid.json was not persisted")
	}
	getResult, rpcErr := handle(himindjsonrpc.Request{Method: "media.workbench.storyboard.grid.get", Params: mustJSON(t, map[string]any{
		"workspace_root": root, "creative_id": item.ID,
	})})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	getPayload := getResult.(map[string]any)
	if len(asMapSlice(asMap(getPayload["grid"])["cell_map"])) != 3 {
		t.Fatalf("grid get returned invalid cell map: %#v", getPayload)
	}
}

func TestStoryboardGridValidationDetectsInvalidReferences(t *testing.T) {
	item := creativePackage{
		Storyboard: map[string]any{"shots": []any{
			map[string]any{"id": "s1", "takes": []any{map[string]any{"id": "take-1"}}},
		}},
		StoryboardGrid: map[string]any{
			"schema": storyboardGridSchemaVersion, "layout": 9,
			"shot_order": []any{"s1", "s1"},
			"cell_map": []any{
				map[string]any{"shot_id": "s1", "row": 0, "column": 0},
				map[string]any{"shot_id": "s1", "row": 4, "column": 4},
			},
			"selected_shot_id": "missing", "compare_shot_ids": []any{"missing", "missing", "s1", "s1", "s1"},
			"compare_take_ids": []any{"missing-take"},
		},
	}
	codes := issueCodes(validateStoryboardGrid(item))
	for _, code := range []string{"CREATIVE_STORYBOARD_GRID_SHOT_ORDER_DUPLICATE", "CREATIVE_STORYBOARD_GRID_SHOT_ORDER_MISMATCH", "CREATIVE_STORYBOARD_GRID_CELL_DUPLICATE", "CREATIVE_STORYBOARD_GRID_CELL_INVALID", "CREATIVE_STORYBOARD_GRID_SELECTED_UNKNOWN", "CREATIVE_STORYBOARD_GRID_COMPARE_SHOT_LIMIT", "CREATIVE_STORYBOARD_GRID_COMPARE_SHOT_DUPLICATE", "CREATIVE_STORYBOARD_GRID_COMPARE_SHOT_UNKNOWN", "CREATIVE_STORYBOARD_GRID_COMPARE_TAKE_UNKNOWN"} {
		if !codes[code] {
			t.Fatalf("expected %s, got %#v", code, codes)
		}
	}
}

func TestStoryboardGridSchemaDocumentsLayout(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(pluginRoot(), "schemas", "storyboard-grid-view.schema.json"))
	if err != nil {
		t.Fatal(err)
	}
	var schema map[string]any
	if err := json.Unmarshal(raw, &schema); err != nil {
		t.Fatal(err)
	}
	if schema["title"] == nil || schema["$schema"] == nil {
		t.Fatalf("storyboard grid schema missing title/$schema: %#v", schema)
	}
	if asString(asMap(schema["properties"])["layout"].(map[string]any)["type"]) != "integer" {
		t.Fatalf("layout schema should be integer: %#v", schema)
	}
}
