package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func reusableAssetPayloadFixture(t *testing.T, root, sourceRef string) (reusableAsset, string, string) {
	t.Helper()
	writeAssetPackFixture(t, root)
	if sourceRef != "" {
		packPath := filepath.Join(root, "asset-packs", "demo", assetPackManifestName)
		var pack assetPack
		if err := readJSON(packPath, &pack); err != nil {
			t.Fatal(err)
		}
		for i := range pack.Resources {
			if pack.Resources[i].ID == "template" {
				pack.Resources[i].SourceManifestRefs = []string{sourceRef}
			}
		}
		if err := writeJSON(packPath, pack); err != nil {
			t.Fatal(err)
		}
		manifest := validSourceManifestDoc()
		manifest["asset_id"] = sourceRef
		rights := asMap(manifest["rights"])
		rights["status"] = "verified"
		rights["permissions"] = map[string]any{
			sourcePermissionDraftUse: "allowed", sourcePermissionCrossProject: "allowed",
			sourcePermissionRedistribution: "allowed",
		}
		manifestPath, err := atelierSourceManifestPath(root, sourceRef)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Dir(manifestPath), 0755); err != nil {
			t.Fatal(err)
		}
		if err := writeJSON(manifestPath, manifest); err != nil {
			t.Fatal(err)
		}
	}

	var asset reusableAsset
	if sourceRef == "" {
		asset = promoteReusableAssetForTest(t, root)
	} else {
		candidate := seedCandidateForPromotion(t, root)
		candidate.SourceManifestRefs = []string{sourceRef}
		if err := writeJSON(filepath.Join(root, metadataDir, "candidates", candidate.ID+".json"), candidate); err != nil {
			t.Fatal(err)
		}
		result, rpcErr := candidatePromote(requestInput{
			WorkspaceRoot: root, CandidateID: candidate.ID, Version: "1.2.3",
			Value: map[string]any{
				"license": "MIT", "rights_basis": "source_manifests",
				"permissions": map[string]any{sourcePermissionCrossProject: "allowed"},
				"qa":          map[string]any{"passed": true, "checks": []any{"visual"}},
			},
		})
		if rpcErr != nil || result.(map[string]any)["state"] != "promoted" {
			t.Fatalf("source-backed candidate promotion failed: result=%#v err=%v", result, rpcErr)
		}
		asset = result.(map[string]any)["asset"].(reusableAsset)
	}

	packaged, rpcErr := assetPackPackage(requestInput{WorkspaceRoot: root, PackID: "demo", Version: "1.0.0", Output: "dist/demo.hmpack"})
	if rpcErr != nil || packaged.(map[string]any)["valid"] != true {
		t.Fatalf("asset package failed: result=%#v err=%v", packaged, rpcErr)
	}
	return asset, packaged.(map[string]any)["package_path"].(string), packaged.(map[string]any)["package_sha256"].(string)
}

func bindReusableAssetFixture(t *testing.T, root string, asset reusableAsset, packagePath, packageSHA256 string) any {
	t.Helper()
	return bindReusableAssetFixtureWithResources(t, root, asset, packagePath, packageSHA256, []string{"template"})
}

func bindReusableAssetFixtureWithResources(t *testing.T, root string, asset reusableAsset, packagePath, packageSHA256 string, resourceIDs []string) any {
	t.Helper()
	relativePackagePath, err := filepath.Rel(root, packagePath)
	if err != nil {
		t.Fatal(err)
	}
	result, rpcErr := reusableAssetPayloadBind(requestInput{
		WorkspaceRoot: root, AssetID: asset.ID, Version: asset.Version,
		PackagePath: filepath.ToSlash(relativePackagePath), PackageSHA256: packageSHA256,
		ResourceIDs: resourceIDs,
	})
	if rpcErr != nil {
		t.Fatalf("payload bind returned RPC error: %v", rpcErr)
	}
	return result
}

func rewriteReusableAssetPackContract(t *testing.T, root string, asset reusableAsset, packID, packVersion string) reusableAsset {
	t.Helper()
	asset.Contract = map[string]any{
		"schema":  reusableAssetPackContractSchema,
		"pack_id": packID,
		"version": packVersion,
	}
	asset.SHA256 = reusableAssetDigest(asset)
	path, err := reusableAssetFile(root, asset.ID, asset.Version)
	if err != nil {
		t.Fatal(err)
	}
	if err := writeJSON(path, asset); err != nil {
		t.Fatal(err)
	}
	return asset
}

