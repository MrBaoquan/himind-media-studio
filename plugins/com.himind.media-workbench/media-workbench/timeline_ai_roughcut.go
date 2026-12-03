package main

import (
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strings"

	"himind-plugin/media-workbench/internal/himindjsonrpc"
)

const timelineAIRoughCutSchema = "himind.creative-change-plan.v1"

const timelineAIRoughCutSystemPrompt = `你是 AI 视频粗剪规划器。只输出一个合法 JSON 对象，不得输出 Markdown 或解释。
必须保持用户要求的叙事顺序，并从给定 cue_indexes 中选择真实存在的片段；不得虚构 cue 或 media_id。
输出结构：
{
  "cue_indexes": [0,2,5],
  "padding_seconds": 0.15,
  "transition": "cut" 或 "fade",
  "transition_frames": 0-8,
  "reason": "选片与节奏理由",
  "replacements": [
    {"cue_index":2,"media_id":"可选的真实 media_id","source_in_seconds":0.0,"source_out_seconds":3.2,"speed":1.0}
  ],
  "warnings": []
}
未指定替换时不要输出 media_id。source 时间必须是合理的非负秒数。`

func timelineAIRoughCutPlanCapability(in requestInput) (any, *himindjsonrpc.Error) {
	doc := in.Timeline
	if len(doc.Tracks) == 0 {
		return nil, himindjsonrpc.InvalidParams("timeline is required for AI rough cut")
	}
	cues := subtitleCuesFromTimeline(doc)
	if len(cues) == 0 {
		return map[string]any{"state": "blocked", "blockers": []string{"TRANSCRIPT_CUES_MISSING"}, "message": "先挂载字幕或转写，再做 AI 粗剪。"}, nil
	}
	videoClips := timelineAIVideoClips(doc)
	if len(videoClips) == 0 {
		return map[string]any{"state": "blocked", "blockers": []string{"VIDEO_TRACK_EMPTY"}, "message": "时间线没有可选择的视频片段。"}, nil
	}
	instruction := strings.TrimSpace(firstNonEmpty(in.Instruction, in.Prompt))
	targetDuration := in.DurationSeconds
	if explicit := inferredDuration(instruction, 0); explicit > 0 {
		targetDuration = explicit
	}
	if instruction == "" {
		return nil, himindjsonrpc.InvalidParams("instruction is required")
	}
	cueContext := make([]map[string]any, 0, len(cues))
	for index, cue := range cues {
		cueContext = append(cueContext, map[string]any{"cue_index": index, "start_seconds": cue.Start, "end_seconds": cue.End, "text": cue.Text})
	}
	clipContext := make([]map[string]any, 0, len(videoClips))
	for _, clip := range videoClips {
		clipContext = append(clipContext, map[string]any{
			"clip_id": clip.ID, "media_id": clip.MediaID, "start_frame": clip.StartFrame,
			"duration_frames": clip.DurationFrames, "source_in_frame": clip.SourceInFrame,
			"source_out_frame": clip.SourceOutFrame,
		})
	}
	mediaContext := make([]map[string]any, 0, len(doc.Media))
	for _, media := range doc.Media {
		mediaContext = append(mediaContext, map[string]any{"id": media.ID, "kind": media.Kind, "duration_frames": media.DurationFrames, "uri": media.URI})
	}
	contextPayload := map[string]any{
		"project_id": in.ProjectID, "timeline_revision": doc.Revision,
		"timebase": doc.Timebase, "duration_frames": doc.DurationFrames,
		"target_duration_seconds": targetDuration,
		"cues":                    cueContext, "video_clips": clipContext, "media": mediaContext,
	}
	contextJSON, _ := json.MarshalIndent(contextPayload, "", "  ")
	prompt := fmt.Sprintf("用户剪辑目标：\n%s\n\n可用于选片的真实上下文：\n%s\n\n请选择 cue 并生成可审阅的粗剪计划。", instruction, string(contextJSON))
	aiInput := map[string]any{
		"system": timelineAIRoughCutSystemPrompt, "prompt": prompt,
		"max_output_tokens": 2600, "temperature": 0.2, "reasoning_effort": "none",
	}
	if service := strings.TrimSpace(in.AIService); service != "" {
		aiInput["service"] = service
	}
	if model := strings.TrimSpace(in.Model); model != "" {
		aiInput["model"] = model
	}
	response, err := creativeDraftTextGenerate("media.text.generate", aiInput)
	if err != nil {
		return nil, himindjsonrpc.InternalError("AI 粗剪规划失败：" + err.Error())
	}
	rawText := asString(response["text"])
	parsed, err := characterExtractJSONObject(rawText)
	if err != nil {
		return nil, himindjsonrpc.InternalError(fmt.Sprintf("AI 粗剪 JSON 无法解析：%v（输出 %d 字符）", err, len([]rune(strings.TrimSpace(rawText)))))
	}
	selection, selectionErr := timelineAIRoughCutSelection(parsed, len(cues))
	if selectionErr != nil {
		return map[string]any{"state": "blocked", "blockers": []string{"AI_ROUGH_CUT_SELECTION_INVALID"}, "message": selectionErr.Error()}, nil
	}
	replacements := timelineAIRoughCutReplacements(parsed, doc.Media)
	padding := timelineAINumber(parsed["padding_seconds"])
	if padding < 0 {
		padding = 0
	}
	if padding > 0.5 {
		padding = 0.5
	}
	transition := strings.ToLower(strings.TrimSpace(asString(parsed["transition"])))
	if transition != "fade" {
		transition = "cut"
	}
	transitionFrames := asInt(parsed["transition_frames"])
	if transition == "cut" || transitionFrames < 0 {
		transitionFrames = 0
	}
	if transitionFrames > 12 {
		transitionFrames = 12
	}
	target, selected, warnings := buildTimelineAIRoughCut(doc, cues, selection, replacements, padding, transition, transitionFrames, targetDuration)
	if len(selected) == 0 {
		return map[string]any{"state": "empty", "blockers": []string{"AI_ROUGH_CUT_EMPTY"}, "message": "AI 没有选出可剪片段。"}, nil
	}
	if blockers := validateTimeline(target); len(blockers) > 0 {
		return map[string]any{"state": "blocked", "blockers": blockers, "timeline": target}, nil
	}
	diff, diffErr := timelineDiffCapability(requestInput{BaseTimeline: doc, TargetTimeline: target})
	if diffErr != nil {
		return nil, diffErr
	}
	planID := newID("ai-roughcut")
	usage := asMap(response["usage"])
	warnings = append(warnings, timelineAIStringSlice(parsed["warnings"])...)
	warnings = uniqueStrings(warnings)
	target.Markers = append(target.Markers, map[string]any{
		"frame": 0, "label": "AI 粗剪", "kind": "ai-roughcut", "plan_id": planID,
		"instruction": instruction, "transition": transition, "transition_frames": transitionFrames,
		"model": asString(response["model"]), "service": asString(response["service"]),
	})
	reason := strings.TrimSpace(asString(parsed["reason"]))
	if reason == "" {
		reason = fmt.Sprintf("按目标选择 %d 个转写片段。", len(selected))
	}
	plan := map[string]any{
		"schema": timelineAIRoughCutSchema, "plan_id": planID, "mode": "source_cut",
		"target":        map[string]any{"kind": "timeline", "id": in.ProjectID, "label": strings.TrimSpace(in.ProjectID)},
		"base_revision": doc.Revision, "intent": reason,
		"impact": []any{
			map[string]any{"kind": "timeline", "summary": fmt.Sprintf("选择 %d 个 cues · %d 个镜头 · %.2f 秒", len(selected), len(selected), float64(target.DurationFrames)*float64(target.Timebase.Den)/float64(target.Timebase.Num))},
		},
		"missing": []any{}, "warnings": warnings,
		"preview": map[string]any{
			"target_timeline": target, "selected": selected, "diff": diff,
			"transition": transition, "transition_frames": transitionFrames, "padding_seconds": padding,
			"source_duration_frames": doc.DurationFrames, "target_duration_frames": target.DurationFrames,
		},
		"apply":      map[string]any{"adapter": "timeline.replace", "payload": map[string]any{"plan_id": planID}},
		"undo":       map[string]any{"strategy": "timeline.undo", "token": planID},
		"cost_basis": "使用当前对话 AI 路由规划选片；应用为本地时间线替换。",
		"planner":    map[string]any{"service": asString(response["service"]), "model": asString(response["model"]), "usage": usage},
	}
	return map[string]any{"state": "ready", "plan": plan}, nil
}

