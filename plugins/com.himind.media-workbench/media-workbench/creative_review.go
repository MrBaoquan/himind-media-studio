package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"

	"himind-plugin/media-workbench/internal/himindjsonrpc"
)

// creative_review.go 是创作台的规则型创意审查。它只读取 CreativePackage，
// 将可解释的创作问题和建议写回 script_review / creative_feedback。
// 它不是通用 Agent 能力，也不替代人工审美裁决。
func creativeReviewRunCapability(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	item, err := loadCreative(root, in.CreativeID)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	if in.ExpectedUpdatedAt != "" && item.UpdatedAt != in.ExpectedUpdatedAt {
		return nil, himindjsonrpc.InvalidParams("creative was changed; refresh before running creative review")
	}
	review := creativeReview(item)
	findings := asMapSlice(review["findings"])
	autoFeedback := make([]map[string]any, 0, len(findings))
	for _, finding := range findings {
		severity := strings.TrimSpace(asString(finding["severity"]))
		if severity == "opportunity" {
			continue
		}
		autoFeedback = append(autoFeedback, map[string]any{
			"id":          stableCreativeReviewID("feedback", asString(finding["code"]), asString(finding["target_id"])),
			"target_type": firstNonEmpty(asString(finding["target_type"]), "creative"),
			"target_id":   firstNonEmpty(asString(finding["target_id"]), "creative"),
			"finding":     asString(finding["message"]),
			"severity":    severity,
			"status":      "open",
			"resolution":  asString(finding["remediation"]),
			"source":      "creative_review",
			"code":        asString(finding["code"]),
			"checked_at":  now(),
		})
	}
	manual := make([]map[string]any, 0)
	for _, feedback := range item.CreativeFeedback {
		if strings.TrimSpace(asString(feedback["source"])) != "creative_review" {
			manual = append(manual, feedback)
		}
	}
	item.CreativeFeedback = append(manual, autoFeedback...)
	item.ScriptReview = review
	item.Revision++
	item.Status = "draft"
	item.Approval = map[string]any{"approved_revision": 0}
	if err := writeCreative(root, &item); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	return map[string]any{
		"state":    "reviewed",
		"creative": item,
		"review":   review,
		"feedback": autoFeedback,
		"next":     "修复 blockers；风险项可以逐条接受或记录处理结果后重新审查",
	}, nil
}

