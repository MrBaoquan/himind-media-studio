package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"himind-plugin/media-workbench/internal/himindjsonrpc"
)

const reusableAssetSchema = "himind.reusable-asset.v1"

type reusableAsset struct {
	Schema             string         `json:"schema"`
	ID                 string         `json:"id"`
	Version            string         `json:"version"`
	CandidateID        string         `json:"candidate_id"`
	CandidateType      string         `json:"candidate_type"`
	SourceProjectID    string         `json:"source_project_id"`
	Status             string         `json:"status"`
	License            string         `json:"license"`
	Promotion          map[string]any `json:"promotion"`
	Contract           map[string]any `json:"contract"`
	Golden             []string       `json:"golden"`
	Changes            map[string]any `json:"changes"`
	Evidence           []any          `json:"evidence"`
	SourceManifestRefs []string       `json:"source_manifest_refs,omitempty"`
	QA                 map[string]any `json:"qa"`
	Rights             map[string]any `json:"rights"`
	ApprovedBy         string         `json:"approved_by"`
	PromotedAt         string         `json:"promoted_at"`
	SHA256             string         `json:"sha256"`
}

func candidatePromote(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	if !idPattern.MatchString(in.CandidateID) {
		return nil, himindjsonrpc.InvalidParams("candidate_id is required")
	}
	candidatePath := filepath.Join(root, metadataDir, "candidates", in.CandidateID+".json")
	var item candidate
	if err := readJSON(candidatePath, &item); err != nil {
		return nil, himindjsonrpc.InvalidParams("candidate not found")
	}
	if item.Status == "promoted" {
		return map[string]any{"state": "already_promoted", "candidate": item, "asset_path": item.PromotedAssetPath}, nil
	}
	if len(item.Evidence) == 0 {
		return map[string]any{"state": "blocked", "blockers": []map[string]any{issue("CANDIDATE_EVIDENCE_MISSING", "evidence", "候选缺少验证证据", "补齐 QA、Golden 或人工审查证据")}}, nil
	}

	normalizedEvidence, evidenceBlockers := normalizeCandidatePromotionEvidence(root, item.Evidence)
	if len(evidenceBlockers) > 0 {
		return map[string]any{"state": "blocked", "blockers": evidenceBlockers}, nil
	}
	promotion := asMap(in.Value)
	contract := asMap(promotion["contract"])
	packID, packVersion, problem := reusableAssetPackContractFields(contract)
	if problem != nil {
		return map[string]any{"state": "blocked", "blockers": []map[string]any{
			issue("CANDIDATE_ASSET_PACK_CONTRACT_INVALID", "promotion.contract", problem.message, problem.action),
		}}, nil
	}
	if packID != "" {
		if _, found := findAssetPack(root, packID, packVersion); !found {
			return map[string]any{"state": "blocked", "blockers": []map[string]any{
				issue("CANDIDATE_ASSET_PACK_NOT_FOUND", "promotion.contract", "所关联 Asset Pack 的 ID 或版本在当前资源库中不存在", "刷新资源包列表并选择现存版本；若资源包已移除，请清除该关联"),
			}}, nil
		}
	}
	license := strings.TrimSpace(asString(promotion["license"]))
	if license == "" {
		return nil, himindjsonrpc.InvalidParams("promotion.license is required")
	}
	qa := asMap(promotion["qa"])
	if len(qa) == 0 {
		return map[string]any{"state": "blocked", "blockers": []map[string]any{issue("CANDIDATE_QA_MISSING", "promotion.qa", "候选提升前必须有 QA 报告", "调用 quality.check 或提供 QA 证据")}}, nil
	}
	passed, hasPassed := qa["passed"].(bool)
	if !hasPassed {
		return map[string]any{"state": "blocked", "blockers": []map[string]any{issue("CANDIDATE_QA_RESULT_UNCONFIRMED", "promotion.qa.passed", "QA 必须明确标记 passed=true，才能提升为正式资产", "完成 QA 检查并提供明确结论")}}, nil
	}
	if !passed {
		return map[string]any{"state": "blocked", "blockers": []map[string]any{issue("CANDIDATE_QA_FAILED", "promotion.qa.passed", "QA 未通过，不能提升为正式资产", "修复问题后重新验证")}}, nil
	}
	rightsBasis := strings.TrimSpace(asString(promotion["rights_basis"]))
	permissions := asMap(promotion["permissions"])
	if rightsBasis != "creator_owned" && rightsBasis != "source_manifests" {
		return map[string]any{"state": "blocked", "blockers": []map[string]any{issue("CANDIDATE_RIGHTS_BASIS_MISSING", "promotion.rights_basis", "候选必须说明是原创资产还是基于来源素材", "设置 rights_basis 为 creator_owned 或 source_manifests")}}, nil
	}
	if asString(permissions[sourcePermissionCrossProject]) != "allowed" {
		return map[string]any{"state": "blocked", "blockers": []map[string]any{issue("CANDIDATE_CROSS_PROJECT_PERMISSION_MISSING", "promotion.permissions.cross_project_reuse", "资产提升必须明确允许跨项目复用", "人工确认跨项目复用范围")}}, nil
	}
	if len(item.SourceManifestRefs) > 0 {
		if rightsBasis != "source_manifests" {
			return map[string]any{"state": "blocked", "blockers": []map[string]any{issue("CANDIDATE_RIGHTS_BASIS_CONFLICT", "promotion.rights_basis", "候选已记录来源台账，不能按原创资产提升", "按来源台账核验候选血缘")}}, nil
		}
		if blockers := sourceDraftUseDenialBlockers(root, item.SourceManifestRefs); len(blockers) > 0 {
			return map[string]any{"state": "blocked", "blockers": blockers}, nil
		}
		if blockers := sourceRightsBlockers(root, item.SourceManifestRefs, sourcePermissionCrossProject, false); len(blockers) > 0 {
			return map[string]any{"state": "blocked", "blockers": blockers}, nil
		}
	} else if rightsBasis != "creator_owned" {
		return map[string]any{"state": "blocked", "blockers": []map[string]any{issue("CANDIDATE_SOURCE_LINEAGE_MISSING", "source_manifest_refs", "来源型候选没有记录 SourceManifest 血缘", "保存候选时补充 source_manifest_refs")}}, nil
	}
	version := strings.TrimSpace(in.Version)
	if version == "" {
		version = "1.0.0"
	}
	if !reusableAssetVersionPattern.MatchString(version) {
		return nil, himindjsonrpc.InvalidParams("version must be a safe asset version segment")
	}
	assetID := "asset-" + strings.TrimPrefix(item.ID, "candidate-")
	inheritedPermissions := inheritedSourcePermissions(root, item.SourceManifestRefs)
	if len(item.SourceManifestRefs) == 0 {
		for _, scope := range sourcePermissionScopes {
			state := strings.ToLower(strings.TrimSpace(asString(permissions[scope])))
			if state != "allowed" && state != "denied" {
				state = "unknown"
			}
			inheritedPermissions[scope] = state
		}
	}
	relativePath := filepath.ToSlash(filepath.Join(".himind-media", "library", "assets", assetID, version, "asset.json"))
	assetPath, err := workspaceFile(root, relativePath)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams("asset path: " + err.Error())
	}
	if _, statErr := os.Stat(assetPath); statErr == nil {
		return nil, himindjsonrpc.InvalidParams("asset version already exists: " + relativePath)
	}
	asset := reusableAsset{
		Schema: reusableAssetSchema, ID: assetID, Version: version, CandidateID: item.ID,
		CandidateType: item.CandidateType, SourceProjectID: item.ProjectID, Status: "approved",
		License: license, Promotion: promotion, Contract: contract,
		SourceManifestRefs: append([]string(nil), item.SourceManifestRefs...),
		Rights: map[string]any{
			"status":      map[bool]string{true: "verified", false: "declared"}[len(item.SourceManifestRefs) > 0],
			"basis":       rightsBasis,
			"permissions": inheritedPermissions,
		},
		Golden: asStringSlice(promotion["golden"]), Changes: item.Changes, Evidence: normalizedEvidence,
		QA: qa, ApprovedBy: firstNonEmpty(asString(promotion["approved_by"]), "user"), PromotedAt: now(),
	}
	normalizedAsset, normalizeErr := normalizeReusableAsset(asset)
	if normalizeErr != nil {
		return nil, himindjsonrpc.InternalError(normalizeErr.Error())
	}
	asset = normalizedAsset
	asset.SHA256 = reusableAssetDigest(asset)
	if err := writeJSON(assetPath, asset); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	item.Evidence = normalizedEvidence
	item.Status = "promoted"
	item.PromotionState = "promoted"
	item.PromotedAt = asset.PromotedAt
	item.PromotedAssetPath = relativePath
	if err := writeJSON(candidatePath, item); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	return map[string]any{"state": "promoted", "candidate": item, "asset": asset, "asset_path": relativePath}, nil
}

