package main

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"himind-plugin/media-workbench/internal/himindjsonrpc"
)

const reusableAssetPayloadBindingSchema = "himind.reusable-asset-payload-binding.v1"
const reusableAssetPackContractSchema = "himind.asset-pack.v1"

type reusableAssetPayloadBinding struct {
	Schema          string                       `json:"schema"`
	AssetID         string                       `json:"asset_id"`
	AssetVersion    string                       `json:"asset_version"`
	PackID          string                       `json:"pack_id"`
	PackVersion     string                       `json:"pack_version"`
	PackagePath     string                       `json:"package_path"`
	PackageSHA256   string                       `json:"package_sha256"`
	AssetSHA256     string                       `json:"asset_sha256"`
	ResourceIDs     []string                     `json:"resource_ids"`
	Resources       []reusableAssetBoundResource `json:"resources"`
	SourceManifests []reusableAssetBoundSource   `json:"source_manifests,omitempty"`
	BoundBy         string                       `json:"bound_by"`
	BoundAt         string                       `json:"bound_at"`
	SHA256          string                       `json:"sha256"`
}

type reusableAssetBoundResource struct {
	ID                 string             `json:"id"`
	Type               string             `json:"type"`
	Path               string             `json:"path"`
	SourceManifestRefs []string           `json:"source_manifest_refs,omitempty"`
	Files              []assetPackageFile `json:"files"`
}

type reusableAssetBoundSource struct {
	Ref    string `json:"ref"`
	SHA256 string `json:"sha256"`
}

type inspectedAssetPackage struct {
	Manifest assetPackageManifest
	Pack     assetPack
	Files    map[string]assetPackageFile
}

