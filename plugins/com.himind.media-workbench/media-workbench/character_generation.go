package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"himind-plugin/media-workbench/internal/himindjsonrpc"
)

const characterGenerationSchema = "himind.video.character-generation.v1"
const characterGenerationDir = "generations"

const characterBlueprintSystemPrompt = `你是影视与短视频创作中的角色设定导演。你的任务是把创作者的一句话意图、参考素材和已有角色档案，整理成可执行、可审阅的角色蓝图。只返回合法 JSON，不要 Markdown，不要解释。不得替用户确认版权或商业授权；许可字段只能是建议。`

type characterGenerationHostCall func(string, map[string]any) (map[string]any, error)

var (
	characterGenerationMu       sync.Mutex
	characterTextGenerate       characterGenerationHostCall = invokeHostCapability
	characterImageGenerateCall  characterGenerationHostCall = invokeHostCapability
	characterVisionDescribeCall characterGenerationHostCall = invokeHostCapability
	characterGenerationLauncher                             = func(root, generationID string) {
		if err := runCharacterGeneration(root, generationID); err != nil {
			_ = characterGenerationUpdate(root, generationID, func(document map[string]any) {
				document["status"] = "failed"
				document["error"] = err.Error()
			})
		}
	}
)

func characterGenerationRoot(root string) string {
	return filepath.Join(characterLibraryRoot(root), characterGenerationDir)
}

func characterGenerationFile(root, id string) string {
	return filepath.Join(characterGenerationRoot(root), id+".json")
}

func loadCharacterGeneration(root, id string) (map[string]any, error) {
	id = strings.TrimSpace(id)
	if !idPattern.MatchString(id) {
		return nil, fmt.Errorf("generation_id must be a stable ASCII id")
	}
	var document map[string]any
	if err := readJSON(characterGenerationFile(root, id), &document); err != nil {
		return nil, err
	}
	normalizeCharacterGeneration(document)
	return document, nil
}

func writeCharacterGeneration(root string, document map[string]any) error {
	document["updated_at"] = now()
	normalizeCharacterGeneration(document)
	if err := os.MkdirAll(characterGenerationRoot(root), 0o755); err != nil {
		return err
	}
	return writeJSON(characterGenerationFile(root, asString(document["generation_id"])), document)
}

func normalizeCharacterGeneration(document map[string]any) {
	if document == nil {
		return
	}
	if asString(document["schema"]) == "" {
		document["schema"] = characterGenerationSchema
	}
	if asString(document["status"]) == "" {
		document["status"] = "planned"
	}
	if asString(document["mode"]) == "" {
		document["mode"] = "blueprint"
	}
	if asString(document["created_at"]) == "" {
		document["created_at"] = now()
	}
	if asString(document["updated_at"]) == "" {
		document["updated_at"] = document["created_at"]
	}
	if _, ok := document["views"]; !ok || document["views"] == nil {
		document["views"] = []any{}
	}
	if _, ok := document["target_views"]; !ok || document["target_views"] == nil {
		document["target_views"] = anyStrings(characterRequiredViews)
	}
	if _, ok := document["compiled_prompts"]; !ok || document["compiled_prompts"] == nil {
		document["compiled_prompts"] = map[string]any{}
	}
	if _, ok := document["reference_assets"]; !ok || document["reference_assets"] == nil {
		document["reference_assets"] = []any{}
	}
	if _, ok := document["reference_analysis"]; !ok || document["reference_analysis"] == nil {
		document["reference_analysis"] = []any{}
	}
	document["summary"] = characterGenerationSummary(document)
}

func characterGenerationSummary(document map[string]any) map[string]any {
	views := asMapSlice(document["views"])
	ready := 0
	failed := 0
	running := 0
	accepted := 0
	review := 0
	for _, view := range views {
		switch asString(view["status"]) {
		case "ready":
			ready++
		case "failed":
			failed++
		case "running", "queued":
			running++
		case "accepted":
			accepted++
		case "needs_review":
			review++
		}
	}
	state := "empty"
	if len(views) > 0 {
		state = "needs_review"
	}
	if running > 0 || asString(document["status"]) == "running" {
		state = "running"
	} else if len(views) > 0 && failed == len(views) {
		state = "failed"
	} else if accepted > 0 && ready == 0 && running == 0 {
		state = "adopted"
	}
	return map[string]any{
		"state": state, "total": len(views), "ready": ready, "needs_review": review,
		"running": running, "failed": failed, "accepted": accepted,
	}
}

func characterGenerationPublic(root string, document map[string]any) map[string]any {
	copy := cloneMapAny(document)
	copy["summary"] = characterGenerationSummary(document)
	return copy
}

func characterGenerationUpdate(root, id string, mutate func(map[string]any)) error {
	characterGenerationMu.Lock()
	defer characterGenerationMu.Unlock()
	document, err := loadCharacterGeneration(root, id)
	if err != nil {
		return err
	}
	mutate(document)
	return writeCharacterGeneration(root, document)
}

func characterGenerationViewsByTarget(document map[string]any) map[string]map[string]any {
	result := map[string]map[string]any{}
	for _, view := range asMapSlice(document["views"]) {
		name := characterLibraryNormalizeViewName(asString(view["view"]))
		if name != "" {
			result[name] = view
		}
	}
	return result
}

func characterGenerationTargetViews(raw []string, fallback []string) []string {
	seen := map[string]bool{}
	result := make([]string, 0)
	values := append([]string{}, raw...)
	if len(values) == 0 {
		values = append(values, fallback...)
	}
	for _, value := range values {
		view := characterLibraryNormalizeViewName(value)
		if view == "" || seen[view] || !characterKnownViews[view] {
			continue
		}
		seen[view] = true
		result = append(result, view)
	}
	if len(result) == 0 {
		for _, view := range characterRequiredViews {
			if !seen[view] {
				seen[view] = true
				result = append(result, view)
			}
		}
	}
	return result
}

func characterGenerationOutputDir(root, generationID string) string {
	return filepath.Join(characterLibraryRoot(root), "generated", generationID)
}

