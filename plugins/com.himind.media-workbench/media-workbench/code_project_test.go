package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSetEnvironmentVariableReplacesCaseInsensitiveKey(t *testing.T) {
	env := setEnvironmentVariable([]string{"PATH=bin", "TMP=old", "temp=older", "TMPDIR=legacy"}, "TEMP", `C:\project\out\.tmp`)
	values := map[string][]string{}
	for _, entry := range env {
		name, value, ok := strings.Cut(entry, "=")
		if ok {
			values[strings.ToUpper(name)] = append(values[strings.ToUpper(name)], value)
		}
	}
	if got := values["TEMP"]; len(got) != 1 || got[0] != `C:\project\out\.tmp` {
		t.Fatalf("TEMP entries = %#v", got)
	}
	if got := values["TMP"]; len(got) != 1 || got[0] != "old" {
		t.Fatalf("TMP entries = %#v", got)
	}
}

func writeCodeDemo(t *testing.T, root string) string {
	t.Helper()
	source := filepath.Join(root, "code-demo")
	if err := os.MkdirAll(filepath.Join(source, "reel"), 0755); err != nil {
		t.Fatalf("mkdir source: %v", err)
	}
	files := map[string]string{
		"style-pack.json": `{"schema":"himind.video.style-pack.v1","id":"demo-style","version":"0.1.0","name":"Demo","renderer":"browser-code","entry":"render.mjs","video_out":"out/video.mp4","preview":{"sheet_out":"out/check/sheet.jpg","strip_out":"out/check/strip.jpg","stills_out":"out/stills"},"duration_seconds":10}`,
		"package.json":    `{"name":"demo","private":true,"type":"module"}`,
		"STORYBOARD.md":   "# Demo\n\n## Reads\n\n- 标题入场\n- 数据卡\n",
		"render.mjs":      "// demo renderer\\n// --sheet --strip --stills --frames --encode\\n",
		"reel/reel.js":    "export const version = 1;\n",
	}
	for name, content := range files {
		path := filepath.Join(source, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatalf("mkdir %s: %v", name, err)
		}
		if err := os.WriteFile(path, []byte(content), 0644); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}
	return source
}

func writeCodeInputContract(t *testing.T, source string, schema map[string]any) {
	t.Helper()
	manifestPath := filepath.Join(source, "style-pack.json")
	raw, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatal(err)
	}
	var manifest map[string]any
	if err := json.Unmarshal(raw, &manifest); err != nil {
		t.Fatal(err)
	}
	manifest["data_contract"] = map[string]any{
		"id": "demo.renderer-input", "version": "1.0.0",
		"projection": codeDataProjectionCreativeIdentity, "schema_file": "input/data.schema.json",
	}
	if err := writeJSON(manifestPath, manifest); err != nil {
		t.Fatal(err)
	}
	if err := writeJSON(filepath.Join(source, "input", "data.schema.json"), schema); err != nil {
		t.Fatal(err)
	}
}

func writeLyricCueInputContract(t *testing.T, source string) {
	t.Helper()
	manifestPath := filepath.Join(source, "style-pack.json")
	raw, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatal(err)
	}
	var manifest map[string]any
	if err := json.Unmarshal(raw, &manifest); err != nil {
		t.Fatal(err)
	}
	manifest["data_contract"] = map[string]any{
		"id": "demo.lyric-cues", "version": "1.0.0",
		"projection": codeDataProjectionLyricCues, "schema_file": "input/data.schema.json",
	}
	if err := writeJSON(manifestPath, manifest); err != nil {
		t.Fatal(err)
	}
	if err := writeJSON(filepath.Join(source, "input", "data.schema.json"), map[string]any{
		"type": "object", "required": []any{"duration", "subtitles"}, "additionalProperties": false,
		"properties": map[string]any{
			"duration": map[string]any{"type": "number", "minimum": 0.1},
			"subtitles": map[string]any{
				"type": "array", "minItems": 1, "items": map[string]any{
					"type": "object", "required": []any{"start", "end", "text"}, "additionalProperties": false,
					"properties": map[string]any{
						"start": map[string]any{"type": "number", "minimum": 0},
						"end":   map[string]any{"type": "number", "minimum": 0},
						"text":  map[string]any{"type": "string"},
					},
				},
			},
		},
	}); err != nil {
		t.Fatal(err)
	}
}

func writeSceneScheduleInputContract(t *testing.T, source string) {
	t.Helper()
	manifestPath := filepath.Join(source, "style-pack.json")
	raw, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatal(err)
	}
	var manifest map[string]any
	if err := json.Unmarshal(raw, &manifest); err != nil {
		t.Fatal(err)
	}
	manifest["data_contract"] = map[string]any{
		"id": "demo.scene-schedule", "version": "1.0.0",
		"projection": codeDataProjectionSceneSchedule, "schema_file": "input/data.schema.json",
	}
	if err := writeJSON(manifestPath, manifest); err != nil {
		t.Fatal(err)
	}
	if err := writeJSON(filepath.Join(source, "input", "data.schema.json"), map[string]any{
		"type": "object", "required": []any{"duration", "scenes"}, "additionalProperties": false,
		"properties": map[string]any{
			"duration": map[string]any{"type": "number", "minimum": 0.1},
			"scenes": map[string]any{
				"type": "array", "minItems": 1, "items": map[string]any{
					"type": "object", "required": []any{"id", "start", "end"}, "additionalProperties": true,
					"properties": map[string]any{
						"id":    map[string]any{"type": "string"},
						"start": map[string]any{"type": "number", "minimum": 0},
						"end":   map[string]any{"type": "number", "minimum": 0},
					},
				},
			},
		},
	}); err != nil {
		t.Fatal(err)
	}
}

