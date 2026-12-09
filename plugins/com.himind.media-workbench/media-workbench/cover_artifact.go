package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"himind-plugin/media-workbench/internal/himindjsonrpc"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type coverTextOverride struct {
	Font         string `json:"font,omitempty"`
	FontSize     int    `json:"font_size,omitempty"`
	X            *int   `json:"x,omitempty"`
	Y            *int   `json:"y,omitempty"`
	Color        string `json:"color,omitempty"`
	Bold         bool   `json:"bold,omitempty"`
	Italic       bool   `json:"italic,omitempty"`
	Underline    bool   `json:"underline,omitempty"`
	Outline      bool   `json:"outline,omitempty"`
	Shadow       bool   `json:"shadow,omitempty"`
	OutlineWidth int    `json:"outline_width,omitempty"`
	OutlineColor string `json:"outline_color,omitempty"`
}

type coverTypography struct {
	Title           *coverTextOverride `json:"title,omitempty"`
	Detail          *coverTextOverride `json:"detail,omitempty"`
	Brand           *coverTextOverride `json:"brand,omitempty"`
	PlainBackground bool               `json:"plain_background,omitempty"`
}

type coverAdjustments struct {
	Brightness int `json:"brightness,omitempty"`
	Contrast   int `json:"contrast,omitempty"`
	Saturation int `json:"saturation,omitempty"`
	Warmth     int `json:"warmth,omitempty"`
}

func (a *coverAdjustments) validate() error {
	if a != nil {
		for _, value := range [...]int{a.Brightness, a.Contrast, a.Saturation, a.Warmth} {
			if value < -100 || value > 100 {
				return fmt.Errorf("封面调色范围为 −100 到 100")
			}
		}
	}
	return nil
}

func validateCoverTypography(value *coverTypography) error {
	if value == nil {
		return nil
	}
	for _, layer := range []*coverTextOverride{value.Title, value.Detail, value.Brand} {
		if layer == nil {
			continue
		}
		switch layer.Font {
		case "", "zcool-xiaowei", "ma-shan-zheng", "long-cang":
		default:
			return fmt.Errorf("封面字体不可用")
		}
		if layer.Color != "" {
			_, err := hex.DecodeString(strings.TrimPrefix(layer.Color, "#"))
			if len(layer.Color) != 7 || layer.Color[0] != '#' || err != nil {
				return fmt.Errorf("文字颜色须为 #RRGGBB")
			}
		}
		if layer.OutlineColor != "" {
			_, err := hex.DecodeString(strings.TrimPrefix(layer.OutlineColor, "#"))
			if len(layer.OutlineColor) != 7 || layer.OutlineColor[0] != '#' || err != nil {
				return fmt.Errorf("描边颜色须为 #RRGGBB")
			}
		}
		if layer.OutlineWidth < 0 || layer.OutlineWidth > 24 {
			return fmt.Errorf("描边粗细须在 1–24 px 之间")
		}
		if layer.FontSize != 0 && (layer.FontSize < 16 || layer.FontSize > 240) {
			return fmt.Errorf("字号须在 16–240 px 之间")
		}
		if (layer.X != nil && (*layer.X < 10 || *layer.X > 90)) || (layer.Y != nil && (*layer.Y < 3 || *layer.Y > 90)) {
			return fmt.Errorf("文字位置超出可调范围")
		}
	}
	return nil
}

type coverDraft struct {
	CoverTemplate   *coverTemplateReference `json:"cover_template,omitempty"`
	Typography      *coverTypography        `json:"typography,omitempty"`
	Adjustments     *coverAdjustments       `json:"adjustments,omitempty"`
	Ratio           string                  `json:"cover_ratio,omitempty"`
	FocusY          *int                    `json:"cover_focus_y,omitempty"`
	Schema          string                  `json:"schema"`
	Title           string                  `json:"title"`
	Detail          string                  `json:"detail,omitempty"`
	VideoArtifactID string                  `json:"video_artifact_id,omitempty"`
	SourceTimeMS    *int64                  `json:"source_time_ms,omitempty"`
	Notes           string                  `json:"notes,omitempty"`
	UpdatedAt       string                  `json:"updated_at"`
}

