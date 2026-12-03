package main

import (
	"fmt"
	"os"
	"strings"

	"himind-plugin/media-workbench/internal/himindjsonrpc"
)

// normalizeIdentityContracts derives a conservative identity contract for
// legacy creative packages. Existing explicit contracts are never overwritten.
func normalizeIdentityContracts(item *creativePackage) {
	if item == nil {
		return
	}
	characters := asMapSlice(item.Characters["items"])
	characterDefaults := map[string]map[string]any{}
	for _, character := range characters {
		characterID := strings.TrimSpace(asString(character["id"]))
		if characterID == "" {
			continue
		}
		lock, hasLock := character["identity_lock"].(map[string]any)
		if !hasLock || lock == nil {
			refs := asStringSlice(character["reference_assets"])
			status := "draft"
			if strings.TrimSpace(asString(character["status"])) == "approved" && len(refs) >= 2 {
				status = "approved"
			}
			lock = map[string]any{
				"identity_id": characterID, "status": status,
				"canonical_asset_ids": refs,
				"approved_views":      identityViewsFromRefs(refs),
				"immutable_traits":    []any{"face", "hair", "body"},
				"wardrobe_states":     []any{map[string]any{"id": "default", "label": "默认服装", "reference_assets": refs, "status": status}},
				"derived_from_legacy": true,
			}
			character["identity_lock"] = lock
		}
		characterDefaults[characterID] = lock
	}
	for _, shot := range asMapSlice(asMap(item.Storyboard)["shots"]) {
		lock, hasLock := shot["continuity_lock"].(map[string]any)
		if !hasLock || lock == nil {
			characterIDs := asStringSlice(shot["character_ids"])
			stateItems := make([]any, 0, len(characterIDs))
			identityRefs := make([]string, 0)
			for _, characterID := range characterIDs {
				characterLock := characterDefaults[characterID]
				wardrobeStateID := "default"
				if states := asMapSlice(characterLock["wardrobe_states"]); len(states) > 0 {
					wardrobeStateID = firstNonEmpty(strings.TrimSpace(asString(states[0]["id"])), "default")
				}
				stateItems = append(stateItems, map[string]any{"character_id": characterID, "wardrobe_state_id": wardrobeStateID})
				for _, ref := range asStringSlice(characterLock["canonical_asset_ids"]) {
					identityRefs = appendUnique(identityRefs, ref)
				}
			}
			continuity := asMap(shot["continuity"])
			anchor := strings.TrimSpace(asString(continuity["first_frame_ref"]))
			if anchor == "" {
				for _, ref := range asStringSlice(shot["asset_refs"]) {
					if isShotImagePath(ref) {
						anchor = ref
						break
					}
				}
			}
			anchorStatus := "needs_review"
			if anchor != "" && strings.TrimSpace(asString(continuity["review_status"])) == "approved" {
				anchorStatus = "approved"
			}
			sceneStateID := strings.TrimSpace(asString(shot["scene_id"]))
			if sceneStateID == "" {
				for _, ref := range asStringSlice(shot["reference_assets"]) {
					if strings.HasPrefix(ref, "asset-scene-") {
						sceneStateID = ref
						break
					}
				}
			}
			lock = map[string]any{
				"character_states": stateItems, "identity_asset_ids": identityRefs,
				"anchor_ref": anchor, "anchor_status": anchorStatus,
				"scene_state_id":    sceneStateID,
				"previous_shot_id":  strings.TrimSpace(asString(continuity["previous_shot_id"])),
				"previous_take_id":  strings.TrimSpace(asString(continuity["previous_take_id"])),
				"generation_policy": "anchor_first", "derived_from_legacy": true,
				"locked": anchor != "" && anchorStatus == "approved",
			}
			shot["continuity_lock"] = lock
		}
	}
}

func identityViewsFromRefs(refs []string) []any {
	seen := map[string]bool{}
	views := make([]any, 0)
	for _, ref := range refs {
		lower := strings.ToLower(ref)
		view := ""
		switch {
		case strings.Contains(lower, "front"):
			view = "front"
		case strings.Contains(lower, "side"):
			view = "side"
		case strings.Contains(lower, "back"):
			view = "back"
		case strings.Contains(lower, "three") || strings.Contains(lower, "quarter"):
			view = "three_quarter"
		}
		if view != "" && !seen[view] {
			seen[view] = true
			views = append(views, view)
		}
	}
	if len(views) == 0 && len(refs) > 0 {
		views = append(views, "custom")
	}
	return views
}