func TestReusableAssetPayloadBindAndResolve(t *testing.T) {
	root := t.TempDir()
	asset, packagePath, packageSHA256 := reusableAssetPayloadFixture(t, root, "")
	addReusableAssetTargetProject(t, root, "project-2")

	bound := bindReusableAssetFixture(t, root, asset, packagePath, packageSHA256).(map[string]any)
	if bound["state"] != "bound" || bound["payload_state"] != "package_available" || bound["copied"] != false {
		t.Fatalf("unexpected payload bind result: %#v", bound)
	}
	binding := bound["binding"].(reusableAssetPayloadBinding)
	if binding.PackID != "demo" || binding.PackVersion != "1.0.0" || len(binding.Resources) != 1 || binding.Resources[0].ID != "template" {
		t.Fatalf("binding must identify the exact package and selected resource: %#v", binding)
	}
	if len(binding.Resources[0].Files) == 0 {
		t.Fatal("binding must retain the package manifest files for its resource")
	}

	resolved, rpcErr := reusableAssetResolve(requestInput{WorkspaceRoot: root, AssetID: asset.ID, Version: asset.Version, ProjectID: "project-2"})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	payload := resolved.(map[string]any)
	if payload["state"] != "resolved" || payload["payload_state"] != "package_available" {
		t.Fatalf("expected verified package availability without materialization: %#v", payload)
	}
	resolvedBinding := payload["payload"].(*reusableAssetPayloadBinding)
	if resolvedBinding.PackageSHA256 != packageSHA256 || resolvedBinding.PackagePath != "dist/demo.hmpack" {
		t.Fatalf("resolved binding must preserve the package identity: %#v", resolvedBinding)
	}
	if fileExists(filepath.Join(root, "project-2", "render.mjs")) {
		t.Fatal("payload resolution must not copy package files into the target project")
	}

	alreadyBound := bindReusableAssetFixture(t, root, asset, packagePath, packageSHA256).(map[string]any)
	if alreadyBound["state"] != "already_bound" {
		t.Fatalf("repeating the same immutable binding should be idempotent: %#v", alreadyBound)
	}
	canonicalizedPath, rpcErr := reusableAssetPayloadBind(requestInput{
		WorkspaceRoot: root, AssetID: asset.ID, Version: asset.Version,
		PackagePath: filepath.Join("dist", ".", "demo.hmpack"), PackageSHA256: packageSHA256,
		ResourceIDs: []string{"template"},
	})
	if rpcErr != nil || canonicalizedPath.(map[string]any)["state"] != "already_bound" {
		t.Fatalf("equivalent workspace-relative paths must resolve to the existing immutable binding: result=%#v err=%v", canonicalizedPath, rpcErr)
	}
}

func TestReusableAssetPayloadBindRejectsMissingDigestAndResource(t *testing.T) {
	for _, test := range []struct {
		name          string
		resourceIDs   []string
		packageSHA256 string
		removePackage bool
		wantCode      string
	}{
		{name: "digest mismatch", resourceIDs: []string{"template"}, packageSHA256: strings.Repeat("0", 64), wantCode: "REUSABLE_ASSET_PAYLOAD_PACKAGE_DIGEST_MISMATCH"},
		{name: "unknown resource", resourceIDs: []string{"missing"}, wantCode: "REUSABLE_ASSET_PAYLOAD_RESOURCE_NOT_FOUND"},
		{name: "missing package", resourceIDs: []string{"template"}, removePackage: true, wantCode: "REUSABLE_ASSET_PAYLOAD_PACKAGE_UNAVAILABLE"},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := t.TempDir()
			asset, packagePath, packageSHA256 := reusableAssetPayloadFixture(t, root, "")
			if test.removePackage {
				if err := os.Remove(packagePath); err != nil {
					t.Fatal(err)
				}
			}
			relativePackagePath, err := filepath.Rel(root, packagePath)
			if err != nil {
				t.Fatal(err)
			}
			if test.packageSHA256 != "" {
				packageSHA256 = test.packageSHA256
			}
			result, rpcErr := reusableAssetPayloadBind(requestInput{
				WorkspaceRoot: root, AssetID: asset.ID, Version: asset.Version,
				PackagePath: filepath.ToSlash(relativePackagePath), PackageSHA256: packageSHA256,
				ResourceIDs: test.resourceIDs,
			})
			if rpcErr != nil || !reusableAssetBlockerCodes(result)[test.wantCode] {
				t.Fatalf("expected blocker %s, result=%#v err=%v", test.wantCode, result, rpcErr)
			}
			bindingPath, err := reusableAssetPayloadBindingPath(root, asset.ID, asset.Version)
			if err != nil {
				t.Fatal(err)
			}
			if fileExists(bindingPath) {
				t.Fatal("invalid binding input must not persist a sidecar")
			}
		})
	}
}

