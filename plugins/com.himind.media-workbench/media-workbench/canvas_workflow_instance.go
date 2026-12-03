package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"himind-plugin/media-workbench/internal/canvascontract"
	"himind-plugin/media-workbench/internal/himindjsonrpc"
)

type canvasWorkflowInstancePreview struct {
	State           string           `json:"state"`
	InstanceID      string           `json:"instance_id"`
	From            map[string]any   `json:"from"`
	To              map[string]any   `json:"to"`
	KeptBindings    map[string]any   `json:"kept_bindings"`
	RemovedBindings []string         `json:"removed_bindings"`
	MissingRequired []string         `json:"missing_required_slots"`
	TypeConflicts   []string         `json:"type_conflicts"`
	PreviewToken    string           `json:"preview_token"`
	RequiresConfirm bool             `json:"requires_confirmation"`
	Blockers        []map[string]any `json:"blockers"`
}

func canvasWorkflowInstanceCreateCapability(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	item, err := loadCreative(root, in.CreativeID)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	if in.ExpectedUpdatedAt != "" && in.ExpectedUpdatedAt != item.UpdatedAt {
		return nil, himindjsonrpc.InvalidParams("creative was changed; refresh before creating workflow instance")
	}
	workflowID := strings.TrimSpace(in.WorkflowID)
	version := strings.TrimSpace(in.WorkflowVersion)
	digest := strings.TrimSpace(in.PackageDigest)
	if workflowID == "" || version == "" || digest == "" {
		return nil, himindjsonrpc.InvalidParams("workflow_id, workflow_version and package_digest are required")
	}
	slots, slotBlockers := normalizeCanvasWorkflowInputSlots(in.InputSlots)
	if len(slotBlockers) > 0 {
		return map[string]any{"state": "blocked", "blockers": slotBlockers}, nil
	}
	instanceID := strings.TrimSpace(in.InstanceID)
	if instanceID == "" {
		instanceID = "workflow-instance-" + shortHash(fmt.Sprintf("%s|%s|%s|%s|%d", item.ID, workflowID, version, digest, time.Now().UnixNano()))
	}
	documentMap := item.AtelierCanvasV2
	if documentMap == nil {
		documentMap = defaultCanvasV2(item)
	}
	document, docErr := canvasDocumentFromMap(documentMap)
	if docErr != nil {
		return nil, himindjsonrpc.InvalidParams(docErr.Error())
	}
	if existing := findCanvasWorkflowInstanceNode(documentMap, instanceID); len(existing) > 0 {
		meta := asMap(existing["metadata"])
		if asString(meta["template_workflow_id"]) == workflowID && asString(meta["template_version"]) == version && asString(meta["template_digest"]) == digest {
			return map[string]any{"state": "existing", "instance": existing, "creative": item, "document": documentMap}, nil
		}
		return blockedCanvasActionPlan("CANVAS_WORKFLOW_INSTANCE_EXISTS", "instance_id", "同一实例 ID 已绑定其他模板版本")
	}
	x := 64.0
	for _, node := range document.Nodes {
		right := node.X + node.Width + 56
		if right > x {
			x = right
		}
	}
	title := strings.TrimSpace(in.Name)
	if title == "" {
		title = "工作流实例"
	}
	metadata := map[string]any{
		"instance_id": instanceID, "template_workflow_id": workflowID,
		"template_version": version, "template_digest": digest,
		"input_slots": slots, "input_bindings": cloneMapAny(in.InputBindings),
		"runtime_state": "configured", "run_id": "", "run_status": "not_started",
		"version_history": []any{},
		"updated_at":      now(),
	}
	if strings.TrimSpace(in.Description) != "" {
		metadata["description"] = strings.TrimSpace(in.Description)
	}
	nodeID := canvasWorkflowInstanceNodeID(instanceID)
	node := map[string]any{
		"id": nodeID, "kind": "workflow", "title": title,
		"x": x, "y": 80, "width": 320, "height": 210,
		"ports": []any{
			map[string]any{"id": "in", "direction": "input", "data_type": "any"},
			map[string]any{"id": "out", "direction": "output", "data_type": "any"},
		},
		"metadata": metadata,
	}
	payload, blockers, applyErr := applyWorkflowInstanceNodeMutation(root, item, "workflow-instance-create-"+instanceID+"-"+shortHash(digest), "node.create", nodeID, node)
	if applyErr != nil {
		return nil, himindjsonrpc.InternalError(applyErr.Error())
	}
	if len(blockers) > 0 {
		return map[string]any{"state": "blocked", "blockers": blockers}, nil
	}
	createdDocument := asMap(payload["document"])
	createdNode := findCanvasWorkflowInstanceNode(createdDocument, instanceID)
	payload["state"] = "created"
	payload["instance"] = createdNode
	payload["instance_id"] = instanceID
	return payload, nil
}

