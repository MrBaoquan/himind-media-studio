package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"mime"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"himind-plugin/media-workbench/internal/himindjsonrpc"
)

const timelineStylePlanSchema = "himind.timeline-style-plan.v1"
const timelineStyleAssetSchema = "himind.timeline-style.v1"

func resolveTimelineStyleEntry(root string, ref creationRef, idOrAlias string) (creationEntry, error) {
	entries, _ := creationCatalog(root)
	if strings.TrimSpace(ref.ID) != "" {
		for _, entry := range entries {
			if entry.creationRef == ref && entry.Kind == "timeline_style" {
				return entry, nil
			}
		}
		return creationEntry{}, fmt.Errorf("未找到固定版本的时间线风格 %s / %s@%s", ref.ID, ref.PackID, ref.Version)
	}
	name := strings.ToLower(strings.TrimSpace(idOrAlias))
	if name == "" {
		return creationEntry{}, fmt.Errorf("请指定时间线风格 ID 或名称")
	}
	for _, entry := range entries {
		if entry.Kind != "timeline_style" {
			continue
		}
		if strings.ToLower(entry.ID) == name || strings.ToLower(entry.Name) == name {
			return entry, nil
		}
		for _, alias := range entry.Aliases {
			if strings.ToLower(strings.TrimSpace(alias)) == name {
				return entry, nil
			}
		}
	}
	return creationEntry{}, fmt.Errorf("未找到时间线风格 %q", idOrAlias)
}

