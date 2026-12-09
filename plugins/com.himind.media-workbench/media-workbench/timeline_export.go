package main

import (
	"context"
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

func timelineExportCapability(in requestInput) (any, *himindjsonrpc.Error) {
	return timelineExportOrPreview(in, nil, nil)
}

// Verification trims the output of the export graph so all effects retain
// their original time coordinates, including effects crossing a range edge.
func timelineExportOrPreview(in requestInput, frame *int, interval *timelinePreviewInterval) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	if len(in.MediaPaths) == 0 {
		return nil, himindjsonrpc.InvalidParams("media_paths is required")
	}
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
			blockers, review := creativeContinuityReviewGate(root, creativeItem)
			if len(blockers) > 0 {
				return map[string]any{"state": "blocked", "ok": false, "blockers": blockers, "continuity_review": review}, nil
			}
		}
	}
	doc := in.Timeline
	if resolveTimelineFont("") == "" && (in.BurnSubtitles || timelineTitleASS(doc) != "") {
		return nil, himindjsonrpc.InvalidParams("没有可用字体，请安装微软雅黑、黑体或宋体后重试。")
	}
	blockers := validateTimeline(doc)
	if len(blockers) > 0 {
		return map[string]any{"state": "blocked", "ok": false, "blockers": blockers}, nil
	}
	var qa map[string]any
	if interval == nil {
		qa = timelineQAEvaluation(root, in)
	}
	if interval == nil && !in.SkipQA && qa["passed"] != true {
		return map[string]any{"state": "blocked", "ok": false, "blockers": qa["blockers"], "qa": qa}, nil
	}
	videoTrack := primaryVideoTrack(doc)
	if videoTrack == nil {
		return nil, himindjsonrpc.InvalidParams("timeline has no non-empty video track")
	}
	clips := orderedPictureClips(videoTrack)
	transitionPlan, transitionBlockers := videoCutTransitionPlan(doc, clips)
	if len(transitionBlockers) > 0 {
		return map[string]any{"state": "blocked", "ok": false, "blockers": transitionBlockers}, nil
	}
	num := doc.Timebase.Num
	if num <= 0 {
		num = 30
	}
	den := doc.Timebase.Den
	if den <= 0 {
		den = 1
	}
	ffmpeg, err := toolPath("ffmpeg")
	if err != nil {
		return nil, himindjsonrpc.InternalError("ffmpeg not found in PATH")
	}
	outputPath := strings.TrimSpace(in.OutputPath)
	if outputPath == "" {
		outputPath = filepath.ToSlash(filepath.Join(".himind-media", "timeline", "exports", fmt.Sprintf("timeline-%d.mp4", time.Now().UnixNano())))
	}
	resolvedOutput, err := workspaceFile(root, outputPath)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams("output_path: " + err.Error())
	}
	if err := os.MkdirAll(filepath.Dir(resolvedOutput), 0755); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	preset := deliveryPresetByID(in.DeliveryPreset)
	if in.DeliveryPreset == "" {
		preset = deliveryPresetByID("master")
	}
	targetWidth, targetHeight := deliveryDimensions(preset, doc.Canvas)
	canvasWidth, canvasHeight := deliveryDimensions(deliveryPresetByID("master"), doc.Canvas)
	args := []string{"-hide_banner", "-loglevel", "error"}
	filterParts := make([]string, 0)
	videoInputCount := 0
	videoLabels := make([]string, 0, len(clips))
	for i, clip := range clips {
		mediaPath := strings.TrimSpace(in.MediaPaths[clip.MediaID])
		if mediaPath == "" {
			return nil, himindjsonrpc.InvalidParams("media_paths missing for " + clip.MediaID)
		}
		resolvedMedia, pathErr := workspaceFile(root, mediaPath)
		if pathErr != nil {
			return nil, himindjsonrpc.InvalidParams("media_paths: " + pathErr.Error())
		}
		isImage := isImagePath(resolvedMedia)
		before, after := transitionPlan[i].before, transitionPlan[i+1].after
		renderClip := extendVideoTransitionClip(clip, before, after, isImage)
		start := float64(renderClip.SourceInFrame) * float64(den) / float64(num)
		duration := float64(renderClip.DurationFrames) * float64(den) / float64(num)
		sourceFrames := renderClip.SourceOutFrame - renderClip.SourceInFrame
		if sourceFrames <= 0 {
			sourceFrames = clip.DurationFrames
		}
		sourceDuration := float64(sourceFrames) * float64(den) / float64(num)
		inputRate := fmt.Sprintf("%d/%d", num, den)
		if isImage {
			args = append(args, "-loop", "1", "-r", inputRate, "-t", fmt.Sprintf("%.6f", duration), "-i", resolvedMedia)
		} else {
			// Preserve the source timestamps for accurate seeking. Input -r
			// replaces them and can seek to a preceding keyframe instead.
			args = append(args, "-ss", fmt.Sprintf("%.6f", start), "-t", fmt.Sprintf("%.6f", sourceDuration), "-i", resolvedMedia)
		}
		label := fmt.Sprintf("[v%d]", videoInputCount)
		filterParts = append(filterParts, buildVideoClipFilter(root, label, videoInputCount, renderClip, canvasWidth, canvasHeight, num, den, after))
		videoLabels = append(videoLabels, label)
		videoInputCount++
	}
	videoSequence, sequenceOut, sequenceFrames := buildVideoSequence(videoLabels, clips, transitionPlan, num, den, canvasWidth, canvasHeight, timelineOutputFrames(doc))
	if frame != nil && (*frame < 0 || *frame >= sequenceFrames) {
		return nil, himindjsonrpc.InvalidParams("当前帧超出导出画面范围；请检查片段空隙与转场后的成片长度。")
	}
	if interval != nil && interval.end > sequenceFrames {
		return nil, himindjsonrpc.InvalidParams("预览区间超出成片范围。")
	}
	filterParts = append(filterParts, videoSequence...)
	videoOutLabel := sequenceOut
	overlayParts, overlayOut, nextInput := buildOverlayTracks(root, in, doc, videoTrack, videoOutLabel, num, den, videoInputCount, &args)
	if len(overlayParts) > 0 {
		filterParts = append(filterParts, overlayParts...)
		videoOutLabel = overlayOut
	}
	videoInputCount = nextInput
	if in.BurnSubtitles {
		cues := subtitleCuesFromTimeline(doc)
		if len(cues) == 0 && len(in.Subtitles) > 0 {
			cues = in.Subtitles
		}
		if len(cues) > 0 {
			subtitlePath := strings.TrimSpace(in.SubtitlePath)
			if subtitlePath == "" {
				subtitlePath = filepath.ToSlash(filepath.Join(filepath.Dir(outputPath), "subtitle-"+fmt.Sprintf("%d", time.Now().UnixNano())+".srt"))
			}
			resolvedSubtitle, pathErr := workspaceFile(root, subtitlePath)
			if pathErr != nil {
				return nil, himindjsonrpc.InvalidParams("subtitle_path: " + pathErr.Error())
			}
			if writeErr := writeSRT(resolvedSubtitle, cues); writeErr != nil {
				return nil, himindjsonrpc.InternalError("write subtitles: " + writeErr.Error())
			}
			if strings.TrimSpace(in.SubtitleStyle) != "" {
				// Explicit legacy ASS styles retain their existing rendering path.
				style := subtitleASS(in.SubtitleStyle)
				filterParts = append(filterParts, fmt.Sprintf("%ssubtitles=filename='%s':force_style='%s'[vsub]", videoOutLabel, ffmpegFilterPath(resolvedSubtitle), style))
				videoOutLabel = "[vsub]"
			} else if content := defaultCaptionASS(cues, doc.Canvas.Width, doc.Canvas.Height); content != "" {
				captionPath := resolvedSubtitle + ".ass"
				if err := os.WriteFile(captionPath, []byte(content), 0644); err != nil {
					return nil, himindjsonrpc.InternalError("write caption layout: " + err.Error())
				}
				filterParts = append(filterParts, fmt.Sprintf("%sass=filename='%s'[vsub]", videoOutLabel, ffmpegFilterPath(captionPath)))
				videoOutLabel = "[vsub]"
			}
		}
	}
	// Titles are picture content and always export, independent of caption burn-in.
	titlePath := filepath.Join(filepath.Dir(resolvedOutput), fmt.Sprintf("text-%d.ass", time.Now().UnixNano()))
	if hasTitles, titleErr := writeTimelineTitles(titlePath, doc); titleErr != nil {
		return nil, himindjsonrpc.InternalError("write text: " + titleErr.Error())
	} else if hasTitles {
		filterParts = append(filterParts, fmt.Sprintf("%sass=filename='%s'[vtext]", videoOutLabel, ffmpegFilterPath(titlePath)))
		videoOutLabel = "[vtext]"
	}
	var audioFilters, audioLabels, audioRoles []string
	if frame == nil {
		audioFilters, audioLabels, audioRoles = buildAudioFilters(root, in, doc, num, den, videoInputCount, &args)
	}
	if len(audioFilters) > 0 {
		filterParts = append(filterParts, audioFilters...)
	}
	filterParts = append(filterParts, buildVideoEncodeFilter(videoOutLabel, "[vout]", targetWidth, targetHeight, num, den, preset)...)
	maps := []string{"-map", "[vout]"}
	hasAudio := false
	if len(audioLabels) > 0 {
		if doc.MusicDucking != nil {
			duckFilters, duckLabels := appendTimelineDucking(doc, audioLabels, audioRoles, num, den)
			filterParts = append(filterParts, duckFilters...)
			filterParts = append(filterParts, buildAudioMixFilter(duckLabels, make([]string, len(duckLabels)), preset.LoudnessLUFS)...)
		} else {
			filterParts = append(filterParts, buildAudioMixFilter(audioLabels, audioRoles, preset.LoudnessLUFS)...)
		}
		audioOutput := "[aout]"
		if interval != nil {
			startSeconds := float64(interval.start) * float64(den) / float64(num)
			endSeconds := float64(interval.end) * float64(den) / float64(num)
			filterParts = append(filterParts, fmt.Sprintf("[aout]apad,atrim=start=%.9f:end=%.9f,asetpts=PTS-STARTPTS[aexcerpt]", startSeconds, endSeconds))
			audioOutput = "[aexcerpt]"
		}
		maps = append(maps, "-map", audioOutput, "-c:a", "aac", "-b:a", preset.AudioBitrate)
		hasAudio = true
	}
	if frame != nil {
		filterParts = append(filterParts, fmt.Sprintf("[vout]trim=start_frame=%d:end_frame=%d,setpts=PTS-STARTPTS[vframe]", *frame, *frame+1))
		maps = []string{"-map", "[vframe]"}
	} else if interval != nil {
		filterParts = append(filterParts, fmt.Sprintf("[vout]trim=start_frame=%d:end_frame=%d,setpts=PTS-STARTPTS[vexcerpt]", interval.start, interval.end))
		maps[1] = "[vexcerpt]"
	}
	args = append(args, "-filter_complex", strings.Join(filterParts, ";"))
	args = append(args, maps...)
	if frame != nil {
		// Select an integral graph output frame, preserving transitions, keyframes
		// and subtitles without a rounded seconds seek or slicing the model.
		args = append(args, "-frames:v", "1", "-c:v", "png", "-pix_fmt", "rgb24", "-an", "-y", resolvedOutput)
		ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
		defer cancel()
		output, runErr := exec.CommandContext(ctx, ffmpeg, args...).CombinedOutput()
		if ctx.Err() != nil {
			return nil, himindjsonrpc.InternalError("当前帧生成超过45秒，请减少效果或缩短工程后重试。")
		}
		if runErr != nil {
			return nil, himindjsonrpc.InternalError("当前帧生成失败：" + strings.TrimSpace(string(output)))
		}
		info, statErr := os.Stat(resolvedOutput)
		if statErr != nil || info.Size() == 0 {
			return nil, himindjsonrpc.InvalidParams("当前帧没有生成画面，请检查序列与媒体长度。")
		}
		hash, hashErr := fileSHA256(resolvedOutput)
		if hashErr != nil {
			return nil, himindjsonrpc.InternalError(hashErr.Error())
		}
		relative, _ := filepath.Rel(root, resolvedOutput)
		return map[string]any{"state": "ready", "path": filepath.ToSlash(relative), "sha256": hash, "size": info.Size(), "frame": *frame, "width": targetWidth, "height": targetHeight, "burn_subtitles": in.BurnSubtitles, "renderer": "timeline-export", "sequence_frames": sequenceFrames}, nil
	}
	if interval != nil {
		duration := float64(interval.end-interval.start) * float64(den) / float64(num)
		args = append(args, "-r", fmt.Sprintf("%d/%d", num, den), "-c:v", "libx264", "-preset", "veryfast", "-crf", "19", "-pix_fmt", "yuv420p", "-movflags", "+faststart", "-y", resolvedOutput)
		ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
		defer cancel()
		output, runErr := exec.CommandContext(ctx, ffmpeg, args...).CombinedOutput()
		if ctx.Err() != nil {
			return nil, himindjsonrpc.InternalError("区间预览生成超时，请稍后重试。")
		}
		if runErr != nil {
			return nil, himindjsonrpc.InternalError("区间预览生成失败：" + strings.TrimSpace(string(output)))
		}
		info, statErr := os.Stat(resolvedOutput)
		if statErr != nil || info.Size() == 0 {
			return nil, himindjsonrpc.InternalError("区间预览未生成视频。")
		}
		relative, _ := filepath.Rel(root, resolvedOutput)
		return map[string]any{"state": "ready", "path": filepath.ToSlash(relative), "size": info.Size(), "start_frame": interval.start, "duration_frames": interval.end - interval.start, "duration_seconds": duration, "has_audio": hasAudio, "width": targetWidth, "height": targetHeight}, nil
	}
	args = append(args, "-r", fmt.Sprintf("%d/%d", num, den), "-c:v", "libx264", "-preset", "medium", "-crf", fmt.Sprintf("%d", preset.CRF), "-pix_fmt", "yuv420p")
	if preset.MaxRate != "" {
		args = append(args, "-maxrate", preset.MaxRate, "-bufsize", doubleRate(preset.MaxRate))
	}
	args = append(args,
		"-fflags", "+bitexact", "-flags:v", "+bitexact", "-map_metadata", "-1",
		"-movflags", "+faststart", "-y", resolvedOutput,
	)
	if debugPath := strings.TrimSpace(os.Getenv("HIMIND_MEDIA_EXPORT_DEBUG")); debugPath != "" {
		_ = os.WriteFile(debugPath, []byte(ffmpeg+"\n"+strings.Join(args, "\n")), 0644)
	}
	output, runErr := runTimelineFFmpeg(in, ffmpeg, args, float64(sequenceFrames)*float64(den)/float64(num))
	if runErr != nil {
		return nil, himindjsonrpc.InternalError("timeline export failed: " + strings.TrimSpace(string(output)))
	}
	durationSeconds := float64(sequenceFrames) * float64(den) / float64(num)
	mastering := map[string]any{}
	warnings := make([]string, 0)
	qualityState := "passed"
	if hasAudio && preset.LoudnessLUFS != 0 {
		if in.renderControl != nil {
			in.renderControl.report("mastering", 88)
		}
		mastered, masterErr := masterExportedAudioContext(timelineRenderContext(in), ffmpeg, resolvedOutput, preset, durationSeconds)
		if masterErr != nil {
			return nil, himindjsonrpc.InternalError("audio mastering failed: " + masterErr.Error())
		}
		mastering = mastered
		if mastered["within_target"] != true {
			qualityState = "attention"
			warnings = append(warnings, "AUDIO_MASTERING_TARGET_MISSED: "+asString(mastered["warning"]))
		}
	}
	hash, _ := fileSHA256(resolvedOutput)
	relPath, _ := filepath.Rel(root, resolvedOutput)
	info, _ := os.Stat(resolvedOutput)
	size := int64(0)
	if info != nil {
		size = info.Size()
	}
	return map[string]any{
		"state": "ready", "ok": true,
		"path": filepath.ToSlash(relPath), "sha256": hash, "size": size,
		"clip_count": len(clips), "has_audio": hasAudio, "duration_seconds": durationSeconds,
		"timebase": fmt.Sprintf("%d/%d", num, den), "preset": preset.ID,
		"width": targetWidth, "height": targetHeight, "qa": qa, "mastering": mastering,
		"quality_state": qualityState, "warnings": warnings,
		"source_manifest_refs": timelineDocumentSourceManifestRefs(doc),
		"next":                 "调用 delivery.qa 校验平台交付；保留 Timeline 与媒体引用以便重渲染",
	}, nil
}