func canvasWorkflowInstanceUpdatePreviewCapability(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	item, err := loadCreative(root, in.CreativeID)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	preview, previewErr := buildCanvasWorkflowInstanceUpdatePreview(item, in)
	if previewErr != nil {
		return nil, himindjsonrpc.InvalidParams(previewErr.Error())
	}
	return preview, nil
}

func canvasWorkflowInstanceUpdateApplyCapability(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	item, err := loadCreative(root, in.CreativeID)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	if in.ExpectedUpdatedAt != "" && in.ExpectedUpdatedAt != item.UpdatedAt {
		return nil, himindjsonrpc.InvalidParams("creative was changed; refresh before applying workflow instance upgrade")
	}
	preview, previewErr := buildCanvasWorkflowInstanceUpdatePreview(item, in)
	if previewErr != nil {
		return nil, himindjsonrpc.InvalidParams(previewErr.Error())
	}
	if preview.State == "blocked" {
		return map[string]any{"state": "blocked", "preview": preview, "blockers": preview.Blockers}, nil
	}
	if strings.TrimSpace(in.PreviewToken) == "" || strings.TrimSpace(in.PreviewToken) != preview.PreviewToken {
		return blockedCanvasActionPlan("CANVAS_WORKFLOW_UPDATE_PREVIEW_STALE", "preview_token", "实例升级预览已过期，请重新生成差异")
	}
	documentMap := item.AtelierCanvasV2
	if documentMap == nil {
		documentMap = defaultCanvasV2(item)
	}
	node := findCanvasWorkflowInstanceNode(documentMap, in.InstanceID)
	if len(node) == 0 {
		return blockedCanvasActionPlan("CANVAS_WORKFLOW_INSTANCE_NOT_FOUND", "instance_id", "工作流实例节点不存在")
	}
	meta := cloneMapAny(asMap(node["metadata"]))
	history := appendCanvasWorkflowVersionHistory(asMapSlice(meta["version_history"]), canvasWorkflowVersionSnapshot(node, "upgrade"))
	meta["version_history"] = anyMapSlice(history)
	meta["template_workflow_id"] = strings.TrimSpace(in.TargetWorkflowID)
	meta["template_version"] = strings.TrimSpace(in.TargetWorkflowVersion)
	meta["template_digest"] = strings.TrimSpace(in.TargetPackageDigest)
	meta["input_slots"] = preview.To["input_slots"]
	meta["input_bindings"] = preview.KeptBindings
	meta["runtime_state"] = "configured"
	meta["run_id"] = ""
	meta["run_status"] = "not_started"
	delete(meta, "execution_error")
	delete(meta, "execution_updated_at")
	meta["updated_at"] = now()
	patch := map[string]any{"metadata": meta, "artifact_ref": nil, "run_binding": nil}
	payload, blockers, applyErr := applyWorkflowInstanceNodeMutation(root, item, "workflow-instance-upgrade-"+in.InstanceID+"-"+shortHash(preview.PreviewToken), "node.update", asString(node["id"]), patch)
	if applyErr != nil {
		return nil, himindjsonrpc.InternalError(applyErr.Error())
	}
	if len(blockers) > 0 {
		return map[string]any{"state": "blocked", "blockers": blockers, "preview": preview}, nil
	}
	payload["state"] = "updated"
	payload["preview"] = preview
	payload["instance"] = findCanvasWorkflowInstanceNode(asMap(payload["document"]), in.InstanceID)
	return payload, nil
}

