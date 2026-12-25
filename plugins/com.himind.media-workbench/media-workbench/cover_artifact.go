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
	Accent       string `json:"accent,omitempty"`
	Align        string `json:"align,omitempty"`
	Width        int    `json:"width,omitempty"`
	LineHeight   int    `json:"line_height,omitempty"`
	Bold         *bool  `json:"bold,omitempty"`
	Italic       *bool  `json:"italic,omitempty"`
	Underline    *bool  `json:"underline,omitempty"`
	Outline      *bool  `json:"outline,omitempty"`
	Shadow       *bool  `json:"shadow,omitempty"`
	OutlineWidth int    `json:"outline_width,omitempty"`
	OutlineColor string `json:"outline_color,omitempty"`
}

type coverTypography struct {
	Title           *coverTextOverride `json:"title,omitempty"`
	Detail          *coverTextOverride `json:"detail,omitempty"`
	Brand           *coverTextOverride `json:"brand,omitempty"`
	PlainBackground *bool              `json:"plain_background,omitempty"`
}

type coverStyleOverrides struct {
	BrandText     *string `json:"brand_text,omitempty"`
	VeilColor     string  `json:"veil_color,omitempty"`
	VeilStrength  *int    `json:"veil_strength,omitempty"`
	VeilCenter    *int    `json:"veil_center,omitempty"`
	VeilSpread    *int    `json:"veil_spread,omitempty"`
	Grade         *bool   `json:"grade,omitempty"`
	GradeBlack    string  `json:"grade_black,omitempty"`
	GradeWhite    string  `json:"grade_white,omitempty"`
	Frame         *bool   `json:"frame,omitempty"`
	Grain         *bool   `json:"grain,omitempty"`
	Accent        *bool   `json:"accent,omitempty"`
	AccentColor   string  `json:"accent_color,omitempty"`
	Seal          *bool   `json:"seal,omitempty"`
	SealWidth     *int    `json:"seal_width,omitempty"`
	SealRight     *int    `json:"seal_right,omitempty"`
	SealBottom    *int    `json:"seal_bottom,omitempty"`
	SealOpacity   *int    `json:"seal_opacity,omitempty"`
	DetailGap     *int    `json:"detail_gap,omitempty"`
	TextBottom    *int    `json:"text_bottom,omitempty"`
	GrainStrength *int    `json:"grain_strength,omitempty"`
	FrameWidth    *int    `json:"frame_width,omitempty"`
	FrameInset    *int    `json:"frame_inset,omitempty"`
	FrameColor    string  `json:"frame_color,omitempty"`
	FrameOpacity  *int    `json:"frame_opacity,omitempty"`
}

func validCoverColor(value string) bool {
	if value == "" {
		return true
	}
	_, err := hex.DecodeString(strings.TrimPrefix(value, "#"))
	return len(value) == 7 && value[0] == '#' && err == nil
}

func (style *coverStyleOverrides) validate() error {
	if style == nil {
		return nil
	}
	for _, value := range []string{style.VeilColor, style.GradeBlack, style.GradeWhite, style.AccentColor, style.FrameColor} {
		if !validCoverColor(value) {
			return fmt.Errorf("装饰颜色须为 #RRGGBB")
		}
	}
	for _, value := range []*int{style.VeilStrength, style.VeilCenter, style.VeilSpread, style.SealWidth, style.SealRight, style.SealBottom, style.SealOpacity, style.FrameOpacity, style.GrainStrength} {
		if value != nil && (*value < 0 || *value > 100) {
			return fmt.Errorf("装饰参数须在 0%%–100%% 之间")
		}
	}
	if (style.SealWidth != nil && (*style.SealWidth < 1 || *style.SealWidth > 40)) ||
		(style.VeilSpread != nil && *style.VeilSpread < 1) ||
		(style.FrameWidth != nil && (*style.FrameWidth < 1 || *style.FrameWidth > 30)) ||
		(style.FrameInset != nil && (*style.FrameInset < 0 || *style.FrameInset > 20)) ||
		(style.DetailGap != nil && (*style.DetailGap < 0 || *style.DetailGap > 40)) ||
		(style.TextBottom != nil && (*style.TextBottom < 45 || *style.TextBottom > 96)) {
		return fmt.Errorf("画面装饰或文字间距超出可调范围")
	}
	if style.BrandText != nil && len([]rune(*style.BrandText)) > 110 {
		return fmt.Errorf("品牌字最多 110 字")
	}
	return nil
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
		if layer.Font != "" && !idPattern.MatchString(layer.Font) {
			return fmt.Errorf("封面字体不可用")
		}
		if !validCoverColor(layer.Color) || !validCoverColor(layer.Accent) || !validCoverColor(layer.OutlineColor) {
			return fmt.Errorf("文字颜色须为 #RRGGBB")
		}
		if layer.OutlineWidth < 0 || layer.OutlineWidth > 24 {
			return fmt.Errorf("描边粗细须在 1–24 px 之间")
		}
		if layer.FontSize != 0 && (layer.FontSize < 16 || layer.FontSize > 240) {
			return fmt.Errorf("字号须在 16–240 px 之间")
		}
		if (layer.X != nil && (*layer.X < 4 || *layer.X > 96)) || (layer.Y != nil && (*layer.Y < 3 || *layer.Y > 92)) {
			return fmt.Errorf("文字位置超出可调范围")
		}
		if (layer.Width != 0 && (layer.Width < 10 || layer.Width > 92)) ||
			(layer.LineHeight != 0 && (layer.LineHeight < 70 || layer.LineHeight > 250)) {
			return fmt.Errorf("文字宽度须在 10%%–92%% 之间，行高须在 70%%–250%% 之间")
		}
		switch layer.Align {
		case "", "left", "center", "right":
		default:
			return fmt.Errorf("文字对齐方式无效")
		}
	}
	return nil
}

