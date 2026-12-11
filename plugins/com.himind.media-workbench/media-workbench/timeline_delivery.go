package main

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"himind-plugin/media-workbench/internal/himindjsonrpc"
)

type deliveryPreset struct {
	ID           string  `json:"id"`
	Name         string  `json:"name"`
	Description  string  `json:"description"`
	MaxLongSide  int     `json:"max_long_side,omitempty"`
	Width        int     `json:"width,omitempty"`
	Height       int     `json:"height,omitempty"`
	CRF          int     `json:"crf"`
	AudioBitrate string  `json:"audio_bitrate"`
	MaxRate      string  `json:"max_rate,omitempty"`
	Container    string  `json:"container"`
	LoudnessLUFS float64 `json:"loudness_lufs"`
}

type deliveryVideoSpec struct {
	Preset        string           `json:"preset"`
	Width         int              `json:"width"`
	Height        int              `json:"height"`
	Timebase      timelineTimebase `json:"timebase"`
	BurnSubtitles bool             `json:"burn_subtitles"`
}

func verifyRenderedVideo(root string, in requestInput) (*deliveryVideoSpec, error) {
	preset := deliveryPresetByID(in.DeliveryPreset)
	width, height := deliveryDimensions(preset, in.Timeline.Canvas)
	probe, err := probeMediaRef(root, "delivery-output", in.OutputPath)
	if err != nil {
		return nil, fmt.Errorf("无法读取生成的视频: %w", err)
	}
	if probe.Kind != "video" {
		return nil, fmt.Errorf("生成的文件没有视频轨")
	}
	if problem := deliveryOutputSizeProblem(preset, timelineCanvas{Width: probe.Width, Height: probe.Height}, timelineCanvas{Width: width, Height: height}); problem != "" {
		return nil, fmt.Errorf("%s", problem)
	}
	return &deliveryVideoSpec{Preset: preset.ID, Width: probe.Width, Height: probe.Height, Timebase: in.Timeline.Timebase, BurnSubtitles: in.BurnSubtitles}, nil
}

var deliveryPresets = []deliveryPreset{
	{ID: "master", Name: "母版", Description: "最高质量存档，不缩放画布", CRF: 16, AudioBitrate: "256k", Container: "mp4", LoudnessLUFS: -16},
	{ID: "web", Name: "Web 预览", Description: "长边 1280，快速分享", MaxLongSide: 1280, CRF: 21, AudioBitrate: "160k", Container: "mp4", LoudnessLUFS: -16},
	{ID: "douyin", Name: "抖音竖屏", Description: "1080×1920，H.264，高峰值码率", Width: 1080, Height: 1920, CRF: 20, AudioBitrate: "192k", MaxRate: "8M", Container: "mp4", LoudnessLUFS: -14},
	{ID: "bilibili", Name: "B 站", Description: "保留画幅，长边最高 1920", MaxLongSide: 1920, CRF: 19, AudioBitrate: "192k", Container: "mp4", LoudnessLUFS: -16},
	{ID: "youtube", Name: "YouTube", Description: "长边最高 1920，响度 -14 LUFS", MaxLongSide: 1920, CRF: 18, AudioBitrate: "192k", Container: "mp4", LoudnessLUFS: -14},
	{ID: "xigua", Name: "西瓜视频", Description: "长边最高 1920，稳健码率", MaxLongSide: 1920, CRF: 20, AudioBitrate: "192k", Container: "mp4", LoudnessLUFS: -15},
}

func deliveryPresetByID(id string) deliveryPreset {
	id = strings.ToLower(strings.TrimSpace(id))
	for _, preset := range deliveryPresets {
		if preset.ID == id {
			return preset
		}
	}
	return deliveryPresets[0]
}

func deliveryPresetCatalogCapability(width, height int) any {
	result := map[string]any{"schema": "himind.delivery-presets.v1", "presets": deliveryPresets, "total": len(deliveryPresets)}
	if width > 0 && height > 0 {
		outputs := map[string]timelineCanvas{}
		for _, preset := range deliveryPresets {
			w, h := deliveryDimensions(preset, timelineCanvas{Width: width, Height: height})
			outputs[preset.ID] = timelineCanvas{Width: w, Height: h}
		}
		result["outputs"] = outputs
	}
	return result
}