func characterReferencePaths(root string, values []string) ([]string, []string) {
	assets := workspaceCharacterAssetIndex(root)
	result := make([]string, 0)
	issues := make([]string, 0)
	seen := map[string]bool{}
	for _, raw := range values {
		value := strings.TrimSpace(raw)
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		if asset := assets[value]; asset != nil {
			value = characterAssetPath(asset)
		}
		if strings.HasPrefix(value, "media:") {
			result = append(result, value)
			continue
		}
		absolute, err := workspaceFile(root, value)
		if err != nil {
			issues = append(issues, fmt.Sprintf("%s：%v", raw, err))
			continue
		}
		info, err := os.Stat(absolute)
		if err != nil || info.IsDir() {
			issues = append(issues, fmt.Sprintf("%s：参考素材不可用", raw))
			continue
		}
		result = append(result, absolute)
	}
	return result, issues
}

func characterReferenceAnalysis(root string, values []string) ([]map[string]any, []string) {
	paths, issues := characterReferencePaths(root, values)
	analysis := make([]map[string]any, 0, len(paths))
	for _, path := range paths {
		if strings.HasPrefix(path, "media:") {
			analysis = append(analysis, map[string]any{"path": path, "state": "unresolved", "summary": "媒体库引用未在本次分析中展开"})
			continue
		}
		result, err := characterVisionDescribeCall("media.ai.describe", map[string]any{
			"path": path, "profile": "full", "max_edge": 768, "max_output_tokens": 500,
			"prompt": "准确描述这张角色参考图中的角色外观、脸型、发型、体型、服装、配色、画风和辨识特征。不要猜测真实身份，不评价美丑。用简洁中文输出。",
		})
		if err != nil {
			issues = append(issues, "参考图分析失败："+err.Error())
			analysis = append(analysis, map[string]any{"path": path, "state": "failed", "error": err.Error()})
			continue
		}
		analysis = append(analysis, map[string]any{"path": path, "state": "ready", "summary": asString(result["text"]), "model": asString(result["model"])})
	}
	return analysis, issues
}
func characterGenerationPrompt(instruction string, existing map[string]any, analysis []map[string]any, targetViews []string, mode string) string {
	payload := map[string]any{"creator_instruction": instruction, "generation_mode": mode, "target_views": targetViews, "existing_character": nil, "reference_analysis": analysis}
	if existing != nil {
		payload["existing_character"] = map[string]any{
			"id": asString(existing["id"]), "name": asString(existing["name"]), "role": asString(existing["role"]),
			"appearance": asString(existing["appearance"]), "wardrobe": asString(existing["wardrobe"]),
			"personality": existing["personality"], "consistency_prompt": asString(existing["consistency_prompt"]),
			"negative_prompt": asString(existing["negative_prompt"]), "license": asMap(existing["license"]),
			"voice_profile": asMap(existing["voice_profile"]), "views": asMapSlice(existing["views"]),
		}
	}
	raw, _ := json.Marshal(payload)
	return `请根据以下创作输入生成角色蓝图。输入：` + string(raw) + `

必须只返回一个 JSON 对象，结构如下：
{
  "name": "角色名",
  "role": "主角/反派/配角等",
  "logline": "一句话角色核心",
  "appearance": "稳定外观描述",
  "face": "脸型、五官与年龄感",
  "hair": "发型与发色",
  "body": "体型与姿态",
  "wardrobe": "默认服装与材质配色",
  "palette": ["主色", "辅色"],
  "personality": ["性格关键词"],
  "visual_style": "适合的画风与镜头语言",
  "consistency_prompt": "跨镜头保持一致的正向约束",
  "negative_prompt": "必须避免的漂移、变脸、多余肢体、文字水印等",
  "voice_suggestion": {"tone": "音色", "pace": "语速节奏", "reference": "声音参考方向", "reason": "为什么适合"},
  "license_suggestion": {"type": "original/unknown", "commercial_use": false, "notes": "只给建议，必须由用户确认权利与商用边界"},
  "tags": ["标签"],
  "view_directions": {
    "front": "正面标准视图动作与构图",
    "three_quarter": "三分之四侧标准视图动作与构图",
    "side": "侧面标准视图动作与构图",
    "back": "背面标准视图动作与构图"
  }
}

要求：
1. 外观、脸部、发型、体型、服装必须足够具体，后续每个视图都用同一套身份锁。
2. 标准视图是角色设定图，不是剧情海报；使用中性站姿、纯净或简洁背景、完整头到脚。
3. 如果输入包含已有角色或修改意见，只做用户要求的局部变化，未提及的身份特征保持一致。
4. 许可只能输出建议，绝不能声称已获得版权或商业授权。`
}

func characterExtractJSONObject(text string) (map[string]any, error) {
	trimmed := strings.TrimSpace(text)
	trimmed = strings.TrimPrefix(trimmed, "```json")
	trimmed = strings.TrimPrefix(trimmed, "```")
	trimmed = strings.TrimSuffix(trimmed, "```")
	start := strings.Index(trimmed, "{")
	end := strings.LastIndex(trimmed, "}")
	if start < 0 || end <= start {
		return nil, fmt.Errorf("AI 未返回 JSON 对象")
	}
	var value map[string]any
	if err := json.Unmarshal([]byte(trimmed[start:end+1]), &value); err != nil {
		return nil, fmt.Errorf("AI JSON 无法解析：%w", err)
	}
	return value, nil
}

