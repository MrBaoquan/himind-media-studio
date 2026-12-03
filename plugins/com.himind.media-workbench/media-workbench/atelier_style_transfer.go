package main

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const (
	atelierStyleProfileSchema = "himind.style-profile.v1"
	atelierStyleAuditSchema   = "himind.style-audit.v1"
)

func projectAtelierStyleLineage(root string, item *creativePackage) {
	if strings.TrimSpace(root) == "" || item == nil || item.AtelierCanvas == nil {
		return
	}
	canvas := item.AtelierCanvas
	nodes := asMapSlice(canvas["nodes"])
	edges := asMapSlice(canvas["edges"])
	nodeIDsByRef := map[string]string{}
	nodeIDs := map[string]bool{}
	nextY := map[string]float64{"style_profile": 140, "style_audit": 140}
	for _, node := range nodes {
		refType, refID := asString(node["ref_type"]), asString(node["ref_id"])
		nodeIDsByRef[atelierNodeKey(refType, refID)] = asString(node["id"])
		nodeIDs[asString(node["id"])] = true
		if (refType == "style_profile" || refType == "style_audit") && numberFloat(node["y"])+220 > nextY[refType] {
			nextY[refType] = numberFloat(node["y"]) + 220
		}
	}

	projectedEdges := make([]map[string]any, 0, len(edges))
	for _, edge := range edges {
		relation := asString(edge["relation"])
		if relation == "profiled_as" || relation == "audited_by" {
			continue
		}
		projectedEdges = append(projectedEdges, edge)
	}
	edges = projectedEdges
	edgeSeen := map[string]bool{}
	for _, edge := range edges {
		edgeSeen[asString(edge["id"])] = true
	}
	addEdge := func(sourceID, targetID, relation string) {
		if sourceID == "" || targetID == "" || sourceID == targetID {
			return
		}
		id := "edge-" + sourceID + "-" + targetID + "-" + relation
		if edgeSeen[id] {
			return
		}
		edges = append(edges, map[string]any{"id": id, "source_node_id": sourceID, "target_node_id": targetID, "relation": relation})
		edgeSeen[id] = true
	}
	addNode := func(refType, refID string) string {
		refID = strings.TrimSpace(refID)
		if refID == "" {
			return ""
		}
		key := atelierNodeKey(refType, refID)
		if id := nodeIDsByRef[key]; id != "" {
			return id
		}
		id := atelierNodeID(refType, refID)
		for suffix := 2; nodeIDs[id]; suffix++ {
			id = fmt.Sprintf("%s-%d", atelierNodeID(refType, refID), suffix)
		}
		x := 2880.0
		if refType == "style_audit" {
			x = 3230
		}
		nodes = append(nodes, map[string]any{
			"id": id, "ref_type": refType, "ref_id": refID,
			"x": x, "y": nextY[refType], "width": 280, "height": 170,
			"collapsed": false, "pinned": false,
		})
		nextY[refType] += 220
		nodeIDs[id] = true
		nodeIDsByRef[key] = id
		return id
	}

	for _, ref := range atelierSourceManifestRefs(*item) {
		manifest, err := loadAtelierSourceManifest(root, ref)
		if err != nil {
			continue
		}
		reference := asMap(manifest["reference"])
		sourceNodeID := nodeIDsByRef[atelierNodeKey("source_manifest", ref)]
		profileID := strings.TrimSpace(asString(reference["style_profile_id"]))
		auditID := strings.TrimSpace(asString(reference["originality_report_id"]))
		profileNodeID := addNode("style_profile", profileID)
		if profileNodeID != "" {
			addEdge(sourceNodeID, profileNodeID, "profiled_as")
		}
		auditNodeID := addNode("style_audit", auditID)
		if profileNodeID != "" && auditNodeID != "" {
			addEdge(profileNodeID, auditNodeID, "audited_by")
		}
	}

	canvas["nodes"], canvas["edges"] = nodes, edges
}

func atelierStyleArtifactPath(root, directory, id, filename string) (string, error) {
	if !validAtelierStyleArtifactID(id) {
		return "", fmt.Errorf("invalid style artifact id")
	}
	path := filepath.Join(root, ".himind-media", directory, id, filename)
	return workspaceFile(root, path)
}

func validAtelierStyleArtifactID(id string) bool {
	if id == "" {
		return false
	}
	for _, char := range id {
		if !((char >= 'a' && char <= 'z') || (char >= 'A' && char <= 'Z') || (char >= '0' && char <= '9') || char == '-' || char == '_') {
			return false
		}
	}
	return true
}

