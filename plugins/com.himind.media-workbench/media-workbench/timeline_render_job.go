package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"himind-plugin/media-workbench/internal/himindjsonrpc"
)

type timelineRenderControl struct {
	ctx    context.Context
	report func(string, int)
}

type timelineWorkerSpec struct {
	Kind        string            `json:"kind"`
	Workspace   string            `json:"workspace_root"`
	JobID       string            `json:"job_id"`
	ArtifactID  string            `json:"artifact_id"`
	Input       requestInput      `json:"input"`
	MediaHashes map[string]string `json:"media_hashes"`
	Lineage     *renderLineage    `json:"lineage,omitempty"`
}

func timelineRenderContext(in requestInput) context.Context {
	if in.renderControl != nil {
		return in.renderControl.ctx
	}
	return context.Background()
}

// Only the worker writes its job. Readers never overwrite a running snapshot;
// cancellation is a separate marker, consumed before artifact registration.
func writeTimelineRenderJob(path string, item job) error {
	data, err := json.MarshalIndent(item, "", "  ")
	if err != nil {
		return err
	}
	file, err := os.CreateTemp(filepath.Dir(path), ".render-job-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	if _, err = file.Write(data); err == nil {
		err = file.Close()
	} else {
		file.Close()
	}
	if err != nil {
		return err
	}
	return os.Rename(file.Name(), path)
}

func timelineRenderMediaHashes(root string, in requestInput) (map[string]string, error) {
	hashes := map[string]string{}
	add := func(path string) error {
		if _, exists := hashes[path]; exists {
			return nil
		}
		hash, err := fileSHA256(path)
		if err != nil {
			return err
		}
		hashes[path] = hash
		return nil
	}
	for _, track := range in.Timeline.Tracks {
		for _, clip := range track.Clips {
			if clip.Color != nil && clip.Color.LUT != "" {
				path, err := workspaceFile(root, clip.Color.LUT)
				if err != nil {
					return nil, err
				}
				if err := add(path); err != nil {
					return nil, fmt.Errorf("LUT不可读取: %w", err)
				}
			}
			if clip.MediaID == "" {
				continue
			}
			path, err := workspaceFile(root, in.MediaPaths[clip.MediaID])
			if err != nil || strings.TrimSpace(in.MediaPaths[clip.MediaID]) == "" {
				return nil, fmt.Errorf("素材路径不可用: %s", clip.MediaID)
			}
			if err := add(path); err != nil {
				return nil, fmt.Errorf("素材不可读取: %s: %w", clip.MediaID, err)
			}
		}
	}
	return hashes, nil
}

func validateTimelineRenderHashes(spec timelineWorkerSpec) error {
	actual, err := timelineRenderMediaHashes(spec.Workspace, spec.Input)
	if err != nil {
		return err
	}
	if !jsonValuesEqual(actual, spec.MediaHashes) {
		return fmt.Errorf("导出素材已改变，未登记成片。请检查素材后重新导出。")
	}
	return nil
}

// Compare every effective request field, including relink mappings, subtitle
// style and QA options. Worker-owned output paths are not caller choices.
func sameTimelineRenderInput(prior timelineWorkerSpec, in requestInput, hashes map[string]string, lineage *renderLineage) bool {
	previous := prior.Input
	previous.Background, in.Background = false, false
	previous.ReuseCompleted, in.ReuseCompleted = false, false
	previous.OutputPath, in.OutputPath = "", ""
	previous.SubtitlePath, in.SubtitlePath = "", ""
	return jsonValuesEqual(previous, in) && jsonValuesEqual(prior.MediaHashes, hashes) && jsonValuesEqual(prior.Lineage, lineage)
}

