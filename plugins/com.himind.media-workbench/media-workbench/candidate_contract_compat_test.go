package main

import "testing"

func TestCandidatePromoteAllowsGenericContractWithoutPackID(t *testing.T) {
	root := t.TempDir()
	item := seedCandidateForPromotion(t, root)
	result, rpcErr := candidatePromote(requestInput{
		WorkspaceRoot: root, CandidateID: item.ID, Version: "1.0.0",
		Value: map[string]any{
			"license": "MIT", "rights_basis": "creator_owned",
			"permissions": map[string]any{sourcePermissionCrossProject: "allowed"},
			"qa":          map[string]any{"passed": true},
			"contract":    map[string]any{"schema": "himind.style-profile.v1", "version": "1.0.0"},
		},
	})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	payload := result.(map[string]any)
	if payload["state"] != "promoted" {
		t.Fatalf("generic non-pack contract must remain compatible: %#v", payload)
	}
}
