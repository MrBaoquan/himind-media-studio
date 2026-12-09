package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"himind-plugin/media-workbench/internal/himindjsonrpc"
	"mime"
	"os"
	"path/filepath"
	"strings"
)

var mediaLibraryConsume = invokeHostCapability

const mediaLibraryConsumer = "com.himind.media-workbench"

// Resolve at the backend boundary; UI paths, digests and license assertions
// never select the source bytes of a media-library import.
func registerMediaLibraryArtifact(root, projectID string, in requestInput) (any, *himindjsonrpc.Error) {
	external := in.ExternalAssetRef
	access := map[string]any{"id": external.SourceAssetID, "library_id": external.SourceLibraryID}
	if len(external.FixedRef) > 0 {
		access = map[string]any{"ref": external.FixedRef}
	}
	record, err := mediaLibraryConsume("media-library.asset.get", access)
	if err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	if asString(record["hash_state"]) == "pending" {
		record, err = mediaLibraryConsume("media-library.asset.verify", access)
		if err != nil {
			return nil, himindjsonrpc.InternalError(err.Error())
		}
	}
	fixed := asMap(record["ref"])
	if asString(fixed["schema"]) != "himind.media-asset-ref.v1" || asString(fixed["version_id"]) == "" {
		return nil, himindjsonrpc.InternalError("MEDIA_REF_INVALID: 媒体库未返回固定版本引用")
	}
	role := firstNonEmpty(strings.TrimSpace(in.ArtifactRole), "source")
	for _, existing := range projectArtifacts(root, projectID) {
		if existing.Role != role || existing.ExternalAssetRef == nil {
			continue
		}
		prior := existing.ExternalAssetRef
		if asString(prior.FixedRef["catalog_id"]) != asString(fixed["catalog_id"]) || asString(prior.FixedRef["version_id"]) != asString(fixed["version_id"]) {
			continue
		}
		digest, e := fileSHA256(existing.Path)
		if e != nil || digest != existing.SHA256 {
			return nil, himindjsonrpc.InternalError("MATERIALIZED_CONTENT_CHANGED: 已导入的项目副本发生变化")
		}
		flushMediaLibraryUsage(root, &existing)
		return map[string]any{"state": "registered", "artifact": existing, "path": workspaceRelativePath(root, existing.Path), "deduplicated": true, "usage_state": prior.UsageState}, nil
	}
	resolved, err := mediaLibraryConsume("media-library.asset.resolve", map[string]any{"ref": fixed})
	if err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	resolvedPath := asString(resolved["path"])
	ext := strings.ToLower(filepath.Ext(resolvedPath))
	if ext == "" || len(ext) > 12 {
		ext = ".bin"
	}
	identity, _ := json.Marshal([]string{projectID, asString(fixed["catalog_id"]), asString(fixed["version_id"]), role})
	digest := sha256.Sum256(identity)
	artifactID := firstNonEmpty(strings.TrimSpace(in.ArtifactID), "artifact-"+hex.EncodeToString(digest[:16]))
	if !idPattern.MatchString(artifactID) {
		return nil, himindjsonrpc.InvalidParams("artifact_id contains unsupported characters")
	}
	relative := filepath.ToSlash(filepath.Join(metadataDir, artifactDir, artifactID+ext))
	// Refuse an artifact-ID collision before the service writes the project copy.
	target, err := workspaceFile(root, relative)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	if _, e := os.Stat(target + ".json"); e == nil {
		return nil, himindjsonrpc.InvalidParams("ARTIFACT_ID_CONFLICT: 此产物编号已被占用")
	}
	receipt, err := mediaLibraryConsume("media-library.asset.materialize", map[string]any{"ref": fixed, "workspace_root": root, "relative_path": relative, "consumer": mediaLibraryConsumer, "idempotency_key": projectID + "/" + artifactID})
	if err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	if filepath.Clean(asString(receipt["path"])) != filepath.Clean(target) {
		return nil, himindjsonrpc.InternalError("MATERIALIZATION_PATH_INVALID: 物化回执路径不一致")
	}
	actual, err := fileSHA256(target)
	if err != nil || actual != asString(receipt["sha256"]) {
		return nil, himindjsonrpc.InternalError("MATERIALIZATION_HASH_INVALID: 项目副本摘要不一致")
	}
	kind := mime.TypeByExtension(ext)
	if kind == "" {
		kind = firstNonEmpty(asString(record["kind"]), "application") + "/octet-stream"
	}
	item, err := makeArtifact(artifactID, kind, target, projectID, "media-library", true)
	if err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	item.Title = firstNonEmpty(strings.TrimSpace(in.Title), asString(record["title"]), filepath.Base(resolvedPath))
	item.Role = role
	rights := asMap(receipt["license_snapshot"])
	item.ExternalAssetRef = &externalAssetRef{Schema: "himind.video.external-asset-ref.v1", Source: "media-library", SourceLibraryID: asString(fixed["library_id"]), SourceAssetID: firstNonEmpty(asString(record["entry_id"]), external.SourceAssetID), SourceKind: asString(record["kind"]), SHA256: actual, Title: item.Title, FixedRef: fixed, MaterializationReceipt: receipt, MaterializedPath: relative, MaterializationMode: "copy", LicenseName: asString(rights["name"]), LicenseURL: asString(rights["url"]), RightsSnapshotAt: now(), Fingerprint: fmt.Sprintf("%s:%s:%s", asString(fixed["catalog_id"]), asString(fixed["asset_id"]), asString(fixed["version_id"])), UsageState: "pending"}
	// The artifact sidecar is the durable usage outbox. Register it before sending
	// the receipt; a retry only replays usage, never reimports or calls a model.
	if err = writeArtifactRecord(target+".json", item); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	flushMediaLibraryUsage(root, &item)
	return map[string]any{"state": "registered", "artifact": item, "path": relative, "usage_state": item.ExternalAssetRef.UsageState}, nil
}

func flushMediaLibraryUsage(root string, item *artifact) {
	ref := item.ExternalAssetRef
	if ref == nil || ref.UsageState == "recorded" {
		return
	}
	_, err := mediaLibraryConsume("media-library.asset.usage.record", map[string]any{"consumer": mediaLibraryConsumer, "idempotency_key": item.ProjectID + "/" + item.ID, "materialization_id": ref.MaterializationReceipt["materialization_id"], "consumer_ref": map[string]any{"schema": "himind.video.asset-use.v1", "project_id": item.ProjectID, "artifact_id": item.ID, "role": item.Role}})
	if err != nil {
		ref.UsageState = "pending"
		ref.UsageError = err.Error()
	} else {
		ref.UsageState = "recorded"
		ref.UsageError = ""
	}
	if err = writeArtifactRecord(item.Path+".json", *item); err != nil {
		ref.UsageState = "pending"
		ref.UsageError = err.Error()
	}
}
