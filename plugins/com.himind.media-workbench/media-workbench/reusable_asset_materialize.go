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
	"time"

	"himind-plugin/media-workbench/internal/himindjsonrpc"
)

const reusableAssetUseRecordSchema = "himind.reusable-asset-use.v1"

type reusableAssetUseRecord struct {
	Schema          string                     `json:"schema"`
	ProjectID       string                     `json:"project_id"`
	SourceProjectID string                     `json:"source_project_id"`
	Scope           string                     `json:"scope"`
	AssetID         string                     `json:"asset_id"`
	AssetVersion    string                     `json:"asset_version"`
	AssetSHA256     string                     `json:"asset_sha256"`
	BindingSHA256   string                     `json:"binding_sha256"`
	PackID          string                     `json:"pack_id"`
	PackVersion     string                     `json:"pack_version"`
	PackageSHA256   string                     `json:"package_sha256"`
	SourceManifests []reusableAssetBoundSource `json:"source_manifests,omitempty"`
	Resources       []reusableAssetUseResource `json:"resources"`
	MaterializedAt  string                     `json:"materialized_at"`
	SHA256          string                     `json:"sha256"`
}

type reusableAssetUseResource struct {
	ID          string                 `json:"id"`
	Type        string                 `json:"type"`
	PackagePath string                 `json:"package_path"`
	Path        string                 `json:"path"`
	Files       []reusableAssetUseFile `json:"files"`
}

type reusableAssetUseFile struct {
	PackagePath string `json:"package_path"`
	Path        string `json:"path"`
	Size        int64  `json:"size"`
	SHA256      string `json:"sha256"`
}

func reusableAssetMaterialize(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	assetID, version, projectID := strings.TrimSpace(in.AssetID), strings.TrimSpace(in.Version), strings.TrimSpace(in.ProjectID)
	if !idPattern.MatchString(assetID) || !reusableAssetVersionPattern.MatchString(version) || !idPattern.MatchString(projectID) {
		return nil, himindjsonrpc.InvalidParams("asset_id, version and project_id are required and must be safe identifiers")
	}
	if _, err := loadProject(root, projectID); err != nil {
		return nil, himindjsonrpc.InvalidParams("project not found: " + projectID)
	}

	resolvedValue, rpcErr := reusableAssetResolve(requestInput{
		WorkspaceRoot: root, ProjectID: projectID, AssetID: assetID, Version: version,
	})
	if rpcErr != nil {
		return nil, rpcErr
	}
	resolved, ok := resolvedValue.(map[string]any)
	if !ok {
		return nil, himindjsonrpc.InternalError("unexpected reusable asset resolution response")
	}
	if resolved["state"] != "resolved" {
		return resolved, nil
	}
	asset, ok := resolved["asset"].(reusableAsset)
	if !ok {
		return nil, himindjsonrpc.InternalError("reusable asset resolution omitted its asset record")
	}
	binding, ok := resolved["payload"].(*reusableAssetPayloadBinding)
	if !ok || binding == nil || resolved["payload_state"] != "package_available" {
		return reusableAssetBlocked(reusableAssetProblem{
			code: "REUSABLE_ASSET_PAYLOAD_NOT_BOUND", path: "payload_binding",
			message: "已批准资产没有可验证的文件载荷绑定", action: "先显式绑定已审查的 .hmpack 资源",
		}), nil
	}

	record, err := reusableAssetUseRecordFor(asset, *binding, projectID, asString(resolved["scope"]))
	if err != nil {
		return reusableAssetBlocked(reusableAssetProblem{
			code: "REUSABLE_ASSET_PAYLOAD_INVALID_FOR_PROJECT", path: "payload.resources",
			message: "绑定资源不能安全映射到项目目录: " + err.Error(), action: "检查资源 ID 与包内路径后重新绑定",
		}), nil
	}
	targetDir, targetRel, err := reusableAssetUseDirectory(root, projectID, assetID, version)
	if err != nil {
		return reusableAssetBlocked(reusableAssetProblem{
			code: "REUSABLE_ASSET_PROJECT_PATH_INVALID", path: "project_id",
			message: "项目资产目录路径无效或经过符号链接", action: "检查项目元数据目录并重试",
		}), nil
	}
	if result, exists := existingReusableAssetUse(targetDir, targetRel, record); exists {
		return result, nil
	}

	targetParent := filepath.Dir(targetDir)
	createdDirs, err := ensureWorkspaceDirectories(root, targetParent)
	if err != nil {
		return nil, himindjsonrpc.InternalError("cannot prepare project asset directory: " + err.Error())
	}
	committed := false
	defer func() {
		if !committed {
			removeEmptyDirectories(createdDirs)
		}
	}()
	stageDir, err := os.MkdirTemp(targetParent, ".reusable-asset-stage-")
	if err != nil {
		return nil, himindjsonrpc.InternalError("cannot create project asset staging directory: " + err.Error())
	}
	defer os.RemoveAll(stageDir)

	if err := copyBoundReusableAssetFiles(root, *binding, stageDir, record); err != nil {
		return nil, himindjsonrpc.InternalError("cannot stage reusable asset: " + err.Error())
	}
	record.SHA256 = reusableAssetUseRecordDigest(record)
	if err := writeImmutableJSON(filepath.Join(stageDir, "use.json"), record); err != nil {
		return nil, himindjsonrpc.InternalError("cannot write reusable asset use record: " + err.Error())
	}
	if err := validateReusableAssetUseDirectory(stageDir, record); err != nil {
		return nil, himindjsonrpc.InternalError("staged reusable asset failed verification: " + err.Error())
	}
	if err := verifyReusableAssetStillCurrent(root, asset, *binding, projectID, record); err != nil {
		return reusableAssetBlocked(reusableAssetProblem{
			code: "REUSABLE_ASSET_CHANGED_DURING_MATERIALIZATION", path: "asset_or_source",
			message: "资产、文件包或来源权利在物化期间发生变化", action: "重新解析资产并确认当前来源权限后重试",
		}), nil
	}
	if result, exists := existingReusableAssetUse(targetDir, targetRel, record); exists {
		return result, nil
	}
	if err := os.Rename(stageDir, targetDir); err != nil {
		if result, exists := existingReusableAssetUse(targetDir, targetRel, record); exists {
			return result, nil
		}
		return nil, himindjsonrpc.InternalError("cannot commit project reusable asset: " + err.Error())
	}
	committed = true
	return map[string]any{
		"state": "materialized", "project_id": projectID, "asset_id": assetID,
		"version": version, "materialized_path": targetRel, "use_record": record,
	}, nil
}

