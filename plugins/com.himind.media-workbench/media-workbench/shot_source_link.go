package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"himind-plugin/media-workbench/internal/himindjsonrpc"
)

type creativeWriteFileSnapshot struct {
	path   string
	data   []byte
	exists bool
}

func shotSourceLinkCapability(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	item, err := loadCreative(root, in.CreativeID)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	if in.CreativeRevision < 1 || item.Revision != in.CreativeRevision {
		return nil, himindjsonrpc.InvalidParams("creative revision changed; reload before linking source media")
	}
	if in.SourceAction != "attach" && in.SourceAction != "detach" {
		return nil, himindjsonrpc.InvalidParams("source_action must be attach or detach")
	}
	shotID := strings.TrimSpace(in.ShotID)
	if shotID == "" {
		return nil, himindjsonrpc.InvalidParams("shot_id is required")
	}
	ref := strings.TrimSpace(in.SourceManifestRef)
	manifestPath, err := atelierSourceManifestPath(root, ref)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	manifestPath, err = workspaceFile(root, manifestPath)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	unlockManifest := lockSourceManifestWrite(manifestPath)
	defer unlockManifest()
	manifestBytes, err := os.ReadFile(manifestPath)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams("source manifest not found: " + ref)
	}
	manifest, err := loadAtelierSourceManifest(root, ref)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	assetID := strings.TrimSpace(asString(manifest["asset_id"]))
	if !validSourceAssetID(assetID) {
		return nil, himindjsonrpc.InvalidParams("source manifest asset_id is missing or invalid")
	}

	shots := asMapSlice(asMap(item.Storyboard)["shots"])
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

	usage := asMap(manifest["usage"])
	usageShotIDs := asStringSlice(usage["shot_ids"])
	shot := shots[selected]
	shotAssetIDs := asStringSlice(shot["source_asset_ids"])
	assets := asMapSlice(asMap(item.Assets)["items"])
	assetIndex := -1
	for index, asset := range assets {
		id := strings.TrimSpace(asString(asset["id"]))
		sourceRef := strings.TrimSpace(asString(asset["source_manifest_ref"]))
		if id == assetID || sourceRef == ref {
			if (id != "" && id != assetID) || (sourceRef != "" && sourceRef != ref) {
				return nil, himindjsonrpc.InvalidParams("source asset identity conflicts with an existing CreativePackage Asset")
			}
			assetIndex = index
		}
	}

	changed := false
	if in.SourceAction == "attach" {
		if asString(manifest["status"]) == "blocked" || asString(manifest["status"]) == "archived" {
			return nil, himindjsonrpc.InvalidParams("blocked or archived source media cannot be linked to a shot")
		}
		if sourcePermissionState(manifest, sourcePermissionDraftUse) == "denied" {
			return nil, himindjsonrpc.InvalidParams("source manifest explicitly denies use in this project draft")
		}
		kind := strings.ToLower(strings.TrimSpace(asString(manifest["kind"])))
		if kind != "image" && kind != "video" {
			return nil, himindjsonrpc.InvalidParams("only image and video sources can be linked to a shot")
		}
		integrity, verifyErr := verifyAtelierSourceFile(root, ref)
		if verifyErr != nil {
			return nil, himindjsonrpc.InvalidParams(verifyErr.Error())
		}
		if asString(integrity["state"]) != "verified" {
			return nil, himindjsonrpc.InvalidParams("source integrity check failed: " + asString(integrity["state_label"]))
		}
		projectID := strings.TrimSpace(asString(item.Links["project_id"]))
		existingProjectID := strings.TrimSpace(asString(usage["project_id"]))
		if projectID != "" && existingProjectID != "" && projectID != existingProjectID {
			return nil, himindjsonrpc.InvalidParams("source manifest is already assigned to another project")
		}
		for _, existingID := range shotAssetIDs {
			if existingID != assetID {
				return nil, himindjsonrpc.InvalidParams("shot already has another source asset; remove it before replacing")
			}
		}
		path := strings.TrimSpace(asString(manifest["path"]))
		if path == "" {
			return nil, himindjsonrpc.InvalidParams("source manifest path is required")
		}
		rights := asMap(manifest["rights"])
		asset := map[string]any{}
		if assetIndex >= 0 {
			for key, value := range assets[assetIndex] {
				asset[key] = value
			}
		} else {
			asset["status"] = "draft"
			changed = true
		}
		assetFields := map[string]string{
			"id": assetID, "type": kind, "path": path, "source": "source_manifest",
			"source_manifest_ref": ref, "provider": asString(asMap(manifest["source"])["provider"]),
			"license": asString(rights["license"]),
			"sha256":  strings.ToLower(strings.TrimSpace(asString(asMap(manifest["integrity"])["sha256"]))),
		}
		for key, value := range assetFields {
			if asString(asset[key]) != value {
				changed = true
			}
			asset[key] = value
		}
		if assetIndex >= 0 {
			assets[assetIndex] = asset
		} else {
			assets = append(assets, asset)
		}
		item.Assets["items"] = mapsToAny(assets)
		beforeShotAssets := len(shotAssetIDs)
		shotAssetIDs = appendUnique(shotAssetIDs, assetID)
		if len(shotAssetIDs) != beforeShotAssets {
			changed = true
		}
		if strings.TrimSpace(asString(shot["selected_source_asset_id"])) != assetID {
			changed = true
		}
		shot["source_asset_ids"] = shotAssetIDs
		shot["selected_source_asset_id"] = assetID
		beforeUsage := len(usageShotIDs)
		usageShotIDs = appendUnique(usageShotIDs, shotID)
		if len(usageShotIDs) != beforeUsage {
			changed = true
		}
		if projectID != "" {
			if existingProjectID == "" {
				changed = true
			}
			usage["project_id"] = projectID
		}
	} else {
		beforeAssets := len(shotAssetIDs)
		filtered := make([]string, 0, beforeAssets)
		for _, existingID := range shotAssetIDs {
			if existingID != assetID {
				filtered = append(filtered, existingID)
			}
		}
		if len(filtered) != beforeAssets {
			changed = true
		}
		shot["source_asset_ids"] = filtered
		if strings.TrimSpace(asString(shot["selected_source_asset_id"])) == assetID {
			shot["selected_source_asset_id"] = ""
			changed = true
		}
		beforeUsage := len(usageShotIDs)
		filteredUsage := make([]string, 0, beforeUsage)
		for _, existingID := range usageShotIDs {
			if existingID != shotID {
				filteredUsage = append(filteredUsage, existingID)
			}
		}
		if len(filteredUsage) != beforeUsage {
			changed = true
		}
		usageShotIDs = filteredUsage
	}
	usage["shot_ids"] = usageShotIDs
	manifest["usage"] = usage
	shots[selected] = shot
	rawShots := make([]any, len(shots))
	for index, value := range shots {
		rawShots[index] = value
	}
	storyboard := asMap(item.Storyboard)
	storyboard["shots"] = rawShots
	item.Storyboard = storyboard

	if !changed {
		return map[string]any{
			"state": "unchanged", "changed": false, "creative": item,
			"source_manifest_ref": ref, "shot_id": shotID,
			"rights_status":  asString(asMap(manifest["rights"])["status"]),
			"commercial_use": asMap(manifest["rights"])["commercial_use"],
			"permissions":    sourcePermissionStates(manifest),
		}, nil
	}

	item.Revision++
	item.Status = "draft"
	item.Approval = map[string]any{"approved_revision": 0}
	production := asMap(item.Production)
	if strings.TrimSpace(asString(production["timeline_take_fingerprint"])) != "" {
		production["timeline_stale"] = true
	}
	item.Production = production

	snapshot, err := snapshotCreativeWriteFiles(root, item)
	if err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	if err := writeJSON(manifestPath, manifest); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	projectAtelierSourceEdges(root, &item)
	if err := writeCreative(root, &item); err != nil {
		manifestRestoreErr := os.WriteFile(manifestPath, manifestBytes, 0644)
		creativeRestoreErr := restoreCreativeWriteFiles(snapshot)
		return nil, himindjsonrpc.InternalError(compensatingWriteError(err, manifestRestoreErr, creativeRestoreErr))
	}
	state := "attached"
	if in.SourceAction == "detach" {
		state = "detached"
	}
	return map[string]any{
		"state": state, "changed": true, "creative": item, "shot": shot,
		"source_manifest_ref": ref, "source_asset_id": assetID,
		"rights_status":  asString(asMap(manifest["rights"])["status"]),
		"commercial_use": asMap(manifest["rights"])["commercial_use"],
		"permissions":    sourcePermissionStates(manifest),
	}, nil
}