func TestCodeDataContractRejectsUnsupportedSchemaKeywords(t *testing.T) {
	root := t.TempDir()
	source := writeCodeDemo(t, root)
	writeCodeInputContract(t, source, map[string]any{
		"type": "object", "properties": map[string]any{
			"title": map[string]any{"type": "string", "pattern": "^valid$"},
		},
	})
	pack, err := readCodeStylePack(source)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := validateCodeRendererInput(source, pack, map[string]any{"title": "invalid"}); err == nil || !strings.Contains(err.Error(), `unsupported data contract schema keyword "pattern"`) {
		t.Fatalf("unsupported schema keyword must fail closed, got %v", err)
	}
}

func TestCreativeLyricCueProjectionIsDeterministicAndRejectsDrift(t *testing.T) {
	root := t.TempDir()
	source := writeCodeDemo(t, root)
	writeLyricCueInputContract(t, source)
	imported, rpcErr := projectImport(requestInput{WorkspaceRoot: root, Name: "code-demo", SourceDir: "code-demo"})
	if rpcErr != nil {
		t.Fatalf("project import: %s", rpcErr.Message)
	}
	projectItem := imported.(map[string]any)["project"].(project)
	cues := []any{
		map[string]any{"start": 0.0, "end": 2.5, "text": "故乡"},
		map[string]any{"start": 2.5, "end": 5.0, "text": "麦地"},
	}
	creative := creativePackage{
		Version: creativePackageVersion, ID: "creative-lyric-projection", Revision: 1, Status: "draft", Title: "Lyric projection",
		Production: map[string]any{
			"duration_seconds": 5.0,
			"data":             map[string]any{"lyric_cues": cues},
		},
	}
	if err := writeCreative(root, &creative); err != nil {
		t.Fatal(err)
	}
	projected, err := projectCreativeRendererInput(creative, codeDataProjectionLyricCues)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]any{"duration": 5.0, "subtitles": cues}
	if !jsonValuesEqual(projected, want) {
		t.Fatalf("unexpected lyric cue projection: %#v", projected)
	}
	creativeHash, err := creativeRevisionSnapshotHash(root, creative.ID, creative.Revision)
	if err != nil {
		t.Fatal(err)
	}
	written, rpcErr := projectDataWrite(requestInput{
		WorkspaceRoot: root, ProjectID: projectItem.ID, CreativeID: creative.ID,
		CreativeRevision: creative.Revision, CreativeHash: creativeHash, Data: projected,
	})
	if rpcErr != nil {
		t.Fatalf("write projected renderer input: %s", rpcErr.Message)
	}
	updated := written.(map[string]any)["project"].(project)
	if updated.RendererInputValidation != "verified" || updated.RendererInputProjection != codeDataProjectionLyricCues {
		t.Fatalf("projection provenance not persisted: %+v", updated)
	}
	beforeData, err := os.ReadFile(filepath.Join(source, "input", "data.json"))
	if err != nil {
		t.Fatal(err)
	}
	drifted := map[string]any{
		"duration": 5.0,
		"subtitles": []any{
			map[string]any{"start": 0.0, "end": 2.4, "text": "故乡"},
			cues[1],
		},
	}
	_, rpcErr = projectDataWrite(requestInput{
		WorkspaceRoot: root, ProjectID: projectItem.ID, CreativeID: creative.ID,
		CreativeRevision: creative.Revision, CreativeHash: creativeHash, Data: drifted,
	})
	if rpcErr == nil || !strings.Contains(rpcErr.Message, "differs from the bound CreativePackage projection") {
		t.Fatalf("drifted cue timing should be rejected, got %#v", rpcErr)
	}
	afterData, err := os.ReadFile(filepath.Join(source, "input", "data.json"))
	if err != nil {
		t.Fatal(err)
	}
	if string(afterData) != string(beforeData) {
		t.Fatal("rejected cue timing drift mutated renderer input")
	}
}

func TestCreativeLyricCueProjectionRejectsInvalidSourceTiming(t *testing.T) {
	tests := []struct {
		name     string
		duration any
		cues     any
	}{
		{name: "missing duration", cues: []any{map[string]any{"start": 0.0, "end": 1.0, "text": "cue"}}},
		{name: "empty cues", duration: 5.0, cues: []any{}},
		{name: "cue exceeds duration", duration: 5.0, cues: []any{map[string]any{"start": 4.0, "end": 6.0, "text": "cue"}}},
		{name: "reversed timing", duration: 5.0, cues: []any{map[string]any{"start": 3.0, "end": 2.0, "text": "cue"}}},
		{name: "blank text", duration: 5.0, cues: []any{map[string]any{"start": 0.0, "end": 1.0, "text": " "}}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			creative := creativePackage{Production: map[string]any{
				"duration_seconds": test.duration,
				"data":             map[string]any{"lyric_cues": test.cues},
			}}
			if _, err := projectCreativeRendererInput(creative, codeDataProjectionLyricCues); err == nil {
				t.Fatal("invalid lyric cue source must fail before renderer input is written")
			}
		})
	}
}

