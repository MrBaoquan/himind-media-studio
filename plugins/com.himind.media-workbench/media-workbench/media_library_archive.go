package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"himind-plugin/media-workbench/internal/himindjsonrpc"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type mediaArchivePolicy struct {
	Schema    string `json:"schema"`
	Enabled   bool   `json:"enabled"`
	LibraryID string `json:"library_id"`
}
type mediaArchiveIntent struct {
	ID         string         `json:"id"`
	State      string         `json:"state"`
	SourceHash string         `json:"source_sha256"`
	Request    map[string]any `json:"request"`
	Result     map[string]any `json:"result,omitempty"`
	Error      string         `json:"error,omitempty"`
	CreatedAt  string         `json:"created_at"`
	UpdatedAt  string         `json:"updated_at"`
	MediaJobID string         `json:"media_job_id,omitempty"`
}

var mediaLibraryArchiveSubmit = invokeHostCapability

func archiveDirectory(root string) string { return filepath.Join(root, metadataDir, "archive-outbox") }
func loadMediaArchivePolicy(root string) (mediaArchivePolicy, error) {
	p := mediaArchivePolicy{Schema: "himind.video.archive-policy.v1"}
	err := readJSON(filepath.Join(root, metadataDir, "archive-policy.json"), &p)
	if os.IsNotExist(err) {
		return p, nil
	}
	return p, err
}
func mediaArchiveCapability(action string, in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	if action == "configure" {
		policy := mediaArchivePolicy{Schema: "himind.video.archive-policy.v1", Enabled: asBool(in.Document["enabled"]), LibraryID: strings.TrimSpace(asString(in.Document["library_id"]))}
		if policy.Enabled && policy.LibraryID == "" {
			return nil, himindjsonrpc.InvalidParams("启用自动归档前请选择目标资源库")
		}
		if err = writeArchiveJSON(filepath.Join(root, metadataDir, "archive-policy.json"), policy); err != nil {
			return nil, himindjsonrpc.InternalError(err.Error())
		}
		return map[string]any{"state": "saved", "policy": policy, "rule": "selected_takes_only", "historical_backfill": false}, nil
	}
	if action == "retry" {
		if !idPattern.MatchString(in.JobID) {
			return nil, himindjsonrpc.InvalidParams("归档任务编号无效")
		}
		var intent mediaArchiveIntent
		if err = readJSON(filepath.Join(archiveDirectory(root), in.JobID+".json"), &intent); err != nil {
			return nil, himindjsonrpc.InternalError(err.Error())
		}
		items := asMapSlice(intent.Request["items"])
		if intent.MediaJobID == "" && len(items) == 1 && asString(items[0]["origin_type"]) == "render" {
			_, err = flushMediaArchive(root, in.JobID)
		} else {
			err = submitMediaArchive(root, in.JobID)
		}
		if err != nil {
			return nil, himindjsonrpc.InternalError(err.Error())
		}
	}
	if action == "reconcile" {
		// Recover the persisted creative/outbox commit gap without rendering or
		// invoking a model. The caller names the creative; no historical bulk scan.
		item, loadErr := loadCreative(root, in.CreativeID)
		if loadErr != nil {
			return nil, himindjsonrpc.InvalidParams(loadErr.Error())
		}
		if err = queueAcceptedMediaArchives(root, item); err != nil {
			return nil, himindjsonrpc.InternalError(err.Error())
		}
		var prior map[string]any
		projectionPath := filepath.Join(archiveDirectory(root), "projection-error.json")
		if readJSON(projectionPath, &prior) == nil && asString(prior["creative_id"]) == item.ID {
			_ = writeArchiveJSON(projectionPath, map[string]any{"creative_id": item.ID, "state": "reconciled", "updated_at": now()})
		}
	}
	policy, err := loadMediaArchivePolicy(root)
	if err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	entries, _ := os.ReadDir(archiveDirectory(root))
	items := []mediaArchiveIntent{}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasPrefix(entry.Name(), "archive-") || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		var intent mediaArchiveIntent
		if readJSON(filepath.Join(archiveDirectory(root), entry.Name()), &intent) == nil {
			if intent.MediaJobID != "" && intent.State != "completed" {
				if value, e := mediaLibraryArchiveSubmit("media-library.ingest.status", map[string]any{"job_id": intent.MediaJobID}); e == nil {
					applyMediaIngestStatus(&intent, value)
				}
			}
			items = append(items, intent)
		}
	}
	var projectionError map[string]any
	_ = readJSON(filepath.Join(archiveDirectory(root), "projection-error.json"), &projectionError)
	return map[string]any{"policy": policy, "items": items, "projection_error": projectionError, "rules": []string{"delivery", "selected_ai_take"}}, nil
}

