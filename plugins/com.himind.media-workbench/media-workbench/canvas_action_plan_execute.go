package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"

	"himind-plugin/media-workbench/internal/canvascontract"
	"himind-plugin/media-workbench/internal/himindjsonrpc"
)

const canvasInvocationLedgerSchema = "himind.video.canvas-action-plan-invocations.v1"

type canvasInvocationRecord struct {
	Schema       string         `json:"schema"`
	PlanID       string         `json:"plan_id"`
	CreativeID   string         `json:"creative_id"`
	EffectKey    string         `json:"effect_key"`
	CapabilityID string         `json:"capability_id"`
	InputSHA256  string         `json:"input_sha256"`
	Status       string         `json:"status"`
	Attempts     int            `json:"attempts"`
	Result       map[string]any `json:"result,omitempty"`
	Error        string         `json:"error,omitempty"`
	CreatedAt    string         `json:"created_at"`
	UpdatedAt    string         `json:"updated_at"`
}

type canvasInvocationLedger struct {
	Schema string                   `json:"schema"`
	Items  []canvasInvocationRecord `json:"items"`
}

type canvasInvocationDispatcher func(string, map[string]any) (map[string]any, error)
type canvasInvocationSnapshotResolver func(string, map[string]any) (map[string]any, error)

var canvasActionPlanDispatcher canvasInvocationDispatcher
var canvasInvocationSnapshot canvasInvocationSnapshotResolver

// canvasV2ActionPlanExecuteCapability executes the generic invocations of an
// already-applied Canvas Action Plan. Canvas mutations and external effects stay
// separate so a failed paid call can never be retried by replaying local edits.
func canvasV2ActionPlanExecuteCapability(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	item, err := loadCreative(root, in.CreativeID)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	if in.ExpectedUpdatedAt != "" && in.ExpectedUpdatedAt != item.UpdatedAt {
		return nil, himindjsonrpc.InvalidParams("creative was changed; refresh before executing canvas action plan")
	}
	if in.Plan == nil {
		return nil, himindjsonrpc.InvalidParams("plan is required")
	}
	plan, planErr := canvasActionPlanFromMap(in.Plan)
	if planErr != nil {
		return nil, himindjsonrpc.InvalidParams(planErr.Error())
	}
	if err := plan.Validate(); err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	if len(plan.Invocations) == 0 {
		return map[string]any{"state": "no_invocations", "plan_id": plan.PlanID, "receipts": []any{}, "blockers": []any{}}, nil
	}
	record, ok, ledgerErr := findAppliedCanvasActionPlan(root, item.ID, plan.PlanID)
	if ledgerErr != nil {
		return nil, himindjsonrpc.InternalError(ledgerErr.Error())
	}
	if !ok {
		return blockedCanvasActionPlan("CANVAS_ACTION_PLAN_NOT_APPLIED", "plan_id", "动作计划尚未应用到画布，不能执行副作用")
	}
	if asString(record.Plan["status"]) != "" && asString(record.Plan["status"]) != "applied" {
		return blockedCanvasActionPlan("CANVAS_ACTION_PLAN_NOT_APPLIED", "plan_id", "动作计划尚未应用到画布")
	}
	confirmed := in.Confirmed != nil && *in.Confirmed
	if plan.Approval.Required {
		if !confirmed {
			return blockedCanvasActionPlan("CANVAS_ACTION_PLAN_CONFIRMATION_REQUIRED", "approval", "该动作计划需要用户确认后才能执行")
		}
		if expected := strings.TrimSpace(plan.Approval.ConfirmationToken); expected != "" && expected != strings.TrimSpace(in.ConfirmationToken) {
			return blockedCanvasActionPlan("CANVAS_ACTION_PLAN_CONFIRMATION_MISMATCH", "confirmation_token", "确认令牌不匹配")
		}
	}
	dispatcher := canvasActionPlanDispatcher
	if dispatcher == nil {
		dispatcher = dispatchCanvasInvocation
	}
	receipts, blockers, executeErr := executeCanvasActionPlanInvocations(root, item, plan, confirmed, dispatcher)
	if executeErr != nil {
		return nil, himindjsonrpc.InternalError(executeErr.Error())
	}
	projectedItem, projectedDocument, projectionBlockers, projectionErr := projectCanvasInvocationOutputs(root, item.ID, plan)
	if projectionErr != nil {
		return nil, himindjsonrpc.InternalError(projectionErr.Error())
	}
	blockers = append(blockers, projectionBlockers...)
	state := "executed"
	if len(blockers) > 0 {
		state = "blocked"
		if len(receipts) > 0 {
			state = "partial"
		}
	}
	payload := map[string]any{
		"state": state, "plan_id": plan.PlanID, "creative_id": item.ID,
		"receipts": receipts, "blockers": blockers, "executed_count": len(receipts),
		"projected": projectedItem != nil,
	}
	if projectedItem != nil {
		payload["creative"] = projectedItem
		payload["document"] = projectedDocument
		payload["creative_revision"] = projectedItem.Revision
		payload["canvas_revision"] = projectedItem.Revision
	}
	return payload, nil
}