func reusableAssetPayloadBind(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	asset, problem := readReusableAsset(root, strings.TrimSpace(in.AssetID), strings.TrimSpace(in.Version))
	if problem != nil {
		return reusableAssetBlocked(*problem), nil
	}
	if sourcePermissionState(map[string]any{"rights": asset.Rights}, sourcePermissionCrossProject) != "allowed" {
		return reusableAssetBlocked(reusableAssetProblem{
			code: "REUSABLE_ASSET_CROSS_PROJECT_PERMISSION_MISSING", path: "rights.permissions.cross_project_reuse",
			message: "资产没有明确允许跨项目复用", action: "核验并明确跨项目复用范围",
		}), nil
	}
	if blockers := reusableAssetSourceBlockers(root, asset, true); len(blockers) > 0 {
		return map[string]any{"state": "blocked", "blockers": blockers}, nil
	}
	if len(in.ResourceIDs) == 0 {
		return nil, himindjsonrpc.InvalidParams("resource_ids must select at least one package resource")
	}
	resourceIDs := normalizedStrings(in.ResourceIDs)
	if len(resourceIDs) != len(in.ResourceIDs) {
		return nil, himindjsonrpc.InvalidParams("resource_ids must be unique and non-empty")
	}
	if strings.TrimSpace(in.PackagePath) == "" || filepath.IsAbs(in.PackagePath) {
		return nil, himindjsonrpc.InvalidParams("package_path must be a workspace-relative path")
	}
	if len(in.PackageSHA256) != 64 {
		return nil, himindjsonrpc.InvalidParams("package_sha256 must be a SHA-256 hex digest")
	}
	if _, err := hex.DecodeString(in.PackageSHA256); err != nil {
		return nil, himindjsonrpc.InvalidParams("package_sha256 must be a SHA-256 hex digest")
	}
	packagePath, err := workspaceFile(root, in.PackagePath)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams("package_path: " + err.Error())
	}
	if !strings.EqualFold(filepath.Ext(packagePath), ".hmpack") {
		return nil, himindjsonrpc.InvalidParams("package_path must end with .hmpack")
	}
	relativePath, err := filepath.Rel(root, packagePath)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams("package_path must stay inside workspace_root")
	}
	canonicalPackagePath := filepath.ToSlash(relativePath)
	bindingPath, err := reusableAssetPayloadBindingPath(root, asset.ID, asset.Version)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	if fileExists(bindingPath) {
		bound, boundProblem := reusableAssetPayloadForResolve(root, asset)
		if boundProblem != nil {
			return reusableAssetBlocked(*boundProblem), nil
		}
		if bound != nil && bound.PackagePath == canonicalPackagePath && strings.EqualFold(bound.PackageSHA256, in.PackageSHA256) && equalStringSlices(bound.ResourceIDs, resourceIDs) {
			return map[string]any{"state": "already_bound", "payload_state": "package_available", "binding": bound}, nil
		}
		return reusableAssetBlocked(reusableAssetProblem{
			code: "REUSABLE_ASSET_PAYLOAD_ALREADY_BOUND", path: "payload_binding",
			message: "该资产版本已绑定其他文件包；资产版本不可覆盖", action: "创建新的资产版本后再绑定其他文件包",
		}), nil
	}
	actualPackageSHA256, err := fileSHA256Stream(packagePath)
	if err != nil {
		return reusableAssetBlocked(reusableAssetProblem{
			code: "REUSABLE_ASSET_PAYLOAD_PACKAGE_UNAVAILABLE", path: "package_path",
			message: "资产包无法读取", action: "检查工作区内的 .hmpack 文件",
		}), nil
	}
	if !strings.EqualFold(actualPackageSHA256, in.PackageSHA256) {
		return reusableAssetBlocked(reusableAssetProblem{
			code: "REUSABLE_ASSET_PAYLOAD_PACKAGE_DIGEST_MISMATCH", path: "package_sha256",
			message: "资产包摘要与调用方提供的摘要不一致", action: "重新读取 asset.pack 返回的 package_sha256",
		}), nil
	}
	inspected, err := inspectAssetPackage(packagePath)
	if err != nil {
		return reusableAssetBlocked(reusableAssetProblem{
			code: "REUSABLE_ASSET_PAYLOAD_PACKAGE_INVALID", path: "package_path",
			message: "资产包文件清单或内部资源校验失败: " + err.Error(), action: "从已验证的 Asset Pack 重新生成 .hmpack",
		}), nil
	}
	resources, sourceManifests, problem := inspectReusableAssetResources(root, asset, inspected, resourceIDs)
	if problem != nil {
		return reusableAssetBlocked(*problem), nil
	}
	latestAsset, latestProblem := readReusableAsset(root, asset.ID, asset.Version)
	if latestProblem != nil || !strings.EqualFold(latestAsset.SHA256, asset.SHA256) {
		return reusableAssetBlocked(reusableAssetProblem{
			code: "REUSABLE_ASSET_PAYLOAD_ASSET_CHANGED_DURING_BIND", path: "asset.sha256",
			message: "资产记录在载荷绑定期间发生变化", action: "重新读取已批准资产并重试绑定",
		}), nil
	}
	latestPackageSHA256, err := fileSHA256Stream(packagePath)
	if err != nil || !strings.EqualFold(latestPackageSHA256, actualPackageSHA256) {
		return reusableAssetBlocked(reusableAssetProblem{
			code: "REUSABLE_ASSET_PAYLOAD_PACKAGE_CHANGED_DURING_BIND", path: "package_sha256",
			message: "文件包在载荷绑定期间发生变化", action: "重新读取 asset.pack 返回的摘要并重试绑定",
		}), nil
	}
	if blockers := reusableAssetSourceBlockers(root, latestAsset, true); len(blockers) > 0 {
		return map[string]any{"state": "blocked", "blockers": blockers}, nil
	}
	for _, source := range sourceManifests {
		manifestPath, pathErr := atelierSourceManifestPath(root, source.Ref)
		latestHash, hashErr := fileSHA256Stream(manifestPath)
		if pathErr != nil || hashErr != nil || !strings.EqualFold(latestHash, source.SHA256) {
			return reusableAssetBlocked(reusableAssetProblem{
				code: "REUSABLE_ASSET_PAYLOAD_SOURCE_CHANGED_DURING_BIND", path: "source_manifest_refs",
				message: "来源台账在载荷绑定期间发生变化", action: "重新核验来源并重试绑定",
			}), nil
		}
	}
	binding := reusableAssetPayloadBinding{
		Schema: reusableAssetPayloadBindingSchema, AssetID: asset.ID, AssetVersion: asset.Version,
		PackID: inspected.Manifest.ID, PackVersion: inspected.Manifest.Version,
		PackagePath: canonicalPackagePath, PackageSHA256: strings.ToLower(actualPackageSHA256),
		AssetSHA256: strings.ToLower(asset.SHA256),
		ResourceIDs: resourceIDs, Resources: resources, SourceManifests: sourceManifests,
		BoundBy: "user", BoundAt: now(),
	}
	binding.SHA256 = reusableAssetPayloadBindingDigest(binding)
	if err := writeImmutableJSON(bindingPath, binding); err != nil {
		if fileExists(bindingPath) {
			return reusableAssetBlocked(reusableAssetProblem{
				code: "REUSABLE_ASSET_PAYLOAD_ALREADY_BOUND", path: "payload_binding",
				message: "该资产版本已绑定文件包", action: "读取现有绑定或创建新的资产版本",
			}), nil
		}
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	return map[string]any{"state": "bound", "payload_state": "package_available", "binding": binding, "copied": false}, nil
}

