package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"himind-plugin/media-workbench/internal/himindjsonrpc"
)

// Recognition runs on rendered program-time audio. Provider timestamps are
// offset once into the sequence, never multiplied by source speed a second time.
type timelineTranscriptionInput struct {
	Scope          string                       `json:"scope,omitempty"`
	TrackID        string                       `json:"track_id,omitempty"`
	ClipID         string                       `json:"clip_id,omitempty"`
	StartFrame     int                          `json:"start_frame,omitempty"`
	EndFrame       int                          `json:"end_frame,omitempty"`
	Source         *timelineTranscriptionSource `json:"source,omitempty"`
	ProviderResult map[string]any               `json:"provider_result,omitempty"`
}

type timelineTranscriptionSource struct {
	Schema           string `json:"schema"`
	TimelineSHA256   string `json:"timeline_sha256"`
	TimelineRevision int    `json:"timeline_revision"`
	StartFrame       int    `json:"start_frame"`
	DurationFrames   int    `json:"duration_frames"`
	SampleRate       int    `json:"sample_rate"`
	Path             string `json:"path"`
	SHA256           string `json:"sha256"`
}

func transcriptionTimelineHash(doc timelineDoc) string {
	data, _ := json.Marshal(doc)
	digest := sha256.Sum256(data)
	return hex.EncodeToString(digest[:])
}

func transcriptionAudioSelection(doc timelineDoc, input timelineTranscriptionInput) (timelineDoc, int, int, error) {
	if blockers := validateTimeline(doc); len(blockers) > 0 {
		return doc, 0, 0, fmt.Errorf("时间轴无效：%s", strings.Join(blockers, "; "))
	}
	if doc.Timebase.Num <= 0 || doc.Timebase.Den <= 0 || doc.DurationFrames <= 0 {
		return doc, 0, 0, fmt.Errorf("时间轴时基或时长无效")
	}
	if input.Scope != "clip" && input.Scope != "track" && input.Scope != "range" {
		return doc, 0, 0, fmt.Errorf("请选择音频片段、音频轨道或时间线范围")
	}
	start, end := input.StartFrame, input.EndFrame
	selected := timelineEditCopy(doc)
	selected.Tracks = nil
	for _, track := range doc.Tracks {
		if track.Kind != "audio" || !audioTrackAudible(doc, track) || (input.Scope != "range" && track.ID != input.TrackID) {
			continue
		}
		clips := make([]timelineClip, 0)
		for _, clip := range track.Clips {
			if input.Scope == "clip" && clip.ID != input.ClipID {
				continue
			}
			if input.Scope == "clip" {
				start, end = clip.StartFrame, clipEnd(clip)
				if end > doc.DurationFrames {
					end = doc.DurationFrames
				}
			}
			clips = append(clips, clip)
		}
		track.Clips = clips
		if len(clips) > 0 {
			selected.Tracks = append(selected.Tracks, track)
		}
	}
	if input.Scope == "track" {
		start, end = 0, doc.DurationFrames
	}
	if start < 0 || end <= start || end > doc.DurationFrames {
		return doc, 0, 0, fmt.Errorf("识别范围必须位于时间轴内且至少一帧")
	}
	if float64(end-start)*float64(doc.Timebase.Den)/float64(doc.Timebase.Num) > 600 {
		return doc, 0, 0, fmt.Errorf("每次最多识别10分钟，请缩小范围")
	}
	count := 0
	for i := range selected.Tracks {
		clips := make([]timelineClip, 0)
		for _, clip := range selected.Tracks[i].Clips {
			if clip.StartFrame < end && clipEnd(clip) > start {
				clips = append(clips, clip)
				count++
			}
		}
		selected.Tracks[i].Clips = clips
	}
	if count == 0 {
		return doc, 0, 0, fmt.Errorf("所选范围没有可听音频，请检查片段、静音与独奏")
	}
	return selected, start, end, nil
}

