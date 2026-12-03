package main

import (
	"os"
	"path/filepath"
	"testing"
)

func promoteReusableAssetForTest(t *testing.T, root string) reusableAsset {
	t.Helper()
	seedCandidateForPromotion(t, root)
	result, rpcErr := candidatePromote(requestInput{
		WorkspaceRoot: root, CandidateID: "candidate-1", Version: "1.2.3",
		Value: map[string]any{
			"license": "MIT", "rights_basis": "creator_owned",
			"permissions": map[string]any{sourcePermissionCrossProject: "allowed"},
			"qa":          map[string]any{"passed": true, "checks": []any{"visual", "timing"}},
		},
	})
	if rpcErr != nil {
		t.Fatalf("candidate promotion failed: %v", rpcErr)
	}
	payload := result.(map[string]any)
	if payload["state"] != "promoted" {
		t.Fatalf("candidate promotion state: %#v", payload)
	}
	return payload["asset"].(reusableAsset)
}

func addReusableAssetTargetProject(t *testing.T, root, id string) {
	t.Helper()
	item := project{ID: id, Name: "Reuse Target", Mode: "code", Renderer: "browser-code", CreatedAt: now(), UpdatedAt: now()}
	writeCreativeTestJSON(t, filepath.Join(root, metadataDir, projectDir, id, "project.json"), item)
}

func reusableAssetBlockerCodes(result any) map[string]bool {
	payload := result.(map[string]any)
	codes := map[string]bool{}
	for _, blocker := range payload["blockers"].([]map[string]any) {
		codes[asString(blocker["code"])] = true
	}
	return codes
}

func TestReusableAssetListAndResolveAcrossProjects(t *testing.T) {
	root := t.TempDir()
	asset := promoteReusableAssetForTest(t, root)
	addReusableAssetTargetProject(t, root, "project-2")

	listed, rpcErr := reusableAssetList(requestInput{WorkspaceRoot: root})
	if rpcErr != nil {
		t.Fatalf("list reusable assets: %v", rpcErr)
	}
	listPayload := listed.(map[string]any)
	items := listPayload["items"].([]reusableAsset)
	if listPayload["state"] != "listed" || len(items) != 1 || items[0].ID != asset.ID || listPayload["total"] != 1 {
		t.Fatalf("unexpected asset listing: %#v", listPayload)
	}
	if len(listPayload["issues"].([]map[string]any)) != 0 {
		t.Fatalf("valid asset should not produce list issues: %#v", listPayload["issues"])
	}
	filtered, rpcErr := reusableAssetList(requestInput{WorkspaceRoot: root, TypeFilter: "quality_rule"})
	if rpcErr != nil || filtered.(map[string]any)["total"] != 0 {
		t.Fatalf("candidate type filter failed: result=%#v err=%v", filtered, rpcErr)
	}

	for _, target := range []struct {
		id    string
		scope string
	}{
		{id: "project-1", scope: "same_project"},
		{id: "project-2", scope: "cross_project"},
	} {
		resolved, resolveErr := reusableAssetResolve(requestInput{
			WorkspaceRoot: root, AssetID: asset.ID, Version: asset.Version, ProjectID: target.id,
		})
		if resolveErr != nil {
			t.Fatalf("resolve for %s: %v", target.id, resolveErr)
		}
		payload := resolved.(map[string]any)
		if payload["state"] != "resolved" || payload["scope"] != target.scope || payload["integrity"] != "verified" || payload["payload_state"] != "metadata_only" {
			t.Fatalf("unexpected resolved asset for %s: %#v", target.id, payload)
		}
		resolvedAsset := payload["asset"].(reusableAsset)
		if resolvedAsset.SourceProjectID != "project-1" || resolvedAsset.Rights["basis"] != "creator_owned" || len(resolvedAsset.Evidence) == 0 || len(resolvedAsset.QA) == 0 {
			t.Fatalf("asset lineage was not preserved: %#v", resolvedAsset)
		}
	}
}