func startTimelineBackgroundRender(root string, in requestInput) (any, *himindjsonrpc.Error) {
	switch in.RenderRetention {
	case "", renderWorkingDraft, "independent":
	default:
		return nil, himindjsonrpc.InvalidParams("render_retention must be working_draft or independent")
	}
	if !idPattern.MatchString(in.ProjectID) {
		return nil, himindjsonrpc.InvalidParams("后台导出需要已保存项目")
	}
	unlock, lockErr := acquireFilePathLock(filepath.Join(root, metadataDir, projectDir, in.ProjectID, ".render-submit.lock"), 5*time.Second)
	if lockErr != nil {
		return nil, himindjsonrpc.InternalError("项目正在提交导出，请稍后重试。")
	}
	defer unlock()
	lineage, blocked, rpcErr := timelineRenderLineage(root, in)
	if rpcErr != nil || blocked != nil {
		return blocked, rpcErr
	}
	if blockers := validateTimeline(in.Timeline); len(blockers) > 0 {
		return map[string]any{"state": "blocked", "blockers": blockers}, nil
	}
	hashes, err := timelineRenderMediaHashes(root, in)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	if _, err := toolPath("ffmpeg"); err != nil {
		return nil, himindjsonrpc.InvalidParams("缺少ffmpeg")
	}
	jobRoot := filepath.Join(root, metadataDir, jobDir)
	if err := os.MkdirAll(jobRoot, 0755); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	jobs := projectJobs(root, in.ProjectID)
	for _, existing := range jobs {
		if existing.Adapter != "timeline-ffmpeg" || existing.Status == "completed" || existing.Status == "failed" || existing.Status == "cancelled" {
			continue
		}
		updated, err := time.Parse(time.RFC3339, existing.UpdatedAt)
		if err == nil && time.Since(updated) <= 30*time.Second {
			var prior timelineWorkerSpec
			digest, hashErr := fileSHA256(existing.RecipePath)
			if hashErr == nil && digest == existing.RecipeSHA256 && readJSON(existing.RecipePath, &prior) == nil && sameTimelineRenderInput(prior, in, hashes, lineage) {
				return map[string]any{"state": existing.Status, "job": existing, "reused": true, "adapter": "timeline-ffmpeg"}, nil
			}
			return map[string]any{"state": "blocked", "blockers": []string{"已有不同导出输入的任务，请完成或取消后重试。素材、字幕与检查设置须一致才能复用。"}}, nil
		}
	}
	if in.ReuseCompleted {
		workingID := ""
		if in.RenderRetention == renderWorkingDraft {
			for _, candidate := range projectArtifacts(root, in.ProjectID) {
				if candidate.RenderDraftJob != "" {
					workingID = candidate.ID
					break
				}
			}
		}
		for _, existing := range jobs {
			if existing.Adapter != "timeline-ffmpeg" || existing.Status != "completed" || !idPattern.MatchString(existing.ArtifactID) {
				continue
			}
			if in.RenderRetention == renderWorkingDraft && existing.ArtifactID != workingID {
				continue
			}
			digest, hashErr := fileSHA256(existing.RecipePath)
			var prior timelineWorkerSpec
			if hashErr != nil || digest != existing.RecipeSHA256 || readJSON(existing.RecipePath, &prior) != nil ||
				prior.ArtifactID != existing.ArtifactID || prior.JobID != existing.ID || !sameTimelineRenderInput(prior, in, hashes, lineage) {
				continue
			}
			path := filepath.Join(root, metadataDir, artifactDir, existing.ArtifactID+".mp4")
			var artifactItem artifact
			if readArtifactIndex(root, path+".json", &artifactItem) != nil || artifactItem.ID != existing.ArtifactID ||
				!artifactItem.Ready || artifactItem.ProjectID != in.ProjectID || !jsonValuesEqual(artifactItem.Lineage, lineage) {
				continue
			}
			if resolveArtifactRecord(root, &artifactItem) != nil || !sameArtifactFile(artifactItem.Path, path) {
				continue
			}
			if in.RenderRetention == renderWorkingDraft && artifactItem.DeliverySpec == nil {
				continue
			}
			hash, err := fileSHA256Stream(path)
			if err == nil && hash == artifactItem.SHA256 {
				existing.ArtifactPath = workspaceRelativePath(root, artifactItem.Path)
				result := map[string]any{"state": "completed", "reused": true, "adapter": "timeline-ffmpeg", "job": existing, "artifact": artifactItem}
				if in.RenderRetention == renderWorkingDraft {
					cleanup := pruneSupersededTimelineRenders(root, in.ProjectID, artifactItem.ID)
					if cleanup.RemovedArtifacts > 0 || cleanup.StaleCovers > 0 || len(cleanup.Warnings) > 0 {
						existing.Cleanup = &cleanup
						result["cleanup"] = cleanup
						_ = writeTimelineRenderJob(filepath.Join(jobRoot, existing.ID+".json"), existing)
						result["job"] = existing
					}
				}
				return result, nil
			}
		}
	}
	identifier, artifactID := newID("timeline-render"), newID("video-artifact")
	jobPath := filepath.Join(jobRoot, identifier+".json")
	specPath := filepath.Join(jobRoot, identifier+".worker.json")
	in.Background = false
	in.SubtitlePath = "" // Background jobs own their subtitle sidecars.
	in.OutputPath = filepath.ToSlash(filepath.Join(metadataDir, artifactDir, artifactID+".mp4"))
	spec := timelineWorkerSpec{Kind: "timeline-ffmpeg", Workspace: root, JobID: identifier, ArtifactID: artifactID, Input: in, MediaHashes: hashes, Lineage: lineage}
	if err := writeJSON(specPath, spec); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	digest, err := fileSHA256(specPath)
	if err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	item := job{ID: identifier, ProjectID: in.ProjectID, Stage: "render", Adapter: "timeline-ffmpeg", Status: "queued", RecipePath: specPath, RecipeSHA256: digest, Message: "等待导出", CreatedAt: now(), UpdatedAt: now()}
	if err := writeTimelineRenderJob(jobPath, item); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	executable, err := os.Executable()
	if err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	command := exec.Command(executable, "--render-job", specPath)
	command.Dir = root
	configureTimelineWorker(command)
	// A render worker needs local tools and fonts, never host broker secrets.
	for _, key := range []string{"SystemRoot", "WINDIR", "TEMP", "TMP", "PATH", "LOCALAPPDATA", "APPDATA", "USERPROFILE", "PROCESSOR_ARCHITECTURE"} {
		if value, ok := os.LookupEnv(key); ok {
			command.Env = append(command.Env, key+"="+value)
		}
	}
	if err := command.Start(); err != nil {
		item.Status, item.Message, item.UpdatedAt = "failed", "无法启动导出: "+err.Error(), now()
		_ = writeTimelineRenderJob(jobPath, item)
		return nil, himindjsonrpc.InternalError(item.Message)
	}
	_ = command.Process.Release()
	return map[string]any{"state": "queued", "adapter": "timeline-ffmpeg", "job": item}, nil
}

