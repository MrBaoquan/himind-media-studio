package main

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"path/filepath"
	"testing"
)

func writeTestJPEG(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatalf("mkdir preview: %v", err)
	}
	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	img.Set(0, 0, color.RGBA{R: 188, G: 146, B: 82, A: 255})
	var encoded bytes.Buffer
	if err := jpeg.Encode(&encoded, img, &jpeg.Options{Quality: 80}); err != nil {
		t.Fatalf("encode preview: %v", err)
	}
	if err := os.WriteFile(path, encoded.Bytes(), 0644); err != nil {
		t.Fatalf("write preview: %v", err)
	}
}

func writeAssetPackFixture(t *testing.T, root string) {
	t.Helper()
	dir := filepath.Join(root, "asset-packs", "demo")
	template := filepath.Join(dir, "template")
	if err := os.MkdirAll(filepath.Join(template, "reel"), 0755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	write := func(path, content string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatalf("mkdir: %v", err)
		}
		if err := os.WriteFile(path, []byte(content), 0644); err != nil {
			t.Fatalf("write: %v", err)
		}
	}
	write(filepath.Join(template, "style-pack.json"), `{"schema":"himind.video.style-pack.v1","id":"demo","version":"1.0.0","name":"Demo","renderer":"browser-code","entry":"render.mjs","video_out":"out/video.mp4","duration_seconds":10,"preview":{"sheet_out":"out/check/sheet.jpg","strip_out":"out/check/strip.jpg","stills_out":"out/stills"}}`)
	write(filepath.Join(template, "render.mjs"), "// --sheet --strip --stills --frames --encode\n")
	write(filepath.Join(template, "package.json"), `{"name":"demo","private":true}`)
	write(filepath.Join(template, "STORYBOARD.md"), "# Demo\n")
	write(filepath.Join(template, "reel", "reel.js"), "export const version = 1;\n")
	writeTestJPEG(t, filepath.Join(dir, "preview", "sheet.jpg"))
	write(filepath.Join(dir, "asset-pack.json"), `{
  "schema":"himind.asset-pack.v1","id":"demo","version":"1.0.0","name":"Demo Asset Pack","license":"MIT",
  "resources":[
    {"id":"template","type":"template","path":"template","role":"render-template","runtime":"browser-code","entry":"render.mjs"},
    {"id":"preview","type":"image","path":"preview/sheet.jpg","role":"preview","mime":"image/jpeg"}
  ],
  "entrypoints":[{"id":"render","resource":"template","runtime":"browser-code","entry":"render.mjs"}],
  "tags":["video","style"]
}`)
}

func TestAssetPackListReadAndScaffold(t *testing.T) {
	root := t.TempDir()
	writeAssetPackFixture(t, root)

	listResult, rpcErr := assetList(requestInput{WorkspaceRoot: root})
	if rpcErr != nil {
		t.Fatalf("asset.list: %s", rpcErr.Message)
	}
	items := listResult.(map[string]any)["items"].([]assetPack)
	found := false
	for _, pack := range items {
		if pack.ID == "demo" && pack.Version == "1.0.0" {
			found = true
		}
	}
	if !found {
		t.Fatalf("demo pack not listed: %+v", items)
	}

	readResult, rpcErr := assetRead(requestInput{WorkspaceRoot: root, PackID: "demo", ResourceID: "preview"})
	if rpcErr != nil {
		t.Fatalf("asset.read: %s", rpcErr.Message)
	}
	if readResult.(map[string]any)["base64"] == "" {
		t.Fatal("asset.read returned empty base64")
	}

	scaffoldResult, rpcErr := stylePackScaffold(requestInput{WorkspaceRoot: root, PackID: "demo", Name: "Demo Project"})
	if rpcErr != nil {
		t.Fatalf("stylepack.scaffold: %s", rpcErr.Message)
	}
	project := scaffoldResult.(map[string]any)["project"].(project)
	if project.Mode != "code" || project.StylePack != "demo" || project.SourceDir != "demo-project" {
		t.Fatalf("unexpected scaffolded project: %+v", project)
	}
	if !fileExists(filepath.Join(root, "demo-project", "render.mjs")) {
		t.Fatal("template was not copied to project")
	}
}

