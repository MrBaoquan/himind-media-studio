package main

import (
	"strings"

	"himind-plugin/media-workbench/internal/himindjsonrpc"
)

const productionRunProjectionSchema = "himind.production-run-projection.v1"

// productionRunProjectCapability turns the Agent-owned WorkflowRun snapshot
// into an Atelier association view. It deliberately does not persist or
// mutate a run: workflow.run.get remains the source of runtime truth and
// workflow.run.feedback remains the recovery entry point.
func productionRunProjectCapability(in requestInput) (any, *himindjsonrpc.Error) {
	if len(in.WorkflowRunSnapshot) == 0 {
		return nil, himindjsonrpc.InvalidParams("workflow_run is required")
	}
	return projectProductionRun(in.WorkflowRunSnapshot, in), nil
}

func projectProductionRun(snapshot map[string]any, in requestInput) map[string]any {
	run := asMap(snapshot["run"])
	interaction := asMap(snapshot["interaction"])
	businessContext := asMap(interaction["business_context"])
	workflowInput := asMap(businessContext["input"])
	workflowFromInteraction := asMap(businessContext["workflow"])
	workflowFromSnapshot := asMap(snapshot["workflow"])
	workflowPackage := asMap(workflowFromSnapshot["package"])
	workflow := map[string]any{
		"id":             firstNonEmpty(asString(workflowFromInteraction["id"]), asString(workflowPackage["id"])),
		"version":        firstNonEmpty(asString(workflowFromInteraction["version"]), asString(workflowPackage["version"])),
		"package_digest": firstNonEmpty(asString(workflowFromInteraction["package_digest"]), asString(workflowPackage["package_digest"])),
	}
	workflow["match_status"] = "unverified"

	runID := firstNonEmpty(asString(run["run_id"]), in.WorkflowRunID)
	status := strings.ToLower(strings.TrimSpace(asString(run["status"])))
	runCreativeInput := asMap(workflowInput["creative"])
	creativeID := firstNonEmpty(asString(runCreativeInput["creative_id"]), asString(runCreativeInput["id"]), asString(workflowInput["creative_id"]))
	creativeRevision := asInt(runCreativeInput["revision"])
	if creativeRevision < 1 {
		creativeRevision = asInt(workflowInput["creative_revision"])
	}
	creative := map[string]any{
		"creative_id": creativeID,
		"revision":    creativeRevision,
		"project_id":  firstNonEmpty(asString(runCreativeInput["project_id"]), asString(workflowInput["project_id"])),
	}
	currentCreative := projectCreativeInput(in.CreativeSnapshot)
	currentCreativeID := firstNonEmpty(in.CreativeID, asString(currentCreative["creative_id"]))
	currentCreativeRevision := in.CreativeRevision
	if currentCreativeRevision < 1 {
		currentCreativeRevision = asInt(currentCreative["revision"])
	}
	currentProjectID := firstNonEmpty(in.ProjectID, asString(currentCreative["project_id"]))
	blockers := make([]map[string]any, 0)
	staleReference := false
	if runID == "" {
		blockers = append(blockers, productionRunBlocker("PRODUCTION_RUN_ID_MISSING", "run.run_id", "WorkflowRun 缺少稳定 run_id"))
	}
	if in.WorkflowRunID != "" && runID != "" && in.WorkflowRunID != runID {
		blockers = append(blockers, productionRunBlocker("PRODUCTION_RUN_ID_MISMATCH", "workflow_run_id", "传入的 workflow_run_id 与快照不一致"))
	}
	if workflow["id"] == "" || workflow["version"] == "" {
		blockers = append(blockers, productionRunBlocker("PRODUCTION_WORKFLOW_REFERENCE_MISSING", "workflow", "运行快照缺少固定的 workflow id/version"))
	}

	if binding := asMap(currentCreative["workflow_binding"]); len(binding) > 0 {
		bindingMatches := asString(binding["workflow_id"]) == asString(workflow["id"])
		bindingMatches = bindingMatches && asString(binding["version"]) == asString(workflow["version"])
		if digest := strings.TrimSpace(asString(binding["package_digest"])); digest != "" {
			bindingMatches = bindingMatches && digest == asString(workflow["package_digest"])
		}
		workflow["match_status"] = "matched"
		if !bindingMatches {
			workflow["match_status"] = "stale"
			staleReference = true
			blockers = append(blockers, productionRunBlocker("PRODUCTION_WORKFLOW_BINDING_STALE", "creative_snapshot.production.workflow_binding", "运行快照与创作稿绑定的工作流版本或摘要不一致"))
		}
	} else if workflow["id"] != "" && len(in.CreativeSnapshot) > 0 {
		workflow["match_status"] = "unbound"
	}

	statusKnown := contains([]string{"queued", "running", "waiting", "succeeded", "failed", "canceled"}, status)
	if !statusKnown {
		blockers = append(blockers, productionRunBlocker("PRODUCTION_RUN_STATUS_INVALID", "run.status", "WorkflowRun 状态无法识别"))
	}
	if creativeID == "" {
		blockers = append(blockers, productionRunBlocker("PRODUCTION_CREATIVE_INPUT_MISSING", "interaction.business_context.input.creative_id", "运行输入没有记录创作稿 ID"))
	}
	if creativeRevision < 1 {
		blockers = append(blockers, productionRunBlocker("PRODUCTION_CREATIVE_REVISION_MISSING", "interaction.business_context.input.creative_revision", "运行输入没有记录创作稿版本"))
	}
	if currentCreativeID != "" && creativeID != "" && currentCreativeID != creativeID {
		staleReference = true
		blockers = append(blockers, productionRunBlocker("PRODUCTION_CREATIVE_ID_MISMATCH", "inputs.creative.creative_id", "当前创作稿与运行输入不是同一份创作稿"))
	}
	if currentCreativeRevision > 0 && creativeRevision > 0 && currentCreativeRevision != creativeRevision {
		staleReference = true
		blockers = append(blockers, productionRunBlocker("PRODUCTION_CREATIVE_REVISION_MISMATCH", "inputs.creative.revision", "当前创作稿版本与运行输入版本不一致"))
	}
	if currentProjectID != "" && asString(creative["project_id"]) != "" && currentProjectID != asString(creative["project_id"]) {
		staleReference = true
		blockers = append(blockers, productionRunBlocker("PRODUCTION_PROJECT_ID_MISMATCH", "inputs.project_id", "当前项目与运行输入中的项目不一致"))
	}
	productionRecordRunID := firstNonEmpty(asString(in.ProductionRecord["workflow_run_id"]), asString(asMap(in.ProductionRecord["lineage"])["workflow_run_id"]))
	productionRecordMatch := "unverified"
	if len(in.ProductionRecord) > 0 {
		if productionRecordRunID == "" {
			blockers = append(blockers, productionRunBlocker("PRODUCTION_RECORD_RUN_REFERENCE_MISSING", "production_record.workflow_run_id", "ProductionRecord 没有记录关联的 WorkflowRun"))
		} else if productionRecordRunID != runID {
			staleReference = true
			productionRecordMatch = "stale"
			blockers = append(blockers, productionRunBlocker("PRODUCTION_RECORD_RUN_MISMATCH", "production_record.workflow_run_id", "ProductionRecord 关联了另一条 WorkflowRun"))
		} else {
			productionRecordMatch = "matched"
		}
	}

	projectionState := "ready"
	if staleReference {
		projectionState = "stale"
	} else if len(blockers) > 0 {
		projectionState = "blocked"
	}

	interactionRequest := asMap(snapshot["interaction_request"])
	recovery := productionRunRecovery(status, interactionRequest)
	timelineInput := asMap(workflowInput["timeline"])
	return map[string]any{
		"schema":   productionRunProjectionSchema,
		"state":    projectionState,
		"run_id":   runID,
		"workflow": workflow,
		"run": map[string]any{
			"status":           status,
			"current_step_id":  asString(run["current_step_id"]),
			"completion_mode":  asString(run["completion_mode"]),
			"runtime_provider": asString(run["runtime_provider"]),
			"workspace_ref":    asString(run["workspace_ref"]),
			"steps":            projectRunSteps(asMapSlice(run["steps"])),
			"approvals":        projectRuntimeApprovals(asMapSlice(run["approvals"])),
			"artifacts":        projectRunArtifacts(asMapSlice(run["artifacts"])),
			"error":            asString(run["error"]),
			"created_at":       asString(run["created_at"]),
			"updated_at":       asString(run["updated_at"]),
		},
		"recovery": recovery,
		"inputs": map[string]any{
			"creative":           creative,
			"current_creative":   currentCreative,
			"project_id":         asString(creative["project_id"]),
			"current_project_id": currentProjectID,
			"timeline_id":        firstNonEmpty(asString(workflowInput["timeline_id"]), asString(timelineInput["id"])),
			"timeline_revision":  maxInt(asInt(workflowInput["timeline_revision"]), asInt(timelineInput["revision"])),
		},
		"tasks":      map[string]any{"items": projectRunSteps(asMapSlice(run["steps"])), "total": len(asMapSlice(run["steps"]))},
		"candidates": projectReferences(mergeCandidateReferences(in.CandidateRefs, asMap(in.ProductionRecord["lineage"])), "candidate_id"),
		"qa_reports": projectReferences(firstNonEmptyMapSlice(in.QARefs, asMapSlice(in.ProductionRecord["qa_reports"])), "qa_id"),
		"approvals": map[string]any{
			"runtime":    projectRuntimeApprovals(asMapSlice(run["approvals"])),
			"production": projectReferences(firstNonEmptyMapSlice(in.ApprovalRefs, asMapSlice(in.ProductionRecord["approvals"])), "approval_id"),
		},
		"production_record":   projectProductionRecord(in.ProductionRecord, in.ProductionID, productionRecordRunID, productionRecordMatch),
		"interaction_request": projectInteractionRequest(interactionRequest),
		"events":              map[string]any{"count": len(asMapSlice(snapshot["events"])), "available": snapshot["events"] != nil},
		"projections":         map[string]any{"count": len(asMapSlice(snapshot["projections"])), "available": snapshot["projections"] != nil},
		"blockers":            blockers,
	}
}

