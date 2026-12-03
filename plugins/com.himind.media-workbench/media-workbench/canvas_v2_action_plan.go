package main

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"

	"himind-plugin/media-workbench/internal/canvascontract"
	"himind-plugin/media-workbench/internal/himindjsonrpc"
)

const canvasActionPlanLedgerSchema = "himind.video.canvas-action-plan-ledger.v1"

type canvasActionPlanRecord struct {
	Schema                 string         `json:"schema"`
	PlanID                 string         `json:"plan_id"`
	CreativeID             string         `json:"creative_id"`
	Status                 string         `json:"status"`
	Plan                   map[string]any `json:"plan"`
	BaseCanvasRevision     int            `json:"base_canvas_revision"`
	AppliedCanvasRevision  int            `json:"applied_canvas_revision"`
	CreativeRevision       int            `json:"creative_revision"`
	AppliedAt              string         `json:"applied_at,omitempty"`
	UndoneAt               string         `json:"undone_at,omitempty"`
	UndoneCreativeRevision int            `json:"undone_creative_revision,omitempty"`
	PreviousDocument       map[string]any `json:"previous_document"`
	AppliedDocument        map[string]any `json:"applied_document"`
}

type canvasActionPlanLedger struct {
	Schema string                   `json:"schema"`
	Items  []canvasActionPlanRecord `json:"items"`
}

func canvasV2ActionPlanApplyCapability(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	item, err := loadCreative(root, in.CreativeID)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	if in.ExpectedUpdatedAt != "" && in.ExpectedUpdatedAt != item.UpdatedAt {
		return nil, himindjsonrpc.InvalidParams("creative was changed; refresh before applying canvas action plan")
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
	if plan.Status != "draft" && plan.Status != "pending_confirmation" {
		return nil, himindjsonrpc.InvalidParams("canvas action plan is not applicable in status " + plan.Status)
	}
	documentMap := item.AtelierCanvasV2
	if documentMap == nil {
		documentMap = defaultCanvasV2(item)
	}
	document, err := canvasDocumentFromMap(documentMap)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams("canvas is invalid: " + err.Error())
	}
	if plan.BaseCanvasRevision != document.Revision {
		return blockedCanvasActionPlan("CANVAS_ACTION_PLAN_STALE", "base_canvas_revision", "画布版本已变化，请重新生成动作计划")
	}
	if plan.Approval.Required {
		confirmed := in.Confirmed != nil && *in.Confirmed
		if !confirmed {
			return blockedCanvasActionPlan("CANVAS_ACTION_PLAN_CONFIRMATION_REQUIRED", "approval", "该动作计划需要用户确认后才能执行")
		}
		if expected := strings.TrimSpace(plan.Approval.ConfirmationToken); expected != "" && expected != strings.TrimSpace(in.ConfirmationToken) {
			return blockedCanvasActionPlan("CANVAS_ACTION_PLAN_CONFIRMATION_MISMATCH", "confirmation_token", "确认令牌不匹配")
		}
	}
	previousDocument := deepCloneAnyMap(documentMap)
	if err := applyCanvasActionPlanMutations(&document, plan.Mutations); err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	item.Revision++
	document.Revision = item.Revision
	if document.CreativeRef != nil {
		document.CreativeRef.Revision = item.Revision
	}
	if err := document.Validate(); err != nil {
		return nil, himindjsonrpc.InvalidParams("action plan result is invalid: " + err.Error())
	}
	raw, err := json.Marshal(document)
	if err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	appliedDocument := map[string]any{}
	if err := json.Unmarshal(raw, &appliedDocument); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	item.AtelierCanvasV2 = appliedDocument
	item.Status = "draft"
	item.Approval = map[string]any{"approved_revision": 0}
	if err := writeCreative(root, &item); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	appliedPlan := deepCloneAnyMap(in.Plan)
	appliedPlan["status"] = "applied"
	record := canvasActionPlanRecord{
		Schema: canvasActionPlanLedgerSchema, PlanID: plan.PlanID, CreativeID: item.ID,
		Status: "applied", Plan: appliedPlan, BaseCanvasRevision: plan.BaseCanvasRevision,
		AppliedCanvasRevision: item.Revision, CreativeRevision: item.Revision,
		AppliedAt: now(), PreviousDocument: previousDocument, AppliedDocument: appliedDocument,
	}
	ledger, ledgerErr := loadCanvasActionPlanLedger(root, item.ID)
	if ledgerErr != nil {
		return nil, himindjsonrpc.InternalError(ledgerErr.Error())
	}
	ledger.Items = append(ledger.Items, record)
	if ledgerErr := saveCanvasActionPlanLedger(root, item.ID, ledger); ledgerErr != nil {
		return nil, himindjsonrpc.InternalError(ledgerErr.Error())
	}
	executionCapability := ""
	if len(plan.Invocations) > 0 {
		executionCapability = "media.workbench.canvas.action-plan.execute"
	}
	return map[string]any{
		"state": "applied", "plan_id": plan.PlanID, "creative": item,
		"document": item.AtelierCanvasV2, "creative_revision": item.Revision,
		"canvas_revision": item.Revision, "action_count": len(plan.Mutations),
		"deferred_invocations": plan.Invocations, "execution_required": len(plan.Invocations) > 0,
		"execution_capability": executionCapability,
	}, nil
}

