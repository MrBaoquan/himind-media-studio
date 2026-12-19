package cover

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

const EngineVersion = "1.0.0"

type Brand struct {
	ID   string `json:"id"`
	CN   string `json:"cn"`
	EN   string `json:"en,omitempty"`
	Seal string `json:"seal,omitempty"`
}

type TextStyle struct {
	appearance TextAppearance
	X          float64 `json:"x"`
	Y          float64 `json:"y"`
	Width      float64 `json:"width"`
	Size       float64 `json:"size"`
	MinSize    float64 `json:"min_size"`
	LineHeight float64 `json:"line_height"`
	MaxLines   int     `json:"max_lines"`
	Color      string  `json:"color"`
	Accent     string  `json:"accent,omitempty"`
	Align      string  `json:"align"`
}

type Style struct {
	ID              string      `json:"id"`
	Name            string      `json:"name"`
	Aliases         []string    `json:"aliases,omitempty"`
	Title           TextStyle   `json:"title"`
	Detail          TextStyle   `json:"detail"`
	Signature       TextStyle   `json:"signature"`
	DetailGap       float64     `json:"detail_gap"`
	TextBottom      float64     `json:"text_bottom"`
	VeilColor       string      `json:"veil_color"`
	VeilStrength    float64     `json:"veil_strength"`
	VeilCenter      float64     `json:"veil_center"`
	VeilSpread      float64     `json:"veil_spread"`
	GradeBlack      string      `json:"grade_black,omitempty"`
	GradeWhite      string      `json:"grade_white,omitempty"`
	Frame           bool        `json:"frame,omitempty"`
	Grain           bool        `json:"grain,omitempty"`
	SealWidth       float64     `json:"seal_width,omitempty"`
	SealRight       float64     `json:"seal_right,omitempty"`
	SealBottom      float64     `json:"seal_bottom,omitempty"`
	FrameWidth      float64     `json:"frame_width,omitempty"`
	FrameInset      float64     `json:"frame_inset,omitempty"`
	FrameColor      string      `json:"frame_color,omitempty"`
	FrameOpacity    float64     `json:"frame_opacity,omitempty"`
	GrainStrength   float64     `json:"grain_strength,omitempty"`
	SealOpacity     float64     `json:"seal_opacity,omitempty"`
	FixedTypography *Typography `json:"fixed_typography,omitempty"`
	DefaultDetail   string      `json:"default_detail,omitempty"`

	EditableTitleLines bool `json:"editable_title_lines,omitempty"`
}

type PackTemplate struct {
	Schema        string `json:"schema"`
	Renderer      string `json:"renderer"`
	EngineVersion string `json:"engine_version"`
	Brand         Brand  `json:"brand"`
	Fonts         struct {
		Serif     string            `json:"serif"`
		Sans      string            `json:"sans"`
		Overrides map[string]string `json:"overrides,omitempty"`
	} `json:"fonts"`
	Styles []Style `json:"styles"`
}

type templateSpec struct {
	ID                string   `json:"id"`
	Name              string   `json:"name"`
	Version           string   `json:"version"`
	BaseWidth         int      `json:"base_width"`
	BaseHeight        int      `json:"base_height"`
	SignatureCN       string   `json:"signature_cn"`
	SignatureEN       string   `json:"signature_en"`
	PackID            string   `json:"pack_id,omitempty"`
	PackVersion       string   `json:"pack_version,omitempty"`
	PackContentSHA256 string   `json:"pack_content_sha256,omitempty"`
	StyleID           string   `json:"style_id,omitempty"`
	BrandID           string   `json:"brand_id,omitempty"`
	TemplateSHA256    string   `json:"template_sha256,omitempty"`
	EngineVersion     string   `json:"engine_version"`
	AspectRatio       string   `json:"aspect_ratio,omitempty"`
	Source            string   `json:"source"`
	Aliases           []string `json:"aliases,omitempty"`
	FixedLayout       bool     `json:"fixed_layout,omitempty"`

	EditableTitleLines bool `json:"editable_title_lines,omitempty"`

	Editor *editorDefaults `json:"editor,omitempty"`

	pack     *PackTemplate
	original *originalCoverTemplate
	style    Style
	assets   Assets
}

type Catalog struct {
	Templates []templateSpec `json:"templates"`
	Warnings  []string       `json:"warnings"`
}

var packIDPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,63}$`)
var versionPattern = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+$`)
var colorPattern = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