func reusableAssetUses(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	projectID := strings.TrimSpace(in.ProjectID)
	if !idPattern.MatchString(projectID) {
		return nil, himindjsonrpc.InvalidParams("project_id is required")
	}
	if _, err := loadProject(root, projectID); err != nil {
		return nil, himindjsonrpc.InvalidParams("project not found: " + projectID)
	}
	base := filepath.Join(root, metadataDir, projectDir, projectID, "reusable-assets")
	base, err = physicalWorkspacePath(root, base)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams("project asset path is invalid")
	}
	entries, err := os.ReadDir(base)
	if os.IsNotExist(err) {
		return map[string]any{"project_id": projectID, "items": []any{}, "total": 0}, nil
	}
	if err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	items := make([]any, 0)
	for _, assetEntry := range entries {
		if !assetEntry.IsDir() || !idPattern.MatchString(assetEntry.Name()) {
			continue
		}
		assetDir := filepath.Join(base, assetEntry.Name())
		versions, readErr := os.ReadDir(assetDir)
		if readErr != nil {
			items = append(items, map[string]any{"state": "blocked", "asset_id": assetEntry.Name(), "error": "asset use directory cannot be read"})
			continue
		}
		for _, versionEntry := range versions {
			if !versionEntry.IsDir() || !reusableAssetVersionPattern.MatchString(versionEntry.Name()) {
				continue
			}
			useDir := filepath.Join(assetDir, versionEntry.Name())
			record, err := readReusableAssetUseRecord(filepath.Join(useDir, "use.json"))
			if err != nil {
				items = append(items, map[string]any{
					"state": "blocked", "asset_id": assetEntry.Name(), "asset_version": versionEntry.Name(),
					"error": "project asset use record is missing or unreadable",
				})
				continue
			}
			if record.ProjectID != projectID || record.AssetID != assetEntry.Name() || record.AssetVersion != versionEntry.Name() || validateReusableAssetUseDirectory(useDir, record) != nil {
				items = append(items, map[string]any{
					"state": "blocked", "asset_id": assetEntry.Name(), "asset_version": versionEntry.Name(),
					"error": "project asset use record or materialized files failed integrity verification",
				})
				continue
			}
			items = append(items, map[string]any{"state": "verified", "record": record})
		}
	}
	return map[string]any{"project_id": projectID, "items": items, "total": len(items)}, nil
}

