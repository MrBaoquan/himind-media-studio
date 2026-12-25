package main

import (
	"encoding/json"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"os"
	"path/filepath"
	"strings"

	"himind-plugin/media-workbench/internal/himindjsonrpc"
)

// Names are suggestions only. Never infer a pairing from a common directory.
func finishedFileOptions(root string) []string {
	var names []string
	entries, _ := os.ReadDir(root)
	for _, entry := range entries {
		if len(names) >= 100 {
			break
		}
		if strings.HasPrefix(entry.Name(), ".") || !entry.Type().IsRegular() {
			continue
		}
		switch strings.ToLower(filepath.Ext(entry.Name())) {
		case ".mp4", ".jpg", ".jpeg", ".png":
			names = append(names, entry.Name())
		}
	}
	return names
}

func editionInput(root, input string) (string, error) {
	path, err := workspaceFile(root, strings.TrimSpace(input))
	if err != nil {
		return "", fmt.Errorf("请使用项目文件夹内的文件")
	}
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return "", fmt.Errorf("文件不可用，请核对项目内路径")
	}
	return path, nil
}

// A finished edition is a user-declared derivative. Never infer a render
// preset, QA pass or filter from a file name, dimensions or duration.
func registerFinishedEdition(root, projectID string, in requestInput) (any, *himindjsonrpc.Error) {
	invalid := himindjsonrpc.InvalidParams
	if in.ArtifactRole != "delivery" || (in.ArtifactID != "") != (in.SHA256 != "") || in.Cover != nil || in.ExternalAssetRef != nil || in.ExpectedTimelineSHA256 == "" {
		return nil, invalid("登记后期版本需要明确指定当前时间线与成片文件")
	}
	if _, err := loadProject(root, projectID); err != nil {
		return nil, invalid(err.Error())
	}
	rev, hash := previewTimelineIdentity(root, projectID)
	var doc timelineDoc
	data, err := os.ReadFile(timelineStorePath(root, projectID))
	if err != nil || hash != in.ExpectedTimelineSHA256 || rev < 1 || json.Unmarshal(data, &doc) != nil || doc.Timebase.Num <= 0 || doc.Timebase.Den <= 0 || doc.DurationFrames <= 0 {
		return nil, invalid("时间线已变化或尚未保存，请刷新后重新核对")
	}
	src, err := editionInput(root, in.Path)
	if err != nil || !strings.EqualFold(filepath.Ext(src), ".mp4") {
		return nil, invalid("请选择项目内可读的 MP4 成片")
	}
	folder := filepath.Join(root, metadataDir, artifactDir)
	if err := os.MkdirAll(folder, 0755); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	if _, err := workspaceFile(root, folder); err != nil {
		return nil, invalid("项目归档目录不可用")
	}
	// All copies have fresh private names. Roll back only the files created here.
	var created []string
	defer func() {
		for _, name := range created {
			_ = os.Remove(name)
		}
	}()
	snapshot := func(path, ext string) (string, string, error) {
		target, err := os.CreateTemp(folder, "edition-*"+ext)
		if err != nil {
			return "", "", err
		}
		created = append(created, target.Name())
		defer target.Close()
		source, err := os.Open(path)
		if err != nil {
			return "", "", err
		}
		defer source.Close()
		if _, err = target.ReadFrom(source); err != nil {
			return "", "", err
		}
		if err = target.Sync(); err != nil {
			return "", "", err
		}
		return strings.TrimSuffix(filepath.Base(target.Name()), ext), target.Name(), nil
	}
	lineage := &renderLineage{TimelineRevision: rev, TimelineSHA256: hash}
	renderer := "external-finish"
	var originalSpec *deliveryVideoSpec
	if in.SHA256 != "" {
		parent, _, parentErr := findArtifactRecord(root, projectID, in.ArtifactID)
		if parentErr != nil || parent.Role != "delivery" || parent.Lineage == nil || parent.Lineage.TimelineSHA256 != hash || parent.Lineage.TimelineRevision != rev || !sameArtifactFile(src, parent.Path) || parent.Renderer == "external-finish" || strings.HasPrefix(parent.Renderer, "account-grade/") || verifyArtifactDigest(src, parent.SHA256) != nil {
			return nil, invalid("请选择本时间线原始渲染的母版，不能对外部版本或已调色成片重复套色")
		}
		graded, gradeErr := gradeEdition(root, projectID, src, folder, in.SHA256)
		if gradeErr != nil {
			return nil, invalid(gradeErr.Error())
		}
		defer os.RemoveAll(filepath.Dir(graded))
		renderer = "account-grade/" + in.SHA256
		originalSpec = parent.DeliverySpec
		if in.Naming == nil {
			in.Naming = parent.Naming
		}
		src = graded
	}
	id, path, err := snapshot(src, ".mp4")
	if err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	ref, err := probeMediaRef(root, id, path)
	if err != nil || ref.Kind != "video" || (originalSpec == nil && (ref.Width != doc.Canvas.Width || ref.Height != doc.Canvas.Height)) || (originalSpec != nil && (ref.Width != originalSpec.Width || ref.Height != originalSpec.Height)) {
		return nil, invalid("成片无法读取或尺寸与当前时间线不符")
	}
	frame := float64(doc.Timebase.Den) / float64(doc.Timebase.Num)
	if math.Abs(ref.VideoDurationSeconds-float64(doc.DurationFrames)*frame) > frame+0.001 {
		return nil, invalid("成片时长与当前时间线相差超过一帧，请核对版本")
	}
	video, err := describeArtifact(id, "video/mp4", path, projectID, renderer, true, lineage)
	if err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	video.Title = firstNonEmpty(strings.TrimSpace(in.Title), filepath.Base(src))
	video.Role = "delivery"
	video.Naming = in.Naming
	video.DeliverySpec = originalSpec
	var cover *artifact
	if in.ImagePath != "" {
		input, err := editionInput(root, in.ImagePath)
		if err != nil {
			return nil, invalid(err.Error())
		}
		ext := strings.ToLower(filepath.Ext(input))
		if ext != ".png" && ext != ".jpeg" && ext != ".jpg" {
			return nil, invalid("封面仅支持 PNG 或 JPEG")
		}
		cid, cp, err := snapshot(input, ext)
		if err != nil {
			return nil, himindjsonrpc.InternalError(err.Error())
		}
		file, err := os.Open(cp)
		if err != nil {
			return nil, invalid("无法读取封面")
		}
		config, format, decodeErr := image.DecodeConfig(file)
		if decodeErr == nil && int64(config.Width)*int64(config.Height) <= 40000000 && config.Width > 0 && config.Height > 0 {
			if _, seekErr := file.Seek(0, 0); seekErr != nil {
				decodeErr = seekErr
			} else {
				_, _, decodeErr = image.Decode(file)
			}
		} else {
			decodeErr = fmt.Errorf("封面尺寸或格式无效")
		}
		file.Close()
		if decodeErr != nil || (format != "png" && format != "jpeg") || (ext == ".png") != (format == "png") || config.Width < 540 || config.Height < 720 {
			return nil, invalid("请提供有效的 PNG 或 JPEG 封面，尺寸至少 540 × 720")
		}
		pic, err := describeArtifact(cid, "image/"+format, cp, projectID, "external-finish", true, lineage)
		if err != nil {
			return nil, himindjsonrpc.InternalError(err.Error())
		}
		pic.Title = filepath.Base(input)
		pic.Role = "cover"
		pic.Cover, err = normalizeCoverMetadata(root, &coverMetadata{TemplateID: "external-finish", Title: "外部定稿", VideoArtifactID: id, TimelineRevision: rev, TimelineSHA256: hash, Outputs: []coverOutput{{Path: cp, Width: config.Width, Height: config.Height, SHA256: pic.SHA256}}})
		if err != nil {
			return nil, invalid(err.Error())
		}
		cover = &pic
	}
	if currentTimelineSHA256(root, projectID) != hash {
		return nil, invalid("时间线已更新，请重新登记")
	}
	if cover != nil {
		created = append(created, cover.Path+".json")
		if err = writeArtifactRecord(cover.Path+".json", *cover); err != nil {
			return nil, himindjsonrpc.InternalError(err.Error())
		}
	}
	created = append(created, video.Path+".json")
	if err = writeArtifactRecord(video.Path+".json", video); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	created = nil
	return map[string]any{"state": "registered", "artifact": video, "cover": cover, "path": workspaceRelativePath(root, video.Path)}, nil
}