func TestReusableAssetPayloadBindRejectsPackContractIdentityMismatch(t *testing.T) {
	for _, test := range []struct {
		name        string
		packID      string
		packVersion string
		wantCode    string
	}{
		{name: "pack ID mismatch", packID: "different-pack", packVersion: "1.0.0", wantCode: "REUSABLE_ASSET_PACK_CONTRACT_IDENTITY_MISMATCH"},
		{name: "pack version mismatch", packID: "demo", packVersion: "2.0.0", wantCode: "REUSABLE_ASSET_PACK_CONTRACT_IDENTITY_MISMATCH"},
		{name: "incomplete contract", packID: "demo", packVersion: "", wantCode: "REUSABLE_ASSET_PACK_CONTRACT_INVALID"},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := t.TempDir()
			asset, packagePath, packageSHA256 := reusableAssetPayloadFixture(t, root, "")
			rewriteReusableAssetPackContract(t, root, asset, test.packID, test.packVersion)
			result := bindReusableAssetFixture(t, root, asset, packagePath, packageSHA256)
			if !reusableAssetBlockerCodes(result)[test.wantCode] {
				t.Fatalf("asset pack contract must match the packaged manifest: %#v", result)
			}
			bindingPath, err := reusableAssetPayloadBindingPath(root, asset.ID, asset.Version)
			if err != nil {
				t.Fatal(err)
			}
			if fileExists(bindingPath) {
				t.Fatal("contract mismatch must not persist a payload binding")
			}
		})
	}
}

func TestReusableAssetPayloadResolveRechecksPackContractIdentity(t *testing.T) {
	root := t.TempDir()
	asset, packagePath, packageSHA256 := reusableAssetPayloadFixture(t, root, "")
	if result := bindReusableAssetFixture(t, root, asset, packagePath, packageSHA256).(map[string]any); result["state"] != "bound" {
		t.Fatalf("payload binding failed: %#v", result)
	}
	rewritten := rewriteReusableAssetPackContract(t, root, asset, "different-pack", "1.0.0")
	bindingPath, err := reusableAssetPayloadBindingPath(root, asset.ID, asset.Version)
	if err != nil {
		t.Fatal(err)
	}
	var binding reusableAssetPayloadBinding
	if err := readJSON(bindingPath, &binding); err != nil {
		t.Fatal(err)
	}
	binding.AssetSHA256 = rewritten.SHA256
	binding.SHA256 = reusableAssetPayloadBindingDigest(binding)
	if err := writeJSON(bindingPath, binding); err != nil {
		t.Fatal(err)
	}

	result, rpcErr := reusableAssetResolve(requestInput{
		WorkspaceRoot: root, AssetID: asset.ID, Version: asset.Version, ProjectID: "project-1",
	})
	if rpcErr != nil || !reusableAssetBlockerCodes(result)["REUSABLE_ASSET_PACK_CONTRACT_IDENTITY_MISMATCH"] {
		t.Fatalf("resolution must recheck the asset pack contract against the package: result=%#v err=%v", result, rpcErr)
	}
}

func TestReusableAssetPayloadResolveDetectsBindingTampering(t *testing.T) {
	root := t.TempDir()
	asset, packagePath, packageSHA256 := reusableAssetPayloadFixture(t, root, "")
	if result := bindReusableAssetFixture(t, root, asset, packagePath, packageSHA256).(map[string]any); result["state"] != "bound" {
		t.Fatalf("payload binding failed: %#v", result)
	}
	bindingPath, err := reusableAssetPayloadBindingPath(root, asset.ID, asset.Version)
	if err != nil {
		t.Fatal(err)
	}
	var binding reusableAssetPayloadBinding
	if err := readJSON(bindingPath, &binding); err != nil {
		t.Fatal(err)
	}
	binding.PackagePath = "dist/other.hmpack"
	if err := writeJSON(bindingPath, binding); err != nil {
		t.Fatal(err)
	}
	result, rpcErr := reusableAssetResolve(requestInput{WorkspaceRoot: root, AssetID: asset.ID, Version: asset.Version, ProjectID: "project-1"})
	if rpcErr != nil || !reusableAssetBlockerCodes(result)["REUSABLE_ASSET_PAYLOAD_BINDING_DIGEST_MISMATCH"] {
		t.Fatalf("edited binding sidecar must fail its recorded digest: result=%#v err=%v", result, rpcErr)
	}
}

