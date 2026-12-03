package main

import "testing"

func TestCanvasV2AutoLayoutIsDeterministicByNodeRole(t *testing.T) {
	root := t.TempDir()
	item := creativePackage{Version: creativePackageVersion, ID: "creative-layout-test", Revision: 1, Title: "layout", AtelierCanvasV2: map[string]any{
		"schema": "himind.video.atelier-canvas.v2", "revision": 1, "default_view": "free", "views": []any{}, "edges": []any{},
		"nodes": []any{
			map[string]any{"id": "result", "kind": "artifact", "title": "result", "x": 9, "y": 9, "width": 240, "height": 120, "metadata": map[string]any{"role": "shot-result"}, "ports": []any{}},
			map[string]any{"id": "source", "kind": "artifact", "title": "source", "x": 9, "y": 9, "width": 240, "height": 120, "metadata": map[string]any{"role": "generated-artifact"}, "ports": []any{}},
			map[string]any{"id": "shot", "kind": "domain_ref", "title": "shot", "x": 9, "y": 9, "width": 240, "height": 120, "domain_ref": map[string]any{"type": "shot", "id": "shot1"}, "ports": []any{}},
			map[string]any{"id": "gen", "kind": "generator", "title": "generator", "x": 9, "y": 9, "width": 240, "height": 120, "ports": []any{}},
			map[string]any{"id": "op", "kind": "operation", "title": "operation", "x": 9, "y": 9, "width": 240, "height": 120, "metadata": map[string]any{"capability_id": "media.workbench.image.crop"}, "ports": []any{}},
		},
	}}
	if err := writeCreative(root, &item); err != nil {
		t.Fatal(err)
	}
	result, rpcErr := canvasV2AutoLayoutCapability(requestInput{WorkspaceRoot: root, CreativeID: item.ID})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	doc := asMap(result.(map[string]any)["document"])
	x := map[string]int{}
	for _, node := range asMapSlice(doc["nodes"]) {
		x[asString(node["id"])] = numberValue(node["x"])
	}
	if x["shot"] != 0 || x["gen"] != 380 || x["source"] != 760 || x["op"] != 1140 || x["result"] != 1520 {
		t.Fatalf("unexpected layout columns: %#v", x)
	}
}