func reusableAssetPayloadForResolve(root string, asset reusableAsset) (*reusableAssetPayloadBinding, *reusableAssetProblem) {
	path, err := reusableAssetPayloadBindingPath(root, asset.ID, asset.Version)
	if err != nil {
		return nil, &reusableAssetProblem{code: "REUSABLE_ASSET_PAYLOAD_PATH_INVALID", path: "payload_binding", message: "资产载荷绑定路径无效", action: "检查资产 ID 和版本"}
	}
	var binding reusableAssetPayloadBinding
	if err := readJSON(path, &binding); err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, &reusableAssetProblem{code: "REUSABLE_ASSET_PAYLOAD_BINDING_INVALID", path: "payload_binding", message: "资产载荷绑定无法读取", action: "从已审查的 Asset Pack 重新绑定"}
	}
	if binding.Schema != reusableAssetPayloadBindingSchema || binding.AssetID != asset.ID || binding.AssetVersion != asset.Version {
		return nil, &reusableAssetProblem{code: "REUSABLE_ASSET_PAYLOAD_BINDING_IDENTITY_MISMATCH", path: "payload_binding", message: "载荷绑定与资产 ID 或版本不匹配", action: "检查不可变载荷绑定记录"}
	}
	if !strings.EqualFold(binding.AssetSHA256, asset.SHA256) {
		return nil, &reusableAssetProblem{code: "REUSABLE_ASSET_PAYLOAD_ASSET_DIGEST_MISMATCH", path: "payload_binding.asset_sha256", message: "资产记录在绑定后发生变化", action: "重新审查候选并创建新的资产版本"}
	}
	if reusableAssetPayloadBindingDigest(binding) != strings.ToLower(strings.TrimSpace(binding.SHA256)) {
		return nil, &reusableAssetProblem{code: "REUSABLE_ASSET_PAYLOAD_BINDING_DIGEST_MISMATCH", path: "payload_binding.sha256", message: "载荷绑定记录摘要不匹配", action: "不要复用该绑定；从已审查记录重新绑定"}
	}
	if len(binding.ResourceIDs) == 0 || !equalStringSlices(binding.ResourceIDs, normalizedStrings(binding.ResourceIDs)) || filepath.IsAbs(binding.PackagePath) || !strings.EqualFold(filepath.Ext(binding.PackagePath), ".hmpack") {
		return nil, &reusableAssetProblem{code: "REUSABLE_ASSET_PAYLOAD_BINDING_INVALID", path: "payload_binding", message: "载荷绑定的资源清单或工作区相对路径无效", action: "从已审查的 Asset Pack 重新绑定"}
	}
	packagePath, err := workspaceFile(root, binding.PackagePath)
	if err != nil {
		return nil, &reusableAssetProblem{code: "REUSABLE_ASSET_PAYLOAD_PATH_INVALID", path: "payload_binding.package_path", message: "绑定的文件包路径越出工作区或不可用", action: "恢复工作区内的原始 .hmpack 文件"}
	}
	if !strings.EqualFold(filepath.Ext(packagePath), ".hmpack") {
		return nil, &reusableAssetProblem{code: "REUSABLE_ASSET_PAYLOAD_BINDING_INVALID", path: "payload_binding.package_path", message: "绑定文件不是 .hmpack", action: "从已审查的 Asset Pack 重新绑定"}
	}
	actualPackageSHA256, err := fileSHA256Stream(packagePath)
	if err != nil || !strings.EqualFold(actualPackageSHA256, binding.PackageSHA256) {
		return nil, &reusableAssetProblem{code: "REUSABLE_ASSET_PAYLOAD_PACKAGE_DIGEST_MISMATCH", path: "payload_binding.package_sha256", message: "绑定的 .hmpack 缺失或摘要已变化", action: "恢复原始文件包或创建新的资产版本"}
	}
	inspected, err := inspectAssetPackage(packagePath)
	if err != nil {
		return nil, &reusableAssetProblem{code: "REUSABLE_ASSET_PAYLOAD_PACKAGE_INVALID", path: "payload_binding.package_path", message: "绑定的 .hmpack 内部清单校验失败", action: "恢复原始文件包或创建新的资产版本"}
	}
	if inspected.Manifest.ID != binding.PackID || inspected.Manifest.Version != binding.PackVersion {
		return nil, &reusableAssetProblem{code: "REUSABLE_ASSET_PAYLOAD_PACK_IDENTITY_MISMATCH", path: "payload_binding.pack_id", message: "文件包 ID 或版本与绑定记录不匹配", action: "创建新的资产版本并绑定正确文件包"}
	}
	resources, sources, problem := inspectReusableAssetResources(root, asset, inspected, binding.ResourceIDs)
	if problem != nil {
		return nil, problem
	}
	if !equalBoundResources(resources, binding.Resources) || !equalBoundSources(sources, binding.SourceManifests) {
		return nil, &reusableAssetProblem{code: "REUSABLE_ASSET_PAYLOAD_BINDING_CONTENT_MISMATCH", path: "payload_binding.resources", message: "文件包资源或来源摘要与绑定记录不一致", action: "创建新的资产版本并重新绑定"}
	}
	return &binding, nil
}