func characterNormalizeBlueprint(raw map[string]any, instruction string) map[string]any {
	blueprint := cloneMapAny(raw)
	for _, key := range []string{"name", "role", "logline", "appearance", "face", "hair", "body", "wardrobe", "visual_style", "consistency_prompt", "negative_prompt"} {
		blueprint[key] = strings.TrimSpace(asString(blueprint[key]))
	}
	blueprint["palette"] = uniqueStrings(asStringSlice(blueprint["palette"]))
	blueprint["personality"] = uniqueStrings(asStringSlice(blueprint["personality"]))
	blueprint["tags"] = uniqueStrings(asStringSlice(blueprint["tags"]))
	if asString(blueprint["name"]) == "" {
		blueprint["name"] = "未命名角色"
	}
	if asString(blueprint["appearance"]) == "" {
		blueprint["appearance"] = instruction
	}
	if asString(blueprint["consistency_prompt"]) == "" {
		blueprint["consistency_prompt"] = firstNonEmpty(asString(blueprint["appearance"]), instruction)
	}
	if asString(blueprint["negative_prompt"]) == "" {
		blueprint["negative_prompt"] = "变脸、身份漂移、五官不一致、发型变化、服装变化、多余肢体、变形手部、文字、水印、低清晰度"
	}
	voice := asMap(blueprint["voice_suggestion"])
	if len(voice) == 0 {
		blueprint["voice_suggestion"] = map[string]any{}
	}
	license := asMap(blueprint["license_suggestion"])
	blueprint["license_suggestion"] = map[string]any{
		"type": firstNonEmpty(asString(license["type"]), "unknown"), "commercial_use": false,
		"notes": firstNonEmpty(asString(license["notes"]), "AI 建议不构成权利确认；采用前需由用户确认来源、许可和商用边界。"),
	}
	directions := asMap(blueprint["view_directions"])
	if len(directions) == 0 {
		blueprint["view_directions"] = map[string]any{}
	}
	return blueprint
}

func characterCompiledViewPrompts(blueprint map[string]any) map[string]any {
	identity := strings.Join([]string{
		"外观：" + asString(blueprint["appearance"]), "脸型与五官：" + asString(blueprint["face"]),
		"发型：" + asString(blueprint["hair"]), "体型：" + asString(blueprint["body"]),
		"服装：" + asString(blueprint["wardrobe"]), "身份锁：" + asString(blueprint["consistency_prompt"]),
	}, "；")
	style := asString(blueprint["visual_style"])
	negative := asString(blueprint["negative_prompt"])
	directions := asMap(blueprint["view_directions"])
	labels := map[string]string{
		"front":         "正面标准角色设定图，角色正对镜头，中性站姿，完整头到脚，双臂自然下垂，纯净浅灰背景。",
		"three_quarter": "三分之四侧标准角色设定图，角色身体朝向镜头约 45 度，中性站姿，完整头到脚，纯净浅灰背景。",
		"side":          "正侧面标准角色设定图，角色朝向画面一侧，中性站姿，完整头到脚，纯净浅灰背景。",
		"back":          "背面标准角色设定图，角色背对镜头，中性站姿，完整头到脚，纯净浅灰背景。",
	}
	result := map[string]any{}
	for _, view := range characterRequiredViews {
		direction := firstNonEmpty(asString(directions[view]), labels[view])
		prompt := strings.Join([]string{
			"角色设定图", direction, identity, style, "输出单张完整图像，不拼图，不加文字；同一角色身份必须高度一致。", "避免：" + negative,
		}, "\n")
		result[view] = truncateRunes(prompt, 7600)
	}
	return result
}

func truncateRunes(value string, max int) string {
	runes := []rune(value)
	if len(runes) <= max {
		return value
	}
	return string(runes[:max])
}
func characterPlanCapability(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	instruction := strings.TrimSpace(firstNonEmpty(in.Instruction, in.Prompt))
	if instruction == "" {
		return nil, himindjsonrpc.InvalidParams("instruction is required")
	}
	if len([]rune(instruction)) > 6000 {
		return nil, himindjsonrpc.InvalidParams("instruction is too long")
	}
	index, err := loadCharacterLibrary(root)
	if err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	characterID := strings.TrimSpace(in.CharacterID)
	var existing map[string]any
	if characterID != "" {
		existing, _ = characterLibraryFind(index, characterID)
		if existing == nil {
			return nil, himindjsonrpc.InvalidParams("character not found: " + characterID)
		}
	} else {
		characterID = newID("char")
	}
	mode := firstNonEmpty(strings.TrimSpace(in.GenerationMode), "blueprint")
	if mode != "blueprint" && mode != "view_set" && mode != "wardrobe_variant" {
		return nil, himindjsonrpc.InvalidParams("unsupported character generation mode: " + mode)
	}
	if mode == "wardrobe_variant" && existing == nil {
		return nil, himindjsonrpc.InvalidParams("wardrobe_variant requires an existing character")
	}
	if existing != nil && mode == "blueprint" {
		mode = "view_set"
	}
	analysis, analysisIssues := characterReferenceAnalysis(root, in.ReferenceAssets)
	targetViews := characterGenerationTargetViews(in.TargetViews, characterRequiredViews)
	response, err := characterTextGenerate("media.text.generate", map[string]any{
		"system": characterBlueprintSystemPrompt, "prompt": characterGenerationPrompt(instruction, existing, analysis, targetViews, mode),
		"max_output_tokens": 2600, "temperature": 0.35,
	})
	if err != nil {
		return nil, himindjsonrpc.InternalError("AI 角色规划失败：" + err.Error())
	}
	parsed, err := characterExtractJSONObject(asString(response["text"]))
	if err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	blueprint := characterNormalizeBlueprint(parsed, instruction)
	document := map[string]any{
		"schema": characterGenerationSchema, "generation_id": newID("character-generation"),
		"character_id": characterID, "base_revision": asInt(existing["revision"]), "mode": mode,
		"instruction": instruction, "target_views": anyStrings(targetViews),
		"reference_assets": uniqueStrings(in.ReferenceAssets), "reference_analysis": anyMapSlice(analysis),
		"blueprint": blueprint, "compiled_prompts": characterCompiledViewPrompts(blueprint),
		"views": []any{}, "status": "planned", "created_by": "agent",
		"planner":  map[string]any{"service": asString(response["service"]), "model": asString(response["model"]), "usage": response["usage"]},
		"warnings": uniqueStrings(analysisIssues), "created_at": now(), "updated_at": now(),
	}
	if mode == "wardrobe_variant" {
		document["wardrobe_state_id"] = newID("wardrobe")
		document["wardrobe_label"] = firstNonEmpty(strings.TrimSpace(asString(parsed["wardrobe_label"])), truncateRunes(instruction, 28))
		document["wardrobe_notes"] = asString(blueprint["wardrobe"])
		document["wardrobe_palette"] = blueprint["palette"]
	}
	if existing != nil {
		document["character_snapshot"] = map[string]any{"id": asString(existing["id"]), "revision": asInt(existing["revision"]), "views": asMapSlice(existing["views"]), "wardrobe_states": asMapSlice(existing["wardrobe_states"]), "license": asMap(existing["license"]), "voice_profile": asMap(existing["voice_profile"])}
	}
	if err := writeCharacterGeneration(root, document); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	return map[string]any{"state": "planned", "generation": characterGenerationPublic(root, document)}, nil
}

