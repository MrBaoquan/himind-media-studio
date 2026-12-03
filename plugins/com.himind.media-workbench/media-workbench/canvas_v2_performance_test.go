package main

import (
	"fmt"
	"testing"
	"time"

	"himind-plugin/media-workbench/internal/himindjsonrpc"
)

func TestCanvasV2PerformanceEnvelope(t *testing.T) {
	const nodeCount = 240
	root := t.TempDir()
	created, rpcErr := handle(himindjsonrpc.Request{Method: "media.workbench.creative.create", Params: mustJSON(t, map[string]any{
		"workspace_root": root, "title": "Canvas V2 performance", "brief": map[string]any{"goal": "240-node envelope"},
	})})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	item := created.(map[string]any)["creative"].(creativePackage)
	document := defaultCanvasV2(item)
	nodes := make([]any, 0, nodeCount)
	edges := make([]any, 0, nodeCount-1)
	for index := 0; index < nodeCount; index++ {
		id := fmt.Sprintf("perf-%03d", index)
		nodes = append(nodes, map[string]any{
			"id": id, "kind": "operation", "title": id, "x": float64((index % 12) * 320), "y": float64((index / 12) * 180),
			"width": 260, "height": 150,
			"metadata": map[string]any{"capability_id": "media.workbench.image.crop", "title": id},
			"ports": []any{
				map[string]any{"id": "in", "direction": "input", "data_type": "any"},
				map[string]any{"id": "out", "direction": "output", "data_type": "any"},
			},
		})
		if index > 0 {
			edges = append(edges, map[string]any{
				"id": fmt.Sprintf("perf-edge-%03d", index), "source_node_id": fmt.Sprintf("perf-%03d", index-1), "source_port_id": "out",
				"target_node_id": id, "target_port_id": "in", "data_type": "any", "relation": "dependency",
			})
		}
	}
	document["nodes"] = nodes
	document["edges"] = edges

	start := time.Now()
	saved, rpcErr := handle(himindjsonrpc.Request{Method: "media.workbench.canvas.v2.save", Params: mustJSON(t, map[string]any{
		"workspace_root": root, "creative_id": item.ID, "expected_updated_at": item.UpdatedAt, "document": document,
	})})
	saveDuration := time.Since(start)
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	savedPayload := saved.(map[string]any)
	savedCreative := savedPayload["creative"].(creativePackage)

	start = time.Now()
	loaded, rpcErr := handle(himindjsonrpc.Request{Method: "media.workbench.canvas.v2.get", Params: mustJSON(t, map[string]any{
		"workspace_root": root, "creative_id": item.ID,
	})})
	getDuration := time.Since(start)
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	if got := len(asMapSlice(asMap(loaded.(map[string]any)["document"])["nodes"])); got != nodeCount {
		t.Fatalf("loaded nodes = %d, want %d", got, nodeCount)
	}

	start = time.Now()
	laidOut, rpcErr := handle(himindjsonrpc.Request{Method: "media.workbench.canvas.v2.auto-layout", Params: mustJSON(t, map[string]any{
		"workspace_root": root, "creative_id": item.ID, "expected_updated_at": savedCreative.UpdatedAt,
	})})
	layoutDuration := time.Since(start)
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	if asString(laidOut.(map[string]any)["state"]) != "laid_out" {
		t.Fatalf("layout state = %#v", laidOut)
	}

	const envelope = 10 * time.Second
	for label, duration := range map[string]time.Duration{"save": saveDuration, "get": getDuration, "layout": layoutDuration} {
		t.Logf("%s_240_nodes_ms=%d", label, duration.Milliseconds())
		if duration > envelope {
			t.Errorf("%s took %s, exceeds %s envelope for %d nodes", label, duration, envelope, nodeCount)
		}
	}
}
