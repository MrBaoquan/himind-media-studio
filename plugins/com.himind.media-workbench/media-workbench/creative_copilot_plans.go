package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"himind-plugin/media-workbench/internal/himindjsonrpc"
)

const creativeCopilotPlanSchema = "himind.media-workbench.copilot-plan.v1"

func creativeCopilotPlanDir(root, creativeID string) string {
	return filepath.Join(creativeRoot(root, creativeID), "copilot-plans")
}

func creativeCopilotPlanPath(root, creativeID, planID string) string {
	return filepath.Join(creativeCopilotPlanDir(root, creativeID), planID+".json")
}

func loadCreativeCopilotPlan(root, creativeID, planID string) (map[string]any, error) {
	if !strings.HasPrefix(creativeID, "creative-") || !idPattern.MatchString(creativeID) {
		return nil, fmt.Errorf("创作稿标识无效")
	}
	var plan map[string]any
	if !strings.HasPrefix(planID, "copilot-plan-") || !idPattern.MatchString(planID) {
		return nil, fmt.Errorf("创作副驾计划标识无效")
	}
	if err := readJSON(creativeCopilotPlanPath(root, creativeID, planID), &plan); err != nil {
		return nil, fmt.Errorf("创作副驾计划不存在或无法读取")
	}
	if asString(plan["schema"]) != creativeCopilotPlanSchema || asString(plan["plan_id"]) != planID || asString(plan["creative_id"]) != creativeID {
		return nil, fmt.Errorf("创作副驾计划记录无效")
	}
	return plan, nil
}

func writeCreativeCopilotPlan(root, creativeID string, plan map[string]any) error {
	if err := os.MkdirAll(creativeCopilotPlanDir(root, creativeID), 0755); err != nil {
		return err
	}
	return writeJSON(creativeCopilotPlanPath(root, creativeID, asString(plan["plan_id"])), plan)
}

func creativeCopilotPlanPublic(plan map[string]any) map[string]any {
	public, _ := cloneMap(plan)
	delete(public, "before_timeline")
	return public
}