type coverTemplateReference struct {
	PackContentSHA256 string `json:"pack_content_sha256,omitempty"`
	TemplateID        string `json:"template_id"`
	PackID            string `json:"pack_id,omitempty"`
	PackVersion       string `json:"pack_version,omitempty"`
	StyleID           string `json:"style_id,omitempty"`
	BrandID           string `json:"brand_id,omitempty"`
	TemplateSHA256    string `json:"template_sha256,omitempty"`
	EngineVersion     string `json:"engine_version,omitempty"`
}

func validateCoverTemplateReference(ref coverTemplateReference) error {
	if ref.PackContentSHA256 != "" {
		if len(ref.PackContentSHA256) != 64 {
			return fmt.Errorf("cover.pack_content_sha256 is invalid")
		}
		if _, err := hex.DecodeString(ref.PackContentSHA256); err != nil {
			return fmt.Errorf("cover.pack_content_sha256 is invalid")
		}
	}
	if ref.PackID == "" {
		if ref.TemplateID == "fullbleed-v1" || ref.PackVersion != "" || ref.StyleID != "" || ref.BrandID != "" || ref.TemplateSHA256 != "" || ref.PackContentSHA256 != "" {
			return fmt.Errorf("cover template pack reference is incomplete")
		}
		return nil
	}
	if ref.TemplateID == "" || ref.PackVersion == "" || ref.StyleID == "" || ref.BrandID == "" || ref.EngineVersion == "" {
		return fmt.Errorf("cover template pack reference is incomplete")
	}
	if len(ref.TemplateSHA256) != 64 {
		return fmt.Errorf("cover.template_sha256 is required")
	}
	if _, err := hex.DecodeString(ref.TemplateSHA256); err != nil {
		return fmt.Errorf("cover.template_sha256 is invalid")
	}
	return nil
}

func coverDraftPath(root, projectID string) string {
	return filepath.Join(root, metadataDir, projectDir, projectID, "cover-draft.json")
}

func coverDraftSaveCapability(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	projectID := strings.TrimSpace(in.ProjectID)
	if !idPattern.MatchString(projectID) {
		return nil, himindjsonrpc.InvalidParams("project_id is required")
	}
	if _, err := loadProject(root, projectID); err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	draft := coverDraft{
		CoverTemplate: in.CoverTemplate,
		Typography:    in.CoverTypography, Ratio: in.CoverRatio, FocusY: in.CoverFocusY,
		Adjustments: in.CoverAdjustments,
		Schema:      "himind.cover-draft.v1", Title: strings.TrimSpace(in.Title), Detail: strings.TrimSpace(in.Detail),
		VideoArtifactID: strings.TrimSpace(in.ArtifactID), Notes: strings.TrimSpace(in.Note), UpdatedAt: now(),
	}
	draft.SourceTimeMS = in.SourceTimeMS
	if draft.SourceTimeMS != nil && *draft.SourceTimeMS < 0 {
		return nil, himindjsonrpc.InvalidParams("封面时间须大于等于零")
	}
	if draft.Title == "" {
		return nil, himindjsonrpc.InvalidParams("title is required")
	}
	if draft.CoverTemplate != nil {
		if err := validateCoverTemplateReference(*draft.CoverTemplate); err != nil {
			return nil, himindjsonrpc.InvalidParams(err.Error())
		}
	}
	if err := validateCoverTypography(draft.Typography); err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	if err := draft.Adjustments.validate(); err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	if len([]rune(draft.Title)) > 30 || len([]rune(draft.Detail)) > 40 {
		return nil, himindjsonrpc.InvalidParams("cover copy exceeds title/detail length limits")
	}
	path := coverDraftPath(root, projectID)
	unlock, err := acquireFilePathLock(path+".lock", 5*time.Second)
	if err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	defer unlock()
	var previous coverDraft
	if readJSON(path, &previous) == nil {
		if draft.CoverTemplate == nil {
			draft.CoverTemplate = previous.CoverTemplate
		}
		if draft.Typography == nil {
			draft.Typography = previous.Typography
		}
		if draft.Adjustments == nil {
			draft.Adjustments = previous.Adjustments
		}
		if draft.Ratio == "" {
			draft.Ratio = previous.Ratio
		}
		if draft.FocusY == nil {
			draft.FocusY = previous.FocusY
		}
		if in.CoverTemplate == nil && draft.VideoArtifactID == previous.VideoArtifactID && draft.SourceTimeMS == nil {
			draft.SourceTimeMS = previous.SourceTimeMS
		}
	}
	if err := writeArchiveJSON(path, draft); err != nil {
		return nil, himindjsonrpc.InternalError(err.Error())
	}
	return map[string]any{"state": "saved", "draft": draft}, nil
}