func TestReusableAssetResolveBlocksMissingOrDeniedCrossProjectPermission(t *testing.T) {
	for _, state := range []string{"unknown", "denied"} {
		t.Run(state, func(t *testing.T) {
			root := t.TempDir()
			asset := promoteReusableAssetForTest(t, root)
			addReusableAssetTargetProject(t, root, "project-2")
			assetPermissions := asMap(asset.Rights["permissions"])
			assetPermissions[sourcePermissionCrossProject] = state
			asset.SHA256 = reusableAssetDigest(asset)
			path, err := reusableAssetFile(root, asset.ID, asset.Version)
			if err != nil {
				t.Fatal(err)
			}
			if err := writeJSON(path, asset); err != nil {
				t.Fatal(err)
			}

			result, rpcErr := reusableAssetResolve(requestInput{
				WorkspaceRoot: root, AssetID: asset.ID, Version: asset.Version, ProjectID: "project-2",
			})
			if rpcErr != nil {
				t.Fatal(rpcErr)
			}
			want := "REUSABLE_ASSET_CROSS_PROJECT_PERMISSION_MISSING"
			if state == "denied" {
				want = "REUSABLE_ASSET_CROSS_PROJECT_PERMISSION_DENIED"
			}
			if payload := result.(map[string]any); payload["state"] != "blocked" || !reusableAssetBlockerCodes(result)[want] {
				t.Fatalf("cross-project %s permission must block: %#v", state, result)
			}
		})
	}
}

func TestReusableAssetResolveReportsMissingVersion(t *testing.T) {
	root := t.TempDir()
	asset := promoteReusableAssetForTest(t, root)
	result, rpcErr := reusableAssetResolve(requestInput{
		WorkspaceRoot: root, AssetID: asset.ID, Version: "9.9.9", ProjectID: "project-1",
	})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	if payload := result.(map[string]any); payload["state"] != "blocked" || !reusableAssetBlockerCodes(result)["REUSABLE_ASSET_NOT_FOUND"] {
		t.Fatalf("unknown asset version must be reported as not found: %#v", result)
	}
}

func TestReusableAssetResolveRejectsTamperingAndUnapprovedStatus(t *testing.T) {
	t.Run("tampered_digest", func(t *testing.T) {
		root := t.TempDir()
		asset := promoteReusableAssetForTest(t, root)
		addReusableAssetTargetProject(t, root, "project-2")
		asset.Changes["motion"] = "changed after approval"
		path, err := reusableAssetFile(root, asset.ID, asset.Version)
		if err != nil {
			t.Fatal(err)
		}
		if err := writeJSON(path, asset); err != nil {
			t.Fatal(err)
		}

		listed, rpcErr := reusableAssetList(requestInput{WorkspaceRoot: root})
		if rpcErr != nil {
			t.Fatal(rpcErr)
		}
		listPayload := listed.(map[string]any)
		if listPayload["total"] != 0 || !reusableAssetBlockerCodes(map[string]any{"blockers": []map[string]any{listPayload["issues"].([]map[string]any)[0]["blocker"].(map[string]any)}})["REUSABLE_ASSET_DIGEST_MISMATCH"] {
			t.Fatalf("tampered asset must be excluded and reported: %#v", listPayload)
		}
		resolved, resolveErr := reusableAssetResolve(requestInput{
			WorkspaceRoot: root, AssetID: asset.ID, Version: asset.Version, ProjectID: "project-2",
		})
		if resolveErr != nil || !reusableAssetBlockerCodes(resolved)["REUSABLE_ASSET_DIGEST_MISMATCH"] {
			t.Fatalf("tampered asset must not resolve: result=%#v err=%v", resolved, resolveErr)
		}
	})

	t.Run("unapproved", func(t *testing.T) {
		root := t.TempDir()
		asset := promoteReusableAssetForTest(t, root)
		asset.Status = "proposed"
		asset.SHA256 = reusableAssetDigest(asset)
		path, err := reusableAssetFile(root, asset.ID, asset.Version)
		if err != nil {
			t.Fatal(err)
		}
		if err := writeJSON(path, asset); err != nil {
			t.Fatal(err)
		}
		result, rpcErr := reusableAssetResolve(requestInput{
			WorkspaceRoot: root, AssetID: asset.ID, Version: asset.Version, ProjectID: "project-1",
		})
		if rpcErr != nil || !reusableAssetBlockerCodes(result)["REUSABLE_ASSET_NOT_APPROVED"] {
			t.Fatalf("unapproved asset must not resolve: result=%#v err=%v", result, rpcErr)
		}
	})

	t.Run("qa_not_passed", func(t *testing.T) {
		root := t.TempDir()
		asset := promoteReusableAssetForTest(t, root)
		asset.QA["passed"] = "true"
		asset.SHA256 = reusableAssetDigest(asset)
		path, err := reusableAssetFile(root, asset.ID, asset.Version)
		if err != nil {
			t.Fatal(err)
		}
		if err := writeJSON(path, asset); err != nil {
			t.Fatal(err)
		}
		result, rpcErr := reusableAssetResolve(requestInput{
			WorkspaceRoot: root, AssetID: asset.ID, Version: asset.Version, ProjectID: "project-1",
		})
		if rpcErr != nil || !reusableAssetBlockerCodes(result)["REUSABLE_ASSET_QA_NOT_PASSED"] {
			t.Fatalf("asset without an explicit passed QA result must not resolve: result=%#v err=%v", result, rpcErr)
		}
	})
}