func timelineAIVideoClips(doc timelineDoc) []timelineClip {
	clips := []timelineClip{}
	for _, track := range doc.Tracks {
		if track.Kind == "video" && !track.Muted {
			clips = append(clips, track.Clips...)
		}
	}
	sort.SliceStable(clips, func(i, j int) bool { return clips[i].StartFrame < clips[j].StartFrame })
	return clips
}

func timelineAIRoughCutSelection(parsed map[string]any, cueCount int) ([]int, error) {
	raw := []int{}
	if values, ok := parsed["cue_indexes"].([]any); ok {
		for _, value := range values {
			raw = append(raw, asInt(value))
		}
	} else if values, ok := parsed["cue_indexes"].([]int); ok {
		raw = append(raw, values...)
	} else {
		for _, segment := range asMapSlice(parsed["segments"]) {
			raw = append(raw, asInt(segment["cue_index"]))
		}
	}
	seen := map[int]bool{}
	selected := []int{}
	for _, index := range raw {
		if index < 0 || index >= cueCount || seen[index] {
			continue
		}
		seen[index] = true
		selected = append(selected, index)
	}
	if len(selected) == 0 {
		return nil, fmt.Errorf("AI 未给出有效 cue_indexes")
	}
	return selected, nil
}

func timelineAIRoughCutReplacements(parsed map[string]any, media []timelineMediaRef) map[int]map[string]any {
	validMedia := map[string]bool{}
	for _, item := range media {
		validMedia[item.ID] = true
	}
	result := map[int]map[string]any{}
	for _, item := range asMapSlice(parsed["replacements"]) {
		index := asInt(item["cue_index"])
		mediaID := strings.TrimSpace(asString(item["media_id"]))
		if index < 0 || (mediaID != "" && !validMedia[mediaID]) {
			continue
		}
		result[index] = item
	}
	return result
}