func clipSpeed(clip timelineClip) float64 {
	if clip.Speed <= 0 {
		return 1
	}
	if clip.Speed < 0.25 {
		return 0.25
	}
	if clip.Speed > 4 {
		return 4
	}
	return clip.Speed
}

func colorKeyframeValue(keyframe timelineColorKeyframe, field string) float64 {
	switch field {
	case "brightness":
		return math.Max(-1, math.Min(1, keyframe.Brightness))
	case "contrast":
		if keyframe.Contrast <= 0 {
			return 1
		}
		return keyframe.Contrast
	case "saturation":
		if keyframe.Saturation <= 0 {
			return 1
		}
		return keyframe.Saturation
	case "gamma":
		if keyframe.Gamma <= 0 {
			return 1
		}
		return keyframe.Gamma
	}
	return 1
}

func clipOpacity(clip timelineClip) float64 {
	if clip.Opacity == nil {
		return 1
	}
	return math.Max(0, math.Min(1, *clip.Opacity))
}

func colorKeyframeExpr(keyframes []timelineColorKeyframe, num, den int, field string) string {
	if len(keyframes) == 0 {
		return "0"
	}
	// Older editors could append a second point at the same frame. Keep the
	// last value without dropping the curve that follows the duplicate.
	ordered := make([]timelineColorKeyframe, 0, len(keyframes))
	for _, keyframe := range keyframes {
		if len(ordered) > 0 && ordered[len(ordered)-1].Frame == keyframe.Frame {
			ordered[len(ordered)-1] = keyframe
		} else {
			ordered = append(ordered, keyframe)
		}
	}
	keyframes = ordered
	times := make([]float64, len(keyframes))
	values := make([]float64, len(keyframes))
	for index, keyframe := range keyframes {
		times[index] = float64(keyframe.Frame) * float64(den) / float64(num)
		values[index] = colorKeyframeValue(keyframe, field)
	}
	last := len(keyframes) - 1
	expr := fmt.Sprintf("%.6f", values[last])
	for index := last - 1; index >= 0; index-- {
		t0, t1 := times[index], times[index+1]
		v0, v1 := values[index], values[index+1]
		if t1 <= t0 {
			expr = fmt.Sprintf("%.6f", v1)
			continue
		}
		interpolated := fmt.Sprintf("%.6f+(%.6f-%.6f)*(t-%.6f)/(%.6f-%.6f)", v0, v1, v0, t0, t1, t0)
		expr = fmt.Sprintf("if(lt(t,%.6f),%s,%s)", t1, interpolated, expr)
	}
	// A first key after frame zero holds its value before that point.
	// Extrapolating backwards makes the inspector and the rendered frame disagree.
	if times[0] > 0 {
		expr = fmt.Sprintf("if(lt(t,%.6f),%.6f,%s)", times[0], values[0], expr)
	}
	return expr
}