func deliveryDimensions(preset deliveryPreset, canvas timelineCanvas) (int, int) {
	width, height := canvas.Width, canvas.Height
	if width <= 0 || height <= 0 {
		width, height = 1080, 1920
	}
	if preset.Width > 0 && preset.Height > 0 {
		return preset.Width, preset.Height
	}
	if preset.MaxLongSide <= 0 || (width <= preset.MaxLongSide && height <= preset.MaxLongSide) {
		return evenDimension(width), evenDimension(height)
	}
	if width >= height {
		newWidth := preset.MaxLongSide
		newHeight := int(float64(height) * float64(newWidth) / float64(width))
		return evenDimension(newWidth), evenDimension(newHeight)
	}
	newHeight := preset.MaxLongSide
	newWidth := int(float64(width) * float64(newHeight) / float64(height))
	return evenDimension(newWidth), evenDimension(newHeight)
}

func evenDimension(value int) int {
	if value < 2 {
		return 2
	}
	if value%2 != 0 {
		return value - 1
	}
	return value
}

func deliveryOutputSizeProblem(preset deliveryPreset, actual, expected timelineCanvas) string {
	if preset.Width > 0 && preset.Height > 0 {
		expected = timelineCanvas{Width: preset.Width, Height: preset.Height}
	}
	if actual.Width <= 0 || actual.Height <= 0 {
		return "无法读取视频的实际分辨率"
	}
	if expected.Width > 0 && expected.Height > 0 {
		if actual != expected {
			return fmt.Sprintf("视频为 %d×%d，目标为 %d×%d", actual.Width, actual.Height, expected.Width, expected.Height)
		}
	}
	if preset.MaxLongSide > 0 && max(actual.Width, actual.Height) > preset.MaxLongSide {
		return fmt.Sprintf("视频为 %d×%d，目标长边不超过 %d", actual.Width, actual.Height, preset.MaxLongSide)
	}
	return ""
}

func timelineQAEvaluation(root string, in requestInput) map[string]any {
	doc := in.Timeline
	blockers := append([]string(nil), validateTimeline(doc)...)
	warnings := make([]string, 0)
	checks := make([]map[string]any, 0)
	checks = append(checks, map[string]any{"id": "structure", "status": qaStatusFor(len(blockers)), "blockers": len(blockers)})
	videoTracks := 0
	videoClips := 0
	audioTracks := 0
	subtitleCues := 0
	missingMedia := make([]string, 0)
	for _, track := range doc.Tracks {
		switch track.Kind {
		case "video":
			videoTracks++
			videoClips += len(track.Clips)
		case "audio":
			audioTracks++
		case "subtitle":
			subtitleCues += len(track.Clips)
		}
		for _, clip := range track.Clips {
			if track.Kind == "subtitle" || clip.MediaID == "" {
				continue
			}
			path := strings.TrimSpace(in.MediaPaths[clip.MediaID])
			if path == "" {
				missingMedia = append(missingMedia, clip.MediaID)
				continue
			}
			if _, err := workspaceFile(root, path); err != nil {
				missingMedia = append(missingMedia, clip.MediaID)
			}
		}
	}
	if videoTracks == 0 || videoClips == 0 {
		blockers = append(blockers, "VIDEO_TRACK_EMPTY")
	}
	if len(missingMedia) > 0 {
		sort.Strings(missingMedia)
		missingMedia = uniqueStrings(missingMedia)
		blockers = append(blockers, "MEDIA_PATH_MISSING: "+strings.Join(missingMedia, ","))
	}
	checks = append(checks, map[string]any{"id": "media", "status": qaStatusFor(len(missingMedia)), "missing": missingMedia})
	rightsWarnings := timelineSourceRightsWarnings(doc)
	warnings = append(warnings, rightsWarnings...)
	rightsStatus := "passed"
	if len(rightsWarnings) > 0 {
		rightsStatus = "warning"
	}
	checks = append(checks, map[string]any{"id": "source_rights", "status": rightsStatus, "warnings": rightsWarnings})
	syncWarnings := timelineSyncWarnings(doc)
	warnings = append(warnings, syncWarnings...)
	checks = append(checks, map[string]any{"id": "sync", "status": qaStatusFor(len(syncWarnings)), "warnings": syncWarnings})
	subtitleTiming, subtitleSafe, subtitleDetails := evaluateSubtitleTracks(doc)
	blockers = append(blockers, subtitleTiming...)
	warnings = append(warnings, subtitleSafe...)
	checks = append(checks, map[string]any{"id": "subtitles", "status": qaStatusFor(len(subtitleTiming)), "cues": subtitleCues})
	checks = append(checks, map[string]any{"id": "subtitle_timing", "status": qaStatusFor(len(subtitleTiming)), "cues": subtitleCues})
	checks = append(checks, subtitleDetails...)
	mediaSpecs, specBlockers, specWarnings := timelineMediaSpecEvaluation(root, in)
	blockers = append(blockers, specBlockers...)
	warnings = append(warnings, specWarnings...)
	checks = append(checks, mediaSpecs)
	blockers = uniqueStrings(blockers)
	warnings = uniqueStrings(warnings)
	passed := len(blockers) == 0
	qualityState := "passed"
	if !passed {
		qualityState = "blocked"
	} else if len(warnings) > 0 {
		qualityState = "attention"
	}
	return map[string]any{
		"passed": passed, "blockers": blockers, "warnings": warnings,
		"quality_state": qualityState,
		"checks":        checks, "video_tracks": videoTracks, "video_clips": videoClips,
		"audio_tracks": audioTracks, "subtitle_cues": subtitleCues,
	}
}

