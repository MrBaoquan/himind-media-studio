package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func mvSceneLyricsCreative() creativePackage {
	return creativePackage{
		Version: creativePackageVersion, ID: "creative-mv-projection", Revision: 1, Status: "draft",
		Production: map[string]any{
			"duration_seconds": 8,
			"data": map[string]any{
				"scenes": []any{
					map[string]any{"id": "scene-station", "start": 0.0, "end": 3.0, "label": "站台"},
					map[string]any{"id": "scene-field", "start": 2.5, "end": 8.0, "label": "麦地"},
				},
				"lyric_cues": []any{
					map[string]any{"start": 0.0, "end": 3.0, "text": "出发"},
					map[string]any{"start": 3.0, "end": 8.0, "text": "故乡"},
				},
			},
		},
	}
}

func TestMVSceneLyricsProjectionPreservesExistingCreativeShape(t *testing.T) {
	projected, err := projectCreativeRendererInput(mvSceneLyricsCreative(), codeDataProjectionMVSceneLyrics)
	if err != nil {
		t.Fatal(err)
	}
	if numberFloat(projected["duration"]) != 8 {
		t.Fatalf("duration = %#v", projected["duration"])
	}
	scenes := asMapSlice(projected["scenes"])
	if len(scenes) != 2 || asString(scenes[0]["id"]) != "scene-station" || asString(scenes[1]["id"]) != "scene-field" {
		t.Fatalf("scenes changed: %#v", projected["scenes"])
	}
	cues := asMapSlice(projected["subtitles"])
	if len(cues) != 2 || asString(cues[1]["text"]) != "故乡" {
		t.Fatalf("lyrics changed: %#v", projected["subtitles"])
	}
}

func TestMVSceneLyricsProjectionRejectsInvalidSource(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*creativePackage)
		want   string
	}{
		{"missing scenes", func(c *creativePackage) { delete(asMap(c.Production["data"]), "scenes") }, "data.scenes"},
		{"missing cues", func(c *creativePackage) { delete(asMap(c.Production["data"]), "lyric_cues") }, "data.lyric_cues"},
		{"scene out of bounds", func(c *creativePackage) { asMapSlice(asMap(c.Production["data"])["scenes"])[1]["end"] = 9.0 }, "MV scene 2"},
		{"cue empty", func(c *creativePackage) { asMapSlice(asMap(c.Production["data"])["lyric_cues"])[0]["text"] = "  " }, "requires non-empty text"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			creative := mvSceneLyricsCreative()
			tc.mutate(&creative)
			_, err := projectCreativeRendererInput(creative, codeDataProjectionMVSceneLyrics)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %v, want %q", err, tc.want)
			}
		})
	}
}

func TestMVSceneLyricsSchemaUsesSupportedKeywordSubset(t *testing.T) {
	root := t.TempDir()
	sourceRoot := writeCodeDemo(t, root)
	schemaPath := filepath.Join(sourceRoot, "input", "data.schema.json")
	if err := os.MkdirAll(filepath.Dir(schemaPath), 0755); err != nil {
		t.Fatal(err)
	}
	if err := writeJSON(schemaPath, map[string]any{
		"type": "object", "required": []any{"duration", "scenes", "subtitles"}, "additionalProperties": true,
		"properties": map[string]any{
			"duration": map[string]any{"type": "number", "minimum": 0.1},
			"scenes": map[string]any{"type": "array", "minItems": 1, "items": map[string]any{
				"type": "object", "required": []any{"id", "start", "end"}, "additionalProperties": true,
				"properties": map[string]any{"id": map[string]any{"type": "string"}, "start": map[string]any{"type": "number", "minimum": 0}, "end": map[string]any{"type": "number", "minimum": 0}, "label": map[string]any{"type": "string"}},
			}},
			"subtitles": map[string]any{"type": "array", "minItems": 1, "items": map[string]any{
				"type": "object", "required": []any{"start", "end", "text"}, "additionalProperties": true,
				"properties": map[string]any{"start": map[string]any{"type": "number", "minimum": 0}, "end": map[string]any{"type": "number", "minimum": 0}, "text": map[string]any{"type": "string"}},
			}},
		},
	}); err != nil {
		t.Fatal(err)
	}
	manifestPath := filepath.Join(sourceRoot, "style-pack.json")
	var manifest map[string]any
	if err := readJSON(manifestPath, &manifest); err != nil {
		t.Fatal(err)
	}
	manifest["data_contract"] = map[string]any{"id": "mv.test", "version": "1.0.0", "projection": codeDataProjectionMVSceneLyrics, "schema_file": "input/data.schema.json"}
	if err := writeJSON(manifestPath, manifest); err != nil {
		t.Fatal(err)
	}
	pack, err := readCodeStylePack(sourceRoot)
	if err != nil {
		t.Fatal(err)
	}
	projected, err := projectCreativeRendererInput(mvSceneLyricsCreative(), codeDataProjectionMVSceneLyrics)
	if err != nil {
		t.Fatal(err)
	}
	issues, err := validateCodeRendererInput(sourceRoot, pack, projected)
	if err != nil || len(issues) != 0 {
		t.Fatalf("supported MV schema should validate: issues=%#v err=%v", issues, err)
	}
}
