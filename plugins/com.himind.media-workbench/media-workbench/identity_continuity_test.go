package main

import "testing"

func TestIdentityContractsBackfillFromLegacyCreative(t *testing.T) {
	root := t.TempDir()
	created, rpcErr := creativeCreate(requestInput{WorkspaceRoot: root, Title: "身份契约", Brief: map[string]any{"goal": "兼容派生"}})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	item := created.(map[string]any)["creative"].(creativePackage)
	_, rpcErr = creativeUpdate(requestInput{WorkspaceRoot: root, CreativeID: item.ID, Section: "characters", Value: map[string]any{"items": []any{map[string]any{
		"id": "char-lin", "name": "林澈", "status": "approved", "reference_assets": []any{"asset-lin-front", "asset-lin-side"},
	}}}})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	_, rpcErr = creativeUpdate(requestInput{WorkspaceRoot: root, CreativeID: item.ID, Section: "storyboard", Value: map[string]any{"shots": []any{map[string]any{
		"id": "shot01", "provider": "ai.video", "status": "planned", "character_ids": []any{"char-lin"}, "asset_refs": []any{"assets/shot01.jpg"},
	}}}})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	loaded, err := loadCreative(root, item.ID)
	if err != nil {
		t.Fatal(err)
	}
	character := asMapSlice(asMap(loaded.Characters)["items"])[0]
	lock := asMap(character["identity_lock"])
	if asString(lock["identity_id"]) != "char-lin" || len(asStringSlice(lock["canonical_asset_ids"])) != 2 {
		t.Fatalf("identity lock not derived: lock=%#v characters=%#v", lock, loaded.Characters)
	}
	shot := asMapSlice(asMap(loaded.Storyboard)["shots"])[0]
	shotLock := asMap(shot["continuity_lock"])
	if asString(shotLock["anchor_ref"]) != "assets/shot01.jpg" || len(asMapSlice(shotLock["character_states"])) != 1 {
		t.Fatalf("continuity lock not derived: %#v", shotLock)
	}
}

func TestContinuityAuditReportsMissingCharacterStateAndPreviousTake(t *testing.T) {
	root := t.TempDir()
	item := creativePackage{
		ID: "creative-test", Characters: map[string]any{"items": []any{map[string]any{"id": "char-lin", "identity_lock": map[string]any{"identity_id": "char-lin", "status": "approved", "canonical_asset_ids": []any{"lin-front.jpg"}}}}},
		Storyboard: map[string]any{"shots": []any{
			map[string]any{"id": "shot01", "provider": "ai.video", "character_ids": []any{"char-lin"}, "continuity_lock": map[string]any{"anchor_ref": "shot01.jpg", "anchor_status": "needs_review", "character_states": []any{map[string]any{"character_id": "char-lin"}}}},
			map[string]any{"id": "shot02", "provider": "ai.video", "character_ids": []any{"char-lin"}, "continuity_lock": map[string]any{"anchor_ref": "shot02.jpg", "previous_shot_id": "shot01"}},
		}},
	}
	audit := creativeContinuityAudit(root, item)
	if audit["state"] != "blocked" {
		t.Fatalf("expected blocked audit: %#v", audit)
	}
	blockers := asStringSlice(audit["blockers"])
	if !containsAnyIdentityItem(blockers, "SHOT_CHARACTER_STATE_MISSING: char-lin") || !containsAnyIdentityItem(blockers, "PREVIOUS_SHOT_VIDEO_TAKE_MISSING: shot01") {
		t.Fatalf("missing expected blockers: %#v", blockers)
	}
}

func containsAnyIdentityItem(items []string, target string) bool {
	for _, item := range items {
		if item == target {
			return true
		}
	}
	return false
}
