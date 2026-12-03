package main

import (
	"encoding/json"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"himind-plugin/video-cover/internal/cover"
)

func TestBrandPacksRenderCompleteLongCopy(t *testing.T) {
	setupCoverAssetHost(t)
	root := t.TempDir()
	f, err := os.Create(filepath.Join(root, "source.png"))
	if err != nil {
		t.Fatal(err)
	}
	if err = png.Encode(f, image.NewRGBA(image.Rect(0, 0, 640, 960))); err != nil {
		t.Fatal(err)
	}
	f.Close()
	catalog := cover.Discover("")
	if len(catalog.Warnings) > 0 {
		t.Fatal(catalog.Warnings)
	}
	title := "从一间练习室出发看见热爱的力量让每一次认真练习都能在舞台绽放"
	detail := "记录艺术学习里的认真练习看见每一份热爱如何在日常积累中慢慢生长并走向更辽阔的未来"
	for _, template := range catalog.Templates {
		if template.PackID == "" {
			continue
		}
		t.Run(template.PackID+"/"+template.StyleID, func(t *testing.T) {
			in := cover.RenderInput{PackContentSHA256: template.PackContentSHA256, WorkspaceRoot: root, SourceImage: "source.png", OutputDir: template.StyleID, TemplateID: template.ID, PackID: template.PackID, PackVersion: template.PackVersion, StyleID: template.StyleID, BrandID: template.BrandID, TemplateSHA256: template.TemplateSHA256, EngineVersion: template.EngineVersion, Title: title, Detail: detail, Outputs: []cover.OutputSpec{{Width: 540, Height: 720}}}
			result, err := cover.Render(cover.Assets{}, in)
			if err != nil {
				t.Fatal(err)
			}
			if result.PackContentSHA256 == "" || result.PackContentSHA256 != template.PackContentSHA256 || result.PackVersion != "1.0.0" || result.TemplateSHA256 != template.TemplateSHA256 || result.BrandID != template.BrandID {
				t.Fatal("missing template lineage")
			}
			gotTitle, gotDetail := "", ""
			for _, box := range result.Quality.TextBoxes {
				if box.Role == "title" {
					gotTitle += box.Text
				}
				if box.Role == "detail" {
					gotDetail += box.Text
				}
				if box.X < 540*.04 || box.X+box.Width > 540*.96 || box.Y < 720*.03 || box.Y+box.Height > 720*.92 {
					t.Fatalf("unsafe text box: %#v", box)
				}
			}
			if gotTitle != title || gotDetail != detail {
				t.Fatalf("copy truncated: %q / %q", gotTitle, gotDetail)
			}
			in.TemplateSHA256 = strings.Repeat("0", 64)
			if _, err = cover.Render(cover.Assets{}, in); err == nil {
				t.Fatal("changed pack must invalidate rendering")
			}
			in.TemplateSHA256 = ""
			in.PackVersion = "9.0.0"
			if _, err = cover.Render(cover.Assets{}, in); err == nil {
				t.Fatal("missing version must not fall back")
			}
		})
	}
}

func TestLegacyTemplateResolvesToIndependentBrandPack(t *testing.T) {
	setupCoverAssetHost(t)
	data, _ := json.Marshal(cover.RenderInput{TemplateID: cover.TemplateID})
	_ = data
	for _, item := range cover.Discover("").Templates {
		for _, alias := range item.Aliases {
			if alias == cover.TemplateID && item.PackID == "wanmei-shiguang-cover" && item.BrandID == "wanmei-shiguang" {
				return
			}
		}
	}
	t.Fatal("legacy alias missing from independent pack")
}
