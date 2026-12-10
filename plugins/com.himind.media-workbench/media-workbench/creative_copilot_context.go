package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"hash/fnv"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"himind-plugin/media-workbench/internal/himindjsonrpc"
)

const (
	creativeCopilotTargetKind       = "media-workbench.copilot"
	creativeCopilotContextSchema    = "himind.media-workbench.copilot-context.v1"
	creativeCopilotProposalSchema   = "himind.media-workbench.copilot-proposal.v1"
	creativeCopilotContextVersionV1 = 1
)

const creativeCopilotProposalInstructions = `先判断用户意图：
- 问候、感谢、闲聊、讨论想法、询问现状、解释概念或征求一般意见时，直接用自然语言回答，不要输出 JSON，也不要生成“建议草稿”或执行计划。
- 只有用户明确要求提出可审阅的创作修改、草稿、检查计划或执行方案时，才返回结构化 proposal。
- 用户意图不明确时，先用自然语言澄清，不生成 proposal。
- 不得直接执行能力、写工程、确认费用或声明已应用。`

var creativeCopilotStages = map[string]string{
	"brief": "需求", "plan": "创意", "board": "分镜", "cut": "剪辑", "review": "审片", "deliver": "导出",
}

var creativeCopilotSelectionKinds = map[string]bool{
	"none": true, "shot": true, "scene": true, "asset": true, "artifact": true, "timeline_clip": true, "timeline_range": true,
}

type creativeCopilotSelector struct {
	Version   int                      `json:"v"`
	Stage     string                   `json:"stage"`
	ProjectID string                   `json:"projectId,omitempty"`
	Selection creativeCopilotSelection `json:"selection"`
}

type creativeCopilotSelection struct {
	Kind     string          `json:"kind"`
	ID       string          `json:"id,omitempty"`
	Revision json.RawMessage `json:"revision,omitempty"`
	Start    *int            `json:"start,omitempty"`
	End      *int            `json:"end,omitempty"`
}

type creativeCopilotTargetIdentity struct {
	CreativeID string
	Selector   creativeCopilotSelector
}

func creativeCopilotContext(workspaceRoot, kind, targetID, targetVersion string) (any, *himindjsonrpc.Error) {
	if kind != creativeCopilotTargetKind {
		return nil, himindjsonrpc.InvalidParams("创作副驾目标类型无效")
	}
	root, err := workspace(workspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	identity, err := decodeCreativeCopilotTargetID(targetID)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	item, err := loadCreative(root, identity.CreativeID)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams("创作稿已移除或无法读取")
	}
	projectItem, err := findCreativeCopilotProject(root, item.ID, identity.Selector.ProjectID)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	timelineItem, err := loadCreativeCopilotTimeline(root, projectItem)
	if err != nil {
		return nil, himindjsonrpc.InternalError("无法读取时间线上下文：" + err.Error())
	}
	selectionLabel, err := creativeCopilotSelectionLabel(item, projectItem, timelineItem, identity.Selector.Selection)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	actualVersion := creativeCopilotTargetVersion(item.ID, item.Revision, projectItem, timelineItem, identity.Selector)
	if targetVersion != "" && targetVersion != actualVersion {
		return nil, himindjsonrpc.InvalidParams("PLUGIN_CONVERSATION_CONTEXT_STALE")
	}
	data := map[string]any{
		"creative": map[string]any{
			"id": item.ID, "revision": item.Revision, "title": item.Title, "goal": asString(item.Brief["goal"]),
			"audience": asString(item.Brief["audience"]), "platform": asString(item.Brief["platform"]),
			"duration_seconds": asInt(item.Brief["duration_seconds"]),
		},
		"stage":     identity.Selector.Stage,
		"selection": creativeCopilotSelectionData(identity.Selector.Selection, selectionLabel),
	}
	if projectItem != nil {
		data["project"] = map[string]any{"id": projectItem.ID, "revision": projectItem.Revision, "name": projectItem.Name}
	} else {
		data["project"] = nil
	}
	if timelineItem != nil {
		data["timeline"] = map[string]any{"revision": timelineItem.Revision, "has_clips": creativeCopilotTimelineHasClips(timelineItem), "duration_frames": timelineItem.DurationFrames}
	} else {
		data["timeline"] = nil
	}
	return map[string]any{
		"schema":                "himind.plugin-conversation.context.v1",
		"target":                map[string]any{"kind": kind, "id": targetID, "version": actualVersion},
		"label":                 item.Title + " · " + creativeCopilotStages[identity.Selector.Stage] + " · " + selectionLabel,
		"data":                  data,
		"proposal_schema":       creativeCopilotProposalSchema,
		"proposal_instructions": creativeCopilotProposalInstructions,
	}, nil
}

