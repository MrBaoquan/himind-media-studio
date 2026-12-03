package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"himind-plugin/media-workbench/internal/himindjsonrpc"
)

func shotResourceProposalFixture(t *testing.T, root string) (creativePackage, reusableAsset) {
	t.Helper()
	item := seedShotCreative(t, root)
	sourceRef := "src-shot-resource-proposal"
	asset, packagePath, packageSHA256 := reusableAssetPayloadFixture(t, root, sourceRef)
	packPath := filepath.Join(root, "asset-packs", "demo", "asset-pack.json")
	var pack assetPack
	if err := readJSON(packPath, &pack); err != nil {
		t.Fatal(err)
	}
	for i := range pack.Resources {
		if pack.Resources[i].ID == "preview" {
			pack.Resources[i].SourceManifestRefs = []string{sourceRef}
		}
	}
	if err := writeJSON(packPath, pack); err != nil {
		t.Fatal(err)
	}
	repackaged, repackErr := assetPackPackage(requestInput{WorkspaceRoot: root, PackID: "demo", Version: "1.0.0", Output: "dist/demo.hmpack"})
	if repackErr != nil {
		t.Fatal(repackErr)
	}
	packageSHA256 = repackaged.(map[string]any)["package_sha256"].(string)
	if bound := bindReusableAssetFixtureWithResources(t, root, asset, packagePath, packageSHA256, []string{"preview"}).(map[string]any); bound["state"] != "bound" {
		t.Fatalf("payload binding failed: %#v", bound)
	}
	addReusableAssetTargetProject(t, root, "project-2")
	if materialized, matErr := reusableAssetMaterialize(requestInput{WorkspaceRoot: root, ProjectID: "project-2", AssetID: asset.ID, Version: asset.Version}); matErr != nil || materialized.(map[string]any)["state"] != "materialized" {
		t.Fatalf("materialize failed: %#v err=%v", materialized, matErr)
	}
	return item, asset
}

