package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPlaybackVerifiesRegisteredVideo(t *testing.T) {
	root := t.TempDir()
	part := filepath.Join(root, metadataDir, artifactDir, "test.mp4")
	if err := os.MkdirAll(filepath.Dir(part), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(part, []byte("example"), 0600); err != nil {
		t.Fatal(err)
	}
	a, err := makeArtifact("film", "video/mp4", part, "metro", "fixture", true)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HIMIND_MEDIA_STREAM_SECRET", "fixture")
	t.Setenv("HIMIND_MEDIA_STREAM_BASE", "http://127.0.0.1:1234")
	in := requestInput{WorkspaceRoot: root, ArtifactID: a.ID, Playback: true}
	raw, fail := artifactRead(in)
	if fail != nil {
		t.Fatal(fail)
	}
	res := raw.(map[string]any)
	if !strings.HasPrefix(res["stream_url"].(string), "http://127.0.0.1:1234/plugin-media?ticket=") || res["base64"] != nil {
		t.Fatal("expected local playback only")
	}
	in.Offset = 1
	if _, e := artifactRead(in); e == nil {
		t.Fatal("bypassed verification")
	}
	in.Offset = 0
	if err = os.WriteFile(part, []byte("changed"), 0600); err != nil {
		t.Fatal(err)
	}
	if got, fail := artifactRead(in); fail != nil || got.(map[string]any)["integrity"] == "verified" {
		t.Fatalf("same-size preview: %#v %v", got, fail)
	}
	if _, fail := artifactRead(requestInput{WorkspaceRoot: root, ArtifactID: a.ID}); fail == nil {
		t.Fatal("ordinary download bypassed verification")
	}
	if err = os.WriteFile(part, []byte("different"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, e := artifactRead(in); e == nil {
		t.Fatal("accepted changed media")
	}
	t.Setenv("HIMIND_MEDIA_STREAM_BASE", "https://example.invalid")
	if playbackURL(a) != "" {
		t.Fatal("nonlocal playback")
	}
}
