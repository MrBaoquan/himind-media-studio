package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"himind-plugin/media-workbench/internal/himindjsonrpc"
)

const creativeAIDraftSchema = "himind.creative-change-plan.v1"

var creativeDraftTextGenerate characterGenerationHostCall = invokeHostCapability

var creativeAIDraftSectionOrder = []string{"brief", "story", "characters", "scenes", "script", "storyboard", "production"}

var creativeAIDraftSectionLabels = map[string]string{
	"brief": "创作需求", "story": "故事", "characters": "角色", "scenes": "场景", "script": "脚本", "storyboard": "分镜", "production": "制作设置",
}

const creativeAIDraftSystemPrompt = `你是 AI 短剧创作规划器。只输出一个合法 JSON 对象，不得输出 Markdown、代码块或解释。
输出结构必须为：
{
  "title": "作品标题",
  "intent": "对用户目标的一句话总结",
  "sections": {
    "brief": {"goal":"创作目标","audience":"受众","platform":"douyin","duration_seconds":45,"tone":"语气","constraints":[],"success_criteria":[]},
    "story": {"logline":"一句话故事","synopsis":"故事梗概","theme":"主题","tone":"语气","world_rules":[],"episode_arc":[]},
    "characters": {"items":[{"id":"char-ai-1","name":"角色名","role":"主角","appearance":"稳定外貌","wardrobe":"服装","consistency_prompt":"固定描述","negative_prompt":"不要出现","status":"draft"}]},
    "scenes": {"items":[{"id":"scene-ai-1","location":"地点","time":"时间","intent":"叙事作用","status":"draft"}]},
    "script": {"logline":"脚本一句话","beats":[{"id":"beat-ai-1","scene_id":"scene-ai-1","duration_seconds":4,"narration":"旁白或台词","on_screen_text":"屏幕文字","visual":"画面动作"}]},
    "storyboard": {"shots":[{"id":"shot-ai-1","beat_id":"beat-ai-1","scene_id":"scene-ai-1","duration_seconds":4,"visual":"构图与动作","prompt":"可直接用于图像/视频生成的提示词","negative_prompt":"避免内容"}]}
  },
  "warnings": []
}
若只要求局部重生成，只返回目标 section，并复用上下文中已有的 beat_id、scene_id 或对象 id。不得虚构外部事实；信息不足时写入 warnings。`

func creativeAIDraftPlan(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	item, err := loadCreative(root, in.CreativeID)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	instruction := strings.TrimSpace(firstNonEmpty(in.Instruction, in.Prompt))
	if instruction == "" {
		return nil, himindjsonrpc.InvalidParams("instruction is required")
	}
	section := strings.ToLower(strings.TrimSpace(in.Section))
	if section == "" {
		section = "full"
	}
	if section != "full" && !creativeAIDraftSectionSupported(section) {
		return nil, himindjsonrpc.InvalidParams("unsupported creative draft section: " + section)
	}
	contextPayload := creativeAIDraftContext(item, section, strings.TrimSpace(in.TargetRef))
	contextJSON, _ := json.MarshalIndent(contextPayload, "", "  ")
	prompt := fmt.Sprintf("用户目标：\n%s\n\n目标范围：%s\n目标对象：%s\n\n当前创作稿上下文：\n%s\n\n请生成可供人工审阅的短剧草稿。", instruction, section, strings.TrimSpace(in.TargetRef), string(contextJSON))
	response, err := creativeDraftTextGenerate("media.text.generate", map[string]any{
		"system": creativeAIDraftSystemPrompt, "prompt": prompt,
		"max_output_tokens": 8000, "temperature": 0.25, "reasoning_effort": "none",
	})
	if err != nil {
		return nil, himindjsonrpc.InternalError("AI 创作草稿规划失败：" + err.Error())
	}
	rawText := asString(response["text"])
	parsed, err := characterExtractJSONObject(rawText)
	if err != nil {
		return nil, himindjsonrpc.InternalError(fmt.Sprintf("AI JSON 无法解析：%v（输出 %d 字符）", err, len([]rune(strings.TrimSpace(rawText)))))
	}
	rawSections := creativeAIDraftRawSections(parsed, section)
	sections, sectionErr := creativeAIDraftNormalizeSections(rawSections, section, item)
	if sectionErr != nil {
		return nil, himindjsonrpc.InvalidParams(sectionErr.Error())
	}
	planID := newID("ai-draft")
	targetLabel := item.Title
	if in.TargetRef != "" {
		targetLabel += " · " + in.TargetRef
	}
	warnings := anyStrings(asStringSlice(parsed["warnings"]))
	impact := creativeAIDraftImpact(sections)
	plan := map[string]any{
		"schema": creativeAIDraftSchema, "plan_id": planID, "mode": "drama",
		"target":        map[string]any{"kind": "creative", "id": item.ID, "label": targetLabel, "section": section, "ref": strings.TrimSpace(in.TargetRef)},
		"base_revision": item.Revision, "intent": firstNonEmpty(asString(parsed["intent"]), instruction),
		"impact": impact, "missing": []any{}, "preview": map[string]any{"sections": sections},
		"apply":    map[string]any{"adapter": "creative.ai-draft", "payload": map[string]any{"plan_id": planID}},
		"undo":     map[string]any{"strategy": "creative.revision.restore", "token": fmt.Sprintf("%s:%d", item.ID, item.Revision)},
		"warnings": warnings, "cost_basis": "使用当前对话 AI 路由生成文本草稿；应用只写本地创作稿。",
		"sections": sections, "status": "planned", "created_at": now(), "updated_at": now(),
		"planner": map[string]any{"service": asString(response["service"]), "model": asString(response["model"]), "usage": response["usage"]},
	}
	if err := writeCreativeAIDraft(root, item.ID, planID, plan); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	return map[string]any{"state": "planned", "plan": plan}, nil
}

