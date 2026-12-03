package main

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestVerifyAtelierSourceFileIntegrityStates(t *testing.T) {
	root := t.TempDir()
	manifestDir := filepath.Join(root, metadataDir, "sources", "manifests")
	mediaPath := filepath.Join(root, "assets", "clip.mp4")
	if err := os.MkdirAll(manifestDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(mediaPath), 0755); err != nil {
		t.Fatal(err)
	}
	content := []byte("verified clip bytes")
	if err := os.WriteFile(mediaPath, content, 0644); err != nil {
		t.Fatal(err)
	}
	hash := sha256.Sum256(content)
	manifest := map[string]any{
		"schema": "himind.source-manifest.v1", "asset_id": "src-integrity", "kind": "video", "path": "assets/clip.mp4",
		"source":    map[string]any{"type": "local"},
		"rights":    map[string]any{"status": "unknown", "commercial_use": false, "attribution_required": false},
		"integrity": map[string]any{"sha256": hex.EncodeToString(hash[:]), "size_bytes": len(content), "mime": "video/mp4"},
		"usage":     map[string]any{"purpose": "integrity test", "transformations": []any{}},
		"status":    "ready",
	}
	manifestPath := filepath.Join(manifestDir, "src-integrity.json")
	if err := writeJSON(manifestPath, manifest); err != nil {
		t.Fatal(err)
	}

	result, err := verifyAtelierSourceFile(root, "src-integrity")
	if err != nil || result["state"] != "verified" || result["actual_sha256"] != hex.EncodeToString(hash[:]) {
		t.Fatalf("matching file should verify: result=%#v err=%v", result, err)
	}

	if err := os.WriteFile(mediaPath, []byte("Verified clip bytes"), 0644); err != nil {
		t.Fatal(err)
	}
	result, err = verifyAtelierSourceFile(root, "src-integrity")
	if err != nil || result["state"] != "hash_mismatch" {
		t.Fatalf("same-size content changes should fail the hash check: result=%#v err=%v", result, err)
	}

	if err := os.WriteFile(mediaPath, []byte("short"), 0644); err != nil {
		t.Fatal(err)
	}
	result, err = verifyAtelierSourceFile(root, "src-integrity")
	if err != nil || result["state"] != "size_mismatch" {
		t.Fatalf("size changes should be detected before hashing: result=%#v err=%v", result, err)
	}

	if err := os.Remove(mediaPath); err != nil {
		t.Fatal(err)
	}
	result, err = verifyAtelierSourceFile(root, "src-integrity")
	if err != nil || result["state"] != "missing_file" {
		t.Fatalf("missing media should have its own state: result=%#v err=%v", result, err)
	}

	if err := os.Mkdir(mediaPath, 0755); err != nil {
		t.Fatal(err)
	}
	result, err = verifyAtelierSourceFile(root, "src-integrity")
	if err != nil || result["state"] != "unavailable" {
		t.Fatalf("a directory cannot be verified as a regular source file: result=%#v err=%v", result, err)
	}
	if err := os.Remove(mediaPath); err != nil {
		t.Fatal(err)
	}

	manifest["integrity"] = map[string]any{"sha256": "", "size_bytes": len(content), "mime": "video/mp4"}
	if err := writeJSON(manifestPath, manifest); err != nil {
		t.Fatal(err)
	}
	result, err = verifyAtelierSourceFile(root, "src-integrity")
	if err != nil || result["state"] != "manifest_incomplete" {
		t.Fatalf("missing registered hashes should not be reported as verified: result=%#v err=%v", result, err)
	}
	manifest["integrity"] = map[string]any{"sha256": hex.EncodeToString(hash[:]), "size_bytes": float64(len(content)) + 0.5, "mime": "video/mp4"}
	if err := writeJSON(manifestPath, manifest); err != nil {
		t.Fatal(err)
	}
	result, err = verifyAtelierSourceFile(root, "src-integrity")
	if err != nil || result["state"] != "manifest_incomplete" {
		t.Fatalf("fractional byte sizes must be rejected: result=%#v err=%v", result, err)
	}

	manifest["path"] = "../outside.mp4"
	manifest["integrity"] = map[string]any{"sha256": strings.Repeat("a", 64), "size_bytes": 1, "mime": "video/mp4"}
	if err := writeJSON(manifestPath, manifest); err != nil {
		t.Fatal(err)
	}
	result, err = verifyAtelierSourceFile(root, "src-integrity")
	if err != nil || result["state"] != "unavailable" {
		t.Fatalf("paths outside the workspace should remain unreadable: result=%#v err=%v", result, err)
	}
}

func TestVerifyAtelierSourceFileDoesNotModifyManifest(t *testing.T) {
	root := t.TempDir()
	manifestDir := filepath.Join(root, metadataDir, "sources", "manifests")
	mediaPath := filepath.Join(root, "assets", "file.bin")
	if err := os.MkdirAll(manifestDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(mediaPath), 0755); err != nil {
		t.Fatal(err)
	}
	content := []byte("readonly")
	if err := os.WriteFile(mediaPath, content, 0644); err != nil {
		t.Fatal(err)
	}
	hash := sha256.Sum256(content)
	manifest := map[string]any{
		"schema": "himind.source-manifest.v1", "asset_id": "src-readonly", "kind": "video", "path": "assets/file.bin",
		"source":    map[string]any{"type": "local"},
		"rights":    map[string]any{"status": "unknown", "commercial_use": false, "attribution_required": false},
		"integrity": map[string]any{"sha256": hex.EncodeToString(hash[:]), "size_bytes": len(content), "mime": "application/octet-stream"},
		"usage":     map[string]any{"purpose": "readonly test", "transformations": []any{}},
		"status":    "ready",
	}
	manifestPath := filepath.Join(manifestDir, "src-readonly.json")
	if err := writeJSON(manifestPath, manifest); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := verifyAtelierSourceFile(root, "src-readonly"); err != nil {
		t.Fatal(err)
	}
	after, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(before) != string(after) {
		t.Fatal("integrity verification must not write to the SourceManifest")
	}
}
