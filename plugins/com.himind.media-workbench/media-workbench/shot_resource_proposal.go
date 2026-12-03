package main

import (
	"fmt"
	"strings"

	"himind-plugin/media-workbench/internal/himindjsonrpc"
)

const shotResourceProposalSchema = "himind.video.agent-shot-resource-proposal.v1"
const shotResourceProposalIntent = "link_reusable_asset"

func shotResourceProposalCreate(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	item, err := loadCreative(root, in.CreativeID)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	if in.ConfirmedBy != "" {
		return nil, himindjsonrpc.InvalidParams("confirmed_by is reserved for the user; agents cannot self-confirm")
	}
	assetID, version, projectID, resourceID, shotID := strings.TrimSpace(in.AssetID), strings.TrimSpace(in.Version), strings.TrimSpace(in.ProjectID), strings.TrimSpace(in.ResourceID), strings.TrimSpace(in.ShotID)
	if assetID == "" || version == "" || projectID == "" || resourceID == "" || shotID == "" {
		return nil, himindjsonrpc.InvalidParams("asset_id, version, project_id, resource_id and shot_id are required")
	}
	if _, err := loadCreative(root, in.CreativeID); err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	resolved, rpcErr := reusableAssetResolve(requestInput{WorkspaceRoot: root, ProjectID: projectID, AssetID: assetID, Version: version})
	if rpcErr != nil {
		return nil, rpcErr
	}
	payload, ok := resolved.(map[string]any)
	if !ok || payload["state"] != "resolved" {
		return map[string]any{"state": "blocked", "blockers": []map[string]any{issue("SHOT_RESOURCE_PROPOSAL_ASSET_UNAVAILABLE", "asset.resolve", "可复用资产不可解析", "刷新资产与项目状态后重试")}}, nil
	}
	binding, ok := payload["payload"].(*reusableAssetPayloadBinding)
	if !ok || binding == nil || payload["payload_state"] != "package_available" {
		return map[string]any{"state": "blocked", "blockers": []map[string]any{issue("SHOT_RESOURCE_PROPOSAL_PAYLOAD_UNAVAILABLE", "payload", "资产没有可验证的文件载荷", "先绑定并复核 .hmpack 后重试")}}, nil
	}
	record, _, problem := readAndValidateReusableAssetUseRecord(root, projectID, assetID, version)
	if problem != nil {
		return map[string]any{"state": "blocked", "blockers": []map[string]any{issue("SHOT_RESOURCE_PROPOSAL_USE_RECORD_INVALID", "use_record", problem.Error(), "重新物化资产后重试")}}, nil
	}

	proposal := map[string]any{
		"schema": shotResourceProposalSchema, "proposal_id": newID("shot-resource-proposal"),
		"creative_id": item.ID, "creative_revision": item.Revision, "shot_id": shotID,
		"project_id": projectID, "asset_id": assetID, "asset_version": version,
		"resource_id": resourceID, "use_record_sha256": record.SHA256,
		"intent": shotResourceProposalIntent, "preconditions": []string{
			fmt.Sprintf("use_record_sha256=%s", record.SHA256),
			"package_available=true",
		},
		"risk_flags": []string{"resource_link"},
		"risk_details": []string{
			"确认后会把已验证资源作为候选 Take 加入目标镜头；若资源已存在则不重复添加。应用前会重新校验资源包、使用记录与文件摘要。",
			"当前选中的 Take 保持不变，也不会改写素材引用。",
		},
		"source":                atelierProposalSource(in.SourceContext),
		"confirmation_required": true, "confirmation_token": newID("confirm"),
		"created_by": "agent", "created_at": now(), "status": "pending",
	}
	item.AtelierProposals = append(item.AtelierProposals, proposal)
	if err := writeCreative(root, &item); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	return map[string]any{"state": "pending_confirmation", "proposal": proposal, "next": "等待用户确认后调用 atelier.proposal.apply"}, nil
}

