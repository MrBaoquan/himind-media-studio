package main

import (
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func setupTimelineProject(t *testing.T, root string) {
	t.Helper()
	dir := filepath.Join(root, metadataDir, projectDir, "p1")
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "project.json"), []byte(`{"id":"p1","name":"p1"}`), 0644); err != nil {
		t.Fatal(err)
	}
}

func TestTimelineStoreSaveGet(t *testing.T) {
	root := t.TempDir()
	setupTimelineProject(t, root)
	doc := timelineFixture()
	doc.Revision = 0
	saved, rpcErr := timelineSaveCapability(requestInput{WorkspaceRoot: root, ProjectID: "p1", Timeline: doc})
	if rpcErr != nil {
		t.Fatalf("save: %+v", rpcErr)
	}
	savedMap := saved.(map[string]any)
	if savedMap["ok"] != true {
		t.Fatalf("save failed: %+v", savedMap)
	}
	if savedMap["revision"] != 1 {
		t.Fatalf("revision = %v", savedMap["revision"])
	}
	loaded, rpcErr := timelineGetCapability(requestInput{WorkspaceRoot: root, ProjectID: "p1"})
	if rpcErr != nil {
		t.Fatalf("get: %+v", rpcErr)
	}
	loadedMap := loaded.(map[string]any)
	if loadedMap["state"] != "ready" {
		t.Fatalf("state = %v", loadedMap["state"])
	}
	if len(loadedMap["timeline"].(timelineDoc).Tracks) != 1 {
		t.Fatalf("timeline not restored")
	}
}

func TestTimelineStoreRevisionConflict(t *testing.T) {
	root := t.TempDir()
	setupTimelineProject(t, root)
	doc := timelineFixture()
	_, _ = timelineSaveCapability(requestInput{WorkspaceRoot: root, ProjectID: "p1", Timeline: doc})
	conflict, rpcErr := timelineSaveCapability(requestInput{WorkspaceRoot: root, ProjectID: "p1", Timeline: doc, ExpectedRevision: 99})
	if rpcErr != nil {
		t.Fatalf("save: %+v", rpcErr)
	}
	blockers := conflict.(map[string]any)["blockers"].([]string)
	if len(blockers) == 0 || blockers[0][:18] != "REVISION_CONFLICT:" {
		t.Fatalf("expected conflict, got %v", blockers)
	}
}

func TestTimelineApplyIsPreviewOnly(t *testing.T) {
	root := t.TempDir()
	setupTimelineProject(t, root)
	doc := timelineFixture()
	doc.Revision = 1
	result, rpcErr := timelineApply(requestInput{
		WorkspaceRoot: root,
		ProjectID:     "p1",
		Timeline:      doc,
		Commands:      []timelineCommand{{Op: "trim", TrackID: "V1", ClipID: "c1", DurationFrames: 299, CommandID: "preview-only"}},
	})
	if rpcErr != nil {
		t.Fatalf("apply preview: %+v", rpcErr)
	}
	value := result.(map[string]any)
	if value["persisted"] != false || value["state"] != "preview" {
		t.Fatalf("apply must be preview-only: %+v", value)
	}
	entries, err := loadTimelineCommandLog(root, "p1")
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("preview wrote command history: %+v", entries)
	}
	if _, err := os.Stat(timelineStorePath(root, "p1")); !os.IsNotExist(err) {
		t.Fatalf("preview wrote timeline store: %v", err)
	}
}

func TestTimelineSaveCommitsCommandsOnlyWithSnapshot(t *testing.T) {
	root := t.TempDir()
	setupTimelineProject(t, root)
	doc := timelineFixture()
	doc.Revision = 1
	commands := []timelineCommand{{Op: "trim", TrackID: "V1", ClipID: "c1", DurationFrames: 299, CommandID: "saved-once"}}
	saved, rpcErr := timelineSaveCapability(requestInput{WorkspaceRoot: root, ProjectID: "p1", Timeline: doc, Commands: commands})
	if rpcErr != nil {
		t.Fatalf("save: %+v", rpcErr)
	}
	if saved.(map[string]any)["command_count"] != 1 {
		t.Fatalf("unexpected save result: %+v", saved)
	}
	entries, err := loadTimelineCommandLog(root, "p1")
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].CommandID != "saved-once" || entries[0].Revision != 1 {
		t.Fatalf("unexpected command log: %+v", entries)
	}
}

func TestTimelineSaveConcurrentSnapshotCommitsOnce(t *testing.T) {
	root := t.TempDir()
	setupTimelineProject(t, root)
	base := timelineFixture()
	base.Revision = 1
	if _, rpcErr := timelineSaveCapability(requestInput{WorkspaceRoot: root, ProjectID: "p1", Timeline: base}); rpcErr != nil {
		t.Fatalf("seed: %+v", rpcErr)
	}
	next := timelineFixture()
	next.Revision = 2
	next.Tracks[0].Clips[0].DurationFrames = 299
	commands := []timelineCommand{{Op: "trim", TrackID: "V1", ClipID: "c1", DurationFrames: 299, CommandID: "concurrent-once"}}
	results := make(chan bool, 2)
	var wg sync.WaitGroup
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			value, rpcErr := timelineSaveCapability(requestInput{WorkspaceRoot: root, ProjectID: "p1", Timeline: next, ExpectedRevision: 1, Commands: commands})
			results <- rpcErr == nil && value.(map[string]any)["ok"] == true
		}()
	}
	wg.Wait()
	close(results)
	successes := 0
	for ok := range results {
		if ok {
			successes++
		}
	}
	if successes != 1 {
		t.Fatalf("expected exactly one successful save, got %d", successes)
	}
	entries, err := loadTimelineCommandLog(root, "p1")
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Fatalf("expected one committed command, got %+v", entries)
	}
}

func TestTimelineSaveRollsBackSnapshotWhenCommandLogFails(t *testing.T) {
	root := t.TempDir()
	setupTimelineProject(t, root)
	base := timelineFixture()
	base.Revision = 1
	if _, rpcErr := timelineSaveCapability(requestInput{WorkspaceRoot: root, ProjectID: "p1", Timeline: base}); rpcErr != nil {
		t.Fatalf("seed save: %+v", rpcErr)
	}
	logPath := timelineCommandLogPath(root, "p1")
	if err := os.MkdirAll(logPath, 0755); err != nil {
		t.Fatal(err)
	}
	next := timelineFixture()
	next.Revision = 2
	next.Tracks[0].Clips[0].DurationFrames = 299
	_, rpcErr := timelineSaveCapability(requestInput{
		WorkspaceRoot:    root,
		ProjectID:        "p1",
		Timeline:         next,
		ExpectedRevision: 1,
		Commands:         []timelineCommand{{Op: "trim", TrackID: "V1", ClipID: "c1", DurationFrames: 299, CommandID: "must-rollback"}},
	})
	if rpcErr == nil {
		t.Fatal("expected command log write failure")
	}
	loaded, getErr := timelineGetCapability(requestInput{WorkspaceRoot: root, ProjectID: "p1"})
	if getErr != nil {
		t.Fatalf("get after failed save: %+v", getErr)
	}
	doc := loaded.(map[string]any)["timeline"].(timelineDoc)
	if doc.Revision != 1 || doc.Tracks[0].Clips[0].DurationFrames != 300 {
		t.Fatalf("snapshot changed after failed save: revision=%d duration=%d", doc.Revision, doc.Tracks[0].Clips[0].DurationFrames)
	}
}
