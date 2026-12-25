package main

import (
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"himind-plugin/media-workbench/internal/himindjsonrpc"
)

var deliveryMediaLibraryAdopt = invokeHostCapability

func deliveryPublishCapability(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	projectID := strings.TrimSpace(in.ProjectID)
	artifactID := strings.TrimSpace(in.ArtifactID)
	coverArtifactID := strings.TrimSpace(in.CoverArtifactID)
	sourceText := strings.TrimSpace(in.Path)
	var artifactItem *artifact
	var coverItem *artifact
	coverState := ""
	coverRequired := !in.VideoOnly && strings.EqualFold(strings.TrimSpace(in.DeliveryPreset), "douyin")
	if coverArtifactID != "" {
		if projectID == "" {
			return nil, himindjsonrpc.InvalidParams("project_id is required with cover_artifact_id")
		}
		artifacts := enrichCoverArtifacts(root, projectID, projectArtifacts(root, projectID))
		coverItem = findArtifactInList(artifacts, coverArtifactID)
		if coverItem == nil || coverItem.Role != "cover" || coverItem.Cover == nil {
			return nil, himindjsonrpc.InvalidParams("cover artifact not found or invalid: " + coverArtifactID)
		}
		coverState = coverItem.Cover.State
		if coverState != "approved" {
			publication := deliveryPublication{Schema: "himind.delivery-publication.v1", State: "blocked", ProjectID: projectID, ArtifactID: artifactID, CoverArtifactID: coverArtifactID, CoverState: coverState, PublishedAt: now()}
			return deliveryPublicationBlocked(root, artifactItem, &publication, "COVER_NOT_APPROVED", "封面未确认或已过期，不能交付", "重新生成并确认封面后再交付", "", nil)
		}
	} else if coverRequired {
		publication := deliveryPublication{Schema: "himind.delivery-publication.v1", State: "blocked", ProjectID: projectID, ArtifactID: artifactID, CoverState: "missing", PublishedAt: now()}
		return deliveryPublicationBlocked(root, artifactItem, &publication, "COVER_REQUIRED", "抖音交付必须包含已确认封面", "在交付页生成并确认封面后再交付", "", nil)
	}
	if artifactID != "" {
		if projectID == "" {
			return nil, himindjsonrpc.InvalidParams("project_id is required with artifact_id")
		}
		artifactItem, err = findDeliveryArtifact(root, projectID, artifactID, "")
		if err != nil {
			return nil, himindjsonrpc.InvalidParams(err.Error())
		}
		if sourceText == "" {
			sourceText = workspaceRelativePath(root, artifactItem.Path)
		}
	}
	if sourceText == "" {
		return nil, himindjsonrpc.InvalidParams("path is required")
	}
	source, err := workspaceFile(root, sourceText)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams("path: " + err.Error())
	}
	info, err := os.Stat(source)
	if err != nil || !info.Mode().IsRegular() {
		return nil, himindjsonrpc.InvalidParams("delivery file is unavailable")
	}
	if artifactItem == nil && projectID != "" {
		artifactItem, err = findDeliveryArtifact(root, projectID, "", source)
		if err != nil {
			return nil, himindjsonrpc.InvalidParams(err.Error())
		}
	}
	if artifactItem != nil {
		if !artifactItem.Ready || !strings.HasPrefix(artifactItem.Kind, "video/") {
			return nil, himindjsonrpc.InvalidParams("a ready video artifact is required")
		}
		if !sameArtifactFile(artifactItem.Path, source) {
			return nil, himindjsonrpc.InvalidParams("path does not match the selected video artifact")
		}
		if err := verifyArtifactDigest(source, artifactItem.SHA256); err != nil {
			return nil, himindjsonrpc.InvalidParams(err.Error())
		}
	}
	if coverItem != nil {
		deliveryVideoID := artifactID
		if artifactItem != nil {
			deliveryVideoID = artifactItem.ID
		}
		if deliveryVideoID == "" || !strings.EqualFold(coverItem.Cover.VideoArtifactID, deliveryVideoID) {
			publication := deliveryPublication{
				Schema: "himind.delivery-publication.v1", State: "blocked", ProjectID: projectID,
				ArtifactID: deliveryVideoID, CoverArtifactID: coverArtifactID, CoverState: coverState, PublishedAt: now(),
			}
			return deliveryPublicationBlocked(
				root, artifactItem, &publication, "COVER_VIDEO_MISMATCH",
				"封面绑定的视频与当前交付视频不一致，不能成套交付",
				"在交付页为当前成片重新生成并确认封面", "", nil,
			)
		}
	}
	presetID := strings.ToLower(strings.TrimSpace(in.DeliveryPreset))
	if presetID != "" || in.Width > 0 || in.Height > 0 {
		preset := deliveryPresetByID(presetID)
		if presetID != "" && preset.ID != presetID {
			return nil, himindjsonrpc.InvalidParams("未知的导出预设")
		}
		problem := ""
		probe, probeErr := probeMediaRef(root, "delivery-output", source)
		if probeErr != nil || probe.Kind != "video" {
			problem = "无法读取所选成片的画面规格"
		} else {
			problem = deliveryOutputSizeProblem(preset, timelineCanvas{Width: probe.Width, Height: probe.Height}, timelineCanvas{Width: in.Width, Height: in.Height})
		}
		if problem == "" && presetID != "" && artifactItem != nil && artifactItem.DeliverySpec != nil && artifactItem.DeliverySpec.Preset != preset.ID {
			problem = "所选成片使用了其他生成预设"
		}
		if problem != "" {
			return map[string]any{"state": "blocked", "retryable": true, "blockers": []any{
				map[string]any{"code": "OUTPUT_SPEC_MISMATCH", "message": problem, "action": "按当前导出规格更新主版本后再保存"},
			}}, nil
		}
	}
	outDir := strings.TrimSpace(in.OutputDir)
	batchID := ""
	if in.DeliveryBatch != nil {
		if artifactItem == nil {
			return nil, himindjsonrpc.InvalidParams("项目导出需要已登记的成片")
		}
		if in.DeliveryBatch.Naming == nil && artifactItem.ResolvedNaming != nil {
			in.DeliveryBatch.Naming = artifactItem.ResolvedNaming
		}
		destination, planErr := planDeliveryDestination(root, projectID, in.DeliveryBatch)
		if planErr != nil {
			return nil, himindjsonrpc.InvalidParams(planErr.Error())
		}
		outDir, batchID = destination.Path, in.DeliveryBatch.ID
	}
	libraryID := strings.TrimSpace(in.LibraryID)
	if outDir == "" && libraryID == "" {
		return nil, himindjsonrpc.InvalidParams("output_dir or library_id is required")
	}
	publishedPath := ""
	publishedSHA := ""
	publishedCovers := make([]publishedCoverOutput, 0)
	manifestPath := ""
	manifestSHA := ""
	if outDir != "" {
		if !filepath.IsAbs(outDir) {
			return nil, himindjsonrpc.InvalidParams("output_dir must be an absolute path")
		}
		outDir = filepath.Clean(outDir)
		defaultName := filepath.Base(source)
		if artifactItem != nil && artifactItem.ResolvedNaming != nil && in.DeliveryBatch == nil {
			if p, e := loadProject(root, projectID); e == nil {
				base, e := outputBase(root, p, deliveryBatch{ID: time.Now().Format("2006-01-02_15-04-05") + "-000000000000", Naming: artifactItem.ResolvedNaming})
				if e == nil {
					defaultName = base + ".mp4"
				}
			}
		}
		filename := safeDeliveryFilename(firstNonEmpty(in.Filename, defaultName))
		dirKey := filepath.Clean(outDir)
		if in.DeliveryBatch != nil && in.DeliveryBatch.KeepVersion {
			dirKey = filepath.Dir(filepath.Dir(dirKey))
		}
		if resolved, resolveErr := filepath.EvalSymlinks(dirKey); resolveErr == nil {
			dirKey = resolved
		}
		if os.PathSeparator == '\\' {
			dirKey = strings.ToLower(dirKey)
		}
		lockName := fmt.Sprintf("%x.lock", sha256.Sum256([]byte(dirKey)))
		unlock, lockErr := acquireFilePathLock(filepath.Join(os.TempDir(), "himind-delivery-locks", lockName), 5*time.Second)
		if lockErr != nil {
			return nil, himindjsonrpc.InternalError("该目录正在保存文件，请稍后重试。")
		}
		defer unlock()
		if in.DeliveryBatch != nil {
			_, err = ensureWorkspaceDirectories(root, outDir)
		} else {
			err = os.MkdirAll(outDir, 0o755)
		}
		if err != nil {
			return nil, himindjsonrpc.InternalError(err.Error())
		}
		if in.DeliveryBatch != nil {
			saved, saveErr := saveProjectDelivery(root, projectID, outDir, *in.DeliveryBatch, artifactItem, coverItem)
			if saveErr != nil {
				return nil, himindjsonrpc.InternalError(saveErr.Error())
			}
			publishedPath, publishedSHA, publishedCovers = saved.PublishedPath, saved.PublishedSHA256, saved.CoverOutputs
		} else {
			if coverItem != nil && artifactItem != nil {
				filename, err = externalPairName(outDir, filename, artifactItem.SHA256, coverItem.Cover.Outputs)
				if err != nil {
					return nil, himindjsonrpc.InvalidParams(err.Error())
				}
			}
			publishedPath, err = copyDeliveryVariant(source, outDir, filename)
			if err != nil {
				return nil, himindjsonrpc.InternalError(err.Error())
			}
			publishedSHA, err = fileSHA256(publishedPath)
			if err != nil {
				return nil, himindjsonrpc.InternalError(err.Error())
			}
		}
	}

	if in.DeliveryBatch == nil && coverItem != nil && outDir != "" && publishedPath != "" {
		baseName := strings.TrimSuffix(filepath.Base(publishedPath), filepath.Ext(publishedPath))
		for index, output := range coverItem.Cover.Outputs {
			sourceCover, coverErr := workspaceFile(root, output.Path)
			if coverErr != nil {
				return deliveryPublicationBlocked(root, artifactItem, &deliveryPublication{Schema: "himind.delivery-publication.v1", State: "partial", ProjectID: projectID, ArtifactID: artifactID, CoverArtifactID: coverArtifactID, CoverState: coverState, PublishedPath: publishedPath, PublishedSHA256: publishedSHA, PublishedAt: now()}, "COVER_OUTPUT_STALE", coverErr.Error(), "重新生成封面后再交付", publishedPath, nil)
			}
			ext := strings.ToLower(filepath.Ext(sourceCover))
			if ext == "" {
				ext = ".png"
			}
			filename := coverFile(baseName, index, ext)
			target, copyErr := copyDeliveryVariant(sourceCover, outDir, filename)
			if copyErr != nil {
				return nil, himindjsonrpc.InternalError(copyErr.Error())
			}
			hash, hashErr := fileSHA256(target)
			if hashErr != nil {
				return nil, himindjsonrpc.InternalError(hashErr.Error())
			}
			info, statErr := os.Stat(target)
			if statErr != nil {
				return nil, himindjsonrpc.InternalError(statErr.Error())
			}
			publishedCovers = append(publishedCovers, publishedCoverOutput{Width: output.Width, Height: output.Height, Path: target, SHA256: hash, Size: info.Size()})
		}
		manifest := map[string]any{
			"schema": "himind.delivery-bundle.v1", "project_id": projectID,
			"video":        map[string]any{"path": publishedPath, "sha256": publishedSHA},
			"cover":        map[string]any{"artifact_id": coverItem.ID, "title": coverItem.Cover.Title, "detail": coverItem.Cover.Detail, "template_id": coverItem.Cover.TemplateID, "source_time_ms": coverItem.Cover.SourceTimeMS, "outputs": publishedCovers},
			"published_at": now(),
		}
		manifestPath = filepath.Join(outDir, safeDeliveryFilename(baseName+"-delivery.json"))
		var existing map[string]any
		if readJSON(manifestPath, &existing) == nil &&
			jsonValuesEqual(existing["video"], manifest["video"]) && jsonValuesEqual(existing["cover"], manifest["cover"]) &&
			existing["project_id"] == projectID && existing["schema"] == manifest["schema"] {
			manifest["published_at"] = existing["published_at"]
		} else {
			if manifestErr := writeJSON(manifestPath, manifest); manifestErr != nil {
				return nil, himindjsonrpc.InternalError(manifestErr.Error())
			}
		}
		manifestSHA, _ = fileSHA256(manifestPath)
	}
	publication := deliveryPublication{
		Schema: "himind.delivery-publication.v1", State: "published",
		ProjectID: projectID, ArtifactID: artifactID, BatchID: batchID, CoverArtifactID: coverArtifactID, CoverState: coverState,
		CoverOutputs: publishedCovers, ManifestPath: manifestPath, ManifestSHA256: manifestSHA,
		SourcePath:    workspaceRelativePath(root, source),
		PublishedPath: publishedPath, PublishedSHA256: publishedSHA,
		LibraryID: libraryID, PublishedAt: now(),
	}
	if artifactItem != nil {
		publication.ArtifactID = artifactItem.ID
	}
	libraryResult := map[string]any{}
	if libraryID != "" {
		adoptSource := publishedPath
		if adoptSource == "" {
			adoptSource = source
		}
		title := firstNonEmpty(strings.TrimSpace(in.Title), strings.TrimSuffix(filepath.Base(adoptSource), filepath.Ext(adoptSource)))
		hash, hashErr := fileSHA256Stream(source)
		if hashErr != nil {
			return nil, himindjsonrpc.InternalError(hashErr.Error())
		}
		manifest := deliveryArchiveManifest(root, projectID, artifactItem, hash)
		intent, adoptErr := enqueueMediaArchive(root, projectID+"/delivery/"+firstNonEmpty(artifactID, workspaceRelativePath(root, source)), libraryID, source, hash, title, "video", "render", manifest)
		var result map[string]any
		if adoptErr == nil {
			result, adoptErr = flushMediaArchive(root, intent.ID)
		}
		if adoptErr != nil {
			return deliveryPublicationBlocked(root, artifactItem, &publication, "MEDIA_LIBRARY_ADOPT_FAILED", adoptErr.Error(), "检查媒体资源库状态与目标库写入权限后重试", publishedPath, nil)
		}
		libraryResult = result
		publication.MediaLibrary = result
		if asString(result["state"]) == "blocked" {
			return deliveryPublicationBlocked(root, artifactItem, &publication, "MEDIA_LIBRARY_ADOPT_BLOCKED", "媒体资源库未完成采纳", "检查目标资源库状态后重试", publishedPath, result)
		}
	}
	payload := map[string]any{
		"state": "published", "source_path": workspaceRelativePath(root, source),
		"published_path": publishedPath, "published_sha256": publishedSHA, "size": info.Size(),
	}
	if outDir != "" {
		payload["output_dir"] = outDir
	}
	if len(publishedCovers) > 0 {
		payload["cover_outputs"] = publishedCovers
	}
	if manifestPath != "" {
		payload["delivery_manifest_path"] = manifestPath
		payload["delivery_manifest_sha256"] = manifestSHA
	}
	if coverItem != nil {
		payload["cover_artifact_id"] = coverItem.ID
		payload["cover_state"] = coverState
	}
	if len(libraryResult) > 0 {
		payload["media_library"] = libraryResult
	}
	if artifactItem != nil {
		if recordErr := recordDeliveryPublication(root, artifactItem, publication); recordErr != nil {
			payload["state"] = "partial"
			payload["retryable"] = true
			payload["blockers"] = []any{map[string]any{"code": "DELIVERY_LINEAGE_RECORD_FAILED", "message": recordErr.Error(), "action": "保留已发布文件，修复产物元数据目录后重试登记"}}
		} else {
			payload["delivery"] = publication
		}
	}
	return payload, nil
}