func TestShotResourceProposalCreateAndApply(t *testing.T) {
	for _, selectedTakeID := range []string{"", "existing-take"} {
		name := "keeps empty selection empty"
		if selectedTakeID != "" {
			name = "preserves existing selection"
		}
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			item, asset := shotResourceProposalFixture(t, root)
			if selectedTakeID != "" {
				storyboard := asMap(item.Storyboard)
				shots := asMapSlice(storyboard["shots"])
				shots[0]["selected_take_id"] = selectedTakeID
				shots[0]["takes"] = []any{map[string]any{"id": selectedTakeID, "status": "selected"}}
				storyboard["shots"] = anyMapSlice(shots)
				item.Storyboard = storyboard
				if err := writeCreative(root, &item); err != nil {
					t.Fatal(err)
				}
			}
			created, rpcErr := handle(himindjsonrpc.Request{Method: "media.workbench.shot.proposal.create", Params: mustJSON(t, map[string]any{
				"workspace_root": root, "creative_id": item.ID,
				"shot_id": "shot1", "project_id": "project-2", "asset_id": asset.ID, "resource_id": "preview", "version": asset.Version,
				"source_context": map[string]any{"model": "test-model", "run_id": "42"},
			})})
			if rpcErr != nil {
				t.Fatal(rpcErr)
			}
			createPayload := created.(map[string]any)
			if createPayload["state"] != "pending_confirmation" {
				t.Fatalf("expected pending proposal: %#v", createPayload)
			}
			proposal := createPayload["proposal"].(map[string]any)
			if asString(proposal["schema"]) != "himind.video.agent-shot-resource-proposal.v1" || asString(proposal["intent"]) != "link_reusable_asset" {
				t.Fatalf("unexpected proposal schema: %#v", proposal)
			}
			proposalID := asString(proposal["proposal_id"])

			applied, rpcErr := handle(himindjsonrpc.Request{Method: "media.workbench.shot.proposal.apply", Params: mustJSON(t, map[string]any{
				"workspace_root": root, "creative_id": item.ID, "proposal_id": proposalID,
				"confirmation_token": asString(proposal["confirmation_token"]),
				"shot_id":            "shot1", "project_id": "project-2", "asset_id": asset.ID, "resource_id": "preview", "version": asset.Version,
				"use_record_sha256": asString(proposal["use_record_sha256"]),
			})})
			if rpcErr != nil {
				t.Fatal(rpcErr)
			}
			applyPayload := applied.(map[string]any)
			if applyPayload["state"] != "applied" {
				t.Fatalf("unexpected apply result: %#v", applyPayload)
			}
			if appliedProposal := applyPayload["proposal"].(map[string]any); asString(appliedProposal["status"]) != "applied" {
				t.Fatalf("proposal status should be applied: %#v", appliedProposal)
			}
			result := applyPayload["result"].(map[string]any)
			if result["state"] != "attached" {
				t.Fatalf("proposal application should attach resource: %#v", result)
			}
			loaded, err := loadCreative(root, item.ID)
			if err != nil {
				t.Fatal(err)
			}
			shots := asMapSlice(asMap(loaded.Storyboard)["shots"])
			wantTakeCount := 1
			if selectedTakeID != "" {
				wantTakeCount = 2
			}
			if len(shots) != 1 || len(asMapSlice(shots[0]["takes"])) != wantTakeCount {
				t.Fatalf("unexpected shot takes after proposal: %#v", shots)
			}
			if got := asString(shots[0]["selected_take_id"]); got != selectedTakeID {
				t.Fatalf("proposal changed selected take: got %q want %q", got, selectedTakeID)
			}
			undone, rpcErr := handle(himindjsonrpc.Request{Method: "media.workbench.atelier.proposal.undo", Params: mustJSON(t, map[string]any{
				"workspace_root": root, "creative_id": item.ID, "proposal_id": proposalID,
			})})
			if rpcErr != nil {
				t.Fatal(rpcErr)
			}
			if undone.(map[string]any)["state"] != "undone" || asString(asMap(undone.(map[string]any)["proposal"])["status"]) != "undone" {
				t.Fatalf("resource proposal should be undone: %#v", undone)
			}
			loaded, err = loadCreative(root, item.ID)
			if err != nil {
				t.Fatal(err)
			}
			shots = asMapSlice(asMap(loaded.Storyboard)["shots"])
			baseTakeCount := 0
			if selectedTakeID != "" {
				baseTakeCount = 1
			}
			if len(asMapSlice(shots[0]["takes"])) != baseTakeCount {
				t.Fatalf("undo should remove the proposal-added take: %#v", shots)
			}
			if got := asString(shots[0]["selected_take_id"]); got != selectedTakeID {
				t.Fatalf("undo changed selected take: got %q want %q", got, selectedTakeID)
			}
		})
	}
}

func TestShotResourceProposalRejectsAgentConfirmedBy(t *testing.T) {
	root := t.TempDir()
	item, asset := shotResourceProposalFixture(t, root)
	creativePath := filepath.Join(creativeRoot(root, item.ID), "creative.json")
	before, err := os.ReadFile(creativePath)
	if err != nil {
		t.Fatal(err)
	}
	_, rpcErr := handle(himindjsonrpc.Request{Method: "media.workbench.shot.proposal.create", Params: mustJSON(t, map[string]any{
		"workspace_root": root, "creative_id": item.ID,
		"shot_id": "shot1", "project_id": "project-2", "asset_id": asset.ID, "resource_id": "preview", "version": asset.Version,
		"confirmed_by": "agent",
	})})
	if rpcErr == nil || !strings.Contains(rpcErr.Message, "confirmed_by is reserved") {
		t.Fatalf("agent confirmed_by should be rejected: %#v", rpcErr)
	}
	after, err := os.ReadFile(creativePath)
	if err != nil {
		t.Fatal(err)
	}
	if string(before) != string(after) {
		t.Fatal("rejected proposal must not modify creative")
	}
}