func decodeCreativeCopilotTargetID(targetID string) (creativeCopilotTargetIdentity, error) {
	if len(targetID) > 512 {
		return creativeCopilotTargetIdentity{}, fmt.Errorf("创作副驾目标标识过长")
	}
	separator := strings.LastIndex(targetID, "~")
	if separator <= 0 || separator >= len(targetID)-1 {
		return creativeCopilotTargetIdentity{}, fmt.Errorf("创作副驾目标标识无效")
	}
	creativeID := targetID[:separator]
	if !strings.HasPrefix(creativeID, "creative-") || !idPattern.MatchString(creativeID) {
		return creativeCopilotTargetIdentity{}, fmt.Errorf("创作副驾创作稿标识无效")
	}
	raw, err := base64.RawURLEncoding.DecodeString(targetID[separator+1:])
	if err != nil {
		return creativeCopilotTargetIdentity{}, fmt.Errorf("创作副驾上下文编码无效")
	}
	var selector creativeCopilotSelector
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&selector); err != nil {
		return creativeCopilotTargetIdentity{}, fmt.Errorf("创作副驾上下文结构无效")
	}
	if err := validateCreativeCopilotSelector(selector); err != nil {
		return creativeCopilotTargetIdentity{}, err
	}
	return creativeCopilotTargetIdentity{CreativeID: creativeID, Selector: selector}, nil
}

func validateCreativeCopilotSelector(selector creativeCopilotSelector) error {
	if selector.Version != creativeCopilotContextVersionV1 {
		return fmt.Errorf("创作副驾上下文版本不支持")
	}
	if _, ok := creativeCopilotStages[selector.Stage]; !ok {
		return fmt.Errorf("创作副驾阶段无效")
	}
	if selector.ProjectID != "" && !idPattern.MatchString(selector.ProjectID) {
		return fmt.Errorf("创作副驾项目标识无效")
	}
	selection := selector.Selection
	if !creativeCopilotSelectionKinds[selection.Kind] {
		return fmt.Errorf("创作副驾选区类型无效")
	}
	if selection.Kind == "none" {
		if selection.ID != "" || selection.Start != nil || selection.End != nil || len(selection.Revision) > 0 {
			return fmt.Errorf("整稿选区不能携带对象标识")
		}
		return nil
	}
	if strings.TrimSpace(selection.ID) == "" || len(selection.ID) > 128 || strings.ContainsAny(selection.ID, "\r\n\t") {
		return fmt.Errorf("创作副驾选区标识无效")
	}
	if selection.Kind == "timeline_range" {
		if selection.Start == nil || selection.End == nil || *selection.Start < 0 || *selection.End <= *selection.Start {
			return fmt.Errorf("创作副驾时间范围无效")
		}
	}
	return nil
}

func findCreativeCopilotProject(root, creativeID, projectID string) (*project, error) {
	var selected *project
	for _, projectRoot := range discoverProjectRoots(root) {
		entries, err := os.ReadDir(filepath.Join(projectRoot, metadataDir, projectDir))
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return nil, err
		}
		for _, entry := range entries {
			if !entry.IsDir() || (projectID != "" && entry.Name() != projectID) {
				continue
			}
			item, err := loadProject(projectRoot, entry.Name())
			if err != nil || item.SourceCreativeID != creativeID {
				continue
			}
			item.WorkspaceRoot = projectRoot
			if selected == nil || item.Revision > selected.Revision || (item.Revision == selected.Revision && item.UpdatedAt > selected.UpdatedAt) {
				copy := item
				selected = &copy
			}
		}
	}
	if selected == nil {
		if projectID != "" {
			return nil, fmt.Errorf("创作副驾项目不存在或未绑定当前创作稿")
		}
		return nil, nil
	}
	if projectID != "" && selected.ID != projectID {
		return nil, fmt.Errorf("创作副驾项目不存在")
	}
	return selected, nil
}

func loadCreativeCopilotTimeline(root string, item *project) (*timelineDoc, error) {
	if item == nil {
		return nil, nil
	}
	data, err := os.ReadFile(timelineStorePath(root, item.ID))
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var timeline timelineDoc
	if err := json.Unmarshal(data, &timeline); err != nil {
		return nil, err
	}
	return &timeline, nil
}

func creativeCopilotTimelineHasClips(timeline *timelineDoc) bool {
	if timeline == nil {
		return false
	}
	for _, track := range timeline.Tracks {
		if len(track.Clips) > 0 {
			return true
		}
	}
	return false
}

