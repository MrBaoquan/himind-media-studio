package main

import (
	"fmt"
	"strings"

	"himind-plugin/media-workbench/internal/himindjsonrpc"
)

type shotTakeQAAssessment struct {
	Shot map[string]any
	Take map[string]any
	QA   map[string]any
}

func assessShotTakeQA(root, workspaceRoot string, item creativePackage, shots []map[string]any, shotIndex, takeIndex int, times string) (shotTakeQAAssessment, *himindjsonrpc.Error) {
	shot := shots[shotIndex]
	takes := asMapSlice(shot["takes"])
	take := takes[takeIndex]
	shotID := strings.TrimSpace(asString(shot["id"]))
	takeID := strings.TrimSpace(asString(take["id"]))
	path := strings.TrimSpace(asString(take["path"]))
	if path == "" {
		path = asString(asMap(take["generation_manifest"])["path"])
	}
	if path == "" {
		return shotTakeQAAssessment{}, himindjsonrpc.InvalidParams("take has no media path")
	}
	resolvedPath, pathErr := workspaceFile(root, path)
	if pathErr != nil {
		return shotTakeQAAssessment{}, himindjsonrpc.InvalidParams("take media is unavailable: " + pathErr.Error())
	}
	mediaHash, hashErr := fileSHA256(resolvedPath)
	if hashErr != nil {
		return shotTakeQAAssessment{}, himindjsonrpc.InvalidParams("take media cannot be checked: " + hashErr.Error())
	}
	visualResult, visualErr := qualityVisual(requestInput{WorkspaceRoot: workspaceRoot, ProjectID: asString(item.Links["project_id"]), VideoPath: path, Times: times})
	if visualErr != nil {
		return shotTakeQAAssessment{}, visualErr
	}
	visual, _ := visualResult.(visualReport)
	checks := append([]map[string]any{}, []map[string]any{
		{"id": "take_kind", "status": statusFor(isShotVideoPath(path)), "level": "error", "detail": fmt.Sprintf("kind=%s", asString(take["kind"]))},
	}...)
	findings := make([]map[string]any, 0)
	warnings := make([]string, 0)
	takeHash := strings.TrimSpace(asString(take["sha256"]))
	if takeHash != "" && !strings.EqualFold(takeHash, mediaHash) {
		findings = append(findings, issue("TAKE_MEDIA_CHANGED", "take", "视频文件内容已变化，当前版本的素材身份与检查目标不一致", "重新挂载为新 Take 后再检查"))
	} else if takeHash == "" {
		take["sha256"] = mediaHash
	}
	visualPassed := visual.OK
	if !isShotVideoPath(path) {
		findings = append(findings, issue("TAKE_NOT_VIDEO", "take", "Take 不是视频文件", "选择视频 Take 或改用图片 QA"))
	}
	requested := strings.TrimSpace(asString(asMap(take["generation_manifest"])["requested_resolution"]))
	width := asInt(visual.Metrics["width"])
	if requested == "480p" && width > 480 {
		warnings = append(warnings, fmt.Sprintf("请求 480p，但实际宽度为 %dpx", width))
	}
	if requested == "720p" && width > 720 {
		warnings = append(warnings, fmt.Sprintf("请求 720p，但实际宽度为 %dpx", width))
	}
	continuity := asMap(shot["continuity"])
	previousID := strings.TrimSpace(asString(continuity["previous_shot_id"]))
	firstFrame := strings.TrimSpace(asString(continuity["first_frame_ref"]))
	if previousID != "" && firstFrame == "" {
		findings = append(findings, issue("CONTINUITY_FRAME_MISSING", "continuity", "已设置上一镜头但没有首帧参考", "重新执行 continuity.prepare"))
	}
	if previousID != "" {
		previousTakeID := strings.TrimSpace(asString(continuity["previous_take_id"]))
		for _, previous := range shots {
			if strings.TrimSpace(asString(previous["id"])) != previousID {
				continue
			}
			if current := strings.TrimSpace(asString(previous["selected_take_id"])); previousTakeID != "" && current != "" && current != previousTakeID {
				warnings = append(warnings, "上一镜头当前采用 Take 已变化，请重新提取连续性尾帧")
			}
		}
	}
	if len(asStringSlice(shot["character_ids"])) > 0 && len(asStringSlice(shot["reference_assets"])) == 0 {
		warnings = append(warnings, "镜头包含角色但没有参考资产，角色/服装连续性未知")
	}
	qa := map[string]any{
		"schema": "himind.shot-take-qa.v1", "shot_id": shotID, "take_id": takeID,
		"passed": visualPassed && len(findings) == 0, "media_sha256": mediaHash, "visual": visual, "checks": checks,
		"findings": append(visual.Findings, findings...), "warnings": append(visual.Warnings, warnings...),
		"continuity": map[string]any{"previous_shot_id": previousID, "previous_take_id": asString(continuity["previous_take_id"]), "first_frame_ref": firstFrame, "review_status": "needs_manual_review"},
	}
	take["qa"] = qa
	take["qa_status"] = map[bool]string{true: "passed", false: "failed"}[qa["passed"].(bool)]
	takes[takeIndex] = take
	shot["takes"] = anyMapSlice(takes)
	if strings.TrimSpace(asString(shot["selected_take_id"])) == takeID {
		shot["qa_status"] = take["qa_status"]
	}
	shots[shotIndex] = shot
	return shotTakeQAAssessment{Shot: shot, Take: take, QA: qa}, nil
}

