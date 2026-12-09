package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestProjectCleanupPlanAndApplyKeepCurrentMainVersion(t *testing.T) {
	root, projectID := t.TempDir(), "cleanup-project"
	if _, rpcErr := projectCreate(requestInput{WorkspaceRoot: root, ProjectID: projectID, Name: projectID, OpenMode: "blank"}); rpcErr != nil {
		t.Fatal(rpcErr)
	}
	artifactRoot := filepath.Join(root, metadataDir, artifactDir)
	if err := os.MkdirAll(artifactRoot, 0755); err != nil {
		t.Fatal(err)
	}
	putDraft := func(id, jobID, createdAt string, payload string) {
		t.Helper()
		path := filepath.Join(artifactRoot, id+".mp4")
		if err := os.WriteFile(path, []byte(payload), 0600); err != nil {
			t.Fatal(err)
		}
		item := artifact{ID: id, Kind: "video/mp4", Role: "delivery", ProjectID: projectID, Ready: true,
			Path: workspaceRelativePath(root, path), Size: int64(len(payload)), RenderDraftJob: jobID}
		if err := writeArtifactRecord(path+".json", item); err != nil {
			t.Fatal(err)
		}
		if err := writeJSON(filepath.Join(root, metadataDir, jobDir, jobID+".json"), job{ID: jobID, ProjectID: projectID, Adapter: "timeline-ffmpeg", Status: "completed", ArtifactID: id, CreatedAt: createdAt}); err != nil {
			t.Fatal(err)
		}
	}
	putDraft("video-old", "job-old", "2026-12-09T01:00:00Z", "old-draft")
	putDraft("video-current", "job-current", "2026-12-09T02:00:00Z", "current-main")
	putFile := func(relative, payload string) string {
		t.Helper()
		path := filepath.Join(root, relative)
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(payload), 0600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	putFile(filepath.Join(metadataDir, "timeline", "range-previews", "range-1", "preview.mp4"), "range")
	putFile(filepath.Join(metadataDir, "timeline", "frames", "frame-1", "frame.png"), "frame")
	putFile(filepath.Join(metadataDir, "proxies", "proxy.mp4"), "proxy")
	putFile(filepath.Join(metadataDir, "workbench-covers", projectID, "preview", "cover-1", "frame.png"), "cover")

	planResult, rpcErr := projectCleanupPlanCapability(requestInput{WorkspaceRoot: root, ProjectID: projectID})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	plan := planResult.(projectCleanupPlan)
	if plan.CurrentArtifact != "video-current" || plan.TotalFiles != 2 || len(plan.Categories) != 2 {
		t.Fatalf("unexpected cleanup plan: %+v", plan)
	}
	if _, rpcErr := projectCleanupApplyCapability(requestInput{WorkspaceRoot: root, ProjectID: projectID}); rpcErr == nil {
		t.Fatal("cleanup applied without confirmation")
	}
	confirmed := true
	appliedResult, rpcErr := projectCleanupApplyCapability(requestInput{WorkspaceRoot: root, ProjectID: projectID, Confirmed: &confirmed})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	applied := appliedResult.(map[string]any)
	if applied["state"] != "cleaned" || applied["removed_files"] != 2 {
		t.Fatalf("unexpected cleanup result: %+v", applied)
	}
	for _, path := range []string{
		filepath.Join(artifactRoot, "video-old.mp4"), filepath.Join(artifactRoot, "video-old.mp4.json"),
		filepath.Join(root, metadataDir, "workbench-covers", projectID, "preview"),
	} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("project cleanup target still exists: %s", path)
		}
	}
	for _, path := range []string{
		filepath.Join(root, metadataDir, "timeline", "range-previews"),
		filepath.Join(root, metadataDir, "timeline", "frames"),
		filepath.Join(root, metadataDir, "proxies"),
	} {
		if _, err := os.Stat(path); err != nil {
			t.Fatalf("shared workspace cache was removed: %s: %v", path, err)
		}
	}
	if _, err := os.Stat(filepath.Join(artifactRoot, "video-current.mp4")); err != nil {
		t.Fatalf("current main version was removed: %v", err)
	}
}

