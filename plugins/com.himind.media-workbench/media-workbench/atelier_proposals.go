package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	"himind-plugin/media-workbench/internal/himindjsonrpc"
)

const atelierProposalSchemaVersion = "himind.video.agent-canvas-proposal.v1"

func countPendingAtelierProposals(items []map[string]any) int {
	count := 0
	for _, item := range items {
		if asString(item["status"]) == "pending" {
			count++
		}
	}
	return count
}

func atelierProposalCreate(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	item, err := loadCreative(root, in.CreativeID)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	intent := strings.TrimSpace(in.Intent)
	if intent == "" {
		return nil, himindjsonrpc.InvalidParams("intent is required")
	}
	if len(in.Operations) == 0 {
		return nil, himindjsonrpc.InvalidParams("operations are required")
	}
	baseCanvasV2Document, operationErr := canvasV2DocumentForProposal(item)
	if operationErr != nil {
		return map[string]any{"state": "blocked", "blockers": []map[string]any{issue("CREATIVE_ATELIER_V2_UNAVAILABLE", "canvas_v2", "Canvas V2 尚不可用于提案", "重新打开画布后再生成提案")}, "retryable": true}, nil
	}
	canvasV2DocumentValue, operationErr := canvasV2DocumentAsMap(baseCanvasV2Document)
	if operationErr != nil {
		return nil, himindjsonrpc.InternalError(operationErr.Error())
	}
	mutations, diff, operationErr := canvasV2MutationsFromAtelierOperations(item, baseCanvasV2Document, in.Operations)
	if operationErr != nil {
		return map[string]any{"state": "blocked", "blockers": []map[string]any{issue("CREATIVE_ATELIER_PROPOSAL_INVALID", "operations", operationErr.Error(), "修正画布操作")}, "retryable": true}, nil
	}
	candidateDocument, operationErr := canvasDocumentFromMap(deepCloneAnyMap(canvasV2DocumentValue))
	if operationErr != nil {
		return nil, himindjsonrpc.InternalError(operationErr.Error())
	}
	if operationErr := applyCanvasActionPlanMutations(&candidateDocument, mutations); operationErr != nil {
		return map[string]any{"state": "blocked", "blockers": []map[string]any{issue("CREATIVE_ATELIER_PROPOSAL_INVALID", "operations", operationErr.Error(), "修正画布操作")}, "retryable": true}, nil
	}
	if operationErr := candidateDocument.Validate(); operationErr != nil {
		return map[string]any{"state": "blocked", "blockers": []map[string]any{issue("CREATIVE_ATELIER_PROPOSAL_INVALID", "operations", "提案结果不满足 Canvas V2 契约: "+operationErr.Error(), "修正画布操作")}, "retryable": true}, nil
	}
	riskFlags := make([]string, 0)
	for _, operation := range in.Operations {
		if asString(operation["action"]) == "remove_node" {
			riskFlags = append(riskFlags, "remove_node")
		}
	}
	if len(in.Operations) > 10 {
		riskFlags = append(riskFlags, "large_change")
	}
	costEstimate := any(nil)
	if in.CostEstimate != nil {
		costEstimate = *in.CostEstimate
	}
	if in.CostEstimate != nil && *in.CostEstimate > 0 {
		riskFlags = append(riskFlags, "cost_declared")
	}
	riskDetails := []string{"仅影响画布节点、连线与布局，不会改写剧本、镜头或素材。"}
	if containsExactString(riskFlags, "remove_node") {
		riskDetails = append(riskDetails, "提案会移除画布便笺或画框；业务对象节点不会被删除。")
	}
	if containsExactString(riskFlags, "large_change") {
		riskDetails = append(riskDetails, "本次包含超过 10 项画布操作，请逐项核对变更。")
	}
	if containsExactString(riskFlags, "cost_declared") {
		riskDetails = append(riskDetails, "提案声明了预估费用；确认布局不会启动付费生成。")
	}
	canvasV2SHA256 := canonicalCanvasV2Digest(canvasV2DocumentValue)
	canvasV2Revision := baseCanvasV2Document.Revision
	token := newID("confirm")
	proposal := map[string]any{
		"schema": atelierProposalSchemaVersion, "proposal_id": newID("canvas-proposal"),
		"creative_id": item.ID, "creative_revision": item.Revision, "intent": intent,
		"operations": in.Operations, "preconditions": in.Preconditions,
		"diff_preview": diff, "canvas_sha256": canonicalAtelierCanvasDigest(root, item),
		"canvas_v2_sha256": canvasV2SHA256, "canvas_v2_revision": canvasV2Revision, "canvas_v2_document": canvasV2DocumentValue,
		"cost_estimate": costEstimate, "cost_currency": strings.TrimSpace(in.CostCurrency), "cost_basis": strings.TrimSpace(in.CostBasis),
		"source": atelierProposalSource(in.AgentSource), "risk_flags": riskFlags, "risk_details": riskDetails,
		"agent_risk_notes":      cleanProposalNotes(in.RiskNotes),
		"confirmation_required": true, "confirmation_token": token,
		"status": "pending", "created_by": "agent", "created_at": now(),
	}
	item.AtelierProposals = append(item.AtelierProposals, proposal)
	item.Revision++
	item.Status = "draft"
	item.Approval = map[string]any{"approved_revision": 0}
	if err := writeCreative(root, &item); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	return map[string]any{"state": "pending_confirmation", "proposal": proposal, "next": "等待用户确认后调用 atelier.proposal.apply"}, nil
}