// Catalog providers keep offline domain fixtures separate from production.
var catalogProvider = discoverHostCatalog

func Discover(workspaceRoot string) Catalog {
	catalog := catalogProvider(RenderInput{WorkspaceRoot: workspaceRoot})
	for i := range catalog.Templates {
		template := &catalog.Templates[i]
		template.Editor = template.editorDefaults()
	}
	return catalog
}

func versionGreater(a, b string) bool {
	aa, bb := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < 3; i++ {
		x, _ := strconv.Atoi(aa[i])
		y, _ := strconv.Atoi(bb[i])
		if x != y {
			return x > y
		}
	}
	return false
}

func readPackFile(root, relative string, limit int64) ([]byte, error) {
	if relative == "" || filepath.IsAbs(relative) || strings.Contains(relative, ":") {
		return nil, fmt.Errorf("资源路径无效")
	}
	path := filepath.Join(root, filepath.FromSlash(relative))
	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return nil, err
	}
	realPath, err := filepath.EvalSymlinks(path)
	if err != nil {
		return nil, err
	}
	if !within(realRoot, realPath) {
		return nil, fmt.Errorf("素材包资源路径越界")
	}
	info, err := os.Stat(realPath)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > limit {
		return nil, fmt.Errorf("资源类型或大小无效：%s", relative)
	}
	return os.ReadFile(realPath)
}

func loadCoverPack(dir, resource string, manifest []byte, id, version, source string) ([]templateSpec, error) {
	data, err := readPackFile(dir, resource, 1<<20)
	if err != nil {
		return nil, err
	}
	var p PackTemplate
	if err = json.Unmarshal(data, &p); err != nil {
		return nil, err
	}
	if p.Schema != "himind.cover-template.v1" || p.Renderer != "fullbleed-v1" || p.EngineVersion != EngineVersion {
		return nil, fmt.Errorf("封面引擎版本不兼容")
	}
	if !packIDPattern.MatchString(p.Brand.ID) || len([]rune(p.Brand.CN)) > 24 || len([]rune(p.Brand.EN)) > 80 || len(p.Styles) == 0 || len(p.Styles) > 32 {
		return nil, fmt.Errorf("品牌或样式清单无效")
	}
	serif, err := readPackFile(dir, p.Fonts.Serif, 50<<20)
	if err != nil {
		return nil, err
	}
	sans, err := readPackFile(dir, p.Fonts.Sans, 50<<20)
	if err != nil {
		return nil, err
	}
	var seal []byte
	if p.Brand.Seal != "" {
		seal, err = readPackFile(dir, p.Brand.Seal, 5<<20)
		if err != nil {
			return nil, err
		}
	}
	fonts := make(map[string][]byte, len(p.Fonts.Overrides))
	fontIDs := make([]string, 0, len(p.Fonts.Overrides))
	if len(p.Fonts.Overrides) > 8 {
		return nil, fmt.Errorf("素材包可选字体过多")
	}
	for id, path := range p.Fonts.Overrides {
		if !packIDPattern.MatchString(id) {
			return nil, fmt.Errorf("素材包字体 ID 无效：%s", id)
		}
		data, err := readPackFile(dir, path, 50<<20)
		if err != nil {
			return nil, err
		}
		fonts[id] = data
		fontIDs = append(fontIDs, id)
	}
	sort.Strings(fontIDs)
	digest := sha256.New()
	for _, b := range [][]byte{manifest, data, serif, sans, seal} {
		sum := sha256.Sum256(b)
		digest.Write(sum[:])
	}
	for _, id := range fontIDs {
		sum := sha256.Sum256(fonts[id])
		digest.Write(sum[:])
	}
	sha := hex.EncodeToString(digest.Sum(nil))
	items := []templateSpec{}
	seen := map[string]bool{}
	for _, s := range p.Styles {
		if !packIDPattern.MatchString(s.ID) || seen[s.ID] || s.Name == "" {
			return nil, fmt.Errorf("样式 ID 重复或无效")
		}
		seen[s.ID] = true
		if err := s.FixedTypography.validate(fonts, p.Brand.CN != "" || p.Brand.EN != ""); err != nil {
			return nil, fmt.Errorf("样式 %s：%w", s.ID, err)
		}
		if s.EditableTitleLines && (s.FixedTypography == nil || s.Title.MaxLines != 2) {
			return nil, fmt.Errorf("样式 %s：逐行调整需要固定品牌排版和两行标题", s.ID)
		}
		if len([]rune(s.DefaultDetail)) > 40 {
			return nil, fmt.Errorf("默认副标题超出 40 字：%s", s.ID)
		}
		for _, t := range []TextStyle{s.Title, s.Detail, s.Signature} {
			if t.X < 0.04 || t.X > 0.5 || t.Y < 0.03 || t.Y > 0.85 || t.Width < 0.2 || t.Width > 0.92 || t.Size < 0.01 || t.Size > 0.16 || t.MinSize < 0.01 || t.MinSize > t.Size || t.LineHeight < 1 || t.LineHeight > 2 || t.MaxLines < 1 || t.MaxLines > 2 || (t.Align != "left" && t.Align != "center") || !colorPattern.MatchString(t.Color) || (t.Accent != "" && !colorPattern.MatchString(t.Accent)) {
				return nil, fmt.Errorf("文字版式参数无效：%s", s.ID)
			}
		}
		if s.DetailGap < 0 || s.DetailGap > 0.1 || s.TextBottom < 0.3 || s.TextBottom > 0.9 || s.Title.Y >= s.TextBottom || !colorPattern.MatchString(s.VeilColor) || s.VeilStrength < 0 || s.VeilStrength > 1 || s.VeilCenter < 0 || s.VeilCenter > 1 || s.VeilSpread < 0.01 || s.VeilSpread > 0.5 {
			return nil, fmt.Errorf("遮罩或安全区无效：%s", s.ID)
		}
		if (s.GradeBlack != "" || s.GradeWhite != "") && (!colorPattern.MatchString(s.GradeBlack) || !colorPattern.MatchString(s.GradeWhite)) {
			return nil, fmt.Errorf("调色参数无效")
		}
		if s.SealWidth < 0 || s.SealWidth > 0.2 || s.SealRight < 0 || s.SealRight > 0.5 || s.SealBottom < 0 || s.SealBottom > 0.5 {
			return nil, fmt.Errorf("印章参数无效")
		}
		items = append(items, templateSpec{ID: p.Renderer, Aliases: s.Aliases, Name: s.Name, Version: version, BaseWidth: 1080, BaseHeight: 1440, SignatureCN: p.Brand.CN, SignatureEN: p.Brand.EN, PackID: id, PackVersion: version, StyleID: s.ID, BrandID: p.Brand.ID, TemplateSHA256: sha, EngineVersion: EngineVersion, AspectRatio: "3:4", Source: source, FixedLayout: s.FixedTypography != nil, EditableTitleLines: s.EditableTitleLines, pack: &p, style: s, assets: Assets{SerifFont: serif, SansFont: sans, SealPNG: seal, TitleFonts: fonts}})
	}
	return items, nil
}