func loadAtelierStyleArtifact(root, directory, id, filename, schema string, validate func(map[string]any, string) bool) (map[string]any, string) {
	path, err := atelierStyleArtifactPath(root, directory, id, filename)
	if err != nil {
		return nil, "invalid"
	}
	var doc map[string]any
	if err := readJSON(path, &doc); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, "missing"
		}
		return nil, "invalid"
	}
	if asString(doc["schema"]) != schema || !validate(doc, id) {
		return nil, "invalid"
	}
	return doc, "ready"
}

func validAtelierSHA256(value string) bool {
	if len(value) != 64 {
		return false
	}
	_, err := hex.DecodeString(value)
	return err == nil
}

func atelierFileSHA256(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return "", err
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}

func jsonArrayPresent(value any) bool {
	_, ok := value.([]any)
	return ok
}

func atelierBool(value any) bool {
	result, _ := value.(bool)
	return result
}

func validAtelierStyleProfile(doc map[string]any, id string) bool {
	if asString(doc["id"]) != id || strings.TrimSpace(asString(doc["analyzer_version"])) == "" || strings.TrimSpace(asString(doc["created_at"])) == "" {
		return false
	}
	source, visual, editing := asMap(doc["source"]), asMap(doc["visual"]), asMap(doc["editing"])
	if len(source) == 0 || !validAtelierSHA256(asString(source["sha256"])) || strings.TrimSpace(asString(source["path"])) == "" {
		return false
	}
	if len(visual) == 0 || len(editing) == 0 || !jsonArrayPresent(doc["dimensions"]) || !jsonArrayPresent(doc["keyframes"]) || !jsonArrayPresent(doc["notes"]) {
		return false
	}
	confidence := numberFloat(doc["confidence"])
	return confidence >= 0 && confidence <= 1
}

func validAtelierStyleAudit(doc map[string]any, id string) bool {
	if asString(doc["id"]) != id || strings.TrimSpace(asString(doc["created_at"])) == "" ||
		strings.TrimSpace(asString(doc["reference_profile_id"])) == "" || strings.TrimSpace(asString(doc["target_profile_id"])) == "" {
		return false
	}
	fidelity, similarity, identity := asMap(doc["style_fidelity"]), asMap(doc["content_similarity"]), asMap(doc["identity_risk"])
	if len(fidelity) == 0 || len(similarity) == 0 || len(identity) == 0 ||
		!jsonArrayPresent(fidelity["dimensions"]) || !jsonArrayPresent(identity["flags"]) ||
		!jsonArrayPresent(doc["blockers"]) || !jsonArrayPresent(doc["warnings"]) {
		return false
	}
	decision := asString(doc["decision"])
	if decision != "approved" && decision != "needs_review" && decision != "blocked" {
		return false
	}
	_, manualReviewPresent := doc["manual_review_required"].(bool)
	_, identityBlockedPresent := identity["blocked"].(bool)
	return manualReviewPresent && identityBlockedPresent && numberFloat(fidelity["score"]) >= 0 && numberFloat(fidelity["score"]) <= 1 &&
		numberFloat(similarity["score"]) >= 0 && numberFloat(similarity["score"]) <= 1 &&
		numberFloat(identity["score"]) >= 0 && numberFloat(identity["score"]) <= 1
}

func atelierStyleLuminanceLabel(value string) string {
	switch value {
	case "low-key":
		return "低明度"
	case "high-key":
		return "高明度"
	case "balanced":
		return "均衡明暗"
	default:
		return firstNonEmpty(value, "明暗未标注")
	}
}

func atelierStyleSaturationLabel(value string) string {
	switch value {
	case "muted":
		return "低饱和"
	case "vivid":
		return "高饱和"
	case "balanced":
		return "均衡饱和度"
	default:
		return firstNonEmpty(value, "饱和度未标注")
	}
}

