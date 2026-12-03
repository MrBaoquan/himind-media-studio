package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"himind-plugin/media-workbench/internal/himindjsonrpc"
)

type shotResourceLinkRecord struct {
	Schema            string `json:"schema"`
	AssetID           string `json:"asset_id"`
	AssetVersion      string `json:"asset_version"`
	AssetDigestSHA256 string `json:"asset_digest_sha256"`
	PackID            string `json:"pack_id"`
	PackVersion       string `json:"pack_version"`
	PackagePath       string `json:"package_path"`
	PackageSHA256     string `json:"package_sha256"`
	ResourceID        string `json:"resource_id"`
	ProjectID         string `json:"project_id"`
	UseRecordSHA256   string `json:"use_record_sha256"`
	MaterializedPath  string `json:"materialized_path"`
	FilePath          string `json:"file_path"`
	FileSHA256        string `json:"file_sha256"`
	FileSizeBytes     int64  `json:"file_size_bytes"`
	FileKind          string `json:"file_kind"`
	CreativeID        string `json:"creative_id"`
	ShotID            string `json:"shot_id"`
	AttachmentID      string `json:"attachment_id"`
	CreatedAt         string `json:"created_at"`
	ConfirmedBy       string `json:"confirmed_by"`
}

func readAndValidateReusableAssetUseRecord(root, projectID, assetID, version string) (reusableAssetUseRecord, string, error) {
	path, err := reusableAssetUseDirectoryPath(root, projectID, assetID, version)
	if err != nil {
		return reusableAssetUseRecord{}, "", fmt.Errorf("project asset path is invalid: %w", err)
	}
	record, readErr := readReusableAssetUseRecord(filepath.Join(path, "use.json"))
	if readErr != nil {
		return reusableAssetUseRecord{}, "", fmt.Errorf("use record invalid or missing: %w", readErr)
	}
	dirErr := validateReusableAssetUseDirectory(path, record)
	if dirErr != nil {
		return reusableAssetUseRecord{}, "", fmt.Errorf("project asset use record invalid: %w", dirErr)
	}
	sum := reusableAssetUseRecordDigest(record)
	return record, sum, nil
}

func findReusableAssetBoundResource(binding *reusableAssetPayloadBinding, resourceID string) (reusableAssetBoundResource, bool) {
	if binding == nil {
		return reusableAssetBoundResource{}, false
	}
	for _, resource := range binding.Resources {
		if strings.EqualFold(strings.TrimSpace(resource.ID), strings.TrimSpace(resourceID)) {
			return resource, true
		}
	}
	return reusableAssetBoundResource{}, false
}

func pickShotResourceFile(resource reusableAssetBoundResource) *assetPackageFile {
	for _, file := range resource.Files {
		if shotResourceKind(file.Path) == "" {
			continue
		}
		copy := file
		return &copy
	}
	return nil
}

func shotResourceKind(path string) string {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".png", ".jpg", ".jpeg", ".webp", ".gif", ".svg":
		return "image"
	case ".mp4", ".webm", ".mov":
		return "video"
	default:
		return ""
	}
}

func containsShotResourceAttachment(shot map[string]any, assetID, version, resourceID, useRecordSum string) bool {
	return findShotResourceAttachment(shot, assetID, version, resourceID, useRecordSum) != nil
}

func findShotResourceAttachment(shot map[string]any, assetID, version, resourceID, useRecordSum string) map[string]any {
	for _, item := range asMapSlice(shot["takes"]) {
		manifest := asMap(item["generation_manifest"])
		if strings.EqualFold(asString(manifest["asset_id"]), assetID) &&
			strings.EqualFold(asString(manifest["asset_version"]), version) &&
			strings.EqualFold(asString(manifest["resource_id"]), resourceID) &&
			strings.EqualFold(asString(manifest["project_use_record_sha256"]), useRecordSum) {
			return item
		}
	}
	return nil
}

func projectReusableAssetPath(root, projectID, assetID, version string) string {
	path, err := reusableAssetUseDirectoryPath(root, projectID, assetID, version)
	if err != nil {
		return ""
	}
	relative, err := filepath.Rel(root, path)
	if err != nil {
		return ""
	}
	return filepath.ToSlash(relative)
}

func reusableAssetUseDirectoryPath(root, projectID, assetID, version string) (string, error) {
	relative := filepath.ToSlash(filepath.Join(".himind-media", "projects", projectID, "reusable-assets", assetID, version))
	path, err := workspaceFile(root, relative)
	if err != nil {
		return "", err
	}
	return path, nil
}

func shotResourceAttachmentID(creativeID, shotID, assetID, version, resourceID, useRecordSum string) string {
	seed := sha256.Sum256([]byte(strings.Join([]string{creativeID, shotID, assetID, version, resourceID, useRecordSum}, "|")))
	return "source-shot-" + hex.EncodeToString(seed[:8])
}