func canvasV2ActionPlanRecoverCapability(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	item, err := loadCreative(root, in.CreativeID)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	planID := strings.TrimSpace(in.PlanID)
	if planID == "" {
		return nil, himindjsonrpc.InvalidParams("plan_id is required")
	}
	record, ok, ledgerErr := findAppliedCanvasActionPlan(root, item.ID, planID)
	if ledgerErr != nil {
		return nil, himindjsonrpc.InternalError(ledgerErr.Error())
	}
	if !ok {
		return blockedCanvasActionPlan("CANVAS_ACTION_PLAN_NOT_APPLIED", "plan_id", "动作计划尚未应用到画布，不能恢复输出绑定")
	}
	plan, planErr := canvasActionPlanFromMap(record.Plan)
	if planErr != nil {
		return nil, himindjsonrpc.InternalError(planErr.Error())
	}
	ledger, ledgerErr := loadCanvasInvocationLedger(root, item.ID)
	if ledgerErr != nil {
		return nil, himindjsonrpc.InternalError(ledgerErr.Error())
	}
	blockers := make([]map[string]any, 0)
	ledgerChanged := false
	for index := range ledger.Items {
		if ledger.Items[index].PlanID != plan.PlanID {
			continue
		}
		refreshed, changed, refreshErr := refreshCanvasInvocationRecord(ledger.Items[index])
		if refreshErr != nil {
			blockers = append(blockers, issue("CANVAS_INVOCATION_STATUS_UNAVAILABLE", "invocations."+ledger.Items[index].EffectKey, refreshErr.Error(), "检查任务或运行状态后重试恢复"))
			continue
		}
		if changed {
			ledger.Items[index] = refreshed
			ledgerChanged = true
		}
	}
	if ledgerChanged {
		if err := saveCanvasInvocationLedger(root, item.ID, ledger); err != nil {
			return nil, himindjsonrpc.InternalError(err.Error())
		}
	}
	projectedItem, document, projectionBlockers, projectionErr := projectCanvasInvocationOutputs(root, item.ID, plan)
	if projectionErr != nil {
		return nil, himindjsonrpc.InternalError(projectionErr.Error())
	}
	blockers = append(blockers, projectionBlockers...)
	state := "recovered"
	if len(blockers) > 0 {
		state = "blocked"
	}
	payload := map[string]any{"state": state, "plan_id": planID, "blockers": blockers, "projected": projectedItem != nil}
	if projectedItem != nil {
		payload["creative"] = projectedItem
		payload["document"] = document
		payload["creative_revision"] = projectedItem.Revision
		payload["canvas_revision"] = projectedItem.Revision
	}
	return payload, nil
}

