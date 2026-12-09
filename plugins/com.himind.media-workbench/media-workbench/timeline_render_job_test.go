package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestTimelineBackgroundPersistenceFailureStopsAndRemovesOwnedOutput(t *testing.T) {
	for _, phase := range []string{"preparing", "encoding", "completed"} {
		t.Run(phase, func(t *testing.T) {
			spec, path, jobPath := timelineWorkerFixture(t)
			injected := false
			writer := func(path string, item job) error {
				if item.Status == phase && !injected {
					injected = true
					return errors.New("test disk unavailable")
				}
				return writeTimelineRenderJob(path, item)
			}
			if err := runTimelineWorkerWithWriter(path, writer); err == nil || !injected {
				t.Fatalf("persistence failure ignored: %v injected=%v", err, injected)
			}
			var item job
			if err := readJSON(jobPath, &item); err != nil {
				t.Fatal(err)
			}
			if item.Status != "failed" || !strings.Contains(item.Message, "保存失败") || item.ArtifactID != "" || item.Progress == 100 {
				t.Fatalf("false cancellation/completion: %+v", item)
			}
			for _, owned := range []string{filepath.Join(spec.Workspace, spec.Input.OutputPath), filepath.Join(spec.Workspace, spec.Input.OutputPath) + ".json"} {
				if _, err := os.Stat(owned); !os.IsNotExist(err) {
					t.Fatalf("failed job retained output: %s %v", owned, err)
				}
			}
		})
	}
}

func TestTimelineBackgroundReuseBindsEffectiveInputAndDependencies(t *testing.T) {
	spec, path, jobPath := timelineWorkerFixture(t)
	before, _ := os.ReadFile(jobPath)
	check := func(in requestInput, reused bool) {
		t.Helper()
		result, rpcErr := startTimelineBackgroundRender(spec.Workspace, in)
		if rpcErr != nil {
			t.Fatal(rpcErr)
		}
		payload := result.(map[string]any)
		if reused {
			if payload["reused"] != true || payload["job"].(job).ID != spec.JobID {
				t.Fatalf("identical input not reused: %#v", payload)
			}
		} else if payload["state"] != "blocked" {
			t.Fatalf("different input reused or started: %#v", payload)
		}
		after, _ := os.ReadFile(jobPath)
		if string(before) != string(after) {
			t.Fatal("submit changed owned worker state")
		}
	}
	in := spec.Input
	in.Background = true
	in.OutputPath, in.SubtitlePath = "caller-output.mp4", "caller-subtitle.srt"
	check(in, true) // Both destinations are always owned by the background worker.
	for name, change := range map[string]func(*requestInput){
		"subtitle-style": func(in *requestInput) { in.SubtitleStyle = "outline" },
		"burn-subtitles": func(in *requestInput) { in.BurnSubtitles = !in.BurnSubtitles },
		"qa":             func(in *requestInput) { in.SkipQA = !in.SkipQA },
		"preset":         func(in *requestInput) { in.DeliveryPreset = "douyin" },
		"relinked-media": func(in *requestInput) {
			for id, path := range in.MediaPaths {
				data, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				copyPath := filepath.Join(spec.Workspace, "relinked-copy"+filepath.Ext(path))
				if err := os.WriteFile(copyPath, data, 0600); err != nil {
					t.Fatal(err)
				}
				in.MediaPaths[id] = copyPath
				break
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			var changed requestInput
			encoded, _ := json.Marshal(in)
			if err := json.Unmarshal(encoded, &changed); err != nil {
				t.Fatal(err)
			}
			change(&changed)
			check(changed, false)
		})
	}
	for media := range spec.MediaHashes {
		original, err := os.ReadFile(media)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(media, append(original, 1), 0600); err != nil {
			t.Fatal(err)
		}
		check(in, false)
		if err := os.WriteFile(media, original, 0600); err != nil {
			t.Fatal(err)
		}
		break
	}
	// A modified snapshot must not be returned just because its visible fields match.
	data, _ := os.ReadFile(path)
	if err := os.WriteFile(path, append(data, '\n'), 0600); err != nil {
		t.Fatal(err)
	}
	check(in, false)
}

