package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func projectRebuildFixture(t *testing.T, shots []any) (string, project, creativePackage) {
	t.Helper()
	root := t.TempDir()
	source := writeCodeDemo(t, root)
	writeCodeInputContract(t, source, map[string]any{
		"type": "object", "required": []any{"title", "subtitles"}, "additionalProperties": true,
		"properties": map[string]any{
			"title": map[string]any{"type": "string"},
			"subtitles": map[string]any{
				"type": "array", "minItems": 1, "items": map[string]any{"type": "object", "required": []any{"start", "end", "text"}, "properties": map[string]any{
					"start": map[string]any{"type": "number"}, "end": map[string]any{"type": "number"}, "text": map[string]any{"type": "string"},
				}},
			},
		},
	})
	imported, rpcErr := projectImport(requestInput{WorkspaceRoot: root, Name: "code-demo", SourceDir: "code-demo"})
	if rpcErr != nil {
		t.Fatalf("project import: %s", rpcErr.Message)
	}
	item := imported.(map[string]any)["project"].(project)
	creative := creativePackage{
		Version: creativePackageVersion, ID: "creative-rebuild", Revision: 1, Status: "draft", Title: "重建计划",
		Production: map[string]any{"data": map[string]any{"title": "故乡", "subtitles": []any{map[string]any{"start": 0.0, "end": 2.0, "text": "麦地"}}}},
		Storyboard: map[string]any{"shots": shots},
	}
	if err := writeCreative(root, &creative); err != nil {
		t.Fatal(err)
	}
	creativeHash, err := creativeRevisionSnapshotHash(root, creative.ID, creative.Revision)
	if err != nil {
		t.Fatal(err)
	}
	item.SourceCreativeID = creative.ID
	item.SourceCreativeRevision = creative.Revision
	item.SourceCreativeHash = creativeHash
	item.Revision++
	if err := writeJSON(filepath.Join(root, metadataDir, projectDir, item.ID, "project.json"), item); err != nil {
		t.Fatal(err)
	}
	return root, item, creative
}

func TestProjectRebuildPlanIsReadOnlyAndBlocksWithoutSelectedVideoTakes(t *testing.T) {
	root, item, creative := projectRebuildFixture(t, []any{map[string]any{"id": "shot1", "shot": "video", "duration_seconds": 5.0}})
	paths := []string{
		filepath.Join(root, metadataDir, projectDir, item.ID, "project.json"),
		filepath.Join(creativeRoot(root, creative.ID), "creative.json"),
		timelineStorePath(root, item.ID),
	}
	before := map[string][]byte{}
	for _, path := range paths {
		raw, err := os.ReadFile(path)
		if err == nil {
			before[path] = raw
		} else if !os.IsNotExist(err) {
			t.Fatal(err)
		}
	}
	result, rpcErr := projectRebuildPlanCapability(requestInput{WorkspaceRoot: root, ProjectID: item.ID})
	if rpcErr != nil {
		t.Fatalf("rebuild plan: %s", rpcErr.Message)
	}
	plan := result.(map[string]any)
	if plan["state"] != "blocked" || plan["read_only"] != true {
		t.Fatalf("plan must be blocked and read-only: %#v", plan)
	}
	blockers := plan["blockers"].([]string)
	if !contains(blockers, "NO_SELECTED_VIDEO_TAKES") {
		t.Fatalf("missing selected Take blocker: %#v", blockers)
	}
	if steps := plan["steps"].([]map[string]any); len(steps) != 0 {
		t.Fatalf("blocked plan must not offer writes: %#v", steps)
	}
	for _, path := range paths {
		after, err := os.ReadFile(path)
		if prior, existed := before[path]; existed {
			if err != nil || string(after) != string(prior) {
				t.Fatalf("read-only plan mutated %s: err=%v", path, err)
			}
		} else if !os.IsNotExist(err) {
			t.Fatalf("read-only plan created %s", path)
		}
	}
}

func TestProjectRebuildPlanReturnsTwoStepMutationPreviewForSelectedMedia(t *testing.T) {
	assetPath := "selected.png"
	root, item, creative := projectRebuildFixture(t, []any{map[string]any{
		"id": "shot1", "shot": "image", "duration_seconds": 5.0, "selected_take_id": "take-selected",
		"takes": []any{map[string]any{"id": "take-selected", "status": "selected", "kind": "image", "path": assetPath, "sha256": "sha-selected"}},
	}})
	writeTinyPNG(t, filepath.Join(root, assetPath))
	result, rpcErr := projectRebuildPlanCapability(requestInput{WorkspaceRoot: root, ProjectID: item.ID, CreativeID: creative.ID, Transition: "fade", TransitionFrames: 6})
	if rpcErr != nil {
		t.Fatalf("rebuild plan: %s", rpcErr.Message)
	}
	plan := result.(map[string]any)
	if plan["state"] != "ready" || plan["read_only"] != true {
		t.Fatalf("selected media should produce a ready plan: %#v", plan)
	}
	steps := plan["steps"].([]map[string]any)
	if len(steps) != 2 || steps[0]["capability"] != "media.workbench.project.data.write" || steps[1]["capability"] != "media.workbench.timeline.from-creative" {
		t.Fatalf("unexpected rebuild steps: %#v", steps)
	}
	renderer := plan["renderer_input"].(map[string]any)
	if renderer["contract_id"] != "demo.renderer-input" || len(asString(renderer["data_sha256"])) != 64 {
		t.Fatalf("renderer input preview missing: %#v", renderer)
	}
	timeline := plan["timeline"].(map[string]any)
	if asInt(timeline["clip_count"]) != 1 || asString(timeline["fingerprint"]) == "" {
		t.Fatalf("timeline preview missing: %#v", timeline)
	}
}

func TestProjectRebuildPlanRejectsCreativeOutsideProjectBinding(t *testing.T) {
	root, item, _ := projectRebuildFixture(t, nil)
	_, rpcErr := projectRebuildPlanCapability(requestInput{WorkspaceRoot: root, ProjectID: item.ID, CreativeID: "creative-other"})
	if rpcErr == nil || !strings.Contains(rpcErr.Message, "must match") {
		t.Fatalf("expected binding mismatch rejection, got %#v", rpcErr)
	}
}