// refreshCanvasInvocationRecord reconciles one persisted canvas invocation with
// the generic Agent task or workflow-run snapshot. Media Workbench owns the
// business projection; Agent remains the owner of task/run status.
func refreshCanvasInvocationRecord(record canvasInvocationRecord) (canvasInvocationRecord, bool, error) {
	if record.Status == "succeeded" || record.Status == "failed" || record.Status == "canceled" {
		return record, false, nil
	}
	result := asMap(record.Result)
	taskID := firstNonEmpty(asString(result["task_id"]), asString(result["job_id"]), asString(asMap(result["task"])["id"]))
	runID := firstNonEmpty(asString(result["run_id"]), asString(asMap(result["run"])["run_id"]))
	if taskID == "" && runID == "" {
		return record, false, nil
	}
	resolve := canvasInvocationSnapshot
	if resolve == nil {
		resolve = invokeHostCapability
	}
	nextResult := deepCloneAnyMap(result)
	if taskID != "" {
		snapshot, err := resolve("media.job.get", map[string]any{"job_id": taskID})
		if err != nil {
			return record, false, err
		}
		for key, value := range snapshot {
			nextResult[key] = value
		}
		nextResult["state"] = firstNonEmpty(asString(snapshot["status"]), asString(snapshot["state"]), asString(nextResult["state"]))
		nextResult["task_id"] = taskID
	}
	if runID != "" {
		snapshot, err := resolve("workflow.run.get", map[string]any{"run_id": runID})
		if err != nil {
			return record, false, err
		}
		run := asMap(snapshot["run"])
		if len(run) == 0 {
			run = asMap(snapshot)
		}
		runStatus := strings.ToLower(strings.TrimSpace(asString(run["status"])))
		nextResult["run_id"] = runID
		nextResult["run"] = run
		nextResult["state"] = firstNonEmpty(runStatus, asString(snapshot["status"]), asString(nextResult["state"]))
		nextResult["progress"] = workflowRunProgress(run)
		nextResult["error"] = workflowRunError(run)
		if runStatus == "succeeded" {
			if artifacts := asMapSlice(run["artifacts"]); len(artifacts) > 0 {
				nextResult["artifact"] = artifacts[len(artifacts)-1]
			}
		}
	}
	status := canvasInvocationResultState(nextResult)
	message := ""
	if status == "failed" || status == "canceled" {
		message = firstNonEmpty(asString(nextResult["error"]), asString(nextResult["message"]), "任务状态为 "+status)
	}
	if canvasInvocationMaterialState(record, nextResult, status, message) {
		record.Status = status
		record.Result = nextResult
		record.Error = message
		record.UpdatedAt = now()
		return record, true, nil
	}
	return record, false, nil
}

func workflowRunProgress(run map[string]any) float64 {
	if strings.EqualFold(strings.TrimSpace(asString(run["status"])), "succeeded") {
		return 100
	}
	steps := asMapSlice(run["steps"])
	if len(steps) == 0 {
		return numberFloat(run["progress"])
	}
	finished := 0
	for _, step := range steps {
		status := strings.ToLower(strings.TrimSpace(asString(step["status"])))
		if status == "succeeded" || status == "failed" || status == "skipped" || status == "canceled" {
			finished++
		}
	}
	return float64(finished) / float64(len(steps)) * 100
}

func workflowRunError(run map[string]any) string {
	if message := strings.TrimSpace(asString(run["error"])); message != "" {
		return message
	}
	for _, step := range asMapSlice(run["steps"]) {
		if message := strings.TrimSpace(asString(step["error"])); message != "" {
			return message
		}
	}
	return ""
}
func canvasInvocationMaterialState(record canvasInvocationRecord, result map[string]any, status, message string) bool {
	next, _ := json.Marshal(map[string]any{
		"status": status, "error": message, "progress": result["progress"],
		"artifact": result["artifact"], "outputs": result["outputs"],
		"run_id": result["run_id"], "task_id": result["task_id"],
		"current_step_id": asMap(result["run"])["current_step_id"],
	})
	previous, _ := json.Marshal(map[string]any{
		"status": record.Status, "error": record.Error, "progress": asMap(record.Result)["progress"],
		"artifact": asMap(record.Result)["artifact"], "outputs": asMap(record.Result)["outputs"],
		"run_id": asMap(record.Result)["run_id"], "task_id": asMap(record.Result)["task_id"],
		"current_step_id": asMap(asMap(record.Result)["run"])["current_step_id"],
	})
	return string(next) != string(previous)
}

