package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"himind-plugin/media-workbench/internal/canvascontract"
	"himind-plugin/media-workbench/internal/himindjsonrpc"
)

func newExecutionTestCreative(t *testing.T) (string, creativePackage) {
	t.Helper()
	root := t.TempDir()
	created, rpcErr := handle(himindjsonrpc.Request{Method: "media.workbench.creative.create", Params: mustJSON(t, map[string]any{
		"workspace_root": root, "title": "Canvas Invocation 测试", "brief": map[string]any{"goal": "验证调用执行"},
	})})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	item := created.(map[string]any)["creative"].(creativePackage)
	item.AtelierCanvasV2 = defaultCanvasV2(item)
	if err := writeCreative(root, &item); err != nil {
		t.Fatal(err)
	}
	item, err := loadCreative(root, item.ID)
	if err != nil {
		t.Fatal(err)
	}
	return root, item
}

func executionPlan(item creativePackage, planID string, invocation canvascontract.Invocation, approval bool) canvascontract.ActionPlan {
	return canvascontract.ActionPlan{
		Schema: canvascontract.ActionSchema, PlanID: planID, CanvasID: item.ID,
		BaseCanvasRevision: numberValue(item.AtelierCanvasV2["revision"]), Intent: "验证画布调用",
		Mutations:   []canvascontract.Mutation{{ID: "set-view", Action: "view.set", ViewID: "free", Viewport: map[string]any{"x": 8, "y": 12, "zoom": 1}}},
		Invocations: []canvascontract.Invocation{invocation}, OutputBindings: []canvascontract.OutputBinding{},
		Approval: canvascontract.Approval{Required: approval}, Status: "draft",
	}
}

