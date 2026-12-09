package main

import (
	"fmt"
	"path/filepath"
	"strings"

	"himind-plugin/media-workbench/internal/himindjsonrpc"
)

// shot_take.go owns the append-only take model. A generated file never replaces
// an earlier take; shot.selected_take_id is the only editorial pointer.
func normalizeShotTakes(shot map[string]any) {
	takes := asMapSlice(shot["takes"])
	if len(takes) > 0 {
		valid := make([]map[string]any, 0, len(takes))
		for _, take := range takes {
			path := strings.TrimSpace(asString(take["path"]))
			if path == "" {
				path = strings.TrimSpace(asString(asMap(take["generation_manifest"])["path"]))
			}
			kind := strings.ToLower(strings.TrimSpace(asString(take["kind"])))
			if path != "" {
				if kind == "" {
					kind = shotTakeKind(path)
				}
				if (kind == "video" && !isShotVideoPath(path)) || (kind == "image" && !isShotImagePath(path)) {
					continue
				}
				take["path"] = path
				take["kind"] = kind
			}
			valid = append(valid, take)
		}
		takes = valid
	}
	if len(takes) == 0 {
		manifest := asMap(shot["generation_manifest"])
		refs := asStringSlice(shot["asset_refs"])
		path := strings.TrimSpace(asString(manifest["path"]))
		if path == "" {
			for _, ref := range refs {
				if isShotVideoPath(ref) {
					path = ref
					break
				}
			}
		}
		if path != "" && isShotVideoPath(path) {
			sum := strings.TrimSpace(asString(manifest["sha256"]))
			takeID := shotTakeID(shot, sum, path, 1)
			take := map[string]any{
				"id": takeID, "status": "selected", "path": path, "sha256": sum,
				"kind": "video", "provider": asString(manifest["provider"]),
				"model": asString(manifest["model"]), "prompt": asString(manifest["prompt"]),
				"media_id":            asString(manifest["media_id"]),
				"reference_assets":    asStringSlice(manifest["reference_assets"]),
				"generation_manifest": manifest, "created_at": asString(shot["produced_at"]),
				"legacy_backfill": true,
			}
			takes = []map[string]any{take}
			shot["selected_take_id"] = takeID
		}
	}
	if len(takes) > 0 {
		selectedID := strings.TrimSpace(asString(shot["selected_take_id"]))
		hadSelection := selectedID != ""
		selectedExists := false
		for _, take := range takes {
			if selectedID != "" && strings.TrimSpace(asString(take["id"])) == selectedID {
				selectedExists = true
				break
			}
		}
		if selectedID == "" || !selectedExists {
			selectedID = ""
			for _, take := range takes {
				if strings.TrimSpace(asString(take["status"])) == "selected" {
					selectedID = strings.TrimSpace(asString(take["id"]))
					break
				}
			}
		}
		if selectedID == "" && hadSelection {
			selectedID = strings.TrimSpace(asString(takes[0]["id"]))
		}
		for index, take := range takes {
			if selectedID != "" && strings.TrimSpace(asString(take["id"])) == selectedID {
				takes[index]["status"] = "selected"
			} else if strings.TrimSpace(asString(take["status"])) != "rejected" {
				takes[index]["status"] = "candidate"
			}
		}
		shot["selected_take_id"] = selectedID
		shot["takes"] = anyMapSlice(takes)
	} else {
		shot["takes"] = []any{}
		shot["selected_take_id"] = ""
	}
	if asMap(shot["continuity"]) == nil || shot["continuity"] == nil {
		shot["continuity"] = map[string]any{}
	}
}