func creativeCopilotSelectionLabel(item creativePackage, projectItem *project, timeline *timelineDoc, selection creativeCopilotSelection) (string, error) {
	switch selection.Kind {
	case "none":
		return "整条创作稿", nil
	case "shot":
		for index, shot := range asAnySlice(item.Storyboard["shots"]) {
			entry := asMap(shot)
			if asString(entry["id"]) == selection.ID {
				label := firstNonEmpty(asString(entry["title"]), asString(entry["visual"]), selection.ID)
				return fmt.Sprintf("镜头 %d · %s", index+1, truncateCopilotText(label, 80)), nil
			}
		}
		return "", fmt.Errorf("创作副驾镜头已变化，请重新选择")
	case "scene":
		for index, scene := range asAnySlice(item.Scenes["items"]) {
			entry := asMap(scene)
			if asString(entry["id"]) == selection.ID {
				label := firstNonEmpty(asString(entry["location"]), asString(entry["intent"]), selection.ID)
				return fmt.Sprintf("场景 %d · %s", index+1, truncateCopilotText(label, 80)), nil
			}
		}
		return "", fmt.Errorf("创作副驾场景已变化，请重新选择")
	case "asset":
		for _, collection := range []map[string]any{item.Assets, item.AssetAnchors} {
			for _, value := range asAnySlice(collection["items"]) {
				entry := asMap(value)
				if asString(entry["id"]) == selection.ID {
					return "素材 · " + truncateCopilotText(firstNonEmpty(asString(entry["name"]), asString(entry["label"]), selection.ID), 80), nil
				}
			}
		}
		return "", fmt.Errorf("创作副驾素材已变化，请重新选择")
	case "artifact":
		if projectItem != nil {
			for _, artifact := range projectArtifacts(projectItem.WorkspaceRoot, projectItem.ID) {
				if artifact.ID == selection.ID {
					return "产物 · " + truncateCopilotText(firstNonEmpty(artifact.Title, artifact.Kind, selection.ID), 80), nil
				}
			}
		}
		return "", fmt.Errorf("创作副驾产物已变化，请重新选择")
	case "timeline_clip":
		if timeline == nil {
			return "", fmt.Errorf("创作副驾时间线尚不可用")
		}
		for _, track := range timeline.Tracks {
			for _, clip := range track.Clips {
				if clip.ID == selection.ID {
					return "时间线片段 · " + truncateCopilotText(firstNonEmpty(clip.Text, clip.ID), 80), nil
				}
			}
		}
		return "", fmt.Errorf("创作副驾时间线片段已变化，请重新选择")
	case "timeline_range":
		if timeline == nil || selection.Start == nil || selection.End == nil || *selection.End > timeline.DurationFrames {
			return "", fmt.Errorf("创作副驾时间线范围已变化，请重新选择")
		}
		return fmt.Sprintf("时间线范围 · %d–%d 帧", *selection.Start, *selection.End), nil
	default:
		return "", fmt.Errorf("创作副驾选区类型无效")
	}
}

func creativeCopilotSelectionData(selection creativeCopilotSelection, label string) map[string]any {
	data := map[string]any{"kind": selection.Kind, "label": label}
	if selection.ID != "" {
		data["id"] = selection.ID
	}
	if len(selection.Revision) > 0 {
		var revision any
		if err := json.Unmarshal(selection.Revision, &revision); err == nil {
			data["revision"] = revision
		}
	}
	if selection.Start != nil {
		data["start"] = *selection.Start
	}
	if selection.End != nil {
		data["end"] = *selection.End
	}
	return data
}

func creativeCopilotTargetVersion(creativeID string, creativeRevision int, projectItem *project, timeline *timelineDoc, selector creativeCopilotSelector) string {
	fingerprint := map[string]any{
		"schema":    creativeCopilotContextSchema,
		"creative":  map[string]any{"id": creativeID, "revision": creativeRevision},
		"project":   nil,
		"timeline":  nil,
		"stage":     selector.Stage,
		"selection": creativeCopilotSelectionIdentity(selector.Selection),
	}
	if projectItem != nil {
		fingerprint["project"] = map[string]any{"id": projectItem.ID, "revision": projectItem.Revision}
	}
	if timeline != nil {
		fingerprint["timeline"] = map[string]any{"revision": timeline.Revision, "hasClips": creativeCopilotTimelineHasClips(timeline)}
	}
	raw, _ := json.Marshal(fingerprint)
	hasher := fnv.New64a()
	_, _ = hasher.Write(raw)
	projectRevision := 0
	if projectItem != nil {
		projectRevision = projectItem.Revision
	}
	timelineRevision := 0
	if timeline != nil {
		timelineRevision = timeline.Revision
	}
	return "r" + strconv.Itoa(creativeRevision) + ":p" + strconv.Itoa(projectRevision) + ":t" + strconv.Itoa(timelineRevision) + ":s" + fmt.Sprintf("%016x", hasher.Sum64())
}

func creativeCopilotSelectionIdentity(selection creativeCopilotSelection) map[string]any {
	if selection.Kind == "none" {
		return map[string]any{"kind": "none"}
	}
	if selection.Kind == "timeline_range" {
		revision := any(0)
		if len(selection.Revision) > 0 {
			var value any
			if json.Unmarshal(selection.Revision, &value) == nil {
				revision = value
			}
		}
		start, end := 0, 0
		if selection.Start != nil {
			start = *selection.Start
		}
		if selection.End != nil {
			end = *selection.End
		}
		return map[string]any{"kind": selection.Kind, "id": selection.ID, "revision": revision, "start": start, "end": end}
	}
	revision := any("")
	if len(selection.Revision) > 0 {
		if json.Unmarshal(selection.Revision, &revision) != nil {
			revision = ""
		}
	}
	return map[string]any{"kind": selection.Kind, "id": selection.ID, "revision": revision}
}

func truncateCopilotText(value string, limit int) string {
	value = strings.TrimSpace(value)
	runes := []rune(value)
	if len(runes) <= limit {
		return value
	}
	return string(runes[:limit]) + "…"
}