func characterGenerateCapability(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	document, err := loadCharacterGeneration(root, in.GenerationID)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	if in.Confirmed == nil || !*in.Confirmed {
		return blockedCharacterGeneration("CHARACTER_GENERATION_CONFIRMATION_REQUIRED", "confirmed", "图片生成可能产生 Provider 费用，需要用户确认"), nil
	}
	status := asString(document["status"])
	if status == "running" {
		return map[string]any{"state": "running", "generation": characterGenerationPublic(root, document)}, nil
	}
	if status == "adopted" {
		return blockedCharacterGeneration("CHARACTER_GENERATION_ALREADY_ADOPTED", "status", "该生成结果已采纳，请重新规划后再生成"), nil
	}
	targetViews := characterGenerationTargetViews(asStringSlice(document["target_views"]), nil)
	if len(targetViews) == 0 {
		return blockedCharacterGeneration("CHARACTER_GENERATION_TARGET_REQUIRED", "target_views", "至少选择一个标准视图"), nil
	}
	if err := characterGenerationUpdate(root, asString(document["generation_id"]), func(next map[string]any) {
		next["status"] = "queued"
		next["error"] = ""
		next["target_views"] = anyStrings(targetViews)
	}); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	characterGenerationLauncher(root, asString(document["generation_id"]))
	latest, _ := loadCharacterGeneration(root, asString(document["generation_id"]))
	return map[string]any{"state": "queued", "generation": characterGenerationPublic(root, latest)}, nil
}

func runCharacterGeneration(root, generationID string) error {
	document, err := loadCharacterGeneration(root, generationID)
	if err != nil {
		return err
	}
	targetViews := characterGenerationTargetViews(asStringSlice(document["target_views"]), nil)
	blueprint := asMap(document["blueprint"])
	prompts := asMap(document["compiled_prompts"])
	referencePaths, referenceIssues := characterReferencePaths(root, asStringSlice(document["reference_assets"]))
	if err := characterGenerationUpdate(root, generationID, func(next map[string]any) {
		next["status"] = "running"
		next["warnings"] = uniqueStrings(append(asStringSlice(next["warnings"]), referenceIssues...))
	}); err != nil {
		return err
	}
	existingViews := characterGenerationViewsByTarget(document)
	anchorPath := ""
	if basePath := strings.TrimSpace(asString(document["base_view_path"])); basePath != "" {
		if absolute, pathErr := workspaceFile(root, basePath); pathErr == nil {
			anchorPath = absolute
		}
	}
	if snapshot := asMap(document["character_snapshot"]); len(snapshot) > 0 && anchorPath == "" {
		for _, view := range asMapSlice(snapshot["views"]) {
			if asString(view["status"]) == "approved" && strings.TrimSpace(asString(view["path"])) != "" {
				if absolute, pathErr := workspaceFile(root, asString(view["path"])); pathErr == nil {
					anchorPath = absolute
					break
				}
			}
		}
	}
	failures := make([]string, 0)
	for _, view := range targetViews {
		_ = characterGenerationUpdate(root, generationID, func(next map[string]any) {
			upsertCharacterGenerationView(next, map[string]any{"view": view, "status": "running", "started_at": now()})
		})
		prompt := firstNonEmpty(asString(prompts[view]), asString(blueprint["consistency_prompt"]))
		if existing := existingViews[view]; existing != nil && strings.TrimSpace(asString(existing["path"])) != "" {
			prompt = "保持参考图中已经完全一致的角色身份、脸型、发型、体型和服装，只按目标视图与修改意见调整。" + prompt + "\n修改意见：" + asString(document["instruction"])
		}
		references := make([]string, 0)
		for _, path := range referencePaths {
			if !strings.HasPrefix(path, "media:") && filepath.Clean(path) == filepath.Clean(anchorPath) {
				continue
			}
			references = append(references, path)
		}
		if anchorPath != "" {
			references = append([]string{anchorPath}, references...)
		}
		if len(references) > 4 {
			references = references[:4]
		}
		capability := "media.image.generate"
		input := map[string]any{
			"prompt": prompt, "n": 1, "size": "1024x1024", "inline": false,
			"output_dir": characterGenerationOutputDir(root, generationID), "filename": generationID + "-" + view,
		}
		if len(references) > 0 {
			capability = "media.image.edit"
			input["input_images"] = references
		}
		imageResult, imageErr := characterImageGenerateCall(capability, input)
		if imageErr != nil && capability == "media.image.edit" && characterImageEditUnavailable(imageErr) {
			capability = "media.image.generate"
			delete(input, "input_images")
			imageResult, imageErr = characterImageGenerateCall(capability, input)
		}
		if imageErr != nil {
			failures = append(failures, fmt.Sprintf("%s：%v", view, imageErr))
			_ = characterGenerationUpdate(root, generationID, func(next map[string]any) {
				upsertCharacterGenerationView(next, map[string]any{"view": view, "status": "failed", "error": imageErr.Error(), "prompt": prompt, "failed_at": now()})
			})
			continue
		}
		file, fileErr := characterGeneratedImageFile(root, imageResult)
		if fileErr != nil {
			failures = append(failures, view+"："+fileErr.Error())
			_ = characterGenerationUpdate(root, generationID, func(next map[string]any) {
				upsertCharacterGenerationView(next, map[string]any{"view": view, "status": "failed", "error": fileErr.Error(), "prompt": prompt})
			})
			continue
		}
		qa := characterGenerationVisualQA(root, file, blueprint, view)
		if generatedPath, pathErr := workspaceFile(root, asString(file["path"])); pathErr == nil && anchorPath == "" {
			anchorPath = generatedPath
		}
		_ = characterGenerationUpdate(root, generationID, func(next map[string]any) {
			viewRecord := cloneMapAny(file)
			viewRecord["view"] = view
			viewRecord["status"] = "ready"
			viewRecord["prompt"] = prompt
			viewRecord["qa"] = qa
			viewRecord["generated_at"] = now()
			viewRecord["provider"] = map[string]any{"service_id": asString(imageResult["service_id"]), "model": asString(imageResult["model"]), "capability": capability}
			viewRecord["usage"] = imageResult["usage"]
			upsertCharacterGenerationView(next, viewRecord)
		})
	}
	finalStatus := "needs_review"
	if len(failures) == len(targetViews) {
		finalStatus = "failed"
	}
	return characterGenerationUpdate(root, generationID, func(next map[string]any) {
		next["status"] = finalStatus
		next["error"] = strings.Join(failures, "；")
		next["finished_at"] = now()
	})
}
func upsertCharacterGenerationView(document map[string]any, record map[string]any) {
	view := characterLibraryNormalizeViewName(asString(record["view"]))
	if view == "" {
		return
	}
	items := asMapSlice(document["views"])
	position := -1
	for index, item := range items {
		if characterLibraryNormalizeViewName(asString(item["view"])) == view {
			position = index
			break
		}
	}
	record["view"] = view
	if position >= 0 {
		merged := cloneMapAny(items[position])
		for key, value := range record {
			merged[key] = value
		}
		items[position] = merged
	} else {
		items = append(items, record)
	}
	set := map[string]bool{}
	for _, item := range items {
		set[characterLibraryNormalizeViewName(asString(item["view"]))] = true
	}
	for _, required := range characterRequiredViews {
		if !set[required] {
			items = append(items, map[string]any{"view": required, "status": "pending"})
		}
	}
	document["views"] = anyMapSlice(items)
}