// timelineMediaSpecEvaluation compares the delivery canvas with actual local
// media. Scaling remains supported, but not at the cost of a silent quality pass.
func timelineMediaSpecEvaluation(root string, in requestInput) (map[string]any, []string, []string) {
	doc := in.Timeline
	preset := deliveryPresetByID(in.DeliveryPreset)
	targetWidth, targetHeight := deliveryDimensions(preset, doc.Canvas)
	targetFPS := float64(doc.Timebase.Num) / math.Max(1, float64(doc.Timebase.Den))
	if targetFPS <= 0 {
		targetFPS = 30
	}
	blockers := make([]string, 0)
	warnings := make([]string, 0)
	items := make([]map[string]any, 0)
	type mediaProbe struct {
		ref    timelineMediaRef
		stream ffprobeStream
		err    error
	}
	probes := map[string]mediaProbe{}
	primary := primaryVideoTrack(doc)
	for _, track := range doc.Tracks {
		if (track.Kind == "video" && track.Muted) || (track.Kind == "audio" && !audioTrackAudible(doc, track)) {
			continue
		}
		for _, clip := range track.Clips {
			mediaID := strings.TrimSpace(clip.MediaID)
			if mediaID == "" || track.Kind == "subtitle" {
				continue
			}
			path := strings.TrimSpace(in.MediaPaths[mediaID])
			if path == "" {
				continue
			}
			source, exists := probes[mediaID]
			if !exists {
				_, metadata, err := probeMediaFile(root, path)
				source = mediaProbe{ref: timelineMediaRefFromProbe(mediaID, path, metadata), stream: metadata.videoStream(), err: err}
				probes[mediaID] = source
			}
			if source.err != nil {
				warnings = append(warnings, "MEDIA_SPEC_PROBE_FAILED: "+mediaID)
				items = append(items, map[string]any{
					"media_id": mediaID, "clip_id": clip.ID, "path": path, "status": "warning",
					"codes": []string{"MEDIA_SPEC_PROBE_FAILED"}, "messages": []string{"无法读取素材规格"},
					"error": source.err.Error(),
				})
				continue
			}
			codes := make([]string, 0)
			messages := make([]string, 0)
			failed := false
			probe := source.ref
			width, height, rotation := source.stream.displayGeometry()
			scale := 0.0
			if track.Kind == "video" && (probe.Kind == "video" || probe.Kind == "image") {
				isPrimary := primary != nil && track.ID == primary.ID
				scale = timelinePictureScale(clip, isPrimary, width, height, targetWidth, targetHeight)
				if scale > 1.001 {
					codes = append(codes, "MEDIA_BELOW_TARGET_RESOLUTION")
					messages = append(messages, fmt.Sprintf("原片 %d×%d 在该片段中放大约 %.2f 倍，清晰度受原片限制", width, height, scale))
					warnings = append(warnings, "MEDIA_BELOW_TARGET_RESOLUTION: "+mediaID)
				}
				if probe.Kind == "video" {
					sourceFPS := parseRate(probe.FPS)
					if sourceFPS > 0 && math.Abs(sourceFPS-targetFPS) > 0.01 {
						codes = append(codes, "MEDIA_FPS_MISMATCH")
						messages = append(messages, fmt.Sprintf("源画面 %.3f fps，导出时间基 %.3f fps，将补帧或重采样", sourceFPS, targetFPS))
						warnings = append(warnings, fmt.Sprintf("MEDIA_FPS_MISMATCH: %s (%.3f != %.3f)", mediaID, sourceFPS, targetFPS))
					}
				}
				if isPrimary && width > 0 && height > 0 {
					sourceAspect := float64(width) / float64(height)
					targetAspect := float64(targetWidth) / float64(targetHeight)
					if math.Abs(sourceAspect-targetAspect)/targetAspect > 0.01 {
						codes = append(codes, "MEDIA_ASPECT_RATIO_MISMATCH")
						if clip.Transform != nil && clip.Transform.Fit == "contain" {
							messages = append(messages, "原片与导出画幅不同，完整入画会在边缘补黑")
						} else {
							messages = append(messages, "原片与导出画幅不同，填充画面会裁切边缘")
						}
						warnings = append(warnings, "MEDIA_ASPECT_RATIO_MISMATCH: "+mediaID)
					}
				}
			}
			actualDuration := probe.VideoDurationSeconds
			if track.Kind == "audio" || probe.Kind == "audio" {
				actualDuration = probe.AudioDurationSeconds
			}
			sourceFrames := clip.SourceOutFrame - clip.SourceInFrame
			if sourceFrames <= 0 {
				sourceFrames = clip.DurationFrames
			}
			requestedSeconds := float64(clip.SourceInFrame+sourceFrames) * float64(doc.Timebase.Den) / math.Max(1, float64(doc.Timebase.Num))
			// Still images are held for the clip duration. A probe's synthetic
			// single-frame duration is not a limit on their timeline usage.
			if probe.Kind != "image" && actualDuration > 0 && requestedSeconds > actualDuration+0.05 {
				codes = append(codes, "MEDIA_SOURCE_RANGE_EXCEEDS_DURATION")
				messages = append(messages, fmt.Sprintf("片段读取到 %.3fs，素材仅 %.3fs", requestedSeconds, actualDuration))
				blockers = append(blockers, "MEDIA_SOURCE_RANGE_EXCEEDS_DURATION: "+mediaID)
				failed = true
			}
			itemStatus := "passed"
			if len(codes) > 0 {
				itemStatus = "warning"
			}
			if failed {
				itemStatus = "failed"
			}
			items = append(items, map[string]any{
				"media_id": mediaID, "clip_id": clip.ID, "kind": probe.Kind, "path": path, "status": itemStatus,
				"width": width, "height": height, "coded_width": source.stream.Width, "coded_height": source.stream.Height,
				"rotation": rotation, "fps": probe.FPS, "fps_value": parseRate(probe.FPS), "scale": scale,
				"duration_seconds": actualDuration, "codes": codes, "messages": messages,
			})
		}
	}
	status := "passed"
	if len(blockers) > 0 {
		status = "failed"
	} else if len(warnings) > 0 {
		status = "warning"
	}
	return map[string]any{
		"id": "media_specs", "status": status, "items": items,
		"target": map[string]any{"width": targetWidth, "height": targetHeight, "fps": targetFPS},
	}, uniqueStrings(blockers), uniqueStrings(warnings)
}

