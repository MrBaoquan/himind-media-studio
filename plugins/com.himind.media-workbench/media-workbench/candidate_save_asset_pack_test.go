package main

import (
	"path/filepath"
	"testing"
)

func TestCandidateSaveAcceptsRepositoryAssetPackAsStyleBase(t *testing.T) {
	root := t.TempDir()
	projectItem := project{ID: "project-asset-pack-candidate", Name: "Asset Pack Candidate", Mode: "code", Renderer: "browser-code", CreatedAt: now(), UpdatedAt: now()}
	writeCreativeTestJSON(t, filepath.Join(root, metadataDir, projectDir, projectItem.ID, "project.json"), projectItem)
	writeAssetPackFixture(t, root)

	result, rpcErr := candidateSave(requestInput{
		WorkspaceRoot:    root,
		ProjectID:        projectItem.ID,
		CandidateType:    "style_pack",
		BaseStyleID:      "demo",
		BaseStyleVersion: "1.0.0",
		Changes:          map[string]any{"workflow": "asset-pack-candidate"},
		Evidence:         []any{map[string]any{"kind": "asset-pack", "id": "demo", "version": "1.0.0"}},
	})
	if rpcErr != nil {
		t.Fatalf("asset pack base style should be accepted: %v", rpcErr)
	}
	item := result.(map[string]any)["candidate"].(candidate)
	if item.BaseStyleID != "demo" || item.BaseStyleVersion != "1.0.0" || item.Status != "proposed" {
		t.Fatalf("candidate did not retain asset pack base identity: %#v", item)
	}
}

func TestCandidateSaveRejectsUnknownOrStaleAssetPackStyleBase(t *testing.T) {
	root := t.TempDir()
	projectItem := project{ID: "project-asset-pack-candidate-stale", Name: "Asset Pack Candidate Stale", Mode: "code", Renderer: "browser-code", CreatedAt: now(), UpdatedAt: now()}
	writeCreativeTestJSON(t, filepath.Join(root, metadataDir, projectDir, projectItem.ID, "project.json"), projectItem)
	writeAssetPackFixture(t, root)

	for _, input := range []requestInput{
		{WorkspaceRoot: root, ProjectID: projectItem.ID, CandidateType: "style_pack", BaseStyleID: "missing-pack", BaseStyleVersion: "1.0.0", Changes: map[string]any{"x": true}, Evidence: []any{"evidence"}},
		{WorkspaceRoot: root, ProjectID: projectItem.ID, CandidateType: "style_pack", BaseStyleID: "demo", BaseStyleVersion: "9.9.9", Changes: map[string]any{"x": true}, Evidence: []any{"evidence"}},
		{WorkspaceRoot: root, ProjectID: projectItem.ID, CandidateType: "style_pack", BaseStyleID: "demo", Changes: map[string]any{"x": true}, Evidence: []any{"evidence"}},
	} {
		if _, rpcErr := candidateSave(input); rpcErr == nil {
			t.Fatalf("unknown or stale asset pack must be rejected: %#v", input)
		}
	}
}