func buildTimelineAIRoughCut(doc timelineDoc, cues []subtitleCue, selection []int, replacements map[int]map[string]any, padding float64, transition string, transitionFrames int, targetDuration float64) (timelineDoc, []map[string]any, []string) {
	fps := doc.Timebase.Num
	if fps <= 0 {
		fps = 30
	}
	den := doc.Timebase.Den
	if den <= 0 {
		den = 1
	}
	framesPerSecond := float64(fps) / float64(den)
	maxFrames := 0
	if targetDuration > 0 {
		maxFrames = int(math.Round(targetDuration * framesPerSecond))
	}
	videoClips := []timelineClip{}
	subtitleClips := []timelineClip{}
	selected := []map[string]any{}
	warnings := []string{}
	cursor := 0
	for _, cueIndex := range selection {
		cue := cues[cueIndex]
		replacement := replacements[cueIndex]
		startSeconds := math.Max(0, cue.Start-padding)
		endSeconds := cue.End + padding
		mediaID := ""
		sourceIn := int(math.Round(startSeconds * framesPerSecond))
		sourceOut := int(math.Round(endSeconds * framesPerSecond))
		if replacement != nil {
			if value := strings.TrimSpace(asString(replacement["media_id"])); value != "" {
				mediaID = value
			}
			if value, ok := replacement["source_in_seconds"]; ok {
				sourceIn = int(math.Round(timelineAINumber(value) * framesPerSecond))
			}
			if value, ok := replacement["source_out_seconds"]; ok {
				sourceOut = int(math.Round(timelineAINumber(value) * framesPerSecond))
			}
		}
		if mediaID == "" {
			if clip, ok := timelineAIClipAt(cues, cueIndex, timelineAIVideoClips(doc)); ok {
				mediaID = clip.MediaID
				offset := int(math.Round((cue.Start - float64(clip.StartFrame)*float64(den)/float64(fps)) * framesPerSecond))
				sourceIn = clip.SourceInFrame + offset - int(math.Round(padding*framesPerSecond))
				sourceOut = clip.SourceInFrame + offset + int(math.Round((cue.End-cue.Start)*framesPerSecond)) + int(math.Round(padding*framesPerSecond))
			}
		}
		if mediaID == "" && len(doc.Media) > 0 {
			mediaID = doc.Media[0].ID
		}
		if mediaID == "" {
			continue
		}
		if sourceIn < 0 {
			sourceIn = 0
		}
		if sourceOut <= sourceIn {
			sourceOut = sourceIn + int(math.Round((cue.End-cue.Start)*framesPerSecond))
		}
		frames := sourceOut - sourceIn
		if frames <= 0 {
			continue
		}
		if maxFrames > 0 && cursor+frames > maxFrames {
			frames = maxFrames - cursor
			if frames <= 0 {
				break
			}
			sourceOut = sourceIn + frames
		}
		clip := timelineClip{ID: fmt.Sprintf("ai-rough-%03d", len(videoClips)+1), MediaID: mediaID, TrackID: "V1", StartFrame: cursor, DurationFrames: frames, SourceInFrame: sourceIn, SourceOutFrame: sourceOut, Speed: 1}
		if transition == "fade" && transitionFrames > 0 {
			used := transitionFrames
			if used > frames/3 {
				used = frames / 3
			}
			if used > 0 {
				if len(videoClips) > 0 {
					clip.TransitionIn = &timelineTransition{Type: "fade", DurationFrames: used}
				}
				if cueIndex != selection[len(selection)-1] {
					clip.TransitionOut = &timelineTransition{Type: "fade", DurationFrames: used}
				}
			}
		}
		videoClips = append(videoClips, clip)
		subtitleClips = append(subtitleClips, timelineClip{ID: fmt.Sprintf("ai-rough-sub-%03d", len(subtitleClips)+1), TrackID: "S1", StartFrame: cursor, DurationFrames: frames, Text: cue.Text})
		selected = append(selected, map[string]any{"cue_index": cueIndex, "text": cue.Text, "media_id": mediaID, "start_frame": cursor, "duration_frames": frames, "transition": transition})
		cursor += frames
	}
	tracks := []timelineTrack{{ID: "V1", Kind: "video", Index: 1, Role: "program", Clips: videoClips}}
	for _, track := range doc.Tracks {
		if track.Kind == "video" || track.Kind == "subtitle" {
			continue
		}
		cloned := track
		cloned.Clips = nil
		for _, clip := range track.Clips {
			if clip.StartFrame >= cursor {
				continue
			}
			next := clip
			if next.StartFrame+next.DurationFrames > cursor {
				next.DurationFrames = cursor - next.StartFrame
				next.SourceOutFrame = next.SourceInFrame + next.DurationFrames
			}
			if next.DurationFrames > 0 {
				cloned.Clips = append(cloned.Clips, next)
			}
		}
		if len(cloned.Clips) > 0 {
			tracks = append(tracks, cloned)
		}
	}
	if len(subtitleClips) > 0 {
		tracks = append(tracks, timelineTrack{ID: "S1", Kind: "subtitle", Index: 1, Role: "caption", Clips: subtitleClips})
	}
	out := timelineDoc{Schema: "himind.timeline.v1", Revision: doc.Revision, Timebase: doc.Timebase, DurationFrames: cursor, Canvas: doc.Canvas, Tracks: tracks, Media: append([]timelineMediaRef(nil), doc.Media...)}
	if targetDuration > 0 && float64(cursor)/framesPerSecond+0.05 < targetDuration {
		warnings = append(warnings, fmt.Sprintf("可用转写片段只够 %.1f 秒，未达到目标 %.1f 秒。", float64(cursor)/framesPerSecond, targetDuration))
	}
	return out, selected, warnings
}