func TestTimelineBackgroundReuseIncludesSourceLineage(t *testing.T) {
	prior := timelineWorkerSpec{Input: requestInput{ProjectID: "project-1"}, MediaHashes: map[string]string{"media": "a"}, Lineage: &renderLineage{TimelineRevision: 1, SourceHash: "original"}}
	changed := *prior.Lineage
	changed.SourceHash = "changed"
	if sameTimelineRenderInput(prior, prior.Input, prior.MediaHashes, &changed) {
		t.Fatal("changed source lineage reused")
	}
}

func TestTimelineBackgroundReusesVerifiedCompletedArtifact(t *testing.T) {
	spec, path, jobPath := timelineWorkerFixture(t)
	if err := runTimelineWorker(path); err != nil {
		t.Fatal(err)
	}
	in := spec.Input
	in.Background, in.ReuseCompleted = true, true
	result, rpcErr := startTimelineBackgroundRender(spec.Workspace, in)
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	reused := result.(map[string]any)
	if reused["state"] != "completed" || reused["reused"] != true ||
		reused["artifact"].(artifact).ID != spec.ArtifactID || len(projectJobs(spec.Workspace, in.ProjectID)) != 1 {
		t.Fatalf("completed result was not reused: %#v", result)
	}
	if err := os.Remove(filepath.Join(spec.Workspace, spec.Input.OutputPath)); err != nil {
		t.Fatal(err)
	}
	// Seed an active, different request so the stale artifact cannot launch a worker in this test.
	var item job
	if err := readJSON(jobPath, &item); err != nil {
		t.Fatal(err)
	}
	item.ID, item.Status, item.RecipeSHA256, item.UpdatedAt = "different-running", "queued", "", now()
	activePath := filepath.Join(spec.Workspace, metadataDir, jobDir, item.ID+".json")
	if err := writeTimelineRenderJob(activePath, item); err != nil {
		t.Fatal(err)
	}
	result, rpcErr = startTimelineBackgroundRender(spec.Workspace, in)
	if rpcErr != nil || result.(map[string]any)["state"] != "blocked" {
		t.Fatalf("active export not respected: %v %v", result, rpcErr)
	}
}