func canvasWorkflowInstanceRecordRunCapability(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	item, err := loadCreative(root, in.CreativeID)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	if in.ExpectedUpdatedAt != "" && in.ExpectedUpdatedAt != item.UpdatedAt {
		return nil, himindjsonrpc.InvalidParams("creative was changed; refresh before recording workflow run")
	}
	runID := strings.TrimSpace(in.RunID)
	if runID == "" {
		return nil, himindjsonrpc.InvalidParams("run_id is required")
	}
	documentMap := item.AtelierCanvasV2
	if documentMap == nil {
		documentMap = defaultCanvasV2(item)
	}
	node := findCanvasWorkflowInstanceNode(documentMap, in.InstanceID)
	if len(node) == 0 {
		return blockedCanvasActionPlan("CANVAS_WORKFLOW_INSTANCE_NOT_FOUND", "instance_id", "工作流实例节点不存在")
	}
	meta := cloneMapAny(asMap(node["metadata"]))
	meta["run_id"] = runID
	status := strings.TrimSpace(in.RunStatus)
	if status == "" {
		status = "unknown"
	}
	meta["run_status"] = status
	meta["runtime_state"] = status
	meta["execution_updated_at"] = now()
	if status == "failed" || status == "canceled" {
		meta["execution_error"] = firstNonEmpty(asString(in.RunArtifactRef["error"]), "工作流运行状态为 "+status)
	} else {
		delete(meta, "execution_error")
	}
	patch := map[string]any{
		"metadata":    meta,
		"run_binding": map[string]any{"run_id": runID, "step_id": "workflow-instance", "effect_key": runID, "artifact_port": "out"},
	}
	if artifact := cloneMapAny(in.RunArtifactRef); len(artifact) > 0 {
		ref, artifactErr := canvasInvocationArtifactRef(root, artifact)
		if artifactErr != nil {
			return nil, himindjsonrpc.InvalidParams(artifactErr.Error())
		}
		patch["artifact_ref"] = ref
	}
	payload, blockers, applyErr := applyWorkflowInstanceNodeMutation(root, item, "workflow-instance-run-"+in.InstanceID+"-"+shortHash(runID), "node.update", asString(node["id"]), patch)
	if applyErr != nil {
		return nil, himindjsonrpc.InternalError(applyErr.Error())
	}
	if len(blockers) > 0 {
		return map[string]any{"state": "blocked", "blockers": blockers}, nil
	}
	payload["state"] = "recorded"
	payload["instance"] = findCanvasWorkflowInstanceNode(asMap(payload["document"]), in.InstanceID)
	return payload, nil
}

