package main

import (
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"himind-plugin/video-cover/internal/cover"
	"himind-plugin/video-cover/internal/himindjsonrpc"
)

func TestTemplateList(t *testing.T) {
	setupCoverAssetHost(t)
	result, rpcErr := handle(himindjsonrpc.Request{Method: capTemplateList, Params: []byte(`{}`)})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	templates := result.(cover.Catalog).Templates
	if len(templates) < 6 || templates[0].ID != cover.NeutralTemplateID || templates[0].SignatureCN != "" {
		t.Fatalf("unexpected templates: %#v", templates)
	}
}

func TestNeutralCoverSupportsLandscapeAndKeepsLegacyAspectConstraint(t *testing.T) {
	root := t.TempDir()
	sourcePath := filepath.Join(root, "frame.png")
	f, err := os.Create(sourcePath)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, image.NewRGBA(image.Rect(0, 0, 640, 360))); err != nil {
		t.Fatal(err)
	}
	_ = f.Close()
	input := cover.RenderInput{WorkspaceRoot: root, SourceImage: sourcePath, OutputDir: "out", TemplateID: cover.NeutralTemplateID, Title: "中性封面", Detail: "无固定品牌", Outputs: []cover.OutputSpec{{Width: 640, Height: 360, Format: "png"}}}
	raw, _ := json.Marshal(input)
	result, rpcErr := handle(himindjsonrpc.Request{Method: capLayoutRender, Params: raw})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	rendered := result.(cover.RenderResult)
	if rendered.TemplateID != cover.NeutralTemplateID || len(rendered.Files) != 1 || rendered.Files[0].Width != 640 || rendered.Files[0].Height != 360 || rendered.Quality.TitleLines < 1 {
		t.Fatalf("invalid neutral cover: %#v", rendered)
	}
	input.TemplateID = cover.TemplateID
	raw, _ = json.Marshal(input)
	if _, rpcErr = handle(himindjsonrpc.Request{Method: capLayoutRender, Params: raw}); rpcErr == nil {
		t.Fatal("branded template must retain its 3:4 constraint")
	}
}

func TestRenderProducesThreeByFourCover(t *testing.T) {
	root := t.TempDir()
	src := image.NewRGBA(image.Rect(0, 0, 900, 1600))
	for y := 0; y < 1600; y++ {
		for x := 0; x < 900; x++ {
			src.Set(x, y, color.RGBA{uint8(x * 255 / 899), uint8(y * 255 / 1599), 90, 255})
		}
	}
	sourcePath := filepath.Join(root, "source.png")
	f, err := os.Create(sourcePath)
	if err != nil {
		t.Fatal(err)
	}
	if err = png.Encode(f, src); err != nil {
		t.Fatal(err)
	}
	_ = f.Close()
	input := cover.RenderInput{WorkspaceRoot: root, SourceImage: sourcePath, OutputDir: "out", Filename: "demo", Title: "合肥的太阳照常升起", Detail: "但这座城市的气质，已经不一样了", Outputs: []cover.OutputSpec{{Width: 1080, Height: 1440, Format: "png"}}, Inline: false}
	raw, _ := json.Marshal(input)
	result, rpcErr := handle(himindjsonrpc.Request{Method: capLayoutRender, Params: raw})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	rendered := result.(cover.RenderResult)
	if len(rendered.Files) != 1 {
		t.Fatalf("unexpected files: %#v", rendered.Files)
	}
	info, err := os.Stat(rendered.Files[0].Path)
	if err != nil || info.Size() == 0 {
		t.Fatalf("missing output: %v", err)
	}
	if rendered.Quality.TitleLines < 1 || rendered.Quality.DetailLines < 1 {
		t.Fatalf("bad quality: %#v", rendered.Quality)
	}
}

