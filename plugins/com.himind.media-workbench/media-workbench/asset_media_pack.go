package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"himind-plugin/media-workbench/internal/himindjsonrpc"
)

func mediaAssetPackCreate(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	projectID := strings.TrimSpace(in.ProjectID)
	artifactID := strings.TrimSpace(in.ArtifactID)
	packID := strings.TrimSpace(in.PackID)
	version := strings.TrimSpace(in.Version)
	name := strings.TrimSpace(in.Name)
	license := strings.TrimSpace(in.License)
	if !idPattern.MatchString(projectID) || !idPattern.MatchString(artifactID) {
		return nil, himindjsonrpc.InvalidParams("project_id and artifact_id are required and must be safe identifiers")
	}
	if !assetPackIDPattern.MatchString(packID) || !assetPackVersionPattern.MatchString(version) {
		return nil, himindjsonrpc.InvalidParams("pack_id and version are required and must be safe asset pack identifiers")
	}
	if name == "" || license == "" {
		return nil, himindjsonrpc.InvalidParams("name and license are required")
	}
	projectItem, err := loadProject(root, projectID)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams("project not found: " + projectID)
	}
	var artifactItem artifact
	for _, item := range projectArtifacts(root, projectID) {
		if item.ID == artifactID {
			artifactItem = item
			break
		}
	}
	if artifactItem.ID == "" {
		return mediaAssetPackBlocked("MEDIA_ASSET_PACK_ARTIFACT_NOT_FOUND", "artifact_id", "没有找到该项目下的视频产物", "刷新项目产物后重新选择")
	}
	if artifactItem.ProjectID != projectID {
		return mediaAssetPackBlocked("MEDIA_ASSET_PACK_ARTIFACT_PROJECT_MISMATCH", "artifact_id", "视频产物不属于当前项目", "刷新项目产物后重新选择")
	}
	if !artifactItem.Ready || artifactItem.Kind != "video/mp4" || !strings.EqualFold(filepath.Ext(artifactItem.Path), ".mp4") {
		return mediaAssetPackBlocked("MEDIA_ASSET_PACK_ARTIFACT_UNSUPPORTED", "artifact_id", "只有已就绪的 MP4 视频产物可以沉淀为媒体资产包", "完成 MP4 视频生成并确认文件可读")
	}
	qualityOK := artifactItem.QualityStatus == "passed" || (artifactItem.QualityStatus == "warning" && artifactItem.QualityReport["ok"] == true)
	if !qualityOK {
		return mediaAssetPackBlocked("MEDIA_ASSET_PACK_QA_REQUIRED", "artifact.quality_status", "视频尚未通过成片检查，不能沉淀为可复用媒体资产", "先运行成片检查并处理问题")
	}
	sourcePath, err := workspaceFile(root, artifactItem.Path)
	if err != nil {
		return mediaAssetPackBlocked("MEDIA_ASSET_PACK_SOURCE_INVALID", "artifact.path", "视频产物路径无效或越出工作区", "刷新产物登记并重新检查文件")
	}
	info, err := os.Stat(sourcePath)
	if err != nil || info.IsDir() {
		return mediaAssetPackBlocked("MEDIA_ASSET_PACK_SOURCE_MISSING", "artifact.path", "视频产物文件不存在", "重新生成或重新登记产物")
	}
	if artifactItem.Size > 0 && info.Size() != artifactItem.Size {
		return mediaAssetPackBlocked("MEDIA_ASSET_PACK_SOURCE_CHANGED", "artifact.size", "视频产物大小与登记不一致", "重新检查或重新登记产物")
	}
	actualSHA256, err := fileSHA256Stream(sourcePath)
	if err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	if !strings.EqualFold(actualSHA256, artifactItem.SHA256) {
		return mediaAssetPackBlocked("MEDIA_ASSET_PACK_SOURCE_CHANGED", "artifact.sha256", "视频产物摘要与登记不一致", "重新检查或重新登记产物")
	}

	targetRel := filepath.ToSlash(filepath.Join("asset-packs", packID, version))
	targetPath, err := workspaceFile(root, targetRel)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams("asset pack path: " + err.Error())
	}
	targetParent := filepath.Dir(targetPath)
	if _, parentErr := ensureWorkspaceDirectories(root, targetParent); parentErr != nil {
		return mediaAssetPackBlocked("MEDIA_ASSET_PACK_PATH_UNSAFE", "pack_id", "资产包目标目录经过符号链接或越出工作区", "选择新的资产包目录，不使用符号链接")
	}
	parent, parentErr := physicalWorkspacePath(root, targetParent)
	if parentErr != nil {
		return mediaAssetPackBlocked("MEDIA_ASSET_PACK_PATH_UNSAFE", "pack_id", "资产包目标目录经过符号链接或越出工作区", "选择新的资产包目录，不使用符号链接")
	}
	targetPath = filepath.Join(parent, filepath.Base(targetPath))
	if info, statErr := os.Lstat(targetPath); statErr == nil {
		if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
			return mediaAssetPackBlocked("MEDIA_ASSET_PACK_ALREADY_EXISTS", "pack_id", "同 ID 和版本的目标不是普通资产包目录", "选择新的 pack_id 或 version")
		}
		if pack, ok := existingMediaAssetPackMatches(targetPath, in, artifactItem, projectID, packID, version); ok {
			preview, _ := findAssetResource(pack, "preview")
			return map[string]any{
				"state": "already_created", "pack": pack, "pack_path": targetRel,
				"source_artifact_id": artifactItem.ID, "source_sha256": actualSHA256,
				"preview_path": filepath.ToSlash(filepath.Join(targetRel, filepath.FromSlash(preview.Path))),
				"rights":       mediaAssetPackRights(),
			}, nil
		}
		return mediaAssetPackBlocked("MEDIA_ASSET_PACK_ALREADY_EXISTS", "pack_id", "同 ID 和版本的资产包已存在但内容不同", "选择新的 pack_id 或 version，不覆盖已有资产包")
	}

	stagePath, err := os.MkdirTemp(parent, ".media-pack-stage-")
	if err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	defer os.RemoveAll(stagePath)
	mediaRelative := "media/final.mp4"
	previewRelative := "preview/sheet.jpg"
	mediaPath := filepath.Join(stagePath, filepath.FromSlash(mediaRelative))
	previewPath := filepath.Join(stagePath, filepath.FromSlash(previewRelative))
	if err := copyAssetPath(sourcePath, mediaPath); err != nil {
		return nil, himindjsonrpc.InternalError("copy video into media asset pack: " + err.Error())
	}
	copiedSHA256, err := fileSHA256Stream(mediaPath)
	if err != nil || !strings.EqualFold(copiedSHA256, actualSHA256) {
		return nil, himindjsonrpc.InternalError("copied media failed SHA-256 verification")
	}
	if err := os.MkdirAll(filepath.Dir(previewPath), 0755); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	previewTime, err := mediaAssetPackPreviewTime(sourcePath, in.TimeSeconds)
	if err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, "ffmpeg", "-hide_banner", "-loglevel", "error", "-y",
		"-ss", strconv.FormatFloat(previewTime, 'f', 3, 64), "-i", sourcePath,
		"-frames:v", "1", "-vf", "scale=720:-2", "-q:v", "2", previewPath)
	if output, commandErr := command.CombinedOutput(); commandErr != nil {
		return nil, himindjsonrpc.InternalError("extract media asset preview: " + commandErr.Error() + ": " + string(output))
	}
	previewInfo, err := os.Stat(previewPath)
	if err != nil || !previewInfo.Mode().IsRegular() || previewInfo.Size() == 0 || !assetPackPreviewImage(previewPath) {
		return nil, himindjsonrpc.InternalError("media asset preview was not created as a valid image")
	}
	previewSHA256, err := fileSHA256Stream(previewPath)
	if err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}

	provenance := map[string]any{
		"source": "project-artifact", "license": license,
		"project_id": projectID, "project_revision": projectItem.Revision,
		"artifact_id": artifactItem.ID, "artifact_sha256": actualSHA256,
		"artifact_path": artifactItem.Path, "quality_status": artifactItem.QualityStatus,
		"rights": mediaAssetPackRights(),
	}
	if artifactItem.Lineage != nil {
		provenance["source_creative_id"] = artifactItem.Lineage.SourceCreativeID
		provenance["source_creative_revision"] = artifactItem.Lineage.SourceCreativeRevision
		provenance["source_creative_hash"] = artifactItem.Lineage.SourceCreativeHash
		provenance["source_hash"] = artifactItem.Lineage.SourceHash
	}
	pack := assetPack{
		Schema: "himind.asset-pack.v1", ID: packID, Version: version, Name: name,
		Description: strings.TrimSpace(in.Description), License: license, Attribution: strings.TrimSpace(in.Attribution),
		Provenance: provenance,
		Quality: map[string]any{
			"source_quality_status": artifactItem.QualityStatus,
			"source_quality_report": artifactItem.QualityReport,
			"verified_sha256":       actualSHA256,
			"preview_sha256":        previewSHA256,
		},
		Resources: []assetResource{
			{ID: "media", Type: "video", Path: mediaRelative, Role: "final-cut", Mime: "video/mp4", Format: "mp4", Description: "由项目视频产物沉淀"},
			{ID: "preview", Type: "image", Path: previewRelative, Role: "preview", Mime: "image/jpeg", Format: "jpg"},
		},
		Tags: []string{"video", "media", "project-artifact"},
	}
	if err := writeJSON(filepath.Join(stagePath, assetPackManifestName), pack); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	stagedPack, err := loadAssetPackAt(stagePath, "workspace")
	if err != nil {
		return nil, himindjsonrpc.InternalError("validate staged media asset pack: " + err.Error())
	}
	validation := validateAssetPack(stagedPack)
	if valid, _ := validation["valid"].(bool); !valid {
		return map[string]any{"state": "blocked", "validation": validation, "next_steps": []string{"修复媒体资产包文件后重试"}}, nil
	}
	if err := os.Rename(stagePath, targetPath); err != nil {
		if pack, ok := existingMediaAssetPackMatches(targetPath, in, artifactItem, projectID, packID, version); ok {
			return map[string]any{"state": "already_created", "pack": pack, "pack_path": targetRel}, nil
		}
		return nil, himindjsonrpc.InternalError("commit media asset pack: " + err.Error())
	}
	created, ok := findAssetPack(root, packID, version)
	if !ok {
		return nil, himindjsonrpc.InternalError("created media asset pack is not discoverable")
	}
	return map[string]any{
		"state": "created", "pack": created, "pack_path": targetRel,
		"source_artifact_id": artifactItem.ID, "source_sha256": actualSHA256,
		"preview_path": filepath.ToSlash(filepath.Join(targetRel, previewRelative)), "preview_time_seconds": previewTime,
		"rights": mediaAssetPackRights(),
	}, nil
}