func inspectReusableAssetResources(root string, asset reusableAsset, inspected inspectedAssetPackage, resourceIDs []string) ([]reusableAssetBoundResource, []reusableAssetBoundSource, *reusableAssetProblem) {
	if problem := validateReusableAssetPackContract(asset, inspected.Manifest); problem != nil {
		return nil, nil, problem
	}
	resourceByID := make(map[string]assetResource, len(inspected.Pack.Resources))
	for _, resource := range inspected.Pack.Resources {
		id := strings.TrimSpace(resource.ID)
		if id == "" || resourceByID[id].ID != "" {
			return nil, nil, &reusableAssetProblem{code: "REUSABLE_ASSET_PAYLOAD_RESOURCE_ID_INVALID", path: "asset-pack.resources[].id", message: "资产包资源 ID 缺失或重复", action: "修复 Asset Pack 资源 ID 后重新打包"}
		}
		resourceByID[id] = resource
	}
	resources := make([]reusableAssetBoundResource, 0, len(resourceIDs))
	refsSet := map[string]bool{}
	for _, id := range resourceIDs {
		resource, ok := resourceByID[id]
		if !ok {
			return nil, nil, &reusableAssetProblem{code: "REUSABLE_ASSET_PAYLOAD_RESOURCE_NOT_FOUND", path: "resource_ids", message: "文件包中没有指定资源: " + id, action: "检查资源 ID 并重新绑定"}
		}
		resourcePath, err := safeAssetPackagePath(resource.Path)
		if err != nil {
			return nil, nil, &reusableAssetProblem{code: "REUSABLE_ASSET_PAYLOAD_RESOURCE_PATH_INVALID", path: "asset-pack.resources[].path", message: "资源路径不安全: " + id, action: "修复 Asset Pack 资源路径"}
		}
		files := make([]assetPackageFile, 0)
		for path, file := range inspected.Files {
			if path == resourcePath || strings.HasPrefix(path, resourcePath+"/") {
				files = append(files, file)
			}
		}
		if len(files) == 0 {
			return nil, nil, &reusableAssetProblem{code: "REUSABLE_ASSET_PAYLOAD_RESOURCE_FILES_MISSING", path: "asset-pack.resources[].path", message: "资源路径没有对应的包内文件: " + id, action: "从有效资源路径重新打包"}
		}
		sort.Slice(files, func(i, j int) bool { return files[i].Path < files[j].Path })
		refs := normalizedStrings(resource.SourceManifestRefs)
		for _, ref := range refs {
			refsSet[ref] = true
		}
		resources = append(resources, reusableAssetBoundResource{
			ID: id, Type: resource.Type, Path: resourcePath, SourceManifestRefs: refs, Files: files,
		})
	}
	assetRefs := normalizedStrings(asset.SourceManifestRefs)
	resourceRefs := make([]string, 0, len(refsSet))
	for ref := range refsSet {
		resourceRefs = append(resourceRefs, ref)
	}
	sort.Strings(resourceRefs)
	if !equalStringSlices(assetRefs, resourceRefs) {
		return nil, nil, &reusableAssetProblem{code: "REUSABLE_ASSET_PAYLOAD_SOURCE_LINEAGE_MISMATCH", path: "asset-pack.resources[].source_manifest_refs", message: "所选资源来源与已批准资产的来源血缘不一致", action: "选择来源一致的资源，或从正确候选重新晋升"}
	}
	if blockers := reusableAssetSourceBlockers(root, asset, true); len(blockers) > 0 {
		return nil, nil, &reusableAssetProblem{code: "REUSABLE_ASSET_PAYLOAD_SOURCE_RIGHTS_BLOCKED", path: "source_manifest_refs", message: "资产来源当前不允许跨项目复用", action: "核验当前 SourceManifest 权限后重新解析"}
	}
	rightsByRef := make(map[string]assetPackageSourceRight, len(inspected.Manifest.SourceRights))
	for _, right := range inspected.Manifest.SourceRights {
		rightsByRef[right.SourceManifestRef] = right
	}
	sources := make([]reusableAssetBoundSource, 0, len(resourceRefs))
	for _, ref := range resourceRefs {
		manifestPath, err := atelierSourceManifestPath(root, ref)
		if err != nil {
			return nil, nil, &reusableAssetProblem{code: "REUSABLE_ASSET_PAYLOAD_SOURCE_UNAVAILABLE", path: "source_manifest_refs", message: "来源台账路径无效: " + ref, action: "恢复来源台账后重新绑定"}
		}
		currentHash, err := fileSHA256Stream(manifestPath)
		if err != nil {
			return nil, nil, &reusableAssetProblem{code: "REUSABLE_ASSET_PAYLOAD_SOURCE_UNAVAILABLE", path: "source_manifest_refs", message: "来源台账无法读取: " + ref, action: "恢复来源台账后重新绑定"}
		}
		right, ok := rightsByRef[ref]
		if !ok || !strings.EqualFold(right.SourceManifestSHA256, currentHash) {
			return nil, nil, &reusableAssetProblem{code: "REUSABLE_ASSET_PAYLOAD_SOURCE_SNAPSHOT_STALE", path: "package.json.source_rights", message: "文件包中的来源台账摘要已过期: " + ref, action: "按当前来源权利重新生成并绑定 .hmpack"}
		}
		sources = append(sources, reusableAssetBoundSource{Ref: ref, SHA256: currentHash})
	}
	sort.Slice(resources, func(i, j int) bool { return resources[i].ID < resources[j].ID })
	return resources, sources, nil
}