func timelineStylePlanCapability(in requestInput) (any, *himindjsonrpc.Error) {
	root := strings.TrimSpace(in.WorkspaceRoot)
	entry, err := resolveTimelineStyleEntry(root, in.CreationAsset, in.StyleIDOrAlias)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	style := asMap(entry.TimelineStyle)
	if asString(style["schema"]) != timelineStyleAssetSchema {
		return nil, himindjsonrpc.InvalidParams("时间线风格契约无效")
	}
	binding := asMap(style["media_binding"])
	selectionID := firstNonEmpty(strings.TrimSpace(in.SelectionID), asString(binding["selection_id"]))
	if selectionID == "" {
		return nil, himindjsonrpc.InvalidParams("时间线风格没有绑定媒体精选集")
	}
	libraryID := asString(binding["library_id"])
	if libraryID == "" {
		return map[string]any{"state": "blocked", "blockers": []string{"STYLE_SELECTION_NOT_PROMOTED"}, "message": "时间线风格没有绑定已沉淀的精选库。"}, nil
	}
	snapshotAssets := asMapSlice(binding["snapshot_assets"])
	if len(snapshotAssets) == 0 {
		return map[string]any{"state": "blocked", "blockers": []string{"STYLE_SELECTION_SNAPSHOT_EMPTY"}, "message": "时间线风格没有保存精选集快照。"}, nil
	}

	targetDuration := in.TargetDurationSeconds
	if targetDuration <= 0 {
		targetDuration = numberFloat(style["duration_seconds"])
	}
	if targetDuration <= 0 {
		targetDuration = float64(entry.Duration)
	}
	maxDuration := numberFloat(style["max_duration_seconds"])
	if maxDuration <= 0 {
		maxDuration = float64(entry.MaxDuration)
	}
	minDuration := numberFloat(style["min_duration_seconds"])
	if minDuration <= 0 {
		minDuration = float64(entry.MinDuration)
	}
	if targetDuration < minDuration || targetDuration > maxDuration {
		return nil, himindjsonrpc.InvalidParams(fmt.Sprintf("目标时长需在 %.0f–%.0f 秒之间", minDuration, maxDuration))
	}

	selection := map[string]any{"id": selectionID, "name": asString(binding["selection_name"]), "library_id": libraryID}
	mediaAssets := make([]map[string]any, 0, len(snapshotAssets))
	for index, snapshot := range snapshotAssets {
		fixed := asMap(snapshot["fixed_ref"])
		digest := asString(asMap(fixed["content_digest"])["value"])
		if asString(fixed["version_id"]) == "" || digest == "" {
			return map[string]any{"state": "blocked", "blockers": []string{"STYLE_ASSET_REF_MISSING"}, "message": "时间线风格的素材快照缺少固定引用或摘要。"}, nil
		}
		slotID := fmt.Sprintf("video-%02d", index+1)
		mediaAssets = append(mediaAssets, map[string]any{
			"slot_id": slotID, "source_asset_id": asString(fixed["asset_id"]), "selection_asset_id": asString(snapshot["selection_asset_id"]),
			"library_id": libraryID, "title": asString(snapshot["title"]), "kind": "video", "fixed_ref": fixed,
			"source_path": asString(snapshot["source_path"]), "duration_ms": asInt(snapshot["duration_ms"]),
			"width": asInt(snapshot["width"]), "height": asInt(snapshot["height"]), "fps": numberFloat(snapshot["fps"]),
		})
	}
	shotPlan := asMap(style["shot_plan"])
	preferred := numberFloat(shotPlan["preferred_duration_seconds"])
	if preferred <= 0 {
		preferred = 5
	}
	shotCount := int(math.Round(targetDuration / preferred))
	minShots, maxShots := asInt(shotPlan["count_min"]), asInt(shotPlan["count_max"])
	if minShots <= 0 {
		minShots = 3
	}
	if maxShots <= 0 {
		maxShots = 5
	}
	if shotCount < minShots {
		shotCount = minShots
	}
	if shotCount > maxShots {
		shotCount = maxShots
	}
	if shotCount > int(targetDuration*30/60) && shotCount > 2 {
		shotCount = 2
	}
	fps := 30
	totalFrames := int(math.Round(targetDuration * float64(fps)))
	transition := asMap(asMap(style["transitions"])["video"])
	transitionFrames := asInt(transition["duration_frames"])
	if transitionFrames < 2 {
		transitionFrames = 9
	}
	transitionType := firstNonEmpty(asString(transition["type"]), "fade")
	transitionAlignment := firstNonEmpty(asString(transition["alignment"]), "center")
	beforeHandle, afterHandle := transitionFrames/2, transitionFrames-transitionFrames/2

	shots := make([]map[string]any, 0, shotCount)
	videoClips := make([]timelineClip, 0, shotCount)
	offlineClips := make([]timelineClip, 0, shotCount)
	cursor := 0
	for index := 0; index < shotCount; index++ {
		durationFrames := totalFrames / shotCount
		if index < totalFrames%shotCount {
			durationFrames++
		}
		asset := mediaAssets[index%len(mediaAssets)]
		sourceFrames := int(math.Round(float64(asInt(asset["duration_ms"])) * float64(fps) / 1000))
		outgoingHandle := 0
		if index < shotCount-1 {
			outgoingHandle = afterHandle
		}
		maxStart := sourceFrames - durationFrames - outgoingHandle
		if maxStart < beforeHandle {
			return map[string]any{"state": "blocked", "blockers": []string{"STYLE_MEDIA_TOO_SHORT"}, "message": fmt.Sprintf("%s 可用时长不足以生成 %d 帧镜头和柔转场", asString(asset["title"]), durationFrames)}, nil
		}
		offsets := []float64{0.20, 0.36, 0.52, 0.68, 0.78}
		sourceIn := int(math.Round(float64(sourceFrames) * offsets[index%len(offsets)]))
		if sourceIn < beforeHandle {
			sourceIn = beforeHandle
		}
		if sourceIn > maxStart {
			sourceIn = maxStart
		}
		sourceOut := sourceIn + durationFrames + outgoingHandle
		clipID := fmt.Sprintf("style-video-%02d", index+1)
		clip := timelineClip{
			ID: clipID, MediaID: asString(asset["slot_id"]), TrackID: "V1", StartFrame: cursor,
			DurationFrames: durationFrames, SourceInFrame: sourceIn, SourceOutFrame: sourceOut, Speed: 1,
			SourceCreativeID: entry.ID, SourceAssetID: asString(asset["source_asset_id"]),
			Transform: &timelineTransform{Fit: "cover", Scale: 1},
		}
		if index > 0 {
			clip.TransitionIn = &timelineTransition{Type: transitionType, DurationFrames: transitionFrames, Alignment: transitionAlignment, FromClipID: videoClips[index-1].ID}
		}
		videoClips = append(videoClips, clip)
		audioClip := timelineClip{
			ID: fmt.Sprintf("style-original-%02d", index+1), MediaID: asString(asset["slot_id"]), TrackID: "A1",
			StartFrame: cursor, DurationFrames: durationFrames, SourceInFrame: sourceIn, SourceOutFrame: sourceIn + durationFrames,
			Speed: 1, SourceAssetID: asString(asset["source_asset_id"]), VolumeDB: -4,
		}
		fadeFrames := asInt(asMap(style["transitions"])["audio_fade_frames"])
		if fadeFrames <= 0 {
			fadeFrames = 7
		}
		audioClip.TransitionIn = &timelineTransition{Type: "fade", DurationFrames: fadeFrames}
		if index < shotCount-1 {
			audioClip.TransitionOut = &timelineTransition{Type: "fade", DurationFrames: fadeFrames}
		}
		offlineClips = append(offlineClips, audioClip)
		shots = append(shots, map[string]any{
			"order": index + 1, "asset_slot": asString(asset["slot_id"]), "source_asset_id": asString(asset["source_asset_id"]),
			"title": asString(asset["title"]), "start_frame": cursor, "duration_frames": durationFrames,
			"source_in_frame": sourceIn, "source_out_frame": sourceOut,
			"transition_in": clip.TransitionIn,
		})
		cursor += durationFrames
	}

	audioStyle := asMap(style["audio"])
	bgmSnapshot := asMap(audioStyle["bgm_snapshot"])
	var bgmAsset map[string]any
	audioTracks := []timelineTrack{{ID: "A1", Kind: "audio", Index: 2, Role: "original", Name: "课堂原声", VolumeDB: 0, Clips: offlineClips}}
	if len(bgmSnapshot) > 0 {
		fixed := asMap(bgmSnapshot["fixed_ref"])
		durationMS := asInt(bgmSnapshot["duration_ms"])
		if durationMS <= 0 || float64(durationMS)/1000+0.001 < targetDuration {
			return nil, himindjsonrpc.InvalidParams("所选 BGM 不足以覆盖目标时长")
		}
		bgmAsset = map[string]any{
			"slot_id": "bgm-01", "source_asset_id": asString(fixed["asset_id"]), "title": asString(bgmSnapshot["title"]),
			"kind": "audio", "fixed_ref": fixed, "source_path": asString(bgmSnapshot["source_path"]), "duration_ms": durationMS,
		}
		bgmGain := numberFloat(audioStyle["bgm_gain_db"])
		if bgmGain >= 0 {
			bgmGain = -18
		}
		fadeIn, fadeOut := asInt(audioStyle["bgm_fade_in_frames"]), asInt(audioStyle["bgm_fade_out_frames"])
		if fadeIn <= 0 {
			fadeIn = 24
		}
		if fadeOut <= 0 {
			fadeOut = 36
		}
		bgmClip := timelineClip{ID: "style-bgm-01", MediaID: "bgm-01", TrackID: "A2", StartFrame: 0, DurationFrames: totalFrames,
			SourceInFrame: 0, SourceOutFrame: totalFrames + fadeOut, Speed: 1, VolumeDB: bgmGain,
			TransitionIn:  &timelineTransition{Type: "fade", DurationFrames: fadeIn},
			TransitionOut: &timelineTransition{Type: "fade", DurationFrames: fadeOut}}
		audioTracks = append(audioTracks, timelineTrack{ID: "A2", Kind: "audio", Index: 3, Role: "bgm", Name: asString(bgmAsset["title"]), Clips: []timelineClip{bgmClip}})
	}

	captions := asMap(style["captions"])
	title := firstNonEmpty(strings.TrimSpace(in.Title), asString(captions["default_title"]), entry.Name)
	subtitle := firstNonEmpty(strings.TrimSpace(in.Subtitle), asString(asMap(style["cover"])["footer"]), "— 中国舞 —")
	captionEnabled := asBool(captions["enabled"]) && !strings.Contains(in.Instruction, "不要字幕") && !strings.Contains(in.Instruction, "无字幕")
	tracks := []timelineTrack{{ID: "V1", Kind: "video", Index: 1, Role: "program", Clips: videoClips}}
	tracks = append(tracks, audioTracks...)
	if captionEnabled {
		frames := asInt(captions["duration_frames"])
		if frames <= 0 {
			frames = 75
		}
		if frames > totalFrames {
			frames = totalFrames
		}
		x, y := .5, .18
		tracks = append(tracks, timelineTrack{ID: "S1", Kind: "subtitle", Index: 4, Role: "text", Name: "课堂标题", Clips: []timelineClip{{
			ID: "style-caption-01", TrackID: "S1", StartFrame: 0, DurationFrames: frames, Text: title,
			TextStyle: &timelineTextStyle{CaptionAlign: "center", FontFamily: firstNonEmpty(asString(captions["font_family"]), "Microsoft YaHei"), FontSize: numberFloat(captions["font_size"]), Color: firstNonEmpty(asString(captions["color"]), "#EBF7FF"), PositionX: &x, PositionY: &y},
		}}})
	}

	mediaRefs := make([]timelineMediaRef, 0, len(mediaAssets)+1)
	for _, asset := range mediaAssets {
		durationFrames := int(math.Round(float64(asInt(asset["duration_ms"])) * float64(fps) / 1000))
		mediaRefs = append(mediaRefs, timelineMediaRef{
			ID: asString(asset["slot_id"]), Kind: "video", URI: asString(asset["source_path"]),
			SHA256: creationFixedDigest(asMap(asset["fixed_ref"])), DurationFrames: durationFrames,
			VideoDurationSeconds: float64(asInt(asset["duration_ms"])) / 1000,
			Width:                asInt(asset["width"]), Height: asInt(asset["height"]), FPS: strconv.FormatFloat(numberFloat(asset["fps"]), 'f', -1, 64),
			SourceAssetID: asString(asset["source_asset_id"]), ColorSpace: "sdr",
		})
	}
	if bgmAsset != nil {
		mediaRefs = append(mediaRefs, timelineMediaRef{
			ID: "bgm-01", Kind: "audio", URI: asString(bgmAsset["source_path"]), SHA256: creationFixedDigest(asMap(bgmAsset["fixed_ref"])),
			DurationFrames:       int(math.Round(float64(asInt(bgmAsset["duration_ms"])) * float64(fps) / 1000)),
			AudioDurationSeconds: float64(asInt(bgmAsset["duration_ms"])) / 1000,
			SourceAssetID:        asString(bgmAsset["source_asset_id"]),
		})
	}
	timeline := timelineDoc{Schema: "himind.timeline.v1", Revision: 1, Timebase: timelineTimebase{Num: fps, Den: 1}, DurationFrames: totalFrames,
		Canvas: timelineCanvas{Width: 1080, Height: 1920}, Tracks: tracks, Media: mediaRefs,
		Markers: []map[string]any{{"frame": 0, "label": "艺路繁华课堂快剪", "kind": "timeline-style", "style_id": entry.ID, "style_version": entry.Version, "selection_id": selectionID}}}
	if blockers := validateTimeline(timeline); len(blockers) > 0 {
		return map[string]any{"state": "blocked", "blockers": blockers, "message": "风格时间线未通过结构校验。"}, nil
	}

	cardPoints := make([]map[string]any, 0, shotCount)
	for index, shot := range shots {
		cardPoints = append(cardPoints, map[string]any{
			"frame": asInt(shot["start_frame"]), "seconds": float64(asInt(shot["start_frame"])) / float64(fps),
			"shot": index + 1, "label": fmt.Sprintf("第 %d 镜切换", index+1), "reason": firstNonEmpty(asString(shot["title"]), "叙事推进"),
			"transition_frames": map[bool]int{true: transitionFrames, false: 0}[index > 0],
		})
	}
	plan := map[string]any{
		"schema": timelineStylePlanSchema, "target_duration_seconds": targetDuration,
		"style": entry.creationRef, "style_name": entry.Name, "style_version_label": asString(style["version_label"]),
		"selection":    map[string]any{"id": selectionID, "name": asString(selection["name"]), "binding": binding},
		"media_assets": mediaAssets, "bgm": bgmAsset, "shots": shots, "card_points": cardPoints,
		"timeline": timeline, "title": title, "subtitle": subtitle,
		"cover":          map[string]any{"title": title, "detail": subtitle, "strategy": asMap(style["cover"])},
		"golden_samples": style["golden_samples"], "quality_rules": style["quality_rules"],
		"apply": map[string]any{"capability": "media.workbench.timeline.style.apply", "requires_confirmation": true},
	}
	hash, hashErr := timelineStylePlanHash(plan)
	if hashErr != nil {
		return nil, himindjsonrpc.InternalError(hashErr.Error())
	}
	plan["plan_id"] = "style-plan-" + hash[:12]
	plan["plan_sha256"] = hash
	return map[string]any{"state": "ready", "plan": plan}, nil
}