func atelierProposalList(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	item, err := loadCreative(root, in.CreativeID)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	return map[string]any{"state": "ready", "creative_id": item.ID, "revision": item.Revision, "items": projectAtelierProposals(root, item), "pending": countPendingAtelierProposals(item.AtelierProposals)}, nil
}

func atelierProposalApply(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	item, err := loadCreative(root, in.CreativeID)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	if in.ExpectedUpdatedAt != "" && in.ExpectedUpdatedAt != item.UpdatedAt {
		return nil, himindjsonrpc.InvalidParams("creative was changed; refresh before applying canvas proposal")
	}
	index := findAtelierProposal(item.AtelierProposals, in.ProposalID)
	if index < 0 {
		return nil, himindjsonrpc.InvalidParams("canvas proposal not found")
	}
	proposal := item.AtelierProposals[index]
	if asString(proposal["status"]) != "pending" {
		return map[string]any{"state": "blocked", "blockers": []map[string]any{issue("CREATIVE_ATELIER_PROPOSAL_NOT_PENDING", "proposal.status", "当前提案不是待确认状态", "刷新提案列表")}, "retryable": true}, nil
	}
	if in.Confirmed == nil || !*in.Confirmed {
		return map[string]any{"state": "blocked", "blockers": []map[string]any{issue("CREATIVE_ATELIER_CONFIRMATION_REQUIRED", "confirmed", "画布操作提案必须由用户确认", "在创作画布中点击确认执行")}, "retryable": true}, nil
	}
	if strings.TrimSpace(in.ConfirmationToken) == "" || in.ConfirmationToken != asString(proposal["confirmation_token"]) {
		return map[string]any{"state": "blocked", "blockers": []map[string]any{issue("CREATIVE_ATELIER_CONFIRMATION_INVALID", "confirmation_token", "确认令牌无效或已被使用", "重新创建提案")}, "retryable": true}, nil
	}
	if strings.TrimSpace(asString(proposal["canvas_v2_sha256"])) == "" {
		expectedCanvasDigest := asString(proposal["canvas_sha256"])
		if expectedCanvasDigest == "" {
			return map[string]any{"state": "blocked", "blockers": []map[string]any{issue("CREATIVE_ATELIER_PROPOSAL_STALE", "canvas_sha256", "此提案没有创建时的画布版本信息，请重新生成后再确认", "刷新画布并重新生成提案")}, "retryable": true}, nil
		}
		if expectedCanvasDigest != canonicalAtelierCanvasDigest(root, item) {
			return map[string]any{"state": "blocked", "blockers": []map[string]any{issue("CREATIVE_ATELIER_PROPOSAL_STALE", "canvas_sha256", "提案创建后画布已发生变化，请重新审阅最新画布", "刷新画布并重新生成提案")}, "retryable": true}, nil
		}
	}
	if blockers := atelierProposalPreconditionBlockers(item, proposal); len(blockers) > 0 {
		return map[string]any{"state": "blocked", "blockers": blockers, "retryable": true}, nil
	}
	previousDocument, appliedDocument, diff, actionPlan, applyErr := applyAtelierProposalCanvasV2(&item, proposal)
	if applyErr != nil {
		return map[string]any{"state": "blocked", "blockers": []map[string]any{issue("CREATIVE_ATELIER_PROPOSAL_APPLY_FAILED", "operations", applyErr.Error(), "重新创建提案")}, "retryable": true}, nil
	}
	proposal["status"] = "applied"
	proposal["applied_at"] = now()
	proposal["applied_by"] = "user-confirmed"
	proposal["confirmation_token"] = ""
	proposal["applied_diff"] = diff
	proposal["canvas_action_plan"] = actionPlan
	proposal["canvas_action_plan_id"] = asString(actionPlan["plan_id"])
	proposal["applied_revision"] = item.Revision
	proposal["undo_record"] = map[string]any{
		"kind": "canvas_v2_layout", "document": previousDocument,
		"canvas_v2_sha256": canonicalCanvasV2Digest(appliedDocument),
	}
	item.AtelierProposals[index] = proposal
	item.Status = "draft"
	item.Approval = map[string]any{"approved_revision": 0}
	if err := writeCreative(root, &item); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	return map[string]any{"state": "applied", "creative": item, "proposal": proposal, "canvas": item.AtelierCanvas, "document": item.AtelierCanvasV2, "objects": atelierObjects(root, item)}, nil
}

