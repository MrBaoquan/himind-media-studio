package main

import (
	"encoding/base64"
	"io"
	"os"
	"path/filepath"
	"strings"

	"himind-plugin/media-workbench/internal/himindjsonrpc"
)

const maxPreviewChunkBytes int64 = 8 << 20

func previewMediaKind(path string) string {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".mp4", ".webm", ".mov":
		return "video"
	case ".png", ".jpg", ".jpeg", ".webp", ".gif":
		return "image"
	case ".m4a", ".wav", ".mp3", ".aac":
		return "audio"
	default:
		return ""
	}
}

func previewMediaMime(path string) string {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".mp4":
		return "video/mp4"
	case ".webm":
		return "video/webm"
	case ".mov":
		return "video/quicktime"
	case ".png":
		return "image/png"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".webp":
		return "image/webp"
	case ".gif":
		return "image/gif"
	case ".m4a":
		return "audio/mp4"
	case ".wav":
		return "audio/wav"
	case ".mp3":
		return "audio/mpeg"
	case ".aac":
		return "audio/aac"
	default:
		return "application/octet-stream"
	}
}

// timelinePreviewReadCapability provides bounded reads for timeline preview
// proxies. It never accepts absolute paths outside the selected workspace.
func timelinePreviewReadCapability(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	relative := strings.TrimSpace(in.Path)
	if relative == "" {
		return nil, himindjsonrpc.InvalidParams("path is required")
	}
	if previewMediaKind(relative) == "" {
		return nil, himindjsonrpc.InvalidParams("unsupported preview media type")
	}
	if in.Offset < 0 {
		return nil, himindjsonrpc.InvalidParams("offset must be zero or greater")
	}
	if in.MaxBytes < 0 {
		return nil, himindjsonrpc.InvalidParams("max_bytes must be positive")
	}
	resolved, err := workspaceFile(root, relative)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	info, statErr := os.Stat(resolved)
	if statErr != nil || info.IsDir() {
		return nil, himindjsonrpc.InvalidParams("preview media not found")
	}
	if in.Offset > info.Size() {
		return nil, himindjsonrpc.InvalidParams("offset exceeds preview media size")
	}
	maxBytes := in.MaxBytes
	if maxBytes == 0 {
		maxBytes = maxPreviewChunkBytes
	}
	if maxBytes > maxPreviewChunkBytes {
		return nil, himindjsonrpc.InvalidParams("max_bytes must not exceed 8 MiB")
	}
	file, openErr := os.Open(resolved)
	if openErr != nil {
		return nil, himindjsonrpc.InternalError(openErr.Error())
	}
	defer file.Close()
	if _, seekErr := file.Seek(in.Offset, io.SeekStart); seekErr != nil {
		return nil, himindjsonrpc.InternalError(seekErr.Error())
	}
	buffer := make([]byte, int(maxBytes))
	n, readErr := io.ReadFull(file, buffer)
	if readErr != nil && readErr != io.EOF && readErr != io.ErrUnexpectedEOF {
		return nil, himindjsonrpc.InternalError(readErr.Error())
	}
	nextOffset := in.Offset + int64(n)
	return map[string]any{
		"kind": previewMediaMime(relative), "media_kind": previewMediaKind(relative),
		"size": info.Size(), "offset": in.Offset, "next_offset": nextOffset,
		"eof": nextOffset >= info.Size(), "base64": base64.StdEncoding.EncodeToString(buffer[:n]),
	}, nil
}