func atelierStyleProfileProjection(root, id string) map[string]any {
	base := map[string]any{
		"id": id, "label": "风格画像", "subtitle": "读取来源清单指定的画像",
		"state": "missing", "state_label": "风格画像缺失", "transferable_rules": []any{}, "non_transferable_rules": []any{},
		"dimensions": []any{}, "palette": []any{}, "notes": []any{},
	}
	if strings.TrimSpace(id) == "" {
		base["state"], base["state_label"], base["subtitle"] = "unlinked", "未关联风格画像", "来源清单尚未指定画像 ID"
		return base
	}
	doc, state := loadAtelierStyleArtifact(root, "style-profiles", id, "style-profile.json", atelierStyleProfileSchema, validAtelierStyleProfile)
	if state != "ready" {
		if state == "invalid" {
			base["state_label"], base["subtitle"] = "风格画像无效", "ID、schema 或必填画像字段不匹配"
		}
		base["state"] = state
		return base
	}
	source, visual, editing := asMap(doc["source"]), asMap(doc["visual"]), asMap(doc["editing"])
	dimensions := asMapSlice(doc["dimensions"])
	transferable, nonTransferable := make([]any, 0), make([]any, 0)
	for _, dimension := range dimensions {
		if atelierBool(dimension["transferable"]) {
			transferable = append(transferable, map[string]any{"dimension": asString(dimension["dimension"]), "rule": asString(dimension["rule"]), "observed": asString(dimension["observed"]), "confidence": dimension["confidence"], "implementation": asString(dimension["implementation"])})
		} else {
			nonTransferable = append(nonTransferable, map[string]any{"dimension": asString(dimension["dimension"]), "rule": asString(dimension["rule"]), "observed": asString(dimension["observed"])})
		}
	}
	palette := asMapSlice(visual["palette"])
	medianShot := numberFloat(editing["median_shot_seconds"])
	subtitle := atelierStyleLuminanceLabel(asString(visual["luminance_key"])) + " · " + atelierStyleSaturationLabel(asString(visual["saturation_level"]))
	if medianShot > 0 {
		subtitle += fmt.Sprintf(" · 镜头中位 %.1f 秒", medianShot)
	}
	base["label"], base["subtitle"] = "参考视频风格画像", subtitle
	base["state"], base["state_label"] = "ready", "画像已载入"
	base["analyzer_version"], base["created_at"] = asString(doc["analyzer_version"]), asString(doc["created_at"])
	base["source_path"], base["source_sha256"] = asString(source["path"]), asString(source["sha256"])
	base["source_duration_seconds"], base["source_width"], base["source_height"] = source["duration_seconds"], source["width"], source["height"]
	base["aspect_ratio"], base["confidence"] = asString(source["aspect_ratio"]), doc["confidence"]
	base["luminance_key"], base["saturation_level"] = asString(visual["luminance_key"]), asString(visual["saturation_level"])
	base["mean_luma"], base["contrast"], base["saturation"] = visual["mean_luma"], visual["contrast"], visual["saturation"]
	base["palette"], base["dimensions"] = palette, dimensions
	base["transferable_rules"], base["non_transferable_rules"] = transferable, nonTransferable
	base["transferable_rule_count"], base["notes"] = len(transferable), doc["notes"]
	base["shot_count"], base["cut_count"], base["median_shot_seconds"] = editing["shot_count"], editing["cut_count"], editing["median_shot_seconds"]
	base["cuts_per_minute"] = editing["cuts_per_minute"]
	return base
}