func timelinePictureScale(clip timelineClip, primary bool, width, height, targetWidth, targetHeight int) float64 {
	if width <= 0 || height <= 0 {
		return 0
	}
	scale := 0.35
	if primary {
		scale = 1
	}
	if clip.Transform != nil && clip.Transform.Scale > 0 {
		scale = clip.Transform.Scale
	}
	if !primary {
		return scale
	}
	x, y := float64(targetWidth)/float64(width), float64(targetHeight)/float64(height)
	if clip.Transform != nil && clip.Transform.Fit == "contain" {
		return min(x, y) * scale
	}
	return max(x, y) * scale
}
func timelineSyncWarnings(doc timelineDoc) []string {
	warnings := make([]string, 0)
	for _, track := range doc.Tracks {
		if track.Kind != "video" || len(track.Clips) < 2 {
			continue
		}
		clips := append([]timelineClip(nil), track.Clips...)
		sort.SliceStable(clips, func(i, j int) bool { return clips[i].StartFrame < clips[j].StartFrame })
		for index := 1; index < len(clips); index++ {
			if clips[index].StartFrame > clipEnd(clips[index-1]) {
				warnings = append(warnings, fmt.Sprintf("TRACK_GAP: %s %df", track.ID, clips[index].StartFrame-clipEnd(clips[index-1])))
			}
		}
	}
	return uniqueStrings(warnings)
}