func reusableAssetUseRecordFor(asset reusableAsset, binding reusableAssetPayloadBinding, projectID, scope string) (reusableAssetUseRecord, error) {
	record := reusableAssetUseRecord{
		Schema: reusableAssetUseRecordSchema, ProjectID: projectID, SourceProjectID: asset.SourceProjectID,
		Scope: scope, AssetID: asset.ID, AssetVersion: asset.Version, AssetSHA256: strings.ToLower(asset.SHA256),
		BindingSHA256: strings.ToLower(binding.SHA256), PackID: binding.PackID, PackVersion: binding.PackVersion,
		PackageSHA256: strings.ToLower(binding.PackageSHA256), SourceManifests: append([]reusableAssetBoundSource(nil), binding.SourceManifests...),
		MaterializedAt: now(),
	}
	seenPaths := map[string]bool{}
	for _, bound := range binding.Resources {
		if !idPattern.MatchString(bound.ID) {
			return record, fmt.Errorf("unsafe resource ID %q", bound.ID)
		}
		packageResourcePath, err := safeAssetPackagePath(bound.Path)
		if err != nil {
			return record, err
		}
		resource := reusableAssetUseResource{
			ID: bound.ID, Type: bound.Type, PackagePath: packageResourcePath,
			Path: filepath.ToSlash(filepath.Join("resources", bound.ID)),
		}
		for _, file := range bound.Files {
			packageFilePath, err := safeAssetPackagePath(file.Path)
			if err != nil {
				return record, err
			}
			relative, err := assetFileRelativeToResource(packageResourcePath, packageFilePath)
			if err != nil {
				return record, err
			}
			targetPath := filepath.ToSlash(filepath.Join(resource.Path, filepath.FromSlash(relative)))
			if seenPaths[targetPath] {
				return record, fmt.Errorf("two resources map to the same target path %q", targetPath)
			}
			seenPaths[targetPath] = true
			resource.Files = append(resource.Files, reusableAssetUseFile{
				PackagePath: packageFilePath, Path: targetPath, Size: file.Size, SHA256: strings.ToLower(file.SHA256),
			})
		}
		if len(resource.Files) == 0 {
			return record, fmt.Errorf("resource %q has no bound files", bound.ID)
		}
		sort.Slice(resource.Files, func(i, j int) bool { return resource.Files[i].PackagePath < resource.Files[j].PackagePath })
		record.Resources = append(record.Resources, resource)
	}
	if len(record.Resources) == 0 {
		return record, fmt.Errorf("payload binding selects no resources")
	}
	sort.Slice(record.Resources, func(i, j int) bool { return record.Resources[i].ID < record.Resources[j].ID })
	sort.Slice(record.SourceManifests, func(i, j int) bool { return record.SourceManifests[i].Ref < record.SourceManifests[j].Ref })
	return record, nil
}

func assetFileRelativeToResource(resourcePath, filePath string) (string, error) {
	if filePath == resourcePath {
		return filepath.Base(filepath.FromSlash(resourcePath)), nil
	}
	prefix := strings.TrimSuffix(resourcePath, "/") + "/"
	if !strings.HasPrefix(filePath, prefix) {
		return "", fmt.Errorf("package file %q is outside resource %q", filePath, resourcePath)
	}
	relative := strings.TrimPrefix(filePath, prefix)
	if _, err := safeAssetPackagePath(relative); err != nil {
		return "", err
	}
	return relative, nil
}

func reusableAssetUseDirectory(root, projectID, assetID, version string) (string, string, error) {
	if !idPattern.MatchString(projectID) || !idPattern.MatchString(assetID) || !reusableAssetVersionPattern.MatchString(version) {
		return "", "", os.ErrInvalid
	}
	relative := filepath.ToSlash(filepath.Join(metadataDir, projectDir, projectID, "reusable-assets", assetID, version))
	path, err := physicalWorkspacePath(root, filepath.Join(root, filepath.FromSlash(relative)))
	return path, relative, err
}