func shotResourceProposalApply(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	item, err := loadCreative(root, in.CreativeID)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	proposalID, tokenAction := strings.TrimSpace(in.ProposalID), strings.TrimSpace(in.Intent)
	if tokenAction == "" {
		tokenAction = "apply"
	}
	index := -1
	for i, candidate := range item.AtelierProposals {
		if strings.EqualFold(asString(candidate["schema"]), shotResourceProposalSchema) && strings.EqualFold(asString(candidate["proposal_id"]), proposalID) {
			index = i
			break
		}
	}
	if index < 0 {
		return nil, himindjsonrpc.InvalidParams("shot resource proposal not found")
	}
	proposal := item.AtelierProposals[index]
	if asString(proposal["status"]) != "pending" {
		return map[string]any{"state": "blocked", "blockers": []map[string]any{issue("SHOT_RESOURCE_PROPOSAL_NOT_PENDING", "status", "提案不是待确认状态", "刷新提案列表")}}, nil
	}
	confirmationToken := strings.TrimSpace(in.ConfirmationToken)
	if confirmationToken == "" || confirmationToken != asString(proposal["confirmation_token"]) {
		return map[string]any{"state": "blocked", "blockers": []map[string]any{issue("SHOT_RESOURCE_PROPOSAL_CONFIRMATION_INVALID", "confirmation_token", "确认令牌无效", "重新创建提案")}}, nil
	}
	requirements := map[string]string{
		"shot_id": in.ShotID, "project_id": in.ProjectID,
		"asset_id": in.AssetID, "resource_id": in.ResourceID, "version": in.Version,
	}
	for key, value := range requirements {
		expected := asString(proposal[key])
		if expected != "" && value != expected {
			return nil, himindjsonrpc.InvalidParams(fmt.Sprintf("%s must match the proposal: expected %s got %s", key, expected, value))
		}
	}
	assetID, version, projectID, resourceID, shotID := strings.TrimSpace(in.AssetID), strings.TrimSpace(in.Version), strings.TrimSpace(in.ProjectID), strings.TrimSpace(in.ResourceID), strings.TrimSpace(in.ShotID)
	useRecord, _, problem := readAndValidateReusableAssetUseRecord(root, projectID, assetID, version)
	if problem != nil {
		return map[string]any{"state": "blocked", "blockers": []map[string]any{issue("SHOT_RESOURCE_PROPOSAL_USE_RECORD_CHANGED", "use_record", problem.Error(), "重新物化资产并创建新提案")}}, nil
	}
	if recordDigest := asString(proposal["use_record_sha256"]); recordDigest != "" && recordDigest != useRecord.SHA256 {
		return map[string]any{"state": "blocked", "blockers": []map[string]any{issue("SHOT_RESOURCE_PROPOSAL_USE_RECORD_STALE", "use_record", "proposal 创建后 use.json 已变化", "重新创建提案")}}, nil
	}
	selectedTakeIDBefore := ""
	for _, shot := range asMapSlice(asMap(item.Storyboard)["shots"]) {
		if strings.TrimSpace(asString(shot["id"])) == shotID {
			selectedTakeIDBefore = strings.TrimSpace(asString(shot["selected_take_id"]))
			break
		}
	}
	// Temporarily mark proposal as in-flight, then let the resource link write
	// the creative. After the resource link succeeds, reload the creative so we
	// can update the persisted proposal alongside the latest take.
	item.AtelierProposals[index] = proposal
	resultValue, writeErr := shotResourceLinkProposalCapability(requestInput{
		WorkspaceRoot: root, CreativeID: item.ID, ShotID: shotID,
		ProjectID: projectID, AssetID: assetID, Version: version, ResourceID: resourceID,
		ResourceAction: firstNonEmpty(strings.TrimSpace(in.ResourceAction), "attach"), ConfirmedBy: "user",
	})
	if writeErr != nil {
		proposal["status"] = "failed"
		item.AtelierProposals[index] = proposal
		_ = writeCreative(root, &item)
		return nil, writeErr
	}
	latest, loadErr := loadCreative(root, item.ID)
	if loadErr != nil {
		return nil, himindjsonrpc.InternalError("proposal apply reloaded creative failed: " + loadErr.Error())
	}
	findIndex := -1
	for i, candidate := range latest.AtelierProposals {
		if strings.EqualFold(asString(candidate["schema"]), shotResourceProposalSchema) && strings.EqualFold(asString(candidate["proposal_id"]), proposalID) {
			findIndex = i
			break
		}
	}
	if findIndex < 0 {
		return nil, himindjsonrpc.InternalError("proposal no longer exists to update status")
	}
	resultRecord := asMap(resultValue)
	changed, _ := resultRecord["changed"].(bool)
	proposal["status"] = "applied"
	proposal["applied_at"] = now()
	proposal["applied_by"] = "user"
	proposal["confirmation_token"] = ""
	proposal["applied_revision"] = latest.Revision
	proposal["undo_record"] = map[string]any{
		"kind": "shot_resource_link", "shot_id": shotID, "take_id": asString(resultRecord["take_id"]),
		"changed": changed, "selected_take_id_before": selectedTakeIDBefore,
	}
	latest.AtelierProposals[findIndex] = proposal
	item.AtelierProposals = latest.AtelierProposals
	item.Revision = latest.Revision
	item.UpdatedAt = latest.UpdatedAt
	item.Storyboard = latest.Storyboard
	item.Links = latest.Links
	item.Approval = latest.Approval
	item.Status = latest.Status
	if err := writeCreative(root, &item); err != nil {
		return nil, himindjsonrpc.InternalError("proposal status persistence failed: " + err.Error())
	}
	return map[string]any{"state": "applied", "proposal": proposal, "result": resultValue, "next": "请手动选择是否采用该 Take"}, nil
}