func findAppliedCanvasActionPlan(root, creativeID, planID string) (canvasActionPlanRecord, bool, error) {
	ledger, err := loadCanvasActionPlanLedger(root, creativeID)
	if err != nil {
		return canvasActionPlanRecord{}, false, err
	}
	for i := len(ledger.Items) - 1; i >= 0; i-- {
		item := ledger.Items[i]
		if item.CreativeID == creativeID && item.PlanID == strings.TrimSpace(planID) {
			return item, true, nil
		}
	}
	return canvasActionPlanRecord{}, false, nil
}

func executeCanvasActionPlanInvocations(root string, item creativePackage, plan canvascontract.ActionPlan, confirmed bool, dispatch canvasInvocationDispatcher) ([]map[string]any, []map[string]any, error) {
	ordered, err := orderCanvasInvocations(plan.Invocations)
	if err != nil {
		return nil, []map[string]any{issue("CANVAS_INVOCATION_DEPENDENCY_INVALID", "invocations", err.Error(), "修正 invocation 依赖")}, nil
	}
	ledger, err := loadCanvasInvocationLedger(root, item.ID)
	if err != nil {
		return nil, nil, err
	}
	recordIndex := map[string]int{}
	for index, record := range ledger.Items {
		recordIndex[canvasInvocationLedgerKey(record.PlanID, record.EffectKey)] = index
	}
	receipts := make([]map[string]any, 0, len(ordered))
	blockers := make([]map[string]any, 0)
	for _, invocation := range ordered {
		key := canvasInvocationLedgerKey(plan.PlanID, invocation.EffectKey)
		inputDigest := canvasInvocationInputDigest(invocation.CapabilityID, invocation.Input)
		if existingIndex, exists := recordIndex[key]; exists {
			record := ledger.Items[existingIndex]
			if record.InputSHA256 != inputDigest {
				blockers = append(blockers, issue("CANVAS_INVOCATION_IDEMPOTENCY_CONFLICT", "invocations."+invocation.EffectKey, "同一 effect_key 的执行输入发生变化，拒绝重复提交", "重新生成 Action Plan"))
				break
			}
			switch record.Status {
			case "succeeded":
				receipts = append(receipts, canvasInvocationReceipt(record))
				continue
			case "submitting", "unknown":
				blockers = append(blockers, issue("CANVAS_INVOCATION_IN_FLIGHT", "invocations."+invocation.EffectKey, "该调用已提交或状态未知，禁止自动重复提交", "先查询原任务状态"))
			case "failed", "canceled":
				blockers = append(blockers, issue("CANVAS_INVOCATION_RETRY_REQUIRES_NEW_KEY", "invocations."+invocation.EffectKey, "上一次调用未成功，禁止自动重试", "创建新的显式重试动作"))
			default:
				blockers = append(blockers, issue("CANVAS_INVOCATION_STATE_UNKNOWN", "invocations."+invocation.EffectKey, "调用状态无法识别", "检查调用台账"))
			}
			break
		}
		if (invocation.Cost > 0 || invocation.ApprovalRequired) && (!plan.Approval.Required || !confirmed) {
			blockers = append(blockers, issue("CANVAS_INVOCATION_APPROVAL_REQUIRED", "invocations."+invocation.EffectKey, "该调用需要显式审批", "重新生成含审批的动作计划"))
			break
		}
		if dispatch == nil {
			return nil, nil, fmt.Errorf("invocation dispatcher is unavailable")
		}
		record := canvasInvocationRecord{
			Schema: canvasInvocationLedgerSchema, PlanID: plan.PlanID, CreativeID: item.ID,
			EffectKey: invocation.EffectKey, CapabilityID: invocation.CapabilityID, InputSHA256: inputDigest,
			Status: "submitting", Attempts: 1, CreatedAt: now(), UpdatedAt: now(),
		}
		ledger.Items = append(ledger.Items, record)
		recordIndex[key] = len(ledger.Items) - 1
		if err := saveCanvasInvocationLedger(root, item.ID, ledger); err != nil {
			return receipts, blockers, err
		}
		result, dispatchErr := dispatch(invocation.CapabilityID, invocation.Input)
		index := recordIndex[key]
		if dispatchErr != nil {
			ledger.Items[index].Status = "failed"
			ledger.Items[index].Error = dispatchErr.Error()
			ledger.Items[index].UpdatedAt = now()
			if err := saveCanvasInvocationLedger(root, item.ID, ledger); err != nil {
				return receipts, blockers, err
			}
			blockers = append(blockers, issue("CANVAS_INVOCATION_FAILED", "invocations."+invocation.EffectKey, dispatchErr.Error(), "检查能力、输入与 Provider 后创建新的重试动作"))
			break
		}
		state := canvasInvocationResultState(result)
		if state == "unknown" {
			message := firstNonEmpty(asString(result["message"]), "能力返回了无法识别的执行状态")
			ledger.Items[index].Status = "unknown"
			ledger.Items[index].Result = result
			ledger.Items[index].Error = message
			ledger.Items[index].UpdatedAt = now()
			if err := saveCanvasInvocationLedger(root, item.ID, ledger); err != nil {
				return receipts, blockers, err
			}
			blockers = append(blockers, issue("CANVAS_INVOCATION_STATE_UNKNOWN", "invocations."+invocation.EffectKey, message, "检查能力结果契约后使用新计划重试"))
			break
		}
		if state == "failed" || state == "canceled" {
			message := firstNonEmpty(asString(result["message"]), asString(result["error"]), "能力返回失败状态 "+state)
			ledger.Items[index].Status = "failed"
			ledger.Items[index].Result = result
			ledger.Items[index].Error = message
			ledger.Items[index].UpdatedAt = now()
			if err := saveCanvasInvocationLedger(root, item.ID, ledger); err != nil {
				return receipts, blockers, err
			}
			blockers = append(blockers, issue("CANVAS_INVOCATION_FAILED", "invocations."+invocation.EffectKey, message, "检查能力结果后创建新的重试动作"))
			break
		}
		ledger.Items[index].Status = state
		ledger.Items[index].Result = result
		ledger.Items[index].UpdatedAt = now()
		if err := saveCanvasInvocationLedger(root, item.ID, ledger); err != nil {
			return receipts, blockers, err
		}
		receipts = append(receipts, canvasInvocationReceipt(ledger.Items[index]))
	}
	return receipts, blockers, nil
}