func characterImageEditUnavailable(err error) bool {
	message := strings.ToLower(err.Error())
	return strings.Contains(message, "路由状态：missing") || strings.Contains(message, "没有可执行") || strings.Contains(message, "route state: missing") || strings.Contains(message, "no executable")
}
func characterGeneratedImageFile(root string, result map[string]any) (map[string]any, error) {
	files := asMapSlice(result["files"])
	if len(files) == 0 {
		if structured := asMap(result["structuredContent"]); len(structured) > 0 {
			files = asMapSlice(structured["files"])
		}
	}
	if len(files) == 0 {
		files = asMapSlice(result["artifacts"])
	}
	if len(files) == 0 {
		return nil, fmt.Errorf("图片生成没有返回文件")
	}
	file := files[0]
	absolute := strings.TrimSpace(asString(file["path"]))
	if absolute == "" {
		return nil, fmt.Errorf("图片生成结果缺少路径")
	}
	resolved, err := workspaceFile(root, absolute)
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(resolved)
	if err != nil || info.IsDir() {
		return nil, fmt.Errorf("生成图片不可用：%s", absolute)
	}
	relative := workspaceRelativePath(root, resolved)
	sha := firstNonEmpty(asString(file["sha256"]), asString(file["digest"]))
	if sha == "" {
		sha, _ = fileSHA256(resolved)
	}
	return map[string]any{
		"path": relative, "asset_id": firstNonEmpty(asString(file["media_id"]), asString(file["asset_id"])),
		"sha256": sha, "mime_type": firstNonEmpty(asString(file["mime_type"]), characterMimeForPath(relative)),
		"width": int(numberFloat(file["width"])), "height": int(numberFloat(file["height"])), "size_bytes": int(numberFloat(file["size_bytes"])),
	}, nil
}

func characterGenerationVisualQA(root string, file map[string]any, blueprint map[string]any, view string) map[string]any {
	absolute, err := workspaceFile(root, asString(file["path"]))
	if err != nil {
		return map[string]any{"state": "unavailable", "summary": err.Error(), "manual_review_required": true}
	}
	prompt := fmt.Sprintf(`你是角色一致性与角色设定图 QA 审片员。当前视图：%s。角色身份锁：外观=%s；脸=%s；发型=%s；体型=%s；服装=%s；正向一致性=%s；避免项=%s。
请只返回 JSON：{"identity_consistency":0到1,"technical_quality":0到1,"framing":"pass|warning|fail","background":"pass|warning|fail","wardrobe_match":0到1,"issues":["问题"],"summary":"一句审片结论"}。
不要识别真实人物身份，不要评价美丑；只检查图像内部一致性与可用性。`, view, asString(blueprint["appearance"]), asString(blueprint["face"]), asString(blueprint["hair"]), asString(blueprint["body"]), asString(blueprint["wardrobe"]), asString(blueprint["consistency_prompt"]), asString(blueprint["negative_prompt"]))
	result, err := characterVisionDescribeCall("media.ai.describe", map[string]any{"path": absolute, "profile": "full", "max_edge": 1024, "max_output_tokens": 700, "prompt": prompt})
	if err != nil {
		return map[string]any{"state": "unavailable", "summary": "视觉 QA 暂不可用：" + err.Error(), "manual_review_required": true}
	}
	text := asString(result["text"])
	parsed, parseErr := characterExtractJSONObject(text)
	if parseErr != nil {
		return map[string]any{"state": "needs_review", "summary": truncateRunes(strings.TrimSpace(text), 500), "manual_review_required": true, "raw": text}
	}
	identity := numberFloat(parsed["identity_consistency"])
	quality := numberFloat(parsed["technical_quality"])
	state := "pass"
	issues := asStringSlice(parsed["issues"])
	if identity < 0.75 || quality < 0.7 || asString(parsed["framing"]) == "fail" || asString(parsed["background"]) == "fail" {
		state = "needs_review"
	}
	return map[string]any{
		"state": state, "identity_consistency": identity, "technical_quality": quality,
		"framing": asString(parsed["framing"]), "background": asString(parsed["background"]),
		"wardrobe_match": numberFloat(parsed["wardrobe_match"]), "issues": anyStrings(issues),
		"summary": asString(parsed["summary"]), "manual_review_required": true, "raw": text,
	}
}