// All picture tracks grade on clip-local output time, after rational retiming.
// Shift to the absolute sequence only after these shared filters have run.
func videoClipTimeFilter(clip timelineClip, num, den int) string {
	// Normalize decoded pictures onto integer Timeline ticks before retiming.
	// Container millisecond timestamps must not change sampling phase at a cut.
	// Rounded source boundaries can be short by a few output frames at slow
	// speeds: extend the last picture only within that rounding allowance, then
	// constrain each segment to its exact Timeline duration before concatenation.
	padSeconds := (1 + math.Ceil(1/clipSpeed(clip))) * float64(den) / float64(num)
	// Retiming needs a rational source tick: N/speed on integer sequence ticks
	// collapses pairs at 2x and makes fps choose the second source picture.
	return fmt.Sprintf(",fps=%d/%d,settb=expr=%d/(%d*%.6f),setpts=N,fps=%d/%d,tpad=stop_mode=clone:stop_duration=%.6f,trim=end_frame=%d,setpts=PTS-STARTPTS", num, den, den, num, clipSpeed(clip), num, den, padSeconds, clip.DurationFrames)
}

func videoClipColorFilter(root string, clip timelineClip, num, den int) string {
	filter := ""
	if clip.Color != nil {
		brightness := math.Max(-1, math.Min(1, clip.Color.Brightness))
		contrast := clip.Color.Contrast
		if contrast <= 0 {
			contrast = 1
		}
		saturation := clip.Color.Saturation
		if saturation <= 0 {
			saturation = 1
		}
		gamma := clip.Color.Gamma
		if gamma <= 0 {
			gamma = 1
		}
		if len(clip.Color.Keyframes) > 0 {
			brightnessExpr := colorKeyframeExpr(clip.Color.Keyframes, num, den, "brightness")
			contrastExpr := colorKeyframeExpr(clip.Color.Keyframes, num, den, "contrast")
			saturationExpr := colorKeyframeExpr(clip.Color.Keyframes, num, den, "saturation")
			gammaExpr := colorKeyframeExpr(clip.Color.Keyframes, num, den, "gamma")
			filter += fmt.Sprintf(",eq=eval=frame:brightness='%s':contrast='%s':saturation='%s':gamma='%s'", brightnessExpr, contrastExpr, saturationExpr, gammaExpr)
		} else if brightness != 0 || contrast != 1 || saturation != 1 || gamma != 1 {
			filter += fmt.Sprintf(",eq=brightness=%.4f:contrast=%.4f:saturation=%.4f:gamma=%.4f", brightness, contrast, saturation, gamma)
		}
		if clip.Color.LUT != "" {
			if lutPath, err := workspaceFile(root, clip.Color.LUT); err == nil {
				filter += fmt.Sprintf(",lut3d='%s'", ffmpegFilterPath(lutPath))
			}
		}
	}
	return filter
}