func deliveryPublicationBlocked(root string, item *artifact, publication *deliveryPublication, code, message, action, publishedPath string, library any) (any, *himindjsonrpc.Error) {
	publication.State = "partial"
	publication.Error = message
	if library != nil {
		publication.MediaLibrary = asMap(library)
	}
	payload := map[string]any{
		"state": "blocked", "retryable": true, "published_path": publishedPath,
		"blockers": []any{map[string]any{"code": code, "message": message, "action": action}},
	}
	if library != nil {
		payload["media_library"] = library
	}
	if item != nil {
		if recordErr := recordDeliveryPublication(root, item, *publication); recordErr != nil {
			payload["blockers"] = append(asAnySlice(payload["blockers"]), map[string]any{"code": "DELIVERY_LINEAGE_RECORD_FAILED", "message": recordErr.Error(), "action": "修复产物元数据目录后重试登记"})
		} else {
			payload["delivery"] = *publication
		}
	}
	return payload, nil
}

func findDeliveryArtifact(root, projectID, artifactID, path string) (*artifact, error) {
	for _, item := range projectArtifacts(root, projectID) {
		if (artifactID != "" && item.ID == artifactID) ||
			(path != "" && item.Path != "" && sameArtifactFile(item.Path, path)) {
			return &item, nil
		}
	}
	if artifactID != "" {
		if _, sidecar, err := findArtifactRecord(root, projectID, artifactID); sidecar != "" && err != nil {
			return nil, err
		}
		return nil, fmt.Errorf("artifact not found: %s", artifactID)
	}
	if _, err := os.Lstat(path + ".json"); err == nil &&
		sameArtifactFile(filepath.Dir(path), filepath.Join(root, metadataDir, artifactDir)) {
		return nil, fmt.Errorf("indexed delivery file is unavailable for this project")
	}
	return nil, nil
}