func shotTakeQACapability(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	item, err := loadCreative(root, in.CreativeID)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	shotID := strings.TrimSpace(in.ShotID)
	takeID := strings.TrimSpace(in.TakeID)
	if shotID == "" || takeID == "" {
		return nil, himindjsonrpc.InvalidParams("shot_id and take_id are required")
	}
	shots := asMapSlice(asMap(item.Storyboard)["shots"])
	shotIndex, takeIndex := -1, -1
	for index, shot := range shots {
		if strings.TrimSpace(asString(shot["id"])) != shotID {
			continue
		}
		shotIndex = index
		for ti, take := range asMapSlice(shot["takes"]) {
			if strings.TrimSpace(asString(take["id"])) == takeID {
				takeIndex = ti
				break
			}
		}
		break
	}
	if shotIndex < 0 {
		return nil, himindjsonrpc.InvalidParams("shot not found: " + shotID)
	}
	if takeIndex < 0 {
		return nil, himindjsonrpc.InvalidParams("take not found: " + takeID)
	}
	assessment, rpcErr := assessShotTakeQA(root, in.WorkspaceRoot, item, shots, shotIndex, takeIndex, in.Times)
	if rpcErr != nil {
		return nil, rpcErr
	}
	storyboard := asMap(item.Storyboard)
	storyboard["shots"] = anyMapSlice(shots)
	item.Storyboard = storyboard
	item.Revision++
	item.Status = "draft"
	item.Approval = map[string]any{"approved_revision": 0}
	if err := writeCreative(root, &item); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	return map[string]any{"state": "ready", "creative": item, "shot": assessment.Shot, "take": assessment.Take, "qa": assessment.QA}, nil
}

func shotTakeQABatchCapability(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	item, err := loadCreative(root, in.CreativeID)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	if in.ExpectedUpdatedAt != "" && in.ExpectedUpdatedAt != item.UpdatedAt {
		return nil, himindjsonrpc.InvalidParams("creative changed since the snapshot was loaded")
	}
	filter := map[string]bool{}
	for _, id := range in.ShotIDs {
		if id = strings.TrimSpace(id); id != "" {
			filter[id] = true
		}
	}
	shots := asMapSlice(asMap(item.Storyboard)["shots"])
	results := make([]map[string]any, 0, len(shots))
	blockers := make([]map[string]any, 0)
	for shotIndex, shot := range shots {
		shotID := strings.TrimSpace(asString(shot["id"]))
		if len(filter) > 0 && !filter[shotID] {
			continue
		}
		takeID := strings.TrimSpace(asString(shot["selected_take_id"]))
		if shotID == "" || takeID == "" {
			continue
		}
		takeIndex := -1
		for index, take := range asMapSlice(shot["takes"]) {
			if strings.TrimSpace(asString(take["id"])) == takeID {
				takeIndex = index
				break
			}
		}
		if takeIndex < 0 {
			blockers = append(blockers, map[string]any{"code": "TAKE_NOT_FOUND", "shot_id": shotID, "take_id": takeID, "message": "已采用 Take 不存在"})
			continue
		}
		selectedTake := asMapSlice(shot["takes"])[takeIndex]
		takePath := firstNonEmpty(asString(selectedTake["path"]), asString(asMap(selectedTake["generation_manifest"])["path"]))
		if !isShotVideoPath(takePath) {
			continue
		}
		assessment, rpcErr := assessShotTakeQA(root, in.WorkspaceRoot, item, shots, shotIndex, takeIndex, in.Times)
		if rpcErr != nil {
			blockers = append(blockers, map[string]any{"code": "TAKE_QA_FAILED", "shot_id": shotID, "take_id": takeID, "message": rpcErr.Message})
			continue
		}
		status := asString(assessment.Take["qa_status"])
		result := map[string]any{"shot_id": shotID, "take_id": takeID, "status": status, "warnings": assessment.QA["warnings"], "findings": assessment.QA["findings"]}
		results = append(results, result)
		if status != "passed" {
			blockers = append(blockers, map[string]any{"code": "TAKE_QA_BLOCKED", "shot_id": shotID, "take_id": takeID, "message": "镜头 Take 未通过检查"})
		}
	}
	if len(results) == 0 {
		return map[string]any{"state": "blocked", "blockers": append(blockers, map[string]any{"code": "NO_SELECTED_VIDEO_TAKES", "message": "没有可检查的已采用视频 Take"})}, nil
	}
	storyboard := asMap(item.Storyboard)
	storyboard["shots"] = anyMapSlice(shots)
	item.Storyboard = storyboard
	item.Revision++
	item.Status = "draft"
	item.Approval = map[string]any{"approved_revision": 0}
	if err := writeCreative(root, &item); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	state := "ready"
	if len(blockers) > 0 {
		state = "blocked"
	}
	return map[string]any{"state": state, "creative": item, "checked_count": len(results), "results": results, "blockers": blockers}, nil
}