func mergeCandidateReferences(references []map[string]any, lineage map[string]any) []map[string]any {
	result := append([]map[string]any(nil), references...)
	for _, id := range asStringSlice(lineage["candidate_ids"]) {
		result = append(result, map[string]any{"candidate_id": id, "source": "production_record.lineage"})
	}
	return result
}

func firstNonEmptyMapSlice(primary, fallback []map[string]any) []map[string]any {
	if len(primary) > 0 {
		return primary
	}
	return fallback
}

func projectCreativeInput(snapshot map[string]any) map[string]any {
	creative := asMap(snapshot)
	return map[string]any{
		"creative_id":      firstNonEmpty(asString(creative["creative_id"]), asString(creative["id"])),
		"revision":         asInt(creative["revision"]),
		"project_id":       firstNonEmpty(asString(creative["project_id"]), asString(asMap(creative["links"])["project_id"])),
		"workflow_binding": asMap(asMap(creative["production"])["workflow_binding"]),
		"status":           asString(creative["status"]),
	}
}

func projectRunSteps(items []map[string]any) []map[string]any {
	result := make([]map[string]any, 0, len(items))
	for _, item := range items {
		result = append(result, map[string]any{
			"step_id": asString(item["step_id"]), "title": asString(item["title"]),
			"status": asString(item["status"]), "capability_id": asString(item["capability_id"]),
			"attempt": asInt(item["attempt"]), "error": asString(item["error"]),
			"started_at": asString(item["started_at"]), "finished_at": asString(item["finished_at"]),
		})
	}
	return result
}