func TestReusableAssetPayloadResolveDetectsPackageTampering(t *testing.T) {
	root := t.TempDir()
	asset, packagePath, packageSHA256 := reusableAssetPayloadFixture(t, root, "")
	if result := bindReusableAssetFixture(t, root, asset, packagePath, packageSHA256).(map[string]any); result["state"] != "bound" {
		t.Fatalf("payload binding failed: %#v", result)
	}
	file, err := os.OpenFile(packagePath, os.O_APPEND|os.O_WRONLY, 0644)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.Write([]byte("changed")); err != nil {
		_ = file.Close()
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	result, rpcErr := reusableAssetResolve(requestInput{WorkspaceRoot: root, AssetID: asset.ID, Version: asset.Version, ProjectID: "project-1"})
	if rpcErr != nil || !reusableAssetBlockerCodes(result)["REUSABLE_ASSET_PAYLOAD_PACKAGE_DIGEST_MISMATCH"] {
		t.Fatalf("changed package bytes must block resolution: result=%#v err=%v", result, rpcErr)
	}
}

func TestReusableAssetPayloadResolveRechecksSourceRightsAndSnapshot(t *testing.T) {
	t.Run("rights revoked", func(t *testing.T) {
		root := t.TempDir()
		ref := "src-payload-rights"
		asset, packagePath, packageSHA256 := reusableAssetPayloadFixture(t, root, ref)
		addReusableAssetTargetProject(t, root, "project-2")
		if result := bindReusableAssetFixture(t, root, asset, packagePath, packageSHA256).(map[string]any); result["state"] != "bound" {
			t.Fatalf("payload binding failed: %#v", result)
		}
		manifestPath, err := atelierSourceManifestPath(root, ref)
		if err != nil {
			t.Fatal(err)
		}
		var manifest map[string]any
		if err := readJSON(manifestPath, &manifest); err != nil {
			t.Fatal(err)
		}
		asMap(manifest["rights"])["permissions"] = map[string]any{
			sourcePermissionDraftUse: "allowed", sourcePermissionCrossProject: "denied",
			sourcePermissionRedistribution: "allowed",
		}
		if err := writeJSON(manifestPath, manifest); err != nil {
			t.Fatal(err)
		}
		result, rpcErr := reusableAssetResolve(requestInput{WorkspaceRoot: root, AssetID: asset.ID, Version: asset.Version, ProjectID: "project-2"})
		if rpcErr != nil || !reusableAssetBlockerCodes(result)["SOURCE_RIGHTS_SCOPE_NOT_ALLOWED"] {
			t.Fatalf("revoked current source permission must block payload resolution: result=%#v err=%v", result, rpcErr)
		}
	})

	t.Run("source snapshot changed", func(t *testing.T) {
		root := t.TempDir()
		ref := "src-payload-snapshot"
		asset, packagePath, packageSHA256 := reusableAssetPayloadFixture(t, root, ref)
		if result := bindReusableAssetFixture(t, root, asset, packagePath, packageSHA256).(map[string]any); result["state"] != "bound" {
			t.Fatalf("payload binding failed: %#v", result)
		}
		manifestPath, err := atelierSourceManifestPath(root, ref)
		if err != nil {
			t.Fatal(err)
		}
		var manifest map[string]any
		if err := readJSON(manifestPath, &manifest); err != nil {
			t.Fatal(err)
		}
		asMap(manifest["source"])["retrieved_at"] = "2026-10-29T12:00:00Z"
		if err := writeJSON(manifestPath, manifest); err != nil {
			t.Fatal(err)
		}
		result, rpcErr := reusableAssetResolve(requestInput{WorkspaceRoot: root, AssetID: asset.ID, Version: asset.Version, ProjectID: "project-1"})
		if rpcErr != nil || !reusableAssetBlockerCodes(result)["REUSABLE_ASSET_PAYLOAD_SOURCE_SNAPSHOT_STALE"] {
			t.Fatalf("changed current source manifest must invalidate the package binding: result=%#v err=%v", result, rpcErr)
		}
	})
}
