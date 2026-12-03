package main

import (
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"himind-plugin/media-workbench/internal/himindjsonrpc"
)

type audioBusWindow struct {
	ClipID          string  `json:"clip_id"`
	StartSeconds    float64 `json:"start_seconds"`
	DurationSeconds float64 `json:"duration_seconds"`
	VoiceLUFS       float64 `json:"voice_lufs"`
	SFXLUFS         float64 `json:"sfx_lufs"`
	MusicLUFS       float64 `json:"music_lufs"`
	VoiceDominant   bool    `json:"voice_dominant"`
}

func timelineAudioBusInspectCapability(in requestInput) (result any, rpcErr *himindjsonrpc.Error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			result = nil
			rpcErr = himindjsonrpc.InternalError(fmt.Sprintf("audio bus inspect panic: %v", recovered))
		}
	}()
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	doc := in.Timeline
	if blockers := validateTimeline(doc); len(blockers) > 0 {
		return map[string]any{"state": "blocked", "ok": false, "blockers": blockers}, nil
	}
	num, den := doc.Timebase.Num, doc.Timebase.Den
	if num <= 0 {
		num = 30
	}
	if den <= 0 {
		den = 1
	}
	duration := timelineDurationSeconds(doc, num, den)
	qaDir := filepath.Join(root, metadataDir, "qa", newID("audio-bus"))
	if err := os.MkdirAll(qaDir, 0755); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	ffmpeg, err := toolPath("ffmpeg")
	if err != nil {
		return nil, himindjsonrpc.InternalError("ffmpeg not found")
	}
	appendAudioBusTrace(root, "start")
	roles := []string{"voice", "sfx", "music"}
	stems := map[string]string{}
	measurements := make([]map[string]any, 0, len(roles))
	for _, role := range roles {
		filters := make([]string, 0)
		labels := make([]string, 0)
		args := []string{"-hide_banner", "-loglevel", "error", "-y"}
		inputIndex := 0
		for _, track := range doc.Tracks {
			if track.Kind != "audio" || audioBusRole(track.Role) != role || !audioTrackAudible(doc, track) {
				continue
			}
			clips := append([]timelineClip(nil), track.Clips...)
			sort.SliceStable(clips, func(i, j int) bool { return clips[i].StartFrame < clips[j].StartFrame })
			for _, clip := range clips {
				mediaPath := strings.TrimSpace(in.MediaPaths[clip.MediaID])
				if mediaPath == "" {
					return nil, himindjsonrpc.InvalidParams("音频检查缺少素材路径：" + clip.MediaID)
				}
				resolved, pathErr := workspaceFile(root, mediaPath)
				if pathErr != nil {
					return nil, himindjsonrpc.InvalidParams("音频检查素材路径无效：" + clip.MediaID)
				}
				start := float64(clip.SourceInFrame) * float64(den) / float64(num)
				sourceFrames := clip.SourceOutFrame - clip.SourceInFrame
				if sourceFrames <= 0 {
					sourceFrames = clip.DurationFrames
				}
				seconds := float64(sourceFrames) * float64(den) / float64(num)
				args = append(args, "-ss", fmt.Sprintf("%.6f", start), "-t", fmt.Sprintf("%.6f", seconds), "-i", resolved)
				label := fmt.Sprintf("[a%d]", inputIndex)
				filters = append(filters, buildAudioClipFilter(inputIndex, track, clip, num, den, label))
				labels = append(labels, label)
				inputIndex++
			}
		}
		if len(labels) == 0 {
			continue
		}
		stem := filepath.Join(qaDir, "audio-bus-"+role+".wav")
		filter := strings.Join(filters, ";") + ";" + strings.Join(labels, "") + fmt.Sprintf("amix=inputs=%d:duration=longest:normalize=0,apad,atrim=duration=%.6f[out]", len(labels), duration)
		args = append(args, "-filter_complex", filter, "-map", "[out]", "-t", fmt.Sprintf("%.6f", duration), "-c:a", "pcm_s16le", stem)
		appendAudioBusTrace(root, "render "+role+" inputs="+fmt.Sprint(len(labels)))
		if output, runErr := exec.Command(ffmpeg, args...).CombinedOutput(); runErr != nil {
			return nil, himindjsonrpc.InternalError(fmt.Sprintf("render %s bus: %v %s", role, runErr, strings.TrimSpace(string(output))))
		}
		appendAudioBusTrace(root, "analyze "+role)
		qa, qaErr := analyzeAudio(stem, duration)
		if qaErr != nil {
			return nil, himindjsonrpc.InternalError(qaErr.Error())
		}
		rel, _ := filepath.Rel(root, stem)
		stems[role] = filepath.ToSlash(rel)
		measurements = append(measurements, map[string]any{"role": role, "path": filepath.ToSlash(rel), "clips": len(labels), "lufs": finiteAudioMetric(qa.IntegratedLUFS), "true_peak": finiteAudioMetric(qa.TruePeakDBTP), "max_volume": finiteAudioMetric(qa.MaxVolumeDB), "duration_seconds": qa.DurationSeconds})
	}
	windows := make([]audioBusWindow, 0)
	if stems["voice"] != "" {
		for _, track := range doc.Tracks {
			if track.Kind != "audio" || audioBusRole(track.Role) != "voice" || !audioTrackAudible(doc, track) {
				continue
			}
			for _, clip := range track.Clips {
				start := float64(clip.StartFrame) * float64(den) / float64(num)
				seconds := float64(clip.DurationFrames) * float64(den) / float64(num)
				seconds = math.Min(seconds, duration-start)
				if seconds <= 0 || start < 0 {
					continue
				}
				window := audioBusWindow{ClipID: clip.ID, StartSeconds: start, DurationSeconds: seconds}
				for _, measurement := range []struct {
					role  string
					value *float64
				}{{"voice", &window.VoiceLUFS}, {"sfx", &window.SFXLUFS}, {"music", &window.MusicLUFS}} {
					value, measureErr := measureAudioWindow(root, stems[measurement.role], start, seconds)
					if measureErr != nil {
						return nil, himindjsonrpc.InternalError(measureErr.Error())
					}
					*measurement.value = value
				}
				window.VoiceDominant = window.VoiceLUFS > -40 && window.VoiceLUFS >= window.SFXLUFS-1 && window.VoiceLUFS >= window.MusicLUFS-1
				windows = append(windows, window)
			}
		}
	}
	dominant := 0
	for _, window := range windows {
		if window.VoiceDominant {
			dominant++
		}
	}
	status := "needs_review"
	if len(windows) > 0 && dominant == len(windows) {
		status = "passed"
	}
	return map[string]any{"state": "ready", "duration_seconds": duration, "stems": stems, "measurements": measurements, "dialogue_windows": windows, "dialogue_window_count": len(windows), "dialogue_dominant_count": dominant, "dialogue_dominance": status}, nil
}

