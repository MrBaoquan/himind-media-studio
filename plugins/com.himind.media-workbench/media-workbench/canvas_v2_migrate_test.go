package main

import (
	"testing"

	"himind-plugin/media-workbench/internal/canvascontract"
	"himind-plugin/media-workbench/internal/himindjsonrpc"
)

func TestCanvasV2MigrateV1PreservesLayoutTopologyAndIsIdempotent(t *testing.T) {
	root := t.TempDir()
	item := migrationCreativeFixture()
	if err := writeCreative(root, &item); err != nil {
		t.Fatal(err)
	}

	migrated, rpcErr := handle(himindjsonrpc.Request{Method: "media.workbench.canvas.v2.migrate-v1", Params: mustJSON(t, map[string]any{
		"workspace_root": root, "creative_id": item.ID, "expected_updated_at": item.UpdatedAt,
	})})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	payload := migrated.(map[string]any)
	if payload["state"] != "migrated" || asInt(payload["revision"]) != 2 {
		t.Fatalf("unexpected migration result: %#v", payload)
	}
	after := loadCreativeForTest(t, root, item.ID)
	if after.Revision != 2 || after.Status != "approved" || asInt(asMap(after.Approval)["approved_revision"]) != 1 {
		t.Fatalf("migration changed wrong creative fields: %#v", after)
	}
	if len(asMapSlice(after.AtelierCanvas["nodes"])) != 3 {
		t.Fatalf("V1 snapshot was not preserved: %#v", after.AtelierCanvas)
	}
	document, err := canvasDocumentFromMap(after.AtelierCanvasV2)
	if err != nil {
		t.Fatal(err)
	}
	if err := document.Validate(); err != nil {
		t.Fatal(err)
	}
	if len(document.Nodes) != 3 || len(document.Edges) != 2 {
		t.Fatalf("unexpected migrated document: nodes=%d edges=%d", len(document.Nodes), len(document.Edges))
	}
	note := findMigratedCanvasNode(document, "note-1")
	if note == nil || note.Kind != "annotation" || asString(note.Metadata["node_definition_id"]) != "note" {
		t.Fatalf("note mapping failed: %#v", note)
	}
	shot := findMigratedCanvasNode(document, "shot-s1")
	if shot == nil || shot.Kind != "domain_ref" || shot.DomainRef == nil || shot.DomainRef.ID != "s1" {
		t.Fatalf("shot mapping failed: %#v", shot)
	}
	if len(shot.Ports) != 2 || shot.Ports[0].Direction != "input" || shot.Ports[1].Direction != "output" {
		t.Fatalf("migrated ports are incomplete: %#v", shot.Ports)
	}
	if document.Edges[0].SourcePortID != "out" || document.Edges[0].TargetPortID != "in" || document.Edges[0].DataType != "any" {
		t.Fatalf("edge port mapping failed: %#v", document.Edges[0])
	}
	migration := asMap(document.Metadata["migration"])
	if asString(migration["mode"]) != canvasV2MigrationMode || asInt(migration["from_revision"]) != 1 {
		t.Fatalf("migration metadata missing: %#v", migration)
	}

	again, rpcErr := handle(himindjsonrpc.Request{Method: "media.workbench.canvas.v2.migrate-v1", Params: mustJSON(t, map[string]any{
		"workspace_root": root, "creative_id": item.ID, "expected_updated_at": after.UpdatedAt,
	})})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	if again.(map[string]any)["state"] != "already_migrated" {
		t.Fatalf("second migration must be idempotent: %#v", again)
	}
	afterSecond := loadCreativeForTest(t, root, item.ID)
	if afterSecond.Revision != 2 || afterSecond.UpdatedAt != after.UpdatedAt {
		t.Fatalf("idempotent migration rewrote creative: before=%#v after=%#v", after, afterSecond)
	}
}