func atelierProposalReject(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	item, err := loadCreative(root, in.CreativeID)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	index := findAtelierProposal(item.AtelierProposals, in.ProposalID)
	if index < 0 {
		return nil, himindjsonrpc.InvalidParams("canvas proposal not found")
	}
	proposal := item.AtelierProposals[index]
	if asString(proposal["status"]) != "pending" {
		return map[string]any{"state": "blocked", "blockers": []map[string]any{issue("CREATIVE_ATELIER_PROPOSAL_NOT_PENDING", "proposal.status", "当前提案不是待确认状态", "刷新提案列表")}, "retryable": true}, nil
	}
	proposal["status"] = "rejected"
	proposal["rejected_at"] = now()
	proposal["confirmation_token"] = ""
	proposal["note"] = strings.TrimSpace(in.Note)
	item.AtelierProposals[index] = proposal
	item.Revision++
	item.Status = "draft"
	if err := writeCreative(root, &item); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	return map[string]any{"state": "rejected", "creative": item, "proposal": proposal}, nil
}

func atelierProposalUndoCapability(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	item, err := loadCreative(root, in.CreativeID)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	index := findAtelierProposal(item.AtelierProposals, in.ProposalID)
	if index < 0 {
		return nil, himindjsonrpc.InvalidParams("atelier proposal not found")
	}
	proposal := item.AtelierProposals[index]
	if asString(proposal["status"]) != "applied" {
		return map[string]any{"state": "blocked", "blockers": []map[string]any{issue("CREATIVE_ATELIER_PROPOSAL_NOT_APPLIED", "proposal.status", "只有已应用的提案可以撤销", "刷新提案列表")}, "retryable": true}, nil
	}
	undoRecord := asMap(proposal["undo_record"])
	if len(undoRecord) == 0 {
		return map[string]any{"state": "blocked", "blockers": []map[string]any{issue("CREATIVE_ATELIER_UNDO_RECORD_MISSING", "undo_record", "该提案来自旧版本，没有撤销记录", "重新生成提案")}, "retryable": true}, nil
	}
	appliedRevision := int(numberFloat(proposal["applied_revision"]))
	if appliedRevision <= 0 {
		return map[string]any{"state": "blocked", "blockers": []map[string]any{issue("CREATIVE_ATELIER_UNDO_REVISION_MISSING", "applied_revision", "该提案缺少应用版本，无法安全撤销", "重新生成提案")}, "retryable": true}, nil
	}
	if item.Revision != appliedRevision {
		return map[string]any{"state": "blocked", "blockers": []map[string]any{issue("CREATIVE_ATELIER_UNDO_STALE", "applied_revision", fmt.Sprintf("提案应用后创作稿已变化：应用时第 %d 版，当前为第 %d 版", appliedRevision, item.Revision), "刷新创作稿；如仍需撤销，请基于当前版本重新创建提案")}, "retryable": true}, nil
	}
	revisionBeforeUndo := item.Revision
	undoDiff := map[string]any{"kind": asString(undoRecord["kind"]), "revision_before_undo": revisionBeforeUndo}
	switch asString(proposal["schema"]) {
	case atelierProposalSchemaVersion:
		if asString(undoRecord["kind"]) == "canvas_v2_layout" {
			document, documentErr := canvasDocumentFromMap(asMap(undoRecord["document"]))
			if documentErr != nil {
				return map[string]any{"state": "blocked", "blockers": []map[string]any{issue("CREATIVE_ATELIER_UNDO_RECORD_INVALID", "undo_record.document", "画布 V2 撤销快照无法解析", "重新生成提案")}, "retryable": true}, nil
			}
			document.Revision = item.Revision + 1
			if document.CreativeRef != nil {
				document.CreativeRef.Revision = document.Revision
			}
			if issues := document.Validate(); issues != nil {
				return map[string]any{"state": "blocked", "blockers": []map[string]any{issue("CREATIVE_ATELIER_UNDO_RECORD_INVALID", "undo_record.document", "画布 V2 撤销快照无效: "+issues.Error(), "重新生成提案")}, "retryable": true}, nil
			}
			stored, storeErr := canvasV2DocumentAsMap(document)
			if storeErr != nil {
				return nil, himindjsonrpc.InternalError(storeErr.Error())
			}
			item.AtelierCanvasV2 = stored
			undoDiff["kind"] = "canvas_v2_layout"
			break
		}
		if asString(undoRecord["kind"]) != "canvas_layout" {
			return map[string]any{"state": "blocked", "blockers": []map[string]any{issue("CREATIVE_ATELIER_UNDO_RECORD_INVALID", "undo_record.kind", "画布提案的撤销记录类型不正确", "重新生成提案")}, "retryable": true}, nil
		}
		canvas, cloneErr := cloneMap(asMap(undoRecord["canvas"]))
		if cloneErr != nil {
			return nil, himindjsonrpc.InternalError("undo canvas clone failed: " + cloneErr.Error())
		}
		item.AtelierCanvas = canvas
		normalizeAtelierCanvas(&item)
		projectAtelierCandidates(root, &item)
		if issues := validateAtelierCanvas(root, item); len(issues) > 0 {
			return map[string]any{"state": "blocked", "blockers": issues, "retryable": true}, nil
		}
	case shotResourceProposalSchema:
		if asString(undoRecord["kind"]) != "shot_resource_link" {
			return map[string]any{"state": "blocked", "blockers": []map[string]any{issue("CREATIVE_ATELIER_UNDO_RECORD_INVALID", "undo_record.kind", "资源提案的撤销记录类型不正确", "重新生成提案")}, "retryable": true}, nil
		}
		if changed, _ := undoRecord["changed"].(bool); !changed {
			return map[string]any{"state": "blocked", "blockers": []map[string]any{issue("CREATIVE_ATELIER_UNDO_NOOP", "undo_record.changed", "该提案确认时未产生变更，无需撤销", "刷新提案列表")}, "retryable": true}, nil
		}
		shotID := strings.TrimSpace(asString(undoRecord["shot_id"]))
		takeID := strings.TrimSpace(asString(undoRecord["take_id"]))
		if shotID == "" || takeID == "" {
			return map[string]any{"state": "blocked", "blockers": []map[string]any{issue("CREATIVE_ATELIER_UNDO_RECORD_INVALID", "undo_record", "资源提案撤销记录缺少镜头或 Take", "重新生成提案")}, "retryable": true}, nil
		}
		storyboard := asMap(item.Storyboard)
		shots := asMapSlice(storyboard["shots"])
		shotIndex := -1
		for i, shot := range shots {
			if strings.TrimSpace(asString(shot["id"])) == shotID {
				shotIndex = i
				break
			}
		}
		if shotIndex < 0 {
			return map[string]any{"state": "blocked", "blockers": []map[string]any{issue("CREATIVE_ATELIER_UNDO_SHOT_MISSING", "undo_record.shot_id", "目标镜头已不存在", "刷新创作稿")}, "retryable": true}, nil
		}
		shot := shots[shotIndex]
		takes := asMapSlice(shot["takes"])
		filtered := make([]map[string]any, 0, len(takes))
		for _, take := range takes {
			if strings.TrimSpace(asString(take["id"])) != takeID {
				filtered = append(filtered, take)
			}
		}
		if len(filtered) == len(takes) {
			return map[string]any{"state": "blocked", "blockers": []map[string]any{issue("CREATIVE_ATELIER_UNDO_TAKE_MISSING", "undo_record.take_id", "提案新增的候选 Take 已不存在", "刷新创作稿")}, "retryable": true}, nil
		}
		shot["takes"] = anyMapSlice(filtered)
		if strings.TrimSpace(asString(shot["selected_take_id"])) == takeID {
			shot["selected_take_id"] = asString(undoRecord["selected_take_id_before"])
		}
		shots[shotIndex] = shot
		storyboard["shots"] = anyMapSlice(shots)
		item.Storyboard = storyboard
		undoDiff["shot_id"] = shotID
		undoDiff["removed_take_id"] = takeID
		undoDiff["restored_selected_take_id"] = asString(shot["selected_take_id"])
	default:
		return map[string]any{"state": "blocked", "blockers": []map[string]any{issue("CREATIVE_ATELIER_UNDO_SCHEMA_UNSUPPORTED", "schema", "当前提案类型不支持撤销", "刷新提案列表")}, "retryable": true}, nil
	}
	proposal["status"] = "undone"
	proposal["undone_at"] = now()
	proposal["undone_by"] = "user"
	proposal["undo_diff"] = undoDiff
	item.Revision++
	item.Status = "draft"
	item.Approval = map[string]any{"approved_revision": 0}
	item.AtelierProposals[index] = proposal
	if err := writeCreative(root, &item); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	result := map[string]any{"state": "undone", "creative": item, "proposal": proposal}
	if asString(proposal["schema"]) == atelierProposalSchemaVersion {
		result["canvas"] = item.AtelierCanvas
		if asString(undoRecord["kind"]) == "canvas_v2_layout" {
			result["document"] = item.AtelierCanvasV2
		}
		result["objects"] = atelierObjects(root, item)
	}
	return result, nil
}