func creativeContinuityAudit(root string, item creativePackage) map[string]any {
	characters := asMapSlice(item.Characters["items"])
	characterByID := map[string]map[string]any{}
	assetPaths := map[string]string{}
	for _, asset := range asMapSlice(item.Assets["items"]) {
		if id := strings.TrimSpace(asString(asset["id"])); id != "" {
			assetPaths[id] = strings.TrimSpace(asString(asset["path"]))
		}
	}
	blockers := make([]string, 0)
	warnings := make([]string, 0)
	for _, character := range characters {
		id := strings.TrimSpace(asString(character["id"]))
		if id == "" {
			continue
		}
		characterByID[id] = character
		lock := asMap(character["identity_lock"])
		refs := asStringSlice(lock["canonical_asset_ids"])
		if len(refs) == 0 {
			blockers = append(blockers, "IDENTITY_REFERENCE_MISSING: "+id)
		} else {
			if len(refs) < 2 {
				warnings = append(warnings, "IDENTITY_VIEW_COVERAGE_LOW: "+id)
			}
			for _, ref := range refs {
				path := ref
				if mapped := assetPaths[ref]; mapped != "" {
					path = mapped
				}
				if path == "" {
					continue
				}
				resolved, err := workspaceFile(root, path)
				if err != nil {
					warnings = append(warnings, "IDENTITY_REFERENCE_UNRESOLVED: "+id+" "+ref)
					continue
				}
				if info, statErr := os.Stat(resolved); statErr != nil || info.IsDir() {
					warnings = append(warnings, "IDENTITY_REFERENCE_MISSING_FILE: "+id+" "+ref)
				}
			}
		}
		if strings.TrimSpace(asString(lock["status"])) != "approved" {
			warnings = append(warnings, "IDENTITY_NOT_APPROVED: "+id)
		}
	}
	shots := asMapSlice(asMap(item.Storyboard)["shots"])
	shotByID := map[string]map[string]any{}
	for _, shot := range shots {
		shotByID[strings.TrimSpace(asString(shot["id"]))] = shot
	}
	items := make([]map[string]any, 0, len(shots))
	for _, shot := range shots {
		shotID := strings.TrimSpace(asString(shot["id"]))
		shotBlockers := make([]string, 0)
		shotWarnings := make([]string, 0)
		lock := asMap(shot["continuity_lock"])
		characterIDs := asStringSlice(shot["character_ids"])
		stateIDs := map[string]bool{}
		for _, state := range asMapSlice(lock["character_states"]) {
			stateIDs[strings.TrimSpace(asString(state["character_id"]))] = true
		}
		for _, characterID := range characterIDs {
			if characterByID[characterID] == nil {
				shotBlockers = append(shotBlockers, "SHOT_CHARACTER_UNKNOWN: "+characterID)
				continue
			}
			if !stateIDs[characterID] {
				shotBlockers = append(shotBlockers, "SHOT_CHARACTER_STATE_MISSING: "+characterID)
			}
		}
		anchor := strings.TrimSpace(asString(lock["anchor_ref"]))
		anchorStatus := strings.TrimSpace(asString(lock["anchor_status"]))
		if strings.TrimSpace(asString(shot["provider"])) == "ai.video" && anchor == "" {
			shotBlockers = append(shotBlockers, "SHOT_ANCHOR_MISSING")
		}
		if anchor != "" && anchorStatus != "approved" {
			shotWarnings = append(shotWarnings, "SHOT_ANCHOR_NOT_APPROVED")
		}
		previousID := strings.TrimSpace(asString(lock["previous_shot_id"]))
		if previousID != "" {
			previous := shotByID[previousID]
			if previous == nil {
				shotBlockers = append(shotBlockers, "PREVIOUS_SHOT_NOT_FOUND: "+previousID)
			} else {
				_, previousPath := selectedShotTakePath(previous)
				if previousPath == "" || !isShotVideoPath(previousPath) {
					shotBlockers = append(shotBlockers, "PREVIOUS_SHOT_VIDEO_TAKE_MISSING: "+previousID)
				}
			}
			if strings.TrimSpace(asString(asMap(shot["continuity"])["first_frame_ref"])) == "" {
				shotWarnings = append(shotWarnings, "CONTINUITY_FIRST_FRAME_NOT_PREPARED")
			}
		} else if len(characterIDs) > 0 && shotID != "shot01" {
			shotWarnings = append(shotWarnings, "PREVIOUS_SHOT_LINK_MISSING")
		}
		review := "passed"
		if len(shotBlockers) > 0 {
			review = "failed"
		} else if len(shotWarnings) > 0 {
			review = "needs_manual_review"
		}
		items = append(items, map[string]any{"shot_id": shotID, "review_status": review, "blockers": uniqueStrings(shotBlockers), "warnings": uniqueStrings(shotWarnings), "anchor_ref": anchor, "anchor_status": anchorStatus, "previous_shot_id": previousID})
		blockers = append(blockers, shotBlockers...)
		warnings = append(warnings, shotWarnings...)
	}
	blockers = uniqueStrings(blockers)
	warnings = uniqueStrings(warnings)
	score := 100 - len(blockers)*20 - len(warnings)*3
	if score < 0 {
		score = 0
	}
	state := "passed"
	if len(blockers) > 0 {
		state = "blocked"
	} else if len(warnings) > 0 {
		state = "needs_manual_review"
	}
	return map[string]any{"state": state, "passed": len(blockers) == 0, "score": score, "blockers": blockers, "warnings": warnings, "items": items, "characters": len(characters), "shots": len(shots), "review_policy": "automatic_warnings_manual_decision"}
}

