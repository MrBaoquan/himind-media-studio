package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"himind-plugin/media-workbench/internal/himindjsonrpc"
)

type sourceStyleTransferDeclaration struct {
	CommercialUse            *bool `json:"commercial_use"`
	ReferenceRightsConfirmed *bool `json:"reference_rights_confirmed"`
	RiskItemsReviewed        *bool `json:"risk_items_reviewed"`
	HasBrandAssets           *bool `json:"has_brand_assets"`
	HasPeople                *bool `json:"has_people"`
	HasThirdPartyMusic       *bool `json:"has_third_party_music"`
}

var errSourceManifestChanged = errors.New("source manifest changed during style transfer link")

func (declaration *sourceStyleTransferDeclaration) complete() bool {
	return declaration != nil && declaration.CommercialUse != nil && declaration.ReferenceRightsConfirmed != nil &&
		declaration.RiskItemsReviewed != nil && declaration.HasBrandAssets != nil && declaration.HasPeople != nil &&
		declaration.HasThirdPartyMusic != nil && *declaration.RiskItemsReviewed
}

func (declaration *sourceStyleTransferDeclaration) asMap() map[string]any {
	return map[string]any{
		"commercial_use":             *declaration.CommercialUse,
		"reference_rights_confirmed": *declaration.ReferenceRightsConfirmed,
		"risk_items_reviewed":        *declaration.RiskItemsReviewed,
		"has_brand_assets":           *declaration.HasBrandAssets,
		"has_people":                 *declaration.HasPeople,
		"has_third_party_music":      *declaration.HasThirdPartyMusic,
	}
}

func sourceManifestGet(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	ref := strings.TrimSpace(in.SourceManifestRef)
	manifest, err := loadAtelierSourceManifest(root, ref)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	path, err := atelierSourceManifestPath(root, ref)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	manifestHash, err := atelierFileSHA256(path)
	if err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	integrity, err := verifyAtelierSourceFile(root, ref)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	issues := validateSourceManifest(manifest)
	state := "ready"
	if len(issues) > 0 {
		state = "needs_review"
	}
	styleProjectionSource := map[string]any{
		"reference": manifest["reference"],
		"sha256":    asMap(manifest["integrity"])["sha256"],
	}
	styleTransfer, profileProjection, auditProjection := atelierSourceStyleTransferProjection(root, styleProjectionSource)
	profileID := strings.TrimSpace(asString(styleTransfer["style_profile_id"]))
	auditID := strings.TrimSpace(asString(styleTransfer["originality_report_id"]))
	if profileID != "" {
		profile, profileState := loadAtelierStyleArtifact(root, "style-profiles", profileID, "style-profile.json", atelierStyleProfileSchema, validAtelierStyleProfile)
		styleTransfer["profile_record_state"] = profileState
		if profileState == "ready" {
			profileProjection["record"] = profile
			if profilePath, pathErr := atelierStyleArtifactPath(root, "style-profiles", profileID, "style-profile.json"); pathErr == nil {
				profileProjection["artifact_path"] = workspaceRelativePath(root, profilePath)
			}
		}
	}
	if auditID != "" {
		audit, auditState := loadAtelierStyleArtifact(root, "style-audits", auditID, "style-audit.json", atelierStyleAuditSchema, validAtelierStyleAudit)
		styleTransfer["audit_record_state"] = auditState
		if auditState == "ready" {
			auditProjection["record"] = audit
			if auditPath, pathErr := atelierStyleArtifactPath(root, "style-audits", auditID, "style-audit.json"); pathErr == nil {
				auditProjection["artifact_path"] = workspaceRelativePath(root, auditPath)
			}
		}
	}
	styleTransfer["profile"] = profileProjection
	styleTransfer["audit"] = auditProjection
	return map[string]any{
		"state": state, "source_manifest_ref": ref, "manifest": manifest,
		"manifest_sha256": manifestHash, "validation_issues": issues, "integrity": integrity,
		"style_transfer": styleTransfer,
	}, nil
}

