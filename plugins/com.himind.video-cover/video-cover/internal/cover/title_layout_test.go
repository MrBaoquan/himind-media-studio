package cover

import (
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestYiluTitleLinesPreviewAndExport(t *testing.T) {
	packDir := filepath.Join("..", "..", "..", "..", "..", "asset-packs", "yilu-art-cover", "1.3.0")
	manifest, err := os.ReadFile(filepath.Join(packDir, "asset-pack.json"))
	if err != nil {
		t.Fatal(err)
	}
	templates, err := loadCoverPack(packDir, "cover-template.json", manifest, "yilu-art-cover", "1.3.0", "fixture")
	if err != nil {
		t.Fatal(err)
	}
	if len(templates) != 1 || !templates[0].EditableTitleLines || !templates[0].FixedLayout {
		t.Fatalf("expected a fixed brand template with editable title lines: %v", err)
	}
	oldCatalog := catalogProvider
	t.Cleanup(func() { catalogProvider = oldCatalog })
	catalogProvider = func(RenderInput) Catalog { return Catalog{Templates: templates} }
	root := t.TempDir()
	source := filepath.Join(root, "frame.png")
	file, err := os.Create(source)
	if err != nil {
		t.Fatal(err)
	}
	encodeErr := png.Encode(file, image.NewRGBA(image.Rect(0, 0, 270, 360)))
	closeErr := file.Close()
	if encodeErr != nil || closeErr != nil {
		t.Fatalf("write test frame: %v %v", encodeErr, closeErr)
	}
	lower := 32
	in := RenderInput{
		WorkspaceRoot: root, SourceImage: source, TemplateID: templates[0].ID, PackID: templates[0].PackID,
		PackVersion: templates[0].PackVersion, StyleID: templates[0].StyleID, PreviewOnly: true,
		Title: "中国舞课堂\n身韵训练记录", Outputs: []OutputSpec{{Width: 1080, Height: 1440}},
		TitleLayout: &TitleLayout{Lines: []TitleLinePlacement{{Align: "left"}, {Align: "right", Y: &lower}}},
	}
	preview, err := Render(Assets{}, in)
	if err != nil {
		t.Fatal(err)
	}
	first, second := preview.Quality.TextBoxes[0], preview.Quality.TextBoxes[1]
	if first.Line != 1 || first.Align != "left" || math.Abs(first.X-.04*1080) > 1e-6 ||
		second.Line != 2 || second.Align != "right" || math.Abs(second.X+second.Width-.96*1080) > 1e-6 ||
		math.Abs(second.Y-.32*1440) > 1e-6 {
		t.Fatalf("unexpected heading placements: %+v %+v", first, second)
	}
	if layers := preview.PreviewLayers; len(layers) != 4 || layers[0].Line != 1 || layers[1].Line != 2 {
		t.Fatalf("unexpected preview layers: %d", len(layers))
	}
	in.PreviewOnly = false
	export, err := Render(Assets{}, in)
	if err != nil || len(export.Files) != 1 || export.Quality.TextBoxes[0] != first || export.Quality.TextBoxes[1] != second {
		t.Fatalf("export geometry differs from preview: %v", err)
	}
	in.PreviewOnly = true
	in.Title = strings.Repeat("舞", 15) + "\n" + strings.Repeat("舞", 15)
	if _, err := Render(Assets{}, in); err != nil {
		t.Fatalf("line break used the title character budget: %v", err)
	}
	in.Title = "中国舞课堂\n身韵训练记录"
	overlap := 15
	in.TitleLayout.Lines[1] = TitleLinePlacement{Align: "left", Y: &overlap}
	if _, err := Render(Assets{}, in); err == nil || !strings.Contains(err.Error(), "两行重叠") {
		t.Fatalf("expected overlapping lines to be rejected, got %v", err)
	}
	in.TitleLayout.Lines[1] = TitleLinePlacement{}
	in.Title = "中国舞\n身韵\n训练"
	if _, err := Render(Assets{}, in); err == nil || !strings.Contains(err.Error(), "最多两行") {
		t.Fatalf("expected a three-line title to be rejected, got %v", err)
	}
}

func TestEditableCoverPresetsRenderProjectOverrides(t *testing.T) {
	root := t.TempDir()
	imagePath := filepath.Join(root, "frame.png")
	frame := image.NewRGBA(image.Rect(0, 360, 960, 900))
	for y := frame.Bounds().Min.Y; y < frame.Bounds().Max.Y; y++ {
		for x := 0; x < 960; x++ {
			frame.SetRGBA(x, y, color.RGBA{uint8(x / 4), 80, uint8(y / 4), 255})
		}
	}
	data, err := encodeImage(frame, "png")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(imagePath, data, 0600); err != nil {
		t.Fatal(err)
	}
	builtinFont, err := os.ReadFile(filepath.Join("..", "..", "assets", "fonts", "NotoSerifSC-VF.ttf"))
	if err != nil {
		t.Fatal(err)
	}
	assets := Assets{SerifFont: builtinFont, SansFont: builtinFont}
	packRoot := filepath.Join("..", "..", "..", "..", "..", "asset-packs")
	original, err := loadOriginalCoverTemplate(filepath.Join(packRoot, originalCoverPackID, originalCoverPackVersion), "fixture")
	if err != nil {
		t.Fatal(err)
	}
	catalog := Discover(root)
	catalog.Templates = append(catalog.Templates, original)
	current := catalogProvider
	t.Cleanup(func() { catalogProvider = current })
	catalogProvider = func(RenderInput) Catalog { return catalog }
	for _, preset := range catalog.Templates {
		t.Run(preset.PackID+"/"+preset.PackVersion+"/"+preset.StyleID, func(t *testing.T) {
			off, on := false, true
			in := RenderInput{
				WorkspaceRoot: root, SourceImage: imagePath, TemplateID: preset.ID, PackID: preset.PackID, PackVersion: preset.PackVersion,
				PackContentSHA256: preset.PackContentSHA256, StyleID: preset.StyleID, BrandID: preset.BrandID, TemplateSHA256: preset.TemplateSHA256,
				Title: "中国舞\n身韵训练", Detail: "课堂片段", FocusX: .5, FocusY: .42, Outputs: []OutputSpec{{Width: 540, Height: 720}},
				StyleOverrides: &StyleOverrides{}, PreviewOnly: true,
			}
			preview, err := Render(assets, in)
			if err != nil {
				t.Fatal(err)
			}
			if preview.Quality.TitleLines != 2 || len(preview.PreviewLayers) < 3 {
				t.Fatalf("preset has no editable title layers: %+v", preview.Quality)
			}
			left, right, top, bottom := 12, 85, 18, 48
			frameWidth, frameInset, frameOpacity := 4, 7, 68
			detailGap, textBottom, grainStrength := 6, 91, 54
			in.FocusX = .15
			in.Adjustments = Adjustments{Brightness: 12}
			in.Outputs = []OutputSpec{{Width: 540, Height: 540}}
			in.Typography = &Typography{PlainBackground: &off, Title: &TextOverride{Font: "noto-serif", FontSize: 48, Color: "#123456", Outline: &off, Bold: &off}}
			in.TitleLayout = &TitleLayout{Lines: []TitleLinePlacement{{Align: "left", X: &left, Y: &top}, {Align: "right", X: &right, Y: &bottom}}}
			in.StyleOverrides = &StyleOverrides{Frame: &on, Accent: &off, Grain: &on, Seal: &off,
				FrameWidth: &frameWidth, FrameInset: &frameInset, FrameOpacity: &frameOpacity, FrameColor: "#ccaa77",
				DetailGap: &detailGap, TextBottom: &textBottom, GrainStrength: &grainStrength}
			changed, err := Render(assets, in)
			if err != nil {
				t.Fatal(err)
			}
			a, b := changed.Quality.TextBoxes[0], changed.Quality.TextBoxes[1]
			if a.Align != "left" || b.Align != "right" || a.Color != "#123456" || math.Abs(a.X-.12*540) > 1e-6 ||
				math.Abs(b.Y-.48*540) > 1e-6 || math.Abs(b.X+b.Width-.85*540) > 1e-6 || changed.PreviewDataURL == preview.PreviewDataURL {
				t.Fatalf("overrides did not reach the render: %+v %+v", a, b)
			}
			in.PreviewOnly = false
			in.OutputDir = "checked-output"
			export, err := Render(assets, in)
			if err != nil || len(export.Files) != 1 || export.Quality.TextBoxes[0] != a || export.Quality.TextBoxes[1] != b {
				t.Fatalf("preview geometry differs from export: %v", err)
			}
		})
	}
}
