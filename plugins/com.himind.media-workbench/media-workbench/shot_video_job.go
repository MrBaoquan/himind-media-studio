package main

import (
	"fmt"
	"strings"

	"himind-plugin/media-workbench/internal/himindjsonrpc"
)

// shotVideoJobUpdate persists the provider job identity and coarse request
// metadata without rewriting the whole storyboard from the UI.
func shotVideoJobUpdate(in requestInput) (any, *himindjsonrpc.Error) {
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
	jobID := strings.TrimSpace(in.JobID)
	state := strings.ToLower(strings.TrimSpace(in.Status))
	if shotID == "" || jobID == "" {
		return nil, himindjsonrpc.InvalidParams("shot_id and job_id are required")
	}
	switch state {
	case "queued", "running", "succeeded", "failed", "canceled":
	default:
		return nil, himindjsonrpc.InvalidParams("status must be queued, running, succeeded, failed or canceled")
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
	job := map[string]any{}
	if previous := asMap(shot["video_job"]); strings.TrimSpace(asString(previous["job_id"])) == jobID {
		for key, value := range previous {
			job[key] = value
		}
	}
	job["job_id"], job["state"], job["progress"], job["updated_at"] = jobID, state, in.Progress, now()
	if in.Provider != "" {
		job["provider"] = strings.TrimSpace(in.Provider)
		shot["provider"] = strings.TrimSpace(in.Provider)
	}
	if in.Model != "" {
		job["model"] = strings.TrimSpace(in.Model)
	}
	if in.Error != "" {
		job["error"] = strings.TrimSpace(in.Error)
	}
	if in.Prompt != "" {
		job["prompt"] = strings.TrimSpace(in.Prompt)
	}
	for key, value := range in.Manifest {
		job[key] = value
	}
	shot["video_job_id"] = jobID
	shot["video_job_state"] = state
	shot["video_job"] = job
	switch state {
	case "queued", "running":
		shot["status"] = "generating"
	case "succeeded":
		shot["status"] = "generated"
	case "failed":
		shot["status"] = "failed"
	case "canceled":
		shot["status"] = "planned"
	}
	patch := map[string]any{"video_job_id": jobID, "video_job_state": state, "video_job_progress": in.Progress, "video_job_updated_at": job["updated_at"]}
	if in.Provider != "" {
		patch["provider"] = strings.TrimSpace(in.Provider)
		patch["source"] = "agent.media.video.generate"
	}
	if in.Model != "" {
		patch["model"] = strings.TrimSpace(in.Model)
	}
	if in.Prompt != "" {
		patch["prompt"] = strings.TrimSpace(in.Prompt)
	}
	if len(in.ReferenceAssets) > 0 {
		patch["reference_assets"] = append([]string(nil), in.ReferenceAssets...)
	}
	if in.DurationSeconds > 0 {
		patch["duration_seconds"] = in.DurationSeconds
	}
	if in.Error != "" {
		patch["error"] = strings.TrimSpace(in.Error)
	}
	for key, value := range in.Manifest {
		patch[key] = value
	}

	takes := asMapSlice(shot["takes"])
	selectedTakeID := strings.TrimSpace(asString(shot["selected_take_id"]))
	matchingTake := -1
	for index, take := range takes {
		if strings.TrimSpace(asString(asMap(take["generation_manifest"])["video_job_id"])) == jobID {
			matchingTake = index
			manifest := asMap(take["generation_manifest"])
			for key, value := range patch {
				manifest[key] = value
			}
			take["generation_manifest"] = manifest
			take["model"] = firstNonEmpty(asString(patch["model"]), asString(take["model"]))
			takes[index] = take
			break
		}
	}
	if matchingTake >= 0 {
		shot["takes"] = anyMapSlice(takes)
	}
	if matchingTake < 0 || selectedTakeID == "" || selectedTakeID == asString(takes[matchingTake]["id"]) {
		manifest := asMap(shot["generation_manifest"])
		for key, value := range patch {
			manifest[key] = value
		}
		shot["generation_manifest"] = manifest
	}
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
	return map[string]any{"state": state, "creative": item, "shot": shot, "job": job, "revision": item.Revision, "persisted": fmt.Sprintf("video_job_id=%s", jobID)}, nil
}