func canvasV2ActionPlanUndoCapability(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	item, err := loadCreative(root, in.CreativeID)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	if in.ExpectedUpdatedAt != "" && in.ExpectedUpdatedAt != item.UpdatedAt {
		return nil, himindjsonrpc.InvalidParams("creative was changed; refresh before undoing canvas action plan")
	}
	planID := strings.TrimSpace(in.PlanID)
	if planID == "" {
		return nil, himindjsonrpc.InvalidParams("plan_id is required")
	}
	ledger, err := loadCanvasActionPlanLedger(root, item.ID)
	if err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	index := -1
	for i := len(ledger.Items) - 1; i >= 0; i-- {
		if ledger.Items[i].PlanID == planID {
			index = i
			break
		}
	}
	if index < 0 {
		return nil, himindjsonrpc.InvalidParams("canvas action plan not found: " + planID)
	}
	record := ledger.Items[index]
	if record.Status != "applied" {
		return blockedCanvasActionPlan("CANVAS_ACTION_PLAN_NOT_UNDOABLE", "plan_id", "动作计划已经撤销或不可撤销")
	}
	if record.CreativeRevision != item.Revision {
		return blockedCanvasActionPlan("CANVAS_ACTION_PLAN_UNDO_STALE", "creative_revision", "动作计划执行后创作稿已有新版本，不能安全撤销")
	}
	document, err := canvasDocumentFromMap(record.PreviousDocument)
	if err != nil {
		return nil, himindjsonrpc.InternalError("stored canvas snapshot is invalid: " + err.Error())
	}
	item.Revision++
	document.Revision = item.Revision
	if document.CreativeRef != nil {
		document.CreativeRef.Revision = item.Revision
	}
	if err := document.Validate(); err != nil {
		return nil, himindjsonrpc.InternalError("stored canvas snapshot cannot be restored: " + err.Error())
	}
	raw, err := json.Marshal(document)
	if err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	snapshot := map[string]any{}
	if err := json.Unmarshal(raw, &snapshot); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	item.AtelierCanvasV2 = snapshot
	item.Status = "draft"
	item.Approval = map[string]any{"approved_revision": 0}
	if err := writeCreative(root, &item); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	record.Status = "undone"
	record.UndoneAt = now()
	record.UndoneCreativeRevision = item.Revision
	ledger.Items[index] = record
	if err := saveCanvasActionPlanLedger(root, item.ID, ledger); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	return map[string]any{
		"state": "undone", "plan_id": planID, "creative": item,
		"document": item.AtelierCanvasV2, "creative_revision": item.Revision,
		"canvas_revision": item.Revision,
	}, nil
}