func timelineStyleApplyCapability(in requestInput) (any, *himindjsonrpc.Error) {
	if in.Confirmed == nil || !*in.Confirmed {
		return nil, himindjsonrpc.InvalidParams("应用时间线风格前需要用户确认")
	}
	plan := in.Plan
	if asString(plan["schema"]) != timelineStylePlanSchema {
		return nil, himindjsonrpc.InvalidParams("时间线风格计划无效")
	}
	actualHash, err := timelineStylePlanHash(plan)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	if actualHash != asString(plan["plan_sha256"]) {
		return nil, himindjsonrpc.InvalidParams("时间线风格计划已变化，请重新生成计划")
	}
	styleRef := creationRef{}
	if decodeErr := decodeCreationValue(plan["style"], &styleRef); decodeErr != nil {
		return nil, himindjsonrpc.InvalidParams("计划缺少固定风格版本")
	}
	entry, resolveErr := resolveTimelineStyleEntry(in.WorkspaceRoot, styleRef, "")
	if resolveErr != nil {
		return nil, himindjsonrpc.InvalidParams(resolveErr.Error())
	}
	selection := asMap(plan["selection"])
	binding := asMap(asMap(entry.TimelineStyle)["media_binding"])
	if asString(selection["id"]) != asString(binding["selection_id"]) || asString(selection["name"]) != asString(binding["selection_name"]) {
		return nil, himindjsonrpc.InvalidParams("计划中的媒体精选集与风格版本不一致")
	}
	title := firstNonEmpty(strings.TrimSpace(in.Name), asString(plan["title"]), entry.Name)
	brief := firstNonEmpty(strings.TrimSpace(in.Instruction), "按艺路繁华课堂快剪风格生成短视频。")
	var projectRoot string
	var projectItem project
	if strings.TrimSpace(in.ProjectID) == "" {
		projectName := projectNameWithSuffix(title, time.Now().Format("01021504"))
		created, rpcErr := projectCreate(requestInput{
			WorkspaceRoot: in.WorkspaceRoot, IsolatedProject: true, NamingPolicyVersion: "1", Name: projectName,
			Description: "艺路繁华课堂快剪", CreativeBrief: brief, OpenMode: "source_cut",
		})
		if rpcErr != nil {
			return nil, rpcErr
		}
		payload := created.(map[string]any)
		projectRoot = asString(payload["workspace_root"])
		projectItem, _ = payload["project"].(project)
		if projectRoot == "" {
			return nil, himindjsonrpc.InternalError("创建项目后未返回工程根目录")
		}
	} else {
		root, workspaceErr := workspace(in.WorkspaceRoot)
		if workspaceErr != nil {
			return nil, himindjsonrpc.InvalidParams(workspaceErr.Error())
		}
		loaded, loadErr := loadProject(root, in.ProjectID)
		if loadErr != nil {
			return nil, himindjsonrpc.InvalidParams(loadErr.Error())
		}
		projectRoot, projectItem = root, loaded
	}
	projectItem.Name = title
	projectItem.Description = "艺路繁华课堂快剪"
	projectItem.CreativeBrief = brief
	projectItem.Recipe["duration_seconds"] = numberFloat(plan["target_duration_seconds"])
	projectItem.Recipe["timeline_style"] = entry.TimelineStyle
	projectItem.Recipe["timeline_style_asset"] = entry.creationRef
	projectItem.Recipe["media_selection"] = plan["selection"]
	projectPath := filepath.Join(projectRoot, metadataDir, projectDir, projectItem.ID, "project.json")
	if writeErr := writeJSON(projectPath, projectItem); writeErr != nil {
		return nil, himindjsonrpc.InternalError(writeErr.Error())
	}
	if writeErr := writeJSON(filepath.Join(projectRoot, metadataDir, projectDir, projectItem.ID, "recipe.json"), projectItem.Recipe); writeErr != nil {
		return nil, himindjsonrpc.InternalError(writeErr.Error())
	}

	requests := timelineStyleMaterializationRequests(projectItem.ID, plan)
	if len(in.MaterializedAssets) == 0 {
		return map[string]any{
			"state": "needs_materialization", "project": projectItem, "project_id": projectItem.ID, "workspace_root": projectRoot,
			"materialization_requests": requests,
			"next":                     []string{"对每个请求调用 media-library.asset.materialize", "把回执作为 materialized_assets 再次调用本能力"},
		}, nil
	}
	materials, materialErr := timelineStyleMaterialsFromInput(projectRoot, projectItem.ID, plan, in.MaterializedAssets)
	if materialErr != nil {
		return nil, himindjsonrpc.InvalidParams(materialErr.Error())
	}

	timeline := buildMaterializedTimelineStyle(plan, entry, materials)
	if blockers := validateTimeline(timeline); len(blockers) > 0 {
		return map[string]any{"state": "blocked", "blockers": blockers, "project_id": projectItem.ID, "workspace_root": projectRoot}, nil
	}
	projectItem.Name = title
	projectItem.Description = "艺路繁华课堂快剪"
	projectItem.CreativeBrief = firstNonEmpty(strings.TrimSpace(in.Instruction), "按艺路繁华课堂快剪风格生成短视频。")
	projectItem.Recipe["duration_seconds"] = numberFloat(plan["target_duration_seconds"])
	projectItem.Recipe["timeline_style"] = entry.TimelineStyle
	projectItem.Recipe["timeline_style_asset"] = entry.creationRef
	projectItem.Recipe["media_selection"] = plan["selection"]
	projectPath = filepath.Join(projectRoot, metadataDir, projectDir, projectItem.ID, "project.json")
	if writeErr := writeJSON(projectPath, projectItem); writeErr != nil {
		return nil, himindjsonrpc.InternalError(writeErr.Error())
	}
	if writeErr := writeJSON(filepath.Join(projectRoot, metadataDir, projectDir, projectItem.ID, "recipe.json"), projectItem.Recipe); writeErr != nil {
		return nil, himindjsonrpc.InternalError(writeErr.Error())
	}
	cover := asMap(plan["cover"])
	coverStrategy := asMap(cover["strategy"])
	enabled := true
	mashan := &coverTextOverride{Font: "ma-shan-zheng", FontSize: 92, Color: firstNonEmpty(asString(coverStrategy["title_color"]), "#002FA7"), Bold: &enabled}
	detail := &coverTextOverride{Font: "zcool-xiaowei", FontSize: 40, Color: "#EBF7FF", Outline: &enabled, OutlineWidth: 2, OutlineColor: "#000000"}
	draft := coverDraft{Schema: "himind.cover-draft.v1", Title: asString(cover["title"]), Detail: asString(cover["detail"]),
		Typography: &coverTypography{Title: mashan, Detail: detail}, Ratio: "9:16", Notes: asString(coverStrategy["safe_zone"]), UpdatedAt: now()}
	if writeErr := writeJSON(coverDraftPath(projectRoot, projectItem.ID), draft); writeErr != nil {
		return nil, himindjsonrpc.InternalError(writeErr.Error())
	}
	saved, saveErr := timelineSaveCapability(requestInput{WorkspaceRoot: projectRoot, ProjectID: projectItem.ID, Timeline: timeline, ExpectEmptyTimeline: true})
	if saveErr != nil {
		return nil, saveErr
	}
	if asString(asMap(saved)["state"]) != "ready" {
		return saved, nil
	}
	return map[string]any{
		"state": "ready", "project": projectItem, "project_id": projectItem.ID, "workspace_root": projectRoot,
		"timeline": timeline, "cover_draft": draft, "style": entry.creationRef,
		"next": []string{"读取 timeline QA", "预览时间线", "用户确认后渲染主版本", "从成片首帧生成 1080×1440 封面"},
	}, nil
}

