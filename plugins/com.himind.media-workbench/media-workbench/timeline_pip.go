package main

import (
	"fmt"
	"himind-plugin/media-workbench/internal/himindjsonrpc"
	"math"
	"strings"
)

// Fit the complete picture inside a 32% canvas box with 4% top/right margins.
func topRightPictureTransform(width, height int, canvas timelineCanvas) *timelineTransform {
	if width <= 0 || height <= 0 || canvas.Width <= 0 || canvas.Height <= 0 {
		return nil
	}
	scale := math.Min(.32*float64(canvas.Width)/float64(width), .32*float64(canvas.Height)/float64(height))
	scale = math.Min(scale, 4)
	w := math.Max(2, math.Trunc(float64(width)*scale/2)*2)
	h := math.Max(2, math.Round(float64(height)*w/float64(width)/2)*2)
	return &timelineTransform{Scale: scale, PositionX: .46 - w/float64(canvas.Width)/2, PositionY: -.46 + h/float64(canvas.Height)/2, Fit: "contain"}
}

func timelinePIPCapability(in requestInput) (any, *himindjsonrpc.Error) {
	doc := cloneTimeline(in.Timeline)
	sourceTrack, sourceIndex := -1, -1
	for ti, track := range doc.Tracks {
		if track.Kind != "video" {
			continue
		}
		for ci, clip := range track.Clips {
			if clip.ID == in.ClipID {
				sourceTrack, sourceIndex = ti, ci
				break
			}
		}
		if sourceIndex >= 0 {
			break
		}
	}
	if sourceIndex < 0 {
		return nil, himindjsonrpc.InvalidParams("clip_id not found")
	}
	track := doc.Tracks[sourceTrack]
	source := track.Clips[sourceIndex]
	blocked := func(reason string) (any, *himindjsonrpc.Error) {
		return map[string]any{"state": "blocked", "blockers": []string{reason}}, nil
	}
	if track.Locked || source.Locked {
		return blocked("所选片段或轨道已锁定，请先解锁。")
	}
	if track.Muted {
		return blocked("所选视频轨道已隐藏，请先显示轨道。")
	}
	if in.PIPPlacementOnly && primaryVideoTrack(doc).ID == track.ID {
		return blocked("主画面请使用“添加画中画副本”，保留原画面。")
	}
	width, height := 0, 0
	for _, ref := range doc.Media {
		if ref.ID == source.MediaID {
			width, height = ref.Width, ref.Height
			break
		}
	}
	if width <= 0 || height <= 0 {
		path := strings.TrimSpace(in.MediaPaths[source.MediaID])
		if path == "" {
			for _, ref := range doc.Media {
				if ref.ID == source.MediaID {
					path = ref.URI
					break
				}
			}
		}
		if root, err := workspace(in.WorkspaceRoot); err == nil {
			if resolved, err := workspaceFile(root, path); err == nil {
				width, height = proxySourceDimensions(resolved)
			}
		}
	}
	transform := topRightPictureTransform(width, height, doc.Canvas)
	if transform == nil {
		return blocked("无法读取素材尺寸，请重新关联素材后重试。")
	}
	pip := source
	pip.Transform = transform
	if in.PIPPlacementOnly {
		doc.Tracks[sourceTrack].Clips[sourceIndex] = pip
	} else {
		ids := map[string]bool{}
		trackIDs := map[string]bool{}
		nextIndex := 0
		for _, track := range doc.Tracks {
			trackIDs[track.ID] = true
			nextIndex = max(nextIndex, track.Index+1)
			for _, clip := range track.Clips {
				ids[clip.ID] = true
			}
		}
		pip.ID = source.ID + "-pip"
		for n := 2; ids[pip.ID]; n++ {
			pip.ID = fmt.Sprintf("%s-pip-%d", source.ID, n)
		}
		pip.TrackID = "V2"
		for n := 3; trackIDs[pip.TrackID]; n++ {
			pip.TrackID = fmt.Sprintf("V%d", n)
		}
		pip.LinkedGroup = ""
		opacity := 1.0
		pip.Opacity = &opacity
		doc.Tracks = append(doc.Tracks, timelineTrack{ID: pip.TrackID, Kind: "video", Index: nextIndex, Role: "overlay", Clips: []timelineClip{pip}})
	}
	if blockers := validateTimeline(doc); len(blockers) > 0 {
		return map[string]any{"state": "blocked", "blockers": blockers}, nil
	}
	return map[string]any{"state": "ready", "timeline": doc, "clip_id": pip.ID, "track_id": pip.TrackID}, nil
}
