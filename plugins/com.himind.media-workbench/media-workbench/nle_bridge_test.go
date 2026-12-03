package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func handoffValidationFixture(t *testing.T) requestInput {
	t.Helper()
	root := t.TempDir()
	if err := writeJSON(filepath.Join(root, metadataDir, projectDir, "validation", "project.json"), project{ID: "validation", Name: "Validation", Revision: 1}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "shot.mp4"), []byte("original source"), 0644); err != nil {
		t.Fatal(err)
	}
	doc := timelineDoc{Schema: "himind.timeline.v1", Revision: 2, Timebase: timelineTimebase{Num: 30000, Den: 1001}, DurationFrames: 60, Canvas: timelineCanvas{Width: 1920, Height: 1080},
		Media:  []timelineMediaRef{{ID: "shot", Kind: "video", URI: "shot.mp4"}},
		Tracks: []timelineTrack{{ID: "V1", Kind: "video", Clips: []timelineClip{{ID: "clip", MediaID: "shot", TrackID: "V1", DurationFrames: 60, SourceOutFrame: 60, Speed: 1}}}}}
	if err := writeJSON(timelineStorePath(root, "validation"), doc); err != nil {
		t.Fatal(err)
	}
	result, rpcErr := nleHandoffPrepareCapability(requestInput{WorkspaceRoot: root, ProjectID: "validation", SessionID: "validation-session"})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	payload := result.(map[string]any)
	if payload["state"] != "ready" {
		t.Fatalf("fixture preparation failed: %#v", payload)
	}
	return requestInput{WorkspaceRoot: root, ProjectID: "validation", SessionID: "validation-session", Path: payload["manifest_path"].(string), ExpectedRevision: 2, ExpectedTimelineSHA256: payload["timeline_sha256"].(string), ExpectedManifestSHA256: payload["manifest_sha256"].(string)}
}

func TestNleHandoffValidationRejectsChangedSnapshotsWithoutWriting(t *testing.T) {
	cases := []struct {
		name   string
		change func(t *testing.T, in *requestInput)
		code   string
	}{
		{"unchanged", func(t *testing.T, in *requestInput) {}, ""},
		{"revision", func(t *testing.T, in *requestInput) {
			var doc timelineDoc
			_ = readJSON(timelineStorePath(in.WorkspaceRoot, in.ProjectID), &doc)
			doc.Revision++
			_ = writeJSON(timelineStorePath(in.WorkspaceRoot, in.ProjectID), doc)
		}, "REVISION_CONFLICT"},
		{"content-same-revision", func(t *testing.T, in *requestInput) {
			var doc timelineDoc
			_ = readJSON(timelineStorePath(in.WorkspaceRoot, in.ProjectID), &doc)
			doc.DurationFrames++
			_ = writeJSON(timelineStorePath(in.WorkspaceRoot, in.ProjectID), doc)
		}, "TIMELINE_HASH_CONFLICT"},
		{"source", func(t *testing.T, in *requestInput) {
			_ = os.WriteFile(filepath.Join(in.WorkspaceRoot, "shot.mp4"), []byte("changed source"), 0644)
		}, "MEDIA_HASH_MISMATCH"},
		{"missing-source", func(t *testing.T, in *requestInput) { _ = os.Remove(filepath.Join(in.WorkspaceRoot, "shot.mp4")) }, "MEDIA_MISSING"},
		{"exchange", func(t *testing.T, in *requestInput) {
			_ = os.WriteFile(filepath.Join(in.WorkspaceRoot, filepath.Dir(in.Path), "timeline.fcpxml"), []byte("changed XML"), 0644)
		}, "HANDOFF_FILE_CHANGED"},
		{"missing-exchange", func(t *testing.T, in *requestInput) {
			_ = os.Remove(filepath.Join(in.WorkspaceRoot, filepath.Dir(in.Path), "timeline.fcpxml"))
		}, "HANDOFF_FILE_MISSING"},
		{"manifest", func(t *testing.T, in *requestInput) {
			_ = os.WriteFile(filepath.Join(in.WorkspaceRoot, in.Path), []byte("{}"), 0644)
		}, "HANDOFF_MANIFEST_CHANGED"},
		{"missing-manifest", func(t *testing.T, in *requestInput) { _ = os.Remove(filepath.Join(in.WorkspaceRoot, in.Path)) }, "HANDOFF_MANIFEST_MISSING"},
		{"session", func(t *testing.T, in *requestInput) { in.SessionID = "another-session" }, "HANDOFF_IDENTITY_MISMATCH"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			in := handoffValidationFixture(t)
			tc.change(t, &in)
			snapshot := func() map[string]string {
				out := map[string]string{}
				err := filepath.Walk(in.WorkspaceRoot, func(path string, info os.FileInfo, err error) error {
					if err != nil {
						return err
					}
					if !info.IsDir() {
						hash, err := fileSHA256(path)
						if err != nil {
							return err
						}
						out[path] = hash + info.ModTime().String()
					}
					return nil
				})
				if err != nil {
					t.Fatal(err)
				}
				return out
			}
			before := snapshot()
			result, rpcErr := nleHandoffValidateCapability(in)
			if rpcErr != nil {
				t.Fatal(rpcErr)
			}
			payload := result.(map[string]any)
			if tc.code == "" {
				if payload["state"] != "ready" || payload["ok"] != true {
					t.Fatalf("valid snapshot rejected: %#v", payload)
				}
			} else {
				if payload["state"] != "blocked" || payload["ok"] != false || !strings.HasPrefix(payload["blockers"].([]string)[0], tc.code) {
					t.Fatalf("expected %s, got %#v", tc.code, payload)
				}
			}
			if !reflect.DeepEqual(before, snapshot()) {
				t.Fatal("read-only validation changed files, timestamps or directory contents")
			}
		})
	}
}

