package main

import (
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
		if template.PackID == "" || template.FixedLayout {
			continue
		}
		t.Run(template.PackID+"/"+template.StyleID, func(t *testing.T) {
			in := cover.RenderInput{PackContentSHA256: template.PackContentSHA256, WorkspaceRoot: root, SourceImage: "source.png", OutputDir: template.StyleID, TemplateID: template.ID, PackID: template.PackID, PackVersion: template.PackVersion, StyleID: template.StyleID, BrandID: template.BrandID, TemplateSHA256: template.TemplateSHA256, EngineVersion: template.EngineVersion, Title: title, Detail: detail, Outputs: []cover.OutputSpec{{Width: 540, Height: 720}}}
			result, err := cover.Render(cover.Assets{}, in)
			if err != nil {
				t.Fatal(err)
			}
			if result.PackContentSHA256 == "" || result.PackContentSHA256 != template.PackContentSHA256 || result.PackVersion != template.PackVersion || result.TemplateSHA256 != template.TemplateSHA256 || result.BrandID != template.BrandID {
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

func TestChineseDanceRendersPackTypographyByDefault(t *testing.T) {
	setupCoverAssetHost(t)
	root := t.TempDir()
	source, err := os.Create(filepath.Join(root, "source.png"))
	if err != nil {
		t.Fatal(err)
	}
	err = png.Encode(source, image.NewRGBA(image.Rect(0, 0, 540, 720)))
	closeErr := source.Close()
	if err != nil || closeErr != nil {
		t.Fatalf("could not prepare frame: %v / %v", err, closeErr)
	}
	for _, item := range cover.Discover("").Templates {
		if item.PackID != "yilu-art-cover" || item.PackVersion != "1.2.0" || item.StyleID != "chinese-dance" {
			continue
		}
		if !item.FixedLayout || item.AspectRatio != "3:4" {
			t.Fatal("Chinese dance cover must use a fixed 3:4 layout")
		}
		in := cover.RenderInput{WorkspaceRoot: root, SourceImage: "source.png", TemplateID: item.ID, PackID: item.PackID, PackVersion: item.PackVersion, StyleID: item.StyleID, TemplateSHA256: item.TemplateSHA256, PackContentSHA256: item.PackContentSHA256, Title: "中国舞练习", Outputs: []cover.OutputSpec{{Width: 540, Height: 720}}}
		result, err := cover.Render(cover.Assets{}, in)
		if err != nil {
			t.Fatal(err)
		}
		boxes := result.Quality.TextBoxes
		if len(boxes) != 3 || boxes[0].Color != "#002FA7" || boxes[0].Y != 108 || boxes[1].Text != "— 中国舞 —" || boxes[1].Y != 626.4 || boxes[2].Color != "#FFFFFF" {
			t.Fatalf("unexpected Chinese dance layout: %+v", boxes)
		}
		return
	}
	t.Fatal("Chinese dance style missing from the cover pack")
}
