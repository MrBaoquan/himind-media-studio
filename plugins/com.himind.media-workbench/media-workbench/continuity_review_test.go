package main

import "testing"

func continuityReviewTestShots(takeID string) []map[string]any {
	return []map[string]any{
		{"id": "shot01", "selected_take_id": "take-a", "takes": []any{map[string]any{"id": "take-a", "sha256": "aaa", "path": "a.mp4"}}},
		{"id": "shot02", "selected_take_id": takeID, "takes": []any{map[string]any{"id": takeID, "sha256": "bbb", "path": "b.mp4"}}},
	}
}

func TestContinuityReviewBecomesStaleWhenTakeChanges(t *testing.T) {
	shots := continuityReviewTestShots("take-b")
	fingerprint := continuityReviewFingerprint(shots[0], shots[1])
	review := map[string]any{
		"schema": continuityReviewSchema, "status": "approved", "algorithm": continuityReviewAlgorithm,
		"review_fingerprint": fingerprint,
	}
	pair := visualContinuityPair{PreviousShotID: "shot01", NextShotID: "shot02", Warnings: []string{"PHASH_DISTANCE_HIGH"}}
	pairs := []visualContinuityPair{pair}
	applyContinuityReviews(shots, pairs)
	if pairs[0].ReviewStatus != "pending" {
		t.Fatalf("unreviewed pair status = %q", pairs[0].ReviewStatus)
	}
	shots[1]["continuity_review"] = review
	pairs[0].ReviewStatus = ""
	applyContinuityReviews(shots, pairs)
	if pairs[0].ReviewStatus != "approved" {
		t.Fatalf("matching review status = %q", pairs[0].ReviewStatus)
	}
	shots[1]["selected_take_id"] = "take-c"
	shots[1]["takes"] = []any{map[string]any{"id": "take-c", "sha256": "ccc", "path": "c.mp4"}}
	applyContinuityReviews(shots, pairs)
	if pairs[0].ReviewStatus != "stale" {
		t.Fatalf("changed take review status = %q", pairs[0].ReviewStatus)
	}
}

func TestContinuityReviewStrictPolicyOnlyBlocksUnresolvedRisk(t *testing.T) {
	pending := []any{map[string]any{
		"previous_shot_id": "shot01", "next_shot_id": "shot02", "warnings": []any{"PHASH_DISTANCE_HIGH"}, "review_status": "pending",
	}}
	blockers := continuityReviewBlockers("strict", pending)
	if len(blockers) != 1 || asString(blockers[0]["code"]) != "CONTINUITY_REVIEW_PENDING" {
		t.Fatalf("pending blockers = %#v", blockers)
	}
	pending[0].(map[string]any)["review_status"] = "waived"
	if blockers := continuityReviewBlockers("strict", pending); len(blockers) != 0 {
		t.Fatalf("waived blockers = %#v", blockers)
	}
	pending[0].(map[string]any)["review_status"] = "stale"
	blockers = continuityReviewBlockers("strict", pending)
	if len(blockers) != 1 || asString(blockers[0]["code"]) != "CONTINUITY_REVIEW_STALE" {
		t.Fatalf("stale blockers = %#v", blockers)
	}
	if blockers := continuityReviewBlockers("advisory", pending); len(blockers) != 0 {
		t.Fatalf("advisory blockers = %#v", blockers)
	}
}

func TestContinuityReviewSummaryTracksProgress(t *testing.T) {
	pairs := []any{
		map[string]any{"review_status": "approved"},
		map[string]any{"review_status": "waived"},
		map[string]any{"review_status": "pending"},
		map[string]any{"review_status": "stale"},
	}
	summary := continuityReviewSummary(pairs)
	if numberValue(summary["reviewed"]) != 2 || numberValue(summary["progress_percent"]) != 50 || numberValue(summary["stale"]) != 1 {
		t.Fatalf("summary = %#v", summary)
	}
}

func TestContinuityReviewSavedStatesUseStrictPolicy(t *testing.T) {
	item := creativePackage{Production: map[string]any{"continuity_review_policy": "strict"}, Storyboard: map[string]any{"shots": []any{
		map[string]any{"id": "shot01"},
		map[string]any{"id": "shot02", "continuity_review": map[string]any{"status": "approved"}},
		map[string]any{"id": "shot03", "continuity_review": map[string]any{"status": "retake"}},
		map[string]any{"id": "shot04"},
	}}}
	summary, blockers := savedContinuityReviewState(item)
	if summary["policy"] != "strict" || numberValue(summary["pending"]) != 1 || numberValue(summary["retake"]) != 1 {
		t.Fatalf("summary = %#v", summary)
	}
	codes := make([]string, len(blockers))
	for index := range blockers {
		codes[index] = asString(blockers[index]["code"])
	}
	if len(blockers) != 2 || !containsStringValue(codes, "CONTINUITY_REVIEW_PENDING") || !containsStringValue(codes, "CONTINUITY_RETAKE_REQUIRED") {
		t.Fatalf("blockers = %#v", blockers)
	}
	item.Production = map[string]any{"continuity_review_policy": "advisory"}
	if _, blockers := savedContinuityReviewState(item); len(blockers) != 0 {
		t.Fatalf("advisory blockers = %#v", blockers)
	}
	item.Production = map[string]any{"continuity_review_policy": "strict"}
	item.Storyboard = map[string]any{"shots": []any{
		map[string]any{"id": "shot01"},
		map[string]any{"id": "shot02", "continuity_review": map[string]any{"status": "approved"}},
		map[string]any{"id": "shot03", "continuity_review": map[string]any{"status": "waived"}},
	}}
	if _, blockers := savedContinuityReviewState(item); len(blockers) != 0 {
		t.Fatalf("approved/waived blockers = %#v", blockers)
	}
}