func TestCanvasV2MigrateV1RefusesToOverwriteExistingDocument(t *testing.T) {
	root := t.TempDir()
	item := migrationCreativeFixture()
	item.AtelierCanvasV2 = mustCanvasMap(t, mergeFixtureDocument("existing-shot", "artifact-existing", "1:1"))
	existingNodes := len(asMapSlice(item.AtelierCanvasV2["nodes"]))
	if err := writeCreative(root, &item); err != nil {
		t.Fatal(err)
	}
	result, rpcErr := canvasV2MigrateV1Capability(requestInput{WorkspaceRoot: root, CreativeID: item.ID, ExpectedUpdatedAt: item.UpdatedAt})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	if result.(map[string]any)["state"] != "already_migrated" {
		t.Fatalf("existing V2 must be preserved: %#v", result)
	}
	after := loadCreativeForTest(t, root, item.ID)
	if after.Revision != item.Revision || len(asMapSlice(after.AtelierCanvasV2["nodes"])) != existingNodes {
		t.Fatalf("existing V2 was overwritten: %#v", after.AtelierCanvasV2)
	}
}

func TestCanvasV2MigrateV1SkipsInvalidLegacyEdgesWithWarnings(t *testing.T) {
	root := t.TempDir()
	item := migrationCreativeFixture()
	canvas := asMap(item.AtelierCanvas)
	canvas["edges"] = []any{map[string]any{
		"id": "edge-stale", "source_node_id": "beat-b1", "target_node_id": "missing-shot", "relation": "related",
	}}
	item.AtelierCanvas = canvas
	if err := writeCreative(root, &item); err != nil {
		t.Fatal(err)
	}
	result, rpcErr := canvasV2MigrateV1Capability(requestInput{WorkspaceRoot: root, CreativeID: item.ID, ExpectedUpdatedAt: item.UpdatedAt})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	payload := result.(map[string]any)
	if payload["state"] != "migrated" || asInt(payload["skipped_edges"]) != 1 || asInt(payload["migrated_edges"]) != 1 {
		t.Fatalf("invalid legacy edge should be reported, not fatal: %#v", payload)
	}
	warnings, ok := payload["warnings"].([]string)
	if !ok || len(warnings) != 1 {
		t.Fatalf("warnings = %#v", payload["warnings"])
	}
}

func migrationCreativeFixture() creativePackage {
	return creativePackage{
		Version: creativePackageVersion, ID: "creative-v2-migrate", Revision: 1, Status: "approved", Title: "migration",
		Approval:   map[string]any{"approved_revision": 1},
		Script:     map[string]any{"beats": []any{map[string]any{"id": "b1"}}},
		Storyboard: map[string]any{"shots": []any{map[string]any{"id": "s1", "beat_id": "b1"}}},
		AtelierCanvas: map[string]any{
			"schema": "himind.video.atelier-canvas.v1", "viewport": map[string]any{"x": 20, "y": 30, "zoom": 0.8},
			"nodes": []any{
				map[string]any{"id": "beat-b1", "ref_type": "script_beat", "ref_id": "b1", "x": 100, "y": 120, "width": 280, "height": 170, "metadata": map[string]any{"title": "开场"}},
				map[string]any{"id": "shot-s1", "ref_type": "shot", "ref_id": "s1", "x": 500, "y": 120, "width": 320, "height": 190},
				map[string]any{"id": "note-1", "ref_type": "note", "ref_id": "note-1", "x": 100, "y": 380, "width": 240, "height": 120, "metadata": map[string]any{"title": "构图备注", "text": "测试迁移"}},
			},
			"edges": []any{
				map[string]any{"id": "edge-b1-s1", "source_node_id": "beat-b1", "target_node_id": "shot-s1", "relation": "depicts"},
				map[string]any{"id": "edge-note-s1", "source_node_id": "note-1", "target_node_id": "shot-s1", "relation": "related"},
			},
		},
	}
}

func findMigratedCanvasNode(document canvascontract.Document, id string) *canvascontract.Node {
	for index := range document.Nodes {
		if document.Nodes[index].ID == id {
			return &document.Nodes[index]
		}
	}
	return nil
}