func timelineStyleMaterializationRequests(projectID string, plan map[string]any) []map[string]any {
	assets := append([]map[string]any{}, asMapSlice(plan["media_assets"])...)
	if bgm := asMap(plan["bgm"]); len(bgm) > 0 {
		assets = append(assets, bgm)
	}
	requests := make([]map[string]any, 0, len(assets))
	for _, asset := range assets {
		slotID := asString(asset["slot_id"])
		extension := ".mp4"
		if asString(asset["kind"]) == "audio" {
			extension = ".mp3"
		}
		requests = append(requests, map[string]any{
			"capability": "media-library.asset.materialize", "slot_id": slotID,
			"fixed_ref": asMap(asset["fixed_ref"]), "relative_path": ".himind-media/artifacts/style-" + slotID + extension,
			"consumer": "com.himind.media-workbench", "idempotency_key": projectID + "/style-" + slotID,
			"title": asString(asset["title"]), "kind": asString(asset["kind"]),
		})
	}
	return requests
}

func timelineStyleMaterialsFromInput(root, projectID string, plan map[string]any, input []map[string]any) (map[string]map[string]any, error) {
	provided := map[string]map[string]any{}
	for _, item := range input {
		if slot := asString(item["slot_id"]); slot != "" {
			provided[slot] = item
		}
	}
	assets := append([]map[string]any{}, asMapSlice(plan["media_assets"])...)
	if bgm := asMap(plan["bgm"]); len(bgm) > 0 {
		assets = append(assets, bgm)
	}
	materials := map[string]map[string]any{}
	for _, asset := range assets {
		slotID := asString(asset["slot_id"])
		receipt := provided[slotID]
		if len(receipt) == 0 {
			return nil, fmt.Errorf("缺少 %s 的物化回执", slotID)
		}
		target, err := workspaceFile(root, asString(receipt["path"]))
		if err != nil {
			return nil, fmt.Errorf("%s 物化路径无效：%w", slotID, err)
		}
		actual, err := fileSHA256(target)
		if err != nil {
			return nil, fmt.Errorf("%s 无法读取物化文件：%w", slotID, err)
		}
		expected := creationFixedDigest(asMap(asset["fixed_ref"]))
		if expected == "" || actual != expected || asString(receipt["sha256"]) != expected {
			return nil, fmt.Errorf("%s 物化文件摘要不匹配", slotID)
		}
		kind := firstNonEmpty(asString(asset["kind"]), "video")
		mimeType := mime.TypeByExtension(filepath.Ext(target))
		if mimeType == "" {
			if kind == "audio" {
				mimeType = "audio/mpeg"
			} else {
				mimeType = "video/mp4"
			}
		}
		artifactID := "style-" + slotID
		item, err := makeArtifact(artifactID, mimeType, target, projectID, "media-library", true)
		if err != nil {
			return nil, err
		}
		item.Title = asString(asset["title"])
		item.Role = "source"
		if err := writeArtifactRecord(target+".json", item); err != nil {
			return nil, err
		}
		materials[slotID] = map[string]any{
			"slot_id": slotID, "path": workspaceRelativePath(root, target), "sha256": actual, "title": item.Title,
			"kind": kind, "duration_ms": asInt(asset["duration_ms"]), "width": asInt(asset["width"]),
			"height": asInt(asset["height"]), "fps": numberFloat(asset["fps"]), "source_asset_id": asString(asset["source_asset_id"]),
		}
	}
	return materials, nil
}