func physicalWorkspacePath(root, path string) (string, error) {
	rootAbs, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}
	rootPhysical, err := filepath.EvalSymlinks(rootAbs)
	if err != nil {
		return "", err
	}
	pathAbs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	rel, err := filepath.Rel(rootAbs, pathAbs)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return "", fmt.Errorf("path escapes workspace")
	}
	physical := filepath.Join(rootPhysical, rel)
	current := rootPhysical
	for _, part := range strings.Split(rel, string(filepath.Separator)) {
		if part == "." || part == "" {
			continue
		}
		current = filepath.Join(current, part)
		info, statErr := os.Lstat(current)
		if os.IsNotExist(statErr) {
			break
		}
		if statErr != nil {
			return "", statErr
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return "", fmt.Errorf("symbolic links are not allowed in project asset paths")
		}
		resolved, resolveErr := filepath.EvalSymlinks(current)
		if resolveErr != nil || !workspaceContains(rootPhysical, resolved) {
			return "", fmt.Errorf("path escapes workspace")
		}
	}
	return physical, nil
}

func workspaceContains(root, path string) bool {
	rel, err := filepath.Rel(root, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}

func ensureWorkspaceDirectories(root, path string) ([]string, error) {
	physical, err := physicalWorkspacePath(root, path)
	if err != nil {
		return nil, err
	}
	rootPhysical, err := filepath.EvalSymlinks(root)
	if err != nil {
		return nil, err
	}
	rel, err := filepath.Rel(rootPhysical, physical)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return nil, fmt.Errorf("directory escapes workspace")
	}
	created := make([]string, 0)
	current := rootPhysical
	for _, part := range strings.Split(rel, string(filepath.Separator)) {
		if part == "." || part == "" {
			continue
		}
		current = filepath.Join(current, part)
		info, statErr := os.Lstat(current)
		if os.IsNotExist(statErr) {
			if err := os.Mkdir(current, 0755); err != nil {
				removeEmptyDirectories(created)
				return nil, err
			}
			created = append(created, current)
			continue
		}
		if statErr != nil || info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
			removeEmptyDirectories(created)
			return nil, fmt.Errorf("directory component is not a safe directory: %s", current)
		}
	}
	return created, nil
}

func removeEmptyDirectories(paths []string) {
	for i := len(paths) - 1; i >= 0; i-- {
		_ = os.Remove(paths[i])
	}
}

func copyBoundReusableAssetFiles(root string, binding reusableAssetPayloadBinding, stageDir string, record reusableAssetUseRecord) error {
	packagePath, err := workspaceFile(root, binding.PackagePath)
	if err != nil {
		return err
	}
	archive, err := zip.OpenReader(packagePath)
	if err != nil {
		return err
	}
	defer archive.Close()
	entries := make(map[string]*zip.File, len(archive.File))
	for _, entry := range archive.File {
		if entry.FileInfo().IsDir() {
			continue
		}
		name, err := safeAssetPackagePath(entry.Name)
		if err != nil {
			return err
		}
		if entries[name] != nil {
			return fmt.Errorf("duplicate package entry: %s", name)
		}
		entries[name] = entry
	}
	var total int64
	for _, resource := range record.Resources {
		for _, file := range resource.Files {
			entry := entries[file.PackagePath]
			if entry == nil {
				return fmt.Errorf("bound package entry is missing: %s", file.PackagePath)
			}
			targetRel, err := safeAssetPackagePath(file.Path)
			if err != nil || !strings.HasPrefix(targetRel, resource.Path+"/") {
				return fmt.Errorf("unsafe materialized resource path: %s", file.Path)
			}
			target := filepath.Join(stageDir, filepath.FromSlash(targetRel))
			if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
				return err
			}
			input, err := entry.Open()
			if err != nil {
				return err
			}
			output, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
			if err != nil {
				_ = input.Close()
				return err
			}
			hash := sha256.New()
			size, copyErr := io.Copy(io.MultiWriter(output, hash), input)
			inputCloseErr := input.Close()
			outputCloseErr := output.Close()
			if copyErr != nil {
				return copyErr
			}
			if inputCloseErr != nil {
				return inputCloseErr
			}
			if outputCloseErr != nil {
				return outputCloseErr
			}
			if size != file.Size || !strings.EqualFold(hex.EncodeToString(hash.Sum(nil)), file.SHA256) {
				return fmt.Errorf("materialized file digest mismatch: %s", file.PackagePath)
			}
			total += size
		}
	}
	if total == 0 {
		return fmt.Errorf("bound resources contain no files")
	}
	actualPackageHash, err := fileSHA256Stream(packagePath)
	if err != nil || !strings.EqualFold(actualPackageHash, binding.PackageSHA256) {
		return fmt.Errorf("package changed while materializing")
	}
	return nil
}

