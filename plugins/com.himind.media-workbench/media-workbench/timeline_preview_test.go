package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestTimelinePreviewReadPagesWorkspaceMedia(t *testing.T) {
	root := t.TempDir()
	relative := filepath.ToSlash(filepath.Join(".himind-media", "previews", "clip.mp4"))
	path := filepath.Join(root, filepath.FromSlash(relative))
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("abcdefghij"), 0644); err != nil {
		t.Fatal(err)
	}
	result, rpcErr := timelinePreviewReadCapability(requestInput{WorkspaceRoot: root, Path: relative, Offset: 2, MaxBytes: 4})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	payload := result.(map[string]any)
	if payload["kind"] != "video/mp4" || payload["size"] != int64(10) || payload["next_offset"] != int64(6) || payload["eof"] != false {
		t.Fatalf("unexpected preview page: %#v", payload)
	}
	if payload["base64"] != "Y2RlZg==" {
		t.Fatalf("unexpected base64 payload: %#v", payload["base64"])
	}
}

func TestTimelinePreviewRejectsUnsupportedTypes(t *testing.T) {
	root := t.TempDir()
	if _, rpcErr := timelinePreviewReadCapability(requestInput{WorkspaceRoot: root, Path: "notes.txt"}); rpcErr == nil {
		t.Fatal("expected unsupported preview type error")
	}
}
