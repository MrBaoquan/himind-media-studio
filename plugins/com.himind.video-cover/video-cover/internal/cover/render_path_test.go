package cover

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestResolveOutputDirKeepsWorkspaceDefaultsAndAcceptsSelectedAbsolutePath(t *testing.T) {
	root := t.TempDir()
	workspaceOutput, err := resolveOutputDir(root, filepath.Join("输出", "封面"))
	if err != nil {
		t.Fatal(err)
	}
	if workspaceOutput != filepath.Join(root, "输出", "封面") {
		t.Fatalf("workspace output = %q", workspaceOutput)
	}
	if _, err = resolveOutputDir(root, filepath.Join("..", "outside")); err == nil {
		t.Fatal("relative path escaped workspace")
	}

	selected := filepath.Join(t.TempDir(), "export here")
	output, err := resolveOutputDir(root, selected)
	if err != nil {
		t.Fatal(err)
	}
	if output != selected {
		t.Fatalf("selected output = %q, want %q", output, selected)
	}

	extRepo := t.TempDir()
	if err := os.WriteFile(filepath.Join(extRepo, "extensions.json"), []byte("{}"), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err = resolveOutputDir(extRepo, filepath.Join("输出", "封面")); err == nil || !strings.Contains(err.Error(), "扩展开发目录") {
		t.Fatalf("expected extension repo output guard error, got: %v", err)
	}
}