func TestAssetPackCopyOperationsRequireCurrentCrossProjectPermission(t *testing.T) {
	for _, permission := range []string{"unknown", "denied", "allowed"} {
		t.Run(permission, func(t *testing.T) {
			root := t.TempDir()
			writeAssetPackFixture(t, root)
			packPath := filepath.Join(root, "asset-packs", "demo", "asset-pack.json")
			var pack assetPack
			if err := readJSON(packPath, &pack); err != nil {
				t.Fatal(err)
			}
			for i := range pack.Resources {
				if pack.Resources[i].ID == "template" {
					pack.Resources[i].SourceManifestRefs = []string{"src-pack-copy"}
				}
			}
			if err := writeJSON(packPath, pack); err != nil {
				t.Fatal(err)
			}

			manifest := validSourceManifestDoc()
			manifest["asset_id"] = "src-pack-copy"
			asMap(manifest["rights"])["permissions"] = map[string]any{sourcePermissionCrossProject: permission}
			manifestPath, err := atelierSourceManifestPath(root, "src-pack-copy")
			if err != nil {
				t.Fatal(err)
			}
			if err := os.MkdirAll(filepath.Dir(manifestPath), 0755); err != nil {
				t.Fatal(err)
			}
			if err := writeJSON(manifestPath, manifest); err != nil {
				t.Fatal(err)
			}

			materialized, materializeErr := assetMaterialize(requestInput{
				WorkspaceRoot: root, PackID: "demo", ResourceID: "template", TargetDir: "materialized/demo",
			})
			scaffolded, scaffoldErr := stylePackScaffold(requestInput{
				WorkspaceRoot: root, PackID: "demo", Name: "Demo Project",
			})
			if materializeErr != nil || scaffoldErr != nil {
				t.Fatalf("copy operations should return explainable blockers, not RPC errors: materialize=%v scaffold=%v", materializeErr, scaffoldErr)
			}
			if permission == "allowed" {
				if materialized.(map[string]any)["target"] == nil || scaffolded.(map[string]any)["project"] == nil {
					t.Fatalf("explicit current cross-project permission should allow both operations: materialize=%#v scaffold=%#v", materialized, scaffolded)
				}
				if !fileExists(filepath.Join(root, "materialized", "demo", "render.mjs")) || !fileExists(filepath.Join(root, "demo-project", "render.mjs")) {
					t.Fatal("allowed copy operations did not materialize the template files")
				}
				return
			}
			for name, result := range map[string]any{"asset.materialize": materialized, "stylepack.scaffold": scaffolded} {
				payload := result.(map[string]any)
				if payload["state"] != "blocked" || !issueCodes(payload["blockers"].([]map[string]any))["SOURCE_RIGHTS_SCOPE_NOT_ALLOWED"] {
					t.Fatalf("%s must block %s permission: %#v", name, permission, payload)
				}
			}
			if fileExists(filepath.Join(root, "materialized", "demo")) || fileExists(filepath.Join(root, "demo-project")) {
				t.Fatal("blocked operations must not copy files or create a project")
			}
		})
	}
}

func TestAssetPackTypeFilter(t *testing.T) {
	root := t.TempDir()
	writeAssetPackFixture(t, root)
	result, rpcErr := assetList(requestInput{WorkspaceRoot: root, TypeFilter: "image"})
	if rpcErr != nil {
		t.Fatalf("asset.list: %s", rpcErr.Message)
	}
	if len(result.(map[string]any)["items"].([]assetPack)) == 0 {
		t.Fatal("expected image resource pack")
	}
}