func normalizeCoverMetadata(root string, metadata *coverMetadata) (*coverMetadata, error) {
	if metadata == nil {
		return nil, fmt.Errorf("cover metadata is required")
	}
	item := *metadata
	item.Schema = firstNonEmpty(strings.TrimSpace(item.Schema), "himind.workbench-cover.v1")
	item.State = firstNonEmpty(strings.TrimSpace(item.State), "approved")
	item.VideoArtifactID = strings.TrimSpace(item.VideoArtifactID)
	item.TimelineSHA256 = strings.ToLower(strings.TrimSpace(item.TimelineSHA256))
	item.TemplateID = strings.TrimSpace(item.TemplateID)
	item.Title = strings.TrimSpace(item.Title)
	item.Detail = strings.TrimSpace(item.Detail)
	if err := validateCoverTypography(item.Typography); err != nil {
		return nil, err
	}
	if err := item.Adjustments.validate(); err != nil {
		return nil, err
	}
	if err := validateCoverTemplateReference(coverTemplateReference{PackContentSHA256: item.PackContentSHA256, TemplateID: item.TemplateID, PackID: item.PackID, PackVersion: item.PackVersion, StyleID: item.StyleID, BrandID: item.BrandID, TemplateSHA256: item.TemplateSHA256, EngineVersion: item.EngineVersion}); err != nil {
		return nil, err
	}
	if item.VideoArtifactID == "" {
		return nil, fmt.Errorf("cover.video_artifact_id is required")
	}
	if item.TimelineRevision <= 0 {
		return nil, fmt.Errorf("cover.timeline_revision must be positive")
	}
	if len(item.TimelineSHA256) != 64 {
		return nil, fmt.Errorf("cover.timeline_sha256 must be a sha256 hex digest")
	}
	if item.SourceTimeMS < 0 {
		return nil, fmt.Errorf("cover.source_time_ms must be non-negative")
	}
	if item.TemplateID == "" {
		return nil, fmt.Errorf("cover.template_id is required")
	}
	if item.Title == "" {
		return nil, fmt.Errorf("cover.title is required")
	}
	if item.TitleSafeScore < 0 || item.TitleSafeScore > 100 {
		return nil, fmt.Errorf("cover.title_safe_score must be between 0 and 100")
	}
	if item.CopySHA256 == "" {
		payload, _ := json.Marshal(map[string]string{"title": item.Title, "detail": item.Detail})
		digest := sha256.Sum256(payload)
		item.CopySHA256 = hex.EncodeToString(digest[:])
	}
	if len(item.Outputs) == 0 {
		return nil, fmt.Errorf("cover.outputs is required")
	}
	outputs := make([]coverOutput, 0, len(item.Outputs))
	for _, output := range item.Outputs {
		if output.Width < 540 || output.Height < 720 {
			return nil, fmt.Errorf("cover output dimensions are invalid: %dx%d", output.Width, output.Height)
		}
		source, err := workspaceFile(root, strings.TrimSpace(output.Path))
		if err != nil {
			return nil, fmt.Errorf("cover output %dx%d: %w", output.Width, output.Height, err)
		}
		info, err := os.Stat(source)
		if err != nil || !info.Mode().IsRegular() {
			return nil, fmt.Errorf("cover output is unavailable: %s", source)
		}
		hash, err := fileSHA256(source)
		if err != nil {
			return nil, err
		}
		if output.SHA256 != "" && !strings.EqualFold(output.SHA256, hash) {
			return nil, fmt.Errorf("cover output hash mismatch: %s", source)
		}
		output.Path = workspaceRelativePath(root, source)
		output.SHA256 = hash
		output.Size = info.Size()
		outputs = append(outputs, output)
	}
	item.Outputs = outputs
	return &item, nil
}

