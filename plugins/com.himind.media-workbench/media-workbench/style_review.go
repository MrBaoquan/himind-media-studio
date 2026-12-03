package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"himind-plugin/media-workbench/internal/himindjsonrpc"
)

const (
	styleManualReviewSchema = "himind.style-manual-review.v1"
	styleReviewFilename     = "manual-review.json"
	styleReviewLockTimeout  = 20 * time.Second
)

var validStyleReviewActions = map[string]bool{
	"pending":  true,
	"approved": true,
	"returned": true,
}

type styleManualReviewDocument struct {
	Schema                   string `json:"schema"`
	AuditID                  string `json:"audit_id"`
	AuditSHA256              string `json:"audit_sha256"`
	TargetVideoPath          string `json:"target_video_path"`
	TargetVideoSHA256        string `json:"target_video_sha256"`
	ReferenceProfileID       string `json:"reference_profile_id"`
	AutomaticDecision        string `json:"automatic_decision"`
	Action                   string `json:"action"`
	Reviewer                 string `json:"reviewer"`
	ReviewedAt               string `json:"reviewed_at"`
	Note                     string `json:"note"`
	WatchedFullSample        bool   `json:"watched_full_sample"`
	OriginalityRiskConfirmed bool   `json:"originality_risk_confirmed"`
	RightsBoundaryConfirmed  bool   `json:"rights_boundary_confirmed"`
	CreatedAt                string `json:"created_at"`
	UpdatedAt                string `json:"updated_at"`
}

func styleReviewPath(root, auditID string) (string, error) {
	return atelierStyleArtifactPath(root, "style-audits", auditID, styleReviewFilename)
}

func loadStyleReview(root, auditID, auditSHA, targetSHA string) map[string]any {
	path, err := styleReviewPath(root, auditID)
	if err != nil {
		return map[string]any{"schema": styleManualReviewSchema, "audit_id": auditID, "state": "invalid", "state_label": "审片记录地址无效", "action": "pending"}
	}
	var doc styleManualReviewDocument
	if err := readJSON(path, &doc); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return map[string]any{
				"schema": styleManualReviewSchema, "audit_id": auditID,
				"state": "missing", "state_label": "等待人工审片", "action": "pending",
				"automatic_decision_label": "自动检查仅作参考",
			}
		}
		return map[string]any{"schema": styleManualReviewSchema, "audit_id": auditID, "state": "invalid", "state_label": "审片记录无法读取", "action": "pending"}
	}
	base := styleReviewProjection(doc)
	base["record_sha256"] = styleReviewFileSHA(path)
	base["artifact_path"] = workspaceRelativePath(root, path)
	if doc.Schema != styleManualReviewSchema || doc.AuditID != auditID || !validAtelierSHA256(doc.AuditSHA256) || !validAtelierSHA256(doc.TargetVideoSHA256) {
		base["state"], base["state_label"] = "invalid", "审片记录不完整，请重新保存"
		return base
	}
	base["state"], base["state_label"] = "current", styleReviewActionLabel(doc.Action)
	if !strings.EqualFold(doc.AuditSHA256, auditSHA) {
		base["state"], base["state_label"] = "stale", "审计报告已变化，请重新审片"
		return base
	}
	if !strings.EqualFold(doc.TargetVideoSHA256, targetSHA) {
		base["state"], base["state_label"] = "stale", "样片已变化，请重新审片"
		return base
	}
	if doc.Action == "approved" && (!doc.WatchedFullSample || !doc.OriginalityRiskConfirmed || !doc.RightsBoundaryConfirmed) {
		base["state"], base["state_label"] = "invalid", "通过结论缺少完整确认"
	}
	return base
}

