package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestRepositoryLyricKaraokeDeclaresCreativeLyricProjection(t *testing.T) {
	repositoryRoot := filepath.Clean(filepath.Join(pluginRoot(), "..", "..", ".."))
	source := filepath.Join(repositoryRoot, "style-packs", "lyric-karaoke", "template")
	pack, err := readCodeStylePack(source)
	if err != nil {
		t.Fatal(err)
	}
	if pack.DataContract.ID != "lyric-karaoke.renderer-input" || pack.DataContract.Version != "1.0.0" || pack.DataContract.Projection != codeDataProjectionLyricCues || pack.DataContract.SchemaFile != "input/data.schema.json" {
		t.Fatalf("unexpected lyric-karaoke renderer contract: %#v", pack.DataContract)
	}

	creative := creativePackage{Production: map[string]any{
		"duration_seconds": 42.5,
		"data": map[string]any{"lyric_cues": []any{
			map[string]any{"start": 1.25, "end": 7.5, "text": "离乡的人"},
			map[string]any{"start": 7.5, "end": 42.5, "text": "还记得回家的路", "beat_id": "homecoming"},
		}},
	}}
	projected, err := projectCreativeRendererInput(creative, pack.DataContract.Projection)
	if err != nil {
		t.Fatal(err)
	}
	issues, err := validateCodeRendererInput(source, pack, projected)
	if err != nil || len(issues) != 0 {
		t.Fatalf("CreativePackage lyric projection does not satisfy the shipped template contract: issues=%#v err=%v", issues, err)
	}
	if projected["duration"] != 42.5 {
		t.Fatalf("projected duration = %v, want 42.5", projected["duration"])
	}
	if _, ok := projected["lyrics"]; ok {
		t.Fatal("renderer projection must use subtitles, not the legacy lyrics field")
	}

	legacy := map[string]any{"duration": 10.0, "lyrics": []any{map[string]any{"start": 0.0, "end": 5.0, "text": "unbound"}}}
	issues, err = validateCodeRendererInput(source, pack, legacy)
	if err != nil || len(issues) == 0 {
		t.Fatalf("legacy lyric input should fail the declared contract: issues=%#v err=%v", issues, err)
	}
}

func TestProjectDataWriteUsesProjectedLyricDuration(t *testing.T) {
	root := t.TempDir()
	source := writeCodeDemo(t, root)
	writeLyricCueInputContract(t, source)
	imported, rpcErr := projectImport(requestInput{WorkspaceRoot: root, Name: "lyric-duration", SourceDir: "code-demo"})
	if rpcErr != nil {
		t.Fatalf("project import: %s", rpcErr.Message)
	}
	item := imported.(map[string]any)["project"].(project)
	if item.DurationSeconds != 10 {
		t.Fatalf("initial template duration = %v, want 10", item.DurationSeconds)
	}

	creative := creativePackage{
		Version: creativePackageVersion, ID: "creative-lyric-duration", Revision: 1, Status: "draft", Title: "Duration binding",
		Production: map[string]any{
			"duration_seconds": 42.5,
			"data": map[string]any{"lyric_cues": []any{
				map[string]any{"start": 0.0, "end": 42.5, "text": "回家"},
			}},
		},
	}
	if err := writeCreative(root, &creative); err != nil {
		t.Fatal(err)
	}
	creativeHash, err := creativeRevisionSnapshotHash(root, creative.ID, creative.Revision)
	if err != nil {
		t.Fatal(err)
	}
	projected, err := projectCreativeRendererInput(creative, codeDataProjectionLyricCues)
	if err != nil {
		t.Fatal(err)
	}
	written, rpcErr := projectDataWrite(requestInput{
		WorkspaceRoot: root, ProjectID: item.ID, CreativeID: creative.ID,
		CreativeRevision: creative.Revision, CreativeHash: creativeHash, Data: projected,
	})
	if rpcErr != nil {
		t.Fatalf("project.data.write: %s", rpcErr.Message)
	}
	updated := written.(map[string]any)["project"].(project)
	if updated.DurationSeconds != 42.5 || updated.SourceCreativeRevision != creative.Revision || updated.RendererInputValidation != "verified" {
		t.Fatalf("project metadata did not bind renderer duration and creative revision: %#v", updated)
	}
	dataPath := filepath.Join(source, "input", "data.json")
	raw, err := os.ReadFile(dataPath)
	if err != nil {
		t.Fatal(err)
	}
	var rendererInput map[string]any
	if err := json.Unmarshal(raw, &rendererInput); err != nil {
		t.Fatal(err)
	}
	if rendererInput["duration"] != 42.5 {
		t.Fatalf("renderer input duration = %v, want 42.5", rendererInput["duration"])
	}
}
