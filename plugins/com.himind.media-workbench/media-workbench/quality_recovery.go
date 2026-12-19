package main

import (
	"bufio"
	"context"
	"fmt"
	"himind-plugin/media-workbench/internal/himindjsonrpc"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

func inspectionMode(mode string) string {
	switch mode {
	case "direct", "standard":
		return mode
	default:
		return "deep"
	}
}

// Budget includes startup and scales by pixel frames. FFmpeg progress provides
// a separate stall limit. A slow stream is not a content failure.
func inspectionBudget(p visualMediaProbe) time.Duration {
	work := p.Duration * math.Max(1, p.FPS) * float64(p.Width) * float64(p.Height)
	return time.Duration(math.Min(14400, math.Max(120, 60+work/120e6))) * time.Second
}

// Extend a conservative initial deadline using measured decoder throughput.
// Never shorten the deadline. No progress still trips the independent watchdog.
func observedBudget(p visualMediaProbe, elapsed time.Duration, frames int) time.Duration {
	floor := inspectionBudget(p)
	if elapsed < 2*time.Second || frames <= 0 {
		return floor
	}
	predicted := float64(elapsed)*p.Duration*p.FPS/float64(frames)*1.5 + float64(time.Minute)
	return max(floor, time.Duration(math.Min(float64(4*time.Hour), predicted)))
}
func inspectStream(in requestInput, path string, p visualMediaProbe) (string, int, error) {
	parent := timelineRenderContext(in)
	limit := inspectionBudget(p)
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	started := time.Now()
	deadline := time.AfterFunc(limit, cancel)
	defer deadline.Stop()
	cmd := exec.CommandContext(ctx, "ffmpeg", "-hide_banner", "-nostdin", "-nostats", "-xerror", "-progress", "pipe:1", "-i", path, "-map", "0:v:0", "-vf", "blackdetect=d=0.2:pix_th=0.10,freezedetect=n=0.002:d=1.5", "-an", "-fps_mode", "passthrough", "-f", "null", "-")
	var log strings.Builder
	cmd.Stderr = &log
	out, e := cmd.StdoutPipe()
	if e != nil {
		return "", 0, e
	}
	if e = cmd.Start(); e != nil {
		return "", 0, e
	}
	watchdog := time.AfterFunc(90*time.Second, cancel)
	defer watchdog.Stop()
	n := 0
	scan := bufio.NewScanner(out)
	for scan.Scan() {
		if v, ok := strings.CutPrefix(scan.Text(), "frame="); ok {
			k, _ := strconv.Atoi(strings.TrimSpace(v))
			if k > n {
				n = k
				elapsed := time.Since(started)
				if longer := observedBudget(p, elapsed, n); longer > limit {
					limit = longer
					deadline.Reset(limit - elapsed)
				}
				watchdog.Reset(90 * time.Second)
				if in.renderControl != nil && in.renderControl.report != nil {
					in.renderControl.report("正在解码并检测黑帧和静帧", min(85, 10+int(75*float64(n)/math.Max(1, p.Duration*p.FPS))))
				}
			}
		}
	}
	if scan.Err() != nil {
		cancel()
	}
	e = cmd.Wait()
	if parent.Err() != nil {
		return "", n, parent.Err()
	}
	if ctx.Err() != nil {
		return "", n, fmt.Errorf("QA_TIMEOUT 读取到第 %d 帧，检查限时 %s 或连续 90 秒无进度，可对原件复检", n, limit)
	}
	if n == 0 && e == nil {
		e = fmt.Errorf("没有解码到视频帧")
	}
	if e != nil || n == 0 {
		return "", n, fmt.Errorf("QA_DECODE 第 %d 帧，%s", n, conciseProcessOutput([]byte(log.String()), e))
	}
	return log.String(), n, nil
}

type inspectionSpec struct {
	Kind                                             string `json:"kind"`
	Root, ID, Project, Artifact, Digest, Mode, Times string
}

func inspectionLive(j job) bool {
	t, e := time.Parse(time.RFC3339, j.UpdatedAt)
	return e == nil && time.Since(t) < 45*time.Second && (j.Status == "queued" || j.Status == "quality")
}
func queueInspection(root string, in requestInput, a artifact) (any, *himindjsonrpc.Error) {
	if !a.Ready || !strings.HasPrefix(a.Kind, "video/") || !strings.EqualFold(a.SHA256, in.SHA256) {
		return nil, himindjsonrpc.InvalidParams("请刷新并选择摘要一致的成片")
	}
	dir := filepath.Join(root, metadataDir, jobDir)
	if e := os.MkdirAll(dir, 0755); e != nil {
		return nil, himindjsonrpc.InternalError(e.Error())
	}
	unlock, e := acquireFilePathLock(filepath.Join(dir, "check-"+a.ID+".lock"), 3*time.Second)
	if e != nil {
		return nil, himindjsonrpc.InternalError(e.Error())
	}
	defer unlock()
	for _, j := range projectJobs(root, in.ProjectID) {
		if j.Adapter == "artifact-inspection" && j.ArtifactID == a.ID && inspectionLive(j) {
			var prior inspectionSpec
			if idPattern.MatchString(j.ID) && readJSON(filepath.Join(dir, j.ID+".worker.json"), &prior) == nil && prior.Mode == inspectionMode(in.Inspection) && prior.Digest == a.SHA256 && prior.Times == in.Times {
				return map[string]any{"state": "running", "job": j, "reused": true}, nil
			}
		}
	}
	id := newID("check")
	spec := inspectionSpec{"artifact-inspection", root, id, in.ProjectID, a.ID, a.SHA256, inspectionMode(in.Inspection), in.Times}
	file := filepath.Join(dir, id+".worker.json")
	path := filepath.Join(dir, id+".json")
	j := job{ID: id, ProjectID: in.ProjectID, Stage: "render", Adapter: spec.Kind, ArtifactID: a.ID, Status: "queued", CreatedAt: now(), UpdatedAt: now(), Message: "等待原件复检"}
	binary, e := os.Executable()
	if e == nil {
		e = writeProjectSpaceJSON(file, spec)
	}
	if e == nil {
		e = writeTimelineRenderJob(path, j)
	}
	if e != nil {
		return nil, himindjsonrpc.InternalError(e.Error())
	}
	cmd := exec.Command(binary, "--render-job", file)
	cmd.Dir = root
	configureTimelineWorker(cmd)
	for _, k := range []string{"SystemRoot", "WINDIR", "TEMP", "TMP", "PATH", "LOCALAPPDATA", "APPDATA", "USERPROFILE", "PROCESSOR_ARCHITECTURE"} {
		if v, ok := os.LookupEnv(k); ok {
			cmd.Env = append(cmd.Env, k+"="+v)
		}
	}
	if e = cmd.Start(); e != nil {
		j.Status = "failed"
		j.Message = e.Error()
		_ = writeTimelineRenderJob(path, j)
		return nil, himindjsonrpc.InternalError(e.Error())
	}
	_ = cmd.Process.Release()
	return map[string]any{"job": j, "state": j.Status}, nil
}
func runInspection(file string) error {
	var s inspectionSpec
	if e := readJSON(file, &s); e != nil {
		return e
	}
	if !idPattern.MatchString(s.ID) || filepath.Clean(file) != filepath.Join(s.Root, metadataDir, jobDir, s.ID+".worker.json") {
		return fmt.Errorf("复检任务路径无效")
	}
	path := filepath.Join(s.Root, metadataDir, jobDir, s.ID+".json")
	var j job
	if e := readJSON(path, &j); e != nil {
		return e
	}
	if j.Adapter != s.Kind || j.ID != s.ID || j.ProjectID != s.Project || j.ArtifactID != s.Artifact || j.Status != "queued" {
		return fmt.Errorf("复检任务已变更")
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	j.WorkerPID = os.Getpid()
	j.Status = "quality"
	var mu sync.Mutex
	update := func(msg string, percent int) {
		mu.Lock()
		defer mu.Unlock()
		if msg != "" {
			j.Message = msg
			j.Progress = percent
		}
		j.UpdatedAt = now()
		_ = writeTimelineRenderJob(path, j)
	}
	update("读取原件 · "+s.Mode, 5)
	done := make(chan struct{})
	go func() {
		defer close(done)
		tick := time.NewTicker(time.Second)
		defer tick.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
				if fileExists(path + ".cancel") {
					cancel()
					return
				}
				update("", 0)
			}
		}
	}()
	in := requestInput{WorkspaceRoot: s.Root, ProjectID: s.Project, ArtifactID: s.Artifact, SHA256: s.Digest, Times: s.Times, Inspection: s.Mode, renderControl: &timelineRenderControl{ctx: ctx, report: update}}
	result, rpcErr := qualityArtifactRecord(in)
	cancelled := ctx.Err() != nil
	cancel()
	<-done
	j.UpdatedAt = now()
	j.Progress = 100
	if rpcErr != nil {
		j.Status = "failed"
		j.Message = rpcErr.Message
		j.QualityStatus = "error"
		if cancelled {
			j.Status = "cancelled"
			j.Message = "已取消，保留原件"
		}
	} else {
		report := result.(map[string]any)["quality"].(visualReport)
		applyVisualQuality(&j, report)
		j.Status = "completed"
		j.Message = "检查结束"
		if s.Mode == "direct" {
			j.QualityStatus = "preflight"
			j.Message = "文件预检完成，未作完整质检"
		}
		if s.Mode == "standard" && report.OK {
			j.QualityStatus = "sampled"
			j.Message = "抽样完成，保留原有质检结论"
		}
	}
	return writeTimelineRenderJob(path, j)
}