func verifyReusableAssetStillCurrent(root string, original reusableAsset, binding reusableAssetPayloadBinding, projectID string, expected reusableAssetUseRecord) error {
	value, rpcErr := reusableAssetResolve(requestInput{
		WorkspaceRoot: root, ProjectID: projectID, AssetID: original.ID, Version: original.Version,
	})
	if rpcErr != nil {
		return fmt.Errorf("asset revalidation failed: %s", rpcErr.Message)
	}
	resolved, ok := value.(map[string]any)
	if !ok || resolved["state"] != "resolved" {
		return fmt.Errorf("asset resolution or current rights no longer pass")
	}
	latestAsset, ok := resolved["asset"].(reusableAsset)
	if !ok || !strings.EqualFold(latestAsset.SHA256, original.SHA256) {
		return fmt.Errorf("asset changed")
	}
	latestBinding, ok := resolved["payload"].(*reusableAssetPayloadBinding)
	if !ok || latestBinding == nil || !strings.EqualFold(latestBinding.SHA256, binding.SHA256) {
		return fmt.Errorf("payload binding changed")
	}
	latest, err := reusableAssetUseRecordFor(latestAsset, *latestBinding, projectID, asString(resolved["scope"]))
	if err != nil || !reusableAssetUseRecordsEqual(latest, expected) {
		return fmt.Errorf("asset use facts changed")
	}
	return nil
}

func existingReusableAssetUse(targetDir, targetRel string, expected reusableAssetUseRecord) (any, bool) {
	info, err := os.Lstat(targetDir)
	if os.IsNotExist(err) {
		return nil, false
	}
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return reusableAssetMaterializeConflict(targetRel), true
	}
	existing, err := readReusableAssetUseRecord(filepath.Join(targetDir, "use.json"))
	if err != nil || !reusableAssetUseRecordsEqual(existing, expected) {
		return reusableAssetMaterializeConflict(targetRel), true
	}
	if err := validateReusableAssetUseDirectory(targetDir, existing); err != nil {
		return reusableAssetMaterializeConflict(targetRel), true
	}
	return map[string]any{
		"state": "already_materialized", "project_id": expected.ProjectID,
		"asset_id": expected.AssetID, "version": expected.AssetVersion,
		"materialized_path": targetRel, "use_record": existing,
	}, true
}

func reusableAssetMaterializeConflict(targetRel string) any {
	return reusableAssetBlocked(reusableAssetProblem{
		code: "REUSABLE_ASSET_PROJECT_TARGET_CONFLICT", path: targetRel,
		message: "项目目标目录已存在且与该资产版本不完全一致，未覆盖任何文件",
		action:  "检查现有文件；需要不同内容时使用新的资产版本",
	})
}

func reusableAssetUseRecordDigest(record reusableAssetUseRecord) string {
	record.SHA256 = ""
	raw, _ := json.Marshal(record)
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func reusableAssetUseRecordsEqual(left, right reusableAssetUseRecord) bool {
	left.MaterializedAt, right.MaterializedAt = "", ""
	left.SHA256, right.SHA256 = "", ""
	a, _ := json.Marshal(left)
	b, _ := json.Marshal(right)
	return string(a) == string(b)
}

func readReusableAssetUseRecord(path string) (reusableAssetUseRecord, error) {
	var record reusableAssetUseRecord
	file, err := os.Open(path)
	if err != nil {
		return record, err
	}
	defer file.Close()

	decoder := json.NewDecoder(file)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&record); err != nil {
		return record, err
	}
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		if err == nil {
			return record, fmt.Errorf("use record contains multiple JSON values")
		}
		return record, err
	}
	return record, nil
}