func normalizeCandidatePromotionEvidence(root string, evidence []any) ([]any, []map[string]any) {
	normalized := make([]any, 0, len(evidence))
	blockers := make([]map[string]any, 0)
	for index, raw := range evidence {
		entry, ok := raw.(map[string]any)
		if !ok {
			normalized = append(normalized, raw)
			continue
		}
		copyEntry := make(map[string]any, len(entry))
		for key, value := range entry {
			copyEntry[key] = value
		}
		kind := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(asString(copyEntry["kind"])), "_", "-"))
		switch kind {
		case "video-artifact":
			artifactID := strings.TrimSpace(asString(copyEntry["artifact_id"]))
			if artifactID == "" {
				blockers = append(blockers, issue("CANDIDATE_EVIDENCE_ARTIFACT_ID_MISSING", "evidence."+strconv.Itoa(index)+".artifact_id", "视频产物证据缺少 artifact_id，无法核验摘要", "重新登记产物或重新保存候选，并保留产物 ID 与 SHA-256"))
				continue
			}
			if !idPattern.MatchString(artifactID) {
				blockers = append(blockers, issue("CANDIDATE_EVIDENCE_ARTIFACT_ID_INVALID", "evidence."+strconv.Itoa(index)+".artifact_id", "视频产物证据的 artifact_id 无效", "使用当前工作区登记的产物 ID"))
				continue
			}
			artifactSHA := strings.ToLower(strings.TrimSpace(asString(copyEntry["sha256"])))
			resolvedSHA, resolveErr := resolvePromotionArtifactSHA(root, artifactID)
			if resolveErr != nil {
				blockers = append(blockers, issue("CANDIDATE_EVIDENCE_ARTIFACT_UNAVAILABLE", "evidence."+strconv.Itoa(index)+".artifact_id", "视频产物索引缺失、不可读取或未通过完整性核验", "重新生成并登记视频产物，再保存候选"))
				continue
			}
			if artifactSHA != "" && !validAtelierSHA256(artifactSHA) {
				blockers = append(blockers, issue("CANDIDATE_EVIDENCE_ARTIFACT_SHA_INVALID", "evidence."+strconv.Itoa(index)+".sha256", "视频产物证据的 SHA-256 格式无效", "重新读取产物摘要后保存候选"))
				continue
			}
			if artifactSHA != "" && artifactSHA != strings.ToLower(resolvedSHA) {
				blockers = append(blockers, issue("CANDIDATE_EVIDENCE_ARTIFACT_SHA_MISMATCH", "evidence."+strconv.Itoa(index)+".sha256", "视频产物证据摘要与实际文件不一致", "重新生成产物并保存候选，不要手工修改摘要"))
				continue
			}
			copyEntry["sha256"] = resolvedSHA
		case "style-audit":
			auditID := strings.TrimSpace(asString(copyEntry["id"]))
			if auditID == "" {
				blockers = append(blockers, issue("CANDIDATE_EVIDENCE_AUDIT_ID_MISSING", "evidence."+strconv.Itoa(index)+".id", "风格审计证据缺少报告 ID，无法核验目标视频", "重新运行风格检查并保存候选"))
				continue
			}
			audit, state := loadAtelierStyleArtifact(root, "style-audits", auditID, "style-audit.json", atelierStyleAuditSchema, validAtelierStyleAudit)
			if state != "ready" {
				blockers = append(blockers, issue("CANDIDATE_EVIDENCE_AUDIT_UNAVAILABLE", "evidence."+strconv.Itoa(index)+".id", "风格审计报告缺失或无效，无法核验目标视频摘要", "重新运行风格检查并保存候选"))
				continue
			}
			targetPath := strings.TrimSpace(asString(audit["target_video_path"]))
			resolvedTarget, pathErr := workspaceFile(root, targetPath)
			if pathErr != nil {
				blockers = append(blockers, issue("CANDIDATE_EVIDENCE_AUDIT_TARGET_UNAVAILABLE", "evidence."+strconv.Itoa(index)+".target_video_sha256", "风格审计的目标视频缺失或路径无效", "重新运行风格检查并选择有效目标视频"))
				continue
			}
			targetSHA, hashErr := fileSHA256(resolvedTarget)
			if hashErr != nil {
				blockers = append(blockers, issue("CANDIDATE_EVIDENCE_AUDIT_TARGET_UNREADABLE", "evidence."+strconv.Itoa(index)+".target_video_sha256", "风格审计的目标视频无法读取摘要", "确认目标视频可读取后重新运行风格检查"))
				continue
			}
			declaredSHA := strings.ToLower(strings.TrimSpace(asString(copyEntry["target_video_sha256"])))
			if declaredSHA != "" && !validAtelierSHA256(declaredSHA) {
				blockers = append(blockers, issue("CANDIDATE_EVIDENCE_AUDIT_SHA_INVALID", "evidence."+strconv.Itoa(index)+".target_video_sha256", "风格审计证据的目标视频摘要格式无效", "重新读取审计报告与目标视频后保存候选"))
				continue
			}
			if declaredSHA != "" && declaredSHA != strings.ToLower(targetSHA) {
				blockers = append(blockers, issue("CANDIDATE_EVIDENCE_AUDIT_SHA_MISMATCH", "evidence."+strconv.Itoa(index)+".target_video_sha256", "风格审计证据的目标视频摘要与实际文件不一致", "重新运行风格检查并保存候选，不要手工修改摘要"))
				continue
			}
			copyEntry["target_video_sha256"] = targetSHA
		}
		normalized = append(normalized, copyEntry)
	}
	return normalized, blockers
}

