package main

import (
	"testing"

	"himind-plugin/media-workbench/internal/canvascontract"
	"himind-plugin/media-workbench/internal/himindjsonrpc"
)

func TestCanvasV2SaveAndGetRoundTrip(t *testing.T) {
	root := t.TempDir()
	created, rpcErr := handle(himindjsonrpc.Request{Method: "media.workbench.creative.create", Params: mustJSON(t, map[string]any{"workspace_root": root, "title": "Canvas v2", "brief": map[string]any{"goal": "roundtrip"}})})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	item := created.(map[string]any)["creative"].(creativePackage)
	document := defaultCanvasV2(item)
	document["nodes"] = []any{map[string]any{
		"id": "shot-1", "kind": "domain_ref", "title": "Shot 1", "x": 0, "y": 0, "width": 280, "height": 160,
		"domain_ref": map[string]any{"type": "shot", "id": "shot-1"},
		"ports":      []any{map[string]any{"id": "out", "direction": "output", "data_type": "text"}},
	}}
	document["metadata"] = map[string]any{"lineage": map[string]any{"source_artifact_id": "artifact-source"}}
	saved, rpcErr := handle(himindjsonrpc.Request{Method: "media.workbench.canvas.v2.save", Params: mustJSON(t, map[string]any{"workspace_root": root, "creative_id": item.ID, "expected_updated_at": item.UpdatedAt, "document": document})})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	if saved.(map[string]any)["state"] != "ready" {
		t.Fatalf("unexpected save: %#v", saved)
	}
	loaded, rpcErr := handle(himindjsonrpc.Request{Method: "media.workbench.canvas.v2.get", Params: mustJSON(t, map[string]any{"workspace_root": root, "creative_id": item.ID})})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	payload := loaded.(map[string]any)
	got := payload["document"].(map[string]any)
	if got["schema"] != canvascontract.DocumentSchema {
		t.Fatalf("schema = %v", got["schema"])
	}
	if len(asMapSlice(got["nodes"])) != 1 {
		t.Fatalf("nodes = %#v", got["nodes"])
	}
	savedCreative := saved.(map[string]any)["creative"].(creativePackage)
	if numberValue(got["revision"]) != savedCreative.Revision {
		t.Fatalf("canvas revision %v does not match creative revision %d", got["revision"], savedCreative.Revision)
	}
	if numberValue(asMap(got["creative_ref"])["revision"]) != savedCreative.Revision {
		t.Fatalf("creative_ref revision = %#v", got["creative_ref"])
	}
	if sourceID := asString(asMap(asMap(got["metadata"])["lineage"])["source_artifact_id"]); sourceID != "artifact-source" {
		t.Fatalf("metadata lineage was not preserved: %#v", got["metadata"])
	}
}