func styleReviewProjection(doc styleManualReviewDocument) map[string]any {
	return map[string]any{
		"schema": styleManualReviewSchema, "audit_id": doc.AuditID,
		"audit_sha256": doc.AuditSHA256, "target_video_path": doc.TargetVideoPath,
		"target_video_sha256": doc.TargetVideoSHA256, "reference_profile_id": doc.ReferenceProfileID,
		"automatic_decision": doc.AutomaticDecision,
		"action":             doc.Action, "action_label": styleReviewActionLabel(doc.Action),
		"reviewer": doc.Reviewer, "reviewed_at": doc.ReviewedAt, "note": doc.Note,
		"watched_full_sample":        doc.WatchedFullSample,
		"originality_risk_confirmed": doc.OriginalityRiskConfirmed,
		"rights_boundary_confirmed":  doc.RightsBoundaryConfirmed,
		"created_at":                 doc.CreatedAt, "updated_at": doc.UpdatedAt,
	}
}

func styleReviewActionLabel(action string) string {
	switch action {
	case "approved":
		return "人工已通过"
	case "returned":
		return "已退回修改"
	case "pending":
		return "待复核"
	default:
		return "审片记录未完成"
	}
}

func styleReviewFileSHA(path string) string {
	hash, err := atelierFileSHA256(path)
	if err != nil {
		return ""
	}
	return hash
}

func styleReviewContext(root, auditID string) (map[string]any, map[string]any, string, string, *himindjsonrpc.Error) {
	if !validAtelierStyleArtifactID(strings.TrimSpace(auditID)) {
		return nil, nil, "", "", himindjsonrpc.InvalidParams("style_audit_id must be a valid audit ID")
	}
	auditID = strings.TrimSpace(auditID)
	audit, auditState := loadAtelierStyleArtifact(root, "style-audits", auditID, "style-audit.json", atelierStyleAuditSchema, validAtelierStyleAudit)
	if auditState != "ready" {
		return nil, nil, "", "", himindjsonrpc.InvalidParams("style audit is " + auditState)
	}
	auditPath, err := atelierStyleArtifactPath(root, "style-audits", auditID, "style-audit.json")
	if err != nil {
		return nil, nil, "", "", himindjsonrpc.InvalidParams(err.Error())
	}
	auditSHA, err := atelierFileSHA256(auditPath)
	if err != nil {
		return nil, nil, "", "", himindjsonrpc.InternalError(err.Error())
	}
	targetPath := strings.TrimSpace(asString(audit["target_video_path"]))
	resolvedTarget, err := workspaceFile(root, targetPath)
	if err != nil {
		return nil, nil, "", "", himindjsonrpc.InvalidParams("style audit target video is outside the workspace or missing")
	}
	targetSHA, err := atelierFileSHA256(resolvedTarget)
	if err != nil {
		return nil, nil, "", "", himindjsonrpc.InvalidParams("style audit target video is unavailable")
	}
	return audit, map[string]any{"path": resolvedTarget}, auditSHA, targetSHA, nil
}

func styleReviewGet(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	audit, target, auditSHA, targetSHA, rpcErr := styleReviewContext(root, in.StyleAuditID)
	if rpcErr != nil {
		return nil, rpcErr
	}
	review := loadStyleReview(root, strings.TrimSpace(in.StyleAuditID), auditSHA, targetSHA)
	return map[string]any{
		"state": "ready", "audit_id": strings.TrimSpace(in.StyleAuditID),
		"audit_sha256": auditSHA, "target_video_path": asString(audit["target_video_path"]),
		"target_video_sha256": targetSHA, "target_video_absolute_path": asString(target["path"]),
		"automatic_decision": asString(audit["decision"]), "review": review,
		"manual_approval_required": true,
	}, nil
}

