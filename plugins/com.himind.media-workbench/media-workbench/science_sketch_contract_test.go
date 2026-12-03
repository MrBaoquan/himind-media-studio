package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRepositoryScienceSketchContractAcceptsRealSceneStory(t *testing.T) {
	repositoryRoot := filepath.Clean(filepath.Join(pluginRoot(), "..", "..", ".."))
	source := filepath.Join(repositoryRoot, "style-packs", "science-sketch", "template")
	pack, err := readCodeStylePack(source)
	if err != nil {
		t.Fatal(err)
	}
	if pack.DataContract.ID != "science-sketch.scene-story" ||
		pack.DataContract.Version != "1.0.0" ||
		pack.DataContract.Projection != codeDataProjectionScienceSceneStory ||
		pack.DataContract.SchemaFile != "input/data.schema.json" {
		t.Fatalf("unexpected science-sketch renderer contract: %#v", pack.DataContract)
	}

	raw, err := os.ReadFile(filepath.Join(source, "input", "data.json"))
	if err != nil {
		t.Fatal(err)
	}
	var data map[string]any
	if err := json.Unmarshal(raw, &data); err != nil {
		t.Fatal(err)
	}
	scenes := asMapSlice(data["scenes"])
	if len(scenes) != 6 {
		t.Fatalf("fixture scenes = %d, want 6", len(scenes))
	}
	if asString(scenes[0]["note"]) == "" {
		t.Fatal("fixture must exercise the optional note field")
	}

	issues, err := validateCodeRendererInput(source, pack, data)
	if err != nil || len(issues) != 0 {
		t.Fatalf("science-sketch fixture should satisfy its contract: issues=%#v err=%v", issues, err)
	}

	projected, err := projectCreativeRendererInput(creativePackage{Production: map[string]any{
		"duration_seconds": 45.0,
		"data":             data,
	}}, pack.DataContract.Projection)
	if err != nil {
		t.Fatal(err)
	}
	if !jsonValuesEqual(projected, data) {
		t.Fatal("science scene projection must preserve the complete creative data")
	}

	brokenScenes := make([]any, len(scenes))
	for index, scene := range scenes {
		copyScene := make(map[string]any, len(scene))
		for key, value := range scene {
			copyScene[key] = value
		}
		brokenScenes[index] = copyScene
	}
	brokenScenes[0].(map[string]any)["end"] = 4.0
	broken := make(map[string]any, len(data))
	for key, value := range data {
		broken[key] = value
	}
	broken["scenes"] = brokenScenes
	if _, err := projectCreativeRendererInput(creativePackage{Production: map[string]any{
		"duration_seconds": 45.0,
		"data":             broken,
	}}, pack.DataContract.Projection); err == nil || !strings.Contains(err.Error(), "without gaps or overlaps") {
		t.Fatalf("non-contiguous scene story must be rejected, got %v", err)
	}
}

func TestScienceSketchContractRejectsUnknownSceneField(t *testing.T) {
	source := filepath.Join(filepath.Clean(filepath.Join(pluginRoot(), "..", "..", "..")), "style-packs", "science-sketch", "template")
	pack, err := readCodeStylePack(source)
	if err != nil {
		t.Fatal(err)
	}
	data := map[string]any{
		"title": "t", "subtitle": "s", "source": "src",
		"scenes": []any{map[string]any{
			"id": "s1", "type": "title", "start": 0.0, "end": 1.0,
			"kicker": "k", "title": "title", "caption": "caption", "unexpected": true,
		}},
	}
	issues, err := validateCodeRendererInput(source, pack, data)
	if err != nil {
		t.Fatal(err)
	}
	if !hasIssueCode(issues, "data_contract_additional_property") {
		t.Fatalf("unknown scene fields must be rejected: %#v", issues)
	}
}
