package main

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"testing"
)

func writeCharacterLibraryTestImage(t *testing.T, root, relative string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(relative))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	data, err := base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAusB9Wl2n9sAAAAASUVORK5CYII=")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestCharacterLibrarySaveTracksStandardViewCoverage(t *testing.T) {
	root := t.TempDir()
	writeCharacterLibraryTestImage(t, root, "assets/front.png")
	writeCharacterLibraryTestImage(t, root, "assets/three-quarter.png")
	writeCharacterLibraryTestImage(t, root, "assets/side.png")
	writeCharacterLibraryTestImage(t, root, "assets/back.png")
	result, rpcErr := characterLibrarySaveCapability(requestInput{
		WorkspaceRoot: root,
		Character: map[string]any{
			"id": "char-lin", "name": "林澈", "role": "主角", "status": "approved",
			"appearance": "短发，深蓝风衣", "wardrobe": "深蓝风衣", "tags": []any{"主角", "悬疑"},
			"license":       map[string]any{"type": "original", "commercial_use": true, "source": "user"},
			"voice_profile": map[string]any{"provider": "piper", "voice": "zh_CN-huayan-medium", "status": "approved"},
			"views": []any{
				map[string]any{"view": "front", "path": "assets/front.png", "status": "approved"},
				map[string]any{"view": "three_quarter", "path": "assets/three-quarter.png", "status": "approved"},
				map[string]any{"view": "side", "path": "assets/side.png", "status": "approved"},
				map[string]any{"view": "back", "path": "assets/back.png", "status": "approved"},
			},
		},
	})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	payload := result.(map[string]any)
	character := asMap(payload["character"])
	coverage := asMap(character["coverage"])
	if asString(coverage["state"]) != "consistent" || asInt(coverage["percent"]) != 100 {
		t.Fatalf("unexpected coverage: %#v", coverage)
	}
	if asString(asMap(character["identity_lock"])["status"]) != "consistent" {
		t.Fatalf("identity lock was not derived: %#v", character["identity_lock"])
	}
	list, rpcErr := characterLibraryListCapability(requestInput{WorkspaceRoot: root})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	if asInt(asMap(list)["total"]) != 1 {
		t.Fatalf("expected one character, got %#v", list)
	}
}

func TestCharacterLibraryImportAndUsageTraceSeriesCreativeAndShots(t *testing.T) {
	root := t.TempDir()
	writeCharacterLibraryTestImage(t, root, "assets/lin-front.png")
	creative := creativePackage{
		ID: "creative-character-library", Title: "角色库测试分集", Revision: 1,
		Characters: map[string]any{"items": []any{map[string]any{"id": "char-lin", "name": "林澈", "continuity_key": "char-lin", "appearance": "短发", "wardrobe": "风衣", "reference_assets": []any{"asset-lin-front"}, "status": "approved"}}},
		Assets:     map[string]any{"items": []any{map[string]any{"id": "asset-lin-front", "type": "character_ref", "path": "assets/lin-front.png", "source": "generated", "license": "original", "status": "approved", "character_id": "char-lin"}}},
		Storyboard: map[string]any{"shots": []any{map[string]any{"id": "shot01", "character_ids": []any{"char-lin"}, "takes": []any{map[string]any{"id": "take01"}}}}},
	}
	if err := writeCreative(root, &creative); err != nil {
		t.Fatal(err)
	}
	series := map[string]any{
		"id": "series-character-library", "title": "角色库测试系列",
		"character_bible": []any{map[string]any{"id": "char-lin", "name": "林澈", "continuity_key": "char-lin", "appearance": "短发", "wardrobe": "风衣", "reference_assets": []any{"asset-lin-front"}, "status": "approved"}},
		"episodes":        []any{map[string]any{"id": "ep-01", "number": 1, "title": "第一集", "creative_id": creative.ID}},
	}
	if err := writeDramaSeries(root, series); err != nil {
		t.Fatal(err)
	}
	result, rpcErr := characterLibraryImportCapability(requestInput{WorkspaceRoot: root, SeriesID: "series-character-library"})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	if asInt(asMap(result)["imported"]) != 1 {
		t.Fatalf("expected one imported character: %#v", result)
	}
	get, rpcErr := characterLibraryGetCapability(requestInput{WorkspaceRoot: root, CharacterID: "char-lin"})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	character := asMap(asMap(get)["character"])
	views := asMapSlice(character["views"])
	if len(views) != 1 || asString(views[0]["path"]) != "assets/lin-front.png" {
		t.Fatalf("reference asset was not projected into views: %#v", views)
	}
	usage := asMap(character["usage"])
	if asInt(usage["series_count"]) != 1 || asInt(usage["episode_count"]) != 1 || asInt(usage["creative_count"]) != 1 || asInt(usage["shot_count"]) != 1 {
		t.Fatalf("usage trace incomplete: %#v", usage)
	}
}

func TestCharacterLibrarySyncAddsLibraryCharacterToCreative(t *testing.T) {
	root := t.TempDir()
	writeCharacterLibraryTestImage(t, root, "assets/front.png")
	creative := creativePackage{ID: "creative-character-sync", Title: "同步测试", Revision: 1, Characters: map[string]any{"items": []any{}}}
	if err := writeCreative(root, &creative); err != nil {
		t.Fatal(err)
	}
	if _, rpcErr := characterLibrarySaveCapability(requestInput{WorkspaceRoot: root, Character: map[string]any{
		"id": "char-lin", "name": "林澈", "status": "approved", "continuity_key": "char-lin",
		"license": map[string]any{"type": "original", "commercial_use": true},
		"views":   []any{map[string]any{"view": "front", "path": "assets/front.png", "status": "approved"}},
	}}); rpcErr != nil {
		t.Fatal(rpcErr)
	}
	result, rpcErr := characterLibrarySyncCapability(requestInput{WorkspaceRoot: root, CreativeID: creative.ID, CharacterIDs: []string{"char-lin"}})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	if asInt(asMap(result)["synced"]) != 1 {
		t.Fatalf("expected one synced character: %#v", result)
	}
	loaded, err := loadCreative(root, creative.ID)
	if err != nil {
		t.Fatal(err)
	}
	characters := asMapSlice(loaded.Characters["items"])
	if len(characters) != 1 || asString(characters[0]["library_character_id"]) != "char-lin" {
		t.Fatalf("character was not synced into creative: %#v", characters)
	}
	if asString(asMap(characters[0]["license"])["type"]) != "original" {
		t.Fatalf("license snapshot missing from synced character: %#v", characters[0])
	}
	snapshot := asMap(characters[0]["character_library_snapshot"])
	if asString(snapshot["character_id"]) != "char-lin" || asInt(snapshot["revision"]) < 1 {
		t.Fatalf("library snapshot missing from synced character: %#v", snapshot)
	}
}
