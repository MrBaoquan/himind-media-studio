package main

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestMediaArchiveFailedReceiptRetryReusesIntentAndFrozenProvenance(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "output.mp4")
	if err := os.WriteFile(source, []byte("existing rendered bytes"), 0644); err != nil {
		t.Fatal(err)
	}
	hash, _ := fileSHA256(source)
	intent, err := enqueueMediaArchive(root, "project1/artifact1", "library1", source, hash, "title", "video", "render", map[string]any{"project_revision": 1})
	if err != nil {
		t.Fatal(err)
	}
	old := deliveryMediaLibraryAdopt
	t.Cleanup(func() { deliveryMediaLibraryAdopt = old })
	attempts := 0
	key := ""
	deliveryMediaLibraryAdopt = func(cap string, input map[string]any) (map[string]any, error) {
		attempts++
		item := asMapSlice(input["items"])[0]
		if key == "" {
			key = asString(item["idempotency_key"])
		} else if key != asString(item["idempotency_key"]) {
			t.Fatal("retry changed identity")
		}
		if numberFloat(asMap(item["manifest"])["project_revision"]) != 1 {
			t.Fatal("retry changed provenance")
		}
		if attempts == 1 {
			return nil, fmt.Errorf("receipt delivery interrupted")
		}
		return map[string]any{"saved": []any{map[string]any{"id": "asset1", "ref": map[string]any{"version_id": "v1"}}}}, nil
	}
	if _, err = flushMediaArchive(root, intent.ID); err == nil {
		t.Fatal("first interruption ignored")
	}
	again, err := enqueueMediaArchive(root, "project1/artifact1", "library1", source, hash, "changed title", "video", "render", map[string]any{"project_revision": 2})
	if err != nil || again.ID != intent.ID {
		t.Fatal("duplicated outbox", err)
	}
	if _, err = flushMediaArchive(root, intent.ID); err != nil {
		t.Fatal(err)
	}
	if _, err = flushMediaArchive(root, intent.ID); err != nil {
		t.Fatal(err)
	}
	if attempts != 2 {
		t.Fatal("completed receipt replayed", attempts)
	}
}

func TestSelectedAIArchivePolicyDefaultsOffAndCapturesAdoptedTakeOnly(t *testing.T) {
	stubMediaArchiveSubmission(t)
	root := t.TempDir()
	source := filepath.Join(root, "accepted.mp4")
	if err := os.WriteFile(source, []byte("accepted AI bytes"), 0644); err != nil {
		t.Fatal(err)
	}
	hash, _ := fileSHA256(source)
	item := creativePackage{ID: "creative-archive", Title: "航拍片", Revision: 4, Storyboard: map[string]any{"shots": []any{map[string]any{"id": "shot1", "selected_take_id": "take1", "takes": []any{map[string]any{"id": "take1", "path": "accepted.mp4", "sha256": hash, "provider": "ai.video", "model": "test-model", "prompt": "city", "kind": "video", "media_id": "job-1"}, map[string]any{"id": "take2", "path": "candidate.mp4", "sha256": hash, "provider": "ai.video", "model": "test-model", "kind": "video"}}}}}}
	if err := queueAcceptedMediaArchives(root, item); err != nil {
		t.Fatal(err)
	}
	if files, _ := os.ReadDir(archiveDirectory(root)); len(files) != 0 {
		t.Fatal("default archive enabled")
	}
	if err := writeArchiveJSON(filepath.Join(root, metadataDir, "archive-policy.json"), mediaArchivePolicy{Enabled: true, LibraryID: "library1"}); err != nil {
		t.Fatal(err)
	}
	if err := queueAcceptedMediaArchives(root, item); err != nil {
		t.Fatal(err)
	}
	files, _ := os.ReadDir(archiveDirectory(root))
	count := 0
	for _, f := range files {
		if f.IsDir() {
			continue
		}
		count++
		var out mediaArchiveIntent
		if err := readJSON(filepath.Join(archiveDirectory(root), f.Name()), &out); err != nil {
			t.Fatal(err)
		}
		manifest := asMap(asMapSlice(out.Request["items"])[0]["manifest"])
		if asString(manifest["take_id"]) != "take1" || asString(manifest["model"]) != "test-model" || asString(manifest["media_job_id"]) != "job-1" {
			t.Fatal("lost AI provenance", manifest)
		}
	}
	if count != 1 {
		t.Fatal("candidate was archived", count)
	}
}