func buildMaterializedTimelineStyle(plan map[string]any, entry creationEntry, materials map[string]map[string]any) timelineDoc {
	fps := 30
	totalFrames := int(math.Round(numberFloat(plan["target_duration_seconds"]) * float64(fps)))
	shotRows := asMapSlice(plan["shots"])
	videoClips := make([]timelineClip, 0, len(shotRows))
	originalClips := make([]timelineClip, 0, len(shotRows))
	for index, shot := range shotRows {
		slotID := asString(shot["asset_slot"])
		material := materials[slotID]
		clipID := fmt.Sprintf("style-video-%02d", index+1)
		videoClip := timelineClip{ID: clipID, MediaID: slotID, TrackID: "V1", StartFrame: asInt(shot["start_frame"]),
			DurationFrames: asInt(shot["duration_frames"]), SourceInFrame: asInt(shot["source_in_frame"]),
			SourceOutFrame: asInt(shot["source_out_frame"]), Speed: 1, SourceAssetID: asString(material["source_asset_id"]),
			Transform: &timelineTransform{Fit: "cover", Scale: 1}}
		if transition := asMap(shot["transition_in"]); len(transition) > 0 {
			videoClip.TransitionIn = &timelineTransition{Type: asString(transition["type"]), DurationFrames: asInt(transition["duration_frames"]), Alignment: asString(transition["alignment"]), FromClipID: asString(transition["from_clip_id"])}
			if videoClip.TransitionIn.FromClipID == "" && index > 0 {
				videoClip.TransitionIn.FromClipID = videoClips[index-1].ID
			}
		}
		videoClips = append(videoClips, videoClip)
		audioClip := timelineClip{ID: fmt.Sprintf("style-original-%02d", index+1), MediaID: slotID, TrackID: "A1",
			StartFrame: asInt(shot["start_frame"]), DurationFrames: asInt(shot["duration_frames"]), SourceInFrame: asInt(shot["source_in_frame"]),
			SourceOutFrame: asInt(shot["source_in_frame"]) + asInt(shot["duration_frames"]), Speed: 1,
			SourceAssetID: asString(material["source_asset_id"]), VolumeDB: -4,
			TransitionIn: &timelineTransition{Type: "fade", DurationFrames: 7}}
		if index < len(shotRows)-1 {
			audioClip.TransitionOut = &timelineTransition{Type: "fade", DurationFrames: 7}
		}
		originalClips = append(originalClips, audioClip)
	}
	tracks := []timelineTrack{{ID: "V1", Kind: "video", Index: 1, Role: "program", Clips: videoClips},
		{ID: "A1", Kind: "audio", Index: 2, Role: "original", Name: "课堂原声", Clips: originalClips}}
	if bgm := materials["bgm-01"]; len(bgm) > 0 {
		tracks = append(tracks, timelineTrack{ID: "A2", Kind: "audio", Index: 3, Role: "bgm", Name: asString(bgm["title"]), Clips: []timelineClip{{
			ID: "style-bgm-01", MediaID: "bgm-01", TrackID: "A2", StartFrame: 0, DurationFrames: totalFrames,
			SourceInFrame: 0, SourceOutFrame: totalFrames + 36, Speed: 1, VolumeDB: -18,
			TransitionIn: &timelineTransition{Type: "fade", DurationFrames: 24}, TransitionOut: &timelineTransition{Type: "fade", DurationFrames: 36},
		}}})
	}
	captionStyle := asMap(asMap(entry.TimelineStyle["captions"]))
	title := asString(plan["title"])
	if asBool(captionStyle["enabled"]) && title != "" {
		frames := asInt(captionStyle["duration_frames"])
		if frames <= 0 || frames > totalFrames {
			frames = min(75, totalFrames)
		}
		x, y := .5, .18
		tracks = append(tracks, timelineTrack{ID: "S1", Kind: "subtitle", Index: 4, Role: "text", Name: "课堂标题", Clips: []timelineClip{{
			ID: "style-caption-01", TrackID: "S1", StartFrame: 0, DurationFrames: frames, Text: title,
			TextStyle: &timelineTextStyle{CaptionAlign: "center", FontFamily: firstNonEmpty(asString(captionStyle["font_family"]), "Microsoft YaHei"),
				FontSize: numberFloat(captionStyle["font_size"]), Color: firstNonEmpty(asString(captionStyle["color"]), "#EBF7FF"), PositionX: &x, PositionY: &y},
		}}})
	}
	mediaRefs := make([]timelineMediaRef, 0, len(materials))
	slots := make([]string, 0, len(materials))
	for slotID := range materials {
		slots = append(slots, slotID)
	}
	sort.Strings(slots)
	for _, slotID := range slots {
		material := materials[slotID]
		ref := timelineMediaRef{ID: slotID, Kind: asString(material["kind"]), URI: asString(material["path"]), SHA256: asString(material["sha256"]),
			DurationFrames: int(math.Round(float64(asInt(material["duration_ms"])) * float64(fps) / 1000)),
			SourceAssetID:  asString(material["source_asset_id"])}
		if ref.Kind == "video" {
			ref.VideoDurationSeconds = float64(asInt(material["duration_ms"])) / 1000
			ref.Width, ref.Height = asInt(material["width"]), asInt(material["height"])
			ref.FPS = strconv.FormatFloat(numberFloat(material["fps"]), 'f', -1, 64)
			ref.ColorSpace = "sdr"
		} else {
			ref.AudioDurationSeconds = float64(asInt(material["duration_ms"])) / 1000
		}
		mediaRefs = append(mediaRefs, ref)
	}
	return timelineDoc{Schema: "himind.timeline.v1", Revision: 1, Timebase: timelineTimebase{Num: fps, Den: 1}, DurationFrames: totalFrames,
		Canvas: timelineCanvas{Width: 1080, Height: 1920}, Tracks: tracks, Media: mediaRefs,
		Markers: []map[string]any{{"frame": 0, "label": "艺路繁华课堂快剪", "kind": "timeline-style", "style_id": entry.ID, "style_version": entry.Version, "selection_id": asString(asMap(plan["selection"])["id"])}}}
}

func timelineStylePlanHash(plan map[string]any) (string, error) {
	raw, err := json.Marshal(plan)
	if err != nil {
		return "", err
	}
	var normalized map[string]any
	if err := json.Unmarshal(raw, &normalized); err != nil {
		return "", err
	}
	delete(normalized, "plan_sha256")
	delete(normalized, "plan_id")
	data, err := json.Marshal(normalized)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:]), nil
}

func creationFixedDigest(ref map[string]any) string {
	return asString(asMap(ref["content_digest"])["value"])
}