func enqueueMediaArchive(root, occurrence, library, source, hash, title, kind, origin string, manifest map[string]any) (*mediaArchiveIntent, error) {
	sum := sha256.Sum256([]byte(library + "|" + occurrence + "|" + hash))
	id := "archive-" + hex.EncodeToString(sum[:16])
	path := filepath.Join(archiveDirectory(root), id+".json")
	unlock, err := lockArchiveIntent(root, id)
	if err != nil {
		return nil, err
	}
	defer unlock()
	var prior mediaArchiveIntent
	if err = readJSON(path, &prior); err == nil {
		return &prior, nil
	} else if !os.IsNotExist(err) {
		return nil, err
	}
	batchID := firstNonEmpty(asString(manifest["creative_id"]), asString(manifest["project_id"]), occurrence)
	intent := &mediaArchiveIntent{ID: id, State: "pending", SourceHash: hash, CreatedAt: now(), UpdatedAt: now(), Request: map[string]any{"library_id": library, "mode": "copy", "actor": "media-workbench", "items": []any{map[string]any{"local_path": source, "provider": "himind-media-workbench", "provider_id": occurrence, "kind": kind, "title": title, "author": "HiMind Media Studio", "license_name": "project generated; authorization unknown", "idempotency_key": id, "origin_type": origin, "batch": title, "batch_id": batchID, "manifest": manifest, "tags": []string{"creative-workbench", origin}}}}}
	if err = writeArchiveJSON(path, intent); err != nil {
		return nil, err
	}
	return intent, nil
}

func flushMediaArchive(root, id string) (map[string]any, error) {
	unlock, err := lockArchiveIntent(root, id)
	if err != nil {
		return nil, err
	}
	defer unlock()
	path := filepath.Join(archiveDirectory(root), id+".json")
	var intent mediaArchiveIntent
	if err = readJSON(path, &intent); err != nil {
		return nil, err
	}
	if intent.State == "completed" {
		return intent.Result, nil
	}
	fail := func(e error) (map[string]any, error) {
		intent.State = "failed"
		intent.Error = e.Error()
		intent.UpdatedAt = now()
		_ = writeArchiveJSON(path, &intent)
		return nil, e
	}
	items := asMapSlice(intent.Request["items"])
	if len(items) != 1 {
		return fail(fmt.Errorf("归档输入清单无效"))
	}
	digest, err := fileSHA256(asString(items[0]["local_path"]))
	if err != nil || digest != intent.SourceHash {
		return fail(fmt.Errorf("CONTENT_CHANGED: 待归档文件已丢失或变化；不会重新生成"))
	}
	intent.State = "running"
	intent.Error = ""
	intent.UpdatedAt = now()
	if err = writeArchiveJSON(path, &intent); err != nil {
		return nil, err
	}
	result, err := deliveryMediaLibraryAdopt("media-library.asset.adopt", intent.Request)
	if err != nil {
		return fail(err)
	}
	if asString(result["state"]) == "blocked" || len(asMapSlice(result["failed"])) > 0 || len(asMapSlice(result["saved"])) == 0 {
		return fail(fmt.Errorf("媒体库未完成归档: %v", result))
	}
	intent.State = "completed"
	intent.Result = result
	intent.Error = ""
	intent.UpdatedAt = now()
	if err = writeArchiveJSON(path, &intent); err != nil {
		return nil, err
	}
	return result, nil
}

func submitMediaArchive(root, id string) error {
	// A broker belongs to this invocation. Submit durable work while it is
	// alive; the library owns hashing/copying after this process returns.
	unlock, err := lockArchiveIntent(root, id)
	if err != nil {
		return err
	}
	defer unlock()
	path := filepath.Join(archiveDirectory(root), id+".json")
	var intent mediaArchiveIntent
	if err = readJSON(path, &intent); err != nil {
		return err
	}
	if intent.State == "completed" {
		return nil
	}
	items := asMapSlice(intent.Request["items"])
	if len(items) != 1 {
		return fmt.Errorf("归档输入清单无效")
	}
	item := items[0]
	input := map[string]any{"library_id": intent.Request["library_id"], "producer": "com.himind.media-workbench", "idempotency_key": intent.ID, "source_path": item["local_path"], "expected_sha256": intent.SourceHash, "origin_type": item["origin_type"], "batch": item["batch"], "title": item["title"], "author": item["author"], "license_name": item["license_name"], "manifest": item["manifest"], "tags": item["tags"]}
	if value := asString(item["batch_id"]); value != "" {
		input["batch_id"] = value
	}
	method := "media-library.ingest.start"
	if intent.MediaJobID != "" {
		method = "media-library.ingest.retry"
		input = map[string]any{"job_id": intent.MediaJobID}
	}
	value, callErr := mediaLibraryArchiveSubmit(method, input)
	if callErr != nil {
		intent.State, intent.Error = "failed", callErr.Error()
	} else {
		if jobID := asString(value["job_id"]); jobID != "" {
			intent.MediaJobID = jobID
		}
		if intent.MediaJobID == "" {
			callErr = fmt.Errorf("媒体库未返回持久入库任务编号")
			intent.State, intent.Error = "failed", callErr.Error()
		} else {
			applyMediaIngestStatus(&intent, value)
		}
	}
	intent.UpdatedAt = now()
	if err = writeArchiveJSON(path, &intent); err != nil {
		return err
	}
	return callErr
}