func timelineSourceRightsWarnings(doc timelineDoc) []string {
	warnings := make([]string, 0)
	for _, media := range doc.Media {
		refs := timelineMediaSourceManifestRefs(media)
		if len(refs) == 0 {
			continue
		}
		for _, ref := range refs {
			switch strings.ToLower(strings.TrimSpace(media.RightsStatus)) {
			case "verified":
			case "restricted":
				warnings = append(warnings, "SOURCE_RIGHTS_RESTRICTED: "+ref)
			case "declared":
				warnings = append(warnings, "SOURCE_RIGHTS_REVIEW_REQUIRED: "+ref)
			default:
				warnings = append(warnings, "SOURCE_RIGHTS_UNKNOWN: "+ref)
			}
			if media.CommercialUse != nil && !*media.CommercialUse {
				warnings = append(warnings, "SOURCE_NONCOMMERCIAL_ONLY: "+ref)
			}
		}
	}
	return uniqueStrings(warnings)
}

func evaluateSubtitleTracks(doc timelineDoc) ([]string, []string, []map[string]any) {
	timingIssues := make([]string, 0)
	safeWarnings := make([]string, 0)
	maxChars := 0
	maxLines := 0
	violations := make([]string, 0)
	for _, track := range doc.Tracks {
		if track.Kind != "subtitle" || track.Role == "text" {
			continue
		}
		clips := append([]timelineClip(nil), track.Clips...)
		sort.SliceStable(clips, func(left, right int) bool { return clips[left].StartFrame < clips[right].StartFrame })
		for index, clip := range clips {
			if clip.StartFrame < 0 || clip.DurationFrames <= 0 || clip.StartFrame+clip.DurationFrames > doc.DurationFrames {
				timingIssues = append(timingIssues, "SUBTITLE_TIMING_INVALID: "+clip.ID)
			}
			if index > 0 && clip.StartFrame < clips[index-1].StartFrame+clips[index-1].DurationFrames {
				safeWarnings = append(safeWarnings, "SUBTITLE_OVERLAP: "+clip.ID)
			}
			lines := strings.Split(strings.TrimSpace(clip.Text), "\n")
			if len(lines) > maxLines {
				maxLines = len(lines)
			}
			for _, line := range lines {
				line = strings.TrimSpace(line)
				count := len([]rune(line))
				if count > maxChars {
					maxChars = count
				}
				if count > 24 {
					violations = append(violations, fmt.Sprintf("SUBTITLE_SAFE_AREA_OVERFLOW: %s (%d chars)", clip.ID, count))
				} else if count > 18 {
					safeWarnings = append(safeWarnings, fmt.Sprintf("SUBTITLE_WRAP_RECOMMENDED: %s (%d chars)", clip.ID, count))
				}
			}
			if len(lines) > 3 {
				violations = append(violations, "SUBTITLE_SAFE_AREA_LINES: "+clip.ID)
			} else if len(lines) > 2 {
				safeWarnings = append(safeWarnings, "SUBTITLE_LINES_RECOMMENDED: "+clip.ID)
			}
		}
	}
	timingIssues = append(timingIssues, violations...)
	return uniqueStrings(timingIssues), uniqueStrings(safeWarnings), []map[string]any{{
		"id": "subtitle_safe_area", "status": qaStatusFor(len(violations)),
		"max_chars": maxChars, "max_lines": maxLines, "safe_width_ratio": 0.86, "bottom_margin_ratio": 0.14,
	}}
}

func qaStatusFor(count int) string {
	if count > 0 {
		return "failed"
	}
	return "passed"
}

func uniqueStrings(items []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(items))
	for _, item := range items {
		if item == "" || seen[item] {
			continue
		}
		seen[item] = true
		out = append(out, item)
	}
	return out
}

