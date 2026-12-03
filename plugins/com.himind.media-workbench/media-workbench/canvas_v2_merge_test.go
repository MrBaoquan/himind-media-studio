package main

import (
	"encoding/json"
	"testing"

	"himind-plugin/media-workbench/internal/canvascontract"
)

func TestMergeCanvasShotChainPreservesEveryShot(t *testing.T) {
	first := mustCanvasMap(t, mergeFixtureDocument("shot1", "artifact-result-1", "1:1"))
	second := mustCanvasMap(t, mergeFixtureDocument("shot2", "artifact-result-2", "9:16"))
	mergedMap, err := mergeCanvasShotChain(first, second, "shot2", "creative-merge", 3)
	if err != nil {
		t.Fatal(err)
	}
	merged, err := canvasDocumentFromMap(mergedMap)
	if err != nil {
		t.Fatal(err)
	}
	if len(merged.Nodes) != 4 || len(merged.Edges) != 2 {
		t.Fatalf("nodes=%d edges=%d, want 4/2", len(merged.Nodes), len(merged.Edges))
	}
	if merged.Revision != 3 || merged.CreativeRef == nil || merged.CreativeRef.Revision != 3 {
		t.Fatalf("revision was not advanced: %#v", merged)
	}
	ids := map[string]bool{}
	for _, node := range merged.Nodes {
		if ids[node.ID] {
			t.Fatalf("duplicate node id %q", node.ID)
		}
		ids[node.ID] = true
	}
	if !ids["shot2:shot"] || !ids["shot2:result"] {
		t.Fatalf("second shot was not namespaced: %#v", ids)
	}
	groups := asMapSlice(merged.Metadata["production_groups"])
	if len(groups) != 2 || asString(groups[0]["shot_id"]) != "shot1" || asString(groups[1]["shot_id"]) != "shot2" {
		t.Fatalf("unexpected groups: %#v", groups)
	}
	firstGroupEdges := asStringSlice(groups[0]["edge_ids"])
	if len(firstGroupEdges) != 1 || firstGroupEdges[0] != "edge-result" {
		t.Fatalf("legacy edge was not assigned to its shot group: %#v", groups[0])
	}
	if asString(merged.Metadata["shot_id"]) != "" {
		t.Fatalf("multi-shot document kept a single legacy shot id: %#v", merged.Metadata)
	}
	foundOffset := false
	for _, node := range merged.Nodes {
		if asString(asMap(node.Metadata)["shot_id"]) == "shot2" && node.Y == canvasProductionGroupGap {
			foundOffset = true
		}
	}
	if !foundOffset {
		t.Fatal("second shot was not laid out below the first")
	}
}

func TestMergeCanvasShotChainReplacesSameShot(t *testing.T) {
	first := mustCanvasMap(t, mergeFixtureDocument("shot1", "artifact-old", "1:1"))
	replacement := mustCanvasMap(t, mergeFixtureDocument("shot1", "artifact-new", "16:9"))
	mergedMap, err := mergeCanvasShotChain(first, replacement, "shot1", "creative-merge", 2)
	if err != nil {
		t.Fatal(err)
	}
	merged, err := canvasDocumentFromMap(mergedMap)
	if err != nil {
		t.Fatal(err)
	}
	if len(merged.Nodes) != 2 || len(merged.Edges) != 1 {
		t.Fatalf("same-shot merge duplicated nodes: nodes=%d edges=%d", len(merged.Nodes), len(merged.Edges))
	}
	var resultArtifact string
	for _, node := range merged.Nodes {
		if node.ArtifactRef != nil {
			resultArtifact = node.ArtifactRef.ArtifactID
		}
	}
	if resultArtifact != "artifact-new" {
		t.Fatalf("result artifact = %q, want artifact-new", resultArtifact)
	}
	groups := asMapSlice(merged.Metadata["production_groups"])
	if len(groups) != 1 || asString(groups[0]["shot_id"]) != "shot1" || asString(groups[0]["aspect"]) != "16:9" {
		t.Fatalf("unexpected groups: %#v", groups)
	}
}

func mergeFixtureDocument(shotID, artifactID, aspect string) canvascontract.Document {
	return canvascontract.Document{
		Schema:      canvascontract.DocumentSchema,
		Revision:    1,
		CreativeRef: &canvascontract.CreativeRef{CreativeID: "creative-merge", Revision: 1},
		Views: []canvascontract.View{{
			ID: "production", Kind: "production", Label: "单镜生产链",
			Viewport: canvascontract.Viewport{X: 0, Y: 0, Zoom: 0.8},
		}},
		DefaultView: "production",
		Nodes: []canvascontract.Node{
			{
				ID: "shot", Kind: "domain_ref", Title: shotID, Width: 280, Height: 160,
				DomainRef: &canvascontract.DomainRef{Type: "shot", ID: shotID},
				Ports:     []canvascontract.Port{{ID: "prompt", Direction: "output", DataType: "text"}},
				Metadata:  map[string]any{"shot_id": shotID},
			},
			{
				ID: "result", Kind: "artifact", Title: "裁切结果", X: 380, Width: 300, Height: 180,
				ArtifactRef: &canvascontract.ArtifactRef{ArtifactID: artifactID, MIMEType: "image/png", SHA256: "sha-" + shotID},
				Ports:       []canvascontract.Port{{ID: "image", Direction: "input", DataType: "text"}},
				Metadata:    map[string]any{"role": "shot-result", "shot_id": shotID, "aspect": aspect},
			},
		},
		Edges: []canvascontract.Edge{{
			ID: "edge-result", SourceNodeID: "shot", SourcePortID: "prompt",
			TargetNodeID: "result", TargetPortID: "image", DataType: "text", Relation: "derivation",
			Metadata: map[string]any{"shot_id": shotID},
		}},
		Metadata: map[string]any{"shot_id": shotID, "aspect": aspect},
	}
}

func mustCanvasMap(t *testing.T, document canvascontract.Document) map[string]any {
	t.Helper()
	if err := document.Validate(); err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(document)
	if err != nil {
		t.Fatal(err)
	}
	value := map[string]any{}
	if err := json.Unmarshal(raw, &value); err != nil {
		t.Fatal(err)
	}
	return value
}