func creativeReview(item creativePackage) map[string]any {
	report := map[string]any{
		"status": "passed", "checked_at": now(), "reviewer": "HiMind Creative Review",
		"schema": "himind.video.creative-review.v1", "mode": "rule_based",
		"blockers": []map[string]any{}, "risks": []map[string]any{}, "opportunities": []map[string]any{},
		"scores": map[string]any{},
	}
	blockers := make([]map[string]any, 0)
	risks := make([]map[string]any, 0)
	opportunities := make([]map[string]any, 0)
	findings := make([]map[string]any, 0)

	add := func(code, stage, severity, message, remediation, targetType, targetID string) {
		finding := map[string]any{
			"code": code, "stage": stage, "severity": severity, "message": message,
			"remediation": remediation, "target_type": targetType, "target_id": targetID,
		}
		findings = append(findings, finding)
		switch severity {
		case "blocker":
			blockers = append(blockers, finding)
		case "risk":
			risks = append(risks, finding)
		default:
			opportunities = append(opportunities, finding)
		}
	}

	directions := item.Directions
	selected := selectedCreativeDirection(item)
	selectedID := strings.TrimSpace(item.SelectedDirectionID)
	if len(directions) < 2 {
		add("CREATIVE_REVIEW_DIRECTIONS", "directions", "risk", "创意方向不足两个，无法证明本次表达做过取舍。", "补齐至少两个核心洞察不同的方向。", "creative", "directions")
	}
	if selected == nil {
		add("CREATIVE_REVIEW_DIRECTION_MISSING", "selected_direction_id", "blocker", "没有选定创意方向，脚本无法证明从哪个创意决策发展而来。", "选择一个方向并记录选择理由。", "creative", selectedID)
	}
	seenDirections := map[string]bool{}
	for _, direction := range directions {
		key := strings.TrimSpace(asString(direction["single_minded_proposition"])) + "|" + strings.TrimSpace(asString(direction["narrative_strategy"])) + "|" + strings.TrimSpace(asString(direction["hook"]))
		if key != "||" {
			if seenDirections[key] {
				add("CREATIVE_REVIEW_DIRECTION_DUPLICATE", "directions", "risk", "至少两个方向使用了同一主张、讲述方式和钩子的组合。", "改变其中一个方向的受众洞察或叙事策略，而不是只换标题。", "direction", asString(direction["id"]))
			}
			seenDirections[key] = true
		}
	}
	if selected != nil {
		if strings.TrimSpace(asString(selected["selection_reason"])) == "" {
			add("CREATIVE_REVIEW_SELECTION_REASON", "directions", "risk", "已选方向没有记录选择理由，后续无法复盘取舍。", "补充为什么采用这个方向、放弃了什么。", "direction", selectedID)
		}
		if strings.TrimSpace(asString(selected["hook"])) == "" {
			add("CREATIVE_REVIEW_HOOK_MISSING", "directions", "blocker", "已选方向没有开场钩子，前几秒无法建立观看承诺。", "补充一个具体、可画面化的开场钩子。", "direction", selectedID)
		}
	}

	story := asMap(item.Story)
	for _, field := range []struct{ key, label string }{{"logline", "一句话故事"}, {"want", "主角目标"}, {"obstacle", "核心阻力"}, {"stakes", "失败代价"}} {
		if strings.TrimSpace(asString(story[field.key])) == "" {
			add("CREATIVE_REVIEW_STORY_"+strings.ToUpper(field.key), "story", "blocker", "故事缺少"+field.label+"，观众难以理解人物为什么行动。", "补齐故事脊柱中的"+field.label+"。", "story", field.key)
		}
	}
	if strings.TrimSpace(asString(story["midpoint_turn"])) == "" {
		add("CREATIVE_REVIEW_MIDPOINT_TURN", "story", "risk", "故事没有中段转折，情节可能只重复初始冲突。", "写清楚什么新信息或选择改变了方向。", "story", "midpoint_turn")
	}
	if strings.TrimSpace(asString(story["next_hook"])) == "" {
		add("CREATIVE_REVIEW_NEXT_HOOK", "story", "opportunity", "单集结尾没有下集钩子，连续短剧的留存承接会变弱。", "留下一个未解决问题、反转或下一步行动。", "story", "next_hook")
	}

	treatment := asMap(item.Treatment)
	for _, field := range []struct{ key, label string }{{"premise", "前提"}, {"opening", "开场"}, {"escalation", "升级"}, {"turn", "转折"}, {"payoff", "兑现"}} {
		if strings.TrimSpace(asString(treatment[field.key])) == "" {
			add("CREATIVE_REVIEW_TREATMENT_"+strings.ToUpper(field.key), "treatment", "risk", "Treatment 缺少"+field.label+"，从方向到脚本的桥没有走完。", "补齐 treatment."+field.key+"。", "treatment", field.key)
		}
	}

	scenes := asMapSlice(item.Scenes["items"])
	if len(scenes) == 0 {
		add("CREATIVE_REVIEW_SCENES_MISSING", "scenes", "blocker", "没有分场，无法检查场景目标、冲突和转折。", "先写 5–6 个有因果关系的场景。", "creative", "scenes")
	}
	sceneEmotion := map[string]bool{}
	sceneReady := 0
	for index, scene := range scenes {
		sceneID := firstNonEmpty(strings.TrimSpace(asString(scene["id"])), fmt.Sprintf("scene-%d", index+1))
		required := []struct{ key, label string }{{"objective", "本场目标"}, {"conflict", "冲突"}, {"turn", "转折"}, {"result", "结果"}}
		missing := make([]string, 0)
		for _, field := range required {
			if strings.TrimSpace(asString(scene[field.key])) == "" {
				missing = append(missing, field.label)
			}
		}
		if len(missing) == 0 {
			sceneReady++
		} else {
			add("CREATIVE_REVIEW_SCENE_FIELDS", "scenes", "risk", "场景 "+sceneID+" 缺少"+strings.Join(missing, "、")+"，场次可能只是信息容器。", "补全场景目标、冲突、转折和结果，并让人物处境发生变化。", "scene", sceneID)
		}
		if strings.TrimSpace(asString(scene["value_shift"])) == "" {
			add("CREATIVE_REVIEW_SCENE_SHIFT", "scenes", "risk", "场景 "+sceneID+" 没有记录处境变化。", "写清楚本场结束时人物、信息或关系发生了什么变化。", "scene", sceneID)
		}
		emotion := strings.TrimSpace(asString(scene["emotion"]))
		if emotion != "" {
			sceneEmotion[emotion] = true
		}
		if strings.TrimSpace(asString(scene["dialogue"])) == "" && len(asMapSlice(scene["dialogue"])) == 0 {
			add("CREATIVE_REVIEW_SCENE_DIALOGUE", "scenes", "opportunity", "场景 "+sceneID+" 没有对白，人物关系可能只能靠旁白说明。", "增加能推动冲突或暴露选择的对白。", "scene", sceneID)
		}
	}
	if len(scenes) > 0 && sceneReady < len(scenes) {
		add("CREATIVE_REVIEW_SCENE_READINESS", "scenes", "risk", fmt.Sprintf("只有 %d/%d 个场景具备完整的场景脊柱。", sceneReady, len(scenes)), "逐场补齐目标、冲突、转折和结果。", "creative", "scenes")
	}
	if len(sceneEmotion) < 2 && len(scenes) > 1 {
		add("CREATIVE_REVIEW_EMOTION_FLAT", "scenes", "risk", "场景情绪层次不足，观众可能感受不到从压力到释放或反转的变化。", "为至少两个场景写清情绪起点和终点。", "creative", "scenes")
	}

	beats := asMapSlice(item.Script["beats"])
	if len(beats) == 0 {
		add("CREATIVE_REVIEW_BEATS_MISSING", "script", "blocker", "还没有脚本段落，无法进入分镜和配音。", "把场景拆成可执行的脚本段落。", "creative", "script")
	} else {
		hasHook := false
		for index, beat := range beats {
			purpose := strings.ToLower(strings.TrimSpace(asString(beat["purpose"])))
			if purpose == "hook" || purpose == "opening" || index == 0 && strings.TrimSpace(asString(beat["narration"])) != "" {
				hasHook = true
			}
			if strings.TrimSpace(asString(beat["scene_id"])) == "" {
				add("CREATIVE_REVIEW_BEAT_SCENE", "script", "risk", "脚本段落 "+firstNonEmpty(asString(beat["id"]), fmt.Sprintf("#%d", index+1))+" 没有关联场景。", "为段落补 scene_id，保持场次到镜头的可追溯性。", "beat", asString(beat["id"]))
			}
			if strings.TrimSpace(asString(beat["narration"])) == "" && strings.TrimSpace(asString(beat["on_screen_text"])) == "" {
				add("CREATIVE_REVIEW_BEAT_EMPTY", "script", "risk", "脚本段落 "+firstNonEmpty(asString(beat["id"]), fmt.Sprintf("#%d", index+1))+" 没有旁白或屏幕文字。", "补充可被观众听到或看到的内容。", "beat", asString(beat["id"]))
			}
		}
		if !hasHook {
			add("CREATIVE_REVIEW_HOOK_BEAT", "script", "blocker", "脚本没有可识别的开场钩子段落。", "把第一个信息缺口、冲突或反常识结论放进开场。", "script", "beats")
		}
	}

	hookScore := scoreCreativeReview(selected != nil && strings.TrimSpace(asString(selected["hook"])) != "", len(beats) > 0 && (strings.ToLower(strings.TrimSpace(asString(beats[0]["purpose"]))) == "hook" || strings.ToLower(strings.TrimSpace(asString(beats[0]["purpose"]))) == "opening"), strings.TrimSpace(asString(story["next_hook"])) != "")
	goalScore := scoreCreativeReview(strings.TrimSpace(asString(story["logline"])) != "", strings.TrimSpace(asString(story["want"])) != "", strings.TrimSpace(asString(story["obstacle"])) != "", strings.TrimSpace(asString(story["stakes"])) != "")
	sceneScore := 0
	if len(scenes) > 0 {
		sceneScore = int(float64(sceneReady) / float64(len(scenes)) * 100)
	}
	emotionScore := 25
	if len(sceneEmotion) >= 2 {
		emotionScore = 100
	} else if len(sceneEmotion) == 1 {
		emotionScore = 55
	}
	directionScore := 0
	if len(directions) >= 2 {
		directionScore += 35
	}
	if selected != nil {
		directionScore += 35
	}
	if selected != nil && strings.TrimSpace(asString(selected["selection_reason"])) != "" {
		directionScore += 30
	}
	treatmentReady := 0
	for _, key := range []string{"premise", "opening", "escalation", "turn", "payoff"} {
		if strings.TrimSpace(asString(treatment[key])) != "" {
			treatmentReady++
		}
	}
	treatmentScore := int(float64(treatmentReady) / 5 * 100)
	scores := map[string]any{
		"hook": hookScore, "goal_stakes": goalScore, "scene_progression": sceneScore,
		"emotional_progression": emotionScore, "direction": directionScore, "treatment": treatmentScore,
	}
	overall := (hookScore + goalScore + sceneScore + emotionScore + directionScore + treatmentScore) / 6
	report["scores"] = scores
	report["overall_score"] = overall
	report["summary"] = fmt.Sprintf("创意审查 %d/100：%d 个 blocker，%d 个风险，%d 条优化建议。", overall, len(blockers), len(risks), len(opportunities))
	report["blockers"] = blockers
	report["risks"] = risks
	report["opportunities"] = opportunities
	report["findings"] = findings
	report["status"] = "changes_requested"
	if len(blockers) == 0 {
		report["status"] = "passed"
	}
	report["fingerprint"] = creativeReviewFingerprint(item, directions, story, scenes, beats, treatment)
	return report
}