func timelineAIClipAt(cues []subtitleCue, cueIndex int, clips []timelineClip) (timelineClip, bool) {
	if cueIndex < 0 || cueIndex >= len(cues) {
		return timelineClip{}, false
	}
	cue := cues[cueIndex]
	midpoint := (cue.Start + cue.End) / 2
	for _, clip := range clips {
		start := float64(clip.StartFrame)
		end := float64(clip.StartFrame + clip.DurationFrames)
		if midpoint >= start && midpoint < end {
			return clip, true
		}
	}
	return timelineClip{}, false
}

func timelineAINumber(value any) float64 {
	switch typed := value.(type) {
	case float64:
		return typed
	case float32:
		return float64(typed)
	case int:
		return float64(typed)
	case int64:
		return float64(typed)
	case json.Number:
		number, _ := typed.Float64()
		return number
	case string:
		var number float64
		fmt.Sscanf(strings.TrimSpace(typed), "%f", &number)
		return number
	default:
		return 0
	}
}

func timelineAIStringSlice(value any) []string {
	result := []string{}
	switch typed := value.(type) {
	case []any:
		for _, item := range typed {
			if text := strings.TrimSpace(asString(item)); text != "" {
				result = append(result, text)
			}
		}
	case []string:
		result = append(result, typed...)
	case string:
		if text := strings.TrimSpace(typed); text != "" {
			result = append(result, text)
		}
	}
	return result
}
