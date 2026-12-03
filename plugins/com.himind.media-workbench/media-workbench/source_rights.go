package main

import (
	"fmt"
	"strings"
)

const (
	sourcePermissionDraftUse       = "project_draft_use"
	sourcePermissionCrossProject   = "cross_project_reuse"
	sourcePermissionPublicOutput   = "public_output"
	sourcePermissionRedistribution = "asset_redistribution"
)

var sourcePermissionScopes = []string{
	sourcePermissionDraftUse,
	sourcePermissionCrossProject,
	sourcePermissionPublicOutput,
	sourcePermissionRedistribution,
}

func sourcePermissionState(manifest map[string]any, scope string) string {
	rights := asMap(manifest["rights"])
	permissions := asMap(rights["permissions"])
	state := strings.ToLower(strings.TrimSpace(asString(permissions[scope])))
	if state == "allowed" || state == "denied" {
		return state
	}
	return "unknown"
}

func sourcePermissionStates(manifest map[string]any) map[string]string {
	states := make(map[string]string, len(sourcePermissionScopes))
	for _, scope := range sourcePermissionScopes {
		states[scope] = sourcePermissionState(manifest, scope)
	}
	return states
}

func sourceScopeBlockers(root, ref, scope string, requireCommercial bool) []map[string]any {
	blockers := make([]map[string]any, 0)
	manifest, err := loadAtelierSourceManifest(root, ref)
	if err != nil {
		return append(blockers, issue("SOURCE_RIGHTS_MANIFEST_UNAVAILABLE", "source_manifest_ref", "来源台账无法读取: "+ref, "修复来源台账后重试"))
	}
	manifestStatus := strings.ToLower(strings.TrimSpace(asString(manifest["status"])))
	if manifestStatus == "blocked" || manifestStatus == "archived" {
		return append(blockers, issue("SOURCE_RIGHTS_MANIFEST_BLOCKED", "status", "来源台账已阻断或归档: "+ref, "恢复来源台账或移除该来源"))
	}
	if issues := validateSourceManifest(manifest); len(issues) > 0 {
		for _, item := range issues {
			code := strings.TrimSpace(asString(item["code"]))
			path := strings.TrimSpace(asString(item["path"]))
			message := strings.TrimSpace(asString(item["message"]))
			remediation := strings.TrimSpace(asString(item["remediation"]))
			if code == "" {
				code = "SOURCE_RIGHTS_MANIFEST_INVALID"
			}
			blockers = append(blockers, issue(code, path, message+"（"+ref+"）", remediation))
		}
	}
	rights := asMap(manifest["rights"])
	if strings.ToLower(strings.TrimSpace(asString(rights["status"]))) != "verified" {
		blockers = append(blockers, issue("SOURCE_RIGHTS_NOT_VERIFIED", "rights.status", "来源许可尚未核验: "+ref, "将 rights.status 核验为 verified"))
	}
	if state := sourcePermissionState(manifest, scope); state != "allowed" {
		blockers = append(blockers, issue("SOURCE_RIGHTS_SCOPE_NOT_ALLOWED", "rights.permissions."+scope, fmt.Sprintf("来源未允许%s: %s", sourcePermissionLabel(scope), ref), "补充并核验该使用范围，或移除该来源"))
	}
	if requireCommercial {
		commercialUse, ok := rights["commercial_use"].(bool)
		if !ok || !commercialUse {
			blockers = append(blockers, issue("SOURCE_COMMERCIAL_USE_REQUIRED", "rights.commercial_use", "公开商业成片要求来源明确允许商用: "+ref, "核验 commercial_use=true 或移除该来源"))
		}
	}
	return blockers
}

func sourcePermissionLabel(scope string) string {
	switch scope {
	case sourcePermissionDraftUse:
		return "当前稿件草稿使用"
	case sourcePermissionCrossProject:
		return "跨项目复用"
	case sourcePermissionPublicOutput:
		return "公开成片"
	case sourcePermissionRedistribution:
		return "资产再分发"
	default:
		return scope
	}
}

func sourceRightsBlockers(root string, refs []string, scope string, requireCommercial bool) []map[string]any {
	blockers := make([]map[string]any, 0)
	seen := map[string]bool{}
	for _, ref := range refs {
		ref = strings.TrimSpace(ref)
		if ref == "" || seen[ref] {
			continue
		}
		seen[ref] = true
		blockers = append(blockers, sourceScopeBlockers(root, ref, scope, requireCommercial)...)
	}
	return blockers
}

func sourceDraftUseDenialBlockers(root string, refs []string) []map[string]any {
	blockers := make([]map[string]any, 0)
	seen := map[string]bool{}
	for _, ref := range refs {
		ref = strings.TrimSpace(ref)
		if ref == "" || seen[ref] {
			continue
		}
		seen[ref] = true
		manifest, err := loadAtelierSourceManifest(root, ref)
		if err == nil && sourcePermissionState(manifest, sourcePermissionDraftUse) == "denied" {
			blockers = append(blockers, issue("SOURCE_DRAFT_USE_DENIED", "rights.permissions."+sourcePermissionDraftUse, "来源明确拒绝在当前稿件草稿中使用: "+ref, "移除该来源并重新生成候选"))
		}
	}
	return blockers
}

func inheritedSourcePermissions(root string, refs []string) map[string]any {
	permissions := make(map[string]any, len(sourcePermissionScopes))
	for _, scope := range sourcePermissionScopes {
		state := "unknown"
		allAllowed := len(refs) > 0
		for _, ref := range refs {
			manifest, err := loadAtelierSourceManifest(root, ref)
			if err != nil || len(validateSourceManifest(manifest)) > 0 || strings.ToLower(strings.TrimSpace(asString(asMap(manifest["rights"])["status"]))) != "verified" {
				allAllowed = false
				continue
			}
			permission := sourcePermissionState(manifest, scope)
			if permission == "denied" {
				state = "denied"
				allAllowed = false
				break
			}
			if permission != "allowed" {
				allAllowed = false
			}
		}
		if allAllowed {
			state = "allowed"
		}
		permissions[scope] = state
	}
	return permissions
}

func sourceManifestRefsFromAssetPack(pack assetPack) []string {
	refs := make([]string, 0)
	seen := map[string]bool{}
	for _, resource := range pack.Resources {
		for _, ref := range resource.SourceManifestRefs {
			ref = strings.TrimSpace(ref)
			if ref != "" && !seen[ref] {
				seen[ref] = true
				refs = append(refs, ref)
			}
		}
	}
	return refs
}