func TestNleHandoffValidationRequiresPinnedIdentityAndWorkspacePath(t *testing.T) {
	for _, change := range []func(*requestInput){
		func(in *requestInput) { in.ExpectedManifestSHA256 = "" },
		func(in *requestInput) { in.ExpectedTimelineSHA256 = "" },
		func(in *requestInput) { in.ExpectedRevision = 0 },
		func(in *requestInput) { in.Path = "../handoff.json" },
	} {
		in := handoffValidationFixture(t)
		change(&in)
		if _, rpcErr := nleHandoffValidateCapability(in); rpcErr == nil {
			t.Fatal("unpinned or out-of-workspace request accepted")
		}
	}
}

func TestNleHandoffPrepareWritesManifestAndChecksMedia(t *testing.T) {
	root := t.TempDir()
	projectID := "project1"
	projectPath := filepath.Join(root, metadataDir, projectDir, projectID, "project.json")
	item := project{ID: projectID, Name: "DaVinci Handoff", CreatedAt: now(), UpdatedAt: now(), Revision: 3}
	if err := writeJSON(projectPath, item); err != nil {
		t.Fatal(err)
	}
	mediaPath := filepath.Join(root, "media", "shot.mp4")
	if err := os.MkdirAll(filepath.Dir(mediaPath), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(mediaPath, []byte("fake-video"), 0644); err != nil {
		t.Fatal(err)
	}
	mediaHash, err := fileSHA256(mediaPath)
	if err != nil {
		t.Fatal(err)
	}
	doc := timelineDoc{
		Schema: "himind.timeline.v1", Revision: 4,
		Timebase: timelineTimebase{Num: 30, Den: 1}, DurationFrames: 60,
		Canvas: timelineCanvas{Width: 2160, Height: 3840},
		Media:  []timelineMediaRef{{ID: "media-shot", Kind: "video", URI: "media/shot.mp4", SHA256: mediaHash, RightsStatus: "approved", License: "project generated"}},
		Tracks: []timelineTrack{{ID: "V1", Kind: "video", Index: 0, Clips: []timelineClip{{ID: "clip-1", MediaID: "media-shot", TrackID: "V1", StartFrame: 0, DurationFrames: 60, SourceOutFrame: 60, Speed: 1}}}},
	}
	result, rpcErr := nleHandoffPrepareCapability(requestInput{
		WorkspaceRoot: root, ProjectID: projectID, Timeline: doc,
		Adapter: "davinci-resolve", SessionID: "session-one",
	})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	payload := result.(map[string]any)
	if payload["state"] != "ready" || payload["ok"] != true || payload["clip_count"] != 1 || payload["media_count"] != 1 || payload["fcpxml_path_absolute"] == "" || len(payload["media_absolute_paths"].([]string)) != 1 {
		t.Fatalf("unexpected handoff result: %#v", payload)
	}
	manifestPath, err := workspaceFile(root, payload["manifest_path"].(string))
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatal(err)
	}
	var manifest nleHandoffManifest
	if err := json.Unmarshal(data, &manifest); err != nil {
		t.Fatal(err)
	}
	if manifest.Schema != nleHandoffSchema || manifest.ProjectID != projectID || manifest.TimelineRevision != 4 {
		t.Fatalf("unexpected manifest: %#v", manifest)
	}
	if len(manifest.Media) != 1 || !manifest.Media[0].Exists || manifest.Media[0].SHA256 != mediaHash || manifest.Media[0].AbsolutePath == "" {
		t.Fatalf("media not materialized in manifest: %#v", manifest.Media)
	}
	if len(manifest.Files) != 3 || manifest.Files[0].Format != "edl" || manifest.Files[1].Format != "otio-json" || manifest.Files[2].Format != "fcpxml" {
		t.Fatalf("exchange files missing: %#v", manifest.Files)
	}
	for _, file := range manifest.Files {
		if _, err := workspaceFile(root, file.Path); err != nil {
			t.Fatalf("exchange file path invalid: %s: %v", file.Path, err)
		}
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(file.Path))); err != nil {
			t.Fatalf("exchange file missing: %s: %v", file.Path, err)
		}
	}
	fcpxmlData, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(manifest.Files[2].Path)))
	if err != nil {
		t.Fatal(err)
	}
	fcpxml := string(fcpxmlData)
	if !strings.Contains(fcpxml, "<fcpxml version=\"1.9\">") || !strings.Contains(fcpxml, "<asset-clip") || !strings.Contains(fcpxml, "file:///") {
		t.Fatalf("FCPXML exchange missing required structure: %s", fcpxml[:min(300, len(fcpxml))])
	}
}

