package main

import (
	"archive/zip"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestAssetPackPackageRequiresRedistributionPermission(t *testing.T) {
	for _, permission := range []string{"unknown", "denied", "allowed"} {
		t.Run(permission, func(t *testing.T) {
			root := t.TempDir()
			writeAssetPackFixture(t, root)
			packPath := filepath.Join(root, "asset-packs", "demo", "asset-pack.json")
			var pack assetPack
			if err := readJSON(packPath, &pack); err != nil {
				t.Fatal(err)
			}
			pack.Resources[0].SourceManifestRefs = []string{"src-package-rights"}
			if err := writeJSON(packPath, pack); err != nil {
				t.Fatal(err)
			}

			manifest := validSourceManifestDoc()
			asMap(manifest["rights"])["permissions"] = map[string]any{sourcePermissionRedistribution: permission}
			manifestPath, err := atelierSourceManifestPath(root, "src-package-rights")
			if err != nil {
				t.Fatal(err)
			}
			if err := os.MkdirAll(filepath.Dir(manifestPath), 0755); err != nil {
				t.Fatal(err)
			}
			if err := writeJSON(manifestPath, manifest); err != nil {
				t.Fatal(err)
			}

			result, rpcErr := assetPackPackage(requestInput{
				WorkspaceRoot: root, PackID: "demo", Version: "1.0.0", Output: "dist/demo.hmpack",
			})
			if rpcErr != nil {
				t.Fatalf("unexpected rpc error: %v", rpcErr)
			}
			payload := result.(map[string]any)
			if permission == "allowed" {
				if payload["valid"] != true || payload["state"] != "packaged" {
					t.Fatalf("explicit redistribution permission should allow packaging: %#v", payload)
				}
				packagePath := payload["package_path"].(string)
				archive, err := zip.OpenReader(packagePath)
				if err != nil {
					t.Fatalf("open packaged asset: %v", err)
				}
				defer archive.Close()
				var packagedManifest assetPackageManifest
				for _, entry := range archive.File {
					if entry.Name != assetPackageManifestName {
						continue
					}
					reader, openErr := entry.Open()
					if openErr != nil {
						t.Fatal(openErr)
					}
					if decodeErr := json.NewDecoder(reader).Decode(&packagedManifest); decodeErr != nil {
						_ = reader.Close()
						t.Fatal(decodeErr)
					}
					if closeErr := reader.Close(); closeErr != nil {
						t.Fatal(closeErr)
					}
				}
				if len(packagedManifest.SourceRights) != 1 || packagedManifest.SourceRights[0].SourceManifestRef != "src-package-rights" || packagedManifest.SourceRights[0].Permissions[sourcePermissionRedistribution] != "allowed" {
					t.Fatalf("package must include the rights evidence used at creation: %#v", packagedManifest.SourceRights)
				}
				if !productionSHA256Pattern.MatchString(packagedManifest.SourceRights[0].SourceManifestSHA256) {
					t.Fatalf("package must bind rights evidence to the source manifest hash: %#v", packagedManifest.SourceRights[0])
				}
				second, secondErr := assetPackPackage(requestInput{WorkspaceRoot: root, PackID: "demo", Version: "1.0.0", Output: "dist/demo-again.hmpack"})
				if secondErr != nil || second.(map[string]any)["package_sha256"] != payload["package_sha256"] {
					t.Fatalf("asset package with source-rights evidence must remain deterministic: result=%#v err=%v", second, secondErr)
				}
				installRoot := filepath.Join(t.TempDir(), "asset-packs")
				t.Setenv("HIMIND_ASSET_PACK_HOME", installRoot)
				installed, installErr := installAssetPackage(packagePath, false)
				if installErr != nil {
					t.Fatalf("install package with rights provenance: %v", installErr)
				}
				var provenance map[string]any
				if err := readJSON(filepath.Join(installed["installed_path"].(string), assetPackageRightsName), &provenance); err != nil {
					t.Fatalf("installed package must retain rights provenance: %v", err)
				}
				rights, ok := provenance["source_rights"].([]any)
				if provenance["schema"] != "himind.asset-rights-provenance.v1" || !ok || len(rights) != 1 {
					t.Fatalf("unexpected installed rights provenance: %#v", provenance)
				}
				return
			}
			if payload["valid"] != false || !issueCodes(payload["issues"].([]map[string]any))["SOURCE_RIGHTS_SCOPE_NOT_ALLOWED"] {
				t.Fatalf("%s permission should block redistribution: %#v", permission, payload)
			}
			if _, err := os.Stat(filepath.Join(root, "dist", "demo.hmpack")); !os.IsNotExist(err) {
				t.Fatalf("blocked pack must not be written, stat error=%v", err)
			}
		})
	}
}

func TestAssetPackPackageInstallScanAndUninstall(t *testing.T) {
	root := t.TempDir()
	writeAssetPackFixture(t, root)
	installRoot := filepath.Join(t.TempDir(), "asset-packs")
	t.Setenv("HIMIND_ASSET_PACK_HOME", installRoot)

	packageResult, rpcErr := assetPackPackage(requestInput{
		WorkspaceRoot: root,
		PackID:        "demo",
		Version:       "1.0.0",
		Output:        "dist/demo-1.0.0.hmpack",
	})
	if rpcErr != nil {
		t.Fatalf("asset.pack: %s", rpcErr.Message)
	}
	packaged := packageResult.(map[string]any)
	if !packaged["valid"].(bool) || packaged["state"] != "packaged" {
		t.Fatalf("unexpected package result: %#v", packaged)
	}
	packagePath := packaged["package_path"].(string)
	if !fileExists(packagePath) {
		t.Fatalf("package was not written: %s", packagePath)
	}
	if packaged["package_sha256"] == "" {
		t.Fatal("package sha256 is empty")
	}
	secondResult, rpcErr := assetPackPackage(requestInput{
		WorkspaceRoot: root,
		PackID:        "demo",
		Version:       "1.0.0",
		Output:        "dist/demo-copy.hmpack",
	})
	if rpcErr != nil {
		t.Fatalf("asset.pack second run: %s", rpcErr.Message)
	}
	if secondResult.(map[string]any)["package_sha256"] != packaged["package_sha256"] {
		t.Fatal("asset package is not deterministic")
	}

	installResult, rpcErr := assetPackInstall(requestInput{PackagePath: packagePath})
	if rpcErr != nil {
		t.Fatalf("asset.install: %s", rpcErr.Message)
	}
	installed := installResult.(map[string]any)
	if installed["state"] != "installed" {
		t.Fatalf("unexpected install result: %#v", installed)
	}
	installedPath := installed["installed_path"].(string)
	if !fileExists(filepath.Join(installedPath, "asset-pack.json")) || !fileExists(filepath.Join(installedPath, "install.json")) {
		t.Fatalf("installed pack is incomplete: %s", installedPath)
	}
	installedList, rpcErr := assetList(requestInput{WorkspaceRoot: root})
	if rpcErr != nil {
		t.Fatalf("asset.list with installed metadata: %s", rpcErr.Message)
	}
	markedInstalled := false
	for _, pack := range installedList.(map[string]any)["items"].([]assetPack) {
		if pack.ID == "demo" && pack.Version == "1.0.0" {
			markedInstalled = true
			if !pack.Installed || pack.InstallPath == "" {
				t.Fatalf("installed metadata missing: %+v", pack)
			}
		}
	}
	if !markedInstalled {
		t.Fatal("demo pack missing from asset.list")
	}

	// Use a workspace without the source pack so discovery must come from the
	// versioned installed directory.
	otherWorkspace := t.TempDir()
	listResult, rpcErr := assetList(requestInput{WorkspaceRoot: otherWorkspace})
	if rpcErr != nil {
		t.Fatalf("asset.list: %s", rpcErr.Message)
	}
	foundInstalled := false
	for _, pack := range listResult.(map[string]any)["items"].([]assetPack) {
		if pack.ID == "demo" && pack.Version == "1.0.0" && pack.Source == "installed" {
			foundInstalled = true
			if !filepath.IsAbs(pack.Path) {
				t.Fatalf("installed pack path must be absolute: %s", pack.Path)
			}
		}
	}
	if !foundInstalled {
		t.Fatalf("installed demo pack was not discovered from %s", installRoot)
	}

	if _, rpcErr := assetPackInstall(requestInput{PackagePath: packagePath}); rpcErr == nil {
		t.Fatal("reinstalling without force should fail")
	}
	if _, rpcErr := assetPackInstall(requestInput{PackagePath: packagePath, Force: true}); rpcErr != nil {
		t.Fatalf("force reinstall: %s", rpcErr.Message)
	}

	if _, rpcErr := assetPackUninstall(requestInput{PackID: "demo", Version: "1.0.0"}); rpcErr != nil {
		t.Fatalf("asset.uninstall: %s", rpcErr.Message)
	}
	listAfter, rpcErr := assetList(requestInput{WorkspaceRoot: otherWorkspace})
	if rpcErr != nil {
		t.Fatalf("asset.list after uninstall: %s", rpcErr.Message)
	}
	for _, pack := range listAfter.(map[string]any)["items"].([]assetPack) {
		if pack.ID == "demo" && pack.Source == "installed" {
			t.Fatalf("demo pack still installed: %+v", pack)
		}
	}
}

func TestSafeAssetPackagePath(t *testing.T) {
	bad := []string{"", "..", "../escape", "/absolute", `C:\\escape`}
	for _, value := range bad {
		if _, err := safeAssetPackagePath(value); err == nil {
			t.Fatalf("expected unsafe path to be rejected: %q", value)
		}
	}
	good := map[string]string{"template/reel.js": "template/reel.js", "preview\\sheet.jpg": "preview/sheet.jpg"}
	for input, expected := range good {
		actual, err := safeAssetPackagePath(input)
		if err != nil || actual != expected {
			t.Fatalf("safe path %q => %q, %v; want %q", input, actual, err, expected)
		}
	}
}