func buildVideoClipFilter(root, label string, index int, clip timelineClip, width, height, num, den, tailFrames int) string {
	fit := "cover"
	positionX, positionY := 0.0, 0.0
	if clip.Transform != nil {
		if clip.Transform.Fit != "" {
			fit = clip.Transform.Fit
		}
		positionX = clip.Transform.PositionX
		positionY = clip.Transform.PositionY
	}
	var filter string
	if fit == "contain" {
		filter = fmt.Sprintf("[%d:v]scale=%d:%d:force_original_aspect_ratio=decrease,pad=%d:%d:(ow-iw)/2:(oh-ih)/2:color=black,setsar=1", index, width, height, width, height)
	} else {
		x := fmt.Sprintf("(in_w-out_w)/2+%.4f*in_w", positionX)
		y := fmt.Sprintf("(in_h-out_h)/2+%.4f*in_h", positionY)
		filter = fmt.Sprintf("[%d:v]scale=%d:%d:force_original_aspect_ratio=increase,crop=%d:%d:%s:%s,setsar=1", index, width, height, width, height, x, y)
	}
	filter += videoClipTimeFilter(clip, num, den)
	filter += videoClipColorFilter(root, clip, num, den)
	filter += primaryVideoTransformFilter(clip, width, height)
	if opacity := clipOpacity(clip); opacity < 1 {
		// The primary sequence is opaque on black. Alpha alone is discarded by
		// the final yuv420p conversion, so composite RGB after grading instead.
		filter += fmt.Sprintf(",colorchannelmixer=rr=%.6f:gg=%.6f:bb=%.6f", opacity, opacity, opacity)
	}
	if out := clip.TransitionOut; out != nil && out.DurationFrames > 0 {
		end := clip.DurationFrames - tailFrames
		frames := min(out.DurationFrames, end)
		filter += fmt.Sprintf(",fade=t=out:start_frame=%d:nb_frames=%d", end-frames, frames)
	}
	return filter + ",format=yuv420p" + label
}