func sourceStyleTransferLink(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	ref := strings.TrimSpace(in.SourceManifestRef)
	expectedHash := strings.ToLower(strings.TrimSpace(in.ExpectedManifestSHA256))
	if !validAtelierSHA256(expectedHash) {
		return nil, himindjsonrpc.InvalidParams("expected_manifest_sha256 must be a 64-character SHA-256")
	}
	if !in.StyleTransferDeclaration.complete() {
		return nil, himindjsonrpc.InvalidParams("style_transfer_declaration must include every declaration and confirm the risk review")
	}
	if !validAtelierStyleArtifactID(strings.TrimSpace(in.StyleProfileID)) || !validAtelierStyleArtifactID(strings.TrimSpace(in.StyleAuditID)) {
		return nil, himindjsonrpc.InvalidParams("style_profile_id and style_audit_id are required valid IDs")
	}
	manifestPath, err := atelierSourceManifestPath(root, ref)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	unlockManifest := lockSourceManifestWrite(manifestPath)
	defer unlockManifest()
	currentHash, err := atelierFileSHA256(manifestPath)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	if currentHash != expectedHash {
		return map[string]any{"state": "conflict", "source_manifest_ref": ref, "manifest_sha256": currentHash, "message": "来源记录已更新，请重新读取后再保存"}, nil
	}
	manifest, err := loadAtelierSourceManifest(root, ref)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	if strings.EqualFold(asString(manifest["kind"]), "video") == false {
		return nil, himindjsonrpc.InvalidParams("style transfer requires a video SourceManifest")
	}
	status := strings.ToLower(strings.TrimSpace(asString(manifest["status"])))
	if status == "blocked" || status == "archived" {
		return map[string]any{"state": "blocked", "blockers": []map[string]any{issue("STYLE_SOURCE_UNAVAILABLE", "source_manifest", "来源记录已阻断或归档", "恢复有效来源后重试")}}, nil
	}
	if issues := validateSourceManifest(manifest); len(issues) > 0 {
		return map[string]any{"state": "blocked", "blockers": issues}, nil
	}
	verification, err := verifyAtelierSourceFile(root, ref)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	if asString(verification["state"]) != "verified" {
		return map[string]any{"state": "blocked", "blockers": []map[string]any{issue("STYLE_SOURCE_INTEGRITY_UNVERIFIED", "source_manifest.integrity", asString(verification["state_label"]), "先修复来源文件或来源记录")}}, nil
	}

	profileID := strings.TrimSpace(in.StyleProfileID)
	profile, profileState := loadAtelierStyleArtifact(root, "style-profiles", profileID, "style-profile.json", atelierStyleProfileSchema, validAtelierStyleProfile)
	if profileState != "ready" {
		return nil, himindjsonrpc.InvalidParams("style profile is " + profileState)
	}
	profileSource := asMap(profile["source"])
	manifestSourceHash := strings.ToLower(asString(asMap(manifest["integrity"])["sha256"]))
	if strings.ToLower(asString(profileSource["sha256"])) != manifestSourceHash ||
		strings.ToLower(asString(profileSource["sha256"])) != strings.ToLower(asString(verification["actual_sha256"])) {
		return map[string]any{"state": "blocked", "blockers": []map[string]any{issue("STYLE_SOURCE_HASH_MISMATCH", "style_profile.source.sha256", "画像来源哈希与来源记录不一致", "重新分析该来源视频")}}, nil
	}
	manifestVideo, err := workspaceFile(root, asString(manifest["path"]))
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	profileVideo, err := workspaceFile(root, asString(profileSource["path"]))
	if err != nil || !strings.EqualFold(filepath.Clean(manifestVideo), filepath.Clean(profileVideo)) {
		return map[string]any{"state": "blocked", "blockers": []map[string]any{issue("STYLE_SOURCE_PATH_MISMATCH", "style_profile.source.path", "画像来源路径与来源记录不一致", "重新分析该来源视频")}}, nil
	}

	auditID := strings.TrimSpace(in.StyleAuditID)
	audit, auditState := loadAtelierStyleArtifact(root, "style-audits", auditID, "style-audit.json", atelierStyleAuditSchema, validAtelierStyleAudit)
	if auditState != "ready" {
		return nil, himindjsonrpc.InvalidParams("style audit is " + auditState)
	}
	if strings.TrimSpace(asString(audit["reference_profile_id"])) != profileID {
		return map[string]any{"state": "blocked", "blockers": []map[string]any{issue("STYLE_AUDIT_PROFILE_MISMATCH", "style_audit.reference_profile_id", "审计报告使用了另一份参考画像", "重新运行当前参考画像的风格检查")}}, nil
	}
	targetPath := strings.TrimSpace(asString(audit["target_video_path"]))
	targetVideo, targetPathErr := workspaceFile(root, targetPath)
	if targetPathErr != nil {
		return map[string]any{"state": "blocked", "blockers": []map[string]any{issue("STYLE_AUDIT_TARGET_UNAVAILABLE", "style_audit.target_video_path", "审计目标视频路径缺失或不可用", "重新运行风格检查并选择有效目标视频")}}, nil
	}
	if strings.EqualFold(filepath.Clean(targetVideo), filepath.Clean(manifestVideo)) {
		return map[string]any{"state": "blocked", "blockers": []map[string]any{issue("STYLE_AUDIT_TARGET_IS_REFERENCE", "style_audit.target_video_path", "待检查视频不能与参考视频相同", "选择一段独立创作的目标视频")}}, nil
	}
	projectedManifest := map[string]any{"sha256": manifestSourceHash}
	projectedReference := make(map[string]any)
	for key, value := range asMap(manifest["reference"]) {
		projectedReference[key] = value
	}
	projectedReference["style_profile_id"] = profileID
	projectedReference["originality_report_id"] = auditID
	projectedManifest["reference"] = projectedReference
	_, profileProjection, auditProjection := atelierSourceStyleTransferProjection(root, projectedManifest)
	if asString(profileProjection["source_hash_match"]) != "match" {
		return map[string]any{"state": "blocked", "blockers": []map[string]any{issue("STYLE_SOURCE_HASH_MISMATCH", "style_profile.source.sha256", "画像来源哈希与来源记录不一致", "重新分析该来源视频")}}, nil
	}
	if asString(auditProjection["target_freshness"]) != "match" {
		return map[string]any{"state": "blocked", "blockers": []map[string]any{issue("STYLE_AUDIT_TARGET_STALE", "style_audit.target_video_path", "审计目标视频版本已变化或无法核验", "重新运行风格检查")}}, nil
	}

	reference := asMap(manifest["reference"])
	if reference == nil {
		reference = map[string]any{}
	}
	reference["style_profile_id"] = profileID
	reference["originality_report_id"] = auditID
	reference["style_transfer_declaration"] = in.StyleTransferDeclaration.asMap()
	manifest["reference"] = reference
	if issues := validateSourceManifest(manifest); len(issues) > 0 {
		return map[string]any{"state": "blocked", "blockers": issues}, nil
	}
	if err := writeSourceManifestCAS(manifestPath, manifest, expectedHash); err != nil {
		if errors.Is(err, errSourceManifestChanged) {
			latestHash, _ := atelierFileSHA256(manifestPath)
			return map[string]any{"state": "conflict", "source_manifest_ref": ref, "manifest_sha256": latestHash, "message": "来源记录已更新，请重新读取后再保存"}, nil
		}
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	newHash, err := atelierFileSHA256(manifestPath)
	if err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	return map[string]any{
		"state": "updated", "source_manifest_ref": ref, "manifest": manifest, "manifest_sha256": newHash,
		"style_profile_id": profileID, "style_audit_id": auditID, "integrity": verification,
	}, nil
}

func writeSourceManifestCAS(path string, manifest map[string]any, expectedHash string) error {
	if currentHash, err := atelierFileSHA256(path); err != nil {
		return err
	} else if currentHash != expectedHash {
		return errSourceManifestChanged
	}
	mode := os.FileMode(0644)
	if info, err := os.Stat(path); err != nil {
		return err
	} else {
		mode = info.Mode().Perm()
	}
	data, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	temporary, err := os.CreateTemp(filepath.Dir(path), ".source-manifest-style-*.tmp")
	if err != nil {
		return err
	}
	temporaryPath := temporary.Name()
	defer os.Remove(temporaryPath)
	if err := temporary.Chmod(mode); err != nil {
		temporary.Close()
		return err
	}
	if _, err := temporary.Write(append(data, '\n')); err != nil {
		temporary.Close()
		return err
	}
	if err := temporary.Sync(); err != nil {
		temporary.Close()
		return err
	}
	if err := temporary.Close(); err != nil {
		return err
	}
	if currentHash, err := atelierFileSHA256(path); err != nil {
		return err
	} else if currentHash != expectedHash {
		return errSourceManifestChanged
	}
	if err := os.Rename(temporaryPath, path); err != nil {
		return fmt.Errorf("replace source manifest: %w", err)
	}
	return nil
}

func hashSourceManifestBytes(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}