type coverDraft struct {
	ImagePath string `json:"image_path,omitempty"`
	ImageSHA string `json:"image_sha256,omitempty"`
	CoverTemplate   *coverTemplateReference `json:"cover_template,omitempty"`
	Typography      *coverTypography        `json:"typography,omitempty"`
	Adjustments     *coverAdjustments       `json:"adjustments,omitempty"`
	StyleOverrides  *coverStyleOverrides    `json:"style_overrides,omitempty"`
	Ratio           string                  `json:"cover_ratio,omitempty"`
	FocusX          *int                    `json:"cover_focus_x,omitempty"`
	FocusY          *int                    `json:"cover_focus_y,omitempty"`
	Schema          string                  `json:"schema"`
	Title           string                  `json:"title"`
	TitleLayout     *coverTitleLayout       `json:"title_layout,omitempty"`
	Detail          string                  `json:"detail,omitempty"`
	VideoArtifactID string                  `json:"video_artifact_id,omitempty"`
	SourceTimeMS    *int64                  `json:"source_time_ms,omitempty"`
	SourceFrame     *coverSourceFrame       `json:"source_frame,omitempty"`
	Notes           string                  `json:"notes,omitempty"`
	UpdatedAt       string                  `json:"updated_at"`
}

type coverSourceFrame struct {
	Path             string `json:"path"`
	SHA256           string `json:"sha256"`
	Frame            int    `json:"frame"`
	TimeMS           int64  `json:"time_ms"`
	TimelineRevision int    `json:"timeline_revision"`
	TimelineSHA256   string `json:"timeline_sha256"`
}

type coverTitleLinePlacement struct {
	Align string `json:"align,omitempty"`
	X     *int   `json:"x,omitempty"`
	Y     *int   `json:"y,omitempty"`
}

type coverTitleLayout struct {
	Lines []coverTitleLinePlacement `json:"lines"`
}

func (layout *coverTitleLayout) validate(title string) error {
	if layout == nil {
		return nil
	}
	lines := strings.Split(title, "\n")
	if len(lines) > 2 || len(lines) != len(layout.Lines) {
		return fmt.Errorf("逐行排版设置必须与一至两行主标题对应")
	}
	for i, line := range layout.Lines {
		if strings.TrimSpace(lines[i]) == "" {
			return fmt.Errorf("请填写主标题第 %d 行", i+1)
		}
		switch line.Align {
		case "", "left", "center", "right":
		default:
			return fmt.Errorf("主标题第 %d 行的对齐方式无效", i+1)
		}
		if (line.X != nil && (*line.X < 4 || *line.X > 96)) || (line.Y != nil && (*line.Y < 3 || *line.Y > 92)) {
			return fmt.Errorf("主标题第 %d 行的位置超出安全区", i+1)
		}
	}
	return nil
}