func primaryVideoTrack(doc timelineDoc) *timelineTrack {
	for index := range doc.Tracks {
		if doc.Tracks[index].Kind == "video" && !doc.Tracks[index].Muted && len(doc.Tracks[index].Clips) > 0 {
			return &doc.Tracks[index]
		}
	}
	return nil
}

func buildOverlayTracks(root string, in requestInput, doc timelineDoc, primary *timelineTrack, baseLabel string, num, den, startIndex int, args *[]string) ([]string, string, int) {
	parts := make([]string, 0)
	acc := baseLabel
	inputIndex := startIndex
	for _, track := range doc.Tracks {
		if track.Kind != "video" || track.Muted || track.ID == primary.ID || len(track.Clips) == 0 {
			continue
		}
		clips := append([]timelineClip(nil), track.Clips...)
		sort.SliceStable(clips, func(i, j int) bool { return clips[i].StartFrame < clips[j].StartFrame })
		for _, clip := range clips {
			mediaPath := strings.TrimSpace(in.MediaPaths[clip.MediaID])
			if mediaPath == "" {
				continue
			}
			resolved, err := workspaceFile(root, mediaPath)
			if err != nil {
				continue
			}
			sourceFrames := clip.SourceOutFrame - clip.SourceInFrame
			if sourceFrames <= 0 {
				sourceFrames = clip.DurationFrames
			}
			sourceDuration := float64(sourceFrames) * float64(den) / float64(num)
			start := float64(clip.SourceInFrame) * float64(den) / float64(num)
			timelineStart := float64(clip.StartFrame) * float64(den) / float64(num)
			timelineEnd := timelineStart + float64(clip.DurationFrames)*float64(den)/float64(num)
			if isImagePath(resolved) {
				*args = append(*args, "-loop", "1", "-t", fmt.Sprintf("%.6f", timelineEnd-timelineStart), "-i", resolved)
			} else {
				*args = append(*args, "-ss", fmt.Sprintf("%.6f", start), "-t", fmt.Sprintf("%.6f", sourceDuration), "-i", resolved)
			}
			inputLabel := fmt.Sprintf("[ovin%d]", inputIndex)
			outputLabel := fmt.Sprintf("[ovout%d]", inputIndex)
			scale := 0.35
			posX, posY := 0.0, 0.0
			opacity := clipOpacity(clip)
			if clip.Transform != nil {
				if clip.Transform.Scale > 0 {
					scale = clip.Transform.Scale
				}
				posX = clip.Transform.PositionX
				posY = clip.Transform.PositionY
			}
			filter := fmt.Sprintf("[%d:v]scale=trunc(iw*%.4f/2)*2:-2", inputIndex, scale)
			filter += videoClipTimeFilter(clip, num, den)
			filter += videoClipColorFilter(root, clip, num, den)
			filter += overlayVideoRotationFilter(clip)
			// Alpha is applied after grading; unlike a primary clip, an upper
			// picture must reveal the lower sequence rather than a black matte.
			filter += fmt.Sprintf(",format=rgba,colorchannelmixer=aa=%.6f,settb=expr=%d/%d,setpts=N+%d%s", opacity, den, num, clip.StartFrame, inputLabel)
			parts = append(parts, filter)
			// The saved interval is half-open. Frame counts avoid rounded
			// seconds accidentally displaying the upper picture at its end.
			parts = append(parts, fmt.Sprintf("%s%soverlay=x=(W-w)/2+%.4f*W:y=(H-h)/2+%.4f*H:enable='gte(n,%d)*lt(n,%d)':eof_action=pass%s", acc, inputLabel, posX, posY, clip.StartFrame, clipEnd(clip), outputLabel))
			acc = outputLabel
			inputIndex++
		}
	}
	return parts, acc, inputIndex
}