func applyCanvasActionPlanMutations(document *canvascontract.Document, mutations []canvascontract.Mutation) error {
	for _, mutation := range mutations {
		switch mutation.Action {
		case "node.create":
			node, err := canvasActionNodeFromMap(mutation.Node)
			if err != nil {
				return fmt.Errorf("mutation %s: %w", mutation.ID, err)
			}
			if canvasActionNodeIndex(*document, node.ID) >= 0 {
				return fmt.Errorf("mutation %s: node already exists: %s", mutation.ID, node.ID)
			}
			document.Nodes = append(document.Nodes, node)
		case "node.update", "node.move":
			index := canvasActionNodeIndex(*document, mutation.NodeID)
			if index < 0 {
				return fmt.Errorf("mutation %s: node not found: %s", mutation.ID, mutation.NodeID)
			}
			merged, err := canvasActionMergeNode(document.Nodes[index], mutation.Node, mutation.NodeID)
			if err != nil {
				return fmt.Errorf("mutation %s: %w", mutation.ID, err)
			}
			document.Nodes[index] = merged
		case "node.delete":
			index := canvasActionNodeIndex(*document, mutation.NodeID)
			if index < 0 {
				return fmt.Errorf("mutation %s: node not found: %s", mutation.ID, mutation.NodeID)
			}
			document.Nodes = append(document.Nodes[:index], document.Nodes[index+1:]...)
			edges := document.Edges[:0]
			for _, edge := range document.Edges {
				if edge.SourceNodeID != mutation.NodeID && edge.TargetNodeID != mutation.NodeID {
					edges = append(edges, edge)
				}
			}
			document.Edges = edges
		case "edge.create":
			edge, err := canvasActionEdgeFromMap(mutation.Edge)
			if err != nil {
				return fmt.Errorf("mutation %s: %w", mutation.ID, err)
			}
			if canvasActionEdgeIndex(*document, edge.ID) >= 0 {
				return fmt.Errorf("mutation %s: edge already exists: %s", mutation.ID, edge.ID)
			}
			if canvasActionNodeIndex(*document, edge.SourceNodeID) < 0 || canvasActionNodeIndex(*document, edge.TargetNodeID) < 0 {
				return fmt.Errorf("mutation %s: edge endpoint is missing", mutation.ID)
			}
			document.Edges = append(document.Edges, edge)
		case "edge.delete":
			index := canvasActionEdgeIndex(*document, mutation.EdgeID)
			if index < 0 {
				return fmt.Errorf("mutation %s: edge not found: %s", mutation.ID, mutation.EdgeID)
			}
			document.Edges = append(document.Edges[:index], document.Edges[index+1:]...)
		case "view.set":
			if len(mutation.Viewport) == 0 {
				return fmt.Errorf("mutation %s: viewport is required", mutation.ID)
			}
			found := false
			for i := range document.Views {
				if document.Views[i].ID != mutation.ViewID {
					continue
				}
				viewMap := canvasActionViewToMap(document.Views[i])
				viewMap["viewport"] = mutation.Viewport
				raw, err := json.Marshal(viewMap)
				if err != nil {
					return fmt.Errorf("mutation %s: %w", mutation.ID, err)
				}
				if err := json.Unmarshal(raw, &document.Views[i]); err != nil {
					return fmt.Errorf("mutation %s: %w", mutation.ID, err)
				}
				found = true
				break
			}
			if !found {
				return fmt.Errorf("mutation %s: view not found: %s", mutation.ID, mutation.ViewID)
			}
		default:
			return fmt.Errorf("mutation %s: unsupported action %s", mutation.ID, mutation.Action)
		}
	}
	return nil
}

func canvasActionPlanFromMap(value map[string]any) (canvascontract.ActionPlan, error) {
	var plan canvascontract.ActionPlan
	raw, err := json.Marshal(value)
	if err != nil {
		return plan, err
	}
	if err := json.Unmarshal(raw, &plan); err != nil {
		return plan, err
	}
	return plan, nil
}