func creativeAIDraftApply(in requestInput) (any, *himindjsonrpc.Error) {
	if in.Confirmed == nil || !*in.Confirmed {
		return nil, himindjsonrpc.InvalidParams("confirmed=true is required")
	}
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	plan, err := loadCreativeAIDraft(root, in.CreativeID, in.PlanID)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	if asString(plan["status"]) != "planned" {
		return nil, himindjsonrpc.InvalidParams("creative AI draft is not planned")
	}
	item, err := loadCreative(root, in.CreativeID)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	if err := ensureCreativeSnapshot(root, item.ID, in.ExpectedUpdatedAt); err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	if asInt(plan["base_revision"]) != item.Revision {
		return nil, himindjsonrpc.InvalidParams("creative AI draft base revision is stale")
	}
	sections := asMap(plan["sections"])
	if len(sections) == 0 {
		return nil, himindjsonrpc.InvalidParams("creative AI draft sections are empty")
	}
	if err := creativeAIDraftApplySections(&item, sections); err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	item.Version = creativePackageVersion
	item.Revision++
	item.Status = "draft"
	item.Approval = map[string]any{"approved_revision": 0}
	if err := writeCreative(root, &item); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	plan["status"] = "applied"
	plan["applied_revision"] = item.Revision
	plan["applied_at"] = now()
	plan["updated_at"] = now()
	if err := writeCreativeAIDraft(root, item.ID, in.PlanID, plan); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	issues := validateCreative(root, item)
	return map[string]any{"state": "applied", "creative": item, "validation": map[string]any{"valid": len(issues) == 0, "issues": issues}, "plan": plan}, nil
}

func creativeAIDraftUndo(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	plan, err := loadCreativeAIDraft(root, in.CreativeID, in.PlanID)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	if asString(plan["status"]) != "applied" {
		return nil, himindjsonrpc.InvalidParams("creative AI draft is not applied")
	}
	current, err := loadCreative(root, in.CreativeID)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	if err := ensureCreativeSnapshot(root, current.ID, in.ExpectedUpdatedAt); err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	appliedRevision := asInt(plan["applied_revision"])
	if appliedRevision != current.Revision {
		return nil, himindjsonrpc.InvalidParams("creative AI draft is no longer the latest revision")
	}
	baseRevision := asInt(plan["base_revision"])
	if baseRevision < 1 {
		return nil, himindjsonrpc.InvalidParams("creative AI draft has no restorable base revision")
	}
	var restored creativePackage
	revisionPath := filepath.Join(creativeRoot(root, current.ID), "revisions", fmt.Sprintf("r%04d.json", baseRevision))
	if err := readJSON(revisionPath, &restored); err != nil {
		return nil, himindjsonrpc.InternalError("读取 AI 草稿前版本失败：" + err.Error())
	}
	restored.ID = current.ID
	restored.CreatedAt = current.CreatedAt
	restored.Revision = current.Revision + 1
	restored.Status = "draft"
	restored.Approval = map[string]any{"approved_revision": 0}
	normalizeCreativeDefaults(&restored)
	if err := writeCreative(root, &restored); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	plan["status"] = "undone"
	plan["undone_revision"] = restored.Revision
	plan["undone_at"] = now()
	plan["updated_at"] = now()
	if err := writeCreativeAIDraft(root, current.ID, in.PlanID, plan); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	return map[string]any{"state": "undone", "creative": restored, "plan": plan}, nil
}