func archiveCoverOutputs(root, artifactID string, metadata *coverMetadata) error {
	if metadata == nil || len(metadata.Outputs) == 0 {
		return nil
	}
	artifactRoot := filepath.Join(root, metadataDir, artifactDir)
	if err := os.MkdirAll(artifactRoot, 0o755); err != nil {
		return err
	}
	outputs := make([]coverOutput, 0, len(metadata.Outputs))
	for _, output := range metadata.Outputs {
		source, err := workspaceFile(root, output.Path)
		if err != nil {
			return err
		}
		ext := strings.ToLower(filepath.Ext(source))
		if ext == "" {
			ext = ".png"
		}
		target := filepath.Join(artifactRoot, fmt.Sprintf("%s-%dx%d%s", artifactID, output.Width, output.Height, ext))
		if filepath.Clean(source) != filepath.Clean(target) {
			if err := copyDeliveryFile(source, target); err != nil {
				return err
			}
		}
		info, err := os.Stat(target)
		if err != nil {
			return err
		}
		hash, err := fileSHA256(target)
		if err != nil {
			return err
		}
		output.Path = workspaceRelativePath(root, target)
		output.SHA256 = hash
		output.Size = info.Size()
		outputs = append(outputs, output)
	}
	metadata.Outputs = outputs
	return nil
}

func currentTimelineSHA256(root, projectID string) string {
	hash, err := fileSHA256(timelineStorePath(root, projectID))
	if err != nil {
		return ""
	}
	return strings.ToLower(hash)
}

func findArtifactInList(items []artifact, artifactID string) *artifact {
	for index := range items {
		if items[index].ID == artifactID {
			copy := items[index]
			return &copy
		}
	}
	return nil
}

func coverArtifactState(root, projectID string, item artifact, artifacts []artifact) string {
	if item.Cover == nil {
		return ""
	}
	state := firstNonEmpty(strings.TrimSpace(item.Cover.State), "approved")
	if state == "draft" {
		return "draft"
	}
	if currentTimelineSHA256(root, projectID) != strings.ToLower(item.Cover.TimelineSHA256) {
		return "stale"
	}
	video := findArtifactInList(artifacts, item.Cover.VideoArtifactID)
	if video == nil || !video.Ready || !strings.HasPrefix(video.Kind, "video/") {
		return "stale"
	}
	if video.Lineage != nil && (video.Lineage.TimelineRevision != item.Cover.TimelineRevision ||
		!strings.EqualFold(video.Lineage.TimelineSHA256, item.Cover.TimelineSHA256)) {
		return "stale"
	}
	videoPath, err := workspaceFile(root, video.Path)
	if err != nil {
		return "stale"
	}
	videoInfo, err := os.Stat(videoPath)
	if err != nil || !videoInfo.Mode().IsRegular() {
		return "stale"
	}
	if video.Size > 0 && video.Size != videoInfo.Size() {
		return "stale"
	}
	videoHash, err := fileSHA256(videoPath)
	if err != nil || video.SHA256 == "" || !strings.EqualFold(videoHash, video.SHA256) {
		return "stale"
	}
	for _, output := range item.Cover.Outputs {
		path, err := workspaceFile(root, output.Path)
		if err != nil {
			return "stale"
		}
		hash, err := fileSHA256(path)
		if err != nil || (output.SHA256 != "" && !strings.EqualFold(hash, output.SHA256)) {
			return "stale"
		}
	}
	return "approved"
}