func characterGenerationQACapability(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	document, err := loadCharacterGeneration(root, in.GenerationID)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	selected := map[string]bool{}
	for _, view := range characterGenerationTargetViews(in.TargetViews, nil) {
		selected[view] = true
	}
	blueprint := asMap(document["blueprint"])
	checked := 0
	for _, view := range asMapSlice(document["views"]) {
		name := characterLibraryNormalizeViewName(asString(view["view"]))
		if len(selected) > 0 && !selected[name] {
			continue
		}
		if strings.TrimSpace(asString(view["path"])) == "" {
			continue
		}
		qa := characterGenerationVisualQA(root, view, blueprint, name)
		checked++
		_ = characterGenerationUpdate(root, asString(document["generation_id"]), func(next map[string]any) {
			for _, current := range asMapSlice(next["views"]) {
				if characterLibraryNormalizeViewName(asString(current["view"])) == name {
					current["qa"] = qa
					current["qa_checked_at"] = now()
					break
				}
			}
		})
	}
	if checked == 0 {
		return blockedCharacterGeneration("CHARACTER_QA_NO_GENERATED_VIEW", "target_views", "没有可检查的已生成视图"), nil
	}
	latest, _ := loadCharacterGeneration(root, asString(document["generation_id"]))
	return map[string]any{"state": "ready", "checked": checked, "generation": characterGenerationPublic(root, latest)}, nil
}

func characterGenerationGetCapability(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	document, err := loadCharacterGeneration(root, in.GenerationID)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	return map[string]any{"state": "ready", "generation": characterGenerationPublic(root, document)}, nil
}