func recordDeliveryPublication(root string, item *artifact, publication deliveryPublication) error {
	if _, err := workspaceFile(root, item.Path); err != nil {
		return err
	}
	unlock, err := acquireFilePathLock(item.Path+".publication.lock", 5*time.Second)
	if err != nil {
		return err
	}
	defer unlock()
	latest, sidecar, err := findArtifactRecord(root, item.ProjectID, item.ID)
	if err != nil {
		return err
	}
	if !sameArtifactFile(item.Path, latest.Path) || !strings.EqualFold(item.SHA256, latest.SHA256) {
		return fmt.Errorf("artifact changed before publication could be recorded")
	}
	*item = latest
	for _, existing := range item.Publications {
		if existing.State == "published" && publication.State == "published" &&
			existing.PublishedPath == publication.PublishedPath && existing.PublishedSHA256 == publication.PublishedSHA256 &&
			existing.CoverArtifactID == publication.CoverArtifactID && existing.ManifestSHA256 == publication.ManifestSHA256 &&
			existing.LibraryID == publication.LibraryID && existing.BatchID == publication.BatchID {
			return nil
		}
	}
	if item.Role == "" {
		item.Role = "delivery"
	}
	if publication.BatchID != "" {
		for i := range item.Publications {
			if item.Publications[i].BatchID == publication.BatchID {
				item.Publications[i] = publication
				return writeArtifactRecord(sidecar, *item)
			}
		}
	}
	item.Publications = append(item.Publications, publication)
	return writeArtifactRecord(sidecar, *item)
}