func enrichCoverArtifacts(root, projectID string, items []artifact) []artifact {
	result := make([]artifact, len(items))
	copy(result, items)
	for index := range result {
		if result[index].Role != "cover" || result[index].Cover == nil {
			continue
		}
		metadata := *result[index].Cover
		metadata.State = coverArtifactState(root, projectID, result[index], result)
		result[index].Cover = &metadata
	}
	return result
}

func latestCoverArtifact(items []artifact) any {
	for _, item := range items {
		if item.Role == "cover" && item.Ready && item.Cover != nil {
			return item
		}
	}
	return nil
}

func projectDeliveryBundle(items []artifact) map[string]any {
	video := latestArtifact(items, "video/")
	if video == nil {
		return map[string]any{"schema": "himind.delivery-bundle.v1", "state": "video_missing", "video": nil, "cover": nil}
	}
	videoItem := video.(artifact)
	var coverItem *artifact
	for index := range items {
		item := &items[index]
		if item.Role != "cover" || item.Cover == nil {
			continue
		}
		if item.Cover.VideoArtifactID == videoItem.ID {
			coverItem = item
			break
		}
	}
	if coverItem == nil {
		return map[string]any{"schema": "himind.delivery-bundle.v1", "state": "cover_missing", "video": videoItem, "cover": nil, "cover_state": "missing"}
	}
	coverState := firstNonEmpty(coverItem.Cover.State, "draft")
	state := "ready"
	if coverState != "approved" {
		state = "cover_" + coverState
	}
	return map[string]any{
		"schema": "himind.delivery-bundle.v1", "state": state,
		"video": videoItem, "video_artifact_id": videoItem.ID,
		"cover": *coverItem, "cover_artifact_id": coverItem.ID, "cover_state": coverState,
	}
}

func coverContextCapability(in requestInput) (any, *himindjsonrpc.Error) {
	root, err := workspace(in.WorkspaceRoot)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	projectID := strings.TrimSpace(in.ProjectID)
	if !idPattern.MatchString(projectID) {
		return nil, himindjsonrpc.InvalidParams("project_id is required")
	}
	item, err := loadProject(root, projectID)
	if err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	artifacts := enrichCoverArtifacts(root, projectID, projectArtifacts(root, projectID))
	videos := make([]artifact, 0)
	for _, item := range artifacts {
		if strings.HasPrefix(item.Kind, "video/") && item.Ready && item.Role == "delivery" {
			videos = append(videos, item)
		}
	}
	revision := 0
	var doc timelineDoc
	var snapshot *timelineDoc
	timelineHash := ""
	// The document and digest must describe the same bytes. Cover rendering
	// uses this snapshot only when it matches the selected delivery's lineage.
	if data, readErr := os.ReadFile(timelineStorePath(root, projectID)); readErr == nil && json.Unmarshal(data, &doc) == nil {
		revision = doc.Revision
		sum := sha256.Sum256(data)
		timelineHash = hex.EncodeToString(sum[:])
		snapshot = &doc
	}
	var draft coverDraft
	_ = readJSON(coverDraftPath(root, projectID), &draft)
	return map[string]any{
		"state": "ready", "project_id": projectID, "cover_draft": draft,
		"default_cover_template": item.DefaultCover,
		"timeline_revision":      revision, "timeline_sha256": timelineHash, "timeline": snapshot,
		"videos": videos, "latest_video": latestArtifact(artifacts, "video/"),
		"latest_cover": latestCoverArtifact(artifacts), "delivery_bundle": projectDeliveryBundle(artifacts),
	}, nil
}