func characterGenerationListCapability(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	entries, readErr := os.ReadDir(characterGenerationRoot(root))
	if os.IsNotExist(readErr) {
		return map[string]any{"state": "ready", "items": []any{}, "total": 0}, nil
	}
	if readErr != nil {
		return nil, himindjsonrpc.InternalError(readErr.Error())
	}
	items := make([]map[string]any, 0)
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		document, loadErr := loadCharacterGeneration(root, strings.TrimSuffix(entry.Name(), ".json"))
		if loadErr != nil {
			continue
		}
		if in.CharacterID != "" && asString(document["character_id"]) != in.CharacterID {
			continue
		}
		items = append(items, characterGenerationPublic(root, document))
	}
	sort.SliceStable(items, func(i, j int) bool {
		return asString(items[i]["updated_at"]) > asString(items[j]["updated_at"])
	})
	if in.Limit > 0 && len(items) > in.Limit {
		items = items[:in.Limit]
	}
	return map[string]any{"state": "ready", "items": anyMapSlice(items), "total": len(items)}, nil
}
func characterGenerationAcceptCapability(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	document, err := loadCharacterGeneration(root, in.GenerationID)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	if asString(document["status"]) == "adopted" {
		return map[string]any{"state": "already_adopted", "generation": characterGenerationPublic(root, document)}, nil
	}
	targets := characterGenerationTargetViews(in.TargetViews, nil)
	selected := map[string]bool{}
	for _, view := range targets {
		selected[view] = true
	}
	accepted := make([]map[string]any, 0)
	for _, view := range asMapSlice(document["views"]) {
		name := characterLibraryNormalizeViewName(asString(view["view"]))
		if len(selected) > 0 && !selected[name] {
			continue
		}
		if asString(view["status"]) == "ready" && strings.TrimSpace(asString(view["path"])) != "" {
			accepted = append(accepted, view)
		}
	}
	if len(accepted) == 0 {
		return blockedCharacterGeneration("CHARACTER_GENERATION_NO_ACCEPTABLE_VIEW", "views", "没有可采纳的已生成视图，请先生成或重新生成"), nil
	}
	index, err := loadCharacterLibrary(root)
	if err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	characterID := asString(document["character_id"])
	existing, _ := characterLibraryFind(index, characterID)
	if existing != nil && strings.EqualFold(asString(existing["status"]), "locked") {
		return blockedCharacterGeneration("CHARACTER_LIBRARY_LOCKED", "character_id", "角色版本已锁定，不能直接覆盖"), nil
	}
	if existing != nil && asInt(existing["revision"]) != asInt(document["base_revision"]) {
		return blockedCharacterGeneration("CHARACTER_GENERATION_STALE", "base_revision", "角色库在生成后已变化，请重新规划"), nil
	}
	if asString(document["mode"]) == "wardrobe_variant" {
		if existing == nil {
			return blockedCharacterGeneration("CHARACTER_LIBRARY_REQUIRED", "character_id", "服装变体必须绑定已有角色"), nil
		}
		character := cloneMapAny(existing)
		variantID := firstNonEmpty(asString(document["wardrobe_state_id"]), newID("wardrobe"))
		states := asMapSlice(character["wardrobe_states"])
		position := -1
		var variant map[string]any
		for index, item := range states {
			if asString(item["id"]) == variantID {
				position = index
				variant = cloneMapAny(item)
				break
			}
		}
		if variant == nil {
			variant = map[string]any{"id": variantID, "created_at": now(), "views": []any{}}
		}
		variant["id"] = variantID
		variant["label"] = firstNonEmpty(asString(document["wardrobe_label"]), truncateRunes(asString(document["instruction"]), 28), "服装变体")
		variant["notes"] = asString(document["wardrobe_notes"])
		variant["palette"] = uniqueStrings(asStringSlice(document["wardrobe_palette"]))
		variant["target_views"] = anyStrings(characterGenerationTargetViews(asStringSlice(document["target_views"]), nil))
		variantViews := asMapSlice(variant["views"])
		positions := map[string]int{}
		for index, view := range variantViews {
			positions[characterLibraryNormalizeViewName(asString(view["view"]))] = index
		}
		for _, generated := range accepted {
			viewName := characterLibraryNormalizeViewName(asString(generated["view"]))
			viewRecord := map[string]any{
				"view": viewName, "asset_id": asString(generated["asset_id"]), "path": asString(generated["path"]),
				"sha256": asString(generated["sha256"]), "mime_type": characterMimeForPath(asString(generated["path"])),
				"status": "approved", "source": "ai_generation_wardrobe", "generation_id": asString(document["generation_id"]),
				"qa": asMap(generated["qa"]), "captured_at": now(), "updated_at": now(),
			}
			if index, ok := positions[viewName]; ok {
				variantViews[index] = viewRecord
			} else {
				variantViews = append(variantViews, viewRecord)
				positions[viewName] = len(variantViews) - 1
			}
		}
		variant["views"] = anyMapSlice(variantViews)
		coverage := characterWardrobeCoverage(variant)
		if asString(coverage["state"]) == "consistent" && asInt(coverage["qa_needs_review"]) == 0 && asInt(coverage["qa_unavailable"]) == 0 {
			variant["status"] = "approved"
		} else if len(asStringSlice(coverage["approved_views"])) > 0 {
			variant["status"] = "needs_review"
		} else {
			variant["status"] = "draft"
		}
		variant["coverage"] = coverage
		references := asStringSlice(variant["reference_assets"])
		for _, view := range variantViews {
			if path := strings.TrimSpace(asString(view["path"])); path != "" {
				references = append(references, path)
			}
		}
		variant["reference_assets"] = uniqueStrings(references)
		variant["source_generation_id"] = asString(document["generation_id"])
		variant["updated_at"] = now()
		if position >= 0 {
			states[position] = variant
		} else {
			states = append(states, variant)
		}
		character["wardrobe_states"] = anyMapSlice(states)
		character["default_wardrobe_state_id"] = firstNonEmpty(asString(character["default_wardrobe_state_id"]), asString(states[0]["id"]))
		saved, saveErr := characterLibrarySaveCapability(requestInput{WorkspaceRoot: root, Character: character, ExpectedRevision: asInt(existing["revision"])})
		if saveErr != nil {
			return nil, saveErr
		}
		savedPayload := asMap(saved)
		savedCharacter := asMap(savedPayload["character"])
		adoptedViews := make([]any, 0, len(accepted))
		for _, view := range accepted {
			adoptedViews = append(adoptedViews, asString(view["view"]))
		}
		_ = characterGenerationUpdate(root, asString(document["generation_id"]), func(next map[string]any) {
			next["status"] = "adopted"
			next["adopted_at"] = now()
			next["accepted_views"] = adoptedViews
			next["accepted_character_revision"] = asInt(savedCharacter["revision"])
			next["accepted_wardrobe_state_id"] = variantID
			for _, view := range asMapSlice(next["views"]) {
				for _, acceptedView := range accepted {
					if characterLibraryNormalizeViewName(asString(view["view"])) == characterLibraryNormalizeViewName(asString(acceptedView["view"])) {
						view["status"] = "accepted"
					}
				}
			}
		})
		latest, _ := loadCharacterGeneration(root, asString(document["generation_id"]))
		return map[string]any{"state": "adopted", "character": savedCharacter, "generation": characterGenerationPublic(root, latest), "history_path": savedPayload["history_path"], "wardrobe_state_id": variantID}, nil
	}
	blueprint := asMap(document["blueprint"])
	character := cloneMapAny(existing)
	if character == nil {
		character = map[string]any{"id": characterID, "status": "draft", "views": []any{}, "wardrobe_states": []any{}}
	}
	character["id"] = characterID
	character["name"] = firstNonEmpty(asString(blueprint["name"]), asString(character["name"]))
	character["role"] = firstNonEmpty(asString(blueprint["role"]), asString(character["role"]))
	character["appearance"] = firstNonEmpty(asString(blueprint["appearance"]), asString(character["appearance"]))
	character["wardrobe"] = firstNonEmpty(asString(blueprint["wardrobe"]), asString(character["wardrobe"]))
	character["personality"] = blueprint["personality"]
	character["consistency_prompt"] = firstNonEmpty(asString(blueprint["consistency_prompt"]), asString(character["consistency_prompt"]))
	character["negative_prompt"] = firstNonEmpty(asString(blueprint["negative_prompt"]), asString(character["negative_prompt"]))
	character["tags"] = uniqueStrings(append(asStringSlice(character["tags"]), asStringSlice(blueprint["tags"])...))
	character["continuity_key"] = firstNonEmpty(asString(character["continuity_key"]), characterID)
	character["reference_assets"] = uniqueStrings(append(asStringSlice(character["reference_assets"]), asStringSlice(document["reference_assets"])...))
	licenseSuggestion := asMap(blueprint["license_suggestion"])
	license := asMap(character["license"])
	if len(license) == 0 {
		license = map[string]any{}
	}
	license["type"] = firstNonEmpty(asString(license["type"]), "unknown")
	license["commercial_use"] = asBool(license["commercial_use"])
	license["source"] = firstNonEmpty(asString(license["source"]), "AI-generated character; user must confirm rights")
	license["notes"] = firstNonEmpty(asString(license["notes"]), asString(licenseSuggestion["notes"]))
	character["license"] = license
	voice := asMap(character["voice_profile"])
	if len(voice) == 0 {
		voice = map[string]any{}
	}
	voice["suggestion"] = asMap(blueprint["voice_suggestion"])
	voice["status"] = firstNonEmpty(asString(voice["status"]), "suggested")
	voice["samples"] = asMapSlice(voice["samples"])
	character["voice_profile"] = voice
	views := asMapSlice(character["views"])
	positions := map[string]int{}
	for idx, view := range views {
		positions[characterLibraryNormalizeViewName(asString(view["view"]))] = idx
	}
	for _, generated := range accepted {
		viewName := characterLibraryNormalizeViewName(asString(generated["view"]))
		record := map[string]any{
			"view": viewName, "asset_id": asString(generated["asset_id"]), "path": asString(generated["path"]),
			"sha256": asString(generated["sha256"]), "mime_type": characterMimeForPath(asString(generated["path"])),
			"status": "approved", "source": "ai_generation", "generation_id": asString(document["generation_id"]),
			"qa": asMap(generated["qa"]), "captured_at": now(),
		}
		if idx, ok := positions[viewName]; ok {
			views[idx] = record
		} else {
			views = append(views, record)
		}
	}
	character["views"] = anyMapSlice(views)
	saved, saveErr := characterLibrarySaveCapability(requestInput{WorkspaceRoot: root, Character: character, ExpectedRevision: asInt(existing["revision"])})
	if saveErr != nil {
		return nil, saveErr
	}
	savedPayload := asMap(saved)
	savedCharacter := asMap(savedPayload["character"])
	adoptedViews := make([]any, 0, len(accepted))
	for _, view := range accepted {
		adoptedViews = append(adoptedViews, asString(view["view"]))
	}
	_ = characterGenerationUpdate(root, asString(document["generation_id"]), func(next map[string]any) {
		next["status"] = "adopted"
		next["adopted_at"] = now()
		next["accepted_views"] = adoptedViews
		next["accepted_character_revision"] = asInt(savedCharacter["revision"])
		for _, view := range asMapSlice(next["views"]) {
			for _, acceptedView := range accepted {
				if characterLibraryNormalizeViewName(asString(view["view"])) == characterLibraryNormalizeViewName(asString(acceptedView["view"])) {
					view["status"] = "accepted"
				}
			}
		}
	})
	latest, _ := loadCharacterGeneration(root, asString(document["generation_id"]))
	return map[string]any{"state": "adopted", "character": savedCharacter, "generation": characterGenerationPublic(root, latest), "history_path": savedPayload["history_path"]}, nil
}