func TestCreativeSceneScheduleProjectionPreservesOverlapsAndRejectsDrift(t *testing.T) {
	root := t.TempDir()
	source := writeCodeDemo(t, root)
	writeSceneScheduleInputContract(t, source)
	imported, rpcErr := projectImport(requestInput{WorkspaceRoot: root, Name: "code-demo", SourceDir: "code-demo"})
	if rpcErr != nil {
		t.Fatalf("project import: %s", rpcErr.Message)
	}
	projectItem := imported.(map[string]any)["project"].(project)
	scenes := []any{
		map[string]any{"id": "scene-station", "start": 0.0, "end": 4.1, "label": "站台"},
		map[string]any{"id": "scene-field", "start": 3.1, "end": 8.6, "label": "麦地"},
	}
	creative := creativePackage{
		Version: creativePackageVersion, ID: "creative-scene-schedule", Revision: 1, Status: "draft", Title: "Scene schedule",
		Production: map[string]any{
			"duration_seconds": 10.0,
			"data":             map[string]any{"scene_schedule": scenes},
		},
	}
	if err := writeCreative(root, &creative); err != nil {
		t.Fatal(err)
	}
	projected, err := projectCreativeRendererInput(creative, codeDataProjectionSceneSchedule)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]any{"duration": 10.0, "scenes": scenes}
	if !jsonValuesEqual(projected, want) {
		t.Fatalf("unexpected scene schedule projection: %#v", projected)
	}
	creativeHash, err := creativeRevisionSnapshotHash(root, creative.ID, creative.Revision)
	if err != nil {
		t.Fatal(err)
	}
	written, rpcErr := projectDataWrite(requestInput{
		WorkspaceRoot: root, ProjectID: projectItem.ID, CreativeID: creative.ID,
		CreativeRevision: creative.Revision, CreativeHash: creativeHash, Data: projected,
	})
	if rpcErr != nil {
		t.Fatalf("write projected renderer input: %s", rpcErr.Message)
	}
	updated := written.(map[string]any)["project"].(project)
	if updated.RendererInputValidation != "verified" || updated.RendererInputProjection != codeDataProjectionSceneSchedule {
		t.Fatalf("scene schedule provenance not persisted: %+v", updated)
	}
	beforeData, err := os.ReadFile(filepath.Join(source, "input", "data.json"))
	if err != nil {
		t.Fatal(err)
	}
	drifted := map[string]any{
		"duration": 10.0,
		"scenes": []any{
			map[string]any{"id": "scene-station", "start": 0.0, "end": 4.0, "label": "站台"},
			scenes[1],
		},
	}
	_, rpcErr = projectDataWrite(requestInput{
		WorkspaceRoot: root, ProjectID: projectItem.ID, CreativeID: creative.ID,
		CreativeRevision: creative.Revision, CreativeHash: creativeHash, Data: drifted,
	})
	if rpcErr == nil || !strings.Contains(rpcErr.Message, "differs from the bound CreativePackage projection") {
		t.Fatalf("drifted scene timing should be rejected, got %#v", rpcErr)
	}
	afterData, err := os.ReadFile(filepath.Join(source, "input", "data.json"))
	if err != nil {
		t.Fatal(err)
	}
	if string(afterData) != string(beforeData) {
		t.Fatal("rejected scene schedule drift mutated renderer input")
	}
}

func TestCreativeSceneScheduleProjectionRejectsInvalidSource(t *testing.T) {
	tests := []struct {
		name     string
		duration any
		scenes   any
	}{
		{name: "missing duration", scenes: []any{map[string]any{"id": "a", "start": 0.0, "end": 1.0}}},
		{name: "empty schedule", duration: 5.0, scenes: []any{}},
		{name: "scene is not an object", duration: 5.0, scenes: []any{"scene"}},
		{name: "duplicate id", duration: 5.0, scenes: []any{map[string]any{"id": "a", "start": 0.0, "end": 1.0}, map[string]any{"id": "a", "start": 1.0, "end": 2.0}}},
		{name: "id has surrounding whitespace", duration: 5.0, scenes: []any{map[string]any{"id": " scene-a ", "start": 0.0, "end": 1.0}}},
		{name: "negative start", duration: 5.0, scenes: []any{map[string]any{"id": "a", "start": -1.0, "end": 1.0}}},
		{name: "empty interval", duration: 5.0, scenes: []any{map[string]any{"id": "a", "start": 2.0, "end": 2.0}}},
		{name: "exceeds duration", duration: 5.0, scenes: []any{map[string]any{"id": "a", "start": 4.0, "end": 6.0}}},
		{name: "start order regresses", duration: 5.0, scenes: []any{map[string]any{"id": "a", "start": 2.0, "end": 3.0}, map[string]any{"id": "b", "start": 1.0, "end": 4.0}}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			creative := creativePackage{Production: map[string]any{
				"duration_seconds": test.duration,
				"data":             map[string]any{"scene_schedule": test.scenes},
			}}
			if _, err := projectCreativeRendererInput(creative, codeDataProjectionSceneSchedule); err == nil {
				t.Fatal("invalid scene schedule must fail before renderer input is written")
			}
		})
	}
}

func TestProjectModeDefaultsToTemplate(t *testing.T) {
	if got := projectMode(project{}); got != "template" {
		t.Fatalf("projectMode(empty) = %q", got)
	}
	if got := projectMode(project{Mode: "code"}); got != "code" {
		t.Fatalf("projectMode(code) = %q", got)
	}
}