// atelierProposalPreconditionBlockers protects a pending proposal from being
// applied to a creative state that no longer matches the agent's assumptions.
// creative_revision refers to the revision seen when the proposal was created;
// creating the proposal itself adds one revision, so that is the expected
// current revision when no other edit has intervened.
func atelierProposalPreconditionBlockers(item creativePackage, proposal map[string]any) []map[string]any {
	blockers := make([]map[string]any, 0)
	proposalRevision := int(numberFloat(proposal["creative_revision"]))
	for index, raw := range asStringSlice(proposal["preconditions"]) {
		path := fmt.Sprintf("preconditions[%d]", index)
		condition := strings.TrimSpace(raw)
		if condition == "" {
			continue
		}
		key, value, ok := strings.Cut(condition, "=")
		key = strings.TrimSpace(key)
		value = strings.TrimSpace(value)
		if !ok || key == "" || value == "" {
			blockers = append(blockers, issue("CREATIVE_ATELIER_PRECONDITION_INVALID", path, "提案前置条件格式无效: "+condition, "使用 key=value，例如 creative_revision=26"))
			continue
		}
		switch key {
		case "creative_revision":
			expected, err := strconv.Atoi(value)
			if err != nil || expected < 1 {
				blockers = append(blockers, issue("CREATIVE_ATELIER_PRECONDITION_INVALID", path, "creative_revision 必须是正整数: "+value, "修正提案前置条件"))
				continue
			}
			if proposalRevision > 0 && expected == proposalRevision {
				expected++
			}
			if item.Revision != expected {
				blockers = append(blockers, issue("CREATIVE_ATELIER_PRECONDITION_STALE", path, fmt.Sprintf("创作稿已变化：提案要求第 %d 版，当前为第 %d 版", expected, item.Revision), "刷新后重新生成提案"))
			}
		case "canvas_schema", "atelier_canvas_schema":
			canvasSchema := asString(asMap(item.AtelierCanvasV2)["schema"])
			if canvasSchema == "" {
				canvasSchema = asString(item.AtelierCanvas["schema"])
			}
			if canvasSchema != value {
				blockers = append(blockers, issue("CREATIVE_ATELIER_PRECONDITION_CANVAS_SCHEMA", path, "画布 schema 与提案不一致: "+value, "刷新画布后重新生成提案"))
			}
		case "object_exists":
			if !atelierObjectExists(item, value) {
				blockers = append(blockers, issue("CREATIVE_ATELIER_PRECONDITION_OBJECT_MISSING", path, "提案依赖的对象不存在: "+value, "刷新创作稿后重新生成提案"))
			}
		default:
			blockers = append(blockers, issue("CREATIVE_ATELIER_PRECONDITION_UNSUPPORTED", path, "不支持的前置条件: "+key, "使用 creative_revision、canvas_schema 或 object_exists"))
		}
	}
	return blockers
}