func TestMediaArchiveReconcilesPersistedCreativeAfterCommitGap(t *testing.T) {
	stubMediaArchiveSubmission(t)
	root := t.TempDir()
	source := filepath.Join(root, "accepted.mp4")
	if err := os.WriteFile(source, []byte("already generated output"), 0644); err != nil {
		t.Fatal(err)
	}
	hash, _ := fileSHA256(source)
	item := creativePackage{ID: "creative-recover", Title: "恢复归档", Revision: 2, Storyboard: map[string]any{"shots": []any{map[string]any{"id": "shot1", "selected_take_id": "take1", "takes": []any{map[string]any{"id": "take1", "path": "accepted.mp4", "sha256": hash, "provider": "ai.video", "model": "fixture"}}}}}}
	// Simulate a process exit after creative.json persisted, before outbox enqueue.
	if err := writeArchiveJSON(filepath.Join(creativeRoot(root, item.ID), "creative.json"), item); err != nil {
		t.Fatal(err)
	}
	if err := writeArchiveJSON(filepath.Join(root, metadataDir, "archive-policy.json"), mediaArchivePolicy{Enabled: true, LibraryID: "library1"}); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if _, rpcError := mediaArchiveCapability("reconcile", requestInput{WorkspaceRoot: root, CreativeID: item.ID}); rpcError != nil {
			t.Fatal(rpcError)
		}
	}
	files, err := filepath.Glob(filepath.Join(archiveDirectory(root), "archive-*.json"))
	if err != nil || len(files) != 1 {
		t.Fatal("reconcile duplicated or lost outbox", files, err)
	}
}

func stubMediaArchiveSubmission(t *testing.T) {
	t.Helper()
	prior := mediaLibraryArchiveSubmit
	t.Cleanup(func() { mediaLibraryArchiveSubmit = prior })
	mediaLibraryArchiveSubmit = func(cap string, input map[string]any) (map[string]any, error) {
		return map[string]any{"job_id": "ingest-fixture", "state": "accepted"}, nil
	}
}

func TestMediaArchiveSubmissionSurvivesBrokerEndAndUsesFreshStatus(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "accepted.mp4")
	if err := os.WriteFile(source, []byte("existing AI bytes"), 0644); err != nil {
		t.Fatal(err)
	}
	hash, _ := fileSHA256(source)
	intent, err := enqueueMediaArchive(root, "creative1/shot1/take1", "library1", source, hash, "AI shot", "video", "generation", map[string]any{"creative_id": "creative1"})
	if err != nil {
		t.Fatal(err)
	}
	prior := mediaLibraryArchiveSubmit
	t.Cleanup(func() { mediaLibraryArchiveSubmit = prior })
	attempts := 0
	mediaLibraryArchiveSubmit = func(cap string, input map[string]any) (map[string]any, error) {
		attempts++
		if cap != "media-library.ingest.start" || input["expected_sha256"] != hash || input["batch_id"] != "creative1" {
			t.Fatal(cap, input)
		}
		return map[string]any{"job_id": "ingest-durable", "state": "accepted"}, nil
	}
	if err = submitMediaArchive(root, intent.ID); err != nil {
		t.Fatal(err)
	}
	var saved mediaArchiveIntent
	if err = readJSON(filepath.Join(archiveDirectory(root), intent.ID+".json"), &saved); err != nil || saved.MediaJobID != "ingest-durable" || saved.State != "running" {
		t.Fatal(saved, err)
	}
	// Parent invocation ends. No child retains its broker; a later status call
	// reconciles the library-owned worker using the new invocation's broker.
	mediaLibraryArchiveSubmit = func(cap string, input map[string]any) (map[string]any, error) {
		if cap != "media-library.ingest.status" || input["job_id"] != "ingest-durable" {
			t.Fatal(cap, input)
		}
		return map[string]any{"job_id": "ingest-durable", "state": "portable_ready", "receipt": map[string]any{"entry_id": "asset1", "ref": map[string]any{"version_id": "version1"}}}, nil
	}
	value, rpcError := mediaArchiveCapability("status", requestInput{WorkspaceRoot: root})
	if rpcError != nil {
		t.Fatal(rpcError)
	}
	items := value.(map[string]any)["items"].([]mediaArchiveIntent)
	if len(items) != 1 || items[0].State != "completed" || attempts != 1 {
		t.Fatal(items, attempts)
	}
}