func coverTitleLength(title string) int {
	length := len([]rune(title))
	if strings.Count(title, "\n") == 1 {
		length--
	}
	return length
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
		Typography:    in.CoverTypography, Ratio: in.CoverRatio, FocusX: in.CoverFocusX, FocusY: in.CoverFocusY,
		Adjustments: in.CoverAdjustments, StyleOverrides: in.CoverStyleOverrides,
		Schema: "himind.cover-draft.v1", Title: strings.TrimSpace(in.Title), Detail: strings.TrimSpace(in.Detail),
		TitleLayout: in.CoverTitleLayout, VideoArtifactID: strings.TrimSpace(in.ArtifactID), Notes: strings.TrimSpace(in.Note), UpdatedAt: now(),
		SourceFrame: in.CoverSourceFrame,
	}
	draft.Title = strings.ReplaceAll(draft.Title, "\r\n", "\n")
	if in.ImagePath != "" {
		path, imageErr := editionInput(root, in.ImagePath)
		ext := strings.ToLower(filepath.Ext(path))
		if imageErr != nil || draft.SourceFrame != nil || (ext != ".png" && ext != ".jpg" && ext != ".jpeg") || !validAtelierSHA256(in.SHA256) || verifyArtifactDigest(path, in.SHA256) != nil {
			return nil, himindjsonrpc.InvalidParams("底图已变更或不可读，请重新选择项目内的图片")
		}
		draft.ImagePath, draft.ImageSHA = workspaceRelativePath(root, path), in.SHA256
	}
	draft.SourceTimeMS = in.SourceTimeMS
	if draft.SourceTimeMS != nil && *draft.SourceTimeMS < 0 {
		return nil, himindjsonrpc.InvalidParams("封面时间须大于等于零")
	}
	if draft.SourceFrame != nil {
		frame := draft.SourceFrame
		wantDir := filepath.Join(metadataDir, "workbench-covers", projectID, "source")
		if frame.Frame < 0 || frame.TimeMS < 0 || frame.TimelineRevision < 1 || len(frame.SHA256) != 64 || !strings.HasSuffix(strings.ToLower(frame.Path), ".png") {
			return nil, himindjsonrpc.InvalidParams("封面来源画面信息无效")
		}
		if _, err := hex.DecodeString(frame.SHA256); err != nil || len(frame.TimelineSHA256) != 64 {
			return nil, himindjsonrpc.InvalidParams("封面来源画面摘要无效")
		}
		if _, err := hex.DecodeString(frame.TimelineSHA256); err != nil {
			return nil, himindjsonrpc.InvalidParams("封面来源画面摘要无效")
		}
		cleanPath := filepath.Clean(filepath.FromSlash(frame.Path))
		if cleanPath != filepath.Join(wantDir, frame.SHA256+".png") {
			return nil, himindjsonrpc.InvalidParams("封面来源画面不属于当前项目")
		}
		resolved, err := workspaceFile(root, frame.Path)
		if err != nil {
			return nil, himindjsonrpc.InvalidParams(err.Error())
		}
		actual, err := fileSHA256(resolved)
		if err != nil || !strings.EqualFold(actual, frame.SHA256) {
			return nil, himindjsonrpc.InvalidParams("封面来源画面文件已变更，请重新选帧")
		}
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
	if err := draft.StyleOverrides.validate(); err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	for _, focus := range []*int{draft.FocusX, draft.FocusY} {
		if focus != nil && (*focus < 0 || *focus > 100) {
			return nil, himindjsonrpc.InvalidParams("封面取景须在 0%–100% 之间")
		}
	}
	if err := draft.TitleLayout.validate(draft.Title); err != nil {
		return nil, himindjsonrpc.InvalidParams(err.Error())
	}
	if coverTitleLength(draft.Title) > 30 || len([]rune(draft.Detail)) > 40 {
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
			if draft.TitleLayout == nil && previous.TitleLayout.validate(draft.Title) == nil {
				draft.TitleLayout = previous.TitleLayout
			}
		}
		if draft.Typography == nil {
			draft.Typography = previous.Typography
		}
		if draft.Adjustments == nil {
			draft.Adjustments = previous.Adjustments
		}
		if draft.StyleOverrides == nil {
			draft.StyleOverrides = previous.StyleOverrides
		}
		if draft.Ratio == "" {
			draft.Ratio = previous.Ratio
		}
		if draft.FocusY == nil {
			draft.FocusY = previous.FocusY
		}
		if draft.FocusX == nil {
			draft.FocusX = previous.FocusX
		}
		if in.CoverTemplate == nil && draft.VideoArtifactID == previous.VideoArtifactID && draft.SourceTimeMS == nil {
			draft.SourceTimeMS = previous.SourceTimeMS
		}
		if draft.SourceFrame == nil && in.SourceTimeMS == nil {
			draft.SourceFrame = previous.SourceFrame
			if in.ImagePath == "" && draft.VideoArtifactID == previous.VideoArtifactID {
				draft.ImagePath, draft.ImageSHA = previous.ImagePath, previous.ImageSHA
			}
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
	item.Title = strings.ReplaceAll(item.Title, "\r\n", "\n")
	item.Detail = strings.TrimSpace(item.Detail)
	if err := item.TitleLayout.validate(item.Title); err != nil {
		return nil, err
	}
	if err := validateCoverTypography(item.Typography); err != nil {
		return nil, err
	}
	if err := item.Adjustments.validate(); err != nil {
		return nil, err
	}
	if err := item.StyleOverrides.validate(); err != nil {
		return nil, err
	}
	for _, focus := range []*float64{item.FocusX, item.FocusY} {
		if focus != nil && (*focus < 0 || *focus > 1) {
			return nil, fmt.Errorf("封面取景须在 0 到 1 之间")
		}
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
	if item.SourceFrameSHA256 != "" {
		if _, err := hex.DecodeString(item.SourceFrameSHA256); err != nil || len(item.SourceFrameSHA256) != 64 {
			return nil, fmt.Errorf("封面来源画面摘要无效")
		}
	}
	if item.TemplateID == "" {
		return nil, fmt.Errorf("cover.template_id is required")
	}
	if item.Title == "" {
		return nil, fmt.Errorf("cover.title is required")
	}
	if coverTitleLength(item.Title) > 30 {
		return nil, fmt.Errorf("主标题最多 30 字")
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
		output.FileModified = mediaModified(info)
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

// Resolve ambiguous changes (for example, restored files) once per request.
type coverChecks struct {
	strict  bool
	results map[string]bool
}

func (c coverChecks) matches(a artifact, info os.FileInfo) bool {
	if !info.Mode().IsRegular() || a.Size > 0 && info.Size() != a.Size {
		return false
	}
	if !c.strict && previewIntegrity(a, info) != "changed" {
		return true
	}
	key := a.Path + "\x00" + a.SHA256 + "\x00" + mediaModified(info)
	if result, ok := c.results[key]; ok {
		return result
	}
	digest, err := fileSHA256(a.Path)
	result := err == nil && strings.EqualFold(digest, a.SHA256)
	c.results[key] = result
	return result
}
func coverArtifactState(root, timelineHash string, item artifact, artifacts []artifact, checks coverChecks) string {
	if item.Cover == nil {
		return ""
	}
	state := firstNonEmpty(strings.TrimSpace(item.Cover.State), "approved")
	if state == "draft" {
		return "draft"
	}
	if timelineHash != strings.ToLower(item.Cover.TimelineSHA256) {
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
	registered := *video
	registered.Path = videoPath
	if !validAtelierSHA256(video.SHA256) || !checks.matches(registered, videoInfo) {
		return "stale"
	}
	for _, output := range item.Cover.Outputs {
		path, err := workspaceFile(root, output.Path)
		if err != nil {
			return "stale"
		}
		info, e := os.Stat(path)
		if e != nil || !checks.matches(artifact{Path: path, SHA256: output.SHA256, Size: output.Size, FileModified: output.FileModified, CreatedAt: item.CreatedAt}, info) {
			return "stale"
		}
	}
	return "approved"
}

func enrichCoverArtifacts(root, projectID string, items []artifact) []artifact {
	return coverArtifactsFor(root, projectID, items, true)
}
func previewCoverArtifacts(root, projectID string, items []artifact) []artifact {
	return coverArtifactsFor(root, projectID, items, false)
}
func coverArtifactsFor(root, projectID string, items []artifact, strict bool) []artifact {
	checks := coverChecks{strict: strict, results: map[string]bool{}}
	var timelineHash string
	loaded := false
	result := make([]artifact, len(items))
	copy(result, items)
	for index := range result {
		if result[index].Role != "cover" || result[index].Cover == nil {
			continue
		}
		metadata := *result[index].Cover
		if !loaded {
			timelineHash = currentTimelineSHA256(root, projectID)
			loaded = true
		}
		metadata.State = coverArtifactState(root, timelineHash, result[index], result, checks)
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
	artifacts := previewCoverArtifacts(root, projectID, previewArtifactList(root, projectID))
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
	profile, _ := activeEditingProfile(root, item)
	_ = readJSON(coverDraftPath(root, projectID), &draft)
	return map[string]any{
		"state": "ready", "project_id": projectID, "cover_draft": draft,
		"default_cover_template": item.DefaultCover,
		"local_files": finishedFileOptions(root),
		"editing_profile": profile,
		"timeline_revision":      revision, "timeline_sha256": timelineHash, "timeline": snapshot,
		"videos": videos, "latest_video": latestArtifact(artifacts, "video/"),
		"latest_cover": latestCoverArtifact(artifacts), "delivery_bundle": projectDeliveryBundle(artifacts),
	}, nil
}