func orderCanvasInvocations(invocations []canvascontract.Invocation) ([]canvascontract.Invocation, error) {
	byKey := make(map[string]canvascontract.Invocation, len(invocations))
	for _, invocation := range invocations {
		byKey[invocation.EffectKey] = invocation
	}
	state := map[string]int{}
	ordered := make([]canvascontract.Invocation, 0, len(invocations))
	var visit func(string) error
	visit = func(key string) error {
		switch state[key] {
		case 1:
			return fmt.Errorf("invocation dependency cycle at %s", key)
		case 2:
			return nil
		}
		invocation, ok := byKey[key]
		if !ok {
			return fmt.Errorf("invocation dependency missing: %s", key)
		}
		state[key] = 1
		for _, dependency := range invocation.DependsOn {
			if err := visit(dependency); err != nil {
				return err
			}
		}
		state[key] = 2
		ordered = append(ordered, invocation)
		return nil
	}
	for _, invocation := range invocations {
		if err := visit(invocation.EffectKey); err != nil {
			return nil, err
		}
	}
	return ordered, nil
}

func projectCanvasInvocationOutputs(root, creativeID string, plan canvascontract.ActionPlan) (*creativePackage, map[string]any, []map[string]any, error) {
	if len(plan.OutputBindings) == 0 {
		return nil, nil, nil, nil
	}
	item, err := loadCreative(root, creativeID)
	if err != nil {
		return nil, nil, nil, err
	}
	documentMap := item.AtelierCanvasV2
	if documentMap == nil {
		documentMap = defaultCanvasV2(item)
	}
	document, err := canvasDocumentFromMap(documentMap)
	if err != nil {
		return nil, nil, nil, err
	}
	ledger, err := loadCanvasInvocationLedger(root, item.ID)
	if err != nil {
		return nil, nil, nil, err
	}
	records := map[string]canvasInvocationRecord{}
	for _, record := range ledger.Items {
		if record.PlanID == plan.PlanID {
			records[record.EffectKey] = record
		}
	}
	blockers := make([]map[string]any, 0)
	modified := false
	for _, binding := range plan.OutputBindings {
		record, ok := records[binding.EffectKey]
		if !ok {
			blockers = append(blockers, issue("CANVAS_OUTPUT_BINDING_NOT_EXECUTED", "output_bindings."+binding.EffectKey, "输出绑定对应的调用尚未执行", "执行或恢复动作计划后重试"))
			continue
		}
		nodeIndex := canvasActionNodeIndex(document, binding.NodeID)
		if nodeIndex < 0 {
			blockers = append(blockers, issue("CANVAS_OUTPUT_NODE_MISSING", "output_bindings."+binding.EffectKey+".node_id", "输出节点不存在: "+binding.NodeID, "重新生成动作计划"))
			continue
		}
		beforeNode := canvasActionNodeToMap(document.Nodes[nodeIndex])
		beforeProjection := canvasNodeExecutionProjection(beforeNode)
		nodeMap := canvasActionNodeToMap(document.Nodes[nodeIndex])
		metadata := asMap(nodeMap["metadata"])
		metadata["execution_status"] = record.Status
		metadata["execution_plan_id"] = plan.PlanID
		metadata["execution_effect_key"] = record.EffectKey
		metadata["execution_port_id"] = binding.PortID
		metadata["execution_updated_at"] = record.UpdatedAt
		metadata["expected_effect_key"] = record.EffectKey
		invocation, hasInvocation := findCanvasInvocation(plan.Invocations, record.EffectKey)
		if hasInvocation {
			metadata["execution_capability_id"] = invocation.CapabilityID
			if invocation.Cost > 0 {
				metadata["execution_cost"] = invocation.Cost
				metadata["execution_currency"] = invocation.Currency
			}
			metadata["execution_approval_required"] = invocation.ApprovalRequired || invocation.Cost > 0
		}
		if record.Error != "" {
			metadata["execution_error"] = record.Error
		} else {
			delete(metadata, "execution_error")
		}
		result := asMap(record.Result)
		runMap := asMap(result["run"])
		runID := firstNonEmpty(asString(result["run_id"]), asString(runMap["run_id"]))
		taskID := firstNonEmpty(asString(result["task_id"]), asString(result["job_id"]), asString(asMap(result["task"])["id"]))
		if runID != "" {
			metadata["run_id"] = runID
			stepID := firstNonEmpty(asString(result["step_id"]), binding.EffectKey)
			nodeMap["run_binding"] = map[string]any{"run_id": runID, "step_id": stepID, "effect_key": binding.EffectKey, "artifact_port": binding.PortID}
		}
		if taskID != "" {
			metadata["task_id"] = taskID
		}
		if progress, ok := result["progress"]; ok {
			metadata["execution_progress"] = progress
		}
		if record.Status == "succeeded" {
			metadata["execution_progress"] = 100
			if artifact, artifactOK := canvasInvocationResultArtifact(result); artifactOK {
				artifactRef, artifactErr := canvasInvocationArtifactRef(root, artifact)
				if artifactErr != nil {
					blockers = append(blockers, issue("CANVAS_OUTPUT_ARTIFACT_INVALID", "output_bindings."+binding.EffectKey+".artifact", artifactErr.Error(), "修正 Artifact 路径、标识或哈希"))
					metadata["execution_status"] = "failed"
					metadata["execution_error"] = artifactErr.Error()
				} else {
					nodeMap["artifact_ref"] = artifactRef
				}
			} else if runID == "" {
				metadata["execution_status"] = "failed"
				metadata["execution_error"] = "调用成功但没有返回可绑定产物"
			}
		}
		nodeMap["metadata"] = metadata
		if canvasNodeExecutionProjection(nodeMap) == beforeProjection {
			continue
		}
		converted, conversionErr := canvasActionNodeFromMap(nodeMap)
		if conversionErr != nil {
			return nil, nil, nil, conversionErr
		}
		document.Nodes[nodeIndex] = converted
		modified = true
	}
	if !modified {
		return nil, nil, blockers, nil
	}
	item.Revision++
	document.Revision = item.Revision
	if document.CreativeRef != nil {
		document.CreativeRef.Revision = item.Revision
	}
	if err := document.Validate(); err != nil {
		return nil, nil, blockers, fmt.Errorf("projected canvas is invalid: %w", err)
	}
	documentValue, err := canvasV2DocumentAsMap(document)
	if err != nil {
		return nil, nil, blockers, err
	}
	item.AtelierCanvasV2 = documentValue
	item.Status = "draft"
	item.Approval = map[string]any{"approved_revision": 0}
	if err := writeCreative(root, &item); err != nil {
		return nil, nil, blockers, err
	}
	return &item, documentValue, blockers, nil
}