func TestTimelineBackgroundCompletionPrunesSupersededDraft(t *testing.T) {
	spec, path, jobPath := timelineWorkerFixture(t)
	spec.Input.RenderRetention = renderWorkingDraft
	if err := writeJSON(path, spec); err != nil {
		t.Fatal(err)
	}
	digest, err := fileSHA256(path)
	if err != nil {
		t.Fatal(err)
	}
	var queued job
	if err := readJSON(jobPath, &queued); err != nil {
		t.Fatal(err)
	}
	queued.RecipeSHA256 = digest
	if err := writeTimelineRenderJob(jobPath, queued); err != nil {
		t.Fatal(err)
	}
	artifactRoot := filepath.Join(spec.Workspace, metadataDir, artifactDir)
	if err := os.MkdirAll(artifactRoot, 0755); err != nil {
		t.Fatal(err)
	}
	oldPath := filepath.Join(artifactRoot, "video-old-draft.mp4")
	if err := os.WriteFile(oldPath, []byte("old-draft"), 0600); err != nil {
		t.Fatal(err)
	}
	old := artifact{ID: "video-old-draft", Kind: "video/mp4", Role: "delivery", ProjectID: spec.Input.ProjectID, Ready: true,
		Path: workspaceRelativePath(spec.Workspace, oldPath), Size: int64(len("old-draft")), RenderDraftJob: "timeline-render-old"}
	if err := writeArtifactRecord(oldPath+".json", old); err != nil {
		t.Fatal(err)
	}
	if err := runTimelineWorker(path); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(oldPath); !os.IsNotExist(err) {
		t.Fatal("superseded working draft was not removed")
	}
	var receipt job
	if err := readJSON(jobPath, &receipt); err != nil {
		t.Fatal(err)
	}
	if receipt.Status != "completed" || receipt.Cleanup == nil || receipt.Cleanup.RemovedArtifacts != 1 || receipt.Cleanup.RemovedBytes != int64(len("old-draft")) {
		t.Fatalf("cleanup receipt mismatch: %+v", receipt)
	}
}
func timelineWorkerFixture(t *testing.T) (timelineWorkerSpec, string, string) {
	t.Helper()
	root, item, doc, paths := setupTimelineExportProject(t)
	in := requestInput{WorkspaceRoot: root, ProjectID: item.ID, Timeline: doc, MediaPaths: paths, DeliveryPreset: "master"}
	lineage, blocked, rpcErr := timelineRenderLineage(root, in)
	if rpcErr != nil || blocked != nil {
		t.Fatalf("lineage: %v %v", rpcErr, blocked)
	}
	hashes, err := timelineRenderMediaHashes(root, in)
	if err != nil {
		t.Fatal(err)
	}
	id, artifactID := newID("timeline-render"), newID("video-artifact")
	in.OutputPath = filepath.ToSlash(filepath.Join(metadataDir, artifactDir, artifactID+".mp4"))
	spec := timelineWorkerSpec{Kind: "timeline-ffmpeg", Workspace: root, JobID: id, ArtifactID: artifactID, Input: in, MediaHashes: hashes, Lineage: lineage}
	specPath := filepath.Join(root, metadataDir, jobDir, id+".worker.json")
	jobPath := filepath.Join(root, metadataDir, jobDir, id+".json")
	if err := writeJSON(specPath, spec); err != nil {
		t.Fatal(err)
	}
	digest, _ := fileSHA256(specPath)
	if err := writeTimelineRenderJob(jobPath, job{ID: id, ProjectID: item.ID, Stage: "render", Adapter: "timeline-ffmpeg", Status: "queued", RecipePath: specPath, RecipeSHA256: digest, CreatedAt: now(), UpdatedAt: now()}); err != nil {
		t.Fatal(err)
	}
	return spec, specPath, jobPath
}

func TestTimelineBackgroundWorkerHelper(t *testing.T) {
	if os.Getenv("HIMIND_TIMELINE_WORKER_TEST") != "1" {
		return
	}
	if err := runTimelineWorker(os.Args[len(os.Args)-1]); err != nil {
		os.Exit(2)
	}
	os.Exit(0)
}

func TestTimelineBackgroundCrossProcessCompletionRetainsSnapshotLineage(t *testing.T) {
	spec, path, jobPath := timelineWorkerFixture(t)
	// A saved edit after submission must not silently alter this export.
	changed := timelineEditCopy(spec.Input.Timeline)
	changed.Revision++
	changed.Tracks[0].Clips[0].VolumeDB = -3
	if err := writeJSON(timelineStorePath(spec.Workspace, spec.Input.ProjectID), changed); err != nil {
		t.Fatal(err)
	}
	command := exec.Command(os.Args[0], "-test.run=^TestTimelineBackgroundWorkerHelper$", "--", path)
	command.Env = append(os.Environ(), "HIMIND_TIMELINE_WORKER_TEST=1")
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("worker: %v %s", err, output)
	}
	result, rpcErr := jobStatus(requestInput{WorkspaceRoot: spec.Workspace, JobID: spec.JobID}, "render")
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	status := result.(map[string]any)
	item := status["job"].(job)
	artifactItem, ok := status["artifact"].(artifact)
	if item.Status != "completed" || item.Progress != 100 || !ok || artifactItem.Lineage.TimelineRevision != spec.Input.Timeline.Revision {
		t.Fatalf("completion/snapshot mismatch: %#v", result)
	}
	before, _ := os.ReadFile(jobPath)
	if err := runTimelineWorker(path); err == nil {
		t.Fatal("duplicate worker accepted")
	}
	after, _ := os.ReadFile(jobPath)
	if string(before) != string(after) {
		t.Fatal("duplicate worker changed completed job")
	}
}