// Publication records describe the original destinations, even when removable
// storage is offline or the project has been copied to a different directory.
func addPublicationAvailability(item *artifact) {
	item.Publications = append([]deliveryPublication(nil), item.Publications...)
	for i := range item.Publications {
		publication := &item.Publications[i]
		publication.MissingPaths = nil
		paths := []string{publication.PublishedPath, publication.ManifestPath}
		for _, cover := range publication.CoverOutputs {
			paths = append(paths, cover.Path)
		}
		for _, path := range paths {
			if path == "" {
				continue
			}
			if !filepath.IsAbs(path) {
				publication.MissingPaths = append(publication.MissingPaths, path)
				continue
			}
			if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() {
				publication.MissingPaths = append(publication.MissingPaths, path)
			}
		}
	}
}

func recordedDeliveryFile(item artifact, path string) (string, string) {
	if !filepath.IsAbs(path) {
		return "", ""
	}
	for index := len(item.Publications) - 1; index >= 0; index-- {
		publication := item.Publications[index]
		if publication.PublishedPath == path {
			return publication.PublishedPath, publication.PublishedSHA256
		}
		for _, cover := range publication.CoverOutputs {
			if cover.Path == path {
				return cover.Path, cover.SHA256
			}
		}
	}
	return "", ""
}

