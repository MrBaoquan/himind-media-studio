package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCanvasV2AuditBlocksDeliveryWhenRightsAreUnverified(t *testing.T) {
	root := t.TempDir()
	artifactRoot := filepath.Join(root, metadataDir, artifactDir)
	if err := os.MkdirAll(artifactRoot, 0755); err != nil {
		t.Fatal(err)
	}
	for _, item := range []struct{ id, name string }{{"artifact-source-audit", "source.jpg"}, {"artifact-result-audit", "result.png"}} {
		path := filepath.Join(artifactRoot, item.name)
		if err := os.WriteFile(path, []byte(item.id), 0644); err != nil {
			t.Fatal(err)
		}
		record := artifact{ID: item.id, Kind: "image/png", Path: path, ProjectID: "project-audit", Ready: true, QualityStatus: "passed"}
		if err := writeJSON(path+".json", record); err != nil {
			t.Fatal(err)
		}
	}
	item := creativePackage{
		Version: creativePackageVersion, ID: "creative-canvas-audit", Revision: 2, Title: "audit",
		AtelierCanvasV2: map[string]any{
			"schema": "himind.video.atelier-canvas.v2", "revision": 2, "default_view": "free",
			"metadata": map[string]any{"lineage": map[string]any{"source_artifact_id": "artifact-source-audit", "result_artifact_id": "artifact-result-audit"}},
			"views":    []any{}, "edges": []any{},
			"nodes": []any{
				map[string]any{"id": "source", "kind": "artifact", "title": "source", "x": 0, "y": 0, "width": 240, "height": 120, "artifact_ref": map[string]any{"artifact_id": "artifact-source-audit", "uri": ".himind-media/artifacts/source.jpg", "sha256": "source-sha"}, "ports": []any{}},
				map[string]any{"id": "result", "kind": "artifact", "title": "result", "x": 0, "y": 0, "width": 240, "height": 120, "artifact_ref": map[string]any{"artifact_id": "artifact-result-audit", "uri": ".himind-media/artifacts/result.png", "sha256": "result-sha"}, "ports": []any{}},
			},
		},
	}
	if err := writeCreative(root, &item); err != nil {
		t.Fatal(err)
	}
	result, rpcErr := canvasV2AuditCapability(requestInput{WorkspaceRoot: root, CreativeID: item.ID})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	payload := result.(map[string]any)
	if payload["delivery_allowed"] != false {
		t.Fatalf("unverified rights should not allow delivery: %#v", payload)
	}
	found := false
	for _, issue := range asMapSlice(payload["issues"]) {
		if asString(issue["code"]) == "CANVAS_AUDIT_RIGHTS_UNVERIFIED" {
			found = true
		}
	}
	if !found {
		t.Fatalf("rights warning missing: %#v", payload)
	}
}

func TestCanvasV2AuditReadsLineagePerProductionGroup(t *testing.T) {
	root := t.TempDir()
	artifactRoot := filepath.Join(root, metadataDir, artifactDir)
	if err := os.MkdirAll(artifactRoot, 0755); err != nil {
		t.Fatal(err)
	}
	ids := []string{"source-a", "result-a", "source-b", "result-b"}
	for _, id := range ids {
		path := filepath.Join(artifactRoot, id+".png")
		if err := os.WriteFile(path, []byte(id), 0644); err != nil {
			t.Fatal(err)
		}
		if err := writeJSON(path+".json", artifact{ID: id, Kind: "image/png", Path: path, ProjectID: "project-audit", Ready: true, QualityStatus: "passed"}); err != nil {
			t.Fatal(err)
		}
	}
	node := func(id, artifactID, role string) map[string]any {
		return map[string]any{
			"id": id, "kind": "artifact", "title": id, "x": 0, "y": 0, "width": 240, "height": 120,
			"ports": []any{}, "metadata": map[string]any{"role": role},
			"artifact_ref": map[string]any{"artifact_id": artifactID, "uri": ".himind-media/artifacts/" + artifactID + ".png", "sha256": artifactID + "-sha"},
		}
	}
	item := creativePackage{
		Version: creativePackageVersion, ID: "creative-canvas-multi-audit", Revision: 3, Title: "audit multi",
		AtelierCanvasV2: map[string]any{
			"schema": "himind.video.atelier-canvas.v2", "revision": 3, "default_view": "production", "views": []any{}, "edges": []any{},
			"metadata": map[string]any{"shot_count": 2, "production_groups": []any{
				map[string]any{"shot_id": "shot1", "source_artifact_id": "source-a", "result_artifact_id": "result-a", "node_ids": []any{"source-a", "result-a"}},
				map[string]any{"shot_id": "shot2", "source_artifact_id": "source-b", "result_artifact_id": "result-b", "node_ids": []any{"source-b", "result-b"}},
			}},
			"nodes": []any{
				node("source-a", "source-a", "generated-artifact"), node("result-a", "result-a", "shot-result"),
				node("source-b", "source-b", "generated-artifact"), node("result-b", "result-b", "shot-result"),
			},
		},
	}
	if err := writeCreative(root, &item); err != nil {
		t.Fatal(err)
	}
	result, rpcErr := canvasV2AuditCapability(requestInput{WorkspaceRoot: root, CreativeID: item.ID})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	payload := result.(map[string]any)
	if payload["lineage_pair_count"] != 2 {
		t.Fatalf("lineage pairs = %#v, want 2", payload["lineage_pair_count"])
	}
	for _, problem := range asMapSlice(payload["issues"]) {
		if asString(problem["code"]) == "CANVAS_AUDIT_LINEAGE_MISSING" {
			t.Fatalf("multi-shot lineage was not recognized: %#v", payload)
		}
	}
}
