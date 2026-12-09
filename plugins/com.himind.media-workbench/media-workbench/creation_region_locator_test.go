package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRegionLocatorKeepsLocalSourceAndLabels(t *testing.T) {
	root, output := t.TempDir(), t.TempDir()
	base := []byte(`{"type":"FeatureCollection","features":[{"type":"Feature","properties":{"role":"region","name":"Anhui"},"geometry":{"type":"Polygon","coordinates":[[[115,30],[120,30],[120,35],[115,30]]]}}]}`)
	if err := os.WriteFile(filepath.Join(root, "area.geojson"), base, 0644); err != nil {
		t.Fatal(err)
	}
	input := map[string]any{
		"base_map": "area.geojson", "source_label": "  Natural Earth  ",
		"target":     map[string]any{"label": "Hefei", "position": []float64{117.2, 31.8}},
		"references": []any{map[string]any{"label": "Anqing", "position": []float64{117, 30.5}}},
	}
	if err := writeRegionLocatorInput(root, output, input); err != nil {
		t.Fatal(err)
	}
	var scene map[string]any
	if err := readJSON(filepath.Join(output, "scene.json"), &scene); err != nil {
		t.Fatal(err)
	}
	if scene["source_label"] != "Natural Earth" || asMap(scene["target"])["label"] != "Hefei" {
		t.Fatalf("wrong scene payload: %#v", scene)
	}
	input["base_map"] = filepath.Join(output, "base-map.geojson")
	if err := writeRegionLocatorInput(root, output, input); err == nil {
		t.Fatal("accepted a map outside the workspace")
	}
}

func TestRegionLocatorInputIdentityIncludesBasemapBytes(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "area.geojson")
	ref := creationRef{ID: "region-locator", PackID: "region-locator"}
	shot := map[string]any{"id": "shot-1", "creation_inputs": map[string]any{"base_map": "area.geojson"}}
	identity := func(data string) string {
		t.Helper()
		if err := os.WriteFile(path, []byte(data), 0644); err != nil {
			t.Fatal(err)
		}
		record, err := creationRenderIdentity(root, creativePackage{}, shot, ref)
		if err != nil {
			t.Fatal(err)
		}
		return record.InputHash
	}
	if identity("first") == identity("second") {
		t.Fatal("replacement map retained the prior creation input hash")
	}
}