func creativeCopilotStageProposal(workspaceRoot, kind, targetID, targetVersion, schema, text, requestID string) (any, *himindjsonrpc.Error) {
	if kind != creativeCopilotTargetKind {
		return nil, himindjsonrpc.InvalidParams("创作副驾目标类型无效")
	}
	if _, rpcErr := creativeCopilotContext(workspaceRoot, kind, targetID, targetVersion); rpcErr != nil {
		return nil, rpcErr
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
	if schema != creativeCopilotProposalSchema {
		return nil, himindjsonrpc.InvalidParams("创作副驾提案 Schema 不匹配")
	}
	text = strings.TrimSpace(text)
	if text == "" || len(text) > 2000 || len(requestID) != 36 {
		return nil, himindjsonrpc.InvalidParams("创作副驾提案内容或请求标识无效")
	}
	projectItem, err := findCreativeCopilotProject(root, item.ID, identity.Selector.ProjectID)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	timelineItem, err := loadCreativeCopilotTimeline(root, projectItem)
	if err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	selectionLabel, err := creativeCopilotSelectionLabel(item, projectItem, timelineItem, identity.Selector.Selection)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	digest := sha256.Sum256([]byte(item.ID + "|" + targetVersion + "|" + requestID + "|" + text))
	planID := fmt.Sprintf("copilot-plan-%x", digest[:12])
	if existing, err := loadCreativeCopilotPlan(root, item.ID, planID); err == nil {
		return map[string]any{"state": "planned", "plan": creativeCopilotPlanPublic(existing)}, nil
	}
	plan := map[string]any{
		"schema": creativeCopilotPlanSchema, "plan_id": planID, "request": requestID,
		"creative_id": item.ID, "target": map[string]any{"kind": kind, "id": targetID, "version": targetVersion},
		"stage": identity.Selector.Stage, "selection": creativeCopilotSelectionData(identity.Selector.Selection, selectionLabel),
		"source_text": text, "title": "创作副驾建议", "summary": text, "status": "reviewed", "blockers": []string{}, "warnings": []string{},
		"base_creative_revision": item.Revision, "base_updated_at": item.UpdatedAt, "created_at": now(), "updated_at": now(),
	}
	if projectItem != nil {
		plan["project_id"] = projectItem.ID
		plan["base_project_revision"] = projectItem.Revision
	}
	if identity.Selector.Stage == "brief" {
		plan["kind"] = "creative_goal"
		plan["title"] = "创作目标改动"
		staged, rpcErr := creativeCopilotStageCreativeGoal(workspaceRoot, item, text, requestID)
		if rpcErr != nil {
			return nil, rpcErr
		}
		stagedMap := asMap(staged)
		domainPlan := asMap(stagedMap["plan"])
		if domainPlanID := asString(domainPlan["plan_id"]); domainPlanID != "" {
			plan["domain_plan_id"] = domainPlanID
			plan["status"] = "pending_confirmation"
			plan["summary"] = firstNonEmpty(asString(domainPlan["intent"]), text)
		}
	} else if identity.Selector.Stage == "cut" && timelineItem != nil {
		plan["kind"] = "timeline_commands"
		plan["title"] = "时间线动作计划"
		plan["base_timeline_revision"] = timelineItem.Revision
		plan["before_timeline"] = cloneTimeline(*timelineItem)
		if projectItem != nil {
			plan["project_id"] = projectItem.ID
		}
		planned := timelineCommandPlanCapability(requestInput{Timeline: *timelineItem, CommandText: text})
		plannedMap := asMap(planned)
		plan["timeline_plan"] = plannedMap
		plan["summary"] = firstNonEmpty(asString(plannedMap["formatted"]), text)
		if blockers := asStringSlice(plannedMap["blockers"]); len(blockers) > 0 {
			plan["status"] = "blocked"
			plan["blockers"] = blockers
		} else if asString(plannedMap["state"]) == "ready" {
			plan["status"] = "pending_confirmation"
		} else {
			plan["status"] = "blocked"
			plan["blockers"] = []string{"TIMELINE_PLAN_NOT_READY"}
		}
	} else if section := creativeCopilotCreativeSection(identity.Selector.Stage); section != "" {
		plan["kind"] = "creative_sections"
		plan["title"] = map[string]string{"story": "故事与脚本草稿", "storyboard": "分镜草稿"}[section]
		plan["section"] = section
		staged, rpcErr := creativeCopilotStageCreativeSections(workspaceRoot, item, section, text)
		if rpcErr != nil {
			return nil, rpcErr
		}
		domainPlan := asMap(asMap(staged)["plan"])
		if domainPlanID := asString(domainPlan["plan_id"]); domainPlanID != "" {
			plan["domain_plan_id"] = domainPlanID
			plan["status"] = "pending_confirmation"
			plan["summary"] = firstNonEmpty(asString(domainPlan["intent"]), text)
			plan["impact"] = domainPlan["impact"]
			plan["planner"] = domainPlan["planner"]
			plan["warnings"] = append(asStringSlice(plan["warnings"]), "保存计划会调用当前文本模型生成结构化草稿；应用前不会写入创作稿。")
		}
	} else if identity.Selector.Stage == "review" {
		plan["kind"] = "creative_review"
		plan["title"] = "创作稿复核"
		plan["status"] = "pending_confirmation"
		plan["summary"] = "运行现有规则型创作复核，并写入检查发现与待处理意见。"
		plan["warnings"] = []string{"复核会生成新的创作稿版本，但不会自动修改正文；该项没有通用撤销。"}
	} else if identity.Selector.Stage == "deliver" {
		plan["kind"] = "render_job"
		plan["title"] = "导出任务计划"
		plan["status"] = "pending_confirmation"
		plan["summary"] = "使用当前已保存时间线启动后台导出任务。"
		plan["warnings"] = []string{"确认后会启动后台渲染 Job；可在 Job 卡刷新状态或取消，完成后另存产物。"}
		if projectItem == nil || timelineItem == nil {
			plan["status"] = "blocked"
			plan["blockers"] = []string{"PROJECT_TIMELINE_REQUIRED"}
		} else {
			plan["project_id"] = projectItem.ID
			plan["base_project_revision"] = projectItem.Revision
			plan["base_timeline_revision"] = timelineItem.Revision
			plan["render_plan"] = map[string]any{
				"project_id": projectItem.ID, "timeline_revision": timelineItem.Revision,
				"duration_frames": timelineItem.DurationFrames, "has_clips": creativeCopilotTimelineHasClips(timelineItem),
				"track_count": len(timelineItem.Tracks),
			}
			if !creativeCopilotTimelineHasClips(timelineItem) {
				plan["status"] = "blocked"
				plan["blockers"] = []string{"TIMELINE_HAS_NO_CLIPS"}
			}
		}
	}
	if err := writeCreativeCopilotPlan(root, item.ID, plan); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	return map[string]any{"state": "planned", "plan": creativeCopilotPlanPublic(plan)}, nil
}

func creativeCopilotStageCreativeGoal(workspaceRoot string, item creativePackage, goal, requestID string) (any, *himindjsonrpc.Error) {
	params, err := json.Marshal(map[string]any{
		"workspace_root": workspaceRoot,
		"target":         map[string]any{"kind": "creative-goal", "id": item.ID, "version": strconv.Itoa(item.Revision)},
		"schema":         creativeConversationProposalSchema, "text": goal, "request": requestID,
	})
	if err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	return creativeConversation(himindjsonrpc.Request{Method: "media.workbench.conversation.proposal.stage", Params: params})
}

func creativeCopilotCreativeSection(stage string) string {
	switch stage {
	case "plan":
		return "story"
	case "board":
		return "storyboard"
	default:
		return ""
	}
}

func creativeCopilotStageCreativeSections(workspaceRoot string, item creativePackage, section, instruction string) (any, *himindjsonrpc.Error) {
	return creativeAIDraftPlan(requestInput{
		WorkspaceRoot: workspaceRoot,
		CreativeID:    item.ID,
		Section:       section,
		Instruction:   instruction,
		TargetRef:     "copilot:" + section,
	})
}

func creativeCopilotBlockerStrings(value any) []string {
	result := make([]string, 0)
	for _, entry := range asAnySlice(value) {
		if text := strings.TrimSpace(asString(entry)); text != "" {
			result = append(result, text)
			continue
		}
		item := asMap(entry)
		if text := firstNonEmpty(asString(item["message"]), asString(item["code"])); text != "" {
			result = append(result, text)
		}
	}
	return uniqueStrings(result)
}
func creativeCopilotPlanList(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	if !idPattern.MatchString(in.CreativeID) {
		return nil, himindjsonrpc.InvalidParams("creative_id is required")
	}
	item, err := loadCreative(root, in.CreativeID)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	plans := make([]map[string]any, 0)
	entries, readErr := os.ReadDir(creativeCopilotPlanDir(root, item.ID))
	if readErr != nil && !os.IsNotExist(readErr) {
		return nil, himindjsonrpc.InternalError(readErr.Error())
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		var plan map[string]any
		if err := readJSON(filepath.Join(creativeCopilotPlanDir(root, item.ID), entry.Name()), &plan); err == nil {
			plans = append(plans, creativeCopilotPlanPublic(plan))
		}
	}
	sort.Slice(plans, func(i, j int) bool { return asString(plans[i]["updated_at"]) > asString(plans[j]["updated_at"]) })
	jobs := make([]job, 0)
	if projectItem, projectErr := findCreativeCopilotProject(root, item.ID, ""); projectErr == nil && projectItem != nil {
		jobs = projectJobs(root, projectItem.ID)
		sort.Slice(jobs, func(i, j int) bool { return jobs[i].UpdatedAt > jobs[j].UpdatedAt })
		if len(jobs) > 12 {
			jobs = jobs[:12]
		}
	}
	return map[string]any{"state": "ready", "plans": plans, "jobs": jobs}, nil
}

func creativeCopilotPlanReject(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	plan, err := loadCreativeCopilotPlan(root, in.CreativeID, in.PlanID)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	if asString(plan["status"]) == "applied" || asString(plan["status"]) == "undone" {
		return map[string]any{"state": "blocked", "blockers": []string{"PLAN_ALREADY_EXECUTED"}}, nil
	}
	plan["status"] = "rejected"
	plan["updated_at"] = now()
	if err := writeCreativeCopilotPlan(root, in.CreativeID, plan); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	return map[string]any{"state": "rejected", "plan": creativeCopilotPlanPublic(plan)}, nil
}

func creativeCopilotPlanApply(in requestInput) (any, *himindjsonrpc.Error) {
	confirmed := in.Confirmed != nil && *in.Confirmed
	if !confirmed {
		return map[string]any{"state": "blocked", "blockers": []string{"USER_CONFIRMATION_REQUIRED"}}, nil
	}
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	plan, err := loadCreativeCopilotPlan(root, in.CreativeID, in.PlanID)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	if asString(plan["status"]) == "applied" {
		return map[string]any{"state": "noop", "plan": creativeCopilotPlanPublic(plan)}, nil
	}
	if asString(plan["status"]) != "pending_confirmation" {
		return map[string]any{"state": "blocked", "blockers": []string{"PLAN_NOT_READY"}, "plan": creativeCopilotPlanPublic(plan)}, nil
	}
	switch asString(plan["kind"]) {
	case "creative_goal", "creative_sections":
		confirmedValue := true
		result, rpcErr := creativeAIDraftApply(requestInput{
			WorkspaceRoot: in.WorkspaceRoot, CreativeID: in.CreativeID, PlanID: asString(plan["domain_plan_id"]),
			ExpectedUpdatedAt: asString(plan["base_updated_at"]), Confirmed: &confirmedValue,
		})
		if rpcErr != nil {
			if strings.Contains(rpcErr.Message, "creative was changed") || strings.Contains(rpcErr.Message, "base revision is stale") {
				plan["status"] = "stale"
				plan["blockers"] = []string{"CREATIVE_CHANGED_SINCE_PROPOSAL"}
				plan["updated_at"] = now()
				_ = writeCreativeCopilotPlan(root, in.CreativeID, plan)
				return map[string]any{"state": "stale", "blockers": []string{"CREATIVE_CHANGED_SINCE_PROPOSAL"}, "plan": creativeCopilotPlanPublic(plan)}, nil
			}
			return nil, rpcErr
		}
		item := asMap(result)["creative"].(creativePackage)
		plan["status"] = "applied"
		plan["applied_revision"] = item.Revision
		plan["applied_updated_at"] = item.UpdatedAt
		plan["updated_at"] = now()
		if err := writeCreativeCopilotPlan(root, in.CreativeID, plan); err != nil {
			return nil, himindjsonrpc.InternalError(err.Error())
		}
		return map[string]any{"state": "applied", "plan": creativeCopilotPlanPublic(plan), "creative": item}, nil
	case "timeline_commands":
		projectID := asString(plan["project_id"])
		if projectID == "" {
			return map[string]any{"state": "blocked", "blockers": []string{"PROJECT_REQUIRED"}}, nil
		}
		current, loadErr := loadCreativeCopilotTimeline(root, &project{ID: projectID})
		if loadErr != nil || current == nil {
			return map[string]any{"state": "blocked", "blockers": []string{"TIMELINE_UNAVAILABLE"}}, nil
		}
		if current.Revision != asInt(plan["base_timeline_revision"]) {
			plan["status"] = "stale"
			plan["updated_at"] = now()
			_ = writeCreativeCopilotPlan(root, in.CreativeID, plan)
			return map[string]any{"state": "stale", "blockers": []string{"TIMELINE_REVISION_CHANGED"}, "plan": creativeCopilotPlanPublic(plan)}, nil
		}
		commands := timelineCommandsFromPlan(plan)
		if len(commands) == 0 {
			return map[string]any{"state": "blocked", "blockers": []string{"PLAN_HAS_NO_COMMANDS"}}, nil
		}
		next, blockers := applyTimelineCommands(*current, commands)
		if len(blockers) > 0 {
			plan["status"] = "blocked"
			plan["blockers"] = blockers
			plan["updated_at"] = now()
			_ = writeCreativeCopilotPlan(root, in.CreativeID, plan)
			return map[string]any{"state": "blocked", "blockers": blockers, "plan": creativeCopilotPlanPublic(plan)}, nil
		}
		saved, saveErr := timelineSaveCapability(requestInput{
			WorkspaceRoot: in.WorkspaceRoot, ProjectID: projectID, Timeline: next, Commands: commands, ExpectedRevision: current.Revision,
		})
		if saveErr != nil {
			return nil, saveErr
		}
		if !asBool(asMap(saved)["ok"]) {
			return map[string]any{"state": "blocked", "blockers": asStringSlice(asMap(saved)["blockers"]), "plan": creativeCopilotPlanPublic(plan)}, nil
		}
		plan["status"] = "applied"
		plan["applied_revision"] = asInt(asMap(saved)["revision"])
		plan["updated_at"] = now()
		if err := writeCreativeCopilotPlan(root, in.CreativeID, plan); err != nil {
			return nil, himindjsonrpc.InternalError(err.Error())
		}
		return map[string]any{"state": "applied", "plan": creativeCopilotPlanPublic(plan), "timeline": asMap(saved)["timeline"]}, nil
	case "creative_review":
		result, rpcErr := creativeReviewRunCapability(requestInput{
			WorkspaceRoot: in.WorkspaceRoot, CreativeID: in.CreativeID, ExpectedUpdatedAt: asString(plan["base_updated_at"]),
		})
		if rpcErr != nil {
			if strings.Contains(rpcErr.Message, "creative was changed") {
				plan["status"] = "stale"
				plan["blockers"] = []string{"CREATIVE_CHANGED_SINCE_PROPOSAL"}
				plan["updated_at"] = now()
				_ = writeCreativeCopilotPlan(root, in.CreativeID, plan)
				return map[string]any{"state": "stale", "blockers": []string{"CREATIVE_CHANGED_SINCE_PROPOSAL"}, "plan": creativeCopilotPlanPublic(plan)}, nil
			}
			return nil, rpcErr
		}
		item := asMap(result)["creative"].(creativePackage)
		review := asMap(asMap(result)["review"])
		plan["status"] = "applied"
		plan["applied_revision"] = item.Revision
		plan["applied_updated_at"] = item.UpdatedAt
		plan["review_status"] = asString(review["status"])
		plan["review_blockers"] = creativeCopilotBlockerStrings(review["blockers"])
		plan["updated_at"] = now()
		if err := writeCreativeCopilotPlan(root, in.CreativeID, plan); err != nil {
			return nil, himindjsonrpc.InternalError(err.Error())
		}
		return map[string]any{"state": "applied", "plan": creativeCopilotPlanPublic(plan), "creative": item, "review": review}, nil
	case "render_job":
		projectID := asString(plan["project_id"])
		if projectID == "" {
			return map[string]any{"state": "blocked", "blockers": []string{"PROJECT_REQUIRED"}, "plan": creativeCopilotPlanPublic(plan)}, nil
		}
		currentProject, projectErr := loadProject(root, projectID)
		if projectErr != nil {
			return map[string]any{"state": "blocked", "blockers": []string{"PROJECT_UNAVAILABLE"}, "plan": creativeCopilotPlanPublic(plan)}, nil
		}
		if asInt(plan["base_project_revision"]) > 0 && currentProject.Revision != asInt(plan["base_project_revision"]) {
			plan["status"] = "stale"
			plan["blockers"] = []string{"PROJECT_REVISION_CHANGED"}
			plan["updated_at"] = now()
			_ = writeCreativeCopilotPlan(root, in.CreativeID, plan)
			return map[string]any{"state": "stale", "blockers": []string{"PROJECT_REVISION_CHANGED"}, "plan": creativeCopilotPlanPublic(plan)}, nil
		}
		current, loadErr := loadCreativeCopilotTimeline(root, &currentProject)
		if loadErr != nil || current == nil {
			return map[string]any{"state": "blocked", "blockers": []string{"TIMELINE_UNAVAILABLE"}, "plan": creativeCopilotPlanPublic(plan)}, nil
		}
		if current.Revision != asInt(plan["base_timeline_revision"]) {
			plan["status"] = "stale"
			plan["blockers"] = []string{"TIMELINE_REVISION_CHANGED"}
			plan["updated_at"] = now()
			_ = writeCreativeCopilotPlan(root, in.CreativeID, plan)
			return map[string]any{"state": "stale", "blockers": []string{"TIMELINE_REVISION_CHANGED"}, "plan": creativeCopilotPlanPublic(plan)}, nil
		}
		rendered, renderErr := renderStart(requestInput{
			WorkspaceRoot: in.WorkspaceRoot, ProjectID: projectID, Timeline: *current,
			Background: true, RenderRetention: renderWorkingDraft,
		})
		if renderErr != nil {
			return nil, renderErr
		}
		renderedMap := asMap(rendered)
		jobValue, hasJob := renderedMap["job"]
		if !hasJob {
			blockers := creativeCopilotBlockerStrings(renderedMap["blockers"])
			if len(blockers) == 0 {
				blockers = []string{"RENDER_START_BLOCKED"}
			}
			plan["status"] = "blocked"
			plan["blockers"] = blockers
			plan["updated_at"] = now()
			_ = writeCreativeCopilotPlan(root, in.CreativeID, plan)
			return map[string]any{"state": "blocked", "blockers": blockers, "plan": creativeCopilotPlanPublic(plan)}, nil
		}
		jobItem := asMap(jobValue)
		plan["status"] = "applied"
		plan["job_id"] = asString(jobItem["job_id"])
		plan["job_status"] = asString(jobItem["status"])
		plan["applied_revision"] = current.Revision
		plan["updated_at"] = now()
		if err := writeCreativeCopilotPlan(root, in.CreativeID, plan); err != nil {
			return nil, himindjsonrpc.InternalError(err.Error())
		}
		return map[string]any{"state": "applied", "plan": creativeCopilotPlanPublic(plan), "job": jobItem}, nil
	default:
		return map[string]any{"state": "blocked", "blockers": []string{"PLAN_IS_REVIEW_ONLY"}, "plan": creativeCopilotPlanPublic(plan)}, nil
	}
}

func creativeCopilotPlanUndo(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	plan, err := loadCreativeCopilotPlan(root, in.CreativeID, in.PlanID)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	if asString(plan["status"]) != "applied" {
		return map[string]any{"state": "blocked", "blockers": []string{"PLAN_NOT_APPLIED"}}, nil
	}
	switch asString(plan["kind"]) {
	case "creative_goal", "creative_sections":
		item, loadErr := loadCreative(root, in.CreativeID)
		if loadErr != nil {
			return nil, himindjsonrpc.InvalidParams(loadErr.Error())
		}
		result, rpcErr := creativeAIDraftUndo(requestInput{
			WorkspaceRoot: in.WorkspaceRoot, CreativeID: in.CreativeID, PlanID: asString(plan["domain_plan_id"]), ExpectedUpdatedAt: item.UpdatedAt,
		})
		if rpcErr != nil {
			if strings.Contains(rpcErr.Message, "no longer the latest revision") || strings.Contains(rpcErr.Message, "base revision is stale") {
				plan["status"] = "stale"
				plan["blockers"] = []string{"CREATIVE_CHANGED_SINCE_APPLY"}
				plan["updated_at"] = now()
				_ = writeCreativeCopilotPlan(root, in.CreativeID, plan)
				return map[string]any{"state": "blocked", "blockers": []string{"CREATIVE_CHANGED_SINCE_APPLY"}, "plan": creativeCopilotPlanPublic(plan)}, nil
			}
			return nil, rpcErr
		}
		restored := asMap(result)["creative"].(creativePackage)
		plan["status"] = "undone"
		plan["undone_revision"] = restored.Revision
		plan["updated_at"] = now()
		_ = writeCreativeCopilotPlan(root, in.CreativeID, plan)
		return map[string]any{"state": "undone", "plan": creativeCopilotPlanPublic(plan), "creative": restored}, nil
	case "timeline_commands":
		projectID := asString(plan["project_id"])
		current, loadErr := loadCreativeCopilotTimeline(root, &project{ID: projectID})
		if loadErr != nil || current == nil {
			return map[string]any{"state": "blocked", "blockers": []string{"TIMELINE_UNAVAILABLE"}}, nil
		}
		if current.Revision != asInt(plan["applied_revision"]) {
			plan["status"] = "stale"
			plan["blockers"] = []string{"TIMELINE_CHANGED_SINCE_APPLY"}
			plan["updated_at"] = now()
			_ = writeCreativeCopilotPlan(root, in.CreativeID, plan)
			return map[string]any{"state": "blocked", "blockers": []string{"TIMELINE_CHANGED_SINCE_APPLY"}, "plan": creativeCopilotPlanPublic(plan)}, nil
		}
		var beforeDoc timelineDoc
		rawBefore, _ := json.Marshal(plan["before_timeline"])
		if err := json.Unmarshal(rawBefore, &beforeDoc); err != nil || beforeDoc.Revision == 0 {
			return map[string]any{"state": "blocked", "blockers": []string{"UNDO_SNAPSHOT_MISSING"}}, nil
		}
		saved, saveErr := timelineSaveCapability(requestInput{WorkspaceRoot: in.WorkspaceRoot, ProjectID: projectID, Timeline: beforeDoc, ExpectedRevision: current.Revision})
		if saveErr != nil {
			return nil, saveErr
		}
		if !asBool(asMap(saved)["ok"]) {
			return map[string]any{"state": "blocked", "blockers": asStringSlice(asMap(saved)["blockers"])}, nil
		}
		plan["status"] = "undone"
		plan["undone_revision"] = asInt(asMap(saved)["revision"])
		plan["updated_at"] = now()
		_ = writeCreativeCopilotPlan(root, in.CreativeID, plan)
		return map[string]any{"state": "undone", "plan": creativeCopilotPlanPublic(plan), "timeline": asMap(saved)["timeline"]}, nil
	case "creative_review":
		return map[string]any{"state": "blocked", "blockers": []string{"PLAN_IS_NOT_UNDOABLE", "USE_CREATIVE_REVISION_HISTORY"}, "plan": creativeCopilotPlanPublic(plan)}, nil
	case "render_job":
		return map[string]any{"state": "blocked", "blockers": []string{"PLAN_IS_NOT_UNDOABLE", "CANCEL_JOB_FROM_JOB_CARD"}, "plan": creativeCopilotPlanPublic(plan)}, nil
	default:
		return map[string]any{"state": "blocked", "blockers": []string{"PLAN_IS_REVIEW_ONLY"}, "plan": creativeCopilotPlanPublic(plan)}, nil
	}
}

func timelineCommandsFromPlan(plan map[string]any) []timelineCommand {
	planned := asMap(plan["timeline_plan"])
	raw, _ := json.Marshal(planned["commands"])
	var commands []timelineCommand
	_ = json.Unmarshal(raw, &commands)
	return commands
}
