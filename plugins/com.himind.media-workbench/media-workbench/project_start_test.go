package main

import "testing"

func TestEmptyEditingProjectDoesNotRequireTemplateOrStyle(t *testing.T) {
	root := t.TempDir()
	for _, mode := range []string{"source_cut", "blank"} {
		result, rpcErr := projectCreate(requestInput{WorkspaceRoot: root, Name: "start-" + mode, OpenMode: mode, CreativeBrief: "保留用户的创作想法"})
		if rpcErr != nil {
			t.Fatal(rpcErr)
		}
		item := result.(map[string]any)["project"].(project)
		persisted, err := loadProject(root, item.ID)
		if err != nil {
			t.Fatal(err)
		}
		if persisted.Mode != mode || persisted.Template != "" || persisted.Style != "" || persisted.CreativeBrief != "保留用户的创作想法" {
			t.Fatalf("unexpected project: %#v", persisted)
		}
	}
	if _, rpcErr := projectCreate(requestInput{WorkspaceRoot: root, Name: "legacy-needs-template"}); rpcErr == nil {
		t.Fatal("template-based callers must still supply valid template/style")
	}
}
