package main

import (
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"

	"himind-plugin/media-workbench/internal/himindjsonrpc"
)

type canvasCropRect struct {
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
}

func canvasImageCropCapability(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	sourcePath, err := workspaceFile(root, strings.TrimSpace(in.SourcePath))
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	outputPath := strings.TrimSpace(in.OutputPath)
	if outputPath == "" || filepath.IsAbs(outputPath) {
		return nil, himindjsonrpc.InvalidParams("output_path must be a relative workspace path")
	}
	target, err := safeWorkspaceOutput(root, outputPath)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	if strings.ToLower(filepath.Ext(target)) != ".png" {
		return nil, himindjsonrpc.InvalidParams("image crop output must be PNG")
	}
	sourceFile, err := os.Open(sourcePath)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams("source image is unreadable")
	}
	defer sourceFile.Close()
	source, format, err := image.Decode(sourceFile)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams("source image must be PNG or JPEG")
	}
	if format != "png" && format != "jpeg" {
		return nil, himindjsonrpc.InvalidParams("source image must be PNG or JPEG")
	}
	bounds := source.Bounds()
	crop := canvasCropRect{X: 0.1, Y: 0.1, Width: 0.8, Height: 0.8}
	if in.Crop != nil {
		crop = *in.Crop
	} else if strings.TrimSpace(in.Aspect) != "" {
		resolved, parseErr := centerCropForAspect(bounds.Dx(), bounds.Dy(), in.Aspect)
		if parseErr != nil {
			return nil, himindjsonrpc.InvalidParams(parseErr.Error())
		}
		crop = resolved
	}
	if crop.X < 0 || crop.Y < 0 || crop.Width <= 0 || crop.Height <= 0 || crop.X+crop.Width > 1.000001 || crop.Y+crop.Height > 1.000001 {
		return nil, himindjsonrpc.InvalidParams("crop must be normalized to x/y/width/height inside 0..1")
	}
	x := bounds.Min.X + int(float64(bounds.Dx())*crop.X)
	y := bounds.Min.Y + int(float64(bounds.Dy())*crop.Y)
	width := int(float64(bounds.Dx()) * crop.Width)
	height := int(float64(bounds.Dy()) * crop.Height)
	if width < 1 {
		width = 1
	}
	if height < 1 {
		height = 1
	}
	if x+width > bounds.Max.X {
		width = bounds.Max.X - x
	}
	if y+height > bounds.Max.Y {
		height = bounds.Max.Y - y
	}
	output := image.NewRGBA(image.Rect(0, 0, width, height))
	for py := 0; py < height; py++ {
		for px := 0; px < width; px++ {
			output.Set(px, py, source.At(x+px, y+py))
		}
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	outFile, err := os.Create(target)
	if err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	encodeErr := png.Encode(outFile, output)
	closeErr := outFile.Close()
	if encodeErr != nil {
		return nil, himindjsonrpc.InternalError(fmt.Sprintf("encode cropped image: %v", encodeErr))
	}
	if closeErr != nil {
		return nil, himindjsonrpc.InternalError(fmt.Sprintf("close cropped image: %v", closeErr))
	}
	artifactID := strings.TrimSpace(in.ArtifactID)
	if artifactID == "" {
		artifactID = newID("artifact-crop")
	}
	if !idPattern.MatchString(artifactID) {
		return nil, himindjsonrpc.InvalidParams("artifact_id contains unsupported characters")
	}
	projectID := firstNonEmpty(strings.TrimSpace(in.ProjectID), strings.TrimSpace(in.CreativeID), "canvas")
	registered, registerErr := artifactRegisterCapability(requestInput{
		WorkspaceRoot: root,
		ProjectID:     projectID,
		Path:          target,
		ArtifactID:    artifactID,
		TypeFilter:    "image/png",
		Renderer:      "media-workbench/image-crop",
	})
	if registerErr != nil {
		return nil, registerErr
	}
	registeredPayload, ok := registered.(map[string]any)
	if !ok {
		return nil, himindjsonrpc.InternalError("crop artifact registration returned an invalid payload")
	}
	item, ok := registeredPayload["artifact"].(artifact)
	if !ok {
		return nil, himindjsonrpc.InternalError("crop artifact registration did not return an artifact")
	}
	return map[string]any{
		"state":       "ready",
		"path":        asString(registeredPayload["path"]),
		"output_path": workspaceRelativePath(root, target),
		"artifact":    item,
		"source_path": workspaceRelativePath(root, sourcePath),
		"rect":        map[string]any{"x": x, "y": y, "width": width, "height": height},
		"source_size": map[string]any{"width": bounds.Dx(), "height": bounds.Dy()},
		"output_size": map[string]any{"width": width, "height": height},
	}, nil
}

func safeWorkspaceOutput(root, relative string) (string, error) {
	if strings.TrimSpace(relative) == "" || filepath.IsAbs(relative) {
		return "", fmt.Errorf("output_path must be relative")
	}
	target := filepath.Clean(filepath.Join(root, filepath.FromSlash(relative)))
	rel, err := filepath.Rel(root, target)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return "", fmt.Errorf("output_path must stay inside workspace_root")
	}
	return target, nil
}

func centerCropForAspect(width, height int, aspect string) (canvasCropRect, error) {
	var aw, ah float64
	switch strings.TrimSpace(aspect) {
	case "1:1":
		aw, ah = 1, 1
	case "9:16":
		aw, ah = 9, 16
	case "16:9":
		aw, ah = 16, 9
	default:
		return canvasCropRect{}, fmt.Errorf("aspect must be 1:1, 9:16 or 16:9")
	}
	if width < 1 || height < 1 {
		return canvasCropRect{}, fmt.Errorf("source image is empty")
	}
	targetRatio := aw / ah
	sourceRatio := float64(width) / float64(height)
	if sourceRatio > targetRatio {
		cropWidth := targetRatio / sourceRatio
		return canvasCropRect{X: (1 - cropWidth) / 2, Y: 0, Width: cropWidth, Height: 1}, nil
	}
	cropHeight := sourceRatio / targetRatio
	return canvasCropRect{X: 0, Y: (1 - cropHeight) / 2, Width: 1, Height: cropHeight}, nil
}