func runTimelineWorker(specPath string) error {
	return runTimelineWorkerWithWriter(specPath, writeTimelineRenderJob)
}

func runTimelineWorkerWithWriter(specPath string, writeJob func(string, job) error) error {
	var spec timelineWorkerSpec
	if err := readJSON(specPath, &spec); err != nil {
		return err
	}
	root, err := workspace(spec.Workspace)
	if err != nil || !idPattern.MatchString(spec.JobID) || !idPattern.MatchString(spec.ArtifactID) || spec.Kind != "timeline-ffmpeg" {
		return fmt.Errorf("导出工作进程输入无效")
	}
	jobPath := filepath.Join(root, metadataDir, jobDir, spec.JobID+".json")
	expectedSpec := filepath.Join(root, metadataDir, jobDir, spec.JobID+".worker.json")
	resolvedSpec, err := workspaceFile(root, specPath)
	if err != nil || !strings.EqualFold(filepath.Clean(resolvedSpec), filepath.Clean(expectedSpec)) {
		return fmt.Errorf("导出快照路径无效")
	}
	var item job
	if err = readJSON(jobPath, &item); err != nil {
		return err
	}
	if item.ID != spec.JobID || item.Stage != "render" || item.Adapter != "timeline-ffmpeg" || item.ProjectID != spec.Input.ProjectID || spec.Input.WorkspaceRoot != root || item.Status != "queued" {
		return fmt.Errorf("导出作业身份不一致或已开始")
	}
	lock, err := os.OpenFile(jobPath+".worker-lock", os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return fmt.Errorf("导出已有工作进程: %w", err)
	}
	lock.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Hour)
	defer cancel()
	var mu sync.Mutex
	var persistErr error
	persist := func() {
		if err := writeJob(jobPath, item); err != nil {
			if persistErr == nil {
				persistErr = fmt.Errorf("导出状态保存失败，未保留成片。请检查工作区磁盘和写入权限后重试: %w", err)
			}
			cancel()
		}
	}
	update := func(status string, progress int, message string) {
		mu.Lock()
		defer mu.Unlock()
		item.Status, item.Message, item.UpdatedAt, item.WorkerPID = status, message, now(), os.Getpid()
		item.Progress = max(item.Progress, min(progress, 99))
		persist()
	}
	done, stopped := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(stopped)
		ticker := time.NewTicker(500 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-done:
				return
			case <-ctx.Done():
				return
			case <-ticker.C:
				if _, err := os.Stat(jobPath + ".cancel"); err == nil {
					cancel()
					return
				}
				mu.Lock()
				item.UpdatedAt = now()
				persist()
				mu.Unlock()
			}
		}
	}()
	finishHeartbeat := func() { close(done); <-stopped }
	output := filepath.Join(root, metadataDir, artifactDir, spec.ArtifactID+".mp4")
	fail := func(cause error) error {
		finishHeartbeat()
		_ = os.Remove(output)
		_ = os.Remove(output + ".json")
		if persistErr != nil {
			cause = persistErr
		}
		item.Status, item.Message, item.UpdatedAt = "failed", cause.Error(), now()
		if ctx.Err() == context.Canceled && persistErr == nil {
			item.Status, item.Message = "cancelled", "导出已取消，未登记成片"
		}
		_ = writeJob(jobPath, item)
		return cause
	}
	check := func() error {
		mu.Lock()
		savedError := persistErr
		mu.Unlock()
		if savedError != nil {
			return savedError
		}
		if _, err := os.Stat(jobPath + ".cancel"); err == nil {
			cancel()
		}
		return ctx.Err()
	}
	update("preparing", 2, "正在检查导出快照与素材")
	if err := check(); err != nil {
		return fail(err)
	}
	digest, err := fileSHA256(specPath)
	if err != nil || digest != item.RecipeSHA256 || spec.Input.OutputPath != filepath.ToSlash(filepath.Join(metadataDir, artifactDir, spec.ArtifactID+".mp4")) {
		return fail(fmt.Errorf("导出输入快照已改变"))
	}
	if err := validateTimelineRenderHashes(spec); err != nil {
		return fail(err)
	}
	spec.Input.renderControl = &timelineRenderControl{ctx: ctx, report: func(stage string, progress int) {
		label := "正在编码视频"
		if stage == "mastering" {
			label = "正在检查与处理声音"
		}
		update(stage, progress, label)
	}}
	result, rpcErr := timelineExportCapability(spec.Input)
	if err := check(); err != nil {
		return fail(err)
	}
	if rpcErr != nil {
		return fail(fmt.Errorf("%s", rpcErr.Message))
	}
	payload, _ := result.(map[string]any)
	if payload == nil || payload["state"] != "ready" {
		return fail(fmt.Errorf("导出检查未通过: %v", result))
	}
	update("verifying", 95, "正在核对素材与成片")
	deliverySpec, err := verifyRenderedVideo(root, spec.Input)
	if err != nil {
		return fail(err)
	}
	if err := validateTimelineRenderHashes(spec); err != nil {
		return fail(err)
	}
	if digest, err := fileSHA256(specPath); err != nil || digest != item.RecipeSHA256 {
		return fail(fmt.Errorf("导出输入快照已改变，未登记成片"))
	}
	finishHeartbeat()
	if err := check(); err != nil {
		_ = os.Remove(output)
		item.Status, item.Message, item.UpdatedAt = "failed", err.Error(), now()
		if ctx.Err() == context.Canceled && persistErr == nil {
			item.Status, item.Message = "cancelled", "导出已取消，未登记成片"
		}
		return writeJob(jobPath, item)
	}
	artifactItem, err := describeArtifact(spec.ArtifactID, "video/mp4", output, item.ProjectID, "timeline-ffmpeg", true, spec.Lineage)
	if err == nil {
		artifactItem.DeliverySpec = deliverySpec
		if spec.Input.RenderRetention == renderWorkingDraft {
			artifactItem.RenderDraftJob = item.ID
		}
		err = writeArtifactRecord(output+".json", artifactItem)
	}
	if err != nil {
		_ = os.Remove(output)
		_ = os.Remove(output + ".json")
		item.Status, item.Message, item.UpdatedAt = "failed", err.Error(), now()
		return writeJob(jobPath, item)
	}
	item.Status, item.Progress, item.Message, item.UpdatedAt = "completed", 100, "成片已导出并登记", now()
	item.ArtifactID, item.ArtifactPath = artifactItem.ID, workspaceRelativePath(root, output)
	item.QualityStatus = asString(payload["quality_state"])
	item.QualityReport = map[string]any{"warnings": payload["warnings"], "mastering": payload["mastering"]}
	if err := writeJob(jobPath, item); err != nil {
		_ = os.Remove(output + ".json")
		_ = os.Remove(output)
		item.Status, item.Progress, item.Message, item.UpdatedAt = "failed", 99, "导出完成状态保存失败，未保留成片。请检查工作区磁盘和写入权限后重试。", now()
		item.ArtifactID, item.ArtifactPath = "", ""
		_ = writeJob(jobPath, item)
		return err
	}
	if spec.Input.RenderRetention == renderWorkingDraft {
		cleanup := pruneSupersededTimelineRenders(root, spec.Input.ProjectID, artifactItem.ID)
		if cleanup.RemovedArtifacts > 0 || cleanup.StaleCovers > 0 || len(cleanup.Warnings) > 0 {
			item.Cleanup = &cleanup
			_ = writeJob(jobPath, item)
		}
	}
	return nil
}