func timelineTranscriptionPrepareCapability(in requestInput) (any, *himindjsonrpc.Error) {
	if in.Transcription == nil {
		return nil, himindjsonrpc.InvalidParams("缺少识别范围")
	}
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	doc, start, end, err := transcriptionAudioSelection(in.Timeline, *in.Transcription)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	for _, track := range doc.Tracks {
		for _, clip := range track.Clips {
			path, pathErr := workspaceFile(root, in.MediaPaths[clip.MediaID])
			if strings.TrimSpace(in.MediaPaths[clip.MediaID]) == "" || pathErr != nil {
				return nil, himindjsonrpc.InvalidParams("缺少可读取音频：" + clip.MediaID)
			}
			info, statErr := os.Stat(path)
			if statErr != nil || !info.Mode().IsRegular() {
				return nil, himindjsonrpc.InvalidParams("音频文件不可用：" + clip.MediaID)
			}
		}
	}
	ffmpeg, err := toolPath("ffmpeg")
	if err != nil {
		return nil, himindjsonrpc.InternalError("缺少ffmpeg")
	}
	directory := filepath.Join(root, metadataDir, "timeline", "transcription")
	if err := os.MkdirAll(directory, 0755); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	file, err := os.CreateTemp(directory, "source-*.wav")
	if err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	path := file.Name()
	_ = file.Close()
	completed := false
	defer func() {
		if !completed {
			_ = os.Remove(path)
		}
	}()
	args := []string{"-hide_banner", "-loglevel", "error"}
	filters, labels, _ := buildAudioFilters(root, in, doc, doc.Timebase.Num, doc.Timebase.Den, 0, &args)
	secondsPerFrame := float64(doc.Timebase.Den) / float64(doc.Timebase.Num)
	duration := float64(end-start) * secondsPerFrame
	// A zero-based silent bed anchors amix: otherwise FFmpeg can discard the
	// leading delay of its first input and shift recognition back to frame zero.
	filters = append(filters, fmt.Sprintf("anullsrc=r=16000:cl=mono:d=%.9f[asrbed]", float64(end)*secondsPerFrame))
	filters = append(filters, "[asrbed]"+strings.Join(labels, "")+fmt.Sprintf("amix=inputs=%d:duration=longest:normalize=0,atrim=start=%.9f:end=%.9f,asetpts=PTS-STARTPTS,aresample=16000,apad=whole_dur=%.9f,atrim=duration=%.9f[asr]", len(labels)+1, float64(start)*secondsPerFrame, float64(end)*secondsPerFrame, duration, duration))
	args = append(args, "-filter_complex", strings.Join(filters, ";"), "-map", "[asr]", "-ac", "1", "-ar", "16000", "-c:a", "pcm_s16le", "-y", path)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	output, err := exec.CommandContext(ctx, ffmpeg, args...).CombinedOutput()
	if err != nil {
		return nil, himindjsonrpc.InternalError("识别音频准备失败：" + conciseProcessText(output))
	}
	digest, err := fileSHA256(path)
	if err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	relative, _ := filepath.Rel(root, path)
	source := timelineTranscriptionSource{Schema: "himind.timeline.transcription-source.v1", TimelineSHA256: transcriptionTimelineHash(in.Timeline), TimelineRevision: in.Timeline.Revision, StartFrame: start, DurationFrames: end - start, SampleRate: 16000, Path: filepath.ToSlash(relative), SHA256: digest}
	completed = true
	return map[string]any{"state": "ready", "source": source, "file": path, "duration_seconds": duration, "provider_called": false, "timeline_modified": false}, nil
}