func TestNleHandoffPrepareBlocksMissingMediaButPreservesManifest(t *testing.T) {
	root := t.TempDir()
	projectID := "project2"
	if err := writeJSON(filepath.Join(root, metadataDir, projectDir, projectID, "project.json"), project{ID: projectID, Name: "Blocked Handoff", CreatedAt: now(), UpdatedAt: now(), Revision: 1}); err != nil {
		t.Fatal(err)
	}
	doc := timelineDoc{
		Schema: "himind.timeline.v1", Revision: 1,
		Timebase: timelineTimebase{Num: 30, Den: 1}, DurationFrames: 30,
		Canvas: timelineCanvas{Width: 1920, Height: 1080},
		Media:  []timelineMediaRef{{ID: "missing", Kind: "video", URI: "media/missing.mp4"}},
		Tracks: []timelineTrack{{ID: "V1", Kind: "video", Index: 0, Clips: []timelineClip{{ID: "clip-1", MediaID: "missing", TrackID: "V1", DurationFrames: 30, SourceOutFrame: 30, Speed: 1}}}},
	}
	result, rpcErr := nleHandoffPrepareCapability(requestInput{WorkspaceRoot: root, ProjectID: projectID, Timeline: doc, SessionID: "session-two"})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	payload := result.(map[string]any)
	if payload["state"] != "blocked" || payload["ok"] != false {
		t.Fatalf("missing media should block: %#v", payload)
	}
	blockers := payload["blockers"].([]string)
	if len(blockers) != 1 || blockers[0] != "MEDIA_MISSING: missing" {
		t.Fatalf("unexpected blockers: %#v", blockers)
	}
	if _, err := os.Stat(filepath.Join(root, metadataDir, "nle", "davinci", "session-two", "handoff.json")); err != nil {
		t.Fatalf("blocked handoff manifest must remain auditable: %v", err)
	}
}