func resolveTemplate(in RenderInput) (templateSpec, error) {
	id := strings.TrimSpace(in.TemplateID)
	if id == "" {
		id = NeutralTemplateID
	}
	if id == "fullbleed-v1" && (in.PackID == "" || in.PackVersion == "" || in.StyleID == "") {
		return templateSpec{}, fmt.Errorf("请选择品牌素材包、版本和样式")
	}
	for _, t := range catalogProvider(in).Templates {
		matches := t.ID == id
		for _, alias := range t.style.Aliases {
			if alias == id {
				matches = true
			}
		}
		if !matches || (in.PackID != "" && t.PackID != in.PackID) || (in.PackVersion != "" && t.PackVersion != in.PackVersion) || (in.StyleID != "" && t.StyleID != in.StyleID) || (in.BrandID != "" && t.BrandID != in.BrandID) {
			continue
		}
		if t.original != nil && (in.PackID == "" || in.PackVersion == "" || in.StyleID == "" || in.PackContentSHA256 == "" || in.TemplateSHA256 == "") {
			return templateSpec{}, fmt.Errorf("原版封面需要完整的素材包和模板摘要")
		}
		if in.TemplateSHA256 != "" && t.TemplateSHA256 != in.TemplateSHA256 {
			return templateSpec{}, fmt.Errorf("素材包内容已变化，请刷新模板后重新生成")
		}
		if in.PackContentSHA256 != "" && t.PackContentSHA256 != in.PackContentSHA256 {
			return templateSpec{}, fmt.Errorf("素材包完整内容摘要不匹配")
		}
		return t, nil
	}
	return templateSpec{}, fmt.Errorf("封面模板不可用，请安装对应品牌素材包或重新选择")
}
