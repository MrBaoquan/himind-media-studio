package main

import (
	"encoding/base64"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func writeTinyPNG(t *testing.T, path string) {
	t.Helper()
	raw, _ := base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAusB9Y9ZQmcAAAAASUVORK5CYII=")
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, raw, 0644); err != nil {
		t.Fatal(err)
	}
}

func writeTimelineTestVideo(t *testing.T, path string) string {
	t.Helper()
	ffmpeg, err := toolPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg not available")
	}
	cmd := exec.Command(ffmpeg, "-hide_banner", "-loglevel", "error", "-f", "lavfi", "-i", "color=c=blue:s=160x90:d=1:r=10", "-frames:v", "10", "-pix_fmt", "yuv420p", "-y", path)
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("fixture video: %v: %s", err, output)
	}
	hash, err := fileSHA256(path)
	if err != nil {
		t.Fatal(err)
	}
	return hash
}

func TestBuildTimelineFromSelectedTakes(t *testing.T) {
	root := t.TempDir()
	created, rpcErr := creativeCreate(requestInput{WorkspaceRoot: root, Title: "组装", Brief: map[string]any{"goal": "采用 Take 组成时间线"}})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	item := created.(map[string]any)["creative"].(creativePackage)
	paths := []string{"a.png", "b.png"}
	shots := make([]any, 0, 2)
	for index, name := range paths {
		abs := filepath.Join(root, name)
		writeTinyPNG(t, abs)
		shots = append(shots, map[string]any{
			"id": "shot" + string(rune('1'+index)), "shot": "image", "duration_seconds": 5 - index, "provider": "ai.image", "status": "generated",
			"scene_id": "scene-1", "anchor_ids": []any{"anchor-1"},
			"asset_refs": []any{name}, "selected_take_id": "take-" + name,
			"takes": []any{map[string]any{"id": "take-" + name, "status": "selected", "path": name, "kind": "image", "sha256": "sha-" + name, "artifact_id": "artifact-" + name}},
		})
	}
	_, rpcErr = creativeUpdate(requestInput{WorkspaceRoot: root, CreativeID: item.ID, Section: "storyboard", Value: map[string]any{"shots": shots}})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	loaded, _ := loadCreative(root, item.ID)
	built, err := buildTimelineFromCreative(root, loaded, "fade", 6, nil)
	if err != nil {
		t.Fatal(err)
	}
	if built.ClipCount != 2 || built.Timeline.DurationFrames != 270 {
		t.Fatalf("unexpected timeline: %#v", built)
	}
	if built.Fingerprint == "" || len(built.Missing) != 0 {
		t.Fatalf("bad build metadata: %#v", built)
	}
	clip := built.Timeline.Tracks[0].Clips[0]
	if clip.SourceCreativeID != item.ID || clip.SourceSceneID != "scene-1" || clip.SourceShotID != "shot1" ||
		clip.SourceTakeID != "take-a.png" || clip.SourceAnchorID != "anchor-1" || clip.SourceArtifactID != "artifact-a.png" {
		t.Fatalf("timeline clip lost cross-view lineage: %#v", clip)
	}
}

