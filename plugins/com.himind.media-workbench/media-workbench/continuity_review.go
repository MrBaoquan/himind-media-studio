package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"

	"himind-plugin/media-workbench/internal/himindjsonrpc"
)

const (
	continuityReviewAlgorithm = "dct_phash+gray_histogram+brightness+ssim"
	continuityReviewSchema    = "himind.continuity-review.v1"
)

func continuityReviewPolicy(item creativePackage) string {
	policy := strings.ToLower(strings.TrimSpace(asString(asMap(item.Production)["continuity_review_policy"])))
	if policy == "strict" {
		return "strict"
	}
	return "advisory"
}

func continuityReviewFingerprint(previous, next map[string]any) string {
	previousTake, previousPath := selectedShotTakePath(previous)
	nextTake, nextPath := selectedShotTakePath(next)
	parts := []string{
		"algorithm=" + continuityReviewAlgorithm,
		"previous=" + strings.TrimSpace(asString(previous["id"])) + "|" + strings.TrimSpace(asString(previousTake["id"])) + "|" + firstNonEmpty(asString(previousTake["sha256"]), previousPath),
		"next=" + strings.TrimSpace(asString(next["id"])) + "|" + strings.TrimSpace(asString(nextTake["id"])) + "|" + firstNonEmpty(asString(nextTake["sha256"]), nextPath),
	}
	sum := sha256.Sum256([]byte(strings.Join(parts, "\n")))
	return hex.EncodeToString(sum[:])
}

func effectiveContinuityReviewStatus(review map[string]any, fingerprint string) string {
	if len(review) == 0 {
		return "pending"
	}
	if strings.TrimSpace(asString(review["schema"])) != continuityReviewSchema ||
		strings.TrimSpace(asString(review["algorithm"])) != continuityReviewAlgorithm ||
		strings.TrimSpace(asString(review["review_fingerprint"])) != fingerprint {
		return "stale"
	}
	switch strings.ToLower(strings.TrimSpace(asString(review["status"]))) {
	case "pending", "approved", "waived", "retake":
		return strings.ToLower(strings.TrimSpace(asString(review["status"])))
	default:
		return "pending"
	}
}

func applyContinuityReviews(shots []map[string]any, pairs []visualContinuityPair) {
	for index := range pairs {
		previous, previousOK := shotByID(shots, pairs[index].PreviousShotID)
		next, nextOK := shotByID(shots, pairs[index].NextShotID)
		if !previousOK || !nextOK {
			pairs[index].ReviewStatus = "stale"
			continue
		}
		review := asMap(next["continuity_review"])
		pairs[index].ManualReview = review
		pairs[index].ReviewStatus = effectiveContinuityReviewStatus(review, continuityReviewFingerprint(previous, next))
	}
}

func visualContinuityPairsAny(pairs []visualContinuityPair) []any {
	items := make([]any, len(pairs))
	for index := range pairs {
		items[index] = map[string]any{
			"previous_shot_id": pairs[index].PreviousShotID,
			"next_shot_id":     pairs[index].NextShotID,
			"metrics":          pairs[index].Metrics,
			"warnings":         pairs[index].Warnings,
			"automatic_status": pairs[index].AutomaticStatus,
			"review_status":    pairs[index].ReviewStatus,
			"manual_review":    pairs[index].ManualReview,
		}
	}
	return items
}

func continuityReviewSummary(pairs []any) map[string]any {
	summary := map[string]any{
		"total": len(pairs), "pending": 0, "stale": 0, "approved": 0,
		"waived": 0, "retake": 0, "reviewed": 0, "progress_percent": 0,
	}
	for _, raw := range pairs {
		pair := asMap(raw)
		status := strings.ToLower(strings.TrimSpace(asString(pair["review_status"])))
		if status == "" {
			status = "pending"
		}
		summary[status] = numberValue(summary[status]) + 1
		if status == "approved" || status == "waived" || status == "retake" {
			summary["reviewed"] = numberValue(summary["reviewed"]) + 1
		}
	}
	if total := numberValue(summary["total"]); total > 0 {
		summary["progress_percent"] = int(float64(numberValue(summary["reviewed"])) / float64(total) * 100)
	}
	return summary
}

