package main

import (
	"context"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

func codePreflight(root, src string, p project, in requestInput, hash string) []map[string]any {
	doc, _ := loadCreativeCopilotTimeline(root, &p)
	issues := checkDecisions(root, p, doc, hash)
	var pack codeStylePack
	if err := readJSON(filepath.Join(src, "style-pack.json"), &pack); err != nil {
		return append(issues, issue("STYLE_PACK_INVALID", "source", err.Error(), "检查工程包声明"))
	}
	declared := map[string]float64{"请求": in.DurationSeconds, "风格包": pack.DurationSeconds}
	// Only explicit constant contracts are inspected; never evaluate scripts.
	entry, e := workspaceFile(src, p.Entry)
	if e == nil {
		raw := readTextExcerpt(entry, 8192)
		for _, re := range []string{`Storyboard requires ([0-9.]+) seconds`, `(?m)^\s*(?:export\s+)?const\s+DURATION_SECONDS\s*=\s*([0-9.]+)\s*(?:;|$)`} {
			if m := regexp.MustCompile(re).FindStringSubmatch(raw); len(m) > 1 {
				declared["脚本"], _ = strconv.ParseFloat(m[1], 64)
				break
			}
		}
	}
	for name, t := range declared {
		if p.DurationSeconds > 0 && t > 0 && math.Abs(t-p.DurationSeconds) > .001 {
			issues = append(issues, issue("CODE_DURATION_MISMATCH", "duration", fmt.Sprintf("登记时长 %g 秒，%s声明 %g 秒", p.DurationSeconds, name, t), "同步项目时长后再渲染"))
		}
	}
	return issues
}
func cuePath(root, path string) (string, error) {
	f, e := resolveArtifactFile(root, path)
	if e != nil {
		return "", e
	}
	switch strings.ToLower(filepath.Ext(f)) {
	case ".mp3", ".wav", ".aac", ".m4a", ".flac", ".ogg", ".opus":
		return f, nil
	}
	return "", fmt.Errorf("播报请使用工作区内音频文件")
}
func revisionCommand(ctx context.Context, args ...string) error {
	cmd := exec.CommandContext(ctx, "ffmpeg", append([]string{"-v", "error", "-hide_banner", "-nostdin", "-n"}, args...)...)
	data, e := cmd.CombinedOutput()
	if e != nil {
		return fmt.Errorf("生成修订版失败 %s", conciseProcessOutput(data, e))
	}
	return nil
}
func mixSpeech(ctx context.Context, root string, a artifact, p visualMediaProbe, cues []speechCue, out string) error {
	if len(cues) == 0 || len(cues) > 100 {
		return fmt.Errorf("请选择 1–100 段播报")
	}
	args := []string{"-i", a.Path}
	tracks := []string{}
	inputs := ""
	bed := ""
	if p.HasAudio {
		bed = "[0:a:0]anull"
	}
	for i, v := range cues {
		f, e := cuePath(root, v.File)
		if e != nil {
			return fmt.Errorf("请为 %s 选择确认音频", v.ID)
		}
		audio, e := probeVideoHeader(f)
		if e != nil || !audio.HasAudio || audio.Duration <= 0 {
			return fmt.Errorf("无法读取播报 %s", v.ID)
		}
		at := v.At + v.Pause
		end := at + audio.Duration
		if at < 0 || end > p.Duration+.01 {
			return fmt.Errorf("播报 %s 超出成片时长", v.ID)
		}
		args = append(args, "-i", f)
		if bed != "" && v.Duck < 0 {
			bed += fmt.Sprintf(",volume='pow(10,(%.2f/20)*max(0,min(1,min((t-%.3f)/0.15,(%.3f-t)/0.35))))':eval=frame", v.Duck, at-.15, end+.35)
		}
		tracks = append(tracks, fmt.Sprintf("[%d:a:0]volume=%.2fdB,adelay=%d:all=1[v%d]", i+1, v.Gain, int(math.Round(at*1000)), i))
		inputs += fmt.Sprintf("[v%d]", i)
	}
	count := len(cues)
	if bed != "" {
		tracks = append(tracks, bed+"[bed]")
		inputs = "[bed]" + inputs
		count++
	}
	tracks = append(tracks, fmt.Sprintf("%samix=inputs=%d:normalize=0:duration=longest,alimiter=limit=0.87:level=false:latency=true,apad[a]", inputs, count))
	args = append(args, "-filter_complex", strings.Join(tracks, ";"), "-map", "0:v:0", "-map", "[a]", "-c:v", "copy", "-c:a", "aac", "-b:a", "192k", "-t", fmt.Sprint(p.Duration), "-movflags", "+faststart", out)
	return revisionCommand(ctx, args...)
}

// Cache independently encoded spans. A second edit to the same shot can copy
// the two unaffected spans and the entire original sound track.
func patchPicture(ctx context.Context, root string, a artifact, p visualMediaProbe, c studioChange, out string) error {
	other, _, e := findArtifactRecord(root, a.ProjectID, c.Replacement)
	if e != nil {
		if h, err := loadHandoff(root, a.ProjectID); err == nil {
			for _, p := range h.Confirmations {
				if p.Sample == c.Replacement && p.SampleHash != "" {
					shared, _, err := findArtifactRecord(root, "", p.Sample)
					if err == nil && shared.SHA256 == p.SampleHash {
						other, e = shared, nil
					}
				}
			}
		}
	}
	if e != nil || !strings.HasPrefix(other.Kind, "video/") || other.ID == a.ID || verifyArtifactDigest(other.Path, other.SHA256) != nil {
		return fmt.Errorf("请选用同项目的另一份已登记样片")
	}
	q, e := probeVideoHeader(other.Path)
	if e != nil || p.FPS <= 0 || p.Width <= 0 || p.Height <= 0 || q.FPS <= 0 || q.Width <= 0 || q.Height <= 0 {
		return fmt.Errorf("无法读取母版或替换片的画面规格")
	}
	available := q.Duration
	if q.Frames > 0 {
		available = float64(q.Frames) / q.FPS
	}
	first, last := int(math.Round(c.From*p.FPS)), int(math.Round(c.To*p.FPS))
	if first < 0 || last <= first || last > p.Frames || float64(last-first)/p.FPS > available+0.00001 || math.Abs(p.Duration*p.FPS-float64(p.Frames)) > 1.5 {
		return fmt.Errorf("请检查恒定帧率和替换区间，替换片须覆盖所选长度")
	}
	cache := filepath.Join(root, metadataDir, "cache", "revision")
	if e = os.MkdirAll(cache, 0755); e != nil {
		return e
	}
	if _, e = workspaceFile(root, cache); e != nil {
		return e
	}
	list, e := os.CreateTemp(cache, "concat-*.txt")
	if e != nil {
		return e
	}
	defer os.Remove(list.Name())
	defer list.Close()
	for _, part := range []struct {
		a        artifact
		start, n int
	}{{a, 0, first}, {other, 0, last - first}, {a, last, p.Frames - last}} {
		if part.n <= 0 {
			continue
		}
		key := snapshotDigest([]any{"h264-18-fit-v2", part.a.SHA256, part.start, part.n, p.FPS, p.Width, p.Height})
		file := filepath.Join(cache, key+".mp4")
		if meta, err := probeCachedPart(file); err != nil || meta.Frames != part.n {
			tmp := filepath.Join(cache, newID("piece")+".mp4")
			defer os.Remove(tmp)
			args := []string{"-ss", fmt.Sprintf("%.9f", float64(part.start)/p.FPS), "-i", part.a.Path, "-map", "0:v:0", "-an"}
			if part.a.ID == other.ID && (q.Width != p.Width || q.Height != p.Height || math.Abs(q.FPS-p.FPS) > .00001) {
				filter := fmt.Sprintf("fps=%.9f,scale=%d:%d:force_original_aspect_ratio=decrease:force_divisible_by=2,pad=%d:%d:(ow-iw)/2:(oh-ih)/2:black,setsar=1", p.FPS, p.Width, p.Height, p.Width, p.Height)
				args = append(args, "-vf", filter)
			}
			args = append(args, "-frames:v", fmt.Sprint(part.n), "-c:v", "libx264", "-preset", "veryfast", "-crf", "18", "-pix_fmt", "yuv420p", "-bf", "0", "-r", fmt.Sprint(p.FPS), tmp)
			e = revisionCommand(ctx, args...)
			if e != nil {
				return e
			}
			if check, err := probeVideoHeader(tmp); err != nil || check.Frames != part.n || check.Width != p.Width || check.Height != p.Height || math.Abs(check.FPS-p.FPS) > .001 {
				return fmt.Errorf("片段帧数或规格不符，请检查替换片长度")
			}
			if e = os.Rename(tmp, file); e != nil {
				return e
			}
			digest, err := fileSHA256Stream(file)
			if err != nil {
				return err
			}
			if e = writeProjectSpaceJSON(file+".json", digest); e != nil {
				return e
			}
		}
		if _, e = fmt.Fprintf(list, "file '%s.mp4'\n", key); e != nil {
			return e
		}
	}
	if e = list.Close(); e != nil {
		return e
	}
	return revisionCommand(ctx, "-f", "concat", "-safe", "1", "-i", list.Name(), "-i", a.Path, "-map", "0:v:0", "-map", "1:a?", "-c", "copy", "-movflags", "+faststart", out)
}
func probeCachedPart(path string) (visualMediaProbe, error) {
	var digest string
	if e := readJSON(path+".json", &digest); e != nil {
		return visualMediaProbe{}, e
	}
	if e := verifyArtifactDigest(path, digest); e != nil {
		return visualMediaProbe{}, e
	}
	return probeVideoHeader(path)
}
func renderRevision(root string, item project, c studioChange, h handoffRecord) (artifact, error) {
	a, _, e := findArtifactRecord(root, item.ID, c.Base)
	if e != nil || !strings.HasPrefix(a.Kind, "video/") || !a.Ready || verifyArtifactDigest(a.Path, a.SHA256) != nil {
		return artifact{}, fmt.Errorf("原片不可用或摘要已变化")
	}
	p, e := probeVideoHeader(a.Path)
	if e != nil {
		return artifact{}, e
	}
	id := newID("revision")
	out := filepath.Join(root, metadataDir, artifactDir, id+".mp4")
	ctx, cancel := context.WithTimeout(context.Background(), 255*time.Second)
	defer cancel()
	if c.Action == "mix" {
		e = mixSpeech(ctx, root, a, p, h.Cues, out)
	} else {
		e = patchPicture(ctx, root, a, p, c, out)
	}
	if e != nil {
		_ = os.Remove(out)
		return artifact{}, e
	}
	q, e := probeVideoHeader(out)
	if e != nil || q.Frames != p.Frames || math.Abs(q.FPS-p.FPS) > .001 || q.Width != p.Width || q.Height != p.Height || math.Abs(q.Duration-p.Duration) > .1 || ((p.HasAudio || c.Action == "mix") && !q.HasAudio) {
		_ = os.Remove(out)
		return artifact{}, fmt.Errorf("修订版参数校验失败，原件保留")
	}
	r, e := describeArtifact(id, "video/mp4", out, item.ID, "revision-"+c.Action, true, nil)
	if e != nil {
		_ = os.Remove(out)
		return artifact{}, e
	}
	r.QualityStatus = "preflight"
	r.QualityReport = map[string]any{"base_sha256": a.SHA256, "continuity_version": h.Version, "revision_action": c.Action, "from": c.From, "to": c.To, "replacement": c.Replacement}
	// Registration is deferred until the project version has been rechecked.
	return r, nil
}