func transcriptionCues(doc timelineDoc, source timelineTranscriptionSource, result map[string]any) (map[string]any, error) {
	if doc.Timebase.Num <= 0 || doc.Timebase.Den <= 0 || source.Schema != "himind.timeline.transcription-source.v1" || source.StartFrame < 0 || source.DurationFrames < 1 || source.StartFrame+source.DurationFrames > doc.DurationFrames {
		return nil, fmt.Errorf("识别音频范围或时基无效")
	}
	if source.TimelineSHA256 != transcriptionTimelineHash(doc) || source.TimelineRevision != doc.Revision {
		return nil, fmt.Errorf("时间轴已改变，请重新准备识别音频")
	}
	if result == nil {
		return nil, fmt.Errorf("缺少实际识别结果")
	}
	if state, _ := result["state"].(string); state != "" && state != "ready" {
		return nil, fmt.Errorf("识别尚未成功，请先处理服务错误")
	}
	encoded, err := json.Marshal(result)
	if err != nil || len(encoded) > 2*1024*1024 {
		return nil, fmt.Errorf("识别结果无效或超过2MB")
	}
	segments, _ := result["segments"].([]any)
	timingSource := "segments"
	if len(segments) == 0 {
		segments, _ = result["speaker_turns"].([]any)
		timingSource = "speaker_turns"
	}
	if len(segments) > 2000 {
		return nil, fmt.Errorf("每次最多2000条字幕，请缩小识别范围")
	}
	text, _ := result["text"].(string)
	if len(segments) == 0 {
		state := "empty"
		if strings.TrimSpace(text) != "" {
			state = "untimed"
		}
		return map[string]any{"state": state, "text": text, "cues": []subtitleCue{}, "can_apply": false, "reason": "no_valid_timestamps", "timeline_modified": false}, nil
	}
	fps := float64(doc.Timebase.Num) / float64(doc.Timebase.Den)
	duration := float64(source.DurationFrames) / fps
	cues := make([]subtitleCue, 0, len(segments))
	skipped, clipped := 0, 0
	for index, raw := range segments {
		segment, ok := raw.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("第%d条时间码无效", index+1)
		}
		start, startOK := segment["start"].(float64)
		end, endOK := segment["end"].(float64)
		content, textOK := segment["text"].(string)
		if !startOK || !endOK || !textOK || math.IsNaN(start) || math.IsNaN(end) || math.IsInf(start, 0) || math.IsInf(end, 0) || start < 0 || end <= start || strings.TrimSpace(content) == "" || len(content) > 10000 {
			return nil, fmt.Errorf("第%d条缺少有效时间码或文字，未生成字幕", index+1)
		}
		if start >= duration {
			skipped++
			continue
		}
		if end > duration {
			end = duration
			clipped++
		}
		first := source.StartFrame + int(math.Round(start*fps))
		last := source.StartFrame + int(math.Round(end*fps))
		if last <= first {
			skipped++
			continue
		}
		cues = append(cues, subtitleCue{Start: float64(first) / fps, End: float64(last) / fps, Text: strings.TrimSpace(content)})
	}
	sort.SliceStable(cues, func(i, j int) bool { return cues[i].Start < cues[j].Start })
	state := "preview"
	if len(cues) == 0 {
		state = "empty"
	}
	return map[string]any{"state": state, "cues": cues, "can_apply": len(cues) > 0, "timing_source": "provider_" + timingSource, "clipped_count": clipped, "skipped_count": skipped, "base_revision": doc.Revision, "timeline_modified": false}, nil
}

func timelineTranscriptionPreviewCapability(in requestInput) (any, *himindjsonrpc.Error) {
	if in.Transcription == nil || in.Transcription.Source == nil {
		return nil, himindjsonrpc.InvalidParams("缺少识别音频来源")
	}
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	source := *in.Transcription.Source
	path, err := workspaceFile(root, source.Path)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams("识别音频路径无效")
	}
	digest, err := fileSHA256(path)
	if err != nil || digest != source.SHA256 {
		return nil, himindjsonrpc.InvalidParams("识别音频已改变或不可用，请重新准备")
	}
	preview, err := transcriptionCues(in.Timeline, source, in.Transcription.ProviderResult)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	return preview, nil
}