func buildCanvasWorkflowInstanceUpdatePreview(item creativePackage, in requestInput) (canvasWorkflowInstancePreview, error) {
	preview := canvasWorkflowInstancePreview{
		State: "ready", InstanceID: strings.TrimSpace(in.InstanceID), KeptBindings: map[string]any{},
		RemovedBindings: []string{}, MissingRequired: []string{}, TypeConflicts: []string{}, Blockers: []map[string]any{},
	}
	documentMap := item.AtelierCanvasV2
	if documentMap == nil {
		documentMap = defaultCanvasV2(item)
	}
	node := findCanvasWorkflowInstanceNode(documentMap, preview.InstanceID)
	if len(node) == 0 {
		return preview, fmt.Errorf("workflow instance not found: %s", preview.InstanceID)
	}
	meta := asMap(node["metadata"])
	preview.From = map[string]any{
		"workflow_id": asString(meta["template_workflow_id"]), "version": asString(meta["template_version"]), "package_digest": asString(meta["template_digest"]),
		"input_slots": cloneAny(meta["input_slots"]), "input_bindings": cloneMapAny(asMap(meta["input_bindings"])),
	}
	targetSlots, slotBlockers := normalizeCanvasWorkflowInputSlots(in.InputSlots)
	preview.Blockers = append(preview.Blockers, slotBlockers...)
	preview.To = map[string]any{
		"workflow_id":    firstNonEmpty(strings.TrimSpace(in.TargetWorkflowID), strings.TrimSpace(in.WorkflowID)),
		"version":        firstNonEmpty(strings.TrimSpace(in.TargetWorkflowVersion), strings.TrimSpace(in.WorkflowVersion)),
		"package_digest": firstNonEmpty(strings.TrimSpace(in.TargetPackageDigest), strings.TrimSpace(in.PackageDigest)),
		"input_slots":    targetSlots,
	}
	currentBindings := asMap(meta["input_bindings"])
	currentSlots := map[string]map[string]any{}
	for _, slot := range asMapSlice(meta["input_slots"]) {
		currentSlots[asString(slot["id"])] = slot
	}
	expectedKeys := map[string]bool{}
	for _, slot := range targetSlots {
		key := asString(slot["id"])
		expectedKeys[key] = true
		if value, exists := currentBindings[key]; exists {
			preview.KeptBindings[key] = cloneAny(value)
		} else if boolValue(slot["required"]) {
			preview.MissingRequired = append(preview.MissingRequired, key)
		}
		if previous := currentSlots[key]; len(previous) > 0 && !canvasRecipeTypesCompatible(firstNonEmpty(asString(previous["data_type"]), "any"), firstNonEmpty(asString(slot["data_type"]), "any")) {
			if _, bound := currentBindings[key]; bound {
				preview.TypeConflicts = append(preview.TypeConflicts, key)
			}
		}
	}
	for key := range currentBindings {
		if !expectedKeys[key] {
			preview.RemovedBindings = append(preview.RemovedBindings, key)
		}
	}
	sort.Strings(preview.RemovedBindings)
	if len(preview.MissingRequired) > 0 {
		preview.Blockers = append(preview.Blockers, issue("CANVAS_WORKFLOW_REQUIRED_INPUT_MISSING", "input_slots", "目标版本缺少必需输入："+strings.Join(preview.MissingRequired, "、"), "为必需槽位补充兼容绑定"))
	}
	if len(preview.TypeConflicts) > 0 {
		preview.Blockers = append(preview.Blockers, issue("CANVAS_WORKFLOW_INPUT_TYPE_CONFLICT", "input_slots", "输入槽类型变化："+strings.Join(preview.TypeConflicts, "、"), "迁移绑定或选择兼容版本"))
	}
	preview.RequiresConfirm = asString(preview.From["workflow_id"]) != asString(preview.To["workflow_id"]) || asString(preview.From["version"]) != asString(preview.To["version"]) || asString(preview.From["package_digest"]) != asString(preview.To["package_digest"])
	if !preview.RequiresConfirm {
		preview.State = "noop"
	}
	if len(preview.Blockers) > 0 {
		preview.State = "blocked"
	}
	tokenPayload, _ := json.Marshal(map[string]any{
		"creative_id": item.ID, "canvas_revision": numberValue(documentMap["revision"]), "instance_id": preview.InstanceID,
		"from": preview.From, "to": preview.To, "kept": preview.KeptBindings, "removed": preview.RemovedBindings,
	})
	sum := sha256.Sum256(tokenPayload)
	preview.PreviewToken = hex.EncodeToString(sum[:])
	return preview, nil
}