func validateReusableAssetPackContract(asset reusableAsset, manifest assetPackageManifest) *reusableAssetProblem {
	packID, packVersion, problem := reusableAssetPackContractFields(asset.Contract)
	if problem != nil {
		return problem
	}
	if packID == "" && packVersion == "" {
		return nil
	}
	if packID != manifest.ID || packVersion != manifest.Version {
		return &reusableAssetProblem{
			code: "REUSABLE_ASSET_PACK_CONTRACT_IDENTITY_MISMATCH", path: "contract",
			message: "资产 contract 的 Asset Pack ID 或版本与文件包清单不一致", action: "绑定 contract 对应的 .hmpack，或创建新的资产版本",
		}
	}
	return nil
}

func reusableAssetPackContractFields(contract map[string]any) (string, string, *reusableAssetProblem) {
	schema := strings.TrimSpace(asString(contract["schema"]))
	_, hasPackID := contract["pack_id"]
	if schema != reusableAssetPackContractSchema {
		if hasPackID {
			return "", "", &reusableAssetProblem{
				code: "REUSABLE_ASSET_PACK_CONTRACT_INVALID", path: "contract",
				message: "Asset Pack contract 的 schema 与 pack_id 不一致", action: "使用 himind.asset-pack.v1，或移除错误的 Pack 字段",
			}
		}
		return "", "", nil
	}
	packID := asString(contract["pack_id"])
	packVersion := asString(contract["version"])
	if !assetPackIDPattern.MatchString(packID) || !assetPackVersionPattern.MatchString(packVersion) {
		return "", "", &reusableAssetProblem{
			code: "REUSABLE_ASSET_PACK_CONTRACT_INVALID", path: "contract",
			message: "Asset Pack contract 必须提供有效的 pack_id 和 version", action: "补齐有效的 Asset Pack 身份或创建新的资产版本",
		}
	}
	return packID, packVersion, nil
}

