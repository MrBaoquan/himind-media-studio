package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"himind-plugin/media-workbench/internal/himindjsonrpc"
)

func coverFrameCaptureCapability(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	projectID := strings.TrimSpace(in.ProjectID)
	if _, err := loadProject(root, projectID); err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	data, err := os.ReadFile(timelineStorePath(root, projectID))
	if err != nil {
		return nil, himindjsonrpc.InvalidParams("请先保存剪辑时间线，再选择封面画面。")
	}
	hashBytes := sha256.Sum256(data)
	hash := fmt.Sprintf("%x", hashBytes)
	if in.ExpectedTimelineSHA256 == "" || !strings.EqualFold(hash, in.ExpectedTimelineSHA256) {
		return nil, himindjsonrpc.InvalidParams("剪辑时间线已变化，请保存后重新选择封面画面。")
	}
	var timeline timelineDoc
	if err := json.Unmarshal(data, &timeline); err != nil {
		return nil, himindjsonrpc.InternalError("无法读取已保存的剪辑时间线。")
	}
	if in.StartFrame < 0 || in.StartFrame >= timelineOutputFrames(timeline) {
		return nil, himindjsonrpc.InvalidParams("当前帧超出时间线范围，请重新选择。")
	}
	clean := timeline
	clean.Tracks = make([]timelineTrack, 0, len(timeline.Tracks))
	for _, track := range timeline.Tracks {
		if track.Kind != "subtitle" && track.Kind != "text" {
			clean.Tracks = append(clean.Tracks, track)
		}
	}
	mediaPaths := make(map[string]string, len(clean.Media))
	for _, media := range clean.Media {
		if media.URI != "" {
			mediaPaths[media.ID] = media.URI
		}
	}
	preview, rpcErr := timelineFrameCapability(requestInput{
		WorkspaceRoot: root, Timeline: clean, MediaPaths: mediaPaths,
		StartFrame: in.StartFrame,
	})
	if rpcErr != nil {
		return nil, rpcErr
	}
	result, ok := preview.(map[string]any)
	if !ok || result["state"] != "ready" {
		return preview, nil
	}
	previewPath, ok := result["path"].(string)
	if !ok || previewPath == "" {
		return nil, himindjsonrpc.InternalError("封面画面生成结果缺少文件。")
	}
	source, err := workspaceFile(root, previewPath)
	if err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	imageHash, err := fileSHA256(source)
	if err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	relative := filepath.ToSlash(filepath.Join(metadataDir, "workbench-covers", projectID, "source", imageHash+".png"))
	target, err := workspaceFile(root, relative)
	if err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	if _, err := os.Stat(target); os.IsNotExist(err) {
		if err := copyDeliveryFile(source, target); err != nil {
			return nil, himindjsonrpc.InternalError(err.Error())
		}
	} else if err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	} else if existingHash, hashErr := fileSHA256(target); hashErr != nil || !strings.EqualFold(existingHash, imageHash) {
		return nil, himindjsonrpc.InternalError("封面画面快照校验失败。")
	}
	_ = os.RemoveAll(filepath.Dir(source))

	num, den := timeline.Timebase.Num, timeline.Timebase.Den
	if num <= 0 || den <= 0 {
		return nil, himindjsonrpc.InvalidParams("时间线帧率无效，无法保存封面画面。")
	}
	timeMS := int64(math.Round(float64(in.StartFrame) * float64(den) * 1000 / float64(num)))
	frame := coverSourceFrame{
		Path: relative, SHA256: imageHash, Frame: in.StartFrame, TimeMS: timeMS,
		TimelineRevision: timeline.Revision, TimelineSHA256: hash,
	}
	return map[string]any{"state": "ready", "source_frame": frame}, nil
}
