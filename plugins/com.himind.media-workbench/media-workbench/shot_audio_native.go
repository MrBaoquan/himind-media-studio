package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"himind-plugin/media-workbench/internal/himindjsonrpc"
)

func extractNativeAudioForTake(root, creativeID string, shot map[string]any, take map[string]any) map[string]any {
	shotID := strings.TrimSpace(asString(shot["id"]))
	takeID := strings.TrimSpace(asString(take["id"]))
	videoRef := strings.TrimSpace(asString(take["path"]))
	if videoRef == "" {
		videoRef = strings.TrimSpace(asString(asMap(take["generation_manifest"])["path"]))
	}
	meta := map[string]any{"schema": "himind.native-video-audio.v1", "shot_id": shotID, "take_id": takeID, "source_video_ref": videoRef, "extracted_at": now(), "default_gain_db": -18.0}
	if videoRef == "" || !isShotVideoPath(videoRef) {
		meta["status"] = "missing_video"
		return meta
	}
	source, err := workspaceFile(root, videoRef)
	if err != nil {
		meta["status"] = "missing_video"
		meta["message"] = err.Error()
		return meta
	}
	ffmpeg, err := toolPath("ffmpeg")
	if err != nil {
		meta["status"] = "error"
		meta["message"] = "ffmpeg not found"
		return meta
	}
	audioDir := filepath.Join(creativeRoot(root, creativeID), "assets", shotID, "audio")
	if err := os.MkdirAll(audioDir, 0755); err != nil {
		meta["status"] = "error"
		meta["message"] = err.Error()
		return meta
	}
	name := "native-" + sanitizeTimelineID(takeID) + ".m4a"
	target := filepath.Join(audioDir, name)
	command := exec.Command(ffmpeg, "-hide_banner", "-loglevel", "error", "-y", "-i", source, "-map", "0:a:0", "-vn", "-c:a", "aac", "-b:a", "128k", target)
	if output, runErr := command.CombinedOutput(); runErr != nil {
		meta["status"] = "no_audio"
		meta["message"] = strings.TrimSpace(string(output))
		return meta
	}
	qa, qaErr := analyzeAudio(target, 0)
	rel, _ := filepath.Rel(root, target)
	meta["path"] = filepath.ToSlash(rel)
	if qaErr != nil {
		meta["status"] = "error"
		meta["message"] = qaErr.Error()
		return meta
	}
	meta["status"] = "ready"
	meta["duration_seconds"] = qa.DurationSeconds
	meta["codec"] = qa.Codec
	meta["channels"] = qa.Channels
	meta["sample_rate"] = qa.SampleRate
	meta["integrated_lufs"] = qa.IntegratedLUFS
	meta["true_peak_dbtp"] = qa.TruePeakDBTP
	meta["max_volume_db"] = qa.MaxVolumeDB
	meta["warnings"] = qa.Warnings
	if qa.MaxVolumeDB == 0 || qa.MaxVolumeDB <= -90 {
		meta["status"] = "silent"
	}
	return meta
}

func creativeNativeAudioExtractAllCapability(in requestInput) (any, *himindjsonrpc.Error) {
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
	shots := asMapSlice(asMap(item.Storyboard)["shots"])
	items := make([]map[string]any, 0, len(shots))
	for _, shot := range shots {
		takes := asMapSlice(shot["takes"])
		selectedID := strings.TrimSpace(asString(shot["selected_take_id"]))
		if selectedID == "" {
			continue
		}
		selected := -1
		for index, take := range takes {
			if strings.TrimSpace(asString(take["id"])) == selectedID {
				selected = index
				break
			}
		}
		if selected < 0 {
			continue
		}
		take := takes[selected]
		meta := extractNativeAudioForTake(root, item.ID, shot, take)
		manifest := asMap(take["generation_manifest"])
		manifest["native_audio"] = meta
		take["generation_manifest"] = manifest
		takes[selected] = take
		shot["takes"] = anyMapSlice(takes)
		if strings.TrimSpace(asString(asMap(shot["generation_manifest"])["video_job_id"])) == strings.TrimSpace(asString(manifest["video_job_id"])) || selectedID == asString(take["id"]) {
			shotManifest := asMap(shot["generation_manifest"])
			shotManifest["native_audio"] = meta
			shot["generation_manifest"] = shotManifest
		}
		items = append(items, meta)
	}
	storyboard := asMap(item.Storyboard)
	storyboard["shots"] = anyMapSlice(shots)
	item.Storyboard = storyboard
	item.Revision++
	item.Status = "draft"
	item.Approval = map[string]any{"approved_revision": 0}
	if err := writeCreative(root, &item); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	ready, silent, missing := 0, 0, 0
	for _, item := range items {
		switch asString(item["status"]) {
		case "ready":
			ready++
		case "silent":
			silent++
		default:
			missing++
		}
	}
	return map[string]any{"state": "ready", "creative": item, "items": items, "total": len(items), "ready": ready, "silent": silent, "missing": missing}, nil
}