func inspectAssetPackage(packagePath string) (inspectedAssetPackage, error) {
	var inspected inspectedAssetPackage
	archive, err := zip.OpenReader(packagePath)
	if err != nil {
		return inspected, fmt.Errorf("open package: %w", err)
	}
	defer archive.Close()
	manifest, err := readAssetPackageManifest(archive)
	if err != nil {
		return inspected, err
	}
	entries := make(map[string]*zip.File, len(archive.File))
	for _, entry := range archive.File {
		if entry.FileInfo().IsDir() {
			continue
		}
		clean, err := safeAssetPackagePath(entry.Name)
		if err != nil {
			return inspected, err
		}
		if _, exists := entries[clean]; exists {
			return inspected, fmt.Errorf("duplicate package entry: %s", clean)
		}
		entries[clean] = entry
	}
	declared := map[string]bool{assetPackageManifestName: true}
	files := make(map[string]assetPackageFile, len(manifest.Files))
	for _, file := range manifest.Files {
		clean, err := safeAssetPackagePath(file.Path)
		if err != nil {
			return inspected, err
		}
		entry, exists := entries[clean]
		if !exists {
			return inspected, fmt.Errorf("package entry missing: %s", clean)
		}
		if entry.FileInfo().IsDir() {
			return inspected, fmt.Errorf("package entry is a directory: %s", clean)
		}
		hash, size, err := hashAssetPackageEntry(entry)
		if err != nil {
			return inspected, err
		}
		if size != file.Size || !strings.EqualFold(hash, file.SHA256) {
			return inspected, fmt.Errorf("integrity mismatch: %s", clean)
		}
		declared[clean] = true
		files[clean] = file
	}
	for name := range entries {
		if !declared[name] {
			return inspected, fmt.Errorf("package contains undeclared entry: %s", name)
		}
	}
	packEntry, exists := entries[assetPackManifestName]
	if !exists {
		return inspected, fmt.Errorf("package is missing %s", assetPackManifestName)
	}
	packRaw, err := readAssetPackageEntry(packEntry, 8*1024*1024)
	if err != nil {
		return inspected, err
	}
	var pack assetPack
	if err := json.Unmarshal(packRaw, &pack); err != nil {
		return inspected, fmt.Errorf("parse %s: %w", assetPackManifestName, err)
	}
	if pack.ID != manifest.ID || pack.Version != manifest.Version {
		return inspected, fmt.Errorf("asset-pack.json identity does not match package manifest")
	}
	if err := validateAssetPackageSourceRights(manifest, sourceManifestRefsFromAssetPack(pack)); err != nil {
		return inspected, err
	}
	inspected = inspectedAssetPackage{Manifest: manifest, Pack: pack, Files: files}
	return inspected, nil
}