func creativeContinuityAuditCapability(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	item, err := loadCreative(root, in.CreativeID)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	return creativeContinuityAudit(root, item), nil
}

func shotIdentityPreflightCapability(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	item, err := loadCreative(root, in.CreativeID)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	shotID := strings.TrimSpace(in.ShotID)
	if shotID == "" {
		return nil, himindjsonrpc.InvalidParams("shot_id is required")
	}
	audit := creativeContinuityAudit(root, item)
	var shot map[string]any
	var shotAudit map[string]any
	for _, candidate := range asMapSlice(asMap(item.Storyboard)["shots"]) {
		if strings.TrimSpace(asString(candidate["id"])) == shotID {
			shot = candidate
			break
		}
	}
	for _, candidate := range asMapSlice(audit["items"]) {
		if strings.TrimSpace(asString(candidate["shot_id"])) == shotID {
			shotAudit = candidate
			break
		}
	}
	if shot == nil {
		return nil, himindjsonrpc.InvalidParams("shot not found: " + shotID)
	}
	state := "ready"
	if len(asStringSlice(asMap(shotAudit)["blockers"])) > 0 {
		state = "blocked"
	} else if len(asStringSlice(asMap(shotAudit)["warnings"])) > 0 {
		state = "ready_with_warnings"
	}
	return map[string]any{"state": state, "shot": shot, "audit": shotAudit, "identity_context": asMap(shot["continuity_lock"]), "blockers": asMap(shotAudit)["blockers"], "warnings": asMap(shotAudit)["warnings"]}, nil
}

func identityPreflightError(shotID string, blockers []string) *himindjsonrpc.Error {
	return himindjsonrpc.InvalidParams(fmt.Sprintf("shot %s identity preflight failed: %s", shotID, strings.Join(blockers, ", ")))
}

func shotIdentityConfirmCapability(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	item, err := loadCreative(root, in.CreativeID)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	shotID := strings.TrimSpace(in.ShotID)
	audit := creativeContinuityAudit(root, item)
	var auditItem map[string]any
	for _, candidate := range asMapSlice(audit["items"]) {
		if strings.TrimSpace(asString(candidate["shot_id"])) == shotID {
			auditItem = candidate
			break
		}
	}
	if auditItem == nil {
		return nil, himindjsonrpc.InvalidParams("shot not found: " + shotID)
	}
	if blockers := asStringSlice(auditItem["blockers"]); len(blockers) > 0 {
		return map[string]any{"state": "blocked", "blockers": blockers, "audit": auditItem, "retryable": false}, nil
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
	lock := asMap(shot["continuity_lock"])
	lock["anchor_status"] = "approved"
	lock["locked"] = true
	lock["confirmed_at"] = now()
	lock["confirmed_by"] = "user"
	shot["continuity_lock"] = lock
	continuity := asMap(shot["continuity"])
	continuity["review_status"] = "approved"
	shot["continuity"] = continuity
	shots[selected] = shot
	storyboard := asMap(item.Storyboard)
	storyboard["shots"] = anyMapSlice(shots)
	item.Storyboard = storyboard
	item.Revision++
	item.Status = "draft"
	item.Approval = map[string]any{"approved_revision": 0}
	if err := writeCreative(root, &item); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	return map[string]any{"state": "approved", "creative": item, "shot": shot, "audit": creativeContinuityAudit(root, item)}, nil
}