func atelierObjectExists(item creativePackage, reference string) bool {
	refType, refID, ok := strings.Cut(strings.TrimSpace(reference), ":")
	refType = strings.TrimSpace(refType)
	refID = strings.TrimSpace(refID)
	if !ok || refType == "" || refID == "" {
		return false
	}
	switch refType {
	case "asset_anchor":
		for _, anchor := range asMapSlice(item.AssetAnchors["items"]) {
			if asString(anchor["id"]) == refID {
				return true
			}
		}
	case "asset":
		for _, asset := range asMapSlice(item.Assets["items"]) {
			if asString(asset["id"]) == refID {
				return true
			}
		}
	case "scene":
		for _, scene := range asMapSlice(item.Scenes["items"]) {
			if asString(scene["id"]) == refID {
				return true
			}
		}
	case "shot":
		for _, shot := range asMapSlice(item.Storyboard["shots"]) {
			if asString(shot["id"]) == refID {
				return true
			}
		}
	case "candidate", "note":
		for _, node := range asMapSlice(item.AtelierCanvas["nodes"]) {
			if asString(node["ref_type"]) == refType && asString(node["ref_id"]) == refID {
				return true
			}
		}
	}
	return false
}

func findAtelierProposal(items []map[string]any, id string) int {
	for index, item := range items {
		if asString(item["proposal_id"]) == id {
			return index
		}
	}
	return -1
}

