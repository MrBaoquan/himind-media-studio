package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"himind-plugin/media-workbench/internal/himindjsonrpc"
)

func artifactRegisterCapability(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	projectID := strings.TrimSpace(in.ProjectID)
	if !idPattern.MatchString(projectID) {
		return nil, himindjsonrpc.InvalidParams("project_id is required")
	}
	if in.Naming != nil {
		n, e := validatedNaming(*in.Naming)
		if e != nil {
			return nil, himindjsonrpc.InvalidParams(e.Error())
		}
		if in.ArtifactRole != "delivery" {
			return nil, himindjsonrpc.InvalidParams("只可为成片指定作品名")
		}
		in.Naming = &n
	}
	if in.ExpectedTimelineSHA256 != "" || in.ImagePath != "" || (in.ArtifactRole == "delivery" && in.SHA256 != "") {
		return registerFinishedEdition(root, projectID, in)
	}
	if in.ExternalAssetRef != nil && (len(in.ExternalAssetRef.FixedRef) > 0 || (in.ExternalAssetRef.SourceLibraryID != "" && in.ExternalAssetRef.SourceAssetID != "")) {
		return registerMediaLibraryArtifact(root, projectID, in)
	}
	source := strings.TrimSpace(in.Path)
	if source == "" {
		return nil, himindjsonrpc.InvalidParams("path is required")
	}
	sourcePath := source
	if !filepath.IsAbs(sourcePath) {
		sourcePath, err = workspaceFile(root, sourcePath)
		if err != nil {
			return nil, himindjsonrpc.InvalidParams(err.Error())
		}
	}
	info, err := os.Stat(sourcePath)
	if err != nil || info.IsDir() {
		return nil, himindjsonrpc.InvalidParams("artifact file not found: " + sourcePath)
	}
	sourceHash, err := fileSHA256(sourcePath)
	if err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	desiredRole := firstNonEmpty(strings.TrimSpace(in.ArtifactRole), "source")
	var normalizedCover *coverMetadata
	if in.Cover != nil {
		if strings.TrimSpace(in.ArtifactRole) == "" {
			desiredRole = "cover"
		}
		var coverErr error
		normalizedCover, coverErr = normalizeCoverMetadata(root, in.Cover)
		if coverErr != nil {
			return nil, himindjsonrpc.InvalidParams(coverErr.Error())
		}
	}
	var requestedExternal *externalAssetRef
	if in.ExternalAssetRef != nil {
		ref := *in.ExternalAssetRef
		requestedExternal = &ref
		for _, existing := range projectArtifacts(root, projectID) {
			if existing.SHA256 != sourceHash || existing.Role != desiredRole || existing.ExternalAssetRef == nil {
				continue
			}
			if requestedExternal.SourceLibraryID != "" && existing.ExternalAssetRef.SourceLibraryID != requestedExternal.SourceLibraryID {
				continue
			}
			if requestedExternal.SourceAssetID != "" && existing.ExternalAssetRef.SourceAssetID != requestedExternal.SourceAssetID {
				continue
			}
			return map[string]any{
				"state": "registered", "artifact": existing,
				"path": workspaceRelativePath(root, existing.Path), "deduplicated": true,
			}, nil
		}
	} else {
		for _, existing := range projectArtifacts(root, projectID) {
			if existing.SHA256 == sourceHash && existing.Role == desiredRole && existing.ExternalAssetRef == nil &&
				sameRegisteredCover(existing.Cover, normalizedCover) {
				return map[string]any{
					"state": "registered", "artifact": existing,
					"path": workspaceRelativePath(root, existing.Path), "deduplicated": true,
				}, nil
			}
		}
	}
	kind := strings.TrimSpace(in.TypeFilter)
	if kind == "" {
		ext := strings.ToLower(filepath.Ext(sourcePath))
		switch ext {
		case ".png":
			kind = "image/png"
		case ".jpg", ".jpeg":
			kind = "image/jpeg"
		case ".webp":
			kind = "image/webp"
		case ".mp4":
			kind = "video/mp4"
		case ".webm":
			kind = "video/webm"
		case ".m4a":
			kind = "audio/mp4"
		case ".wav":
			kind = "audio/wav"
		default:
			kind = "application/octet-stream"
		}
	}
	artifactID := strings.TrimSpace(in.ArtifactID)
	if artifactID == "" {
		artifactID = newID("artifact")
	}
	if !idPattern.MatchString(artifactID) {
		return nil, himindjsonrpc.InvalidParams("artifact_id contains unsupported characters")
	}
	if normalizedCover != nil {
		if err := archiveCoverOutputs(root, artifactID, normalizedCover); err != nil {
			return nil, himindjsonrpc.InternalError(err.Error())
		}
	}
	artifactRoot := filepath.Join(root, metadataDir, artifactDir)
	if err := os.MkdirAll(artifactRoot, 0755); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	ext := strings.ToLower(filepath.Ext(sourcePath))
	if ext == "" {
		ext = ".bin"
	}
	target := filepath.Join(artifactRoot, artifactID+ext)
	if filepath.Clean(sourcePath) != filepath.Clean(target) {
		in, openErr := os.Open(sourcePath)
		if openErr != nil {
			return nil, himindjsonrpc.InternalError(openErr.Error())
		}
		out, createErr := os.Create(target)
		if createErr != nil {
			in.Close()
			return nil, himindjsonrpc.InternalError(createErr.Error())
		}
		if _, copyErr := io.Copy(out, in); copyErr != nil {
			out.Close()
			in.Close()
			return nil, himindjsonrpc.InternalError(copyErr.Error())
		}
		out.Close()
		in.Close()
	}
	item, makeErr := makeArtifact(artifactID, kind, target, projectID, strings.TrimSpace(in.Renderer), true)
	if makeErr != nil {
		return nil, himindjsonrpc.InternalError(fmt.Sprintf("register artifact: %v", makeErr))
	}
	item.Naming = in.Naming
	item.Title = firstNonEmpty(strings.TrimSpace(in.Title), filepath.Base(sourcePath))
	item.Role = desiredRole
	if normalizedCover != nil {
		item.Cover = normalizedCover
		primary := normalizedCover.Outputs[0]
		for _, output := range normalizedCover.Outputs[1:] {
			if output.Width*output.Height > primary.Width*primary.Height {
				primary = output
			}
		}
		if primaryPath, pathErr := workspaceFile(root, primary.Path); pathErr == nil {
			item.Path = primaryPath
			item.Size = primary.Size
			item.SHA256 = primary.SHA256
		}
	}
	if requestedExternal != nil {
		ref := *requestedExternal
		ref.Schema = firstNonEmpty(strings.TrimSpace(ref.Schema), "himind.video.external-asset-ref.v1")
		ref.Source = firstNonEmpty(strings.TrimSpace(ref.Source), "media-library")
		ref.SourceKind = firstNonEmpty(strings.TrimSpace(ref.SourceKind), strings.Split(kind, "/")[0])
		ref.Title = firstNonEmpty(strings.TrimSpace(ref.Title), item.Title)
		ref.SHA256 = item.SHA256
		ref.MaterializedPath = workspaceRelativePath(root, target)
		ref.MaterializationMode = firstNonEmpty(strings.TrimSpace(ref.MaterializationMode), "copy")
		ref.RightsSnapshotAt = firstNonEmpty(strings.TrimSpace(ref.RightsSnapshotAt), now())
		ref.Fingerprint = firstNonEmpty(strings.TrimSpace(ref.Fingerprint), fmt.Sprintf("source:%s:%s:%s:sha256:%s", ref.Source, ref.SourceLibraryID, ref.SourceAssetID, item.SHA256))
		item.ExternalAssetRef = &ref
	}
	if writeErr := writeArtifactRecord(target+".json", item); writeErr != nil {
		return nil, himindjsonrpc.InternalError(writeErr.Error())
	}
	return map[string]any{"state": "registered", "artifact": item, "path": workspaceRelativePath(root, target)}, nil
}

func sameRegisteredCover(existing, requested *coverMetadata) bool {
	if existing == nil || requested == nil {
		return existing == requested
	}
	before, after := *existing, *requested
	if len(before.Outputs) != len(after.Outputs) {
		return false
	}
	for i, output := range before.Outputs {
		other := after.Outputs[i]
		if output.Width != other.Width || output.Height != other.Height || output.SHA256 != other.SHA256 {
			return false
		}
	}
	before.Outputs, after.Outputs = nil, nil
	return jsonValuesEqual(before, after)
}