func shotResourceLinkCapability(in requestInput) (any, *himindjsonrpc.Error) {
	return shotResourceLinkCapabilityWithSelectionPolicy(in, true)
}

func shotResourceLinkProposalCapability(in requestInput) (any, *himindjsonrpc.Error) {
	return shotResourceLinkCapabilityWithSelectionPolicy(in, false)
}

func shotResourceLinkCapabilityWithSelectionPolicy(in requestInput, autoSelectWhenEmpty bool) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	item, err := loadCreative(root, in.CreativeID)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	if err := ensureCreativeSnapshot(root, item.ID, in.ExpectedUpdatedAt); err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	version := strings.TrimSpace(in.Version)
	assetID := strings.TrimSpace(in.AssetID)
	projectID := strings.TrimSpace(in.ProjectID)
	resourceID := strings.TrimSpace(in.ResourceID)
	shotID := strings.TrimSpace(in.ShotID)
	resourceAction := firstNonEmpty(strings.TrimSpace(in.ResourceAction), "attach")
	if resourceAction != "attach" && resourceAction != "detach" {
		return nil, himindjsonrpc.InvalidParams("resource_action must be attach or detach")
	}
	if assetID == "" || version == "" || projectID == "" || resourceID == "" || shotID == "" {
		return nil, himindjsonrpc.InvalidParams("asset_id, version, project_id, resource_id and shot_id are required")
	}
	if in.ConfirmedBy != "user" {
		return nil, himindjsonrpc.InvalidParams("confirmed_by must be user")
	}
	resolvedValue, rpcErr := reusableAssetResolve(requestInput{WorkspaceRoot: root, ProjectID: projectID, AssetID: assetID, Version: version})
	if rpcErr != nil {
		return nil, rpcErr
	}
	resolved, ok := resolvedValue.(map[string]any)
	if !ok {
		return nil, himindjsonrpc.InternalError("unexpected reusable asset resolution")
	}
	asset, assetOK := resolved["asset"].(reusableAsset)
	if resolved["state"] != "resolved" {
		return resolved, nil
	}
	if asset.Status != "approved" || !assetOK {
		return nil, himindjsonrpc.InvalidParams("asset must be approved before linking")
	}
	binding, bindingOK := resolved["payload"].(*reusableAssetPayloadBinding)
	if !bindingOK || binding == nil || resolved["payload_state"] != "package_available" {
		return nil, himindjsonrpc.InvalidParams("asset payload must be package_available and verified before linking")
	}
	useRecord, useSum, problem := readAndValidateReusableAssetUseRecord(root, projectID, assetID, version)
	if problem != nil {
		return nil, himindjsonrpc.InvalidParams(problem.Error())
	}
	resource, resourceOK := findReusableAssetBoundResource(binding, resourceID)
	if !resourceOK {
		return nil, himindjsonrpc.InvalidParams("resource not found in package binding: " + resourceID)
	}
	file := pickShotResourceFile(resource)
	if file == nil {
		return nil, himindjsonrpc.InvalidParams("resource must include one image or video file")
	}
	kind := shotResourceKind(file.Path)
	if kind != "image" && kind != "video" {
		return nil, himindjsonrpc.InvalidParams("resource must be image or video for shot picture")
	}
	materialized, matResource, matErr := shotResourceMaterializedFile(root, projectID, assetID, version, resourceID)
	if matErr != nil {
		return nil, himindjsonrpc.InvalidParams("materialized file lookup failed: " + matErr.Error())
	}
	_ = matResource
	absPath, err := filepath.Abs(filepath.Join(root, ".himind-media", "projects", projectID, "reusable-assets", assetID, version, materialized))
	if err != nil {
		return nil, himindjsonrpc.InternalError("cannot derive resource file path: " + err.Error())
	}
	info, statErr := os.Stat(absPath)
	if statErr != nil || info.IsDir() {
		return nil, himindjsonrpc.InvalidParams("resource file not found")
	}
	actualSum, hashErr := fileSHA256(absPath)
	if hashErr != nil {
		return nil, himindjsonrpc.InternalError("resource file hashing failed: " + hashErr.Error())
	}
	if matResource != nil {
		if info.Size() != matResource.Files[len(matResource.Files)-1].Size {
			return nil, himindjsonrpc.InvalidParams("resource file size mismatch")
		}
		if !strings.EqualFold(actualSum, matResource.Files[len(matResource.Files)-1].SHA256) {
			return nil, himindjsonrpc.InvalidParams("resource file digest mismatch")
		}
	}
	storyboard := asMap(item.Storyboard)
	shots := asMapSlice(storyboard["shots"])
	selected := -1
	for index, shot := range shots {
		if strings.TrimSpace(asString(shot["id"])) == shotID {
			selected = index
			break
		}
	}
	if selected < 0 {
		return nil, himindjsonrpc.InvalidParams("shot not found: " + shotID)
	}
	shot := shots[selected]
	if resourceAction == "detach" {
		return map[string]any{"state": "unchanged", "changed": false, "resource_action": "detach"}, nil
	}
	if existing := findShotResourceAttachment(shot, assetID, version, resourceID, useSum); existing != nil {
		return map[string]any{"state": "unchanged", "changed": false, "creative": item, "shot": shot, "resource_link": existing}, nil
	}
	attachment := shotResourceLinkRecord{
		Schema: "himind.shot-resource-link.v1", AssetID: assetID, AssetVersion: version,
		AssetDigestSHA256: asset.SHA256, PackID: binding.PackID, PackVersion: binding.PackVersion,
		PackagePath: binding.PackagePath, PackageSHA256: binding.PackageSHA256, ResourceID: resourceID,
		ProjectID: projectID, UseRecordSHA256: useSum, MaterializedPath: projectReusableAssetPath(root, projectID, assetID, version),
		FilePath: file.Path, FileSHA256: strings.ToLower(actualSum), FileSizeBytes: info.Size(), FileKind: kind,
		CreativeID: item.ID, ShotID: shotID,
		AttachmentID: shotResourceAttachmentID(item.ID, shotID, assetID, version, resourceID, useSum),
		CreatedAt:    now(), ConfirmedBy: "user",
	}
	manifest := map[string]any{
		"schema": "himind.shot-resource-link.v1", "source": "reusable_asset",
		"attachment_id": attachment.AttachmentID, "asset_id": assetID, "asset_version": version,
		"asset_digest_sha256": asset.SHA256, "pack_id": binding.PackID, "pack_version": binding.PackVersion,
		"package_path": binding.PackagePath, "package_sha256": binding.PackageSHA256,
		"resource_id": resourceID, "project_use_record_sha256": useSum,
		"materialized_path": attachment.MaterializedPath, "file_path": attachment.FilePath,
		"file_sha256": attachment.FileSHA256, "file_size_bytes": attachment.FileSizeBytes,
		"file_kind": kind, "materialized_at": useRecord.MaterializedAt,
		"created_at": attachment.CreatedAt, "confirmed_by": "user",
	}
	takeID := shotTakeID(shot, attachment.FileSHA256, attachment.FilePath, len(asMapSlice(shot["takes"]))+1)
	take := map[string]any{
		"id": takeID, "status": "candidate", "path": attachment.FilePath, "sha256": attachment.FileSHA256,
		"kind": kind, "provider": "reusable-asset", "model": binding.PackID + "@" + version + ":" + resourceID,
		"prompt":   "Reusable asset resource from pack " + binding.PackID,
		"media_id": attachment.AttachmentID, "reference_assets": []any{},
		"generation_manifest": manifest, "created_at": attachment.CreatedAt, "mock": false,
	}
	takes := asMapSlice(shot["takes"])
	// Proposal confirmation may add a candidate, but must not change the active choice.
	autoSelected := autoSelectWhenEmpty && strings.TrimSpace(asString(shot["selected_take_id"])) == ""
	takes = append(takes, take)
	if autoSelected {
		shot["selected_take_id"] = takeID
	}
	shot["takes"] = anyMapSlice(takes)
	shots[selected] = shot
	storyboard["shots"] = anyMapSlice(shots)
	item.Storyboard = storyboard
	item.Revision++
	item.Status = "draft"
	item.Approval = map[string]any{"approved_revision": 0}
	if err := writeCreative(root, &item); err != nil {
		return nil, himindjsonrpc.InternalError("write creative failed: " + err.Error())
	}
	return map[string]any{
		"state": "attached", "changed": true, "creative": item, "shot": shot,
		"take_id": takeID, "resource_link": attachment, "next": []string{
			"调用 media.workbench.shot.take 选择该 Take 或保持现状。",
			"调用 creative.validate 后批准。",
		},
	}, nil
}
func shotResourceMaterializedFile(root, projectID, assetID, version, resourceID string) (string, *reusableAssetUseResource, error) {
	dir, dirErr := reusableAssetUseDirectoryPath(root, projectID, assetID, version)
	if dirErr != nil {
		return "", nil, dirErr
	}
	record, readErr := readReusableAssetUseRecord(filepath.Join(dir, "use.json"))
	if readErr != nil {
		return "", nil, readErr
	}
	for _, resource := range record.Resources {
		if strings.EqualFold(strings.TrimSpace(resource.ID), strings.TrimSpace(resourceID)) {
			for _, file := range resource.Files {
				path := filepath.Join(dir, file.Path)
				info, statErr := os.Stat(path)
				if statErr != nil || info.IsDir() {
					continue
				}
				actualSum, hashErr := fileSHA256(path)
				if hashErr != nil || !strings.EqualFold(actualSum, file.SHA256) {
					continue
				}
				return filepath.Join(resource.Path, filepath.Base(file.Path)), &resource, nil
			}
		}
	}
	return "", nil, fmt.Errorf("resource file not materialized")
}
