package main

import (
	"encoding/base64"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"himind-plugin/media-workbench/internal/himindjsonrpc"
)

func TestProjectArtifactsAfterMove(t *testing.T) {
	parent := t.TempDir()
	moved := filepath.Join(parent, "moved-project")
	projectID := "portable-project"
	created, failure := projectCreate(requestInput{WorkspaceRoot: parent, ProjectID: projectID,
		Name: "Portable project", OpenMode: "source_cut", IsolatedProject: true})
	if failure != nil {
		t.Fatal(failure)
	}
	original := asMap(created)["workspace_root"].(string)
	index := filepath.Join(original, metadataDir, artifactDir)
	input := "assets/input.mp4"
	source := filepath.Join(original, filepath.FromSlash(input))
	if err := os.MkdirAll(filepath.Dir(source), 0o755); err != nil {
		t.Fatal(err)
	}
	makeDeliveryTestVideo(t, source, 1080, 1920)
	sourceDigest, err := fileSHA256(source)
	if err != nil {
		t.Fatal(err)
	}
	catalog, failure := timelineMediaCatalogCapability(requestInput{WorkspaceRoot: original, MediaPaths: map[string]string{"source": source}})
	if failure != nil || len(asMap(catalog)["items"].([]timelineMediaRef)) != 1 ||
		asMap(catalog)["items"].([]timelineMediaRef)[0].URI != input {
		t.Fatalf("media catalog did not return a relative project reference: %#v, %v", catalog, failure)
	}
	timeline := timelineDoc{
		Schema: "himind.timeline.v1", Revision: 3, Timebase: timelineTimebase{Num: 30, Den: 1}, DurationFrames: 3,
		Canvas: timelineCanvas{Width: 1080, Height: 1920},
		Media:  []timelineMediaRef{{ID: "source", Kind: "video", URI: source, SHA256: sourceDigest}},
		Tracks: []timelineTrack{{ID: "V1", Kind: "video", Clips: []timelineClip{
			{ID: "shot", TrackID: "V1", MediaID: "source", DurationFrames: 3, SourceOutFrame: 3, Speed: 1},
		}}},
	}
	savedTimelineInput := requestInput{WorkspaceRoot: original, ProjectID: projectID, Timeline: timeline, ExpectEmptyTimeline: true}
	saved, failure := timelineSaveCapability(savedTimelineInput)
	if failure != nil || asMap(saved)["state"] != "ready" {
		t.Fatalf("save source timeline: %#v, %v", saved, failure)
	}
	timeline = asMap(saved)["timeline"].(timelineDoc)
	rendered, failure := renderTimeline(original, requestInput{WorkspaceRoot: original, ProjectID: projectID,
		Timeline: timeline, MediaPaths: map[string]string{"source": input}, DeliveryPreset: "douyin"})
	if failure != nil || asMap(rendered)["state"] != "completed" {
		t.Fatalf("render source timeline: %#v, %v", rendered, failure)
	}
	video := asMap(rendered)["artifact"].(artifact)
	videoID, oldVideo, lineage := video.ID, video.Path, video.Lineage
	var indexed artifact
	if err := readJSON(oldVideo+".json", &indexed); err != nil || indexed.Path != ".himind-media/artifacts/"+videoID+".mp4" {
		t.Fatalf("new video record must be relative: %q, %v", indexed.Path, err)
	}

	coverInput := filepath.Join(original, "input-cover.png")
	file, err := os.Create(coverInput)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(file, image.NewGray(image.Rect(0, 0, 540, 720))); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	coverID := "cover-portable"
	coverRequest := requestInput{WorkspaceRoot: original, ProjectID: projectID, ArtifactID: coverID,
		Path: coverInput, TypeFilter: "image/png", ArtifactRole: "cover",
		Cover: &coverMetadata{
			State: "approved", VideoArtifactID: videoID, TimelineRevision: 3, TimelineSHA256: lineage.TimelineSHA256,
			Title: "Portable cover", TemplateID: "neutral-title-v1",
			Outputs: []coverOutput{{Width: 540, Height: 720, Path: coverInput}},
		}}
	registered, failure := artifactRegisterCapability(coverRequest)
	if failure != nil {
		t.Fatal(failure)
	}
	cover := asMap(registered)["artifact"].(artifact)
	coverSidecar := filepath.Join(index, coverID+".png.json")
	if err := readJSON(coverSidecar, &indexed); err != nil ||
		indexed.Path != ".himind-media/artifacts/cover-portable-540x720.png" || indexed.Cover.Outputs[0].Path != indexed.Path {
		t.Fatalf("new cover record must use the relative archived output: %#v, %v", indexed, err)
	}
	bundle := requestInput{WorkspaceRoot: original, ProjectID: projectID, ArtifactID: videoID,
		CoverArtifactID: coverID, DeliveryPreset: "douyin", OutputDir: filepath.Join(parent, "old-export"), Filename: "training.mp4"}
	initial, failure := deliveryPublishCapability(bundle)
	if failure != nil || asMap(initial)["state"] != "published" {
		t.Fatalf("initial delivery failed: %#v, %v", initial, failure)
	}
	oldPublication := asMap(initial)["delivery"].(deliveryPublication)
	if err := os.Remove(oldPublication.ManifestPath); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(original, moved); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(index, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(oldVideo, []byte("unrelated old file"), 0o644); err != nil {
		t.Fatal(err)
	}

	bundle.WorkspaceRoot = moved
	outsideTimeline := timeline
	outsideTimeline.Media = append([]timelineMediaRef(nil), timeline.Media...)
	outsideTimeline.Media[0].URI = source
	if _, failure := timelineSaveCapability(requestInput{WorkspaceRoot: moved, ProjectID: projectID,
		Timeline: outsideTimeline, ExpectedRevision: timeline.Revision}); failure == nil {
		t.Fatal("timeline save accepted media outside the current project")
	}
	savedTimeline, failure := timelineGetCapability(bundle)
	if failure != nil || asMap(savedTimeline)["timeline"].(timelineDoc).Media[0].URI != input {
		t.Fatalf("moved timeline has the wrong source: %#v, %v", savedTimeline, failure)
	}
	movedSource, err := resolveArtifactFile(moved, input)
	if err != nil || verifyArtifactDigest(movedSource, sourceDigest) != nil {
		t.Fatalf("moved project source did not resolve: %s, %v", movedSource, err)
	}
	result, failure := projectGet(bundle)
	if failure != nil {
		t.Fatal(failure)
	}
	info := asMap(result)
	newVideo := filepath.Join(moved, metadataDir, artifactDir, videoID+".mp4")
	active := info["latest_video"].(artifact)
	if active.Path != newVideo || asMap(info["delivery_bundle"])["state"] != "ready" ||
		len(active.Publications) != 1 || active.Publications[0].PublishedPath != oldPublication.PublishedPath ||
		len(active.Publications[0].MissingPaths) != 1 || active.Publications[0].MissingPaths[0] != oldPublication.ManifestPath {
		t.Fatalf("moved artifact, bundle, or original publication is wrong: %#v", info)
	}
	preview, failure := projectPreviewSummary(bundle)
	if failure != nil {
		t.Fatal(failure)
	}
	summary := asMap(preview)
	videos, covers := summary["videos"].([]artifact), summary["covers"].([]artifact)
	if len(videos) != 1 || len(covers) != 1 || !previewCoverMatches(covers[0], &videos[0]) ||
		previewJPEG(moved, covers[0].Path, false) == "" || previewJPEG(moved, videos[0].Path, false) == "" {
		t.Fatalf("preview did not resolve the moved video and cover: %#v", summary)
	}
	coverExport, failure := artifactExport(requestInput{WorkspaceRoot: moved, ArtifactID: coverID})
	if failure != nil || asMap(coverExport)["path"] != covers[0].Path || !strings.HasSuffix(covers[0].Path, "-540x720.png") {
		t.Fatalf("cover export used the wrong file: %#v, %v", coverExport, failure)
	}
	page, failure := artifactRead(requestInput{WorkspaceRoot: moved, ArtifactID: videoID, MaxBytes: 64})
	if failure != nil {
		t.Fatal(failure)
	}
	expected, err := os.ReadFile(newVideo)
	if err != nil {
		t.Fatal(err)
	}
	if got := asMap(page)["base64"]; got != base64.StdEncoding.EncodeToString(expected[:64]) {
		t.Fatalf("paged read returned the wrong bytes: %#v", page)
	}
	bundle.Path = oldVideo
	bundle.OutputDir = filepath.Join(parent, "rejected-export")
	if _, failure := deliveryPublishCapability(bundle); failure == nil {
		t.Fatal("delivery accepted an explicit path in the old workspace")
	}
	bundle.Path = ""
	bundle.OutputDir = filepath.Join(parent, "new-export")
	delivered, failure := deliveryPublishCapability(bundle)
	if failure != nil || asMap(delivered)["state"] != "published" {
		t.Fatalf("delivery after move failed: %#v, %v", delivered, failure)
	}
	publication := asMap(delivered)["delivery"].(deliveryPublication)
	if publication.PublishedSHA256 != video.SHA256 || len(publication.CoverOutputs) != 1 ||
		publication.CoverOutputs[0].SHA256 != cover.SHA256 {
		t.Fatalf("delivery copied a different video or cover: %#v", publication)
	}
	if err := readJSON(newVideo+".json", &indexed); err != nil || filepath.IsAbs(indexed.Path) ||
		len(indexed.Publications) != 2 || indexed.Publications[0].ManifestPath != oldPublication.ManifestPath ||
		len(indexed.Publications[0].MissingPaths) != 0 {
		t.Fatalf("new publication changed original trace or stored diagnostics: %#v, %v", indexed, err)
	}
	otherID := "other-render-same-timeline"
	otherPath := filepath.Join(filepath.Dir(newVideo), otherID+".mp4")
	if err := os.WriteFile(otherPath, expected, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := makeArtifactWithLineage(otherID, "video/mp4", otherPath, projectID, "timeline-ffmpeg", true, lineage); err != nil {
		t.Fatal(err)
	}
	bundle.OutputDir = filepath.Join(parent, "wrong-pair")
	bundle.Path = otherPath
	if _, failure := deliveryPublishCapability(bundle); failure == nil {
		t.Fatal("delivery accepted a different file under the selected video ID")
	}
	bundle.Path, bundle.ArtifactID = "", otherID
	wrongPair, failure := deliveryPublishCapability(bundle)
	if failure != nil || asMap(wrongPair)["state"] != "blocked" {
		t.Fatalf("cover accepted a different render of the same timeline: %#v, %v", wrongPair, failure)
	}
	coverRequest.WorkspaceRoot, coverRequest.ArtifactID = moved, "cover-other-render"
	coverRequest.Path, coverRequest.Cover.Outputs[0].Path = "input-cover.png", "input-cover.png"
	coverRequest.Cover.VideoArtifactID = otherID
	secondCover, failure := artifactRegisterCapability(coverRequest)
	if failure != nil || asMap(secondCover)["artifact"].(artifact).Cover.VideoArtifactID != otherID ||
		asMap(secondCover)["artifact"].(artifact).ID == coverID {
		t.Fatalf("identical cover pixels must keep the new video binding: %#v, %v", secondCover, failure)
	}
}

func TestArtifactMoveRejectsInvalidReferences(t *testing.T) {
	root, oldRoot := t.TempDir(), t.TempDir()
	dir := filepath.Join(root, metadataDir, artifactDir)
	name := "video-portable.mp4"
	path, sidecar := filepath.Join(dir, name), filepath.Join(dir, name+".json")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("indexed bytes"), 0o644); err != nil {
		t.Fatal(err)
	}
	digest, err := fileSHA256(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, stored, digest, reason string
	}{
		{"external absolute reference", filepath.Join(oldRoot, name), digest, "inside workspace_root"},
		{"relative escape", "../../" + name, digest, "inside workspace_root"},
		{"wrong digest", ".himind-media/artifacts/" + name, strings.Repeat("0", 64), "digest"},
		{"missing file", ".himind-media/artifacts/" + name, digest, "missing"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.reason == "missing" {
				if err := os.Remove(path); err != nil {
					t.Fatal(err)
				}
			}
			item := artifact{ID: "video-portable", ProjectID: "test-project", Path: tc.stored, SHA256: tc.digest, Ready: true, Kind: "video/mp4"}
			if err := writeJSON(sidecar, item); err != nil {
				t.Fatal(err)
			}
			input := requestInput{WorkspaceRoot: root, ArtifactID: item.ID}
			for name, check := range map[string]func(requestInput) (any, *himindjsonrpc.Error){
				"read": artifactRead, "open": artifactOpen, "export": artifactExport,
			} {
				result, failure := check(input)
				if failure == nil || !strings.Contains(failure.Message, tc.reason) {
					t.Fatalf("%s accepted or misdiagnosed reference: %#v, %v", name, result, failure)
				}
			}
		})
	}
}