func creativeAIDraftSectionSupported(section string) bool {
	for _, candidate := range creativeAIDraftSectionOrder {
		if section == candidate {
			return true
		}
	}
	return false
}

func creativeAIDraftContext(item creativePackage, section, targetRef string) map[string]any {
	return map[string]any{
		"title": item.Title, "revision": item.Revision, "requested_section": section, "target_ref": targetRef,
		"brief": item.Brief, "story": item.Story, "characters": item.Characters, "scenes": item.Scenes, "script": item.Script, "storyboard": item.Storyboard,
	}
}

func creativeAIDraftRawSections(parsed map[string]any, section string) map[string]any {
	raw := asMap(parsed["sections"])
	if len(raw) == 0 {
		raw = parsed
	}
	if section == "full" {
		return raw
	}
	value, ok := raw[section]
	if !ok {
		value, ok = parsed[section]
	}
	if !ok {
		return map[string]any{}
	}
	return map[string]any{section: value}
}

func creativeAIDraftNormalizeSections(raw map[string]any, requested string, existing creativePackage) (map[string]any, error) {
	sections := map[string]any{}
	for _, section := range creativeAIDraftSectionOrder {
		if requested != "full" && requested != section {
			continue
		}
		value, ok := raw[section]
		if !ok {
			if requested == section {
				return nil, fmt.Errorf("AI 返回缺少 %s 分区", section)
			}
			continue
		}
		normalized, err := creativeAIDraftNormalizeSection(section, value)
		if err != nil {
			return nil, err
		}
		sections[section] = normalized
	}
	if requested == "full" {
		for _, required := range []string{"brief", "characters", "script", "storyboard"} {
			if _, ok := sections[required]; !ok {
				return nil, fmt.Errorf("AI 返回缺少必需分区：%s", required)
			}
		}
	}
	if len(sections) == 0 {
		return nil, fmt.Errorf("AI 没有返回可应用的草稿分区")
	}
	if requested == "brief" {
		if brief := asMap(sections["brief"]); brief != nil && asString(brief["title"]) == "" {
			brief["title"] = existing.Title
		}
	}
	return sections, nil
}

func creativeAIDraftNormalizeSection(section string, value any) (map[string]any, error) {
	raw := asMap(value)
	if raw == nil {
		return nil, fmt.Errorf("%s 分区必须是对象", section)
	}
	switch section {
	case "brief":
		return raw, nil
	case "story":
		return raw, nil
	case "characters":
		items := creativeAIDraftItems(raw, "characters", "char", func(item map[string]any, index int) {
			if asString(item["name"]) == "" {
				item["name"] = fmt.Sprintf("角色 %d", index+1)
			}
			if asString(item["role"]) == "" {
				item["role"] = "角色"
			}
			if asString(item["status"]) == "" {
				item["status"] = "draft"
			}
		})
		return map[string]any{"items": items}, nil
	case "scenes":
		items := creativeAIDraftItems(raw, "scenes", "scene", func(item map[string]any, index int) {
			if asString(item["location"]) == "" {
				item["location"] = fmt.Sprintf("场景 %d", index+1)
			}
			if asString(item["status"]) == "" {
				item["status"] = "draft"
			}
		})
		return map[string]any{"items": items}, nil
	case "script":
		beats := creativeAIDraftItems(raw, "beats", "beat", func(item map[string]any, index int) {
			if asInt(item["duration_seconds"]) <= 0 {
				item["duration_seconds"] = 4
			}
			if asString(item["narration"]) == "" && asString(item["on_screen_text"]) == "" {
				item["narration"] = fmt.Sprintf("第 %d 段", index+1)
			}
		})
		if asString(raw["logline"]) == "" {
			raw["logline"] = firstNonEmpty(asString(raw["intent"]), "AI 草稿")
		}
		raw["beats"] = beats
		return raw, nil
	case "storyboard":
		shots := creativeAIDraftItems(raw, "shots", "shot", func(item map[string]any, index int) {
			if asInt(item["duration_seconds"]) <= 0 {
				item["duration_seconds"] = 4
			}
			if asString(item["visual"]) == "" {
				item["visual"] = fmt.Sprintf("镜头 %d", index+1)
			}
			if asString(item["prompt"]) == "" {
				item["prompt"] = asString(item["visual"])
			}
			if asString(item["beat_id"]) == "" {
				item["beat_id"] = fmt.Sprintf("beat-ai-%d", index+1)
			}
		})
		return map[string]any{"shots": shots}, nil
	case "production":
		return raw, nil
	default:
		return nil, fmt.Errorf("unsupported creative draft section: %s", section)
	}
}

