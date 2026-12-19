package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestCoverFrameCapturePersistsCleanProjectSource(t *testing.T) {
	if _, err := toolPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not installed")
	}
	root := t.TempDir()
	projectID := "cover-source"
	projectDirectory := filepath.Join(root, metadataDir, projectDir, projectID)
	if err := os.MkdirAll(projectDirectory, 0755); err != nil {
		t.Fatal(err)
	}
	if err := writeJSON(filepath.Join(projectDirectory, "project.json"), project{ID: projectID}); err != nil {
		t.Fatal(err)
	}
	mediaPath := filepath.Join(root, "source.mp4")
	if output, err := exec.Command("ffmpeg", "-hide_banner", "-loglevel", "error", "-f", "lavfi", "-i", "color=c=red:s=160x90:r=30:d=2", "-c:v", "libx264", "-pix_fmt", "yuv420p", "-y", mediaPath).CombinedOutput(); err != nil {
		t.Fatalf("fixture: %v %s", err, output)
	}
	doc := timelineDoc{
		Schema: "himind.timeline.v1", Revision: 3, Timebase: timelineTimebase{Num: 30, Den: 1},
		DurationFrames: 60, Canvas: timelineCanvas{Width: 160, Height: 90},
		Tracks: []timelineTrack{
			{ID: "V1", Kind: "video", Clips: []timelineClip{{ID: "picture", TrackID: "V1", MediaID: "source", DurationFrames: 60, SourceOutFrame: 60, Speed: 1}}},
			{ID: "T1", Kind: "text", Clips: []timelineClip{{ID: "title", TrackID: "T1", Text: "不应烧进封面"}}},
		},
		Media: []timelineMediaRef{{ID: "source", Kind: "video", URI: "source.mp4"}},
	}
	if err := writeJSON(timelineStorePath(root, projectID), doc); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(timelineStorePath(root, projectID))
	if err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256(data)
	hash := fmt.Sprintf("%x", digest)
	value, rpcErr := coverFrameCaptureCapability(requestInput{WorkspaceRoot: root, ProjectID: projectID, StartFrame: 24, ExpectedTimelineSHA256: hash})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	result, ok := value.(map[string]any)
	if !ok || result["state"] != "ready" {
		t.Fatalf("capture result: %+v", value)
	}
	encoded, err := json.Marshal(result["source_frame"])
	if err != nil {
		t.Fatal(err)
	}
	var frame coverSourceFrame
	if err := json.Unmarshal(encoded, &frame); err != nil {
		t.Fatal(err)
	}
	if frame.Frame != 24 || frame.TimeMS != 800 || frame.TimelineRevision != 3 || frame.TimelineSHA256 != hash {
		t.Fatalf("unexpected source lineage: %+v", frame)
	}
	image, err := workspaceFile(root, frame.Path)
	if err != nil {
		t.Fatal(err)
	}
	if digest, err := fileSHA256(image); err != nil || digest != frame.SHA256 {
		t.Fatalf("persisted image hash mismatch: %s %v", digest, err)
	}
	if !strings.HasPrefix(filepath.ToSlash(frame.Path), filepath.ToSlash(filepath.Join(metadataDir, "workbench-covers", projectID, "source"))+"/") {
		t.Fatalf("source escaped the project cover directory: %s", frame.Path)
	}

	validTimeline, err := os.ReadFile(timelineStorePath(root, projectID))
	if err != nil {
		t.Fatal(err)
	}
	audioOnly := doc
	audioOnly.Tracks = []timelineTrack{{ID: "A1", Kind: "audio", Clips: []timelineClip{{ID: "audio", TrackID: "A1", MediaID: "sound", DurationFrames: 60}}}}
	if err := writeJSON(timelineStorePath(root, projectID), audioOnly); err != nil {
		t.Fatal(err)
	}
	audioOnlyBytes, err := os.ReadFile(timelineStorePath(root, projectID))
	if err != nil {
		t.Fatal(err)
	}
	audioOnlyDigest := sha256.Sum256(audioOnlyBytes)
	withoutPicture, rpcErr := coverFrameCaptureCapability(requestInput{WorkspaceRoot: root, ProjectID: projectID, StartFrame: 12, ExpectedTimelineSHA256: fmt.Sprintf("%x", audioOnlyDigest)})
	if rpcErr == nil && asMap(withoutPicture)["state"] == "ready" {
		t.Fatal("timeline without picture media returned a cover frame")
	}
	if err := os.WriteFile(timelineStorePath(root, projectID), validTimeline, 0644); err != nil {
		t.Fatal(err)
	}
	if _, rpcErr := coverFrameCaptureCapability(requestInput{WorkspaceRoot: root, ProjectID: projectID, StartFrame: 24, ExpectedTimelineSHA256: strings.Repeat("0", 64)}); rpcErr == nil {
		t.Fatal("stale timeline hash was accepted")
	}

	title := "可持续封面草稿"
	saved, rpcErr := coverDraftSaveCapability(requestInput{WorkspaceRoot: root, ProjectID: projectID, Title: title, CoverSourceFrame: &frame})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	if asMap(saved)["state"] != "saved" {
		t.Fatalf("draft result: %+v", saved)
	}
	var draft coverDraft
	if err := readJSON(coverDraftPath(root, projectID), &draft); err != nil {
		t.Fatal(err)
	}
	if draft.SourceFrame == nil || *draft.SourceFrame != frame || draft.VideoArtifactID != "" {
		t.Fatalf("project draft did not preserve standalone frame: %+v", draft)
	}
	if _, rpcErr := coverDraftSaveCapability(requestInput{WorkspaceRoot: root, ProjectID: projectID, Title: "只更新标题"}); rpcErr != nil {
		t.Fatal(rpcErr)
	}
	if err := readJSON(coverDraftPath(root, projectID), &draft); err != nil || draft.SourceFrame == nil || *draft.SourceFrame != frame {
		t.Fatalf("text-only save lost the selected image: %+v %v", draft.SourceFrame, err)
	}
	frame.Path = "outside.png"
	if _, rpcErr := coverDraftSaveCapability(requestInput{WorkspaceRoot: root, ProjectID: projectID, Title: title, CoverSourceFrame: &frame}); rpcErr == nil {
		t.Fatal("draft accepted a source outside its content-addressed project folder")
	}
}
