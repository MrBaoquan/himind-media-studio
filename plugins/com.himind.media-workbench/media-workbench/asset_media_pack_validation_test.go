package main

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func TestAssetPackValidationAllowsMediaWithoutTemplateButRequiresRealPreview(t *testing.T) {
	root := t.TempDir()
	packDir := filepath.Join(root, "asset-packs", "media-only")
	if err := os.MkdirAll(filepath.Join(packDir, "media"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(packDir, "media", "final.mp4"), []byte("video"), 0644); err != nil {
		t.Fatal(err)
	}
	pack := assetPack{
		Schema: "himind.asset-pack.v1", ID: "media-only", Version: "1.0.0", Name: "Media Only", License: "original",
		Path: packDir,
		Resources: []assetResource{
			{ID: "media", Type: "video", Path: "media/final.mp4", Role: "final-cut", Mime: "video/mp4"},
		},
	}
	validation := validateAssetPack(pack)
	if valid, _ := validation["valid"].(bool); valid {
		t.Fatalf("media asset pack without preview should fail: %#v", validation)
	}
	issues, _ := validation["issues"].([]map[string]any)
	if !issueCodes(issues)["asset_pack_preview"] {
		t.Fatalf("missing preview issue not reported: %#v", validation)
	}
	if err := os.MkdirAll(filepath.Join(packDir, "preview"), 0755); err != nil {
		t.Fatal(err)
	}
	previewPath := filepath.Join(packDir, "preview", "sheet.png")
	if err := os.WriteFile(previewPath, nil, 0644); err != nil {
		t.Fatal(err)
	}
	pack.Resources = append(pack.Resources, assetResource{ID: "preview", Type: "image", Path: "preview/sheet.png", Role: "preview", Mime: "image/png"})
	if valid, _ := validateAssetPack(pack)["valid"].(bool); valid {
		t.Fatal("zero-byte preview must not validate")
	}
	if err := os.WriteFile(previewPath, []byte("not-an-image"), 0644); err != nil {
		t.Fatal(err)
	}
	if valid, _ := validateAssetPack(pack)["valid"].(bool); valid {
		t.Fatal("pseudo-image preview must not validate")
	}
	truncatedJPEG := []byte{0xff, 0xd8, 0xff, 0xe0, 0x00, 0x10, 'J', 'F', 'I', 'F', 0x00, 0x01}
	if err := os.WriteFile(previewPath, truncatedJPEG, 0644); err != nil {
		t.Fatal(err)
	}
	if valid, _ := validateAssetPack(pack)["valid"].(bool); valid {
		t.Fatal("truncated JPEG preview must not validate")
	}
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.RGBA{R: 220, G: 180, B: 100, A: 255})
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, img); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(previewPath, encoded.Bytes(), 0644); err != nil {
		t.Fatal(err)
	}
	validation = validateAssetPack(pack)
	if valid, _ := validation["valid"].(bool); !valid {
		t.Fatalf("media-only pack with a real preview should validate without template: %#v", validation)
	}
}
