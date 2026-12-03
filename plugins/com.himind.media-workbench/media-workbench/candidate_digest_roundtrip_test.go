package main

import (
	"path/filepath"
	"testing"
)

func TestCandidatePromotionDigestSurvivesJSONRoundTrip(t *testing.T) {
	root := t.TempDir()
	item := seedCandidateForPromotion(t, root)
	writeAssetPackFixture(t, root)
	item.Changes = map[string]any{"timeline_revision": 1, "duration": 34.0, "audio": false}
	item.Evidence = []any{
		map[string]any{"kind": "visual-qa", "report": map[string]any{
			"metrics": map[string]any{"frames": 1020, "width": 1080, "duration": 34.0, "audio": false},
			"checks":  []visualCheck{{ID: "frames", Status: "passed", Level: "error", Detail: "1020 帧"}},
		}},
	}
	writeCreativeTestJSON(t, filepath.Join(root, metadataDir, "candidates", item.ID+".json"), item)
	result, rpcErr := candidatePromote(requestInput{
		WorkspaceRoot: root, CandidateID: item.ID, Version: "1.0.0",
		Value: map[string]any{
			"license": "original", "approved_by": "local-user", "golden": []any{},
			"rights_basis": "creator_owned",
			"permissions":  map[string]any{sourcePermissionCrossProject: "allowed", sourcePermissionPublicOutput: "unknown", sourcePermissionRedistribution: "unknown"},
			"qa":           map[string]any{"passed": true, "metrics": map[string]any{"frames": 1020, "duration": 34.0}, "checks": []visualCheck{{ID: "frames", Status: "passed"}}},
			"contract":     map[string]any{"schema": reusableAssetPackContractSchema, "pack_id": "demo", "version": "1.0.0"},
		},
	})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	promoted := result.(map[string]any)
	if promoted["state"] != "promoted" {
		t.Fatalf("fixture promotion failed: %#v", promoted)
	}
	asset := promoted["asset"].(reusableAsset)
	path, err := reusableAssetFile(root, asset.ID, asset.Version)
	if err != nil {
		t.Fatal(err)
	}
	var persisted reusableAsset
	if err := readJSON(path, &persisted); err != nil {
		t.Fatal(err)
	}
	if got := reusableAssetDigest(persisted); got != asset.SHA256 {
		t.Fatalf("digest changed across JSON round trip: promoted=%s persisted=%s", asset.SHA256, got)
	}
	if _, problem := readReusableAsset(root, asset.ID, asset.Version); problem != nil {
		t.Fatalf("persisted asset should validate: %#v", problem)
	}
}