func canvasNodeExecutionProjection(node map[string]any) string {
	metadata := asMap(node["metadata"])
	raw, _ := json.Marshal(map[string]any{
		"execution_status": metadata["execution_status"], "execution_plan_id": metadata["execution_plan_id"],
		"execution_effect_key": metadata["execution_effect_key"], "execution_port_id": metadata["execution_port_id"],
		"execution_progress": metadata["execution_progress"], "execution_error": metadata["execution_error"],
		"execution_updated_at": metadata["execution_updated_at"], "expected_effect_key": metadata["expected_effect_key"],
		"run_id": metadata["run_id"], "task_id": metadata["task_id"],
		"execution_capability_id": metadata["execution_capability_id"], "execution_cost": metadata["execution_cost"],
		"execution_currency": metadata["execution_currency"], "execution_approval_required": metadata["execution_approval_required"],
		"artifact_ref": canvasNonEmptyStringMap(asMap(node["artifact_ref"])), "run_binding": canvasNonEmptyStringMap(asMap(node["run_binding"])),
	})
	return string(raw)
}

func canvasNonEmptyStringMap(value map[string]any) map[string]any {
	projected := map[string]any{}
	for key, item := range value {
		if text, ok := item.(string); ok && strings.TrimSpace(text) == "" {
			continue
		}
		projected[key] = item
	}
	return projected
}
func canvasInvocationResultArtifact(result map[string]any) (map[string]any, bool) {
	candidates := []map[string]any{
		asMap(result["artifact"]),
		asMap(asMap(result["output"])["artifact"]),
		asMap(asMap(result["result"])["artifact"]),
		asMap(result["output"]),
		asMap(result["result"]),
	}
	for _, output := range asMapSlice(result["outputs"]) {
		candidates = append(candidates, asMap(output["artifact"]))
		candidates = append(candidates, asMap(output))
	}
	for _, candidate := range candidates {
		if len(candidate) == 0 {
			continue
		}
		if firstNonEmpty(asString(candidate["artifact_id"]), asString(candidate["media_id"])) != "" || firstNonEmpty(asString(candidate["path"]), asString(candidate["uri"])) != "" {
			return candidate, true
		}
	}
	if asString(result["artifact_id"]) != "" {
		return result, true
	}
	return nil, false
}