func TestBuildTimelineProjectsCreativeLyricCuesAsMarkers(t *testing.T) {
	root := t.TempDir()
	imagePath := filepath.Join(root, "lyric.png")
	writeTinyPNG(t, imagePath)
	item := creativePackage{
		ID: "creative-lyric-markers",
		Production: map[string]any{"data": map[string]any{"lyric_cues": []any{
			map[string]any{"start": 0.0, "end": 3.4, "text": "第一句"},
			map[string]any{"start": 3.8, "end": 6.4, "text": "第二句"},
			map[string]any{"start": 9.0, "end": 8.0, "text": "invalid"},
		}}},
		Storyboard: map[string]any{"shots": []any{map[string]any{
			"id": "shot1", "duration_seconds": 7, "selected_take_id": "take1",
			"takes": []any{map[string]any{"id": "take1", "status": "selected", "path": "lyric.png", "kind": "image", "sha256": "lyric-hash"}},
		}}},
	}
	built, err := buildTimelineFromCreative(root, item, "", 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	lyrics := make([]map[string]any, 0)
	for _, marker := range built.Timeline.Markers {
		if asString(marker["kind"]) == "lyric" {
			lyrics = append(lyrics, marker)
		}
	}
	if len(lyrics) != 2 || lyrics[0]["frame"] != 0 || lyrics[1]["frame"] != 114 || lyrics[1]["label"] != "第二句" {
		t.Fatalf("unexpected lyric markers: %#v", lyrics)
	}
}

func TestTimelineCommitRefreshesProjectCreativeLineage(t *testing.T) {
	root := t.TempDir()
	created, rpcErr := creativeCreate(requestInput{WorkspaceRoot: root, Title: "Timeline lineage", Brief: map[string]any{"goal": "验证 Timeline 来源版本绑定"}})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	item := created.(map[string]any)["creative"].(creativePackage)
	item.Status = "approved"
	item.Approval = map[string]any{"approved_revision": item.Revision}
	item.Links = map[string]any{"project_id": "project-timeline-lineage"}
	item.Storyboard = map[string]any{"shots": []any{map[string]any{
		"id": "shot1", "duration_seconds": 3.0, "selected_take_id": "take-shot1",
		"takes": []any{map[string]any{"id": "take-shot1", "status": "selected", "path": "shot.png", "kind": "image"}},
	}}}
	writeTinyPNG(t, filepath.Join(root, "shot.png"))
	if err := writeCreative(root, &item); err != nil {
		t.Fatal(err)
	}
	initialCreativeHash, err := creativeRevisionSnapshotHash(root, item.ID, item.Revision)
	if err != nil {
		t.Fatal(err)
	}
	projectItem := project{
		ID: "project-timeline-lineage", Revision: 4,
		SourceCreativeID: item.ID, SourceCreativeRevision: item.Revision, SourceCreativeHash: initialCreativeHash,
	}
	projectPath := filepath.Join(root, metadataDir, projectDir, projectItem.ID, "project.json")
	if err := os.MkdirAll(filepath.Dir(projectPath), 0755); err != nil {
		t.Fatal(err)
	}
	if err := writeJSON(projectPath, projectItem); err != nil {
		t.Fatal(err)
	}

	result, rpcErr := timelineFromCreativeCapability(requestInput{
		WorkspaceRoot: root, CreativeID: item.ID, ProjectID: projectItem.ID, CommitTimeline: true,
	})
	if rpcErr != nil {
		t.Fatalf("commit timeline: %s", rpcErr.Message)
	}
	if result.(map[string]any)["state"] != "committed" {
		t.Fatalf("timeline commit did not complete: %#v", result)
	}

	updatedCreative, err := loadCreative(root, item.ID)
	if err != nil {
		t.Fatal(err)
	}
	updatedProject, err := loadProject(root, projectItem.ID)
	if err != nil {
		t.Fatal(err)
	}
	updatedCreativeHash, err := creativeRevisionSnapshotHash(root, updatedCreative.ID, updatedCreative.Revision)
	if err != nil {
		t.Fatal(err)
	}
	if updatedProject.SourceCreativeID != updatedCreative.ID || updatedProject.SourceCreativeRevision != updatedCreative.Revision || updatedProject.SourceCreativeHash != updatedCreativeHash {
		t.Fatalf("project lineage does not match committed creative snapshot: project=%+v creative=%+v hash=%s", updatedProject, updatedCreative, updatedCreativeHash)
	}
	if updatedProject.Revision != projectItem.Revision+1 {
		t.Fatalf("project revision = %d, want %d", updatedProject.Revision, projectItem.Revision+1)
	}
	if updatedCreative.Status != "draft" || numberFloat(updatedCreative.Approval["approved_revision"]) != 0 {
		t.Fatalf("timeline commit must invalidate prior approval: status=%s approval=%#v", updatedCreative.Status, updatedCreative.Approval)
	}
	var timeline timelineDoc
	if err := readJSON(timelineStorePath(root, projectItem.ID), &timeline); err != nil {
		t.Fatalf("read committed timeline: %v", err)
	}
	if timeline.DurationFrames != 90 {
		t.Fatalf("timeline duration = %d frames, want 90", timeline.DurationFrames)
	}
}

func TestBuildTimelineFromDerivedTakePreservesAllSourceManifestRefs(t *testing.T) {
	root := t.TempDir()
	writeTimelineRightsManifest(t, root, "src-derived-a", "allowed", true)
	writeTimelineRightsManifest(t, root, "src-derived-b", "denied", false)
	imagePath := filepath.Join(root, "derived.png")
	writeTinyPNG(t, imagePath)
	item := creativePackage{ID: "creative-derived-take", Storyboard: map[string]any{"shots": []any{map[string]any{
		"id": "shot-derived", "duration_seconds": 2, "selected_take_id": "take-derived",
		"takes": []any{map[string]any{
			"id": "take-derived", "status": "selected", "path": "derived.png", "kind": "image", "sha256": "derived-hash",
			"generation_manifest": map[string]any{"source_manifest_refs": []any{"src-derived-a", "src-derived-b"}, "source_manifest_ref": "src-derived-a"},
		}},
	}}}}

	built, err := buildTimelineFromCreative(root, item, "", 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(built.Timeline.Media) != 1 {
		t.Fatalf("expected one media reference, got %#v", built.Timeline.Media)
	}
	media := built.Timeline.Media[0]
	if media.SourceManifestRef != "src-derived-a" || len(media.SourceManifestRefs) != 2 || media.SourceManifestRefs[1] != "src-derived-b" {
		t.Fatalf("derived Take lineage was not preserved: %#v", media)
	}
	if media.RightsStatus != "verified" || media.CommercialUse == nil || *media.CommercialUse {
		t.Fatalf("summary should reflect the source records while authoritative checks load each manifest: %#v", media)
	}
}

func TestBuildTimelineRejectsMissingManifestReferencedByTake(t *testing.T) {
	root := t.TempDir()
	imagePath := filepath.Join(root, "derived.png")
	writeTinyPNG(t, imagePath)
	item := creativePackage{ID: "creative-missing-take-source", Storyboard: map[string]any{"shots": []any{map[string]any{
		"id": "shot-derived", "duration_seconds": 2, "selected_take_id": "take-derived",
		"takes": []any{map[string]any{
			"id": "take-derived", "status": "selected", "path": "derived.png", "kind": "image",
			"generation_manifest": map[string]any{"source_manifest_refs": []any{"src-missing-derived"}},
		}},
	}}}}
	if _, err := buildTimelineFromCreative(root, item, "", 0, nil); err == nil || !strings.Contains(err.Error(), "source lineage") {
		t.Fatalf("missing parent manifest must not be silently dropped: %v", err)
	}
}

func TestBuildTimelineUsesSceneReferenceAssetsOnlyWhenTakeHasNoSourceLineage(t *testing.T) {
	root := t.TempDir()
	writeTimelineRightsManifest(t, root, "src-scene-audio", "restricted", false)
	videoPath := filepath.Join(root, "scene-take.mp4")
	if err := os.WriteFile(videoPath, []byte("scene-take"), 0644); err != nil {
		t.Fatal(err)
	}
	videoHash := writeTimelineTestVideo(t, videoPath)
	item := creativePackage{
		ID: "creative-scene-source",
		Scenes: map[string]any{"items": []any{map[string]any{
			"id": "scene-station", "reference_assets": []any{"src-scene-audio"},
		}}},
		Storyboard: map[string]any{"shots": []any{map[string]any{
			"id": "shot-station", "scene_id": "scene-station", "duration_seconds": 2, "selected_take_id": "take-station",
			"takes": []any{map[string]any{
				"id": "take-station", "status": "selected", "path": "scene-take.mp4", "kind": "video", "sha256": videoHash,
				"qa_status": "passed", "qa": map[string]any{"passed": true, "media_sha256": videoHash},
			}},
		}}},
	}
	built, err := buildTimelineFromCreative(root, item, "", 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(built.Timeline.Media) != 1 {
		t.Fatalf("expected one media reference, got %#v", built.Timeline.Media)
	}
	media := built.Timeline.Media[0]
	if media.SourceManifestRef != "src-scene-audio" || media.RightsStatus != "verified" {
		t.Fatalf("scene source must propagate to timeline without granting rights: %#v", media)
	}
	if media.CommercialUse == nil || *media.CommercialUse {
		t.Fatalf("restricted scene source must remain non-commercial: %#v", media)
	}
	rights, rpcErr := timelineRightsCheckCapability(requestInput{
		WorkspaceRoot: root, ReleaseIntent: "public_noncommercial", Timeline: built.Timeline,
	})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	if rights.(map[string]any)["eligible"] != false {
		t.Fatalf("restricted scene source must block public output: %#v", rights)
	}
}

func TestBuildTimelinePrefersTakeLineageOverSceneReferenceAssets(t *testing.T) {
	root := t.TempDir()
	writeTimelineRightsManifest(t, root, "src-take", "verified", true)
	writeTimelineRightsManifest(t, root, "src-scene", "restricted", false)
	videoPath := filepath.Join(root, "take-lineage.mp4")
	if err := os.WriteFile(videoPath, []byte("take-lineage"), 0644); err != nil {
		t.Fatal(err)
	}
	videoHash := writeTimelineTestVideo(t, videoPath)
	item := creativePackage{
		ID: "creative-take-precedence",
		Scenes: map[string]any{"items": []any{map[string]any{
			"id": "scene-station", "reference_assets": []any{"src-scene"},
		}}},
		Storyboard: map[string]any{"shots": []any{map[string]any{
			"id": "shot-station", "scene_id": "scene-station", "duration_seconds": 2, "selected_take_id": "take-station",
			"takes": []any{map[string]any{
				"id": "take-station", "status": "selected", "path": "take-lineage.mp4", "kind": "video", "sha256": videoHash,
				"qa_status": "passed", "qa": map[string]any{"passed": true, "media_sha256": videoHash},
				"generation_manifest": map[string]any{"source_manifest_refs": []any{"src-take"}},
			}},
		}}},
	}
	built, err := buildTimelineFromCreative(root, item, "", 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(built.Timeline.Media) != 1 || built.Timeline.Media[0].SourceManifestRef != "src-take" {
		t.Fatalf("take lineage must take precedence over scene references: %#v", built.Timeline.Media)
	}
}

func TestBuildTimelineRejectsVideoChangedAfterPassingQA(t *testing.T) {
	root := t.TempDir()
	videoPath := filepath.Join(root, "take.mp4")
	if err := os.WriteFile(videoPath, []byte("video-before-qa"), 0644); err != nil {
		t.Fatal(err)
	}
	videoHash, err := fileSHA256(videoPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(videoPath, []byte("video-replaced-after-qa"), 0644); err != nil {
		t.Fatal(err)
	}
	item := creativePackage{ID: "creative-stale-video", Storyboard: map[string]any{"shots": []any{map[string]any{
		"id": "shot1", "selected_take_id": "take-1",
		"takes": []any{map[string]any{"id": "take-1", "status": "selected", "kind": "video", "path": "take.mp4", "sha256": videoHash,
			"qa_status": "passed", "qa": map[string]any{"passed": true, "media_sha256": videoHash}}},
	}}}}
	_, err = buildTimelineFromCreative(root, item, "fade", 6, nil)
	if err == nil || !strings.Contains(err.Error(), "检查报告已失效") {
		t.Fatalf("timeline must reject media changed after QA, got %v", err)
	}
}

func TestTakeSelectionMarksCommittedTimelineStale(t *testing.T) {
	root := t.TempDir()
	videoPath := filepath.Join(root, "b.mp4")
	if err := os.WriteFile(videoPath, []byte("video-b"), 0644); err != nil {
		t.Fatal(err)
	}
	videoHash, err := fileSHA256(videoPath)
	if err != nil {
		t.Fatal(err)
	}
	created, rpcErr := creativeCreate(requestInput{WorkspaceRoot: root, Title: "Stale", Brief: map[string]any{"goal": "验证 stale"}})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	item := created.(map[string]any)["creative"].(creativePackage)
	_, rpcErr = creativeUpdate(requestInput{WorkspaceRoot: root, CreativeID: item.ID, Section: "storyboard", Value: map[string]any{"shots": []any{map[string]any{
		"id": "shot1", "shot": "video", "duration_seconds": 5, "provider": "ai.video", "status": "generated", "selected_take_id": "take-a",
		"takes": []any{map[string]any{"id": "take-a", "status": "selected", "path": "a.mp4", "kind": "video", "sha256": "sha-a"}, map[string]any{"id": "take-b", "status": "candidate", "path": "b.mp4", "kind": "video", "sha256": videoHash, "qa_status": "passed", "qa": map[string]any{"passed": true, "media_sha256": videoHash}}},
	}}}})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	loaded, _ := loadCreative(root, item.ID)
	loaded.Production["timeline_take_fingerprint"] = "old-fingerprint"
	if err := writeCreative(root, &loaded); err != nil {
		t.Fatal(err)
	}
	result, rpcErr := shotTakeSelectCapability(requestInput{WorkspaceRoot: root, CreativeID: item.ID, ShotID: "shot1", TakeID: "take-b", TakeAction: "select"})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	if result.(map[string]any)["timeline_stale"] != true {
		t.Fatalf("expected stale timeline: %#v", result)
	}
}