func TestProjectCleanupIndependentWorkspaceRemovesSharedCaches(t *testing.T) {
	parent := t.TempDir()
	projectID := "independent-cleanup"
	created, rpcErr := projectCreate(requestInput{WorkspaceRoot: parent, ProjectID: projectID, Name: "Independent cleanup", IsolatedProject: true, OpenMode: "blank"})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	root := created.(map[string]any)["workspace_root"].(string)
	put := func(relative string) {
		t.Helper()
		path := filepath.Join(root, relative)
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("cache"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	put(filepath.Join(metadataDir, "timeline", "range-previews", "range-1", "preview.mp4"))
	put(filepath.Join(metadataDir, "timeline", "frames", "frame-1", "frame.png"))
	put(filepath.Join(metadataDir, "proxies", "proxy.mp4"))
	put(filepath.Join(metadataDir, "workbench-covers", projectID, "preview", "cover-1", "frame.png"))
	plan, err := buildProjectCleanupPlan(root, projectID)
	if err != nil {
		t.Fatal(err)
	}
	if plan.TotalFiles != 4 || len(plan.Categories) != 4 {
		t.Fatalf("independent workspace cache plan mismatch: %+v", plan)
	}
	confirmed := true
	applied, rpcErr := projectCleanupApplyCapability(requestInput{WorkspaceRoot: root, ProjectID: projectID, Confirmed: &confirmed})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	if applied.(map[string]any)["removed_files"] != 4 {
		t.Fatalf("independent workspace cleanup mismatch: %+v", applied)
	}
}
func TestProjectCleanupCodeRenderIntermediatesRequireFinalVideo(t *testing.T) {
	root, projectID := t.TempDir(), "code-cleanup"
	projectItem := project{ID: projectID, Name: "Code cleanup", CreatedAt: now(), SourceDir: "source", Renderer: "browser-code"}
	if err := writeJSON(filepath.Join(root, metadataDir, projectDir, projectID, "project.json"), projectItem); err != nil {
		t.Fatal(err)
	}
	outDir := filepath.Join(root, "source", "out")
	if err := os.MkdirAll(outDir, 0755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"f00000.jpg", "f00001.jpg"} {
		if err := os.WriteFile(filepath.Join(outDir, name), []byte(name), 0600); err != nil {
			t.Fatal(err)
		}
	}
	plan, err := buildProjectCleanupPlan(root, projectID)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Categories) != 0 {
		t.Fatalf("intermediate frames exposed without a final video: %+v", plan)
	}
	artifactRoot := filepath.Join(root, metadataDir, artifactDir)
	if err := os.MkdirAll(artifactRoot, 0755); err != nil {
		t.Fatal(err)
	}
	videoPath := filepath.Join(artifactRoot, "final-video.mp4")
	if err := os.WriteFile(videoPath, []byte("final-video"), 0600); err != nil {
		t.Fatal(err)
	}
	video := artifact{ID: "final-video", Kind: "video/mp4", Role: "delivery", ProjectID: projectID, Ready: true,
		Path: workspaceRelativePath(root, videoPath), Size: int64(len("final-video"))}
	if err := writeArtifactRecord(videoPath+".json", video); err != nil {
		t.Fatal(err)
	}
	plan, err = buildProjectCleanupPlan(root, projectID)
	if err != nil {
		t.Fatal(err)
	}
	if plan.TotalFiles != 2 || len(plan.Categories) != 1 || plan.Categories[0].ID != "code_render_cache" {
		t.Fatalf("code render intermediate cleanup plan mismatch: %+v", plan)
	}
	confirmed := true
	applied, rpcErr := projectCleanupApplyCapability(requestInput{WorkspaceRoot: root, ProjectID: projectID, Confirmed: &confirmed})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	if applied.(map[string]any)["removed_files"] != 2 {
		t.Fatalf("code render cleanup mismatch: %+v", applied)
	}
	if _, err := os.Stat(outDir); !os.IsNotExist(err) {
		t.Fatal("code render intermediate directory was not removed")
	}
	if _, err := os.Stat(videoPath); err != nil {
		t.Fatalf("final video was removed: %v", err)
	}
}
func TestProjectCleanupBlockedByActiveTask(t *testing.T) {
	root, projectID := t.TempDir(), "cleanup-busy"
	if _, rpcErr := projectCreate(requestInput{WorkspaceRoot: root, ProjectID: projectID, Name: projectID, OpenMode: "blank"}); rpcErr != nil {
		t.Fatal(rpcErr)
	}
	if err := writeJSON(filepath.Join(root, metadataDir, jobDir, "active-job.json"), job{ID: "active-job", ProjectID: projectID, Status: "running"}); err != nil {
		t.Fatal(err)
	}
	plan, err := buildProjectCleanupPlan(root, projectID)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Blockers) == 0 {
		t.Fatal("active task did not block cleanup")
	}
}