func projectRuntimeApprovals(items []map[string]any) []map[string]any {
	result := make([]map[string]any, 0, len(items))
	for _, item := range items {
		result = append(result, map[string]any{
			"approval_id": asString(item["approval_id"]), "capability_id": asString(item["capability_id"]),
			"risk_level": asString(item["risk_level"]), "status": asString(item["status"]),
			"owner": asString(item["owner"]), "expires_at": asString(item["expires_at"]),
		})
	}
	return result
}

func projectRunArtifacts(items []map[string]any) []map[string]any {
	result := make([]map[string]any, 0, len(items))
	for _, item := range items {
		result = append(result, map[string]any{
			"artifact_id": asString(item["artifact_id"]), "artifact_type": asString(item["artifact_type"]),
			"name": asString(item["name"]), "uri": asString(item["uri"]), "sha256": asString(item["sha256"]),
		})
	}
	return result
}

func projectReferences(items []map[string]any, primaryKey string) map[string]any {
	result := make([]map[string]any, 0, len(items))
	for _, item := range items {
		id := firstNonEmpty(asString(item[primaryKey]), asString(item["id"]), asString(item["task_id"]), asString(item["job_id"]))
		result = append(result, map[string]any{
			"id": id, "status": asString(item["status"]), "revision": asInt(item["revision"]),
			"creative_revision": asInt(item["creative_revision"]), "source": asString(item["source"]),
			"task_id": asString(item["task_id"]), "job_id": asString(item["job_id"]),
		})
	}
	return map[string]any{"items": result, "total": len(result)}
}