func mediaAssetPackBlocked(code, path, message, action string) (any, *himindjsonrpc.Error) {
	return map[string]any{"state": "blocked", "blockers": []map[string]any{issue(code, path, message, action)}}, nil
}

func mediaAssetPackRights() map[string]any {
	return map[string]any{
		"basis": "project_declared", "public_output": "unknown", "redistribution": "unknown",
		"note": "创建媒体资产包不等于批准公开发布或再分发",
	}
}

func existingMediaAssetPackMatches(packPath string, in requestInput, artifactItem artifact, projectID, packID, version string) (assetPack, bool) {
	pack, err := loadAssetPackAt(packPath, "workspace")
	if err != nil || pack.Schema != "himind.asset-pack.v1" || pack.ID != packID || pack.Version != version || asString(pack.Provenance["project_id"]) != projectID {
		return assetPack{}, false
	}
	if pack.Name != strings.TrimSpace(in.Name) || pack.License != strings.TrimSpace(in.License) || pack.Description != strings.TrimSpace(in.Description) || pack.Attribution != strings.TrimSpace(in.Attribution) {
		return assetPack{}, false
	}
	if asString(pack.Provenance["artifact_id"]) != artifactItem.ID || !strings.EqualFold(asString(pack.Provenance["artifact_sha256"]), artifactItem.SHA256) {
		return assetPack{}, false
	}
	media, ok := findAssetResource(pack, "media")
	if !ok || !strings.EqualFold(media.Type, "video") || !strings.EqualFold(media.Mime, "video/mp4") {
		return assetPack{}, false
	}
	mediaPath, err := packRelativeFile(pack, media.Path)
	if err != nil {
		return assetPack{}, false
	}
	hash, err := fileSHA256Stream(mediaPath)
	if err != nil || !strings.EqualFold(hash, artifactItem.SHA256) {
		return assetPack{}, false
	}
	preview, ok := findAssetResource(pack, "preview")
	if !ok || !strings.EqualFold(preview.Type, "image") || !strings.EqualFold(preview.Role, "preview") || asString(pack.Quality["preview_sha256"]) == "" {
		return assetPack{}, false
	}
	previewPath, err := packRelativeFile(pack, preview.Path)
	if err != nil {
		return assetPack{}, false
	}
	previewHash, err := fileSHA256Stream(previewPath)
	if err != nil || !strings.EqualFold(previewHash, asString(pack.Quality["preview_sha256"])) {
		return assetPack{}, false
	}
	valid, _ := validateAssetPack(pack)["valid"].(bool)
	return pack, valid
}

func mediaAssetPackPreviewTime(path string, requested float64) (float64, error) {
	probe, err := probeVisualMedia(path)
	if err != nil {
		return 0, fmt.Errorf("probe video for preview: %w", err)
	}
	if probe.Duration <= 0 {
		return 0, fmt.Errorf("video duration is invalid")
	}
	if requested <= 0 {
		requested = probe.Duration * 0.15
		if requested > 1 {
			requested = 1
		}
	}
	maxTime := probe.Duration - 0.1
	if maxTime < 0 {
		maxTime = 0
	}
	if requested > maxTime {
		requested = maxTime
	}
	return requested, nil
}