func TestCanvasActionPlanExecuteCapabilityRunsLocalInvocationOnce(t *testing.T) {
	root, item := newExecutionTestCreative(t)
	invocation := canvascontract.Invocation{
		EffectKey: "read-creative", CapabilityID: "media.workbench.creative.get",
		Input: map[string]any{"workspace_root": root, "creative_id": item.ID},
	}
	plan := executionPlan(item, "plan-execute-local", invocation, false)
	planMap, err := canvasContractPlanAsMap(plan)
	if err != nil {
		t.Fatal(err)
	}
	if _, rpcErr := canvasV2ActionPlanApplyCapability(requestInput{WorkspaceRoot: root, CreativeID: item.ID, Plan: planMap}); rpcErr != nil {
		t.Fatal(rpcErr)
	}
	result, rpcErr := canvasV2ActionPlanExecuteCapability(requestInput{WorkspaceRoot: root, CreativeID: item.ID, Plan: planMap})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	payload := result.(map[string]any)
	if payload["state"] != "executed" || numberFloat(payload["executed_count"]) != 1 {
		t.Fatalf("local invocation should execute: %#v", payload)
	}
	ledger, err := loadCanvasInvocationLedger(root, item.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(ledger.Items) != 1 || ledger.Items[0].Status != "succeeded" || ledger.Items[0].Attempts != 1 {
		t.Fatalf("unexpected invocation ledger: %#v", ledger.Items)
	}
	if _, rpcErr := canvasV2ActionPlanExecuteCapability(requestInput{WorkspaceRoot: root, CreativeID: item.ID, Plan: planMap}); rpcErr != nil {
		t.Fatal(rpcErr)
	}
	ledger, err = loadCanvasInvocationLedger(root, item.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(ledger.Items) != 1 || ledger.Items[0].Attempts != 1 {
		t.Fatalf("replaying the same plan must not resubmit: %#v", ledger.Items)
	}
}

func TestCanvasInvocationApprovalCostAndFailureFailClosed(t *testing.T) {
	root, item := newExecutionTestCreative(t)
	paid := canvascontract.Invocation{EffectKey: "paid", CapabilityID: "media.image.generate", Input: map[string]any{"prompt": "x"}, Cost: 1, Currency: "CNY", ApprovalRequired: true}
	plan := executionPlan(item, "plan-paid", paid, false)
	calls := 0
	receipts, blockers, err := executeCanvasActionPlanInvocations(root, item, plan, false, func(string, map[string]any) (map[string]any, error) {
		calls++
		return map[string]any{"state": "succeeded"}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if calls != 0 || len(receipts) != 0 || len(blockers) != 1 || asString(blockers[0]["code"]) != "CANVAS_INVOCATION_APPROVAL_REQUIRED" {
		t.Fatalf("paid invocation without approval must stop before dispatch: calls=%d receipts=%#v blockers=%#v", calls, receipts, blockers)
	}

	failing := canvascontract.Invocation{EffectKey: "fail-once", CapabilityID: "media.image.generate", Input: map[string]any{"prompt": "y"}}
	failingPlan := executionPlan(item, "plan-failing", failing, false)
	failingPlan.Mutations[0].Viewport = map[string]any{"x": 9, "y": 13, "zoom": 1}
	dispatchErrors := 0
	_, blockers, err = executeCanvasActionPlanInvocations(root, item, failingPlan, false, func(string, map[string]any) (map[string]any, error) {
		dispatchErrors++
		return nil, errors.New("provider unavailable")
	})
	if err != nil {
		t.Fatal(err)
	}
	if dispatchErrors != 1 || len(blockers) != 1 || asString(blockers[0]["code"]) != "CANVAS_INVOCATION_FAILED" {
		t.Fatalf("first failure should be recorded: calls=%d blockers=%#v", dispatchErrors, blockers)
	}
	_, blockers, err = executeCanvasActionPlanInvocations(root, item, failingPlan, false, func(string, map[string]any) (map[string]any, error) {
		dispatchErrors++
		return map[string]any{"state": "succeeded"}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if dispatchErrors != 1 || len(blockers) != 1 || asString(blockers[0]["code"]) != "CANVAS_INVOCATION_RETRY_REQUIRES_NEW_KEY" {
		t.Fatalf("failed invocation must not auto-retry: calls=%d blockers=%#v", dispatchErrors, blockers)
	}
}

func TestCanvasActionPlanExecuteRequiresAppliedPlan(t *testing.T) {
	root, item := newExecutionTestCreative(t)
	invocation := canvascontract.Invocation{EffectKey: "read-before-apply", CapabilityID: "media.workbench.creative.get", Input: map[string]any{"workspace_root": root, "creative_id": item.ID}}
	plan := executionPlan(item, "plan-not-applied", invocation, false)
	planMap, err := canvasContractPlanAsMap(plan)
	if err != nil {
		t.Fatal(err)
	}
	result, rpcErr := canvasV2ActionPlanExecuteCapability(requestInput{WorkspaceRoot: root, CreativeID: item.ID, Plan: planMap})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	payload := result.(map[string]any)
	if payload["state"] != "blocked" {
		t.Fatalf("execution must require an applied plan: %#v", payload)
	}
	blockers := asMapSlice(payload["blockers"])
	if len(blockers) != 1 || asString(blockers[0]["code"]) != "CANVAS_ACTION_PLAN_NOT_APPLIED" {
		t.Fatalf("unexpected blockers: %#v", blockers)
	}
}

func TestCanvasActionPlanProjectsArtifactOutputBindingAndRecovers(t *testing.T) {
	root, item := newExecutionTestCreative(t)
	if err := os.MkdirAll(filepath.Join(root, "artifacts"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "artifacts", "canvas-result.png"), []byte("artifact"), 0644); err != nil {
		t.Fatal(err)
	}
	resultNodeID := "node-artifact-result"
	invocation := canvascontract.Invocation{EffectKey: "generate-result", CapabilityID: "media.image.generate", Input: map[string]any{"prompt": "test"}}
	plan := executionPlan(item, "plan-output-binding", invocation, false)
	plan.Mutations = []canvascontract.Mutation{{ID: "create-result", Action: "node.create", Node: map[string]any{
		"id": resultNodeID, "kind": "artifact", "title": "生成结果", "x": 420, "y": 40, "width": 280, "height": 200,
		"ports":    []any{map[string]any{"id": "in", "direction": "input", "data_type": "image"}, map[string]any{"id": "out", "direction": "output", "data_type": "image"}},
		"metadata": map[string]any{"execution_status": "pending", "expected_effect_key": "generate-result"},
	}}}
	plan.OutputBindings = []canvascontract.OutputBinding{{EffectKey: "generate-result", NodeID: resultNodeID, PortID: "in"}}
	planMap, err := canvasContractPlanAsMap(plan)
	if err != nil {
		t.Fatal(err)
	}
	if _, rpcErr := canvasV2ActionPlanApplyCapability(requestInput{WorkspaceRoot: root, CreativeID: item.ID, Plan: planMap}); rpcErr != nil {
		t.Fatal(rpcErr)
	}
	previous := canvasActionPlanDispatcher
	canvasActionPlanDispatcher = func(string, map[string]any) (map[string]any, error) {
		return map[string]any{
			"state": "succeeded", "run_id": "run-output-binding",
			"artifact": map[string]any{"artifact_id": "artifact-output-binding", "path": "artifacts/canvas-result.png", "sha256": strings.Repeat("a", 64), "mime_type": "image/png"},
		}, nil
	}
	defer func() { canvasActionPlanDispatcher = previous }()
	result, rpcErr := canvasV2ActionPlanExecuteCapability(requestInput{WorkspaceRoot: root, CreativeID: item.ID, Plan: planMap})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	payload := result.(map[string]any)
	if payload["state"] != "executed" || payload["projected"] != true {
		t.Fatalf("artifact binding should be projected: %#v", payload)
	}
	loaded, err := loadCreative(root, item.ID)
	if err != nil {
		t.Fatal(err)
	}
	resultNode := findCanvasNodeByID(asMapSlice(loaded.AtelierCanvasV2["nodes"]), resultNodeID)
	if resultNode == nil || asMap(resultNode["artifact_ref"])["artifact_id"] != "artifact-output-binding" || asMap(resultNode["run_binding"])["run_id"] != "run-output-binding" {
		t.Fatalf("artifact and run binding not projected: %#v", resultNode)
	}
	if asString(asMap(resultNode["metadata"])["execution_status"]) != "succeeded" {
		t.Fatalf("node execution status not projected: %#v", resultNode)
	}
	recovered, rpcErr := canvasV2ActionPlanRecoverCapability(requestInput{WorkspaceRoot: root, CreativeID: item.ID, PlanID: plan.PlanID})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	if recovered.(map[string]any)["state"] != "recovered" {
		t.Fatalf("persisted output binding should recover: %#v", recovered)
	}
}

func TestRefreshCanvasInvocationRecordUsesWorkflowRunSnapshot(t *testing.T) {
	previous := canvasInvocationSnapshot
	defer func() { canvasInvocationSnapshot = previous }()
	calls := 0
	canvasInvocationSnapshot = func(capabilityID string, input map[string]any) (map[string]any, error) {
		calls++
		if capabilityID != "workflow.run.get" || asString(input["run_id"]) != "run-workflow-1" {
			t.Fatalf("unexpected workflow snapshot request: %s %#v", capabilityID, input)
		}
		return map[string]any{"run": map[string]any{
			"run_id": "run-workflow-1", "status": "succeeded",
			"steps":     []any{map[string]any{"step_id": "one", "status": "succeeded"}, map[string]any{"step_id": "two", "status": "skipped"}},
			"artifacts": []any{map[string]any{"artifact_id": "artifact-workflow-1", "uri": "artifacts/result.json", "artifact_type": "application/json"}},
		}}, nil
	}
	refreshed, changed, err := refreshCanvasInvocationRecord(canvasInvocationRecord{Status: "queued", Result: map[string]any{"run_id": "run-workflow-1"}})
	if err != nil {
		t.Fatal(err)
	}
	if calls != 1 || !changed || refreshed.Status != "succeeded" {
		t.Fatalf("workflow run did not materialize: calls=%d changed=%v record=%#v", calls, changed, refreshed)
	}
	if numberFloat(asMap(refreshed.Result)["progress"]) != 100 || asString(asMap(refreshed.Result)["artifact"].(map[string]any)["artifact_id"]) != "artifact-workflow-1" {
		t.Fatalf("workflow run projection missing progress or artifact: %#v", refreshed.Result)
	}
}
func TestCanvasActionPlanProjectsRunningTaskState(t *testing.T) {
	root, item := newExecutionTestCreative(t)
	resultNodeID := "node-running-result"
	invocation := canvascontract.Invocation{EffectKey: "generate-running", CapabilityID: "media.video.generate", Input: map[string]any{"prompt": "test"}}
	plan := executionPlan(item, "plan-running-task", invocation, false)
	plan.Mutations = []canvascontract.Mutation{{ID: "create-running-result", Action: "node.create", Node: map[string]any{
		"id": resultNodeID, "kind": "artifact", "title": "生成中结果", "x": 420, "y": 40, "width": 280, "height": 200,
		"ports":    []any{map[string]any{"id": "in", "direction": "input", "data_type": "video"}},
		"metadata": map[string]any{"execution_status": "pending", "expected_effect_key": "generate-running"},
	}}}
	plan.OutputBindings = []canvascontract.OutputBinding{{EffectKey: "generate-running", NodeID: resultNodeID, PortID: "in"}}
	planMap, err := canvasContractPlanAsMap(plan)
	if err != nil {
		t.Fatal(err)
	}
	if _, rpcErr := canvasV2ActionPlanApplyCapability(requestInput{WorkspaceRoot: root, CreativeID: item.ID, Plan: planMap}); rpcErr != nil {
		t.Fatal(rpcErr)
	}
	previous := canvasActionPlanDispatcher
	canvasActionPlanDispatcher = func(string, map[string]any) (map[string]any, error) {
		return map[string]any{"state": "running", "run_id": "run-video-1", "task_id": "task-video-1", "progress": 35}, nil
	}
	defer func() { canvasActionPlanDispatcher = previous }()
	if _, rpcErr := canvasV2ActionPlanExecuteCapability(requestInput{WorkspaceRoot: root, CreativeID: item.ID, Plan: planMap}); rpcErr != nil {
		t.Fatal(rpcErr)
	}
	loaded, err := loadCreative(root, item.ID)
	if err != nil {
		t.Fatal(err)
	}
	node := findCanvasNodeByID(asMapSlice(loaded.AtelierCanvasV2["nodes"]), resultNodeID)
	if node == nil {
		t.Fatal("running result node missing")
	}
	metadata := asMap(node["metadata"])
	if asString(metadata["execution_status"]) != "running" || asString(metadata["task_id"]) != "task-video-1" || numberFloat(metadata["execution_progress"]) != 35 {
		t.Fatalf("running task state not projected: %#v", node)
	}
	if asString(asMap(node["run_binding"])["run_id"]) != "run-video-1" {
		t.Fatalf("running task run binding not projected: %#v", node)
	}
}

func TestCanvasActionPlanRetryAndExternalCancelProjectStatus(t *testing.T) {
	root, item := newExecutionTestCreative(t)
	resultNodeID := "node-retry-result"
	invocation := canvascontract.Invocation{EffectKey: "generate-retry", CapabilityID: "media.video.generate", Input: map[string]any{"prompt": "retry"}}
	plan := executionPlan(item, "plan-retry-control", invocation, false)
	plan.Mutations = []canvascontract.Mutation{{ID: "create-retry-result", Action: "node.create", Node: map[string]any{
		"id": resultNodeID, "kind": "artifact", "title": "重试结果", "x": 420, "y": 40, "width": 280, "height": 200,
		"ports":    []any{map[string]any{"id": "in", "direction": "input", "data_type": "video"}},
		"metadata": map[string]any{"execution_status": "pending", "expected_effect_key": "generate-retry"},
	}}}
	plan.OutputBindings = []canvascontract.OutputBinding{{EffectKey: "generate-retry", NodeID: resultNodeID, PortID: "in"}}
	planMap, err := canvasContractPlanAsMap(plan)
	if err != nil {
		t.Fatal(err)
	}
	if _, rpcErr := canvasV2ActionPlanApplyCapability(requestInput{WorkspaceRoot: root, CreativeID: item.ID, Plan: planMap}); rpcErr != nil {
		t.Fatal(rpcErr)
	}
	previous := canvasActionPlanDispatcher
	defer func() { canvasActionPlanDispatcher = previous }()
	canvasActionPlanDispatcher = func(string, map[string]any) (map[string]any, error) {
		return nil, errors.New("provider failed")
	}
	first, rpcErr := canvasV2ActionPlanExecuteCapability(requestInput{WorkspaceRoot: root, CreativeID: item.ID, Plan: planMap})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	if first.(map[string]any)["state"] != "blocked" {
		t.Fatalf("first invocation should fail closed: %#v", first)
	}
	canvasActionPlanDispatcher = func(string, map[string]any) (map[string]any, error) {
		return map[string]any{"state": "running", "run_id": "run-retry-1", "progress": 20}, nil
	}
	confirmed := true
	retried, rpcErr := canvasV2ActionPlanRetryCapability(requestInput{WorkspaceRoot: root, CreativeID: item.ID, PlanID: plan.PlanID, EffectKey: invocation.EffectKey, Confirmed: &confirmed})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	retryPayload := retried.(map[string]any)
	if retryPayload["state"] != "retried" {
		t.Fatalf("retry should start a new effect: %#v", retryPayload)
	}
	loaded, err := loadCreative(root, item.ID)
	if err != nil {
		t.Fatal(err)
	}
	node := findCanvasNodeByID(asMapSlice(loaded.AtelierCanvasV2["nodes"]), resultNodeID)
	metadata := asMap(node["metadata"])
	if asString(metadata["execution_status"]) != "running" || asString(metadata["execution_plan_id"]) == plan.PlanID {
		t.Fatalf("retry status should project under a new plan: %#v", node)
	}
	canceled, rpcErr := canvasV2ActionPlanCancelCapability(requestInput{WorkspaceRoot: root, CreativeID: item.ID, PlanID: asString(retryPayload["plan_id"]), EffectKey: asString(retryPayload["effect_key"]), ExternalCanceled: true})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	if canceled.(map[string]any)["state"] != "canceled" {
		t.Fatalf("external run cancel should update local state: %#v", canceled)
	}
	loaded, err = loadCreative(root, item.ID)
	if err != nil {
		t.Fatal(err)
	}
	node = findCanvasNodeByID(asMapSlice(loaded.AtelierCanvasV2["nodes"]), resultNodeID)
	if asString(asMap(node["metadata"])["execution_status"]) != "canceled" {
		t.Fatalf("canceled status not projected: %#v", node)
	}
}

func TestCanvasActionPlanRecoverQueriesTaskAndBindsMediaJobOutput(t *testing.T) {
	root, item := newExecutionTestCreative(t)
	resultNodeID := "node-live-result"
	invocation := canvascontract.Invocation{EffectKey: "generate-live", CapabilityID: "media.video.generate", Input: map[string]any{"prompt": "live"}}
	plan := executionPlan(item, "plan-live-recovery", invocation, false)
	plan.Mutations = []canvascontract.Mutation{{ID: "create-live-result", Action: "node.create", Node: map[string]any{
		"id": resultNodeID, "kind": "artifact", "title": "实况结果", "x": 420, "y": 40, "width": 280, "height": 200,
		"ports":    []any{map[string]any{"id": "in", "direction": "input", "data_type": "video"}, map[string]any{"id": "out", "direction": "output", "data_type": "video"}},
		"metadata": map[string]any{"execution_status": "pending", "expected_effect_key": "generate-live"},
	}}}
	plan.OutputBindings = []canvascontract.OutputBinding{{EffectKey: "generate-live", NodeID: resultNodeID, PortID: "in"}}
	planMap, err := canvasContractPlanAsMap(plan)
	if err != nil {
		t.Fatal(err)
	}
	if _, rpcErr := canvasV2ActionPlanApplyCapability(requestInput{WorkspaceRoot: root, CreativeID: item.ID, Plan: planMap}); rpcErr != nil {
		t.Fatal(rpcErr)
	}
	previousDispatcher := canvasActionPlanDispatcher
	canvasActionPlanDispatcher = func(string, map[string]any) (map[string]any, error) {
		return map[string]any{"state": "running", "task_id": "media-job-live", "progress": 24}, nil
	}
	defer func() { canvasActionPlanDispatcher = previousDispatcher }()
	if _, rpcErr := canvasV2ActionPlanExecuteCapability(requestInput{WorkspaceRoot: root, CreativeID: item.ID, Plan: planMap}); rpcErr != nil {
		t.Fatal(rpcErr)
	}
	outputPath := filepath.Join(root, "artifacts", "live-result.mp4")
	if err := os.MkdirAll(filepath.Dir(outputPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(outputPath, []byte("video"), 0o644); err != nil {
		t.Fatal(err)
	}
	previousResolver := canvasInvocationSnapshot
	canvasInvocationSnapshot = func(capabilityID string, input map[string]any) (map[string]any, error) {
		if capabilityID != "media.job.get" || asString(input["job_id"]) != "media-job-live" {
			t.Fatalf("unexpected snapshot lookup: %s %#v", capabilityID, input)
		}
		return map[string]any{
			"job_id": "media-job-live", "status": "succeeded", "progress": 100,
			"outputs": []any{map[string]any{"media_id": "media-live", "path": outputPath, "mime_type": "video/mp4"}},
		}, nil
	}
	defer func() { canvasInvocationSnapshot = previousResolver }()
	recovered, rpcErr := canvasV2ActionPlanRecoverCapability(requestInput{WorkspaceRoot: root, CreativeID: item.ID, PlanID: plan.PlanID})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	if recovered.(map[string]any)["state"] != "recovered" {
		t.Fatalf("live task recovery should succeed: %#v", recovered)
	}
	loaded, err := loadCreative(root, item.ID)
	if err != nil {
		t.Fatal(err)
	}
	node := findCanvasNodeByID(asMapSlice(loaded.AtelierCanvasV2["nodes"]), resultNodeID)
	if node == nil {
		t.Fatal("recovered result node missing")
	}
	metadata := asMap(node["metadata"])
	artifact := asMap(node["artifact_ref"])
	if asString(metadata["execution_status"]) != "succeeded" || numberFloat(metadata["execution_progress"]) != 100 {
		t.Fatalf("task terminal state not projected: %#v", node)
	}
	if asString(artifact["artifact_id"]) != "media-live" || asString(artifact["uri"]) != "artifacts/live-result.mp4" || asString(artifact["mime_type"]) != "video/mp4" {
		t.Fatalf("media job output was not bound: %#v", artifact)
	}
	ledger, err := loadCanvasInvocationLedger(root, item.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(ledger.Items) != 1 || ledger.Items[0].Status != "succeeded" {
		t.Fatalf("task snapshot was not persisted: %#v", ledger.Items)
	}
	beforeRevision := loaded.Revision
	again, rpcErr := canvasV2ActionPlanRecoverCapability(requestInput{WorkspaceRoot: root, CreativeID: item.ID, PlanID: plan.PlanID})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	if again.(map[string]any)["projected"] == true {
		t.Fatalf("unchanged terminal projection must not rewrite the canvas: %#v", again)
	}
	after, err := loadCreative(root, item.ID)
	if err != nil {
		t.Fatal(err)
	}
	if after.Revision != beforeRevision {
		t.Fatalf("unchanged recovery advanced revision: before=%d after=%d", beforeRevision, after.Revision)
	}
}

func TestCanvasInvocationResultStateRecognizesArtifactRegistration(t *testing.T) {
	for _, state := range []string{"registered", "recorded", "ready", "materialized", "exported", "noop"} {
		if got := canvasInvocationResultState(map[string]any{"state": state}); got != "succeeded" {
			t.Fatalf("state %q mapped to %q, want succeeded", state, got)
		}
	}
	if got := canvasInvocationResultState(map[string]any{"state": "mystery"}); got != "unknown" {
		t.Fatalf("unknown state mapped to %q", got)
	}
}

func TestCanvasInvocationUnknownStateFailsClosed(t *testing.T) {
	root, item := newExecutionTestCreative(t)
	invocation := canvascontract.Invocation{EffectKey: "mystery-state", CapabilityID: "media.image.generate", Input: map[string]any{"prompt": "x"}}
	plan := executionPlan(item, "plan-mystery-state", invocation, false)
	receipts, blockers, err := executeCanvasActionPlanInvocations(root, item, plan, false, func(string, map[string]any) (map[string]any, error) {
		return map[string]any{"state": "mystery"}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(receipts) != 0 || len(blockers) != 1 || asString(blockers[0]["code"]) != "CANVAS_INVOCATION_STATE_UNKNOWN" {
		t.Fatalf("unknown result state must fail closed: receipts=%#v blockers=%#v", receipts, blockers)
	}
	ledger, err := loadCanvasInvocationLedger(root, item.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(ledger.Items) != 1 || ledger.Items[0].Status != "unknown" {
		t.Fatalf("unknown state was not persisted for recovery: %#v", ledger.Items)
	}
}
