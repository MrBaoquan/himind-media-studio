package main

import (
	"os"
	"path/filepath"
	"testing"
)

func writeToolFixture(t *testing.T, name string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte("fixture"), 0o755); err != nil {
		t.Fatalf("write fixture: %v", err)
	}
	return path
}

func TestToolPathPrefersInjectedEnvironment(t *testing.T) {
	path := writeToolFixture(t, "ffmpeg.exe")
	t.Setenv("HIMIND_ENV_FFMPEG", path)
	got, err := toolPath("ffmpeg")
	if err != nil {
		t.Fatalf("toolPath: %v", err)
	}
	if got != path {
		t.Fatalf("path = %q, want %q", got, path)
	}
}

func TestInjectedToolIgnoresMissingPath(t *testing.T) {
	t.Setenv("HIMIND_ENV_NODE", filepath.Join(t.TempDir(), "missing.exe"))
	if got := injectedTool("node"); got != "" {
		t.Fatalf("missing injection must be ignored, got %q", got)
	}
}

func TestInjectedChromeIsUsedByRemotionBrowser(t *testing.T) {
	path := writeToolFixture(t, "chrome.exe")
	t.Setenv("HIMIND_ENV_CHROME", path)
	if got := findRemotionBrowser(); got != path {
		t.Fatalf("browser = %q, want %q", got, path)
	}
}
