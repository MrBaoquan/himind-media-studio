package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"himind-plugin/media-workbench/internal/himindjsonrpc"
)

func shotResourceLinkFixture(t *testing.T, root string) (creativePackage, reusableAsset) {
	t.Helper()
	item := seedShotCreative(t, root)
	sourceRef := "src-shot-resource-test"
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

func callShotResourceLink(t *testing.T, root, creativeID, shotID, projectID, assetID, version, resourceID, action, confirmedBy string, revision int, updatedAT ...string) (map[string]any, *himindjsonrpc.Error) {
	t.Helper()
	input := map[string]any{
		"workspace_root": root, "creative_id": creativeID, "shot_id": shotID, "project_id": projectID,
		"asset_id": assetID, "version": version, "resource_id": resourceID,
		"resource_action": action, "confirmed_by": confirmedBy,
	}
	if len(updatedAT) > 0 {
		input["expected_updated_at"] = updatedAT[0]
	}
	result, rpcErr := handle(himindjsonrpc.Request{Method: "media.workbench.shot.resource.link", Params: mustJSON(t, input)})
	if rpcErr != nil {
		return nil, rpcErr
	}
	return result.(map[string]any), nil
}

func TestShotResourceLinkAttachAndIdempotent(t *testing.T) {
	root := t.TempDir()
	item, asset := shotResourceLinkFixture(t, root)
	result, rpcErr := callShotResourceLink(t, root, item.ID, "shot1", "project-2", asset.ID, asset.Version, "preview", "attach", "user", item.Revision)
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	if result["state"] != "attached" || result["changed"] != true {
		t.Fatalf("unexpected attach: %#v", result)
	}
	updated := result["creative"].(creativePackage)
	if updated.Revision != item.Revision+1 {
		t.Fatalf("attach should add one revision: %d -> %d", item.Revision, updated.Revision)
	}
	shots := asMapSlice(asMap(updated.Storyboard)["shots"])
	if len(shots) != 1 || len(asMapSlice(shots[0]["takes"])) != 1 {
		t.Fatalf("shot did not receive a take: %#v", shots)
	}
	take := asMapSlice(shots[0]["takes"])[0]
	manifest := asMap(take["generation_manifest"])
	if asString(manifest["source"]) != "reusable_asset" || asString(manifest["asset_id"]) != asset.ID || asString(manifest["resource_id"]) != "preview" {
		t.Fatalf("take manifest lost resource identity: %#v", manifest)
	}
	if asString(shots[0]["selected_take_id"]) != asString(take["id"]) && asString(take["status"]) != "selected" {
		t.Fatalf("resource take identity mismatch: shot=%#v take=%#v", shots[0], take)
	}
	again, rpcErr := callShotResourceLink(t, root, item.ID, "shot1", "project-2", asset.ID, asset.Version, "preview", "attach", "user", updated.Revision)
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	if again["state"] != "unchanged" || again["changed"] != false {
		t.Fatalf("repeat attach should be unchanged: %#v", again)
	}
	if unchanged := again["creative"].(creativePackage); unchanged.Revision != updated.Revision {
		t.Fatalf("unchanged attach must not bump revision: %d", unchanged.Revision)
	}
}

func TestShotResourceLinkRejectsInvalidConfirmationAndUnknownResource(t *testing.T) {
	root := t.TempDir()
	item, asset := shotResourceLinkFixture(t, root)
	creativePath := filepath.Join(creativeRoot(root, item.ID), "creative.json")
	before, err := os.ReadFile(creativePath)
	if err != nil {
		t.Fatal(err)
	}
	_, rpcErr := callShotResourceLink(t, root, item.ID, "shot1", "project-2", asset.ID, asset.Version, "preview", "attach", "agent", item.Revision)
	if rpcErr == nil || !strings.Contains(rpcErr.Message, "confirmed_by must be user") {
		t.Fatalf("agent confirmation must be rejected: %#v", rpcErr)
	}
	_, rpcErr = callShotResourceLink(t, root, item.ID, "shot1", "project-2", asset.ID, asset.Version, "missing-resource", "attach", "user", item.Revision)
	if rpcErr == nil || !strings.Contains(rpcErr.Message, "resource not found") {
		t.Fatalf("unknown resource must be rejected: %#v", rpcErr)
	}
	after, err := os.ReadFile(creativePath)
	if err != nil {
		t.Fatal(err)
	}
	if string(before) != string(after) {
		t.Fatal("rejected resource links must not modify the creative")
	}
}

func TestShotResourceLinkRejectsStaleCreativeSnapshot(t *testing.T) {
	root := t.TempDir()
	item, asset := shotResourceLinkFixture(t, root)
	loaded, err := loadCreative(root, item.ID)
	if err != nil {
		t.Fatal(err)
	}
	loaded.Revision++
	if err := writeCreative(root, &loaded); err != nil {
		t.Fatal(err)
	}
	_, rpcErr := callShotResourceLink(t, root, item.ID, "shot1", "project-2", asset.ID, asset.Version, "preview", "attach", "user", item.Revision, item.UpdatedAt)
	if rpcErr == nil || !strings.Contains(rpcErr.Message, "creative was changed") {
		t.Fatalf("stale snapshot should be rejected: %#v", rpcErr)
	}
}
