package main

import (
	"encoding/json"
	"fmt"
	"math"
	"strings"

	"himind-plugin/media-workbench/internal/himindjsonrpc"
)

const creativeCodePlanTemplateID = "data-story-3d"

const creativeCodePlanSystemPrompt = `你是 AI 代码动画规划器。只输出一个合法 JSON 对象，不得输出 Markdown、脚本或解释。
首个受控模板固定为 data-story-3d，渲染入口固定为 render.mjs。AI 只能生成模板参数和数据，不得生成或执行任意代码。
输出结构：
{
  "title": "作品标题",
  "intent": "创作目标摘要",
  "brief": {"goal":"目标","audience":"受众","platform":"douyin","duration_seconds":10,"tone":"动效语气"},
  "story": {"logline":"数据故事一句话","synopsis":"叙事结构","theme":"主题"},
  "production": {
    "duration_seconds": 10,
    "unit": "单位",
    "motion": {"entrance":"rise-stagger","camera":"slow-push","highlight":"champion"},
    "data": {
      "title": "屏幕标题",
      "subtitle": "副标题 / 时间",
      "unit": "单位",
      "items": [{"name":"类别","value":92}],
      "source": "数据来源说明"
    }
  },
  "warnings": []
}
items 必须为 3–6 个且 value 为数字；不得虚构真实统计来源。`

func creativeCodePlanCapability(in requestInput) (any, *himindjsonrpc.Error) {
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
	context := map[string]any{"title": item.Title, "revision": item.Revision, "brief": item.Brief, "story": item.Story, "production": item.Production, "template": creativeCodePlanTemplateID, "entry": "render.mjs"}
	contextJSON, _ := json.MarshalIndent(context, "", "  ")
	prompt := fmt.Sprintf("用户创作目标：\n%s\n\n当前创作稿与受控模板上下文：\n%s\n\n请输出可审阅的代码动画参数计划。", instruction, string(contextJSON))
	aiInput := map[string]any{"system": creativeCodePlanSystemPrompt, "prompt": prompt, "max_output_tokens": 3200, "temperature": 0.25, "reasoning_effort": "none"}
	if service := strings.TrimSpace(in.AIService); service != "" {
		aiInput["service"] = service
	}
	if model := strings.TrimSpace(in.Model); model != "" {
		aiInput["model"] = model
	}
	response, err := creativeDraftTextGenerate("media.text.generate", aiInput)
	if err != nil {
		return nil, himindjsonrpc.InternalError("AI 代码动画规划失败：" + err.Error())
	}
	rawText := asString(response["text"])
	parsed, err := characterExtractJSONObject(rawText)
	if err != nil {
		return nil, himindjsonrpc.InternalError(fmt.Sprintf("AI 代码动画 JSON 无法解析：%v（输出 %d 字符）", err, len([]rune(strings.TrimSpace(rawText)))))
	}
	production, warnings, normalizeErr := creativeCodePlanProduction(parsed, item)
	if normalizeErr != nil {
		return map[string]any{"state": "blocked", "blockers": []string{"AI_CODE_PLAN_INVALID"}, "message": normalizeErr.Error()}, nil
	}
	title := firstNonEmpty(asString(parsed["title"]), item.Title)
	brief := asMap(parsed["brief"])
	if len(brief) == 0 {
		brief = map[string]any{"goal": instruction, "platform": "douyin", "duration_seconds": asNumberDefault(production["duration_seconds"], 10)}
	}
	story := asMap(parsed["story"])
	if len(story) == 0 {
		story = map[string]any{"logline": instruction}
	}
	sections := map[string]any{"brief": brief, "story": story, "production": production}
	planID := newID("ai-draft")
	impact := []any{
		map[string]any{"kind": "code", "summary": fmt.Sprintf("%s 模板 · render.mjs 入口", creativeCodePlanTemplateID)},
		map[string]any{"kind": "asset", "summary": fmt.Sprintf("%d 组数据 · %.1f 秒", len(asMapSlice(asMap(production["data"])["items"])), asNumberDefault(production["duration_seconds"], 10))},
	}
	plan := map[string]any{
		"schema": creativeAIDraftSchema, "plan_id": planID, "mode": "code_animation",
		"target":        map[string]any{"kind": "creative", "id": item.ID, "label": title, "section": "production", "ref": ""},
		"base_revision": item.Revision, "intent": firstNonEmpty(asString(parsed["intent"]), instruction),
		"impact": impact, "missing": []any{}, "preview": map[string]any{"sections": sections, "template_id": creativeCodePlanTemplateID, "entry": "render.mjs", "production": production},
		"apply":    map[string]any{"adapter": "creative.ai-draft", "payload": map[string]any{"plan_id": planID}},
		"undo":     map[string]any{"strategy": "creative.revision.restore", "token": fmt.Sprintf("%s:%d", item.ID, item.Revision)},
		"warnings": warnings, "cost_basis": "使用当前对话 AI 路由生成受控模板参数；不执行 AI 代码。",
		"sections": sections, "status": "planned", "created_at": now(), "updated_at": now(),
		"planner": map[string]any{"service": asString(response["service"]), "model": asString(response["model"]), "usage": response["usage"]},
	}
	if err := writeCreativeAIDraft(root, item.ID, planID, plan); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	return map[string]any{"state": "planned", "plan": plan}, nil
}