func atelierCanvasDigest(canvas map[string]any) string {
	raw, err := json.Marshal(canvas)
	if err != nil {
		return ""
	}
	digest := sha256.Sum256(raw)
	return hex.EncodeToString(digest[:])
}

// canonicalAtelierCanvasDigest hashes the same read-only projections that
// atelier.canvas.get exposes to the UI. Candidate nodes are derived from files
// outside creative.json, so hashing the raw canvas creates a false stale state
// as soon as a creative has project candidates. The clone keeps projection
// normalization from mutating the persisted business canvas.
func canonicalAtelierCanvasDigest(root string, item creativePackage) string {
	canonical := item
	canonical.AtelierCanvas = cloneWithoutError(item.AtelierCanvas)
	normalizeAtelierCanvas(&canonical)
	projectAtelierCandidates(root, &canonical)
	return atelierCanvasDigest(canonical.AtelierCanvas)
}

func atelierProposalSource(context map[string]any) map[string]any {
	source := map[string]any{"kind": "agent", "label": "HiMind Agent"}
	for _, key := range []string{"model", "run_id", "workflow_id", "workflow_version", "package_digest"} {
		if value := strings.TrimSpace(asString(context[key])); value != "" {
			source[key] = value
		}
	}
	return source
}

func containsExactString(values []string, value string) bool {
	for _, candidate := range values {
		if candidate == value {
			return true
		}
	}
	return false
}

func cleanProposalNotes(notes []string) []string {
	cleaned := make([]string, 0, len(notes))
	for _, note := range notes {
		value := strings.TrimSpace(note)
		if value == "" {
			continue
		}
		if utf8.RuneCountInString(value) > 240 {
			value = string([]rune(value)[:240])
		}
		cleaned = append(cleaned, value)
		if len(cleaned) == 5 {
			break
		}
	}
	return cleaned
}

func projectAtelierProposals(root string, item creativePackage) []map[string]any {
	items := make([]map[string]any, 0, len(item.AtelierProposals))
	currentDigest := canonicalAtelierCanvasDigest(root, item)
	for _, proposal := range item.AtelierProposals {
		projected, err := cloneMap(proposal)
		if err != nil {
			continue
		}
		projected["review_state"] = "current"
		if asString(projected["schema"]) != "himind.video.agent-shot-resource-proposal.v1" && asString(projected["status"]) == "pending" {
			if expected := asString(projected["canvas_sha256"]); expected == "" {
				projected["review_state"] = "stale"
				projected["review_message"] = "此旧提案缺少画布版本信息，请重新生成"
			} else if expected != currentDigest {
				projected["review_state"] = "stale"
				projected["review_message"] = "画布已变化，请重新生成提案"
			} else if blockers := atelierProposalPreconditionBlockers(item, projected); len(blockers) > 0 {
				projected["review_state"] = "stale"
				projected["review_message"] = asString(blockers[0]["message"])
			}
		}
		items = append(items, projected)
	}
	return items
}

