package main

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestTimelineRenderMainVersionVisibility(t *testing.T) {
	root, projectID := t.TempDir(), "draft-project"
	putDraft := func(id, submitted, status string) {
		t.Helper()
		jobID := "job-" + id
		item := artifact{ID: id, Kind: "video/mp4", ProjectID: projectID, Ready: true, RenderDraftJob: jobID}
		if err := writeJSON(filepath.Join(root, metadataDir, artifactDir, id+".mp4.json"), item); err != nil {
			t.Fatal(err)
		}
		receipt := job{ID: jobID, Adapter: "timeline-ffmpeg", ProjectID: projectID, ArtifactID: id, CreatedAt: submitted, Status: status}
		if err := writeJSON(filepath.Join(root, metadataDir, jobDir, jobID+".json"), receipt); err != nil {
			t.Fatal(err)
		}
	}
	putArtifact := func(item artifact) {
		t.Helper()
		item.ProjectID, item.Ready = projectID, true
		if err := writeJSON(filepath.Join(root, metadataDir, artifactDir, item.ID+".json"), item); err != nil {
			t.Fatal(err)
		}
	}
	assertVideos := func(want map[string]bool) {
		t.Helper()
		got := make(map[string]bool)
		for _, item := range projectArtifacts(root, projectID) {
			if item.Kind == "video/mp4" {
				got[item.ID] = item.RenderDraftJob != ""
			}
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("visible videos (id => working draft) = %v, want %v", got, want)
		}
	}
	putDraft("video-first", "2026-12-06T00:00:00.1Z", "completed")
	putDraft("video-next", "2026-12-06T00:00:00.2Z", "verifying")
	putDraft("video-failed", "2026-12-06T00:00:00.3Z", "failed")
	putDraft("video-cancelled", "2026-12-06T00:00:00.4Z", "cancelled")
	putArtifact(artifact{ID: "video-independent", Kind: "video/mp4"})
	assertVideos(map[string]bool{"video-first": true, "video-independent": false})
	putDraft("video-next", "2026-12-06T00:00:00.2Z", "completed")
	assertVideos(map[string]bool{"video-next": true, "video-independent": false})
	putArtifact(artifact{ID: "cover-next", Kind: "image/png", Cover: &coverMetadata{State: "approved", VideoArtifactID: "video-next"}})
	putDraft("video-newest", "2026-12-06T00:00:00.5Z", "completed")
	assertVideos(map[string]bool{"video-newest": true, "video-independent": false})

	metadataPath := filepath.Join(root, metadataDir, artifactDir, "video-newest.mp4.json")
	var published artifact
	if err := readJSON(metadataPath, &published); err != nil {
		t.Fatal(err)
	}
	published.Publications = []deliveryPublication{{State: "published", PublishedPath: "published.mp4"}}
	if err := writeJSON(metadataPath, published); err != nil {
		t.Fatal(err)
	}
	putDraft("video-new-draft", "2026-12-06T00:00:01Z", "completed")
	assertVideos(map[string]bool{"video-new-draft": true, "video-independent": false})
}