func validateReusableAssetUseDirectory(dir string, record reusableAssetUseRecord) error {
	if record.Schema != reusableAssetUseRecordSchema || !idPattern.MatchString(record.ProjectID) || !idPattern.MatchString(record.AssetID) || !reusableAssetVersionPattern.MatchString(record.AssetVersion) ||
		!idPattern.MatchString(record.SourceProjectID) || record.Scope != "same_project" && record.Scope != "cross_project" ||
		(record.Scope == "same_project") != (record.ProjectID == record.SourceProjectID) ||
		!validReusableAssetUseSHA256(record.AssetSHA256) || !validReusableAssetUseSHA256(record.BindingSHA256) || !validReusableAssetUseSHA256(record.PackageSHA256) ||
		!assetPackIDPattern.MatchString(record.PackID) || !assetPackVersionPattern.MatchString(record.PackVersion) || len(record.Resources) == 0 ||
		!strings.EqualFold(reusableAssetUseRecordDigest(record), record.SHA256) {
		return fmt.Errorf("use record identity or digest is invalid")
	}
	if _, err := time.Parse(time.RFC3339, record.MaterializedAt); err != nil {
		return fmt.Errorf("use record timestamp is invalid")
	}
	usePath := filepath.Join(dir, "use.json")
	useInfo, err := os.Lstat(usePath)
	if err != nil || !useInfo.Mode().IsRegular() || useInfo.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("use record file is missing or not regular")
	}
	persisted, err := readReusableAssetUseRecord(usePath)
	if err != nil || !reusableAssetUseRecordsEqual(persisted, record) || !strings.EqualFold(persisted.SHA256, record.SHA256) {
		return fmt.Errorf("persisted use record does not match")
	}
	expected := map[string]reusableAssetUseFile{}
	resourceIDs := map[string]bool{}
	for _, resource := range record.Resources {
		packageResourcePath, pathErr := safeAssetPackagePath(resource.PackagePath)
		wantResourcePath := filepath.ToSlash(filepath.Join("resources", resource.ID))
		if !idPattern.MatchString(resource.ID) || resourceIDs[resource.ID] || resource.Type == "" || pathErr != nil || packageResourcePath != resource.PackagePath || resource.Path != wantResourcePath || len(resource.Files) == 0 {
			return fmt.Errorf("resource record is invalid")
		}
		resourceIDs[resource.ID] = true
		for _, file := range resource.Files {
			clean, pathErr := safeAssetPackagePath(file.Path)
			packageFilePath, packagePathErr := safeAssetPackagePath(file.PackagePath)
			relative, relationErr := assetFileRelativeToResource(resource.PackagePath, packageFilePath)
			wantPath := ""
			if relationErr == nil {
				wantPath = filepath.ToSlash(filepath.Join(resource.Path, filepath.FromSlash(relative)))
			}
			if pathErr != nil || clean != file.Path || !strings.HasPrefix(clean, resource.Path+"/") || packagePathErr != nil || packageFilePath != file.PackagePath || relationErr != nil || file.Path != wantPath || !validReusableAssetUseSHA256(file.SHA256) {
				return fmt.Errorf("materialized file record is invalid")
			}
			if expected[file.Path].Path != "" {
				return fmt.Errorf("materialized file record is duplicated or has an invalid digest")
			}
			expected[file.Path] = file
		}
	}
	seenSources := map[string]bool{}
	for _, source := range record.SourceManifests {
		if strings.TrimSpace(source.Ref) == "" || seenSources[source.Ref] || !validReusableAssetUseSHA256(source.SHA256) {
			return fmt.Errorf("source manifest record is invalid")
		}
		seenSources[source.Ref] = true
	}
	seen := map[string]bool{}
	err = filepath.WalkDir(dir, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if path == dir || entry.IsDir() {
			return nil
		}
		if entry.Type()&os.ModeSymlink != 0 {
			return fmt.Errorf("symbolic link found in materialized asset")
		}
		relative, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		relative = filepath.ToSlash(relative)
		if relative == "use.json" {
			return nil
		}
		file, ok := expected[relative]
		if !ok {
			return fmt.Errorf("unexpected project asset file: %s", relative)
		}
		info, err := entry.Info()
		if err != nil || !info.Mode().IsRegular() || info.Size() != file.Size {
			return fmt.Errorf("materialized file size or type mismatch: %s", relative)
		}
		hash, err := fileSHA256Stream(path)
		if err != nil || !strings.EqualFold(hash, file.SHA256) {
			return fmt.Errorf("materialized file digest mismatch: %s", relative)
		}
		seen[relative] = true
		return nil
	})
	if err != nil {
		return err
	}
	if len(seen) != len(expected) {
		return fmt.Errorf("one or more materialized files are missing")
	}
	return nil
}

func validReusableAssetUseSHA256(value string) bool {
	if len(value) != 64 {
		return false
	}
	_, err := hex.DecodeString(value)
	return err == nil
}