func creativeAIDraftItems(raw map[string]any, key, prefix string, normalize func(map[string]any, int)) []any {
	items := creativeAIDraftMapSlice(raw[key])
	if len(items) == 0 && key == "characters" {
		items = creativeAIDraftMapSlice(raw["items"])
	}
	if len(items) == 0 && key == "scenes" {
		items = creativeAIDraftMapSlice(raw["items"])
	}
	result := make([]any, 0, len(items))
	for index, item := range items {
		cloned, _ := cloneMap(item)
		if cloned == nil {
			cloned = map[string]any{}
		}
		if asString(cloned["id"]) == "" {
			cloned["id"] = fmt.Sprintf("%s-ai-%d", prefix, index+1)
		}
		normalize(cloned, index)
		result = append(result, cloned)
	}
	return result
}

func creativeAIDraftMapSlice(value any) []map[string]any {
	switch typed := value.(type) {
	case []any:
		result := make([]map[string]any, 0, len(typed))
		for _, item := range typed {
			if mapped := asMap(item); mapped != nil {
				result = append(result, mapped)
			}
		}
		return result
	case []map[string]any:
		return typed
	case map[string]any:
		return asMapSlice(typed["items"])
	default:
		return nil
	}
}

func creativeAIDraftImpact(sections map[string]any) []any {
	keys := make([]string, 0, len(sections))
	for key := range sections {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	impact := make([]any, 0, len(keys))
	for _, key := range keys {
		summary := "已生成草稿"
		value := asMap(sections[key])
		switch key {
		case "characters":
			summary = fmt.Sprintf("%d 个角色", len(creativeAIDraftMapSlice(value["items"])))
		case "scenes":
			summary = fmt.Sprintf("%d 个场景", len(creativeAIDraftMapSlice(value["items"])))
		case "script":
			summary = fmt.Sprintf("%d 段脚本", len(creativeAIDraftMapSlice(value["beats"])))
		case "storyboard":
			summary = fmt.Sprintf("%d 个分镜", len(creativeAIDraftMapSlice(value["shots"])))
		case "production":
			summary = firstNonEmpty(asString(value["style_pack"]), "制作设置")
		}
		impact = append(impact, map[string]any{"kind": key, "summary": creativeAIDraftSectionLabels[key] + " · " + summary})
	}
	return impact
}

func creativeAIDraftApplySections(item *creativePackage, sections map[string]any) error {
	for section, raw := range sections {
		if !creativeAIDraftSectionSupported(section) {
			return fmt.Errorf("不支持的 AI 草稿分区：%s", section)
		}
		value := asMap(raw)
		if value == nil {
			return fmt.Errorf("%s 分区必须是对象", section)
		}
		cloned, _ := cloneMap(value)
		switch section {
		case "brief":
			item.Brief = cloned
		case "story":
			item.Story = cloned
		case "characters":
			item.Characters = cloned
		case "scenes":
			item.Scenes = cloned
		case "script":
			item.Script = cloned
		case "storyboard":
			item.Storyboard = cloned
		case "production":
			item.Production = cloned
		}
	}
	return nil
}

func creativeAIDraftPath(root, creativeID, planID string) (string, error) {
	if !strings.HasPrefix(planID, "ai-draft-") || !idPattern.MatchString(planID) {
		return "", fmt.Errorf("invalid AI draft plan_id")
	}
	return filepath.Join(creativeRoot(root, creativeID), "ai-drafts", planID+".json"), nil
}

func writeCreativeAIDraft(root, creativeID, planID string, plan map[string]any) error {
	path, err := creativeAIDraftPath(root, creativeID, planID)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	return writeJSON(path, plan)
}

func loadCreativeAIDraft(root, creativeID, planID string) (map[string]any, error) {
	path, err := creativeAIDraftPath(root, creativeID, planID)
	if err != nil {
		return nil, err
	}
	var plan map[string]any
	if err := readJSON(path, &plan); err != nil {
		return nil, fmt.Errorf("creative AI draft not found")
	}
	if asString(plan["schema"]) != creativeAIDraftSchema {
		return nil, fmt.Errorf("unsupported creative AI draft schema")
	}
	return plan, nil
}

func creativeAIDraftStrings(value any) []string {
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
	return uniqueStrings(result)
}