func buildVideoEncodeFilter(inLabel, outLabel string, width, height, num, den int, preset deliveryPreset) []string {
	parts := []string{fmt.Sprintf("%sscale=%d:%d:force_original_aspect_ratio=decrease,pad=%d:%d:(ow-iw)/2:(oh-ih)/2:color=black,setsar=1%s", inLabel, width, height, width, height, outLabel), fmt.Sprintf("%ssetpts=N/(%d/%d)/TB%s", inLabel, num, den, outLabel)}
	return parts[:1]
}

func audioClipGain(track timelineTrack, clip timelineClip) float64 {
	totalDB := track.VolumeDB + clip.VolumeDB
	if totalDB == 0 {
		return 1
	}
	return math.Pow(10, totalDB/20)
}

func anyAudioSolo(doc timelineDoc) bool {
	for _, track := range doc.Tracks {
		if track.Kind == "audio" && track.Solo {
			return true
		}
	}
	return false
}

func audioTrackAudible(doc timelineDoc, track timelineTrack) bool {
	if anyAudioSolo(doc) {
		return track.Solo
	}
	return !track.Muted
}

func buildAudioFilters(root string, in requestInput, doc timelineDoc, num, den, inputStart int, args *[]string) ([]string, []string, []string) {
	filters := make([]string, 0)
	labels := make([]string, 0)
	roles := make([]string, 0)
	inputIndex := inputStart
	for _, track := range doc.Tracks {
		if track.Kind != "audio" || !audioTrackAudible(doc, track) {
			continue
		}
		clips := append([]timelineClip(nil), track.Clips...)
		sort.SliceStable(clips, func(i, j int) bool { return clips[i].StartFrame < clips[j].StartFrame })
		for _, clip := range clips {
			mediaPath := strings.TrimSpace(in.MediaPaths[clip.MediaID])
			if mediaPath == "" {
				continue
			}
			resolved, err := workspaceFile(root, mediaPath)
			if err != nil {
				continue
			}
			start := float64(clip.SourceInFrame) * float64(den) / float64(num)
			sourceFrames := clip.SourceOutFrame - clip.SourceInFrame
			if sourceFrames <= 0 {
				sourceFrames = clip.DurationFrames
			}
			duration := float64(sourceFrames) * float64(den) / float64(num)
			*args = append(*args, "-ss", fmt.Sprintf("%.6f", start), "-t", fmt.Sprintf("%.6f", duration), "-i", resolved)
			label := fmt.Sprintf("[a%d]", inputIndex)
			filters = append(filters, buildAudioClipFilter(inputIndex, track, clip, num, den, label))
			labels = append(labels, label)
			role := track.Role
			if role == "" {
				role = "mix"
			}
			roles = append(roles, role)
			inputIndex++
		}
	}
	return filters, labels, roles
}

// Bus measurements and full exports must consume the same program-time signal.
func buildAudioClipFilter(inputIndex int, track timelineTrack, clip timelineClip, num, den int, label string) string {
	sourceFrames := clip.SourceOutFrame - clip.SourceInFrame
	if sourceFrames <= 0 {
		sourceFrames = clip.DurationFrames
	}
	sourceDuration := float64(sourceFrames) * float64(den) / float64(num)
	timelineDuration := float64(clip.DurationFrames) * float64(den) / float64(num)
	delayMs := int(math.Round(float64(clip.StartFrame) * float64(den) / float64(num) * 1000))
	chain := fmt.Sprintf("[%d:a]atrim=duration=%.6f,asetpts=PTS-STARTPTS,atempo=%.6f,atrim=duration=%.6f,volume=%.6f", inputIndex, sourceDuration, clipSpeed(clip), timelineDuration, audioClipGain(track, clip))
	for _, fade := range []struct {
		transition *timelineTransition
		edge       string
	}{{clip.TransitionIn, "in"}, {clip.TransitionOut, "out"}} {
		if fade.transition == nil || fade.transition.Type != "fade" || fade.transition.DurationFrames <= 0 {
			continue
		}
		fadeDuration := math.Min(timelineDuration, float64(fade.transition.DurationFrames)*float64(den)/float64(num))
		fadeStart := 0.0
		if fade.edge == "out" {
			fadeStart = math.Max(0, timelineDuration-fadeDuration)
		}
		chain += fmt.Sprintf(",afade=t=%s:st=%.6f:d=%.6f", fade.edge, fadeStart, fadeDuration)
	}
	// With buffered upstream filters (atempo), adelay can emit its initial
	// silence before the first input timestamp is available. Rebuild the clock
	// from all emitted samples, including that silence, before mixing/trimming.
	return chain + fmt.Sprintf(",adelay=%d:all=1,asetpts=N/SR/TB%s", delayMs, label)
}

