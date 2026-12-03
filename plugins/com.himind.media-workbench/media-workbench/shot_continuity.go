package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"himind-plugin/media-workbench/internal/himindjsonrpc"
)

func shotContinuityPrepareCapability(in requestInput) (any, *himindjsonrpc.Error) {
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
	if shotID == "" {
		return nil, himindjsonrpc.InvalidParams("shot_id is required")
	}
	shots := asMapSlice(asMap(item.Storyboard)["shots"])
	currentIndex, previousIndex := -1, -1
	previousID := strings.TrimSpace(in.PreviousShotID)
	for index, shot := range shots {
		id := strings.TrimSpace(asString(shot["id"]))
		if id == shotID {
			currentIndex = index
		}
		if previousID != "" && id == previousID {
			previousIndex = index
		}
	}
	if currentIndex < 0 {
		return nil, himindjsonrpc.InvalidParams("shot not found: " + shotID)
	}
	current := shots[currentIndex]
	continuity := asMap(current["continuity"])
	if previousID == "" {
		previousID = strings.TrimSpace(asString(continuity["previous_shot_id"]))
	}
	if previousID == "" {
		return nil, himindjsonrpc.InvalidParams("previous_shot_id is required")
	}
	if previousID == shotID {
		return nil, himindjsonrpc.InvalidParams("shot cannot follow itself")
	}
	if previousIndex < 0 {
		for index, shot := range shots {
			if strings.TrimSpace(asString(shot["id"])) == previousID {
				previousIndex = index
				break
			}
		}
	}
	if previousIndex < 0 {
		return nil, himindjsonrpc.InvalidParams("previous shot not found: " + previousID)
	}
	previous := shots[previousIndex]
	previousTakeID, videoPath := selectedShotVideoPath(previous)
	if videoPath == "" {
		return nil, himindjsonrpc.InvalidParams("previous shot has no selected video take: " + previousID)
	}
	sourcePath, err := workspaceFile(root, videoPath)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams("previous video: " + err.Error())
	}
	ffmpeg, err := toolPath("ffmpeg")
	if err != nil {
		return nil, himindjsonrpc.InternalError("ffmpeg not found in PATH")
	}
	targetRel := filepath.ToSlash(filepath.Join(".himind-media", "creatives", item.ID, "assets", shotID, "continuity", "previous-"+sanitizeTimelineID(previousTakeID)+"-last.jpg"))
	targetPath, err := workspaceFile(root, targetRel)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	if err := os.MkdirAll(filepath.Dir(targetPath), 0755); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	command := exec.Command(ffmpeg, "-hide_banner", "-loglevel", "error", "-sseof", "-0.25", "-i", sourcePath, "-frames:v", "1", "-q:v", "2", "-y", targetPath)
	if output, runErr := command.CombinedOutput(); runErr != nil {
		return nil, himindjsonrpc.InternalError("extract previous last frame: " + strings.TrimSpace(string(output)))
	}
	raw, err := os.ReadFile(targetPath)
	if err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	sum := sha256.Sum256(raw)
	sourceSHA256 := strings.TrimSpace(asString(asMap(previous["generation_manifest"])["sha256"]))
	if sourceSHA256 == "" {
		sourceSHA256 = strings.TrimSpace(asString(previous["sha256"]))
	}
	if sourceSHA256 == "" {
		if calculated, hashErr := fileSHA256(sourcePath); hashErr == nil {
			sourceSHA256 = calculated
		}
	}
	continuity = map[string]any{
		"previous_shot_id": previousID, "previous_take_id": previousTakeID,
		"mode": "end_frame_to_start_frame", "first_frame_ref": targetRel,
		"source_video_ref": videoPath, "source_video_sha256": sourceSHA256,
		"frame_sha256": hex.EncodeToString(sum[:]), "extracted_at": time.Now().UTC().Format(time.RFC3339),
		"review_status": "pending",
	}
	current["continuity"] = continuity
	refs := asStringSlice(current["reference_assets"])
	current["reference_assets"] = appendUnique(refs, targetRel)
	shots[currentIndex] = current
	storyboard := asMap(item.Storyboard)
	storyboard["shots"] = anyMapSlice(shots)
	item.Storyboard = storyboard
	item.Revision++
	item.Status = "draft"
	item.Approval = map[string]any{"approved_revision": 0}
	if err := writeCreative(root, &item); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	return map[string]any{"state": "ready", "creative": item, "shot": current, "continuity": continuity, "frame": describeShotAsset(root, targetRel)}, nil
}

func selectedShotVideoPath(shot map[string]any) (string, string) {
	selectedID := strings.TrimSpace(asString(shot["selected_take_id"]))
	for _, take := range asMapSlice(shot["takes"]) {
		id := strings.TrimSpace(asString(take["id"]))
		path := strings.TrimSpace(asString(take["path"]))
		if path == "" {
			path = asString(asMap(take["generation_manifest"])["path"])
		}
		if path == "" || !isShotVideoPath(path) {
			continue
		}
		status := strings.TrimSpace(asString(take["status"]))
		if (selectedID != "" && id == selectedID) || (selectedID == "" && status == "selected") {
			return id, path
		}
	}
	for _, ref := range asStringSlice(shot["asset_refs"]) {
		if isShotVideoPath(ref) {
			return "legacy", ref
		}
	}
	return "", ""
}

func summarizeContinuity(shot map[string]any) map[string]any {
	continuity := asMap(shot["continuity"])
	previousID := strings.TrimSpace(asString(continuity["previous_shot_id"]))
	firstFrame := strings.TrimSpace(asString(continuity["first_frame_ref"]))
	return map[string]any{"previous_shot_id": previousID, "first_frame_ref": firstFrame, "ready": previousID != "" && firstFrame != "", "review_status": asString(continuity["review_status"]), "mode": asString(continuity["mode"])}
}

func continuityIssue(shotID string, continuity map[string]any) []map[string]any {
	if strings.TrimSpace(asString(continuity["previous_shot_id"])) == "" {
		return nil
	}
	if strings.TrimSpace(asString(continuity["first_frame_ref"])) == "" {
		return []map[string]any{issue("CONTINUITY_FRAME_MISSING", "storyboard", fmt.Sprintf("%s 已设置上一镜头但未准备首帧", shotID), "调用 continuity.prepare 生成尾帧→首帧参考")}
	}
	return nil
}