func hashAssetPackageEntry(entry *zip.File) (string, int64, error) {
	reader, err := entry.Open()
	if err != nil {
		return "", 0, err
	}
	defer reader.Close()
	hash := sha256.New()
	size, err := io.Copy(hash, reader)
	if err != nil {
		return "", size, err
	}
	return hex.EncodeToString(hash.Sum(nil)), size, nil
}

func readAssetPackageEntry(entry *zip.File, maxBytes int64) ([]byte, error) {
	if entry.UncompressedSize64 > uint64(maxBytes) {
		return nil, fmt.Errorf("package entry is too large: %s", entry.Name)
	}
	reader, err := entry.Open()
	if err != nil {
		return nil, err
	}
	defer reader.Close()
	raw, err := io.ReadAll(io.LimitReader(reader, maxBytes+1))
	if err != nil {
		return nil, err
	}
	if int64(len(raw)) > maxBytes {
		return nil, fmt.Errorf("package entry is too large: %s", entry.Name)
	}
	return raw, nil
}

func fileSHA256Stream(path string) (string, error) {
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

func reusableAssetPayloadBindingPath(root, assetID, version string) (string, error) {
	assetPath, err := reusableAssetFile(root, assetID, version)
	if err != nil {
		return "", err
	}
	return workspaceFile(root, filepath.ToSlash(filepath.Join(filepath.Dir(assetPath), "payload-binding.json")))
}

func reusableAssetPayloadBindingDigest(binding reusableAssetPayloadBinding) string {
	binding.SHA256 = ""
	raw, _ := json.Marshal(binding)
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func writeImmutableJSON(path string, value any) error {
	raw, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
	if err != nil {
		return err
	}
	if _, err := file.Write(append(raw, '\n')); err != nil {
		_ = file.Close()
		_ = os.Remove(path)
		return err
	}
	if err := file.Close(); err != nil {
		_ = os.Remove(path)
		return err
	}
	return nil
}

func normalizedStrings(values []string) []string {
	seen := map[string]bool{}
	result := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		result = append(result, value)
	}
	sort.Strings(result)
	return result
}

func equalStringSlices(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func equalBoundResources(a, b []reusableAssetBoundResource) bool {
	left, _ := json.Marshal(a)
	right, _ := json.Marshal(b)
	return string(left) == string(right)
}

func equalBoundSources(a, b []reusableAssetBoundSource) bool {
	if len(a) == 0 && len(b) == 0 {
		return true
	}
	left, _ := json.Marshal(a)
	right, _ := json.Marshal(b)
	return string(left) == string(right)
}