func normalizeCanvasWorkflowInputSlots(slots []map[string]any) ([]map[string]any, []map[string]any) {
	seen := map[string]bool{}
	out := make([]map[string]any, 0, len(slots))
	blockers := []map[string]any{}
	for _, slot := range slots {
		id := strings.TrimSpace(asString(slot["id"]))
		if id == "" || seen[id] {
			blockers = append(blockers, issue("CANVAS_WORKFLOW_INPUT_SLOT_INVALID", "input_slots", "输入槽 ID 为空或重复："+id, "修正工作流输入槽"))
			continue
		}
		seen[id] = true
		out = append(out, map[string]any{
			"id": id, "label": firstNonEmpty(asString(slot["label"]), id),
			"data_type": firstNonEmpty(asString(slot["data_type"]), "any"),
			"required":  boolValue(slot["required"]),
		})
	}
	return out, blockers
}

func findCanvasWorkflowInstanceNode(document map[string]any, instanceID string) map[string]any {
	instanceID = strings.TrimSpace(instanceID)
	for _, node := range asMapSlice(document["nodes"]) {
		if asString(node["kind"]) != "workflow" {
			continue
		}
		if asString(asMap(node["metadata"])["instance_id"]) == instanceID {
			return node
		}
	}
	return nil
}

func canvasWorkflowInstanceNodeID(instanceID string) string {
	return "workflow-instance-" + shortHash(instanceID)
}

func applyWorkflowInstanceNodeMutation(root string, item creativePackage, planID, action, nodeID string, node map[string]any) (map[string]any, []map[string]any, error) {
	documentMap := item.AtelierCanvasV2
	if documentMap == nil {
		documentMap = defaultCanvasV2(item)
	}
	mutation := map[string]any{"id": planID + "-mutation", "action": action, "node": node}
	if action == "node.update" {
		mutation["node_id"] = nodeID
	}
	plan := map[string]any{
		"schema": canvascontract.ActionSchema, "plan_id": planID, "canvas_id": item.ID,
		"base_canvas_revision": numberValue(documentMap["revision"]), "intent": "更新画布工作流实例",
		"mutations": []any{mutation}, "invocations": []any{}, "output_bindings": []any{},
		"approval": map[string]any{"required": false}, "status": "draft",
	}
	result, rpcErr := canvasV2ActionPlanApplyCapability(requestInput{
		WorkspaceRoot: root, CreativeID: item.ID, ExpectedUpdatedAt: item.UpdatedAt, Plan: plan,
	})
	if rpcErr != nil {
		return nil, nil, fmt.Errorf("%s", rpcErr.Message)
	}
	payload := asMap(result)
	if asString(payload["state"]) == "blocked" {
		return nil, asMapSlice(payload["blockers"]), nil
	}
	if asString(asMap(payload["document"])["schema"]) == "" {
		return nil, nil, fmt.Errorf("workflow instance mutation did not return a Canvas V2 document")
	}
	return payload, nil, nil
}

func canvasWorkflowVersionSnapshot(node map[string]any, reason string) map[string]any {
	meta := asMap(node["metadata"])
	workflowID := strings.TrimSpace(asString(meta["template_workflow_id"]))
	version := strings.TrimSpace(asString(meta["template_version"]))
	digest := strings.TrimSpace(asString(meta["template_digest"]))
	historyID := "version-" + shortHash(fmt.Sprintf("%s|%s|%s|%s|%s|%d", asString(node["id"]), workflowID, version, digest, reason, time.Now().UnixNano()))
	return map[string]any{
		"history_id": historyID, "reason": strings.TrimSpace(reason), "captured_at": now(),
		"workflow_id": workflowID, "version": version, "package_digest": digest,
		"input_slots": cloneAny(meta["input_slots"]), "input_bindings": cloneMapAny(asMap(meta["input_bindings"])),
		"runtime_state": asString(meta["runtime_state"]), "run_id": asString(meta["run_id"]), "run_status": asString(meta["run_status"]),
		"artifact_ref": cloneAny(node["artifact_ref"]), "run_binding": cloneAny(node["run_binding"]),
	}
}

func appendCanvasWorkflowVersionHistory(history []map[string]any, snapshot map[string]any) []map[string]any {
	history = append(history, snapshot)
	if len(history) > 20 {
		history = history[len(history)-20:]
	}
	return history
}