func buildAudioMixFilter(labels, roles []string, targetLUFS float64) []string {
	voiceLabels := make([]string, 0)
	musicLabels := make([]string, 0)
	otherLabels := make([]string, 0)
	for index, label := range labels {
		switch roles[index] {
		case "narration", "voice":
			voiceLabels = append(voiceLabels, label)
		case "music", "bgm":
			musicLabels = append(musicLabels, label)
		default:
			otherLabels = append(otherLabels, label)
		}
	}
	parts := make([]string, 0)
	if len(voiceLabels) > 0 && len(musicLabels) > 0 {
		parts = append(parts,
			strings.Join(voiceLabels, "")+fmt.Sprintf("amix=inputs=%d:duration=longest:normalize=0,asplit=2[vmix][vkey]", len(voiceLabels)),
			strings.Join(musicLabels, "")+fmt.Sprintf("amix=inputs=%d:duration=longest:normalize=0[music]", len(musicLabels)),
			"[music][vkey]sidechaincompress=threshold=0.035:ratio=6:attack=20:release=350[ducked]",
		)
		if len(otherLabels) > 0 {
			parts = append(parts, "[vmix][ducked]"+strings.Join(otherLabels, "")+fmt.Sprintf("amix=inputs=%d:duration=longest:normalize=0[loudin]", 2+len(otherLabels)))
		} else {
			parts = append(parts, "[vmix][ducked]amix=inputs=2:duration=longest:normalize=0[loudin]")
		}
	} else if len(labels) > 0 {
		parts = append(parts, strings.Join(labels, "")+fmt.Sprintf("amix=inputs=%d:duration=longest:normalize=0[loudin]", len(labels)))
	}
	if len(parts) > 0 {
		parts = append(parts, fmt.Sprintf("[loudin]loudnorm=I=%.1f:TP=-1.5:LRA=11[aout]", targetLUFS))
	}
	return parts
}

func timelineDurationSeconds(doc timelineDoc, num, den int) float64 {
	return float64(timelineOutputFrames(doc)) * float64(den) / float64(num)
}

func isImagePath(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".png", ".jpg", ".jpeg", ".webp", ".bmp", ".gif":
		return true
	}
	return false
}

func subtitleASS(style string) string {
	if strings.TrimSpace(style) == "" {
		style = "FontName=Microsoft YaHei,FontSize=20,PrimaryColour=&H00FFFFFF,OutlineColour=&H00000000,BackColour=&H80000000,BorderStyle=1,Outline=2,Shadow=1,Alignment=2,MarginV=60"
	}
	return strings.ReplaceAll(style, "'", "")
}

func ffmpegFilterPath(path string) string {
	path = filepath.ToSlash(path)
	path = strings.ReplaceAll(path, ":", "\\:")
	path = strings.ReplaceAll(path, "'", "\\'")
	path = strings.ReplaceAll(path, ",", "\\,")
	return path
}

func doubleRate(rate string) string {
	rate = strings.TrimSpace(rate)
	if strings.HasSuffix(rate, "M") {
		var n float64
		_, _ = fmt.Sscanf(rate, "%fM", &n)
		return fmt.Sprintf("%.0fM", n*2)
	}
	return "16M"
}

// renderTimeline keeps a single render entry: timeline input is handled by the
// same render.start capability, using the deterministic ffmpeg adapter.
func timelineRenderLineage(root string, in requestInput) (*renderLineage, map[string]any, *himindjsonrpc.Error) {
	projectID := strings.TrimSpace(in.ProjectID)
	if projectID == "" {
		return nil, nil, nil
	}
	projectItem, err := loadProject(root, projectID)
	if err != nil {
		return nil, nil, himindjsonrpc.InvalidParams(err.Error())
	}
	path := timelineStorePath(root, projectID)
	var saved timelineDoc
	if err := readJSON(path, &saved); err != nil {
		return nil, map[string]any{"state": "blocked", "blockers": []string{"TIMELINE_NOT_SAVED"}, "retryable": true}, nil
	}
	if saved.Revision <= 0 || in.Timeline.Revision != saved.Revision || !jsonValuesEqual(in.Timeline, saved) {
		return nil, map[string]any{"state": "blocked", "blockers": []string{"TIMELINE_PREVIEW_STALE"}, "retryable": true}, nil
	}
	timelineSHA, err := fileSHA256(path)
	if err != nil {
		return nil, nil, himindjsonrpc.InternalError(err.Error())
	}
	lineage := browserCodeRenderLineage(projectItem, projectItem.SourceHash)
	lineage.TimelineRevision = saved.Revision
	lineage.TimelineSHA256 = timelineSHA
	return &lineage, nil, nil
}