func TestHashCodeSourceIgnoresGeneratedOutputs(t *testing.T) {
	root := t.TempDir()
	source := writeCodeDemo(t, root)
	first, err := hashCodeSource(source)
	if err != nil {
		t.Fatalf("hash: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(source, "out"), 0755); err != nil {
		t.Fatalf("mkdir out: %v", err)
	}
	if err := os.WriteFile(filepath.Join(source, "out", "sheet.jpg"), []byte("generated"), 0644); err != nil {
		t.Fatalf("write out: %v", err)
	}
	if err := os.WriteFile(filepath.Join(source, "package-lock.json"), []byte("lock"), 0644); err != nil {
		t.Fatalf("write lock: %v", err)
	}
	second, err := hashCodeSource(source)
	if err != nil {
		t.Fatalf("hash: %v", err)
	}
	if first != second {
		t.Fatalf("generated outputs changed source hash: %s != %s", first, second)
	}
	if err := os.WriteFile(filepath.Join(source, "reel", "reel.js"), []byte("export const version = 2;\n"), 0644); err != nil {
		t.Fatalf("edit source: %v", err)
	}
	third, err := hashCodeSource(source)
	if err != nil {
		t.Fatalf("hash: %v", err)
	}
	if third == second {
		t.Fatal("source edit did not change hash")
	}
}

func TestCodeProjectImportSyncAndContext(t *testing.T) {
	root := t.TempDir()
	writeCodeDemo(t, root)
	result, rpcErr := projectImport(requestInput{WorkspaceRoot: root, Name: "code-demo", SourceDir: "code-demo"})
	if rpcErr != nil {
		t.Fatalf("import: %s", rpcErr.Message)
	}
	payload := result.(map[string]any)
	item := payload["project"].(project)
	if item.Mode != "code" || item.StylePack != "demo-style" || item.SourceHash == "" {
		t.Fatalf("unexpected imported project: %+v", item)
	}
	if item.SourceDir != "code-demo" || item.Entry != "render.mjs" {
		t.Fatalf("unexpected source fields: %+v", item)
	}

	if err := os.WriteFile(filepath.Join(root, "code-demo", "reel", "reel.js"), []byte("export const version = 3;\n"), 0644); err != nil {
		t.Fatalf("edit: %v", err)
	}
	syncResult, rpcErr := projectSync(requestInput{WorkspaceRoot: root, ProjectID: item.ID})
	if rpcErr != nil {
		t.Fatalf("sync: %s", rpcErr.Message)
	}
	syncPayload := syncResult.(map[string]any)
	if syncPayload["changed"] != true {
		t.Fatalf("sync did not detect change: %#v", syncPayload)
	}
	updated := syncPayload["project"].(project)
	if updated.PreviewStatus != "stale" || updated.Revision != item.Revision+1 {
		t.Fatalf("unexpected synced project: %+v", updated)
	}

	contextResult, rpcErr := projectContext(requestInput{WorkspaceRoot: root, ProjectID: item.ID})
	if rpcErr != nil {
		t.Fatalf("context: %s", rpcErr.Message)
	}
	contextPayload := contextResult.(map[string]any)
	if contextPayload["mode"] != "code" {
		t.Fatalf("context mode = %v", contextPayload["mode"])
	}
	if contextPayload["storyboard"] == "" {
		t.Fatal("context is missing storyboard")
	}
}

func TestCodeProjectQualityRequiresPreview(t *testing.T) {
	root := t.TempDir()
	writeCodeDemo(t, root)
	result, rpcErr := projectImport(requestInput{WorkspaceRoot: root, Name: "code-demo", SourceDir: "code-demo"})
	if rpcErr != nil {
		t.Fatalf("import: %s", rpcErr.Message)
	}
	item := result.(map[string]any)["project"].(project)
	quality, rpcErr := qualityCheck(requestInput{WorkspaceRoot: root, ProjectID: item.ID})
	if rpcErr != nil {
		t.Fatalf("quality: %s", rpcErr.Message)
	}
	payload := quality.(map[string]any)
	if payload["passed"] != false {
		t.Fatalf("quality should fail without preview: %#v", payload)
	}
	render, rpcErr := renderStart(requestInput{WorkspaceRoot: root, ProjectID: item.ID})
	if rpcErr != nil {
		t.Fatalf("render: %s", rpcErr.Message)
	}
	renderPayload := render.(map[string]any)
	if renderPayload["state"] != "blocked" {
		t.Fatalf("render should be blocked before preview: %#v", renderPayload)
	}
}
func TestStylePackValidate(t *testing.T) {
	root := t.TempDir()
	writeCodeDemo(t, root)
	result, rpcErr := stylePackValidate(requestInput{WorkspaceRoot: root, SourceDir: "code-demo"})
	if rpcErr != nil {
		t.Fatalf("stylepack.validate: %s", rpcErr.Message)
	}
	payload := result.(map[string]any)
	if payload["valid"] != true {
		t.Fatalf("valid style pack rejected: %#v", payload["issues"])
	}
	pack := payload["style_pack"].(codeStylePack)
	if pack.ID != "demo-style" || pack.DurationSeconds != 10 {
		t.Fatalf("unexpected pack: %+v", pack)
	}
}
func TestProjectDataWrite(t *testing.T) {
	root := t.TempDir()
	writeCodeDemo(t, root)
	result, rpcErr := projectImport(requestInput{WorkspaceRoot: root, Name: "code-demo", SourceDir: "code-demo"})
	if rpcErr != nil {
		t.Fatalf("import: %s", rpcErr.Message)
	}
	item := result.(map[string]any)["project"].(project)
	written, rpcErr := projectDataWrite(requestInput{
		WorkspaceRoot: root,
		ProjectID:     item.ID,
		Data: map[string]any{
			"title": "2025 省会 GDP",
			"items": []any{
				map[string]any{"name": "合肥", "value": 120},
				map[string]any{"name": "芜湖", "value": 98},
			},
		},
		Brief: map[string]any{"goal": "排名动画"},
	})
	if rpcErr != nil {
		t.Fatalf("data.write: %s", rpcErr.Message)
	}
	payload := written.(map[string]any)
	if _, err := os.Stat(filepath.Join(root, "code-demo", "input", "data.json")); err != nil {
		t.Fatalf("data.json missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "code-demo", "input", "brief.json")); err != nil {
		t.Fatalf("brief.json missing: %v", err)
	}
	updated := payload["project"].(project)
	if updated.PreviewStatus != "stale" || updated.Revision != item.Revision+1 {
		t.Fatalf("unexpected project after data write: %+v", updated)
	}
	if updated.SourceCreativeID != "" || updated.SourceCreativeRevision != 0 || updated.SourceCreativeHash != "" {
		t.Fatalf("legacy data.write unexpectedly assigned creative lineage: %+v", updated)
	}
}

func TestProjectDataWriteValidatesRendererContractAndCreativeIdentity(t *testing.T) {
	root := t.TempDir()
	source := writeCodeDemo(t, root)
	schema := map[string]any{
		"type": "object", "required": []any{"title", "subtitles"}, "additionalProperties": true,
		"properties": map[string]any{
			"title": map[string]any{"type": "string"},
			"subtitles": map[string]any{
				"type": "array", "minItems": 1,
				"items": map[string]any{"type": "object", "required": []any{"start", "end", "text"}, "properties": map[string]any{
					"start": map[string]any{"type": "number"}, "end": map[string]any{"type": "number"}, "text": map[string]any{"type": "string"},
				}},
			},
		},
	}
	writeCodeInputContract(t, source, schema)
	validated, rpcErr := stylePackValidate(requestInput{WorkspaceRoot: root, SourceDir: "code-demo"})
	if rpcErr != nil || validated.(map[string]any)["valid"] != true {
		t.Fatalf("contract-bearing style pack should validate: result=%#v err=%v", validated, rpcErr)
	}

	imported, rpcErr := projectImport(requestInput{WorkspaceRoot: root, Name: "code-demo", SourceDir: "code-demo"})
	if rpcErr != nil {
		t.Fatalf("project import: %s", rpcErr.Message)
	}
	projectItem := imported.(map[string]any)["project"].(project)
	data := map[string]any{"title": "来自稿件", "subtitles": []any{map[string]any{"start": 0.0, "end": 2.0, "text": "故乡"}}}
	creative := creativePackage{
		Version: creativePackageVersion, ID: "creative-renderer", Revision: 1, Status: "draft", Title: "Renderer contract",
		Production: map[string]any{"data": data},
	}
	if err := writeCreative(root, &creative); err != nil {
		t.Fatal(err)
	}
	creativeHash, err := creativeRevisionSnapshotHash(root, creative.ID, creative.Revision)
	if err != nil {
		t.Fatal(err)
	}
	written, rpcErr := projectDataWrite(requestInput{
		WorkspaceRoot: root, ProjectID: projectItem.ID, CreativeID: creative.ID,
		CreativeRevision: creative.Revision, CreativeHash: creativeHash, Data: data,
	})
	if rpcErr != nil {
		t.Fatalf("contract-bound data.write: %s", rpcErr.Message)
	}
	updated := written.(map[string]any)["project"].(project)
	canonical, err := json.Marshal(data)
	if err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256(canonical)
	wantHash := hex.EncodeToString(digest[:])
	if updated.RendererInputContractID != "demo.renderer-input" || updated.RendererInputContractVersion != "1.0.0" || updated.RendererInputProjection != codeDataProjectionCreativeIdentity || updated.RendererInputDataSHA256 != wantHash || updated.RendererInputValidation != "verified" {
		t.Fatalf("renderer input lineage mismatch: %+v", updated)
	}
	sourceRoot, err := sourceRootForProject(root, updated)
	if err != nil {
		t.Fatal(err)
	}
	var writtenData map[string]any
	if err := readJSON(filepath.Join(sourceRoot, "input", "data.json"), &writtenData); err != nil {
		t.Fatal(err)
	}
	if !jsonValuesEqual(writtenData, data) {
		t.Fatalf("renderer input differs from CreativePackage production.data: %#v", writtenData)
	}
	dataPath := filepath.Join(sourceRoot, "input", "data.json")
	projectPath := filepath.Join(root, metadataDir, projectDir, updated.ID, "project.json")
	beforeData, err := os.ReadFile(dataPath)
	if err != nil {
		t.Fatal(err)
	}
	beforeProject, err := os.ReadFile(projectPath)
	if err != nil {
		t.Fatal(err)
	}
	_, rpcErr = projectDataWrite(requestInput{
		WorkspaceRoot: root, ProjectID: updated.ID, CreativeID: creative.ID,
		CreativeRevision: creative.Revision, CreativeHash: creativeHash,
		Data: map[string]any{"title": "调用方改写", "subtitles": data["subtitles"]},
	})
	if rpcErr == nil || !strings.Contains(rpcErr.Message, "differs from the bound CreativePackage projection") {
		t.Fatalf("changed renderer projection should be rejected, got %#v", rpcErr)
	}
	creative.Revision++
	creative.Production["data"] = map[string]any{"title": "缺少字幕", "subtitles": []any{map[string]any{"start": 0.0, "end": 2.0}}}
	if err := writeCreative(root, &creative); err != nil {
		t.Fatal(err)
	}
	creativeHash, err = creativeRevisionSnapshotHash(root, creative.ID, creative.Revision)
	if err != nil {
		t.Fatal(err)
	}
	_, rpcErr = projectDataWrite(requestInput{
		WorkspaceRoot: root, ProjectID: updated.ID, CreativeID: creative.ID,
		CreativeRevision: creative.Revision, CreativeHash: creativeHash, Data: asMap(creative.Production["data"]),
	})
	if rpcErr == nil || !strings.Contains(rpcErr.Message, "does not satisfy data_contract") {
		t.Fatalf("schema-invalid renderer input should be rejected, got %#v", rpcErr)
	}
	for path, before := range map[string][]byte{dataPath: beforeData, projectPath: beforeProject} {
		after, readErr := os.ReadFile(path)
		if readErr != nil || string(after) != string(before) {
			t.Fatalf("rejected projection mutated %s: err=%v", path, readErr)
		}
	}
}

func TestProjectDataWriteBindsCreativeRevisionAndHash(t *testing.T) {
	root := t.TempDir()
	writeCodeDemo(t, root)
	imported, rpcErr := projectImport(requestInput{WorkspaceRoot: root, Name: "code-demo", SourceDir: "code-demo"})
	if rpcErr != nil {
		t.Fatalf("import: %s", rpcErr.Message)
	}
	item := imported.(map[string]any)["project"].(project)
	creative := creativePackage{Version: creativePackageVersion, ID: "creative-lineage", Revision: 5, Status: "draft", Title: "Lineage fixture"}
	if err := writeCreative(root, &creative); err != nil {
		t.Fatalf("write creative: %v", err)
	}
	creativeHash, err := creativeRevisionSnapshotHash(root, creative.ID, creative.Revision)
	if err != nil {
		t.Fatalf("hash creative revision: %v", err)
	}
	written, rpcErr := projectDataWrite(requestInput{
		WorkspaceRoot:    root,
		ProjectID:        item.ID,
		CreativeID:       creative.ID,
		CreativeRevision: creative.Revision,
		CreativeHash:     creativeHash,
		Data:             map[string]any{"title": "Bound source"},
	})
	if rpcErr != nil {
		t.Fatalf("data.write: %s", rpcErr.Message)
	}
	payload := written.(map[string]any)
	updated := payload["project"].(project)
	if updated.SourceCreativeID != creative.ID || updated.SourceCreativeRevision != creative.Revision || updated.SourceCreativeHash != creativeHash {
		t.Fatalf("creative lineage not persisted: %+v", updated)
	}
	if payload["creative_hash"] != creativeHash {
		t.Fatalf("response creative_hash = %v, want %s", payload["creative_hash"], creativeHash)
	}
	sourceRoot, err := sourceRootForProject(root, updated)
	if err != nil {
		t.Fatalf("resolve project source root: %v", err)
	}
	dataPath := filepath.Join(sourceRoot, "input", "data.json")
	data, err := os.ReadFile(dataPath)
	if err != nil {
		t.Fatalf("read renderer input: %v", err)
	}
	if !strings.Contains(string(data), `"Bound source"`) {
		t.Fatalf("renderer input does not contain written data: %s", data)
	}
	actualSourceHash, err := hashCodeSource(sourceRoot)
	if err != nil {
		t.Fatalf("rehash renderer source: %v", err)
	}
	if payload["source_hash"] != actualSourceHash || updated.SourceHash != actualSourceHash {
		t.Fatalf("source hash does not cover written renderer input: response=%v project=%s actual=%s", payload["source_hash"], updated.SourceHash, actualSourceHash)
	}
	if err := os.WriteFile(dataPath, []byte(`{"title":"detached"}`+"\n"), 0644); err != nil {
		t.Fatalf("mutate isolated renderer input: %v", err)
	}
	driftedSourceHash, err := hashCodeSource(sourceRoot)
	if err != nil {
		t.Fatalf("rehash modified renderer source: %v", err)
	}
	if driftedSourceHash == actualSourceHash {
		t.Fatal("renderer input change did not change the project source hash")
	}
	creative.Status = "materialized"
	creative.Approval = map[string]any{"approved_revision": creative.Revision}
	creative.Links = map[string]any{"project_id": item.ID}
	if err := writeCreative(root, &creative); err != nil {
		t.Fatalf("rewrite creative workflow state: %v", err)
	}
	afterWorkflowUpdate, err := creativeRevisionSnapshotHash(root, creative.ID, creative.Revision)
	if err != nil {
		t.Fatalf("rehash creative revision: %v", err)
	}
	if afterWorkflowUpdate != creativeHash {
		t.Fatalf("workflow-only creative update changed provenance hash: %s != %s", afterWorkflowUpdate, creativeHash)
	}
}

func TestProjectDataWriteRejectsStaleCreativeRevisionBeforeMutation(t *testing.T) {
	root := t.TempDir()
	writeCodeDemo(t, root)
	imported, rpcErr := projectImport(requestInput{WorkspaceRoot: root, Name: "code-demo", SourceDir: "code-demo"})
	if rpcErr != nil {
		t.Fatalf("import: %s", rpcErr.Message)
	}
	item := imported.(map[string]any)["project"].(project)
	creative := creativePackage{Version: creativePackageVersion, ID: "creative-stale", Revision: 1, Status: "draft", Title: "Stale fixture"}
	if err := writeCreative(root, &creative); err != nil {
		t.Fatalf("write initial creative: %v", err)
	}
	staleHash, err := creativeRevisionSnapshotHash(root, creative.ID, creative.Revision)
	if err != nil {
		t.Fatalf("hash initial revision: %v", err)
	}
	creative.Revision++
	creative.Title = "Updated fixture"
	if err := writeCreative(root, &creative); err != nil {
		t.Fatalf("write updated creative: %v", err)
	}

	dataPath := filepath.Join(root, item.SourceDir, "input", "data.json")
	briefPath := filepath.Join(root, item.SourceDir, "input", "brief.json")
	if err := os.MkdirAll(filepath.Dir(dataPath), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dataPath, []byte("existing data\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(briefPath, []byte("existing brief\n"), 0644); err != nil {
		t.Fatal(err)
	}
	projectPath := filepath.Join(root, metadataDir, projectDir, item.ID, "project.json")
	beforeData, err := os.ReadFile(dataPath)
	if err != nil {
		t.Fatal(err)
	}
	beforeBrief, err := os.ReadFile(briefPath)
	if err != nil {
		t.Fatal(err)
	}
	beforeProject, err := os.ReadFile(projectPath)
	if err != nil {
		t.Fatal(err)
	}

	_, rpcErr = projectDataWrite(requestInput{
		WorkspaceRoot:    root,
		ProjectID:        item.ID,
		CreativeID:       creative.ID,
		CreativeRevision: 1,
		CreativeHash:     staleHash,
		Data:             map[string]any{"title": "must not be written"},
		Brief:            map[string]any{"goal": "must not be written"},
	})
	if rpcErr == nil || !strings.Contains(rpcErr.Message, "creative revision conflict") {
		t.Fatalf("expected creative revision conflict, got %#v", rpcErr)
	}
	for path, before := range map[string][]byte{dataPath: beforeData, briefPath: beforeBrief, projectPath: beforeProject} {
		after, readErr := os.ReadFile(path)
		if readErr != nil {
			t.Fatalf("read %s after conflict: %v", path, readErr)
		}
		if string(after) != string(before) {
			t.Fatalf("stale write mutated %s", path)
		}
	}
}

func TestWebCopyScaleFilterUsesLongEdge(t *testing.T) {
	cases := map[int]string{
		1280: "scale='if(gte(iw,ih),min(1280,iw),-2)':'if(gte(iw,ih),-2,min(1280,ih))'",
		0:    "scale='if(gte(iw,ih),min(1280,iw),-2)':'if(gte(iw,ih),-2,min(1280,ih))'",
		720:  "scale='if(gte(iw,ih),min(720,iw),-2)':'if(gte(iw,ih),-2,min(720,ih))'",
	}
	for input, want := range cases {
		if got := webCopyScaleFilter(input); got != want {
			t.Fatalf("webCopyScaleFilter(%d) = %q, want %q", input, got, want)
		}
	}
}

func TestEffectiveWorkerCountRespectsStylePackLimit(t *testing.T) {
	cases := []struct{ requested, max, want int }{
		{0, 0, 1}, {4, 0, 4}, {4, 1, 1}, {3, 2, 2}, {-1, 2, 1},
	}
	for _, c := range cases {
		if got := effectiveWorkerCount(c.requested, c.max); got != c.want {
			t.Fatalf("effectiveWorkerCount(%d,%d)=%d want %d", c.requested, c.max, got, c.want)
		}
	}
}

func TestScienceSceneStoryProjectionRequiresCompleteOrderedTimeline(t *testing.T) {
	validProduction := func() map[string]any {
		return map[string]any{
			"duration_seconds": 72.0,
			"data": map[string]any{
				"title": "合肥，有一轮“人造太阳”", "subtitle": "EAST 托卡马克如何把太阳的聚变搬到地球", "source": "中国科学院合肥物质科学研究院 / EAST · ITER",
				"scenes": []any{
					map[string]any{"id": "hook", "type": "image", "start": 0.0, "end": 5.0, "kicker": "HEFEI / FUSION", "title": "标题", "caption": "说明", "image": "/assets/hook.jpg", "ai": true},
					map[string]any{"id": "east", "type": "tokamak", "start": 5.0, "end": 72.0, "kicker": "01 / EAST", "title": "托卡马克", "caption": "磁场约束", "labels": []any{"真空室", "超导磁体"}},
				},
			},
		}
	}
	creative := creativePackage{Production: validProduction()}
	projected, err := projectCreativeRendererInput(creative, codeDataProjectionScienceSceneStory)
	if err != nil {
		t.Fatal(err)
	}
	if !jsonValuesEqual(projected, validProduction()["data"]) {
		t.Fatalf("science projection must preserve production data: %#v", projected)
	}

	cases := []struct {
		name   string
		mutate func(map[string]any)
	}{
		{"missing image", func(p map[string]any) {
			delete(p["data"].(map[string]any)["scenes"].([]any)[0].(map[string]any), "image")
		}},
		{"blank title", func(p map[string]any) { p["data"].(map[string]any)["title"] = " " }},
		{"overlap", func(p map[string]any) {
			p["data"].(map[string]any)["scenes"].([]any)[1].(map[string]any)["start"] = 4.0
		}},
		{"gap", func(p map[string]any) {
			p["data"].(map[string]any)["scenes"].([]any)[1].(map[string]any)["start"] = 6.0
		}},
		{"short ending", func(p map[string]any) { p["data"].(map[string]any)["scenes"].([]any)[1].(map[string]any)["end"] = 71.0 }},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			production := validProduction()
			test.mutate(production)
			if _, err := projectCreativeRendererInput(creativePackage{Production: production}, codeDataProjectionScienceSceneStory); err == nil {
				t.Fatal("invalid science scene story must be rejected")
			}
		})
	}
}
func writeDataStoryInputContract(t *testing.T, source string) {
	t.Helper()
	manifestPath := filepath.Join(source, "style-pack.json")
	raw, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatal(err)
	}
	var manifest map[string]any
	if err := json.Unmarshal(raw, &manifest); err != nil {
		t.Fatal(err)
	}
	manifest["data_contract"] = map[string]any{
		"id": "data-story-items", "version": "1.0.0",
		"projection": codeDataProjectionDataStoryItems, "schema_file": "input/data.schema.json",
	}
	if err := writeJSON(manifestPath, manifest); err != nil {
		t.Fatal(err)
	}
	if err := writeJSON(filepath.Join(source, "input", "data.schema.json"), map[string]any{
		"type": "object", "required": []any{"title", "subtitle", "unit", "source", "items", "duration"}, "additionalProperties": false,
		"properties": map[string]any{
			"title": map[string]any{"type": "string"}, "subtitle": map[string]any{"type": "string"},
			"unit": map[string]any{"type": "string"}, "source": map[string]any{"type": "string"},
			"duration": map[string]any{"type": "integer", "minimum": 4, "maximum": 30},
			"items": map[string]any{
				"type": "array", "minItems": 3, "maxItems": 6,
				"items": map[string]any{
					"type": "object", "required": []any{"name", "value", "order"}, "additionalProperties": false,
					"properties": map[string]any{
						"name": map[string]any{"type": "string"}, "value": map[string]any{"type": "number", "minimum": 0},
						"order": map[string]any{"type": "integer", "minimum": 1, "maximum": 6},
					},
				},
			},
		},
	}); err != nil {
		t.Fatal(err)
	}
}