func creativeCodePlanProduction(parsed map[string]any, item creativePackage) (map[string]any, []string, error) {
	source := asMap(parsed["production"])
	data := asMap(source["data"])
	if len(data) == 0 {
		data = asMap(parsed["data"])
	}
	items := creativeCodePlanItems(data["items"])
	if len(items) < 3 {
		return nil, nil, fmt.Errorf("AI 数据项少于 3 组")
	}
	if len(items) > 6 {
		items = items[:6]
	}
	duration := asNumberDefault(source["duration_seconds"], asNumberDefault(data["duration"], 10))
	if duration < 4 {
		duration = 4
	}
	if duration > 30 {
		duration = 30
	}
	title := firstNonEmpty(asString(data["title"]), asString(parsed["title"]), item.Title)
	subtitle := firstNonEmpty(asString(data["subtitle"]), "3D DATA STORY")
	unit := firstNonEmpty(asString(data["unit"]), asString(source["unit"]), "")
	sourceLabel := strings.TrimSpace(asString(data["source"]))
	warnings := creativeAIDraftStrings(parsed["warnings"])
	if sourceLabel == "" {
		sourceLabel = "AI 草稿 · 使用前请核对数据来源"
		warnings = append(warnings, "未提供数据来源，已标记为待核对。")
	}
	motion := asMap(source["motion"])
	if len(motion) == 0 {
		motion = map[string]any{"entrance": "rise-stagger", "camera": "slow-push", "highlight": "champion"}
	}
	production := map[string]any{
		"mode": "code", "renderer": "browser-code", "style_pack": creativeCodePlanTemplateID, "style_version": "1.0.0",
		"entry": "render.mjs", "duration_seconds": duration, "aspect": "9:16", "platform": "douyin",
		"data":      map[string]any{"title": title, "subtitle": subtitle, "unit": unit, "items": items, "source": sourceLabel, "duration": duration},
		"code":      map[string]any{"template_id": creativeCodePlanTemplateID, "entry": "render.mjs", "contract": "data-story-items.v1"},
		"animation": motion,
	}
	return production, uniqueStrings(warnings), nil
}

func creativeCodePlanItems(value any) []any {
	raw := creativeAIDraftMapSlice(value)
	result := make([]any, 0, len(raw))
	for index, item := range raw {
		name := strings.TrimSpace(asString(item["name"]))
		number, ok := schemaNumber(item["value"])
		if name == "" || !ok || math.IsNaN(number) {
			continue
		}
		result = append(result, map[string]any{"name": name, "value": math.Round(number*100) / 100, "order": index + 1})
	}
	return result
}

func asNumberDefault(value any, fallback float64) float64 {
	if number, ok := schemaNumber(value); ok {
		return number
	}
	return fallback
}