func TestTimelineBackgroundCancelRequiresWorkerConfirmationAndNoArtifact(t *testing.T) {
	spec, path, jobPath := timelineWorkerFixture(t)
	before, _ := os.ReadFile(jobPath)
	result, rpcErr := jobCancel(requestInput{WorkspaceRoot: spec.Workspace, JobID: spec.JobID}, "render")
	if rpcErr != nil || result.(map[string]any)["cancel_requested"] != true {
		t.Fatalf("cancel: %v %#v", rpcErr, result)
	}
	after, _ := os.ReadFile(jobPath)
	if string(before) != string(after) {
		t.Fatal("cancel rewrote worker state instead of marker")
	}
	_ = runTimelineWorker(path)
	var item job
	_ = readJSON(jobPath, &item)
	if item.Status != "cancelled" || item.ArtifactID != "" {
		t.Fatalf("cancelled job: %+v", item)
	}
	if _, err := os.Stat(filepath.Join(spec.Workspace, spec.Input.OutputPath)); !os.IsNotExist(err) {
		t.Fatal("cancel left partial output")
	}
}

func TestTimelineBackgroundRejectsChangedMediaAndSnapshot(t *testing.T) {
	for _, target := range []string{"media", "snapshot"} {
		t.Run(target, func(t *testing.T) {
			spec, path, jobPath := timelineWorkerFixture(t)
			if target == "media" {
				for mediaPath := range spec.MediaHashes {
					if err := os.WriteFile(mediaPath, []byte("changed after submit"), 0600); err != nil {
						t.Fatal(err)
					}
					break
				}
			} else {
				spec.Input.BurnSubtitles = !spec.Input.BurnSubtitles
				_ = writeJSON(path, spec)
			}
			if err := runTimelineWorker(path); err == nil {
				t.Fatal("changed input accepted")
			}
			var item job
			_ = readJSON(jobPath, &item)
			if item.Status != "failed" || item.ArtifactID != "" || !strings.Contains(item.Message, "改变") {
				t.Fatalf("changed input not blocked: %+v", item)
			}
		})
	}
}

func TestTimelineBackgroundStatusIsReadonlyAndStaleWorkerFails(t *testing.T) {
	spec, _, jobPath := timelineWorkerFixture(t)
	var item job
	_ = readJSON(jobPath, &item)
	item.UpdatedAt = time.Now().Add(-time.Minute).UTC().Format(time.RFC3339)
	_ = writeTimelineRenderJob(jobPath, item)
	before, _ := os.ReadFile(jobPath)
	result, rpcErr := jobStatus(requestInput{WorkspaceRoot: spec.Workspace, JobID: spec.JobID}, "render")
	if rpcErr != nil || result.(map[string]any)["job"].(job).Status != "failed" {
		t.Fatalf("stale: %v %#v", rpcErr, result)
	}
	after, _ := os.ReadFile(jobPath)
	if string(before) != string(after) {
		t.Fatal("status wrote stale job")
	}
}

func TestTimelineFFmpegRealEncodingCancelsAtProgress(t *testing.T) {
	ffmpeg, err := toolPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg missing")
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	observed := false
	in := requestInput{renderControl: &timelineRenderControl{ctx: ctx, report: func(stage string, progress int) {
		if stage == "encoding" && progress >= 5 {
			observed = true
			cancel()
		}
	}}}
	_, err = runTimelineFFmpeg(in, ffmpeg, []string{"-f", "lavfi", "-i", "testsrc2=s=1280x720:r=30:d=60", "-f", "null", "-"}, 60)
	if err == nil || !observed || ctx.Err() != context.Canceled {
		t.Fatalf("cancel ignored: %v observed=%v", err, observed)
	}
}
