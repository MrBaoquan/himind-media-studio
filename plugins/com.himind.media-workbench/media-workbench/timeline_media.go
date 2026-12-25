package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"himind-plugin/media-workbench/internal/himindjsonrpc"
)

// Proxy geometry must retain original pixel dimensions, including legacy projects
// whose Timeline media reference has no dimensions. Do not hash whole sources here.
func proxySourceDimensions(source string) (int, int) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	output, err := exec.CommandContext(ctx, "ffprobe", "-v", "error", "-select_streams", "v:0",
		"-show_entries", "stream=width,height:stream_side_data=rotation:stream_tags=rotate", "-of", "json", source).Output()
	if err != nil {
		return 0, 0
	}
	var probe ffprobeOutput
	if json.Unmarshal(output, &probe) != nil || len(probe.Streams) == 0 {
		return 0, 0
	}
	width, height, _ := probe.Streams[0].displayGeometry()
	return width, height
}

type ffprobeOutput struct {
	Streams []ffprobeStream `json:"streams"`
	Format  struct {
		Duration string `json:"duration"`
		Size     string `json:"size"`
	} `json:"format"`
}

type ffprobeStream struct {
	ColorRange string `json:"color_range"`
	ColorTransfer string `json:"color_transfer"`
	CodecType  string `json:"codec_type"`
	CodecName  string `json:"codec_name"`
	Width      int    `json:"width"`
	Height     int    `json:"height"`
	RFrameRate string `json:"r_frame_rate"`
	ColorSpace string `json:"color_space"`
	Duration   string `json:"duration"`
	SampleRate string `json:"sample_rate"`
	Channels   int    `json:"channels"`
	Tags       struct {
		Rotate string `json:"rotate"`
	} `json:"tags"`
	SideData []struct {
		Rotation *int `json:"rotation"`
	} `json:"side_data_list"`
}

func (stream ffprobeStream) displayGeometry() (width, height, rotation int) {
	raw, _ := strconv.Atoi(strings.TrimSpace(stream.Tags.Rotate))
	for _, data := range stream.SideData {
		if data.Rotation != nil {
			raw = *data.Rotation
			break
		}
	}
	width, height = stream.Width, stream.Height
	rotation = raw % 360
	if rotation == 90 || rotation == -90 || rotation == 270 || rotation == -270 {
		width, height = height, width
	}
	return width, height, rotation
}

func (probe ffprobeOutput) videoStream() ffprobeStream {
	for _, stream := range probe.Streams {
		if stream.CodecType == "video" {
			return stream
		}
	}
	return ffprobeStream{}
}

func probeMediaRef(root, id, relativePath string) (timelineMediaRef, error) {
	path, probe, err := probeMediaFile(root, relativePath)
	if err != nil {
		return timelineMediaRef{}, err
	}
	relative, err := filepath.Rel(root, path)
	if err != nil {
		return timelineMediaRef{}, err
	}
	ref := timelineMediaRefFromProbe(id, relative, probe)
	if hash, hashErr := fileSHA256(path); hashErr == nil {
		ref.SHA256 = hash
	}
	return ref, nil
}

func probeMediaFile(root, relativePath string) (string, ffprobeOutput, error) {
	var probe ffprobeOutput
	path, err := workspaceFile(root, relativePath)
	if err != nil {
		return "", probe, err
	}
	info, err := os.Stat(path)
	if err != nil {
		return "", probe, err
	}
	if info.IsDir() {
		return "", probe, fmt.Errorf("media path is a directory")
	}
	ffprobe, err := toolPath("ffprobe")
	if err != nil {
		return "", probe, fmt.Errorf("ffprobe not found in PATH")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, ffprobe, "-v", "error", "-print_format", "json", "-show_streams", "-show_format", path)
	output, err := command.Output()
	if err != nil {
		return "", probe, fmt.Errorf("ffprobe failed: %w", err)
	}
	if err := json.Unmarshal(output, &probe); err != nil {
		return "", probe, err
	}
	return path, probe, nil
}

