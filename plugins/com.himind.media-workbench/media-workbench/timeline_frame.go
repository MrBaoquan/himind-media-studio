package main

import (
	"os"
	"path/filepath"
	"sort"
	"strings"

	"himind-plugin/media-workbench/internal/himindjsonrpc"
)

var timelineFrameGate = make(chan struct{}, 1)

func timelineFrameCapability(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	if in.StartFrame < 0 || in.StartFrame >= in.Timeline.DurationFrames {
		return nil, himindjsonrpc.InvalidParams("请选择序列范围内的帧。")
	}
	select {
	case timelineFrameGate <- struct{}{}:
		defer func() { <-timelineFrameGate }()
	default:
		return nil, himindjsonrpc.InvalidParams("已有画面正在生成，请稍后重试。")
	}
	directory := filepath.Join(root, metadataDir, "timeline", "frames")
	if err := os.MkdirAll(directory, 0755); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	target, err := os.MkdirTemp(directory, "frame-")
	if err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	// Construct a bounded preview request; caller-supplied delivery paths, QA
	// bypasses and project continuity settings cannot leak into this operation.
	preview := requestInput{WorkspaceRoot: root, Timeline: in.Timeline, MediaPaths: in.MediaPaths, BurnSubtitles: in.BurnSubtitles, OutputPath: filepath.Join(target, "frame.png"), DeliveryPreset: "master", SkipQA: true}
	result, rpcErr := timelineExportOrPreview(preview, &in.StartFrame, nil)
	if rpcErr != nil {
		_ = os.RemoveAll(target)
		return nil, rpcErr
	}
	if value, ok := result.(map[string]any); !ok || value["state"] != "ready" {
		_ = os.RemoveAll(target)
		return result, nil
	}
	pruneTimelinePreviews(directory, target, "frame-", 24)
	return result, nil
}

func pruneTimelinePreviews(directory, keep, prefix string, limit int) {
	entries, err := os.ReadDir(directory)
	if err != nil {
		return
	}
	type cachedFrame struct {
		path string
		date int64
	}
	var frames []cachedFrame
	for _, entry := range entries {
		if !entry.IsDir() || !strings.HasPrefix(entry.Name(), prefix) {
			continue
		}
		path := filepath.Join(directory, entry.Name())
		if path == keep {
			continue
		}
		if info, err := entry.Info(); err == nil {
			frames = append(frames, cachedFrame{path, info.ModTime().UnixNano()})
		}
	}
	sort.Slice(frames, func(i, j int) bool { return frames[i].date > frames[j].date })
	for i := limit - 1; i < len(frames); i++ {
		_ = os.RemoveAll(frames[i].path)
	}
}