func canvasWorkflowInstanceRollbackCapability(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	if in.Confirmed == nil || !*in.Confirmed {
		return map[string]any{"state": "blocked", "blockers": []map[string]any{issue("CANVAS_WORKFLOW_ROLLBACK_CONFIRMATION_REQUIRED", "confirmed", "工作流实例回滚需要用户确认", "确认后再执行回滚；既有产物不会删除")}}, nil
	}
	historyID := strings.TrimSpace(in.HistoryID)
	if historyID == "" {
		return nil, himindjsonrpc.InvalidParams("history_id is required")
	}
	item, err := loadCreative(root, in.CreativeID)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	if in.ExpectedUpdatedAt != "" && in.ExpectedUpdatedAt != item.UpdatedAt {
		return nil, himindjsonrpc.InvalidParams("creative was changed; refresh before rolling back workflow instance")
	}
	documentMap := item.AtelierCanvasV2
	if documentMap == nil {
		documentMap = defaultCanvasV2(item)
	}
	node := findCanvasWorkflowInstanceNode(documentMap, in.InstanceID)
	if len(node) == 0 {
		return blockedCanvasActionPlan("CANVAS_WORKFLOW_INSTANCE_NOT_FOUND", "instance_id", "工作流实例节点不存在")
	}
	meta := cloneMapAny(asMap(node["metadata"]))
	history := append([]map[string]any(nil), asMapSlice(meta["version_history"])...)
	targetIndex := -1
	var target map[string]any
	for index, snapshot := range history {
		if asString(snapshot["history_id"]) == historyID {
			targetIndex = index
			target = cloneMapAny(snapshot)
			break
		}
	}
	if targetIndex < 0 || len(target) == 0 {
		return blockedCanvasActionPlan("CANVAS_WORKFLOW_VERSION_NOT_FOUND", "history_id", "目标工作流版本不在实例历史中")
	}
	current := canvasWorkflowVersionSnapshot(node, "rollback")
	nextHistory := append([]map[string]any(nil), history[:targetIndex]...)
	nextHistory = append(nextHistory, history[targetIndex+1:]...)
	nextHistory = appendCanvasWorkflowVersionHistory(nextHistory, current)
	meta["template_workflow_id"] = asString(target["workflow_id"])
	meta["template_version"] = asString(target["version"])
	meta["template_digest"] = asString(target["package_digest"])
	meta["input_slots"] = cloneAny(target["input_slots"])
	meta["input_bindings"] = cloneMapAny(asMap(target["input_bindings"]))
	meta["runtime_state"] = firstNonEmpty(asString(target["runtime_state"]), "configured")
	meta["run_id"] = asString(target["run_id"])
	meta["run_status"] = firstNonEmpty(asString(target["run_status"]), "not_started")
	meta["version_history"] = anyMapSlice(nextHistory)
	meta["updated_at"] = now()
	delete(meta, "execution_error")
	delete(meta, "execution_updated_at")
	patch := map[string]any{"metadata": meta, "artifact_ref": cloneAny(target["artifact_ref"]), "run_binding": cloneAny(target["run_binding"])}
	payload, blockers, applyErr := applyWorkflowInstanceNodeMutation(root, item, "workflow-instance-rollback-"+in.InstanceID+"-"+shortHash(historyID), "node.update", asString(node["id"]), patch)
	if applyErr != nil {
		return nil, himindjsonrpc.InternalError(applyErr.Error())
	}
	if len(blockers) > 0 {
		return map[string]any{"state": "blocked", "blockers": blockers}, nil
	}
	payload["state"] = "rolled_back"
	payload["from"] = current
	payload["to"] = target
	payload["instance"] = findCanvasWorkflowInstanceNode(asMap(payload["document"]), in.InstanceID)
	return payload, nil
}
func cloneMapAny(value map[string]any) map[string]any {
	if value == nil {
		return map[string]any{}
	}
	return deepCloneAnyMap(value)
}
