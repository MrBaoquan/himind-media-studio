package main

import (
	"reflect"
	"testing"

	"himind-plugin/media-workbench/internal/himindjsonrpc"
)

func TestCreativePathPresetRoundTrip(t *testing.T) {
	root := t.TempDir()
	cases := []struct {
		id             string
		stylePack      string
		styleVersion   string
		requiredData   []string
		requiredAssets []string
	}{
		{id: "mv", stylePack: "lyric-karaoke", styleVersion: "1.0.0", requiredData: []string{"scenes", "lyric_cues", "source_manifest"}, requiredAssets: []string{"music", "scene_reference"}},
		{id: "drama", stylePack: "comic-panel", styleVersion: "1.0.0", requiredData: []string{"scenes", "characters", "script"}, requiredAssets: []string{"characters", "locations"}},
		{id: "explainer", stylePack: "science-sketch", styleVersion: "0.1.1", requiredData: []string{"scenes", "claims", "sources"}, requiredAssets: []string{"sources"}},
		{id: "source_cut", stylePack: "editorial-minimal", styleVersion: "1.0.0", requiredData: []string{"source_media", "timeline"}, requiredAssets: []string{"source_media"}},
		{id: "style_transfer", stylePack: "painted-animation", styleVersion: "1.0.0", requiredData: []string{"scenes", "style_profile", "source_manifest"}, requiredAssets: []string{"reference_video", "scene_reference"}},
	}
	for _, tc := range cases {
		t.Run(tc.id, func(t *testing.T) {
			created, rpcErr := handle(himindjsonrpc.Request{Method: "media.workbench.creative.create", Params: mustJSON(t, map[string]any{
				"workspace_root": root,
				"title":          "路径预设 " + tc.id,
				"brief": map[string]any{
					"goal": "验证创作路径持久化", "creative_path": tc.id, "creative_path_preset_version": "1.0.0",
				},
			})})
			if rpcErr != nil {
				t.Fatal(rpcErr)
			}
			item := created.(map[string]any)["creative"].(creativePackage)
			updated, rpcErr := handle(himindjsonrpc.Request{Method: "media.workbench.creative.update", Params: mustJSON(t, map[string]any{
				"workspace_root": root,
				"creative_id":    item.ID,
				"section":        "production",
				"value": map[string]any{
					"mode": "code", "style_pack": tc.stylePack, "style_version": tc.styleVersion,
					"duration_seconds": 30, "required_data": tc.requiredData, "required_assets": tc.requiredAssets,
					"quality_gates": []string{"safe_area", "determinism"},
				},
			})})
			if rpcErr != nil {
				t.Fatal(rpcErr)
			}
			item = updated.(map[string]any)["creative"].(creativePackage)
			loaded, err := loadCreative(root, item.ID)
			if err != nil {
				t.Fatal(err)
			}
			brief := asMap(loaded.Brief)
			production := asMap(loaded.Production)
			if asString(brief["creative_path"]) != tc.id || asString(brief["creative_path_preset_version"]) != "1.0.0" {
				t.Fatalf("creative path identity did not round-trip: %#v", brief)
			}
			if asString(production["style_pack"]) != tc.stylePack || asString(production["style_version"]) != tc.styleVersion {
				t.Fatalf("style defaults did not round-trip: %#v", production)
			}
			if !reflect.DeepEqual(asStringSlice(production["required_data"]), tc.requiredData) || !reflect.DeepEqual(asStringSlice(production["required_assets"]), tc.requiredAssets) {
				t.Fatalf("path requirements did not round-trip: %#v", production)
			}
		})
	}
}