func safeDeliveryFilename(value string) string {
	name := filepath.Base(strings.TrimSpace(value))
	name = strings.Map(func(r rune) rune {
		switch r {
		case '<', '>', ':', '"', '/', '\\', '|', '?', '*':
			return '-'
		}
		return r
	}, name)
	name = strings.Trim(name, ". ")
	if name == "" {
		name = "delivery-" + time.Now().Format("20060102-150405") + ".mp4"
	}
	if filepath.Ext(name) == "" {
		name += ".mp4"
	}
	return name
}

func copyDeliveryVariant(source, dir, filename string) (string, error) {
	hash, err := fileSHA256Stream(source)
	if err != nil {
		return "", err
	}
	ext := filepath.Ext(filename)
	base := strings.TrimSuffix(filename, ext)
	for index := 0; index < 100; index++ {
		name := filename
		if index > 0 {
			name = fmt.Sprintf("%s-%02d%s", base, index+1, ext)
		}
		target := filepath.Join(dir, name)
		existing, readErr := fileSHA256Stream(target)
		if readErr == nil && existing == hash {
			return target, nil
		}
		if !os.IsNotExist(readErr) {
			if readErr != nil {
				return "", readErr
			}
			continue
		}
		if err := copyDeliveryFile(source, target); err != nil {
			return "", err
		}
		return target, nil
	}
	return "", fmt.Errorf("保存目录中有过多同名文件，请选择其他文件名")
}

func copyDeliveryFile(source, target string) error {
	in, err := os.Open(source)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.CreateTemp(filepath.Dir(target), ".publishing-*")
	if err != nil {
		return err
	}
	stage := out.Name()
	defer os.Remove(stage)
	if _, err = io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	if err = out.Sync(); err != nil {
		out.Close()
		return err
	}
	if err = out.Close(); err != nil {
		return err
	}
	return os.Rename(stage, target)
}