func resolvePromotionArtifactSHA(root, artifactID string) (string, error) {
	entries, err := os.ReadDir(filepath.Join(root, metadataDir, artifactDir))
	if err != nil {
		return "", err
	}
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".json" {
			continue
		}
		var item artifact
		if readJSON(filepath.Join(root, metadataDir, artifactDir, entry.Name()), &item) != nil || item.ID != artifactID {
			continue
		}
		if !item.Ready || !validAtelierSHA256(strings.ToLower(strings.TrimSpace(item.SHA256))) {
			return "", fmt.Errorf("artifact is not ready or has an invalid digest")
		}
		indexedPath := item.Path
		if !filepath.IsAbs(indexedPath) {
			indexedPath = filepath.Join(root, indexedPath)
		}
		relative, relErr := filepath.Rel(root, indexedPath)
		if relErr != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) || filepath.IsAbs(relative) {
			// Workspaces copied for replay retain the original absolute path.
			// Trust only the copied index location, never the external path.
			indexedPath = filepath.Join(root, metadataDir, artifactDir, strings.TrimSuffix(entry.Name(), ".json"))
		}
		path, pathErr := workspaceFile(root, indexedPath)
		if pathErr != nil {
			return "", pathErr
		}
		actualSHA, hashErr := fileSHA256(path)
		if hashErr != nil {
			return "", hashErr
		}
		if !strings.EqualFold(actualSHA, item.SHA256) {
			return "", fmt.Errorf("artifact digest does not match the indexed file")
		}
		return actualSHA, nil
	}
	return "", os.ErrNotExist
}
func normalizeReusableAsset(asset reusableAsset) (reusableAsset, error) {
	asset.SHA256 = ""
	raw, err := json.Marshal(asset)
	if err != nil {
		return reusableAsset{}, err
	}
	var normalized reusableAsset
	if err := json.Unmarshal(raw, &normalized); err != nil {
		return reusableAsset{}, err
	}
	return normalized, nil
}
func reusableAssetDigest(asset reusableAsset) string {
	asset.SHA256 = ""
	raw, _ := json.Marshal(asset)
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}
