package main

import (
	"path/filepath"
	"testing"
)

func TestCandidateSaveRequiresVersionWhenPackSharesBuiltInStyleID(t *testing.T) {
	root := t.TempDir()
	projectItem := project{ID: "project-style-pack-collision", Name: "Style Pack Collision", Mode: "code", Renderer: "browser-code", CreatedAt: now(), UpdatedAt: now()}
	writeCreativeTestJSON(t, filepath.Join(root, metadataDir, projectDir, projectItem.ID, "project.json"), projectItem)
	writeAssetPackFixture(t, root)
	packPath := filepath.Join(root, "asset-packs", "demo", assetPackManifestName)
	var pack assetPack
	if err := readJSON(packPath, &pack); err != nil {
		t.Fatal(err)
	}
	pack.ID = "tech-blue"
	if err := writeJSON(packPath, pack); err != nil {
		t.Fatal(err)
	}
	base := requestInput{WorkspaceRoot: root, ProjectID: projectItem.ID, CandidateType: "style_pack", BaseStyleID: "tech-blue", Changes: map[string]any{"x": true}, Evidence: []any{"evidence"}}
	if _, rpcErr := candidateSave(base); rpcErr == nil {
		t.Fatal("ambiguous style/pack ID must require an explicit version")
	}
	base.BaseStyleVersion = "1.0.0"
	if _, rpcErr := candidateSave(base); rpcErr != nil {
		t.Fatalf("exact pack version should resolve the collision: %v", rpcErr)
	}
}