func applyAtelierCanvasOperations(item creativePackage, operations []map[string]any) (map[string]any, map[string]any, error) {
	canvas, cloneErr := cloneMap(item.AtelierCanvas)
	if cloneErr != nil {
		return nil, nil, cloneErr
	}
	normalizeAtelierCanvas(&creativePackage{AtelierCanvas: canvas, AssetAnchors: item.AssetAnchors, Scenes: item.Scenes, Storyboard: item.Storyboard})
	counts := map[string]int{}
	changedNodes := make([]string, 0)
	changedEdges := make([]string, 0)
	changeSummaries := make([]string, 0, len(operations))
	viewportChanged := false
	for index, operation := range operations {
		action := strings.TrimSpace(asString(operation["action"]))
		counts[action]++
		switch action {
		case "add_node":
			node := asMap(operation["node"])
			if asString(node["id"]) == "" || asString(node["ref_type"]) == "" || asString(node["ref_id"]) == "" {
				return nil, nil, fmt.Errorf("operation %d add_node 缺少节点字段", index+1)
			}
			canvas["nodes"] = append(asMapSlice(canvas["nodes"]), node)
			changedNodes = append(changedNodes, asString(node["id"]))
			changeSummaries = append(changeSummaries, "新增"+atelierCanvasNodeSummary(node))
		case "update_node":
			nodeID := asString(operation["node_id"])
			node := findCanvasNodeByID(asMapSlice(canvas["nodes"]), nodeID)
			if node == nil {
				return nil, nil, fmt.Errorf("operation %d 找不到节点 %s", index+1, nodeID)
			}
			updatedFields := make([]string, 0, 7)
			fieldLabels := map[string]string{"x": "水平位置", "y": "垂直位置", "width": "宽度", "height": "高度", "collapsed": "折叠状态", "pinned": "固定状态", "metadata": "备注内容"}
			for _, key := range []string{"x", "y", "width", "height", "collapsed", "pinned", "metadata"} {
				if value, ok := operation[key]; ok {
					before := node[key]
					node[key] = value
					after := value
					if key == "metadata" {
						before = atelierCanvasMetadataSummary(before)
						after = atelierCanvasMetadataSummary(after)
					}
					updatedFields = append(updatedFields, fmt.Sprintf("%s %s→%s", fieldLabels[key], atelierProposalValue(before), atelierProposalValue(after)))
				}
			}
			if len(updatedFields) == 0 {
				return nil, nil, fmt.Errorf("operation %d update_node 至少需要一个要修改的字段", index+1)
			}
			changedNodes = append(changedNodes, nodeID)
			changeSummaries = append(changeSummaries, "调整"+atelierCanvasNodeLabel(node)+"："+strings.Join(updatedFields, "；"))
		case "remove_node":
			nodeID := asString(operation["node_id"])
			nodes := asMapSlice(canvas["nodes"])
			node := findCanvasNodeByID(nodes, nodeID)
			if node == nil {
				return nil, nil, fmt.Errorf("operation %d 找不到节点 %s", index+1, nodeID)
			}
			if refType := asString(node["ref_type"]); refType != "note" && refType != "frame" {
				return nil, nil, fmt.Errorf("只能由提案删除画布备注或画框节点，业务对象节点必须保留")
			}
			filtered := make([]map[string]any, 0, len(nodes)-1)
			for _, current := range nodes {
				if asString(current["id"]) != nodeID {
					filtered = append(filtered, current)
				}
			}
			canvas["nodes"] = filtered
			changedNodes = append(changedNodes, nodeID)
			changeSummaries = append(changeSummaries, "移除"+atelierCanvasNodeSummary(node))
		case "add_edge":
			edge := asMap(operation["edge"])
			if asString(edge["id"]) == "" || asString(edge["source_node_id"]) == "" || asString(edge["target_node_id"]) == "" {
				return nil, nil, fmt.Errorf("operation %d add_edge 缺少连线字段", index+1)
			}
			canvas["edges"] = append(asMapSlice(canvas["edges"]), edge)
			changedEdges = append(changedEdges, asString(edge["id"]))
			changeSummaries = append(changeSummaries, fmt.Sprintf("新增画布连线：%s → %s（%s）", asString(edge["source_node_id"]), asString(edge["target_node_id"]), asString(edge["relation"])))
		case "remove_edge":
			edgeID := asString(operation["edge_id"])
			edges := asMapSlice(canvas["edges"])
			found := false
			removedEdge := map[string]any{}
			filtered := make([]map[string]any, 0, len(edges))
			for _, edge := range edges {
				if asString(edge["id"]) == edgeID {
					found = true
					removedEdge = edge
					continue
				}
				filtered = append(filtered, edge)
			}
			if !found {
				return nil, nil, fmt.Errorf("operation %d 找不到连线 %s", index+1, edgeID)
			}
			canvas["edges"] = filtered
			changedEdges = append(changedEdges, edgeID)
			changeSummaries = append(changeSummaries, fmt.Sprintf("移除画布连线：%s → %s（%s）", asString(removedEdge["source_node_id"]), asString(removedEdge["target_node_id"]), asString(removedEdge["relation"])))
		case "set_viewport":
			viewport := asMap(operation["viewport"])
			if len(viewport) == 0 {
				return nil, nil, fmt.Errorf("operation %d set_viewport 缺少视口", index+1)
			}
			previousViewport := asMap(canvas["viewport"])
			canvas["viewport"] = viewport
			viewportChanged = true
			changeSummaries = append(changeSummaries, fmt.Sprintf("调整画布视图：位置 (%s, %s)→(%s, %s)，缩放 %s→%s", atelierProposalValue(previousViewport["x"]), atelierProposalValue(previousViewport["y"]), atelierProposalValue(viewport["x"]), atelierProposalValue(viewport["y"]), atelierProposalValue(previousViewport["zoom"]), atelierProposalValue(viewport["zoom"])))
		default:
			return nil, nil, fmt.Errorf("operation %d 不支持的动作: %s", index+1, action)
		}
	}
	diff := map[string]any{"action_counts": counts, "changed_node_ids": changedNodes, "changed_edge_ids": changedEdges, "change_summaries": changeSummaries, "viewport_changed": viewportChanged}
	return canvas, diff, nil
}

