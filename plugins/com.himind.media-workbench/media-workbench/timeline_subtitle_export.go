package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"himind-plugin/media-workbench/internal/himindjsonrpc"
)

const (
	maxSubtitleSRTExportBytes = 2 * 1024 * 1024
	maxSubtitleSRTExportCues  = 2000
)

func timelineSubtitleExportCapability(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	cues := subtitleCuesFromTimeline(in.Timeline)
	if len(cues) == 0 {
		return nil, himindjsonrpc.InvalidParams("timeline has no exportable subtitle cues")
	}
	if len(cues) > maxSubtitleSRTExportCues {
		return nil, himindjsonrpc.InvalidParams("SRT export is limited to 2000 subtitle cues")
	}
	for _, cue := range cues {
		if cue.Start < 0 || cue.End <= cue.Start {
			return nil, himindjsonrpc.InvalidParams("timeline contains an invalid subtitle time range")
		}
		text := strings.ReplaceAll(strings.ReplaceAll(cue.Text, "\r\n", "\n"), "\r", "\n")
		for _, line := range strings.Split(text, "\n") {
			if strings.TrimSpace(line) == "" {
				return nil, himindjsonrpc.InvalidParams("subtitle text contains a blank line that SRT cannot preserve; remove the blank line and retry")
			}
		}
	}
	content := subtitleSRTContent(cues)
	if len(content) > maxSubtitleSRTExportBytes {
		return nil, himindjsonrpc.InvalidParams("SRT export cannot exceed 2 MiB")
	}

	fileName := fmt.Sprintf("subtitles-r%d-%s.srt", max(0, in.Timeline.Revision), time.Now().UTC().Format("20060102T150405.000000000Z"))
	outputPath := filepath.Join(".himind-media", "timeline", "exports", fileName)
	resolvedOutput, err := workspaceFile(root, outputPath)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams("output_path: " + err.Error())
	}
	if err := os.MkdirAll(filepath.Dir(resolvedOutput), 0755); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	if err := ensureSubtitleExportParent(root, resolvedOutput); err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	file, err := os.OpenFile(resolvedOutput, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
	if err != nil {
		return nil, himindjsonrpc.InternalError("create subtitle export: " + err.Error())
	}
	if _, err := file.Write(content); err != nil {
		_ = file.Close()
		return nil, himindjsonrpc.InternalError("write subtitle export: " + err.Error())
	}
	if err := file.Close(); err != nil {
		return nil, himindjsonrpc.InternalError("close subtitle export: " + err.Error())
	}
	info, err := os.Stat(resolvedOutput)
	if err != nil {
		return nil, himindjsonrpc.InternalError("inspect subtitle export: " + err.Error())
	}
	relative, err := filepath.Rel(root, resolvedOutput)
	if err != nil {
		return nil, himindjsonrpc.InternalError("resolve subtitle export path: " + err.Error())
	}
	hash, err := fileSHA256(resolvedOutput)
	if err != nil {
		return nil, himindjsonrpc.InternalError("hash subtitle export: " + err.Error())
	}
	return map[string]any{
		"state":     "ready",
		"ok":        true,
		"path":      filepath.ToSlash(relative),
		"cue_count": len(cues),
		"size":      info.Size(),
		"sha256":    hash,
	}, nil
}

func ensureSubtitleExportParent(root, outputPath string) error {
	resolvedRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return fmt.Errorf("resolve workspace root: %w", err)
	}
	resolvedParent, err := filepath.EvalSymlinks(filepath.Dir(outputPath))
	if err != nil {
		return fmt.Errorf("resolve subtitle export directory: %w", err)
	}
	relative, err := filepath.Rel(resolvedRoot, resolvedParent)
	if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) || filepath.IsAbs(relative) {
		return fmt.Errorf("subtitle export directory must stay inside workspace_root")
	}
	return nil
}
