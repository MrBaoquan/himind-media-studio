package main

import (
	"image"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestReviewEvidenceAndIsolation(t *testing.T) {
	p := visualMediaProbe{Duration: 300, FPS: 30, Width: 2160, Height: 3840}
	if observedBudget(p, 10*time.Second, 40) <= inspectionBudget(p) || observedBudget(p, 1*time.Second, 40) != inspectionBudget(p) {
		t.Fatal("adaptive budget")
	}
	frames := detectorFrames("freeze_start: 1.54\nblack_start:2.2", 30)
	if len(frames) != 2 || frames[0].Seconds != 31.54 || frames[0].Kind != "静帧" {
		t.Fatal(frames)
	}
	frames[0].Thumbnail = reviewThumbnail(image.NewRGBA(image.Rect(0, 0, 300, 600)))
	if !strings.HasPrefix(frames[0].Thumbnail, "/9j/") {
		t.Fatal("missing preview")
	}
	root := t.TempDir()
	demo := writeCodeDemo(t, root)
	projectData, rpcErr := projectImport(requestInput{WorkspaceRoot: root, Name: "metro-archive", SourceDir: demo})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	item := projectData.(map[string]any)["project"].(project)
	video := filepath.Join(root, metadataDir, artifactDir, "review.mp4")
	if err := os.MkdirAll(filepath.Dir(video), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(video, []byte("first"), 0600); err != nil {
		t.Fatal(err)
	}
	a, err := makeArtifact("review", "video/mp4", video, item.ID, "fixture", true)
	if err != nil {
		t.Fatal(err)
	}
	report := visualReport{OK: true, Warnings: []string{"片尾停顿"}, Evidence: frames}
	_, rpcErr = recordVisualQualityArtifact(root, item.ID, a.ID, a.SHA256, report)
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	in := requestInput{WorkspaceRoot: root, ProjectID: item.ID}
	ctx, rpcErr := projectContext(in)
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	key := ctx.(map[string]any)["review_keys"].(map[string]string)[a.ID]
	in.Studio = studioChange{Action: "review", Base: a.ID, Fingerprint: key, Note: "片尾有意停留"}
	if _, e := studioUpdate(in); e != nil {
		t.Fatal(e)
	}
	h, err := loadHandoff(root, item.ID)
	if err != nil || h.Reviews[key].SHA != a.SHA256 || key == "" {
		t.Fatal(h, err)
	}
	in.Studio = studioChange{Action: "confirm", Version: 1, Point: checkpoint{Key: "title", Label: "标题", Sample: a.ID, Seconds: 1}}
	if _, e := studioUpdate(in); e != nil {
		t.Fatal(e)
	}
	for i, target := range []string{root, t.TempDir()} {
		data, fail := projectDuplicate(requestInput{WorkspaceRoot: target, SourceWorkspaceRoot: root, SourceProjectID: item.ID, Name: "metro-copy"})
		if fail != nil {
			t.Fatal(i, fail)
		}
		child := data.(map[string]any)["project"].(project)
		ctx, fail := projectContext(requestInput{WorkspaceRoot: target, ProjectID: child.ID})
		if fail != nil {
			t.Fatal(fail)
		}
		childCtx := ctx.(map[string]any)
		state := childCtx["continuity"].(handoffRecord)
		point := state.Confirmations[0]
		if point.Changed || childCtx["references"].(map[string]artifact)[point.Sample].SHA256 != a.SHA256 || len(state.Reviews) != 0 {
			t.Fatal(i, state)
		}
	}
	c := studioChange{Base: a.ID, Fingerprint: key, Note: "复核"}
	if err = os.WriteFile(video, []byte("substituted"), 0600); err != nil {
		t.Fatal(err)
	}
	if acknowledgeWarning(root, item.ID, &h, c) == nil {
		t.Fatal("review reused on swapped bytes")
	}
	if err = os.WriteFile(video, []byte("first"), 0600); err != nil {
		t.Fatal(err)
	}
	report.Warnings = []string{"另一条提醒"}
	if _, e := recordVisualQualityArtifact(root, item.ID, a.ID, a.SHA256, report); e != nil {
		t.Fatal(e)
	}
	if acknowledgeWarning(root, item.ID, &h, c) == nil {
		t.Fatal("review reused for another warning")
	}
}