func upsertShotTake(shot map[string]any, in requestInput, relative, sum string, manifest map[string]any, ext string) map[string]any {
	takes := asMapSlice(shot["takes"])
	for _, take := range takes {
		if sum != "" && strings.TrimSpace(asString(take["sha256"])) == sum {
			if strings.TrimSpace(in.Status) == "selected" {
				// Re-selecting an equivalent result can still carry newer
				// lineage metadata from the current operation. Keep the Take
				// immutable in identity while replacing its provenance map.
				take["generation_manifest"] = manifest
				take["provider"] = firstNonEmpty(strings.TrimSpace(in.Provider), asString(take["provider"]))
				take["model"] = strings.TrimSpace(in.Model)
				take["prompt"] = strings.TrimSpace(in.Prompt)
				take["mock"] = in.Mock
				_ = selectShotTake(shot, asString(take["id"]))
			}
			return take
		}
	}
	count := len(takes) + 1
	kind := shotTakeKind(relative)
	takeID := shotTakeID(shot, sum, relative, count)
	status := "candidate"
	selectedID := strings.TrimSpace(asString(shot["selected_take_id"]))
	selectedIsPlayable := false
	for _, existing := range takes {
		if selectedID != "" && strings.TrimSpace(asString(existing["id"])) == selectedID && isShotVideoPath(asString(existing["path"])) {
			selectedIsPlayable = true
			break
		}
	}
	explicitSelection := strings.TrimSpace(in.Status) == "selected"
	if explicitSelection {
		for index := range takes {
			if strings.TrimSpace(asString(takes[index]["status"])) != "rejected" {
				takes[index]["status"] = "candidate"
			}
		}
		status = "selected"
		selectedID = takeID
		shot["selected_take_id"] = selectedID
		shot["generation_manifest"] = manifest
		shot["asset_meta"] = manifest
	} else if !in.keepCandidate && (selectedID == "" || (kind == "video" && !selectedIsPlayable)) {
		status = "selected"
		selectedID = takeID
		shot["selected_take_id"] = selectedID
		shot["generation_manifest"] = manifest
		shot["asset_meta"] = manifest
	}
	take := map[string]any{
		"id": takeID, "status": status, "path": relative, "sha256": sum, "kind": kind,
		"provider": firstNonEmpty(strings.TrimSpace(in.Provider), "ai.image"),
		"model":    strings.TrimSpace(in.Model), "prompt": strings.TrimSpace(in.Prompt),
		"media_id": strings.TrimSpace(in.MediaID), "reference_assets": append([]string(nil), in.ReferenceAssets...),
		"generation_manifest": manifest, "created_at": now(), "mock": in.Mock,
	}
	takes = append(takes, take)
	shot["takes"] = anyMapSlice(takes)
	return take
}

func selectShotTake(shot map[string]any, takeID string) error {
	takes := asMapSlice(shot["takes"])
	selected := -1
	for index, take := range takes {
		if strings.TrimSpace(asString(take["id"])) == takeID {
			selected = index
			break
		}
	}
	if selected < 0 {
		return fmt.Errorf("take not found: %s", takeID)
	}
	for index := range takes {
		if index == selected {
			takes[index]["status"] = "selected"
		} else if strings.TrimSpace(asString(takes[index]["status"])) != "rejected" {
			takes[index]["status"] = "candidate"
		}
	}
	take := takes[selected]
	shot["takes"] = anyMapSlice(takes)
	shot["selected_take_id"] = takeID
	shot["generation_manifest"] = asMap(take["generation_manifest"])
	shot["asset_meta"] = asMap(take["generation_manifest"])
	shot["provider"] = asString(take["provider"])
	shot["prompt"] = asString(take["prompt"])
	if path := strings.TrimSpace(asString(take["path"])); path != "" {
		refs := asStringSlice(shot["asset_refs"])
		shot["asset_refs"] = appendUnique(refs, path)
	}
	return nil
}