func continuityReviewBlockers(policy string, pairs []any) []map[string]any {
	if strings.ToLower(strings.TrimSpace(policy)) != "strict" {
		return nil
	}
	blockers := make([]map[string]any, 0)
	for _, raw := range pairs {
		pair := asMap(raw)
		status := strings.ToLower(strings.TrimSpace(asString(pair["review_status"])))
		warnings := asStringSlice(pair["warnings"])
		if len(warnings) == 0 && status != "retake" {
			continue
		}
		if status == "approved" || status == "waived" {
			continue
		}
		code := "CONTINUITY_REVIEW_PENDING"
		message := fmt.Sprintf("%s → %s 存在未处理连续性风险", asString(pair["previous_shot_id"]), asString(pair["next_shot_id"]))
		switch status {
		case "stale":
			code = "CONTINUITY_REVIEW_STALE"
			message = fmt.Sprintf("%s → %s 的复核已因 Take 或算法变化失效", asString(pair["previous_shot_id"]), asString(pair["next_shot_id"]))
		case "retake":
			code = "CONTINUITY_RETAKE_REQUIRED"
			message = fmt.Sprintf("%s → %s 已要求重拍，完成前不能交付", asString(pair["previous_shot_id"]), asString(pair["next_shot_id"]))
		}
		blockers = append(blockers, issue(code, "storyboard", message, "完成人工复核或切换为非 strict 策略"))
	}
	return blockers
}

// savedContinuityReviewState evaluates only review decisions already stored on
// the storyboard. It is deterministic and does not depend on extracting frames.
func savedContinuityReviewState(item creativePackage) (map[string]any, []map[string]any) {
	policy := continuityReviewPolicy(item)
	shots := asMapSlice(asMap(item.Storyboard)["shots"])
	pairs := make([]any, 0, max(0, len(shots)-1))
	for index := 1; index < len(shots); index++ {
		review := asMap(shots[index]["continuity_review"])
		status := "pending"
		if value := strings.ToLower(strings.TrimSpace(asString(review["status"]))); value == "pending" || value == "approved" || value == "waived" || value == "retake" {
			status = value
		}
		pairs = append(pairs, map[string]any{
			"previous_shot_id": asString(shots[index-1]["id"]),
			"next_shot_id":     asString(shots[index]["id"]),
			"review_status":    status,
			"warnings":         []any{"SAVED_REVIEW_STATE"},
		})
	}
	summary := continuityReviewSummary(pairs)
	summary["policy"] = policy
	if numberValue(summary["pending"]) > 0 || numberValue(summary["retake"]) > 0 {
		summary["state"] = "needs_review"
	} else {
		summary["state"] = "ready"
	}
	return summary, continuityReviewBlockers(policy, pairs)
}
func creativeContinuityReviewGate(root string, item creativePackage) ([]map[string]any, map[string]any) {
	savedSummary, savedBlockers := savedContinuityReviewState(item)
	if len(savedBlockers) > 0 {
		return savedBlockers, savedSummary
	}
	policy := continuityReviewPolicy(item)
	payload, rpcErr := visualizeContinuityAuditCapability(requestInput{WorkspaceRoot: root, CreativeID: item.ID})
	if rpcErr != nil {
		return []map[string]any{issue("CONTINUITY_AUDIT_FAILED", "storyboard", rpcErr.Message, "修复视觉连续性审计后重试")}, map[string]any{"policy": policy, "state": "error"}
	}
	audit := asMap(payload)
	pairs := asAnySlice(audit["pairs"])
	summary := continuityReviewSummary(pairs)
	summary["policy"] = policy
	summary["state"] = asString(audit["review_state"])
	return continuityReviewBlockers(policy, pairs), summary
}

