package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// writeSceneScheduleLyricCueInputContract extends the scene-schedule fixture
// with the subtitle projection. It was originally colocated with the R89 test;
// keeping it in a separate helper file preserves the pre-existing test file
// while allowing Browser-Code integration tests to compile independently.
func writeSceneScheduleLyricCueInputContract(t *testing.T, source string) {
	t.Helper()
	writeSceneScheduleInputContract(t, source)
	manifestPath := filepath.Join(source, "style-pack.json")
	raw, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatal(err)
	}
	var manifest map[string]any
	if err := json.Unmarshal(raw, &manifest); err != nil {
		t.Fatal(err)
	}
	manifest["data_contract"].(map[string]any)["projection"] = codeDataProjectionSceneScheduleLyricCues
	if err := writeJSON(manifestPath, manifest); err != nil {
		t.Fatal(err)
	}
	schemaPath := filepath.Join(source, "input", "data.schema.json")
	raw, err = os.ReadFile(schemaPath)
	if err != nil {
		t.Fatal(err)
	}
	var schema map[string]any
	if err := json.Unmarshal(raw, &schema); err != nil {
		t.Fatal(err)
	}
	properties := schema["properties"].(map[string]any)
	properties["subtitles"] = map[string]any{
		"type": "array", "minItems": 1, "items": map[string]any{
			"type": "object", "required": []any{"start", "end", "text"}, "additionalProperties": true,
			"properties": map[string]any{
				"start": map[string]any{"type": "number", "minimum": 0},
				"end":   map[string]any{"type": "number", "minimum": 0},
				"text":  map[string]any{"type": "string"},
			},
		},
	}
	schema["required"] = append(schema["required"].([]any), "subtitles")
	if err := writeJSON(schemaPath, schema); err != nil {
		t.Fatal(err)
	}
}