func TestCreativeDataStoryProjectionBindsCompleteItems(t *testing.T) {
	root := t.TempDir()
	source := writeCodeDemo(t, root)
	writeDataStoryInputContract(t, source)
	imported, rpcErr := projectImport(requestInput{WorkspaceRoot: root, Name: "code-demo", SourceDir: "code-demo"})
	if rpcErr != nil {
		t.Fatalf("project import: %s", rpcErr.Message)
	}
	projectItem := imported.(map[string]any)["project"].(project)
	items := []any{
		map[string]any{"name": "上海", "value": 92.0, "order": 1.0},
		map[string]any{"name": "深圳", "value": 88.0, "order": 2.0},
		map[string]any{"name": "杭州", "value": 84.0, "order": 3.0},
		map[string]any{"name": "成都", "value": 81.0, "order": 4.0},
		map[string]any{"name": "南京", "value": 76.0, "order": 5.0},
	}
	creative := creativePackage{
		Version: creativePackageVersion, ID: "creative-data-story", Revision: 1, Status: "draft", Title: "Data story",
		Production: map[string]any{
			"duration_seconds": 10.0,
			"data": map[string]any{
				"title": "五城夜间活跃度", "subtitle": "夜间活跃度对比｜示例数据", "unit": "指数（示例）",
				"source": "示例数据，发布前核对来源", "items": items, "duration": 10.0,
			},
		},
	}
	if err := writeCreative(root, &creative); err != nil {
		t.Fatal(err)
	}
	projected, err := projectCreativeRendererInput(creative, codeDataProjectionDataStoryItems)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]any{
		"title": "五城夜间活跃度", "subtitle": "夜间活跃度对比｜示例数据", "unit": "指数（示例）",
		"source": "示例数据，发布前核对来源", "items": items, "duration": 10.0,
	}
	if !jsonValuesEqual(projected, want) {
		t.Fatalf("unexpected data-story projection: %#v", projected)
	}
	pack, err := readCodeStylePack(source)
	if err != nil {
		t.Fatal(err)
	}
	issues, err := validateCodeRendererInput(source, pack, projected)
	if err != nil || len(issues) != 0 {
		t.Fatalf("projected data-story input must satisfy schema: issues=%#v err=%v", issues, err)
	}
	creativeHash, err := creativeRevisionSnapshotHash(root, creative.ID, creative.Revision)
	if err != nil {
		t.Fatal(err)
	}
	written, rpcErr := projectDataWrite(requestInput{
		WorkspaceRoot: root, ProjectID: projectItem.ID, CreativeID: creative.ID,
		CreativeRevision: creative.Revision, CreativeHash: creativeHash, Data: projected,
	})
	if rpcErr != nil {
		t.Fatalf("write projected data-story input: %s", rpcErr.Message)
	}
	updated := written.(map[string]any)["project"].(project)
	if updated.RendererInputValidation != "verified" || updated.RendererInputProjection != codeDataProjectionDataStoryItems || updated.RendererInputContractID != "data-story-items" {
		t.Fatalf("data-story provenance not persisted: %+v", updated)
	}
	beforeData, err := os.ReadFile(filepath.Join(source, "input", "data.json"))
	if err != nil {
		t.Fatal(err)
	}
	drifted := map[string]any{
		"title": "五城夜间活跃度", "subtitle": "夜间活跃度对比｜示例数据", "unit": "指数（示例）",
		"source": "示例数据，发布前核对来源", "duration": 10.0,
		"items": []any{items[0], items[1], items[2], items[3], map[string]any{"name": "南京", "value": 99.0, "order": 5.0}},
	}
	_, rpcErr = projectDataWrite(requestInput{
		WorkspaceRoot: root, ProjectID: projectItem.ID, CreativeID: creative.ID,
		CreativeRevision: creative.Revision, CreativeHash: creativeHash, Data: drifted,
	})
	if rpcErr == nil || !strings.Contains(rpcErr.Message, "differs from the bound CreativePackage projection") {
		t.Fatalf("drifted data-story values should be rejected, got %#v", rpcErr)
	}
	afterData, err := os.ReadFile(filepath.Join(source, "input", "data.json"))
	if err != nil {
		t.Fatal(err)
	}
	if string(afterData) != string(beforeData) {
		t.Fatal("rejected data-story drift mutated renderer input")
	}
	creative.Production["data"] = map[string]any{"title": "too short", "subtitle": "x", "unit": "", "source": "x", "items": items[:2], "duration": 10.0}
	if _, err := projectCreativeRendererInput(creative, codeDataProjectionDataStoryItems); err == nil || !strings.Contains(err.Error(), "3 to 6") {
		t.Fatalf("data-story projection must reject fewer than three items, got %v", err)
	}
}
