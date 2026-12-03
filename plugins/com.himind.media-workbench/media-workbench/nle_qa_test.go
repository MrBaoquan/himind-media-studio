package main

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const testPNGBase64 = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII="

func writeQAHandoffForTest(t *testing.T, root, projectID, sessionID string, revision int, sha string) {
	t.Helper()
	path := filepath.Join(root, metadataDir, "nle", "davinci", sessionID, "handoff.json")
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	manifest := nleHandoffManifest{
		Schema: nleHandoffSchema, Adapter: "davinci-resolve", SessionID: sessionID,
		ProjectID: projectID, TimelineRevision: revision, TimelineSHA256: sha,
	}
	if err := writeJSON(path, manifest); err != nil {
		t.Fatal(err)
	}
}

func TestNleQARecordWritesVersionBoundEvidence(t *testing.T) {
	root := t.TempDir()
	projectID := "project1"
	sessionID := "nle-qa-one"
	if err := writeJSON(filepath.Join(root, metadataDir, projectDir, projectID, "project.json"), project{ID: projectID, Name: "QA", CreatedAt: now(), UpdatedAt: now(), Revision: 1}); err != nil {
		t.Fatal(err)
	}
	timelineSHA := strings.Repeat("a", 64)
	writeQAHandoffForTest(t, root, projectID, sessionID, 4, timelineSHA)
	result, rpcErr := nleQARecordCapability(requestInput{
		WorkspaceRoot: root, ProjectID: projectID, SessionID: sessionID,
		ExpectedRevision: 4, ExpectedTimelineSHA256: timelineSHA,
		ThumbnailsBase64: testPNGBase64, ThumbnailMime: "image/png",
		FrameBase64: testPNGBase64, FrameMime: "image/png",
		QASummary: "timeline thumbnails and graded frame captured",
		GradePayload: map[string]any{
			"source":           "timeline",
			"nodes":            []any{},
			"color_management": map[string]any{"colorScienceMode": "davinciYRGB"},
		},
	})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	payload := result.(map[string]any)
	if payload["state"] != "ready" || payload["ok"] != true || payload["timeline_revision"] != 4 {
		t.Fatalf("unexpected QA result: %#v", payload)
	}
	files := payload["files"].([]map[string]any)
	if len(files) != 2 || files[0]["kind"] != "timeline_thumbnails" || files[1]["kind"] != "timeline_frame" {
		t.Fatalf("unexpected QA files: %#v", files)
	}
	for _, file := range files {
		path := filepath.Join(root, filepath.FromSlash(file["path"].(string)))
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("QA image missing: %v", err)
		}
		hash, err := fileSHA256(path)
		if err != nil || hash != file["sha256"] {
			t.Fatalf("QA image hash mismatch: %v %s %v", err, hash, file["sha256"])
		}
		if len(data) == 0 {
			t.Fatal("QA image is empty")
		}
	}
	reportPath := filepath.Join(root, filepath.FromSlash(payload["report_path"].(string)))
	data, err := os.ReadFile(reportPath)
	if err != nil {
		t.Fatal(err)
	}
	var report map[string]any
	if err := json.Unmarshal(data, &report); err != nil {
		t.Fatal(err)
	}
	if report["schema"] != "himind.video.nle-qa-evidence.v1" || report["timeline_sha256"] != timelineSHA || report["handoff_manifest_sha256"] == "" {
		t.Fatalf("unexpected QA report: %#v", report)
	}
	if report["grade_payload"].(map[string]any)["source"] != "timeline" {
		t.Fatalf("grade payload not preserved: %#v", report["grade_payload"])
	}
}

func TestNleQARecordRejectsStaleTimelineEvidence(t *testing.T) {
	root := t.TempDir()
	projectID := "project2"
	sessionID := "nle-qa-two"
	if err := writeJSON(filepath.Join(root, metadataDir, projectDir, projectID, "project.json"), project{ID: projectID, Name: "QA", CreatedAt: now(), UpdatedAt: now(), Revision: 1}); err != nil {
		t.Fatal(err)
	}
	writeQAHandoffForTest(t, root, projectID, sessionID, 4, strings.Repeat("b", 64))
	result, rpcErr := nleQARecordCapability(requestInput{
		WorkspaceRoot: root, ProjectID: projectID, SessionID: sessionID,
		ExpectedRevision: 3, ExpectedTimelineSHA256: strings.Repeat("b", 64),
		ThumbnailsBase64: testPNGBase64, ThumbnailMime: "image/png",
		FrameBase64: testPNGBase64, FrameMime: "image/png", QASummary: "stale",
	})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	payload := result.(map[string]any)
	if payload["state"] != "blocked" || payload["ok"] != false {
		t.Fatalf("stale QA evidence must be blocked: %#v", payload)
	}
	blockers := payload["blockers"].([]string)
	if len(blockers) != 1 || !strings.Contains(blockers[0], "TIMELINE_EVIDENCE_CONFLICT") {
		t.Fatalf("unexpected blockers: %#v", blockers)
	}
}

func TestTestPNGIsValidBase64(t *testing.T) {
	data, err := base64.StdEncoding.DecodeString(testPNGBase64)
	if err != nil || len(data) < 8 || string(data[:8]) != "\x89PNG\r\n\x1a\n" {
		t.Fatalf("invalid PNG fixture: %v", err)
	}
}