func timelineMediaRefFromProbe(id, relativePath string, probe ffprobeOutput) timelineMediaRef {
	ref := timelineMediaRef{ID: id, URI: filepath.ToSlash(relativePath), ColorSpace: "sdr"}
	kind := ""
	formatDuration, _ := strconv.ParseFloat(probe.Format.Duration, 64)
	duration := formatDuration
	hasVideo, hasAudio := false, false
	for _, stream := range probe.Streams {
		switch stream.CodecType {
		case "video":
			hasVideo = true
			kind = "video"
			ref.Width = stream.Width
			ref.Height = stream.Height
			ref.FPS = stream.RFrameRate
			streamDuration, _ := strconv.ParseFloat(stream.Duration, 64)
			if streamDuration > 0 {
				ref.VideoDurationSeconds = streamDuration
			}
			if stream.ColorSpace != "" {
				ref.ColorSpace = stream.ColorSpace
			}
			if duration <= 0 {
				duration = streamDuration
			}
		case "audio":
			hasAudio = true
			if kind == "" {
				kind = "audio"
			}
			streamDuration, _ := strconv.ParseFloat(stream.Duration, 64)
			if streamDuration > 0 {
				ref.AudioDurationSeconds = streamDuration
			}
			if duration <= 0 {
				duration = streamDuration
			}
		}
	}
	if isShotImagePath(relativePath) {
		kind = "image"
	}
	ref.Kind = kind
	if !hasAudio && ref.VideoDurationSeconds <= 0 {
		ref.VideoDurationSeconds = formatDuration
	}
	if !hasVideo && ref.AudioDurationSeconds <= 0 {
		ref.AudioDurationSeconds = formatDuration
	}
	fps := parseRate(ref.FPS)
	if fps <= 0 {
		fps = 30
	}
	ref.DurationFrames = int(duration * fps)
	if ref.Kind == "image" {
		ref.DurationFrames = 1
	}
	if ref.DurationFrames <= 0 {
		ref.DurationFrames = 1
	}
	return ref
}

func parseRate(value string) float64 {
	parts := strings.Split(strings.TrimSpace(value), "/")
	if len(parts) == 2 {
		num, _ := strconv.ParseFloat(parts[0], 64)
		den, _ := strconv.ParseFloat(parts[1], 64)
		if den > 0 {
			return num / den
		}
	}
	rate, _ := strconv.ParseFloat(value, 64)
	return rate
}

func mediaPathsForRequest(root string, in requestInput) (map[string]string, *himindjsonrpc.Error) {
	paths := map[string]string{}
	for id, path := range in.MediaPaths {
		if strings.TrimSpace(id) == "" || strings.TrimSpace(path) == "" {
			continue
		}
		if _, err := workspaceFile(root, path); err != nil {
			return nil, himindjsonrpc.InvalidParams("media_paths[" + id + "]: " + err.Error())
		}
		paths[id] = path
	}
	if len(paths) == 0 && strings.TrimSpace(in.ProjectID) != "" {
		for _, item := range projectArtifacts(root, in.ProjectID) {
			if !item.Ready {
				continue
			}
			if !strings.HasPrefix(item.Kind, "video/") && !strings.HasPrefix(item.Kind, "image/") && !strings.HasPrefix(item.Kind, "audio/") {
				continue
			}
			paths[item.ID] = item.Path
		}
	}
	return paths, nil
}