func canvasInvocationArtifactRef(root string, artifact map[string]any) (map[string]any, error) {
	artifactID := firstNonEmpty(asString(artifact["artifact_id"]), asString(artifact["media_id"]))
	pathValue := firstNonEmpty(asString(artifact["path"]), asString(artifact["uri"]))
	if pathValue == "" {
		return nil, fmt.Errorf("artifact requires artifact_id/media_id and path/uri")
	}
	absolute, err := workspaceFile(root, pathValue)
	if err != nil {
		return nil, err
	}
	if !fileExists(absolute) {
		return nil, fmt.Errorf("artifact file does not exist: %s", pathValue)
	}
	rel, err := filepath.Rel(root, absolute)
	if err != nil || strings.HasPrefix(rel, "..") || filepath.IsAbs(rel) {
		return nil, fmt.Errorf("artifact path must stay inside workspace")
	}
	if artifactID == "" {
		sum := sha256.Sum256([]byte(filepath.ToSlash(rel)))
		artifactID = "canvas-artifact-" + hex.EncodeToString(sum[:8])
	}
	return map[string]any{
		"artifact_id": artifactID,
		"uri":         filepath.ToSlash(rel),
		"sha256":      strings.TrimSpace(asString(artifact["sha256"])),
		"mime_type":   firstNonEmpty(asString(artifact["mime_type"]), asString(artifact["kind"]), asString(artifact["artifact_type"])),
	}, nil
}
func dispatchCanvasInvocation(capabilityID string, input map[string]any) (map[string]any, error) {
	capabilityID = strings.TrimSpace(capabilityID)
	if !strings.HasPrefix(capabilityID, "media.workbench.") {
		return invokeHostCapability(capabilityID, input)
	}
	if strings.Contains(capabilityID, ".action-plan.") || strings.Contains(capabilityID, ".proposal.") {
		return nil, fmt.Errorf("application control capability cannot be invoked by a canvas Action Plan: %s", capabilityID)
	}
	raw, err := json.Marshal(input)
	if err != nil {
		return nil, err
	}
	result, rpcErr := handle(himindjsonrpc.Request{Method: capabilityID, Params: raw})
	if rpcErr != nil {
		return nil, fmt.Errorf("%s", rpcErr.Message)
	}
	encoded, err := json.Marshal(result)
	if err != nil {
		return nil, err
	}
	decoded := map[string]any{}
	if err := json.Unmarshal(encoded, &decoded); err != nil {
		return nil, fmt.Errorf("local canvas invocation returned non-object result: %w", err)
	}
	return decoded, nil
}
func canvasInvocationResultState(result map[string]any) string {
	state := strings.ToLower(strings.TrimSpace(asString(result["state"])))
	switch state {
	case "blocked", "failed", "error", "expired", "partial", "rejected":
		return "failed"
	case "canceled", "cancelled", "aborted":
		return "canceled"
	case "queued", "pending", "created", "submitted", "in_queue", "preparing", "queueing":
		return "queued"
	case "running", "processing", "in_progress", "executing":
		return "running"
	case "waiting", "waiting_approval", "awaiting_approval":
		return "recovering"
	case "succeeded", "success", "completed", "complete", "done", "finish", "finished", "registered", "recorded", "ready", "attached", "materialized", "exported", "opened", "already_exists", "already_committed", "noop", "":
		return "succeeded"
	default:
		return "unknown"
	}
}
func canvasInvocationInputDigest(capabilityID string, input map[string]any) string {
	raw, _ := json.Marshal(map[string]any{"capability_id": capabilityID, "input": input})
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func canvasInvocationReceipt(record canvasInvocationRecord) map[string]any {
	return map[string]any{
		"plan_id": record.PlanID, "effect_key": record.EffectKey, "capability_id": record.CapabilityID,
		"status": record.Status, "attempts": record.Attempts, "result": record.Result,
		"error": record.Error, "updated_at": record.UpdatedAt,
	}
}

func canvasInvocationLedgerKey(planID, effectKey string) string {
	return strings.TrimSpace(planID) + "|" + strings.TrimSpace(effectKey)
}

func canvasInvocationLedgerPath(root, creativeID string) string {
	return filepath.Join(creativeRoot(root, creativeID), "canvas-action-plan-invocations.json")
}

func loadCanvasInvocationLedger(root, creativeID string) (canvasInvocationLedger, error) {
	ledger := canvasInvocationLedger{Schema: canvasInvocationLedgerSchema, Items: []canvasInvocationRecord{}}
	path := canvasInvocationLedgerPath(root, creativeID)
	if !fileExists(path) {
		return ledger, nil
	}
	if err := readJSON(path, &ledger); err != nil {
		return ledger, err
	}
	if ledger.Schema != canvasInvocationLedgerSchema {
		return ledger, fmt.Errorf("unsupported canvas invocation ledger schema: %s", ledger.Schema)
	}
	if ledger.Items == nil {
		ledger.Items = []canvasInvocationRecord{}
	}
	return ledger, nil
}

func saveCanvasInvocationLedger(root, creativeID string, ledger canvasInvocationLedger) error {
	ledger.Schema = canvasInvocationLedgerSchema
	return writeJSON(canvasInvocationLedgerPath(root, creativeID), ledger)
}