func continuityReviewUpdateCapability(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	item, err := loadCreative(root, in.CreativeID)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	if expected := strings.TrimSpace(in.ExpectedUpdatedAt); expected != "" && expected != item.UpdatedAt {
		return nil, himindjsonrpc.InvalidParams("creative was changed; refresh creative.get before updating")
	}
	shotID := strings.TrimSpace(in.ShotID)
	action := strings.ToLower(strings.TrimSpace(in.ReviewAction))
	switch action {
	case "pending", "approved", "waived", "retake":
	default:
		return nil, himindjsonrpc.InvalidParams("review_action must be pending, approved, waived or retake")
	}
	note := strings.TrimSpace(in.Note)
	if (action == "waived" || action == "retake") && note == "" {
		return nil, himindjsonrpc.InvalidParams("note is required for waived or retake")
	}
	payload, rpcErr := visualizeContinuityAuditCapability(requestInput{WorkspaceRoot: root, CreativeID: item.ID})
	if rpcErr != nil {
		return nil, rpcErr
	}
	audit := asMap(payload)
	pair, found := continuityPairForShot(asAnySlice(audit["pairs"]), shotID)
	if !found {
		return nil, himindjsonrpc.InvalidParams("no continuity pair found for shot: " + shotID)
	}
	shots := asMapSlice(asMap(item.Storyboard)["shots"])
	nextIndex := shotIndexByID(shots, shotID)
	if nextIndex < 0 {
		return nil, himindjsonrpc.InvalidParams("shot not found: " + shotID)
	}
	previousIndex := nextIndex - 1
	if previousIndex < 0 {
		return nil, himindjsonrpc.InvalidParams("shot has no previous shot: " + shotID)
	}
	previous, next := shots[previousIndex], shots[nextIndex]
	previousTake, _ := selectedShotTakePath(previous)
	nextTake, _ := selectedShotTakePath(next)
	nextRevision := item.Revision + 1
	reviewer := firstNonEmpty(strings.TrimSpace(in.Reviewer), "local-user")
	review := map[string]any{
		"schema": continuityReviewSchema, "status": action,
		"previous_shot_id": asString(previous["id"]), "next_shot_id": shotID,
		"previous_take_id": asString(previousTake["id"]), "next_take_id": asString(nextTake["id"]),
		"review_fingerprint": continuityReviewFingerprint(previous, next),
		"algorithm":          continuityReviewAlgorithm, "warnings": asStringSlice(pair["warnings"]),
		"metrics": asMap(pair["metrics"]), "reviewer": reviewer,
		"reviewed_at": now(), "note": note, "creative_revision": nextRevision,
	}
	if action == "pending" {
		review["reviewer"] = ""
		review["reviewed_at"] = ""
	}
	next["continuity_review"] = review
	continuity := asMap(next["continuity"])
	continuity["review_status"] = action
	continuity["previous_shot_id"] = asString(previous["id"])
	next["continuity"] = continuity
	if action == "retake" {
		next["retake_task"] = map[string]any{
			"id": newID("retake"), "state": "requested", "reason": note,
			"target_shot_id": shotID, "target_take_id": asString(nextTake["id"]),
			"previous_shot_id": asString(previous["id"]), "created_at": now(),
			"created_by": reviewer, "review_fingerprint": review["review_fingerprint"],
		}
	} else if task := asMap(next["retake_task"]); len(task) > 0 && asString(task["state"]) == "requested" {
		if action == "approved" || action == "waived" {
			task["state"] = "resolved"
		} else {
			task["state"] = "cancelled"
		}
		task["updated_at"] = now()
		next["retake_task"] = task
	}
	shots[nextIndex] = next
	storyboard := asMap(item.Storyboard)
	storyboard["shots"] = anyMapSlice(shots)
	item.Storyboard = storyboard
	item.Revision = nextRevision
	item.Status = "draft"
	item.Approval = map[string]any{"approved_revision": 0}
	if err := writeCreative(root, &item); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	updatedAudit, updatedErr := visualizeContinuityAuditCapability(requestInput{WorkspaceRoot: root, CreativeID: item.ID})
	if updatedErr != nil {
		return nil, updatedErr
	}
	return map[string]any{"state": "updated", "creative": item, "shot": next, "audit": updatedAudit, "retake_task": asMap(next["retake_task"])}, nil
}

func continuityPolicySetCapability(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	item, err := loadCreative(root, in.CreativeID)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	policy := strings.ToLower(strings.TrimSpace(in.ReviewPolicy))
	if policy != "advisory" && policy != "strict" {
		return nil, himindjsonrpc.InvalidParams("review_policy must be advisory or strict")
	}
	production := asMap(item.Production)
	production["continuity_review_policy"] = policy
	item.Production = production
	item.Revision++
	item.Status = "draft"
	item.Approval = map[string]any{"approved_revision": 0}
	if err := writeCreative(root, &item); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	return map[string]any{"state": "updated", "creative": item, "review_policy": policy}, nil
}

func continuityPairForShot(pairs []any, shotID string) (map[string]any, bool) {
	for _, raw := range pairs {
		pair := asMap(raw)
		if strings.TrimSpace(asString(pair["next_shot_id"])) == strings.TrimSpace(shotID) {
			return pair, true
		}
	}
	return map[string]any{}, false
}

func asAnySlice(value any) []any {
	if values, ok := value.([]any); ok {
		return values
	}
	return nil
}

func shotByID(shots []map[string]any, shotID string) (map[string]any, bool) {
	index := shotIndexByID(shots, shotID)
	if index < 0 {
		return map[string]any{}, false
	}
	return shots[index], true
}

func shotIndexByID(shots []map[string]any, shotID string) int {
	for index, shot := range shots {
		if strings.TrimSpace(asString(shot["id"])) == strings.TrimSpace(shotID) {
			return index
		}
	}
	return -1
}