func timelineMediaCatalogCapability(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	paths, rpcErr := mediaPathsForRequest(root, in)
	if rpcErr != nil {
		return nil, rpcErr
	}
	ids := make([]string, 0, len(paths))
	for id := range paths {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	items := make([]timelineMediaRef, 0, len(ids))
	errors := make([]map[string]any, 0)
	for _, id := range ids {
		ref, probeErr := probeMediaRef(root, id, paths[id])
		if probeErr != nil {
			errors = append(errors, map[string]any{"id": id, "message": probeErr.Error()})
			continue
		}
		items = append(items, ref)
	}
	return map[string]any{"state": "ready", "items": items, "total": len(items), "errors": errors}, nil
}

func timelineProxyBuildCapability(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	paths, rpcErr := mediaPathsForRequest(root, in)
	if rpcErr != nil {
		return nil, rpcErr
	}
	if len(paths) == 0 {
		return map[string]any{"state": "empty", "items": []any{}, "blockers": []string{"MEDIA_PATHS_EMPTY"}}, nil
	}
	ffmpeg, err := toolPath("ffmpeg")
	if err != nil {
		return nil, himindjsonrpc.InternalError("ffmpeg not found in PATH")
	}
	width := in.ProxyWidth
	if width <= 0 {
		width = 540
	}
	proxyRoot := filepath.Join(root, metadataDir, "proxies")
	if err := os.MkdirAll(proxyRoot, 0755); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	ids := make([]string, 0, len(paths))
	for id := range paths {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	items := make([]map[string]any, 0, len(ids))
	for _, id := range ids {
		relative := filepath.ToSlash(paths[id])
		if previewMediaKind(relative) != "video" {
			items = append(items, map[string]any{"id": id, "state": "skipped", "kind": previewMediaKind(relative), "source_uri": relative})
			continue
		}
		source, pathErr := workspaceFile(root, relative)
		if pathErr != nil {
			items = append(items, map[string]any{"id": id, "state": "failed", "source_uri": relative, "message": pathErr.Error()})
			continue
		}
		sourceInfo, statErr := os.Stat(source)
		if statErr != nil || sourceInfo.IsDir() {
			items = append(items, map[string]any{"id": id, "state": "failed", "source_uri": relative, "message": "source media not found"})
			continue
		}
		sum := sha256.Sum256([]byte(relative + "|" + fmt.Sprint(sourceInfo.ModTime().UnixNano())))
		sourceWidth, sourceHeight := proxySourceDimensions(source)
		output := filepath.Join(proxyRoot, sanitizeTimelineID(id)+"-"+fmt.Sprintf("%x", sum[:4])+"-proxy.mp4")
		if proxyInfo, proxyErr := os.Stat(output); proxyErr == nil && !proxyInfo.IsDir() && proxyInfo.Size() > 0 {
			rel, _ := filepath.Rel(root, output)
			items = append(items, map[string]any{"id": id, "state": "ready", "kind": "video", "source_uri": relative, "proxy_uri": filepath.ToSlash(rel), "width": width, "source_width": sourceWidth, "source_height": sourceHeight, "cache_hit": true, "size": proxyInfo.Size()})
			continue
		}
		command := exec.Command(ffmpeg, "-hide_banner", "-loglevel", "error", "-y", "-i", source,
			"-map", "0:v:0", "-an", "-vf", fmt.Sprintf("scale=%d:-2", width), "-c:v", "libx264", "-preset", "veryfast", "-crf", "26",
			"-pix_fmt", "yuv420p", "-movflags", "+faststart", output)
		if outputBytes, runErr := command.CombinedOutput(); runErr != nil {
			items = append(items, map[string]any{"id": id, "state": "failed", "source_uri": relative, "message": strings.TrimSpace(string(outputBytes))})
			continue
		}
		rel, _ := filepath.Rel(root, output)
		proxyInfo, _ := os.Stat(output)
		size := int64(0)
		if proxyInfo != nil {
			size = proxyInfo.Size()
		}
		items = append(items, map[string]any{"id": id, "state": "ready", "kind": "video", "source_uri": relative, "proxy_uri": filepath.ToSlash(rel), "width": width, "source_width": sourceWidth, "source_height": sourceHeight, "cache_hit": false, "size": size})
	}
	return map[string]any{"state": "ready", "items": items, "total": len(items)}, nil
}