func applyMediaIngestStatus(intent *mediaArchiveIntent, value map[string]any) {
	if receipt := asMap(value["receipt"]); asString(receipt["entry_id"]) != "" {
		intent.State, intent.Error = "completed", ""
		intent.Result = map[string]any{"saved": []any{map[string]any{"id": receipt["entry_id"], "ref": receipt["ref"], "ingest_receipt": receipt}}, "state": "completed"}
	} else if asString(value["state"]) == "failed" || asString(value["state"]) == "canceled" {
		intent.State, intent.Error = "failed", firstNonEmpty(asString(value["error"]), "媒体库入库未完成")
	} else {
		intent.State, intent.Error = "running", ""
	}
}

func queueAcceptedMediaArchives(root string, item creativePackage) error {
	policy, err := loadMediaArchivePolicy(root)
	if err != nil {
		return err
	}
	if !policy.Enabled {
		return nil
	}
	for _, shot := range asMapSlice(item.Storyboard["shots"]) {
		selected := asString(shot["selected_take_id"])
		if selected == "" {
			continue
		}
		for _, take := range asMapSlice(shot["takes"]) {
			if asString(take["id"]) != selected || asBool(take["mock"]) {
				continue
			}
			generation := asMap(take["generation_manifest"])
			provider := firstNonEmpty(asString(take["provider"]), asString(generation["provider"]))
			if provider == "" || !(strings.HasPrefix(provider, "ai.") || asString(take["model"]) != "" || asString(generation["model"]) != "") {
				continue
			}
			source, err := workspaceFile(root, asString(take["path"]))
			if err != nil {
				return err
			}
			hash := asString(take["sha256"])
			if len(hash) != 64 {
				return fmt.Errorf("采用的 Take 缺少完整摘要")
			}
			manifest := map[string]any{"schema": "himind.video.archive-origin.v1", "origin_type": "generation", "creative_id": item.ID, "creative_revision": item.Revision, "creative_updated_at": item.UpdatedAt, "shot_id": asString(shot["id"]), "take_id": selected, "provider": provider, "model": firstNonEmpty(asString(take["model"]), asString(generation["model"])), "prompt": firstNonEmpty(asString(take["prompt"]), asString(generation["prompt"])), "media_job_id": firstNonEmpty(asString(take["media_id"]), asString(generation["job_id"])), "reference_assets": take["reference_assets"], "output_sha256": hash, "qa": take["qa"], "license_state": "unknown", "usage_state": "unknown"}
			for _, key := range []string{"seed", "parameters", "service_id", "execution_id", "input_refs", "cost", "usage"} {
				if value, ok := generation[key]; ok {
					manifest[key] = value
				}
			}
			intent, err := enqueueMediaArchive(root, item.ID+"/"+asString(shot["id"])+"/"+selected, policy.LibraryID, source, hash, item.Title, firstNonEmpty(asString(take["kind"]), "video"), "generation", manifest)
			if err != nil {
				return err
			}
			if intent.State != "completed" {
				if err = submitMediaArchive(root, intent.ID); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func writeArchiveJSON(path string, value any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".archive-*.tmp")
	if err != nil {
		return err
	}
	name := f.Name()
	defer os.Remove(name)
	if _, err = f.Write(append(data, '\n')); err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(name, path)
}

func recordArchiveProjection(root string, item creativePackage) {
	if err := queueAcceptedMediaArchives(root, item); err != nil {
		_ = writeArchiveJSON(filepath.Join(archiveDirectory(root), "projection-error.json"), map[string]any{"creative_id": item.ID, "message": err.Error(), "updated_at": time.Now().Format(time.RFC3339)})
	}
}

func deliveryArchiveManifest(root, projectID string, item *artifact, hash string) map[string]any {
	manifest := map[string]any{"schema": "himind.video.archive-origin.v1", "origin_type": "render", "project_id": projectID, "output_sha256": hash, "license_state": "unknown"}
	if p, err := loadProject(root, projectID); err == nil {
		manifest["project_snapshot"] = p
	}
	if item != nil {
		manifest["artifact_id"] = item.ID
		manifest["renderer"] = item.Renderer
		manifest["lineage"] = item.Lineage
		manifest["qa_snapshot"] = item.QualityReport
		manifest["quality_status"] = item.QualityStatus
	}
	inputs := []any{}
	for _, input := range projectArtifacts(root, projectID) {
		if input.ExternalAssetRef != nil {
			inputs = append(inputs, map[string]any{"artifact_id": input.ID, "sha256": input.SHA256, "fixed_ref": input.ExternalAssetRef.FixedRef, "materialization_receipt": input.ExternalAssetRef.MaterializationReceipt, "license_name": input.ExternalAssetRef.LicenseName})
		}
	}
	manifest["input_assets"] = inputs
	return manifest
}
