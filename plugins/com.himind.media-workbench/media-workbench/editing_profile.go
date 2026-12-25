package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

type editingProfile struct {
	Account   string `json:"account"`
	AccountID string `json:"account_id"`
	Style     struct {
		ID      string `json:"id"`
		Version string `json:"version"`
		Name    string `json:"selection_name"`
	} `json:"style"`
	Defaults struct {
		NamingPattern string  `json:"naming_pattern,omitempty"`
		Seconds       float64 `json:"planning_seconds,omitempty"`
		Flexible      bool    `json:"flexible_duration,omitempty"`
		Overlays      *bool   `json:"text_overlays,omitempty"`
		Burn          *bool   `json:"burn_subtitles,omitempty"`
		Music         string  `json:"music,omitempty"`
		Grade         *struct {
			Name   string `json:"name"`
			File   string `json:"file"`
			SHA256 string `json:"sha256"`
		} `json:"grade,omitempty"`
	} `json:"defaults"`
}

func readEditingProfile(folder string, account creationAccount) *editingProfile {
	var p editingProfile
	path, err := workspaceFile(folder, filepath.Join(metadataDir, "quickcut", "profile.json"))
	if err != nil || readJSON(path, &p) != nil || p.AccountID != account.ID || p.Account != account.Name {
		return nil
	}
	return &p
}

func activeEditingProfile(root string, item project) (*editingProfile, string) {
	parent := filepath.Dir(root)
	accountID, albumID, _, err := readCreationScope(parent)
	if err != nil || accountID == "" || accountID != item.OwnerAccountID || item.AlbumID != albumID {
		return nil, ""
	}
	if albumID != "" {
		parent = filepath.Dir(parent)
	}
	account, err := readCreationAccount(parent)
	if err != nil {
		return nil, ""
	}
	return readEditingProfile(parent, account), parent
}

// Copy the verified LUT under a fixed filename. No user-provided paths or
// filter fragments enter the FFmpeg graph.
func gradeEdition(root, projectID, src, folder, want string) (string, error) {
	item, err := loadProject(root, projectID)
	if err != nil {
		return "", err
	}
	profile, parent := activeEditingProfile(root, item)
	if profile == nil || profile.Defaults.Grade == nil || !validAtelierSHA256(want) || profile.Defaults.Grade.SHA256 != want {
		return "", fmt.Errorf("账号调色规则已变化，请刷新并确认")
	}
	lut := profile.Defaults.Grade.File
	if !strings.HasSuffix(strings.ToLower(lut), ".cube") || !filepath.IsLocal(lut) {
		return "", fmt.Errorf("账号滤镜路径无效")
	}
	dir, err := workspaceFile(parent, filepath.Join(metadataDir, "quickcut"))
	if err != nil {
		return "", err
	}
	path, err := workspaceFile(dir, lut)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > 32<<20 {
		return "", fmt.Errorf("账号滤镜不可用，请核对调色文件")
	}
	_, probe, err := probeMediaFile(root, src)
	if err != nil {
		return "", err
	}
	for _, stream := range probe.Streams {
		if stream.CodecType == "video" && (stream.ColorSpace != "bt709" || stream.ColorRange != "tv" || stream.ColorTransfer != "bt709") {
			return "", fmt.Errorf("账号调色要求限幅 BT.709 SDR 视频，已保留母版，请核对色彩空间")
		}
	}
	tmp, err := os.MkdirTemp(folder, ".grade-")
	if err != nil {
		return "", err
	}
	keep := false
	defer func() {
		if !keep {
			_ = os.RemoveAll(tmp)
		}
	}()
	preset := filepath.Join(tmp, "grade.cube")
	if err = copyDeliveryFile(path, preset); err != nil {
		return "", err
	}
	if verifyArtifactDigest(preset, want) != nil {
		return "", fmt.Errorf("账号滤镜校验失败，已保留未调色母版")
	}
	exe, err := toolPath("ffmpeg")
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 240*time.Second)
	defer cancel()
	out := filepath.Join(tmp, "graded.mp4")
	command := exec.CommandContext(ctx, exe, "-nostdin", "-n", "-v", "error", "-i", src, "-vf", "scale=in_color_matrix=bt709:in_range=tv:out_range=full,format=gbrp,lut3d=grade.cube,scale=out_color_matrix=bt709:out_range=tv,format=yuv420p", "-c:v", "libx264", "-x264-params", "colorprim=bt709:transfer=bt709:colormatrix=bt709", "-preset", "veryfast", "-crf", "16", "-color_primaries", "bt709", "-color_trc", "bt709", "-colorspace", "bt709", "-c:a", "copy", "-movflags", "+faststart", out)
	command.Dir = tmp
	configureTimelineWorker(command)
	if err = command.Run(); err != nil {
		return "", fmt.Errorf("账号调色未完成，已保留未调色母版，请核对滤镜和视频")
	}
	keep = true
	return out, nil
}