func TestReusableAssetResolveRechecksSourceRights(t *testing.T) {
	root := t.TempDir()
	item := seedCandidateForPromotion(t, root)
	ref := "src-reusable-source"
	manifest := validSourceManifestDoc()
	manifestRights := asMap(manifest["rights"])
	manifestRights["status"] = "verified"
	manifestRights["permissions"] = map[string]any{
		sourcePermissionDraftUse: "allowed", sourcePermissionCrossProject: "allowed",
	}
	manifestPath, err := atelierSourceManifestPath(root, ref)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(manifestPath), 0755); err != nil {
		t.Fatal(err)
	}
	if err := writeJSON(manifestPath, manifest); err != nil {
		t.Fatal(err)
	}
	item.SourceManifestRefs = []string{ref}
	writeCreativeTestJSON(t, filepath.Join(root, metadataDir, "candidates", item.ID+".json"), item)
	result, rpcErr := candidatePromote(requestInput{
		WorkspaceRoot: root, CandidateID: item.ID, Version: "1.2.3",
		Value: map[string]any{
			"license": "MIT", "rights_basis": "source_manifests",
			"permissions": map[string]any{sourcePermissionCrossProject: "allowed"},
			"qa":          map[string]any{"passed": true, "checks": []any{"visual"}},
		},
	})
	if rpcErr != nil || result.(map[string]any)["state"] != "promoted" {
		t.Fatalf("source-backed promotion failed: result=%#v err=%v", result, rpcErr)
	}
	asset := result.(map[string]any)["asset"].(reusableAsset)
	addReusableAssetTargetProject(t, root, "project-2")

	manifestRights["permissions"] = map[string]any{
		sourcePermissionDraftUse: "allowed", sourcePermissionCrossProject: "denied",
	}
	if err := writeJSON(manifestPath, manifest); err != nil {
		t.Fatal(err)
	}
	resolved, resolveErr := reusableAssetResolve(requestInput{
		WorkspaceRoot: root, AssetID: asset.ID, Version: asset.Version, ProjectID: "project-2",
	})
	if resolveErr != nil || !issueCodes(reusableAssetBlockerCodesToMaps(resolved))["SOURCE_RIGHTS_SCOPE_NOT_ALLOWED"] {
		t.Fatalf("revoked source scope must block reuse: result=%#v err=%v", resolved, resolveErr)
	}
}

func reusableAssetBlockerCodesToMaps(result any) []map[string]any {
	payload := result.(map[string]any)
	return payload["blockers"].([]map[string]any)
}

func TestCandidatePromoteRejectsUnsafeAssetVersion(t *testing.T) {
	root := t.TempDir()
	seedCandidateForPromotion(t, root)
	_, rpcErr := candidatePromote(requestInput{
		WorkspaceRoot: root, CandidateID: "candidate-1", Version: "../escape",
		Value: map[string]any{
			"license": "MIT", "rights_basis": "creator_owned",
			"permissions": map[string]any{sourcePermissionCrossProject: "allowed"},
			"qa":          map[string]any{"passed": true},
		},
	})
	if rpcErr == nil {
		t.Fatal("path-like asset version must be rejected")
	}
	if _, err := os.Stat(filepath.Join(root, metadataDir, "library", "assets")); !os.IsNotExist(err) {
		t.Fatalf("unsafe version must not create an asset path: %v", err)
	}
}