func canvasActionNodeFromMap(value map[string]any) (canvascontract.Node, error) {
	var node canvascontract.Node
	raw, err := json.Marshal(value)
	if err != nil {
		return node, err
	}
	if err := json.Unmarshal(raw, &node); err != nil {
		return node, err
	}
	if strings.TrimSpace(node.ID) == "" {
		return node, fmt.Errorf("node.id is required")
	}
	return node, nil
}

func canvasActionEdgeFromMap(value map[string]any) (canvascontract.Edge, error) {
	var edge canvascontract.Edge
	raw, err := json.Marshal(value)
	if err != nil {
		return edge, err
	}
	if err := json.Unmarshal(raw, &edge); err != nil {
		return edge, err
	}
	if strings.TrimSpace(edge.ID) == "" {
		return edge, fmt.Errorf("edge.id is required")
	}
	return edge, nil
}

func canvasActionMergeNode(existing canvascontract.Node, patch map[string]any, nodeID string) (canvascontract.Node, error) {
	merged := canvasActionNodeToMap(existing)
	for key, value := range patch {
		merged[key] = value
	}
	if strings.TrimSpace(nodeID) != "" {
		merged["id"] = nodeID
	}
	return canvasActionNodeFromMap(merged)
}

func canvasActionNodeToMap(node canvascontract.Node) map[string]any {
	raw, _ := json.Marshal(node)
	value := map[string]any{}
	_ = json.Unmarshal(raw, &value)
	return value
}

func canvasActionViewToMap(view canvascontract.View) map[string]any {
	raw, _ := json.Marshal(view)
	value := map[string]any{}
	_ = json.Unmarshal(raw, &value)
	return value
}

func canvasActionNodeIndex(document canvascontract.Document, id string) int {
	for i, node := range document.Nodes {
		if node.ID == id {
			return i
		}
	}
	return -1
}

func canvasActionEdgeIndex(document canvascontract.Document, id string) int {
	for i, edge := range document.Edges {
		if edge.ID == id {
			return i
		}
	}
	return -1
}

func canvasActionPlanLedgerPath(root, creativeID string) string {
	return filepath.Join(creativeRoot(root, creativeID), "canvas-action-plans.json")
}

func loadCanvasActionPlanLedger(root, creativeID string) (canvasActionPlanLedger, error) {
	ledger := canvasActionPlanLedger{Schema: canvasActionPlanLedgerSchema, Items: []canvasActionPlanRecord{}}
	path := canvasActionPlanLedgerPath(root, creativeID)
	if !fileExists(path) {
		return ledger, nil
	}
	if err := readJSON(path, &ledger); err != nil {
		return ledger, err
	}
	if ledger.Schema != canvasActionPlanLedgerSchema {
		return ledger, fmt.Errorf("unsupported canvas action plan ledger schema: %s", ledger.Schema)
	}
	if ledger.Items == nil {
		ledger.Items = []canvasActionPlanRecord{}
	}
	return ledger, nil
}

func saveCanvasActionPlanLedger(root, creativeID string, ledger canvasActionPlanLedger) error {
	ledger.Schema = canvasActionPlanLedgerSchema
	return writeJSON(canvasActionPlanLedgerPath(root, creativeID), ledger)
}

func blockedCanvasActionPlan(code, path, message string) (any, *himindjsonrpc.Error) {
	return map[string]any{
		"state": "blocked", "retryable": true,
		"blockers": []map[string]any{issue(code, path, message, "刷新画布或重新生成动作计划")},
	}, nil
}

func deepCloneAnyMap(value map[string]any) map[string]any {
	if value == nil {
		return nil
	}
	raw, _ := json.Marshal(value)
	clone := map[string]any{}
	_ = json.Unmarshal(raw, &clone)
	return clone
}
