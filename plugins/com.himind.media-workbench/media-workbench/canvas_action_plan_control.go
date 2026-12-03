package main

import (
	"fmt"
	"strings"
	"time"

	"himind-plugin/media-workbench/internal/canvascontract"
	"himind-plugin/media-workbench/internal/himindjsonrpc"
)

func canvasV2ActionPlanRetryCapability(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	item, err := loadCreative(root, in.CreativeID)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	record, ok, ledgerErr := findAppliedCanvasActionPlan(root, item.ID, strings.TrimSpace(in.PlanID))
	if ledgerErr != nil {
		return nil, himindjsonrpc.InternalError(ledgerErr.Error())
	}
	if !ok {
		return blockedCanvasActionPlan("CANVAS_ACTION_PLAN_NOT_APPLIED", "plan_id", "原动作计划不存在或尚未应用")
	}
	original, planErr := canvasActionPlanFromMap(record.Plan)
	if planErr != nil {
		return nil, himindjsonrpc.InvalidParams(planErr.Error())
	}
	effectKey := strings.TrimSpace(in.EffectKey)
	originalInvocation, invocationOK := findCanvasInvocation(original.Invocations, effectKey)
	if !invocationOK {
		return blockedCanvasActionPlan("CANVAS_INVOCATION_NOT_FOUND", "effect_key", "找不到要重试的调用")
	}
	if (originalInvocation.Cost > 0 || originalInvocation.ApprovalRequired) && (in.Confirmed == nil || !*in.Confirmed) {
		return blockedCanvasActionPlan("CANVAS_INVOCATION_APPROVAL_REQUIRED", "confirmed", "该重试可能产生费用，需要用户确认")
	}
	retryEffect := fmt.Sprintf("%s-retry-%d", effectKey, time.Now().UnixNano())
	retryInvocation := originalInvocation
	retryInvocation.EffectKey = retryEffect
	bindings := make([]canvascontract.OutputBinding, 0)
	for _, binding := range original.OutputBindings {
		if binding.EffectKey == effectKey {
			binding.EffectKey = retryEffect
			bindings = append(bindings, binding)
		}
	}
	if len(bindings) == 0 {
		return blockedCanvasActionPlan("CANVAS_OUTPUT_BINDING_NOT_FOUND", "output_bindings", "找不到失败调用的输出绑定")
	}
	documentMap := item.AtelierCanvasV2
	if documentMap == nil {
		documentMap = defaultCanvasV2(item)
	}
	document, err := canvasDocumentFromMap(documentMap)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	retryPlan := canvascontract.ActionPlan{
		Schema: canvascontract.ActionSchema, PlanID: fmt.Sprintf("%s-retry-%d", original.PlanID, time.Now().UnixNano()),
		CanvasID: item.ID, BaseCanvasRevision: document.Revision, Intent: "重试画布调用：" + effectKey,
		Mutations: []canvascontract.Mutation{}, Invocations: []canvascontract.Invocation{retryInvocation},
		OutputBindings: bindings, Approval: canvascontract.Approval{Required: original.Approval.Required},
		Status: "draft", Source: original.Source,
	}
	retryPlanMap, err := canvasContractPlanAsMap(retryPlan)
	if err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	retryPlanMap["status"] = "applied"
	currentDocument := deepCloneAnyMap(documentMap)
	planLedger, err := loadCanvasActionPlanLedger(root, item.ID)
	if err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	planLedger.Items = append(planLedger.Items, canvasActionPlanRecord{
		Schema: canvasActionPlanLedgerSchema, PlanID: retryPlan.PlanID, CreativeID: item.ID,
		Status: "applied", Plan: retryPlanMap, BaseCanvasRevision: document.Revision,
		AppliedCanvasRevision: document.Revision, CreativeRevision: item.Revision, AppliedAt: now(),
		PreviousDocument: currentDocument, AppliedDocument: currentDocument,
	})
	if err := saveCanvasActionPlanLedger(root, item.ID, planLedger); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	confirmed := in.Confirmed != nil && *in.Confirmed
	dispatcher := canvasActionPlanDispatcher
	if dispatcher == nil {
		dispatcher = dispatchCanvasInvocation
	}
	receipts, blockers, executeErr := executeCanvasActionPlanInvocations(root, item, retryPlan, confirmed, dispatcher)
	if executeErr != nil {
		return nil, himindjsonrpc.InternalError(executeErr.Error())
	}
	projectedItem, projectedDocument, projectionBlockers, projectionErr := projectCanvasInvocationOutputs(root, item.ID, retryPlan)
	if projectionErr != nil {
		return nil, himindjsonrpc.InternalError(projectionErr.Error())
	}
	blockers = append(blockers, projectionBlockers...)
	state := "retried"
	if len(blockers) > 0 {
		state = "blocked"
	}
	payload := map[string]any{"state": state, "plan_id": retryPlan.PlanID, "effect_key": retryEffect, "receipts": receipts, "blockers": blockers}
	if projectedItem != nil {
		payload["creative"] = projectedItem
		payload["document"] = projectedDocument
		payload["creative_revision"] = projectedItem.Revision
		payload["canvas_revision"] = projectedItem.Revision
	}
	return payload, nil
}