func characterViewRegenerateCapability(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	parent, err := loadCharacterGeneration(root, in.GenerationID)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	targetViews := characterGenerationTargetViews(in.TargetViews, nil)
	if len(targetViews) != 1 {
		return nil, himindjsonrpc.InvalidParams("regenerate-view requires exactly one target view")
	}
	view := targetViews[0]
	instruction := strings.TrimSpace(in.Instruction)
	if instruction == "" {
		return nil, himindjsonrpc.InvalidParams("instruction is required")
	}
	if in.Confirmed == nil || !*in.Confirmed {
		return blockedCharacterGeneration("CHARACTER_GENERATION_CONFIRMATION_REQUIRED", "confirmed", "重新生成视图可能产生 Provider 费用，需要用户确认"), nil
	}
	blueprint := asMap(parent["blueprint"])
	response, err := characterTextGenerate("media.text.generate", map[string]any{
		"system":            "你是角色一致性导演。只返回合法 JSON，不要 Markdown。",
		"prompt":            fmt.Sprintf("基于以下角色蓝图和局部修改意见，重写单个视图提示词。角色蓝图：%s\n目标视图：%s\n修改意见：%s\n只返回 JSON：{\"prompt\":\"完整生图提示词\",\"direction\":\"本视图构图\",\"preserve\":[\"必须保持的特征\"]}。", mustMarshalJSON(blueprint), view, instruction),
		"max_output_tokens": 900, "temperature": 0.25,
	})
	if err != nil {
		return nil, himindjsonrpc.InternalError("AI 局部重生成规划失败：" + err.Error())
	}
	parsed, err := characterExtractJSONObject(asString(response["text"]))
	if err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	prompt := firstNonEmpty(asString(parsed["prompt"]), asString(asMap(parent["compiled_prompts"])[view]))
	if prompt == "" {
		prompt = asString(blueprint["consistency_prompt"])
	}
	childMode := "view_regenerate"
	if asString(parent["mode"]) == "wardrobe_variant" {
		childMode = "wardrobe_variant"
	}
	child := map[string]any{
		"schema": characterGenerationSchema, "generation_id": newID("character-generation"),
		"character_id": asString(parent["character_id"]), "base_revision": asInt(parent["base_revision"]),
		"mode": childMode, "instruction": instruction, "target_views": []any{view},
		"reference_assets": parent["reference_assets"], "reference_analysis": parent["reference_analysis"],
		"blueprint": blueprint, "compiled_prompts": map[string]any{view: truncateRunes(prompt, 7600)},
		"views": []any{}, "status": "queued", "parent_generation_id": asString(parent["generation_id"]),
		"preserve": parsed["preserve"], "planner": map[string]any{"service": asString(response["service"]), "model": asString(response["model"]), "usage": response["usage"]},
		"created_at": now(), "updated_at": now(),
	}
	if childMode == "wardrobe_variant" {
		child["wardrobe_state_id"] = parent["wardrobe_state_id"]
		child["wardrobe_label"] = parent["wardrobe_label"]
		child["wardrobe_notes"] = parent["wardrobe_notes"]
		child["wardrobe_palette"] = parent["wardrobe_palette"]
	}
	index, _ := loadCharacterLibrary(root)
	if current, _ := characterLibraryFind(index, asString(parent["character_id"])); current != nil {
		child["base_revision"] = asInt(current["revision"])
		child["character_snapshot"] = map[string]any{"id": asString(current["id"]), "revision": asInt(current["revision"]), "views": asMapSlice(current["views"]), "wardrobe_states": asMapSlice(current["wardrobe_states"]), "license": asMap(current["license"]), "voice_profile": asMap(current["voice_profile"])}
	} else if snapshot := asMap(parent["character_snapshot"]); len(snapshot) > 0 {
		child["character_snapshot"] = snapshot
	}
	for _, item := range asMapSlice(parent["views"]) {
		if characterLibraryNormalizeViewName(asString(item["view"])) == view && strings.TrimSpace(asString(item["path"])) != "" {
			child["base_view_path"] = asString(item["path"])
			break
		}
	}
	if err := writeCharacterGeneration(root, child); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	characterGenerationLauncher(root, asString(child["generation_id"]))
	latest, _ := loadCharacterGeneration(root, asString(child["generation_id"]))
	return map[string]any{"state": "queued", "generation": characterGenerationPublic(root, latest)}, nil
}

func mustMarshalJSON(value any) string {
	raw, _ := json.Marshal(value)
	return string(raw)
}

func blockedCharacterGeneration(code, field, message string) map[string]any {
	return map[string]any{
		"state": "blocked", "retryable": true,
		"blockers": []any{issue(code, field, message, "检查输入与费用确认后重试")},
	}
}