func atelierStyleAuditProjection(root, id, expectedProfileID, sourceHashMatch string, profileAvailable ...bool) map[string]any {
	base := map[string]any{
		"id": id, "label": "原创性与风格审计", "subtitle": "读取来源清单指定的审计报告",
		"state": "missing", "state_label": "风格审计缺失", "blockers": []any{}, "warnings": []any{},
		"transferable_rules": []any{}, "non_transferable_elements": []any{},
	}
	if strings.TrimSpace(id) == "" {
		base["state"], base["state_label"], base["subtitle"] = "unlinked", "尚未指定审查报告", "来源清单尚未指定审查报告 ID"
		return base
	}
	doc, state := loadAtelierStyleArtifact(root, "style-audits", id, "style-audit.json", atelierStyleAuditSchema, validAtelierStyleAudit)
	if state != "ready" {
		if state == "invalid" {
			base["state_label"], base["subtitle"] = "风格审计无效", "ID、schema 或必填审计字段不匹配"
		}
		base["state"] = state
		return base
	}
	targetFreshness, targetFreshnessLabel := "unknown", "目标版本待核对"
	profileIsAvailable := true
	if len(profileAvailable) > 0 {
		profileIsAvailable = profileAvailable[0]
	}
	targetProfilePath := strings.TrimSpace(asString(doc["target_profile_path"]))
	targetVideoPath := strings.TrimSpace(asString(doc["target_video_path"]))
	if targetProfilePath != "" && targetVideoPath != "" {
		resolvedProfile, profilePathErr := workspaceFile(root, targetProfilePath)
		resolvedVideo, videoPathErr := workspaceFile(root, targetVideoPath)
		if profilePathErr != nil || videoPathErr != nil {
			targetFreshness, targetFreshnessLabel = "invalid", "目标文件路径无效"
		} else {
			var targetProfile map[string]any
			if err := readJSON(resolvedProfile, &targetProfile); err != nil || !validAtelierStyleProfile(targetProfile, asString(doc["target_profile_id"])) || asString(targetProfile["schema"]) != atelierStyleProfileSchema {
				targetFreshness, targetFreshnessLabel = "missing", "目标画像缺失或无效"
			} else if targetHash, hashErr := atelierFileSHA256(resolvedVideo); hashErr != nil {
				targetFreshness, targetFreshnessLabel = "missing", "目标视频不可读取"
			} else if !strings.EqualFold(targetHash, asString(asMap(targetProfile["source"])["sha256"])) {
				targetFreshness, targetFreshnessLabel = "mismatch", "目标视频版本已变化"
			} else {
				targetFreshness, targetFreshnessLabel = "match", "目标哈希一致"
			}
		}
	}
	stale := expectedProfileID == "" || !profileIsAvailable || asString(doc["reference_profile_id"]) != expectedProfileID || sourceHashMatch == "mismatch" ||
		targetFreshness == "mismatch" || targetFreshness == "missing" || targetFreshness == "invalid"
	decision := asString(doc["decision"])
	state, stateLabel := "approved", "审计通过"
	if stale {
		state, stateLabel = "stale", "报告与当前来源不匹配"
		if !profileIsAvailable {
			stateLabel = "参考画像缺失，审计已失效"
		} else if targetFreshness == "mismatch" {
			stateLabel = targetFreshnessLabel
		} else if targetFreshness == "missing" || targetFreshness == "invalid" {
			stateLabel = targetFreshnessLabel
		} else if sourceHashMatch == "mismatch" {
			stateLabel = "来源视频哈希已变化"
		}
	} else if decision == "blocked" || atelierBool(asMap(doc["identity_risk"])["blocked"]) {
		state, stateLabel = "blocked", "审计阻断"
	} else if decision == "needs_review" || atelierBool(doc["manual_review_required"]) || sourceHashMatch == "unknown" || targetFreshness == "unknown" {
		state, stateLabel = "needs_review", "需要人工复核"
	}
	fidelity := asMap(doc["style_fidelity"])
	similarity := asMap(doc["content_similarity"])
	identity := asMap(doc["identity_risk"])
	base["state"], base["state_label"] = state, stateLabel
	base["label"] = "风格审计 · " + id
	base["subtitle"] = fmt.Sprintf("风格保真 %.0f%% · 内容相似 %.0f%% · 身份风险 %s", numberFloat(fidelity["score"])*100, numberFloat(similarity["score"])*100, firstNonEmpty(asString(identity["status"]), "未评估"))
	base["created_at"], base["reference_profile_id"], base["target_profile_id"] = doc["created_at"], doc["reference_profile_id"], doc["target_profile_id"]
	base["reference_path"], base["target_video_path"], base["target_profile_path"] = doc["reference_path"], doc["target_video_path"], doc["target_profile_path"]
	base["target_freshness"], base["target_freshness_label"] = targetFreshness, targetFreshnessLabel
	base["decision"], base["manual_review_required"] = decision, doc["manual_review_required"]
	base["style_fidelity"], base["content_similarity"], base["identity_risk"] = fidelity, similarity, identity
	base["blockers"], base["warnings"] = doc["blockers"], doc["warnings"]
	base["transferable_rules"], base["non_transferable_elements"] = doc["transferable_rules"], doc["non_transferable_elements"]
	return base
}

func atelierSourceStyleTransferProjection(root string, source map[string]any) (map[string]any, map[string]any, map[string]any) {
	ref := asMap(source["reference"])
	profileID := strings.TrimSpace(asString(ref["style_profile_id"]))
	auditID := strings.TrimSpace(asString(ref["originality_report_id"]))
	profile := atelierStyleProfileProjection(root, profileID)
	sourceHash, profileHash := strings.TrimSpace(asString(source["sha256"])), strings.TrimSpace(asString(profile["source_sha256"]))
	hashMatch := "unknown"
	if validAtelierSHA256(sourceHash) && validAtelierSHA256(profileHash) {
		hashMatch = "match"
		if !strings.EqualFold(sourceHash, profileHash) {
			hashMatch = "mismatch"
		}
	}
	hashLabel := map[string]string{"match": "来源哈希一致", "mismatch": "来源哈希不符", "unknown": "来源哈希待核对"}[hashMatch]
	profile["source_hash_match"], profile["source_hash_match_label"] = hashMatch, hashLabel
	audit := atelierStyleAuditProjection(root, auditID, profileID, hashMatch, profile["state"] == "ready")
	transferable, permissionPresent := ref["transferable"].(bool)
	permissionLabel := "未登记风格参考"
	if len(ref) > 0 {
		permissionLabel = "迁移标记待确认"
	}
	if permissionPresent {
		if transferable {
			permissionLabel = "来源标记允许迁移"
		} else {
			permissionLabel = "来源标记禁止迁移"
		}
	}
	transfer := map[string]any{
		"reference_id": asString(ref["reference_id"]), "style_profile_id": profileID, "originality_report_id": auditID,
		"transferable": ref["transferable"], "transfer_marker_label": permissionLabel,
		"source_hash_match": hashMatch, "source_hash_match_label": hashLabel,
		"profile_state": profile["state"], "audit_state": audit["state"],
		"profile": profile, "audit": audit,
	}
	return transfer, profile, audit
}