func scoreCreativeReview(values ...bool) int {
	if len(values) == 0 {
		return 0
	}
	ready := 0
	for _, value := range values {
		if value {
			ready++
		}
	}
	return int(float64(ready) / float64(len(values)) * 100)
}

func creativeReviewFingerprint(item creativePackage, directions []map[string]any, story map[string]any, scenes []map[string]any, beats []map[string]any, treatment map[string]any) string {
	parts := []string{item.ID, fmt.Sprint(item.Revision)}
	for _, direction := range directions {
		parts = append(parts, asString(direction["id"]), asString(direction["single_minded_proposition"]), asString(direction["hook"]))
	}
	for _, key := range []string{"logline", "want", "obstacle", "stakes", "midpoint_turn", "next_hook"} {
		parts = append(parts, asString(story[key]))
	}
	for _, scene := range scenes {
		parts = append(parts, asString(scene["id"]), asString(scene["objective"]), asString(scene["conflict"]), asString(scene["turn"]), asString(scene["result"]))
	}
	for _, beat := range beats {
		parts = append(parts, asString(beat["id"]), asString(beat["purpose"]), asString(beat["narration"]))
	}
	for _, key := range []string{"premise", "opening", "escalation", "turn", "payoff"} {
		parts = append(parts, asString(treatment[key]))
	}
	sort.Strings(parts)
	sum := sha256.Sum256([]byte(strings.Join(parts, "\n")))
	return hex.EncodeToString(sum[:])
}

func stableCreativeReviewID(parts ...string) string {
	sum := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return "auto-" + hex.EncodeToString(sum[:8])
}
