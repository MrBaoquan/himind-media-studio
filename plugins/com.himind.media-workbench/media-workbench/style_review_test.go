package main

import (
	"os"
	"path/filepath"
	"testing"
)

type styleReviewFixture struct {
	root       string
	auditID    string
	auditSHA   string
	targetPath string
	targetSHA  string
}

func seedStyleReviewFixture(t *testing.T) styleReviewFixture {
	t.Helper()
	root := t.TempDir()
	profileID := "style-review-profile"
	auditID := "audit-style-review"
	targetPath := "samples/style-review.mp4"
	targetAbs := filepath.Join(root, filepath.FromSlash(targetPath))
	if err := os.MkdirAll(filepath.Dir(targetAbs), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(targetAbs, []byte("style-review-target-v1"), 0644); err != nil {
		t.Fatal(err)
	}
	audit := map[string]any{
		"schema": atelierStyleAuditSchema, "id": auditID, "created_at": now(),
		"reference_profile_id": profileID, "target_profile_id": "target-style-review",
		"target_video_path":  targetPath,
		"style_fidelity":     map[string]any{"score": 0.91, "dimensions": []any{}},
		"content_similarity": map[string]any{"score": 0.31},
		"identity_risk":      map[string]any{"score": 0.22, "flags": []any{}, "blocked": false},
		"decision":           "approved", "blockers": []any{}, "warnings": []any{}, "manual_review_required": true,
	}
	writeStyleArtifactFixture(t, root, "style-audits", auditID, "style-audit.json", audit)
	auditPath, err := atelierStyleArtifactPath(root, "style-audits", auditID, "style-audit.json")
	if err != nil {
		t.Fatal(err)
	}
	auditSHA, err := atelierFileSHA256(auditPath)
	if err != nil {
		t.Fatal(err)
	}
	targetSHA, err := atelierFileSHA256(targetAbs)
	if err != nil {
		t.Fatal(err)
	}
	return styleReviewFixture{root: root, auditID: auditID, auditSHA: auditSHA, targetPath: targetPath, targetSHA: targetSHA}
}

func TestStyleReviewApprovalPersistsIndependentlyFromAutomaticAudit(t *testing.T) {
	fixture := seedStyleReviewFixture(t)
	result, rpcErr := styleReviewRecord(requestInput{
		WorkspaceRoot: fixture.root, StyleAuditID: fixture.auditID,
		ExpectedAuditSHA256: fixture.auditSHA, ExpectedTargetVideoSHA256: fixture.targetSHA,
		ReviewAction: "approved", Reviewer: "本地审片人", Note: "完整播放，节奏和品牌风险可接受。",
		WatchedFullSample: true, OriginalityRiskConfirmed: true, RightsBoundaryConfirmed: true,
	})
	if rpcErr != nil {
		t.Fatalf("unexpected manual review error: %v", rpcErr)
	}
	payload := result.(map[string]any)
	review := asMap(payload["review"])
	if payload["state"] != "saved" || review["state"] != "current" || review["action"] != "approved" || review["action_label"] != "人工已通过" {
		t.Fatalf("unexpected approval projection: %#v", payload)
	}
	path, err := styleReviewPath(fixture.root, fixture.auditID)
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := readJSON(path, &doc); err != nil {
		t.Fatal(err)
	}
	if doc["schema"] != styleManualReviewSchema || doc["audit_sha256"] != fixture.auditSHA || doc["target_video_sha256"] != fixture.targetSHA {
		t.Fatalf("manual review must bind audit and target hashes: %#v", doc)
	}
	audit, state := loadAtelierStyleArtifact(fixture.root, "style-audits", fixture.auditID, "style-audit.json", atelierStyleAuditSchema, validAtelierStyleAudit)
	if state != "ready" || audit["decision"] != "approved" || audit["manual_review_required"] != true {
		t.Fatalf("manual review must not rewrite automatic audit: %#v", audit)
	}
}

func TestStyleReviewRejectsIncompleteApprovalAndReturnWithoutReason(t *testing.T) {
	fixture := seedStyleReviewFixture(t)
	_, rpcErr := styleReviewRecord(requestInput{
		WorkspaceRoot: fixture.root, StyleAuditID: fixture.auditID,
		ExpectedAuditSHA256: fixture.auditSHA, ExpectedTargetVideoSHA256: fixture.targetSHA,
		ReviewAction: "approved", Reviewer: "本地审片人", WatchedFullSample: true,
	})
	if rpcErr == nil {
		t.Fatal("manual approval must require all explicit confirmations")
	}
	_, rpcErr = styleReviewRecord(requestInput{
		WorkspaceRoot: fixture.root, StyleAuditID: fixture.auditID,
		ExpectedAuditSHA256: fixture.auditSHA, ExpectedTargetVideoSHA256: fixture.targetSHA,
		ReviewAction: "returned", Reviewer: "本地审片人",
	})
	if rpcErr == nil {
		t.Fatal("returned review must explain what needs changes")
	}
}

func TestStyleReviewDetectsChangedAuditAndTargetVideo(t *testing.T) {
	fixture := seedStyleReviewFixture(t)
	_, rpcErr := styleReviewRecord(requestInput{
		WorkspaceRoot: fixture.root, StyleAuditID: fixture.auditID,
		ExpectedAuditSHA256: fixture.auditSHA, ExpectedTargetVideoSHA256: fixture.targetSHA,
		ReviewAction: "pending", Reviewer: "本地审片人",
	})
	if rpcErr != nil {
		t.Fatalf("unexpected pending review error: %v", rpcErr)
	}
	targetAbs := filepath.Join(fixture.root, filepath.FromSlash(fixture.targetPath))
	if err := os.WriteFile(targetAbs, []byte("style-review-target-v2"), 0644); err != nil {
		t.Fatal(err)
	}
	got, rpcErr := styleReviewGet(requestInput{WorkspaceRoot: fixture.root, StyleAuditID: fixture.auditID})
	if rpcErr != nil {
		t.Fatalf("unexpected review read error: %v", rpcErr)
	}
	review := asMap(got.(map[string]any)["review"])
	if review["state"] != "stale" || review["state_label"] != "样片已变化，请重新审片" {
		t.Fatalf("changed target must stale the manual review: %#v", review)
	}
}

func TestStyleReviewRecordConflictsBeforeWritingWhenInputsAreStale(t *testing.T) {
	fixture := seedStyleReviewFixture(t)
	result, rpcErr := styleReviewRecord(requestInput{
		WorkspaceRoot: fixture.root, StyleAuditID: fixture.auditID,
		ExpectedAuditSHA256: stringsRepeatForStyleReview("a", 64), ExpectedTargetVideoSHA256: fixture.targetSHA,
		ReviewAction: "pending", Reviewer: "本地审片人",
	})
	if rpcErr != nil {
		t.Fatalf("unexpected stale review rpc error: %v", rpcErr)
	}
	payload := result.(map[string]any)
	if payload["state"] != "conflict" || payload["code"] != "STYLE_REVIEW_AUDIT_CHANGED" {
		t.Fatalf("stale audit must conflict: %#v", payload)
	}
	path, err := styleReviewPath(fixture.root, fixture.auditID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("a stale review must not create a manual record: %v", err)
	}
}

func stringsRepeatForStyleReview(value string, count int) string {
	result := ""
	for i := 0; i < count; i++ {
		result += value
	}
	return result
}