func canvasV2ActionPlanCancelCapability(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	item, err := loadCreative(root, in.CreativeID)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	record, ok, ledgerErr := findAppliedCanvasActionPlan(root, item.ID, strings.TrimSpace(in.PlanID))
	if ledgerErr != nil {
		return nil, himindjsonrpc.InternalError(ledgerErr.Error())
	}
	if !ok {
		return blockedCanvasActionPlan("CANVAS_ACTION_PLAN_NOT_APPLIED", "plan_id", "动作计划不存在或尚未应用")
	}
	plan, planErr := canvasActionPlanFromMap(record.Plan)
	if planErr != nil {
		return nil, himindjsonrpc.InvalidParams(planErr.Error())
	}
	effectKey := strings.TrimSpace(in.EffectKey)
	ledger, err := loadCanvasInvocationLedger(root, item.ID)
	if err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	index := findCanvasInvocationRecordIndex(ledger.Items, plan.PlanID, effectKey)
	if index < 0 {
		return blockedCanvasActionPlan("CANVAS_INVOCATION_NOT_FOUND", "effect_key", "找不到要取消的调用")
	}
	invocation := ledger.Items[index]
	if invocation.Status == "canceled" || invocation.Status == "succeeded" {
		return map[string]any{"state": "noop", "plan_id": plan.PlanID, "effect_key": effectKey, "invocation": canvasInvocationReceipt(invocation)}, nil
	}
	result := asMap(invocation.Result)
	runID := firstNonEmpty(asString(result["run_id"]), asString(asMap(result["run"])["run_id"]))
	taskID := firstNonEmpty(asString(result["task_id"]), asString(result["job_id"]), asString(asMap(result["task"])["id"]))
	if taskID != "" {
		if _, err := invokeHostCapability("media.job.cancel", map[string]any{"job_id": taskID}); err != nil {
			return blockedCanvasActionPlan("CANVAS_INVOCATION_CANCEL_FAILED", "task_id", err.Error())
		}
	} else if runID != "" && !in.ExternalCanceled {
		return blockedCanvasActionPlan("CANVAS_INVOCATION_EXTERNAL_CANCEL_REQUIRED", "run_id", "工作流运行需要先由宿主取消，再确认本地状态")
	} else if runID == "" {
		return blockedCanvasActionPlan("CANVAS_INVOCATION_CANCEL_UNSUPPORTED", "effect_key", "该调用没有可取消的任务或运行引用")
	}
	ledger.Items[index].Status = "canceled"
	ledger.Items[index].Error = "用户已取消"
	ledger.Items[index].UpdatedAt = now()
	if err := saveCanvasInvocationLedger(root, item.ID, ledger); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	projectedItem, document, blockers, projectionErr := projectCanvasInvocationOutputs(root, item.ID, plan)
	if projectionErr != nil {
		return nil, himindjsonrpc.InternalError(projectionErr.Error())
	}
	state := "canceled"
	if len(blockers) > 0 {
		state = "blocked"
	}
	payload := map[string]any{"state": state, "plan_id": plan.PlanID, "effect_key": effectKey, "blockers": blockers}
	if projectedItem != nil {
		payload["creative"] = projectedItem
		payload["document"] = document
		payload["creative_revision"] = projectedItem.Revision
		payload["canvas_revision"] = projectedItem.Revision
	}
	return payload, nil
}

func findCanvasInvocation(invocations []canvascontract.Invocation, effectKey string) (canvascontract.Invocation, bool) {
	for _, invocation := range invocations {
		if invocation.EffectKey == effectKey {
			return invocation, true
		}
	}
	return canvascontract.Invocation{}, false
}

func findCanvasInvocationRecordIndex(records []canvasInvocationRecord, planID, effectKey string) int {
	for i := len(records) - 1; i >= 0; i-- {
		if records[i].PlanID == planID && records[i].EffectKey == effectKey {
			return i
		}
	}
	return -1
}