func styleReviewRecord(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	action := strings.TrimSpace(in.ReviewAction)
	if !validStyleReviewActions[action] {
		return nil, himindjsonrpc.InvalidParams("review_action must be pending, approved, or returned")
	}
	reviewer := strings.TrimSpace(in.Reviewer)
	if reviewer == "" || len([]rune(reviewer)) > 80 {
		return nil, himindjsonrpc.InvalidParams("reviewer is required and must not exceed 80 characters")
	}
	note := strings.TrimSpace(in.Note)
	if action == "returned" && note == "" {
		return nil, himindjsonrpc.InvalidParams("note is required when returning a sample")
	}
	if len([]rune(note)) > 2000 {
		return nil, himindjsonrpc.InvalidParams("note must not exceed 2000 characters")
	}
	expectedAuditSHA := strings.ToLower(strings.TrimSpace(in.ExpectedAuditSHA256))
	expectedTargetSHA := strings.ToLower(strings.TrimSpace(in.ExpectedTargetVideoSHA256))
	if !validAtelierSHA256(expectedAuditSHA) || !validAtelierSHA256(expectedTargetSHA) {
		return nil, himindjsonrpc.InvalidParams("expected audit and target video SHA-256 values are required")
	}
	if action == "approved" && (!in.WatchedFullSample || !in.OriginalityRiskConfirmed || !in.RightsBoundaryConfirmed) {
		return nil, himindjsonrpc.InvalidParams("approval requires full-sample viewing, originality-risk, and rights-boundary confirmations")
	}
	audit, _, auditSHA, targetSHA, rpcErr := styleReviewContext(root, in.StyleAuditID)
	if rpcErr != nil {
		return nil, rpcErr
	}
	if expectedAuditSHA != strings.ToLower(auditSHA) {
		return map[string]any{"state": "conflict", "code": "STYLE_REVIEW_AUDIT_CHANGED", "message": "审计报告已变化，请刷新后重新审片", "audit_sha256": auditSHA}, nil
	}
	if expectedTargetSHA != strings.ToLower(targetSHA) {
		return map[string]any{"state": "conflict", "code": "STYLE_REVIEW_TARGET_CHANGED", "message": "样片已变化，请刷新后重新审片", "target_video_sha256": targetSHA}, nil
	}
	path, err := styleReviewPath(root, strings.TrimSpace(in.StyleAuditID))
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	unlock, err := acquireFilePathLock(path+".lock", styleReviewLockTimeout)
	if err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	defer unlock()
	nowValue := now()
	createdAt := nowValue
	var previous styleManualReviewDocument
	if readErr := readJSON(path, &previous); readErr == nil && previous.CreatedAt != "" {
		createdAt = previous.CreatedAt
	}
	doc := styleManualReviewDocument{
		Schema: styleManualReviewSchema, AuditID: strings.TrimSpace(in.StyleAuditID),
		AuditSHA256: auditSHA, TargetVideoPath: asString(audit["target_video_path"]), TargetVideoSHA256: targetSHA,
		ReferenceProfileID: asString(audit["reference_profile_id"]), AutomaticDecision: asString(audit["decision"]),
		Action: action, Reviewer: reviewer, ReviewedAt: nowValue, Note: note,
		WatchedFullSample: in.WatchedFullSample, OriginalityRiskConfirmed: in.OriginalityRiskConfirmed,
		RightsBoundaryConfirmed: in.RightsBoundaryConfirmed, CreatedAt: createdAt, UpdatedAt: nowValue,
	}
	if err := writeStyleReviewAtomic(path, doc); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	review := loadStyleReview(root, doc.AuditID, auditSHA, targetSHA)
	return map[string]any{"state": "saved", "audit_id": doc.AuditID, "review": review, "manual_approval_required": true}, nil
}

func writeStyleReviewAtomic(path string, doc styleManualReviewDocument) error {
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	temp, err := os.CreateTemp(filepath.Dir(path), ".style-review-*.tmp")
	if err != nil {
		return err
	}
	tempPath := temp.Name()
	defer os.Remove(tempPath)
	if err := temp.Chmod(0644); err != nil {
		temp.Close()
		return err
	}
	if _, err := temp.Write(data); err != nil {
		temp.Close()
		return err
	}
	if err := temp.Sync(); err != nil {
		temp.Close()
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tempPath, path); err != nil {
		return fmt.Errorf("replace manual review: %w", err)
	}
	return nil
}