func audioBusRole(role string) string {
	switch role {
	case "narration":
		return "voice"
	case "bgm":
		return "music"
	default:
		return role
	}
}

func measureAudioWindow(root, relative string, start, duration float64) (float64, error) {
	if relative == "" {
		return -90, nil
	}
	path, err := workspaceFile(root, relative)
	if err != nil {
		return 0, err
	}
	ffmpeg, err := toolPath("ffmpeg")
	if err != nil {
		return 0, err
	}
	command := exec.Command(ffmpeg, "-hide_banner", "-nostats", "-ss", fmt.Sprintf("%.6f", start), "-t", fmt.Sprintf("%.6f", duration), "-i", path, "-af", "loudnorm=I=-16:TP=-1.5:LRA=11:print_format=json", "-f", "null", "-")
	output, runErr := command.CombinedOutput()
	if runErr != nil {
		return -90, fmt.Errorf("音频区间测量失败：%w", runErr)
	}
	values := parseLoudnormJSON(string(output))
	value, ok := values["input_i"]
	if !ok {
		return -90, fmt.Errorf("音频区间缺少响度测量结果")
	}
	return finiteAudioMetric(value), nil
}

func appendAudioBusTrace(root, line string) {
	dir := filepath.Join(root, metadataDir, "qa")
	_ = os.MkdirAll(dir, 0755)
	path := filepath.Join(dir, "audio-bus-trace.txt")
	file, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0644)
	if err != nil {
		return
	}
	defer file.Close()
	_, _ = file.WriteString(now() + " " + line + "\n")
}

func finiteAudioMetric(value float64) float64 {
	if math.IsNaN(value) || math.IsInf(value, 0) {
		return -90
	}
	return value
}