func TestCoverPreviewLayersUseExportGeometryWithoutWritingFiles(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "frame.png")
	file, err := os.Create(source)
	if err != nil {
		t.Fatal(err)
	}
	frame := image.NewRGBA(image.Rect(0, 0, 540, 960))
	for y := range 960 {
		for x := range 540 {
			frame.SetRGBA(x, y, color.RGBA{80, 110, 135, 255})
		}
	}
	if err := png.Encode(file, frame); err != nil {
		t.Fatal(err)
	}
	file.Close()
	x, y := 50, 20
	input := cover.RenderInput{
		WorkspaceRoot: root, SourceImage: source, OutputDir: "out", TemplateID: cover.NeutralTemplateID,
		Title: "封面预览", Detail: "独立副标题", Outputs: []cover.OutputSpec{{Width: 540, Height: 960}},
		Typography: &cover.Typography{
			Title:           &cover.TextOverride{X: &x, Y: &y, Color: "#ff0000", TextAppearance: cover.TextAppearance{Bold: true, Italic: true}},
			Detail:          &cover.TextOverride{Font: "zcool-xiaowei", FontSize: 64, Color: "#00ff00", TextAppearance: cover.TextAppearance{Underline: true, Outline: true, Shadow: true}},
			PlainBackground: true,
		},
		Adjustments: cover.Adjustments{Brightness: 25, Warmth: 20}, PreviewOnly: true,
	}
	render := func(request cover.RenderInput) cover.RenderResult {
		t.Helper()
		body, err := json.Marshal(request)
		if err != nil {
			t.Fatal(err)
		}
		result, rpcErr := handle(himindjsonrpc.Request{Method: capLayoutRender, Params: body})
		if rpcErr != nil {
			t.Fatal(rpcErr)
		}
		return result.(cover.RenderResult)
	}
	automatic := render(input)
	input.Typography.Detail.OutlineWidth = 12
	input.Typography.Detail.OutlineColor = "#ab2891"
	preview := render(input)
	if len(preview.Files) != 0 || len(preview.PreviewLayers) != 3 || preview.PreviewLayers[1].Role != "detail" ||
		preview.Canvas.Width != 540 || len(preview.Quality.TextBoxes) != 2 || preview.Quality.DetailFontSize != 32 {
		t.Fatal("expected in-memory preview with editable text geometry")
	}
	if preview.Quality.TextBoxes[0] != automatic.Quality.TextBoxes[0] ||
		preview.Quality.TextBoxes[1].Width-automatic.Quality.TextBoxes[1].Width != 10 ||
		preview.Quality.TextBoxes[1].Height-automatic.Quality.TextBoxes[1].Height != 10 {
		t.Fatal("12 px outline should scale to 6 px at 540 px canvas width with no change to the title")
	}
	if _, err = os.Stat(filepath.Join(root, "out")); !os.IsNotExist(err) {
		t.Fatalf("preview touched output directory: %v", err)
	}
	input.PreviewOnly = false
	export := render(input)
	if len(export.Files) != 1 || export.Quality.TextBoxes[0] != preview.Quality.TextBoxes[0] ||
		export.Quality.TextBoxes[1] != preview.Quality.TextBoxes[1] {
		t.Fatal("export layout differs from preview")
	}
	graded, err := os.Open(export.Files[0].Path)
	if err != nil {
		t.Fatal(err)
	}
	defer graded.Close()
	rendered, err := png.Decode(graded)
	if err != nil {
		t.Fatal(err)
	}
	if color.RGBAModel.Convert(rendered.At(0, 0)) == frame.At(0, 0) {
		t.Fatal("export did not apply the cover grade")
	}
	for _, check := range []struct {
		index int
		color color.RGBA
	}{{0, color.RGBA{255, 0, 0, 255}}, {1, color.RGBA{0, 255, 0, 255}}, {1, color.RGBA{171, 40, 145, 255}}} {
		box := export.Quality.TextBoxes[check.index]
		found := false
		for y := int(box.Y); y <= int(box.Y+box.Height); y++ {
			for x := int(box.X); x <= int(box.X+box.Width); x++ {
				found = found || color.RGBAModel.Convert(rendered.At(x, y)) == check.color
			}
		}
		if !found {
			t.Fatalf("%s color did not render", box.Role)
		}
	}
}