// renderTimeline keeps a single render entry: timeline input is handled by the
// same render.start capability, using the deterministic ffmpeg adapter.
func renderTimeline(root string, in requestInput) (any, *himindjsonrpc.Error) {
	lineage, blocked, lineageErr := timelineRenderLineage(root, in)
	if lineageErr != nil {
		return nil, lineageErr
	}
	if blocked != nil {
		return blocked, nil
	}
	jobID := newID("timeline-render")
	artifactID := newID("video-artifact")
	relativeArtifactPath := filepath.ToSlash(filepath.Join(metadataDir, artifactDir, artifactID+".mp4"))
	in.OutputPath = relativeArtifactPath
	result, rpcErr := timelineExportCapability(in)
	if rpcErr != nil {
		return nil, rpcErr
	}
	payload, _ := result.(map[string]any)
	if payload == nil || payload["state"] != "ready" {
		return payload, nil
	}
	artifactPath, err := workspaceFile(root, relativeArtifactPath)
	if err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	spec, err := verifyRenderedVideo(root, in)
	if err != nil {
		_ = os.Remove(artifactPath)
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	artifactItem, err := describeArtifact(artifactID, "video/mp4", artifactPath, strings.TrimSpace(in.ProjectID), "timeline-ffmpeg", true, lineage)
	if err == nil {
		artifactItem.DeliverySpec = spec
		err = writeArtifactRecord(artifactPath+".json", artifactItem)
	}
	if err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	payload["artifact_id"] = artifactItem.ID
	payload["lineage"] = artifactItem.Lineage
	return map[string]any{
		"state": "completed", "adapter": "timeline-ffmpeg",
		"job": map[string]any{
			"job_id": jobID, "project_id": strings.TrimSpace(in.ProjectID), "stage": "render",
			"status": "completed", "progress": 100, "artifact_id": artifactItem.ID,
			"artifact_path": relativeArtifactPath, "message": "Timeline 已导出并登记",
		},
		"artifact": artifactItem,
		"next":     "使用 artifact.export 获取路径与 SHA，或继续编辑 Timeline",
	}, nil
}

func masterExportedAudio(ffmpeg, output string, preset deliveryPreset, durationSeconds float64) (map[string]any, error) {
	return masterExportedAudioContext(context.Background(), ffmpeg, output, preset, durationSeconds)
}

func masterExportedAudioContext(ctx context.Context, ffmpeg, output string, preset deliveryPreset, durationSeconds float64) (map[string]any, error) {
	initial, err := analyzeAudioContext(ctx, output, durationSeconds)
	if err != nil {
		return nil, err
	}
	result := map[string]any{
		"target_lufs": preset.LoudnessLUFS, "initial_lufs": initial.IntegratedLUFS,
		"initial_true_peak": initial.TruePeakDBTP, "passes": 0,
	}
	measured := initial
	history := make([]map[string]any, 0, masteringMaxPasses)
	for pass := 1; pass <= masteringMaxPasses; pass++ {
		adjustment := nextMasteringAdjustment(measured.IntegratedLUFS, measured.TruePeakDBTP, preset.LoudnessLUFS)
		if !adjustment.Apply {
			break
		}
		temp := fmt.Sprintf("%s.master-%d.mp4", output, pass)
		filter := fmt.Sprintf("volume=%.3fdB,alimiter=limit=0.80:attack=5:release=50:level=false,aresample=48000", adjustment.GainDB)
		command := exec.CommandContext(ctx, ffmpeg, "-hide_banner", "-loglevel", "error", "-y", "-i", output,
			"-map", "0:v:0", "-map", "0:a:0", "-c:v", "copy", "-af", filter,
			"-c:a", "aac", "-b:a", preset.AudioBitrate, "-movflags", "+faststart", temp)
		if outputBytes, runErr := command.CombinedOutput(); runErr != nil {
			return nil, fmt.Errorf("%v: %s", runErr, strings.TrimSpace(string(outputBytes)))
		}
		if removeErr := os.Remove(output); removeErr != nil && !os.IsNotExist(removeErr) {
			_ = os.Remove(temp)
			return nil, removeErr
		}
		if renameErr := os.Rename(temp, output); renameErr != nil {
			return nil, renameErr
		}
		result["passes"] = pass
		history = append(history, map[string]any{
			"pass": pass, "input_lufs": measured.IntegratedLUFS,
			"input_true_peak": measured.TruePeakDBTP, "gain_db": adjustment.GainDB,
			"reason": adjustment.Reason,
		})
		measured, err = analyzeAudioContext(ctx, output, durationSeconds)
		if err != nil {
			return nil, err
		}
	}
	result["pass_history"] = history
	result["final_lufs"] = measured.IntegratedLUFS
	result["final_true_peak"] = measured.TruePeakDBTP
	result["final_loudness_range"] = measured.LoudnessRange
	result["within_target"] = masteringTargetsMet(measured.IntegratedLUFS, measured.TruePeakDBTP, preset.LoudnessLUFS)
	if result["within_target"] != true {
		result["state"] = "attention"
		result["warning"] = fmt.Sprintf("mastering target missed: %.2f LUFS / %.2f dBTP", measured.IntegratedLUFS, measured.TruePeakDBTP)
	} else {
		result["state"] = "passed"
	}
	return result, nil
}

const (
	masteringMaxPasses                = 4
	masteringLoudnessToleranceLUFS    = 1.0
	masteringTruePeakGateDBTP         = -1.45
	masteringTruePeakCorrectionTarget = -1.60
)

type masteringAdjustment struct {
	Apply  bool
	GainDB float64
	Reason string
}

func masteringTargetsMet(integratedLUFS, truePeakDBTP, targetLUFS float64) bool {
	return math.Abs(integratedLUFS-targetLUFS) <= masteringLoudnessToleranceLUFS &&
		truePeakDBTP <= masteringTruePeakGateDBTP
}

// nextMasteringAdjustment chooses one deterministic gain pass. Loudness is
// corrected toward the delivery target, while a lower peak gain wins whenever
// AAC encoding leaves the true peak above the delivery gate.
func nextMasteringAdjustment(integratedLUFS, truePeakDBTP, targetLUFS float64) masteringAdjustment {
	loudnessOK := math.Abs(integratedLUFS-targetLUFS) <= masteringLoudnessToleranceLUFS
	peakOK := truePeakDBTP <= masteringTruePeakGateDBTP
	if loudnessOK && peakOK {
		return masteringAdjustment{}
	}
	gain := targetLUFS - integratedLUFS
	reasons := make([]string, 0, 2)
	if !loudnessOK {
		reasons = append(reasons, "loudness")
	}
	if !peakOK {
		peakGain := masteringTruePeakCorrectionTarget - truePeakDBTP
		if peakGain < gain {
			gain = peakGain
		}
		reasons = append(reasons, "true_peak")
	}
	return masteringAdjustment{Apply: true, GainDB: gain, Reason: strings.Join(reasons, "+")}
}
