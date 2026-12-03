package main

import (
	"os"
	"path/filepath"
	"strings"

	"himind-plugin/media-workbench/internal/himindjsonrpc"
)

type timelinePreviewInterval struct {
	start int
	end   int
}

var timelineRangeGate = make(chan struct{}, 1)

func timelineRangePreviewCapability(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	frames := timelineOutputFrames(in.Timeline)
	if in.StartFrame < 0 || in.StartFrame >= frames || in.DurationFrames <= 0 || in.DurationFrames > frames-in.StartFrame {
		return nil, himindjsonrpc.InvalidParams("请选择时间线内有效的预览区间。")
	}
	num, den := in.Timeline.Timebase.Num, in.Timeline.Timebase.Den
	if num <= 0 || den <= 0 || float64(in.DurationFrames)*float64(den)/float64(num) > 10 {
		return nil, himindjsonrpc.InvalidParams("预览区间不能超过 10 秒。")
	}
	for _, track := range in.Timeline.Tracks {
		visible := track.Kind == "video" && !track.Muted
		audible := track.Kind == "audio" && audioTrackAudible(in.Timeline, track)
		if !visible && !audible {
			continue
		}
		for _, clip := range track.Clips {
			path := strings.TrimSpace(in.MediaPaths[clip.MediaID])
			if path != "" {
				if resolved, pathErr := workspaceFile(root, path); pathErr == nil {
					if info, statErr := os.Stat(resolved); statErr == nil && info.Mode().IsRegular() {
						continue
					}
				}
			}
			return nil, himindjsonrpc.InvalidParams("预览素材不可用，请重新关联：" + clip.MediaID)
		}
	}
	select {
	case timelineRangeGate <- struct{}{}:
		defer func() { <-timelineRangeGate }()
	default:
		return nil, himindjsonrpc.InvalidParams("已有区间预览正在生成，请稍后重试。")
	}
	directory := filepath.Join(root, metadataDir, "timeline", "range-previews")
	if err := os.MkdirAll(directory, 0755); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	target, err := os.MkdirTemp(directory, "range-")
	if err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	ready := false
	defer func() {
		if !ready {
			_ = os.RemoveAll(target)
		}
	}()
	preview := requestInput{
		WorkspaceRoot: root, Timeline: in.Timeline, MediaPaths: in.MediaPaths,
		BurnSubtitles: in.BurnSubtitles, DeliveryPreset: in.DeliveryPreset,
		OutputPath: filepath.Join(target, "preview.mp4"), SkipQA: true,
	}
	interval := timelinePreviewInterval{start: in.StartFrame, end: in.StartFrame + in.DurationFrames}
	result, rpcErr := timelineExportOrPreview(preview, nil, &interval)
	if rpcErr != nil {
		return nil, rpcErr
	}
	if value, ok := result.(map[string]any); ok && value["state"] == "ready" {
		ready = true
		pruneTimelinePreviews(directory, target, "range-", 12)
	}
	return result, nil
}
