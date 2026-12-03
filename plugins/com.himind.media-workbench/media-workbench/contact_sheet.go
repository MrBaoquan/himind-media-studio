package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"himind-plugin/media-workbench/internal/himindjsonrpc"
)

func contactSheetCreateCapability(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	item, err := loadCreative(root, in.CreativeID)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	shots := asMapSlice(asMap(item.Storyboard)["shots"])
	if len(shots) == 0 {
		return map[string]any{"state": "empty", "blockers": []string{"SHOTS_EMPTY"}}, nil
	}
	ffmpeg, err := toolPath("ffmpeg")
	if err != nil {
		return nil, himindjsonrpc.InternalError("ffmpeg not found")
	}
	tempDir := filepath.Join(root, metadataDir, "qa", "contact-sheet-"+sanitizeTimelineID(item.ID))
	if err := os.RemoveAll(tempDir); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	if err := os.MkdirAll(tempDir, 0755); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	extracted := 0
	for _, shot := range shots {
		_, mediaPath := selectedShotTakePath(shot)
		if mediaPath == "" || !isShotVideoPath(mediaPath) {
			continue
		}
		ref, probeErr := probeMediaRef(root, "contact-"+sanitizeTimelineID(asString(shot["id"])), mediaPath)
		if probeErr != nil {
			continue
		}
		source, pathErr := workspaceFile(root, mediaPath)
		if pathErr != nil {
			continue
		}
		fps := parseRate(ref.FPS)
		if fps <= 0 {
			fps = 30
		}
		seconds := float64(ref.DurationFrames) / fps / 2
		extracted++
		output := filepath.Join(tempDir, fmt.Sprintf("frame-%03d.png", extracted))
		command := exec.Command(ffmpeg, "-hide_banner", "-loglevel", "error", "-y", "-ss", fmt.Sprintf("%.6f", seconds), "-i", source,
			"-frames:v", "1", "-vf", "scale=180:320:force_original_aspect_ratio=decrease,pad=180:320:(ow-iw)/2:(oh-ih)/2:color=black", output)
		if commandOutput, runErr := command.CombinedOutput(); runErr != nil {
			return nil, himindjsonrpc.InternalError(fmt.Sprintf("extract %s: %v %s", asString(shot["id"]), runErr, strings.TrimSpace(string(commandOutput))))
		}
	}
	if extracted == 0 {
		return map[string]any{"state": "blocked", "blockers": []string{"SELECTED_VIDEO_TAKES_MISSING"}}, nil
	}
	columns := in.Cols
	if columns <= 0 {
		columns = 4
	}
	if columns > 6 {
		columns = 6
	}
	rows := (extracted + columns - 1) / columns
	outputPath := filepath.ToSlash(filepath.Join(".himind-media", "artifacts", item.ID+"-contact-sheet.png"))
	resolvedOutput, err := workspaceFile(root, outputPath)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	if err := os.MkdirAll(filepath.Dir(resolvedOutput), 0755); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	pattern := filepath.Join(tempDir, "frame-%03d.png")
	command := exec.Command(ffmpeg, "-hide_banner", "-loglevel", "error", "-y", "-framerate", "1", "-i", pattern,
		"-vf", fmt.Sprintf("tile=%dx%d:padding=8:margin=8", columns, rows), "-frames:v", "1", resolvedOutput)
	if commandOutput, runErr := command.CombinedOutput(); runErr != nil {
		return nil, himindjsonrpc.InternalError("contact sheet failed: " + strings.TrimSpace(string(commandOutput)))
	}
	hash, _ := fileSHA256(resolvedOutput)
	info, _ := os.Stat(resolvedOutput)
	size := int64(0)
	if info != nil {
		size = info.Size()
	}
	return map[string]any{"state": "ready", "path": outputPath, "sha256": hash, "size": size, "columns": columns, "rows": rows, "frames": extracted}, nil
}