func TestPruneSupersededTimelineRenders(t *testing.T) {
	root, projectID := t.TempDir(), "cleanup-project"
	artifactRoot := filepath.Join(root, metadataDir, artifactDir)
	if err := os.MkdirAll(artifactRoot, 0755); err != nil {
		t.Fatal(err)
	}
	writeArtifact := func(id, kind, role string, payload []byte, draft string, publications []deliveryPublication) artifact {
		t.Helper()
		ext := ".mp4"
		if kind == "image/png" {
			ext = ".png"
		}
		path := filepath.Join(artifactRoot, id+ext)
		if err := os.WriteFile(path, payload, 0600); err != nil {
			t.Fatal(err)
		}
		item := artifact{ID: id, Kind: kind, Role: role, ProjectID: projectID, Ready: true, Path: workspaceRelativePath(root, path), Size: int64(len(payload)), RenderDraftJob: draft, Publications: publications}
		if err := writeArtifactRecord(path+".json", item); err != nil {
			t.Fatal(err)
		}
		return item
	}
	old := writeArtifact("video-old", "video/mp4", "delivery", []byte("old-draft"), "job-old", nil)
	keep := writeArtifact("video-keep", "video/mp4", "delivery", []byte("current-main"), "job-keep", nil)
	published := writeArtifact("video-published", "video/mp4", "delivery", []byte("published-draft"), "job-published", []deliveryPublication{{State: "published", PublishedPath: "E:/output/published.mp4"}})
	independent := writeArtifact("video-independent", "video/mp4", "delivery", []byte("explicit-version"), "", nil)
	coverPath := filepath.Join(artifactRoot, "cover-old.png")
	if err := os.WriteFile(coverPath, []byte("cover"), 0600); err != nil {
		t.Fatal(err)
	}
	cover := artifact{ID: "cover-old", Kind: "image/png", Role: "cover", ProjectID: projectID, Ready: true, Path: workspaceRelativePath(root, coverPath), Size: 5,
		Cover: &coverMetadata{State: "approved", VideoArtifactID: old.ID}}
	if err := writeArtifactRecord(coverPath+".json", cover); err != nil {
		t.Fatal(err)
	}

	cleanup := pruneSupersededTimelineRenders(root, projectID, keep.ID)
	if cleanup.RemovedArtifacts != 1 || cleanup.RemovedBytes != int64(len("old-draft")) || cleanup.StaleCovers != 1 || len(cleanup.Warnings) != 0 {
		t.Fatalf("unexpected cleanup result: %+v", cleanup)
	}
	for _, path := range []string{filepath.Join(artifactRoot, old.ID+".mp4"), filepath.Join(artifactRoot, old.ID+".mp4.json")} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("superseded draft still exists: %s", path)
		}
	}
	for _, id := range []string{keep.ID, published.ID, independent.ID} {
		if _, err := os.Stat(filepath.Join(artifactRoot, id+".mp4")); err != nil {
			t.Fatalf("retained video missing: %s: %v", id, err)
		}
	}
	var updatedCover artifact
	if err := readJSON(coverPath+".json", &updatedCover); err != nil {
		t.Fatal(err)
	}
	if updatedCover.Cover == nil || updatedCover.Cover.State != "stale" || updatedCover.Cover.VideoArtifactID != old.ID {
		t.Fatalf("old cover was not marked stale: %#v", updatedCover.Cover)
	}
}

func TestPruneKeepsDraftWhenCoverCannotBeMarkedStale(t *testing.T) {
	root, projectID := t.TempDir(), "cleanup-project"
	artifactRoot := filepath.Join(root, metadataDir, artifactDir)
	if err := os.MkdirAll(artifactRoot, 0755); err != nil {
		t.Fatal(err)
	}
	videoPath := filepath.Join(artifactRoot, "video-old.mp4")
	if err := os.WriteFile(videoPath, []byte("old-draft"), 0600); err != nil {
		t.Fatal(err)
	}
	video := artifact{ID: "video-old", Kind: "video/mp4", Role: "delivery", ProjectID: projectID, Ready: true, Path: workspaceRelativePath(root, videoPath), Size: 9, RenderDraftJob: "job-old"}
	if err := writeArtifactRecord(videoPath+".json", video); err != nil {
		t.Fatal(err)
	}
	cover := artifact{ID: "cover-missing", Kind: "image/png", Role: "cover", ProjectID: projectID, Ready: true, Path: workspaceRelativePath(root, filepath.Join(artifactRoot, "missing-cover.png")),
		Cover: &coverMetadata{State: "approved", VideoArtifactID: video.ID}}
	if err := writeJSON(filepath.Join(artifactRoot, cover.ID+".png.json"), cover); err != nil {
		t.Fatal(err)
	}
	cleanup := pruneSupersededTimelineRenders(root, projectID, "video-keep")
	if cleanup.RemovedArtifacts != 0 || len(cleanup.Warnings) == 0 {
		t.Fatalf("unsafe cleanup was not blocked: %+v", cleanup)
	}
	if _, err := os.Stat(videoPath); err != nil {
		t.Fatalf("video should remain when its cover cannot be made stale: %v", err)
	}
}