func projectProductionRecord(record map[string]any, id, runID, matchStatus string) map[string]any {
	if len(record) == 0 && id == "" {
		return map[string]any{"available": false}
	}
	return map[string]any{
		"available":       len(record) > 0,
		"id":              firstNonEmpty(asString(record["id"]), id),
		"workflow_run_id": runID,
		"match_status":    matchStatus,
		"revision":        asInt(record["revision"]), "status": asString(record["status"]),
		"workflow": asMap(record["workflow"]), "creative": asMap(record["creative"]),
		"lineage": asMap(record["lineage"]),
	}
}

func projectInteractionRequest(request map[string]any) map[string]any {
	if len(request) == 0 {
		return map[string]any{"available": false}
	}
	return map[string]any{
		"available":       true,
		"kind":            asString(request["kind"]),
		"title":           asString(request["title"]),
		"description":     asString(request["description"]),
		"required_action": asString(request["required_action"]),
		"status":          asString(request["status"]),
	}
}

func productionRunRecovery(status string, request map[string]any) map[string]any {
	recoverable := status == "waiting" &&
		asString(request["kind"]) == "feedback" &&
		asString(request["required_action"]) == "submit_feedback" &&
		asString(request["status"]) == "pending"
	reason := "此运行当前无需人工恢复"
	if recoverable {
		reason = "运行正在等待处理，可从 Agent 持久化记录继续"
	} else if status == "waiting" {
		reason = "运行正在等待审批或外部处理，请在 Agent 对应入口完成操作"
	} else if status == "queued" || status == "running" {
		reason = "Agent 正在调度或执行，刷新此运行可继续查看进度"
	} else if status == "failed" || status == "canceled" {
		reason = "此运行已结束；如需重试，应按原输入新建运行"
	}
	return map[string]any{
		"available": recoverable,
		"command": func() string {
			if recoverable {
				return "workflow.run.feedback"
			}
			return ""
		}(),
		"reason":                 reason,
		"requires_user_feedback": recoverable,
	}
}

func productionRunBlocker(code, path, message string) map[string]any {
	return map[string]any{"code": code, "path": path, "message": message}
}