func atelierCanvasNodeLabel(node map[string]any) string {
	refType := asString(node["ref_type"])
	metadata := asMap(node["metadata"])
	label := strings.TrimSpace(asString(metadata["title"]))
	if label == "" {
		label = strings.TrimSpace(asString(node["ref_id"]))
	}
	if label == "" {
		label = strings.TrimSpace(asString(node["id"]))
	}
	kind := map[string]string{"note": "画布备注", "frame": "画框", "shot": "镜头节点", "scene": "场景节点", "script_beat": "故事段落节点", "asset_anchor": "素材锚点"}[refType]
	if kind == "" {
		kind = "画布节点"
	}
	if utf8.RuneCountInString(label) > 80 {
		label = string([]rune(label)[:80]) + "…"
	}
	return kind + "「" + label + "」"
}

func atelierCanvasNodeSummary(node map[string]any) string {
	summary := atelierCanvasNodeLabel(node)
	metadata := asMap(node["metadata"])
	text := strings.TrimSpace(asString(metadata["text"]))
	if text != "" {
		if utf8.RuneCountInString(text) > 120 {
			text = string([]rune(text)[:120]) + "…"
		}
		summary += "：“" + text + "”"
	}
	return summary
}

func atelierCanvasMetadataSummary(value any) string {
	metadata := asMap(value)
	title := strings.TrimSpace(asString(metadata["title"]))
	text := strings.TrimSpace(asString(metadata["text"]))
	if text != "" {
		if utf8.RuneCountInString(text) > 120 {
			text = string([]rune(text)[:120]) + "…"
		}
		return title + "：“" + text + "”"
	}
	return title
}

func atelierProposalValue(value any) string {
	if value == nil {
		return "—"
	}
	return fmt.Sprint(value)
}

func findCanvasNodeByID(nodes []map[string]any, id string) map[string]any {
	for _, node := range nodes {
		if asString(node["id"]) == id {
			return node
		}
	}
	return nil
}