func shotTakeSelectCapability(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	unlock, lockErr := lockCreativeMutationIfNeeded(root, in.CreativeID)
	if lockErr != nil {
		return nil, himindjsonrpc.InternalError(lockErr.Error())
	}
	defer unlock()
	item, err := loadCreative(root, in.CreativeID)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	if err := ensureCreativeSnapshot(root, item.ID, in.ExpectedUpdatedAt); err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	shotID := strings.TrimSpace(in.ShotID)
	takeID := strings.TrimSpace(in.TakeID)
	if shotID == "" || takeID == "" {
		return nil, himindjsonrpc.InvalidParams("shot_id and take_id are required")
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
	shot := shots[selected]
	action := strings.ToLower(strings.TrimSpace(in.TakeAction))
	if action == "" {
		action = "select"
	}
	switch action {
	case "select":
		targetTake := map[string]any{}
		for _, take := range asMapSlice(shot["takes"]) {
			if strings.TrimSpace(asString(take["id"])) == takeID {
				targetTake = take
				break
			}
		}
		if blocker := shotTakeQARequirement(root, targetTake); blocker != "" {
			return nil, himindjsonrpc.InvalidParams(shotTakeQARequirementMessage(blocker))
		}
		if err := selectShotTake(shot, takeID); err != nil {
			return nil, himindjsonrpc.InvalidParams(err.Error())
		}
		shot["selected_source_asset_id"] = ""
		shot["status"] = "generated"
		resolveContinuityRetakeOnTakeSelection(shot, takeID, firstNonEmpty(strings.TrimSpace(in.Reviewer), "local-user"))
	case "reject":
		takes := asMapSlice(shot["takes"])
		found := false
		for index, take := range takes {
			if strings.TrimSpace(asString(take["id"])) == takeID {
				takes[index]["status"] = "rejected"
				found = true
				if strings.TrimSpace(asString(shot["selected_take_id"])) == takeID {
					shot["selected_take_id"] = ""
				}
				break
			}
		}
		if !found {
			return nil, himindjsonrpc.InvalidParams("take not found: " + takeID)
		}
		shot["takes"] = anyMapSlice(takes)
	default:
		return nil, himindjsonrpc.InvalidParams("action must be select or reject")
	}
	shots[selected] = shot
	storyboard := asMap(item.Storyboard)
	storyboard["shots"] = anyMapSlice(shots)
	item.Storyboard = storyboard
	production := asMap(item.Production)
	storedFingerprint := strings.TrimSpace(asString(production["timeline_take_fingerprint"]))
	fingerprint := creativeTakeFingerprint(item)
	production["timeline_stale"] = storedFingerprint != "" && storedFingerprint != fingerprint
	item.Production = production
	item.Revision++
	item.Status = "draft"
	item.Approval = map[string]any{"approved_revision": 0}
	if err := writeCreative(root, &item); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	return map[string]any{"state": "ready", "creative": item, "shot": shot, "selected_take_id": shot["selected_take_id"], "timeline_stale": production["timeline_stale"]}, nil
}

func anyMapSlice(items []map[string]any) []any {
	raw := make([]any, len(items))
	for index, item := range items {
		raw[index] = item
	}
	return raw
}

func shotTakeID(shot map[string]any, sum, path string, ordinal int) string {
	base := strings.TrimSpace(sum)
	if base == "" {
		base = strings.TrimSpace(path)
	}
	if base == "" {
		base = fmt.Sprintf("%s-%d", asString(shot["id"]), ordinal)
	}
	base = strings.NewReplacer("/", "-", "\\", "-", ".", "-", "_", "-").Replace(base)
	if len(base) > 16 {
		base = base[:16]
	}
	return "take-" + base
}

func isShotVideoPath(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".mp4", ".webm", ".mov":
		return true
	}
	return false
}

func shotTakeKind(path string) string {
	if isShotVideoPath(path) {
		return "video"
	}
	if isShotImagePath(path) {
		return "image"
	}
	return "file"
}

func isShotImagePath(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".png", ".jpg", ".jpeg", ".webp", ".gif", ".svg":
		return true
	}
	return false
}

// resolveContinuityRetakeOnTakeSelection closes a requested retake only when
// editorial selection moves to a different, already archived take. Selecting
// the rejected take again is not evidence that the requested reshoot happened.
func resolveContinuityRetakeOnTakeSelection(shot map[string]any, takeID, reviewer string) {
	task := asMap(shot["retake_task"])
	if len(task) == 0 || strings.ToLower(strings.TrimSpace(asString(task["state"]))) != "requested" {
		return
	}
	if strings.TrimSpace(asString(task["target_take_id"])) == strings.TrimSpace(takeID) {
		return
	}
	selectedTake := map[string]any{}
	for _, take := range asMapSlice(shot["takes"]) {
		if strings.TrimSpace(asString(take["id"])) == strings.TrimSpace(takeID) {
			selectedTake = take
			break
		}
	}
	if len(selectedTake) == 0 || strings.ToLower(strings.TrimSpace(asString(selectedTake["kind"]))) != "video" {
		return
	}
	selectedPath := strings.TrimSpace(asString(selectedTake["path"]))
	if selectedPath == "" {
		selectedPath = strings.TrimSpace(asString(asMap(selectedTake["generation_manifest"])["path"]))
	}
	if selectedPath == "" {
		return
	}
	task["state"] = "resolved"
	task["resolved_take_id"] = strings.TrimSpace(takeID)
	task["resolved_take_sha256"] = asString(selectedTake["sha256"])
	task["resolved_at"] = now()
	task["resolved_by"] = reviewer
	task["updated_at"] = now()
	shot["retake_task"] = task
	shot["continuity_review"] = map[string]any{}
	continuity := asMap(shot["continuity"])
	continuity["review_status"] = "pending"
	continuity["retake_resolved_take_id"] = strings.TrimSpace(takeID)
	shot["continuity"] = continuity
}
