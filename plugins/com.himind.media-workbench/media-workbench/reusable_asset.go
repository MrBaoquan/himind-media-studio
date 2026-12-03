package main

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"himind-plugin/media-workbench/internal/himindjsonrpc"
)

var reusableAssetVersionPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._+-]{0,63}$`)

type reusableAssetProblem struct {
	code    string
	path    string
	message string
	action  string
}

func reusableAssetList(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}

	base := filepath.Join(root, metadataDir, "library", "assets")
	assetDirs, err := os.ReadDir(base)
	if err != nil && !os.IsNotExist(err) {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	items := make([]reusableAsset, 0)
	problems := make([]map[string]any, 0)
	for _, assetDir := range assetDirs {
		assetID := assetDir.Name()
		if !assetDir.IsDir() || assetDir.Type()&os.ModeSymlink != 0 {
			continue
		}
		if !idPattern.MatchString(assetID) {
			problems = append(problems, reusableAssetListProblem(assetID, "", reusableAssetProblem{
				code: "REUSABLE_ASSET_ID_INVALID", path: "asset_id", message: "资产目录 ID 格式无效", action: "修复资产目录名称",
			}))
			continue
		}
		versions, readErr := os.ReadDir(filepath.Join(base, assetID))
		if readErr != nil {
			problems = append(problems, reusableAssetListProblem(assetID, "", reusableAssetProblem{
				code: "REUSABLE_ASSET_READ_FAILED", path: "asset", message: "资产版本目录无法读取", action: "检查资产库文件",
			}))
			continue
		}
		for _, versionDir := range versions {
			version := versionDir.Name()
			if !versionDir.IsDir() || versionDir.Type()&os.ModeSymlink != 0 {
				continue
			}
			asset, problem := readReusableAsset(root, assetID, version)
			if problem != nil {
				problems = append(problems, reusableAssetListProblem(assetID, version, *problem))
				continue
			}
			if in.TypeFilter != "" && asset.CandidateType != in.TypeFilter {
				continue
			}
			items = append(items, asset)
		}
	}
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].ID != items[j].ID {
			return items[i].ID < items[j].ID
		}
		return items[i].Version < items[j].Version
	})
	return map[string]any{
		"state": "listed", "items": items, "total": len(items), "issues": problems,
		"workspace_root": root,
	}, nil
}

func reusableAssetResolve(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	assetID := strings.TrimSpace(in.AssetID)
	version := strings.TrimSpace(in.Version)
	targetProjectID := strings.TrimSpace(in.ProjectID)
	if !idPattern.MatchString(assetID) {
		return nil, himindjsonrpc.InvalidParams("asset_id is required")
	}
	if !reusableAssetVersionPattern.MatchString(version) {
		return nil, himindjsonrpc.InvalidParams("version must be a safe asset version segment")
	}
	if !idPattern.MatchString(targetProjectID) {
		return nil, himindjsonrpc.InvalidParams("project_id is required")
	}

	asset, problem := readReusableAsset(root, assetID, version)
	if problem != nil {
		return reusableAssetBlocked(*problem), nil
	}
	targetProject, err := loadProject(root, targetProjectID)
	if err != nil || targetProject.ID != targetProjectID {
		return nil, himindjsonrpc.InvalidParams("project not found: " + targetProjectID)
	}

	scope := "same_project"
	if targetProjectID != asset.SourceProjectID {
		scope = "cross_project"
		permission := sourcePermissionState(map[string]any{"rights": asset.Rights}, sourcePermissionCrossProject)
		if permission != "allowed" {
			code := "REUSABLE_ASSET_CROSS_PROJECT_PERMISSION_MISSING"
			message := "资产没有明确允许跨项目复用"
			if permission == "denied" {
				code = "REUSABLE_ASSET_CROSS_PROJECT_PERMISSION_DENIED"
				message = "资产明确禁止跨项目复用"
			}
			return reusableAssetBlocked(reusableAssetProblem{
				code: code, path: "rights.permissions.cross_project_reuse", message: message,
				action: "核验并明确跨项目复用范围",
			}), nil
		}
	}
	if blockers := reusableAssetSourceBlockers(root, asset, scope == "cross_project"); len(blockers) > 0 {
		return map[string]any{"state": "blocked", "blockers": blockers}, nil
	}
	result := map[string]any{
		"state": "resolved", "asset": asset, "target_project_id": targetProjectID,
		"scope": scope, "integrity": "verified", "payload_state": "metadata_only",
	}
	binding, problem := reusableAssetPayloadForResolve(root, asset)
	if problem != nil {
		return reusableAssetBlocked(*problem), nil
	}
	if binding != nil {
		result["payload_state"] = "package_available"
		result["payload"] = binding
	}
	return result, nil
}

func readReusableAsset(root, assetID, version string) (reusableAsset, *reusableAssetProblem) {
	path, err := reusableAssetFile(root, assetID, version)
	if err != nil {
		return reusableAsset{}, &reusableAssetProblem{
			code: "REUSABLE_ASSET_PATH_INVALID", path: "asset_path", message: "资产路径无效或越出工作区",
			action: "检查资产 ID、版本和工作区路径",
		}
	}
	var asset reusableAsset
	if err := readJSON(path, &asset); err != nil {
		if os.IsNotExist(err) {
			return reusableAsset{}, &reusableAssetProblem{
				code: "REUSABLE_ASSET_NOT_FOUND", path: "asset", message: "没有找到该 ID 和版本的正式资产",
				action: "检查资产 ID 和版本",
			}
		}
		return reusableAsset{}, &reusableAssetProblem{
			code: "REUSABLE_ASSET_INVALID", path: "asset", message: "资产记录无法解析",
			action: "检查资产记录格式",
		}
	}
	if asset.Schema != reusableAssetSchema || asset.ID != assetID || asset.Version != version {
		return reusableAsset{}, &reusableAssetProblem{
			code: "REUSABLE_ASSET_IDENTITY_MISMATCH", path: "asset", message: "资产记录的 schema、ID 或版本与目录不匹配",
			action: "从候选记录重新核对资产版本",
		}
	}
	if !idPattern.MatchString(asset.SourceProjectID) || !idPattern.MatchString(asset.CandidateID) || asset.CandidateType == "" || asset.License == "" || len(asset.Evidence) == 0 || len(asset.QA) == 0 {
		return reusableAsset{}, &reusableAssetProblem{
			code: "REUSABLE_ASSET_LINEAGE_INCOMPLETE", path: "asset", message: "资产缺少来源项目、候选、类型、许可、证据或 QA 记录",
			action: "补齐候选、质量与来源血缘后重新晋升",
		}
	}
	if len(asset.SourceManifestRefs) == 0 && asString(asset.Rights["basis"]) != "creator_owned" {
		return reusableAsset{}, &reusableAssetProblem{
			code: "REUSABLE_ASSET_SOURCE_LINEAGE_MISSING", path: "rights.basis", message: "非原创权利依据缺少来源台账引用",
			action: "补充 SourceManifest 血缘",
		}
	}
	if len(asset.SourceManifestRefs) > 0 && (asString(asset.Rights["basis"]) != "source_manifests" || strings.ToLower(asString(asset.Rights["status"])) != "verified") {
		return reusableAsset{}, &reusableAssetProblem{
			code: "REUSABLE_ASSET_SOURCE_LINEAGE_INVALID", path: "rights", message: "来源型资产的权利依据或核验状态无效",
			action: "按来源台账重新核验该资产",
		}
	}
	if reusableAssetDigest(asset) != strings.ToLower(strings.TrimSpace(asset.SHA256)) {
		return reusableAsset{}, &reusableAssetProblem{
			code: "REUSABLE_ASSET_DIGEST_MISMATCH", path: "sha256", message: "资产内容与登记的 SHA-256 不一致",
			action: "不要复用该资产；从已审查候选重新晋升",
		}
	}
	if passed, ok := asset.QA["passed"].(bool); !ok || !passed {
		return reusableAsset{}, &reusableAssetProblem{
			code: "REUSABLE_ASSET_QA_NOT_PASSED", path: "qa.passed", message: "资产没有明确通过的 QA 结论",
			action: "完成 QA 检查并重新晋升候选",
		}
	}
	if asset.Status != "approved" {
		return reusableAsset{}, &reusableAssetProblem{
			code: "REUSABLE_ASSET_NOT_APPROVED", path: "status", message: "资产当前不是已批准状态",
			action: "完成审核后再解析使用",
		}
	}
	return asset, nil
}

func reusableAssetFile(root, assetID, version string) (string, error) {
	if !idPattern.MatchString(assetID) || !reusableAssetVersionPattern.MatchString(version) {
		return "", os.ErrInvalid
	}
	relative := filepath.ToSlash(filepath.Join(metadataDir, "library", "assets", assetID, version, "asset.json"))
	return workspaceFile(root, relative)
}

func reusableAssetBlocked(problem reusableAssetProblem) map[string]any {
	return map[string]any{"state": "blocked", "blockers": []map[string]any{
		issue(problem.code, problem.path, problem.message, problem.action),
	}}
}

func reusableAssetListProblem(assetID, version string, problem reusableAssetProblem) map[string]any {
	return map[string]any{
		"asset_id": assetID, "version": version,
		"blocker": issue(problem.code, problem.path, problem.message, problem.action),
	}
}

func reusableAssetSourceBlockers(root string, asset reusableAsset, requireCrossProject bool) []map[string]any {
	blockers := make([]map[string]any, 0)
	seen := map[string]bool{}
	for _, ref := range asset.SourceManifestRefs {
		ref = strings.TrimSpace(ref)
		if ref == "" || seen[ref] {
			continue
		}
		seen[ref] = true
		manifest, err := loadAtelierSourceManifest(root, ref)
		if err != nil {
			blockers = append(blockers, issue("SOURCE_RIGHTS_MANIFEST_UNAVAILABLE", "source_manifest_ref", "来源台账无法读取: "+ref, "修复来源台账后重试"))
			continue
		}
		status := strings.ToLower(strings.TrimSpace(asString(manifest["status"])))
		if status == "blocked" || status == "archived" {
			blockers = append(blockers, issue("SOURCE_RIGHTS_MANIFEST_BLOCKED", "status", "来源台账已阻断或归档: "+ref, "恢复来源台账或移除该来源"))
			continue
		}
		if len(validateSourceManifest(manifest)) > 0 {
			blockers = append(blockers, issue("SOURCE_RIGHTS_MANIFEST_INVALID", "source_manifest_ref", "来源台账契约未通过: "+ref, "补齐来源、权利、完整性和用途信息"))
			continue
		}
		rights := asMap(manifest["rights"])
		if strings.ToLower(strings.TrimSpace(asString(rights["status"]))) != "verified" {
			blockers = append(blockers, issue("SOURCE_RIGHTS_NOT_VERIFIED", "rights.status", "来源许可尚未核验: "+ref, "将 rights.status 核验为 verified"))
		}
		if sourcePermissionState(manifest, sourcePermissionDraftUse) == "denied" {
			blockers = append(blockers, issue("SOURCE_DRAFT_USE_DENIED", "rights.permissions."+sourcePermissionDraftUse, "来源明确拒绝在当前稿件草稿中使用: "+ref, "移除该来源并重新生成候选"))
		}
		if requireCrossProject && sourcePermissionState(manifest, sourcePermissionCrossProject) != "allowed" {
			blockers = append(blockers, issue("SOURCE_RIGHTS_SCOPE_NOT_ALLOWED", "rights.permissions."+sourcePermissionCrossProject, "来源未允许跨项目复用: "+ref, "补充并核验该使用范围，或移除该来源"))
		}
	}
	return blockers
}