func validSourceAssetID(value string) bool {
	if value == "" || len(value) > 128 {
		return false
	}
	for _, char := range value {
		if !((char >= 'a' && char <= 'z') || (char >= 'A' && char <= 'Z') || (char >= '0' && char <= '9') || char == '-' || char == '_') {
			return false
		}
	}
	return true
}

func mapsToAny(items []map[string]any) []any {
	out := make([]any, len(items))
	for index := range items {
		out[index] = items[index]
	}
	return out
}

func snapshotCreativeWriteFiles(root string, item creativePackage) ([]creativeWriteFileSnapshot, error) {
	dir := creativeRoot(root, item.ID)
	relativePaths := []string{
		filepath.Join(dir, "creative.json"),
		filepath.Join(dir, "revisions", fmt.Sprintf("r%04d.json", item.Revision)),
		filepath.Join(dir, "brief.md"), filepath.Join(dir, "script.md"),
		filepath.Join(dir, "directions.json"), filepath.Join(dir, "treatment.json"),
		filepath.Join(dir, "script-review.json"), filepath.Join(dir, "creative-feedback.json"),
		filepath.Join(dir, "story.json"), filepath.Join(dir, "characters.json"),
		filepath.Join(dir, "scenes.json"), filepath.Join(dir, "assets.json"),
		filepath.Join(dir, "asset-anchors.json"), filepath.Join(dir, "storyboard.json"),
		filepath.Join(dir, "storyboard-grid.json"), filepath.Join(dir, "atelier-canvas.json"),
		filepath.Join(dir, "atelier-proposals.json"),
	}
	files := make([]creativeWriteFileSnapshot, 0, len(relativePaths))
	for _, path := range relativePaths {
		data, err := os.ReadFile(path)
		if err != nil && !os.IsNotExist(err) {
			return nil, err
		}
		files = append(files, creativeWriteFileSnapshot{path: path, data: data, exists: err == nil})
	}
	return files, nil
}

func restoreCreativeWriteFiles(files []creativeWriteFileSnapshot) error {
	var failures []string
	for _, file := range files {
		if file.exists {
			if err := os.WriteFile(file.path, file.data, 0644); err != nil {
				failures = append(failures, err.Error())
			}
		} else if err := os.Remove(file.path); err != nil && !os.IsNotExist(err) {
			failures = append(failures, err.Error())
		}
	}
	if len(failures) > 0 {
		return fmt.Errorf("creative rollback failed: %s", strings.Join(failures, "; "))
	}
	return nil
}

func compensatingWriteError(writeErr, manifestRestoreErr, creativeRestoreErr error) string {
	message := "source link update failed: " + writeErr.Error()
	if manifestRestoreErr != nil {
		message += "; source manifest rollback failed: " + manifestRestoreErr.Error()
	}
	if creativeRestoreErr != nil {
		message += "; " + creativeRestoreErr.Error()
	}
	return message
}
