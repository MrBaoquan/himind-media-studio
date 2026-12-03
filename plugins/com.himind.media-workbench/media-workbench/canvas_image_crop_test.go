package main

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func TestCanvasImageCropWritesArtifact(t *testing.T) {
	root := t.TempDir()
	sourcePath := filepath.Join(root, "source.png")
	file, err := os.Create(sourcePath)
	if err != nil {
		t.Fatal(err)
	}
	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	for y := 0; y < 4; y++ {
		for x := 0; x < 4; x++ {
			img.Set(x, y, color.RGBA{R: uint8(x * 40), G: uint8(y * 40), B: 128, A: 255})
		}
	}
	if err := png.Encode(file, img); err != nil {
		t.Fatal(err)
	}
	file.Close()
	in := requestInput{
		WorkspaceRoot: root,
		SourcePath:    "source.png",
		OutputPath:    ".himind-media/artifacts/crop.png",
		ProjectID:     "project-test",
		ArtifactID:    "artifact-crop-test",
		Crop:          &canvasCropRect{X: 0.25, Y: 0.25, Width: 0.5, Height: 0.5},
	}
	result, rpcErr := canvasImageCropCapability(in)
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	payload := result.(map[string]any)
	if payload["state"] != "ready" || payload["path"] != ".himind-media/artifacts/artifact-crop-test.png" || payload["output_path"] != ".himind-media/artifacts/crop.png" {
		t.Fatalf("unexpected result: %#v", payload)
	}
	item := payload["artifact"].(artifact)
	if item.ID != "artifact-crop-test" || item.SHA256 == "" {
		t.Fatalf("unexpected artifact: %#v", item)
	}
	output := image.Image(nil)
	output, err = png.Decode(mustOpenImage(t, filepath.Join(root, ".himind-media/artifacts/crop.png")))
	if err != nil {
		t.Fatal(err)
	}
	if output.Bounds().Dx() != 2 || output.Bounds().Dy() != 2 {
		t.Fatalf("cropped size = %v", output.Bounds())
	}
}

func mustOpenImage(t *testing.T, path string) *os.File {
	t.Helper()
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = file.Close() })
	return file
}

func TestCanvasImageCropRejectsEscape(t *testing.T) {
	root := t.TempDir()
	_, rpcErr := canvasImageCropCapability(requestInput{WorkspaceRoot: root, SourcePath: "../outside.png", OutputPath: "crop.png"})
	if rpcErr == nil || rpcErr.Message == "" {
		t.Fatal("expected invalid source path")
	}
}

func TestCanvasImageCropAspectUsesPixelDimensions(t *testing.T) {
	root := t.TempDir()
	sourcePath := filepath.Join(root, "wide.png")
	file, err := os.Create(sourcePath)
	if err != nil {
		t.Fatal(err)
	}
	img := image.NewRGBA(image.Rect(0, 0, 8, 4))
	if err := png.Encode(file, img); err != nil {
		t.Fatal(err)
	}
	file.Close()
	result, rpcErr := canvasImageCropCapability(requestInput{WorkspaceRoot: root, SourcePath: "wide.png", OutputPath: "square.png", Aspect: "1:1"})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	payload := result.(map[string]any)
	rect := payload["rect"].(map[string]any)
	if rect["width"] != 4 || rect["height"] != 4 {
		t.Fatalf("rect = %#v", rect)
	}
}