func runTimelineFFmpeg(in requestInput, executable string, args []string, duration float64) ([]byte, error) {
	if in.renderControl == nil {
		return exec.Command(executable, args...).CombinedOutput()
	}
	args = append([]string{"-nostdin", "-nostats", "-progress", "pipe:1"}, args...)
	command := exec.CommandContext(in.renderControl.ctx, executable, args...)
	configureTimelineWorker(command)
	stdout, err := command.StdoutPipe()
	if err != nil {
		return nil, err
	}
	var stderr bytes.Buffer
	command.Stderr = &stderr
	if err := command.Start(); err != nil {
		return nil, err
	}
	in.renderControl.report("encoding", 5)
	scanner := bufio.NewScanner(stdout)
	last := 5
	for scanner.Scan() {
		key, value, _ := strings.Cut(scanner.Text(), "=")
		if key != "out_time_us" || duration <= 0 {
			continue
		}
		micros, err := strconv.ParseInt(value, 10, 64)
		if err == nil {
			progress := 5 + min(80, max(0, int(float64(micros)/1e6/duration*80)))
			if progress > last {
				last = progress
				in.renderControl.report("encoding", progress)
			}
		}
	}
	err = command.Wait()
	if err == nil {
		err = scanner.Err()
	}
	return stderr.Bytes(), err
}