func timelineQACapability(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	result := timelineQAEvaluation(root, in)
	if projectID := strings.TrimSpace(in.ProjectID); projectID != "" {
		projectItem, loadErr := loadProject(root, projectID)
		if loadErr != nil {
			return nil, himindjsonrpc.InvalidParams(loadErr.Error())
		}
		if creativeID := strings.TrimSpace(projectItem.SourceCreativeID); creativeID != "" {
			creativeItem, creativeErr := loadCreative(root, creativeID)
			if creativeErr != nil {
				return nil, himindjsonrpc.InvalidParams(creativeErr.Error())
			}
			continuityBlockers, review := creativeContinuityReviewGate(root, creativeItem)
			if len(continuityBlockers) > 0 {
				payloadBlockers := asAnySlice(result["blockers"])
				for _, blocker := range continuityBlockers {
					payloadBlockers = append(payloadBlockers, blocker)
				}
				result["blockers"] = payloadBlockers
				result["passed"] = false
				result["quality_state"] = "blocked"
				result["continuity_review"] = review
				checks := result["checks"].([]map[string]any)
				checks = append(checks, map[string]any{
					"id": "continuity_review", "status": "failed",
					"blockers": len(continuityBlockers), "review": review,
				})
				result["checks"] = checks
			} else {
				result["continuity_review"] = review
			}
		}
	}
	return result, nil
}
func deliveryQACapability(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	pathText := strings.TrimSpace(in.Path)
	if pathText == "" && strings.TrimSpace(in.OutputPath) != "" {
		pathText = in.OutputPath
	}
	if pathText == "" {
		return nil, himindjsonrpc.InvalidParams("path is required")
	}
	path, err := workspaceFile(root, pathText)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams("path: " + err.Error())
	}
	info, err := os.Stat(path)
	if err != nil {
		return map[string]any{"state": "missing", "passed": false, "blockers": []string{"OUTPUT_NOT_FOUND"}}, nil
	}
	preset := deliveryPresetByID(in.DeliveryPreset)
	probe, probeErr := probeMediaRef(root, "delivery-output", pathText)
	checks := make([]map[string]any, 0)
	blockers := make([]string, 0)
	warnings := make([]string, 0)
	if probeErr != nil {
		blockers = append(blockers, "PROBE_FAILED: "+probeErr.Error())
	} else {
		checks = append(checks, map[string]any{"id": "container", "status": "passed", "kind": probe.Kind, "width": probe.Width, "height": probe.Height, "duration_frames": probe.DurationFrames})
		if info.Size() == 0 {
			blockers = append(blockers, "OUTPUT_EMPTY")
		}
		if probe.Kind != "video" {
			blockers = append(blockers, "OUTPUT_NOT_VIDEO")
		} else {
			expected := timelineCanvas{Width: in.Width, Height: in.Height}
			if problem := deliveryOutputSizeProblem(preset, timelineCanvas{Width: probe.Width, Height: probe.Height}, expected); problem != "" {
				blockers = append(blockers, "OUTPUT_SIZE_MISMATCH: "+problem)
				checks = append(checks, map[string]any{"id": "output_size", "status": "failed", "detail": problem})
			} else {
				checks = append(checks, map[string]any{"id": "output_size", "status": "passed"})
			}
		}
	}
	audio, audioErr := analyzeAudio(path, 0)
	if audioErr == nil {
		lufs := audio.IntegratedLUFS
		peak := audio.TruePeakDBTP
		status := "passed"
		if lufs != 0 && (lufs < preset.LoudnessLUFS-3 || lufs > preset.LoudnessLUFS+2) {
			status = "warning"
			warnings = append(warnings, fmt.Sprintf("LOUDNESS_OUT_OF_TARGET: %.1f LUFS target %.1f", lufs, preset.LoudnessLUFS))
		}
		if peak > -0.8 {
			status = "warning"
			warnings = append(warnings, fmt.Sprintf("TRUE_PEAK_HIGH: %.1f dBFS", peak))
		}
		checks = append(checks, map[string]any{"id": "audio_loudness", "status": status, "lufs": lufs, "peak_dbfs": peak})
	}
	return map[string]any{
		"state": "ready", "passed": len(blockers) == 0, "blockers": blockers, "warnings": warnings,
		"checks": checks, "preset": preset.ID, "path": filepath.ToSlash(pathText), "size": info.Size(),
	}, nil
}
