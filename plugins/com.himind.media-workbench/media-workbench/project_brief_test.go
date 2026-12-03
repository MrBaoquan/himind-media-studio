package main

import (
	"path/filepath"
	"testing"
)

func TestProjectGetReturnsStructuredBriefForCodeProject(t *testing.T) {
	root := t.TempDir()
	source := writeCodeDemo(t, root)
	if err := writeJSON(filepath.Join(source, "input", "brief.json"), map[string]any{
		"goal":             "表达返乡循环",
		"audience":         "离乡务工者",
		"platform":         "douyin",
		"duration_seconds": 34,
		"tone":             "克制、温暖、真实",
	}); err != nil {
		t.Fatal(err)
	}
	imported, rpcErr := projectImport(requestInput{WorkspaceRoot: root, Name: "code-demo", SourceDir: "code-demo"})
	if rpcErr != nil {
		t.Fatalf("project import: %s", rpcErr.Message)
	}
	item := imported.(map[string]any)["project"].(project)
	result, rpcErr := projectGet(requestInput{WorkspaceRoot: root, ProjectID: item.ID})
	if rpcErr != nil {
		t.Fatalf("project get: %s", rpcErr.Message)
	}
	brief, ok := result.(map[string]any)["brief"].(map[string]any)
	if !ok {
		t.Fatalf("project get brief = %#v", result.(map[string]any)["brief"])
	}
	if brief["goal"] != "表达返乡循环" || brief["audience"] != "离乡务工者" || brief["platform"] != "douyin" {
		t.Fatalf("unexpected structured brief: %#v", brief)
	}
}

func TestProjectGetFallsBackToProjectCreativeBrief(t *testing.T) {
	root := t.TempDir()
	item := project{ID: "brief-fallback", Name: "brief-fallback", Mode: "code", CreativeBrief: "只读目标"}
	brief, ok := projectBriefForResponse(root, item).(map[string]any)
	if !ok || brief["goal"] != "只读目标" {
		t.Fatalf("fallback brief = %#v", projectBriefForResponse(root, item))
	}
}
