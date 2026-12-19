package cover

import (
	"fmt"
	"math"
	"slices"
)

// StyleOverrides holds project-level overrides to a template's artwork.
// An empty object requests the editor layout with the template defaults.
type StyleOverrides struct {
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

func (o *StyleOverrides) validate() error {
	if o == nil {
		return nil
	}
	for _, color := range []string{o.VeilColor, o.GradeBlack, o.GradeWhite, o.AccentColor, o.FrameColor} {
		if color != "" && !colorPattern.MatchString(color) {
			return fmt.Errorf("装饰颜色须为 #RRGGBB")
		}
	}
	for _, value := range []*int{o.VeilStrength, o.VeilCenter, o.VeilSpread, o.SealWidth, o.SealRight, o.SealBottom, o.SealOpacity, o.FrameOpacity, o.GrainStrength} {
		if value != nil && (*value < 0 || *value > 100) {
			return fmt.Errorf("装饰参数须在 0%%–100%% 之间")
		}
	}
	if (o.SealWidth != nil && (*o.SealWidth < 1 || *o.SealWidth > 40)) ||
		(o.VeilSpread != nil && *o.VeilSpread < 1) ||
		(o.FrameWidth != nil && (*o.FrameWidth < 1 || *o.FrameWidth > 30)) ||
		(o.FrameInset != nil && (*o.FrameInset < 0 || *o.FrameInset > 20)) ||
		(o.DetailGap != nil && (*o.DetailGap < 0 || *o.DetailGap > 40)) ||
		(o.TextBottom != nil && (*o.TextBottom < 45 || *o.TextBottom > 96)) {
		return fmt.Errorf("画面装饰或文字间距超出可调范围")
	}
	if o.BrandText != nil && len([]rune(*o.BrandText)) > 110 {
		return fmt.Errorf("品牌字最多 110 字")
	}
	return nil
}

func coverPercent(value *int, fallback float64) float64 {
	if value == nil {
		return fallback
	}
	return float64(*value) / 100
}

func (o *StyleOverrides) apply(style Style) Style {
	if o == nil {
		return style
	}
	style.VeilColor = firstNonEmpty(o.VeilColor, style.VeilColor, "#000000")
	style.VeilStrength = coverPercent(o.VeilStrength, style.VeilStrength)
	style.VeilCenter = coverPercent(o.VeilCenter, style.VeilCenter)
	style.VeilSpread = coverPercent(o.VeilSpread, style.VeilSpread)
	if coverValue(o.Grade, style.GradeBlack != "") {
		style.GradeBlack = firstNonEmpty(o.GradeBlack, style.GradeBlack, "#050a0b")
		style.GradeWhite = firstNonEmpty(o.GradeWhite, style.GradeWhite, "#ffffff")
	} else {
		style.GradeBlack = ""
	}
	style.Frame = coverValue(o.Frame, style.Frame)
	if style.FrameWidth == 0 {
		style.FrameWidth = 2.0 / 1080
	}
	if style.FrameInset == 0 {
		style.FrameInset = .016
	}
	if style.FrameOpacity == 0 {
		style.FrameOpacity = .30
	}
	if style.GrainStrength == 0 {
		style.GrainStrength = .37
	}
	if style.SealOpacity == 0 {
		style.SealOpacity = .95
	}
	style.FrameWidth = coverPercent(o.FrameWidth, style.FrameWidth)
	style.FrameInset = coverPercent(o.FrameInset, style.FrameInset)
	style.FrameColor = firstNonEmpty(o.FrameColor, style.FrameColor, "#f5f0e9")
	style.FrameOpacity = coverPercent(o.FrameOpacity, style.FrameOpacity)
	style.Grain = coverValue(o.Grain, style.Grain)
	style.GrainStrength = coverPercent(o.GrainStrength, style.GrainStrength)
	style.DetailGap = coverPercent(o.DetailGap, style.DetailGap)
	style.TextBottom = coverPercent(o.TextBottom, style.TextBottom)
	if coverValue(o.Seal, style.SealWidth > 0) {
		style.SealWidth = coverPercent(o.SealWidth, max(.01, style.SealWidth))
		style.SealRight = coverPercent(o.SealRight, style.SealRight)
		style.SealBottom = coverPercent(o.SealBottom, style.SealBottom)
		style.SealOpacity = coverPercent(o.SealOpacity, style.SealOpacity)
	} else {
		style.SealWidth = 0
	}
	return style
}

type editorDefaults struct {
	Typography Typography     `json:"typography"`
	Style      StyleOverrides `json:"style"`
	Fonts      []string       `json:"fonts"`
	HasSeal    bool           `json:"has_seal"`
	Detail     string         `json:"detail"`
}

func (t templateSpec) brandText() string {
	if t.SignatureCN == "" {
		return t.SignatureEN
	}
	if t.SignatureEN == "" {
		return t.SignatureCN
	}
	return t.SignatureCN + " · " + t.SignatureEN
}

func (t templateSpec) editorDefaults() *editorDefaults {
	s := t.style
	if t.ID == NeutralTemplateID {
		s = neutralTypographyStyle()
	}
	fixed := s.FixedTypography
	if fixed == nil {
		fixed = &Typography{}
	}
	percent := func(n float64) *int {
		v := int(math.Round(n * 100))
		return &v
	}
	text := func(style TextStyle, override *TextOverride) *TextOverride {
		value := TextOverride{}
		if override != nil {
			value = *override
		}
		value.Color = firstNonEmpty(value.Color, style.Color)
		value.Accent = firstNonEmpty(value.Accent, style.Accent, value.Color)
		value.Align = firstNonEmpty(value.Align, style.Align)
		if override != nil && value.X != nil && override.Align == "" {
			value.Align = "center"
		}
		if value.X == nil {
			value.X = percent(style.X)
		}
		if value.Y == nil && style.Y != 0 {
			value.Y = percent(style.Y)
		}
		if value.Width == 0 {
			value.Width = *percent(style.Width)
		}
		if value.LineHeight == 0 {
			value.LineHeight = *percent(style.LineHeight)
		}
		if value.FontSize == 0 {
			value.FontSize = int(math.Round(style.Size * 1080))
		}
		return &value
	}
	fonts := []string{"noto-serif", "zcool-xiaowei", "ma-shan-zheng", "long-cang"}
	if t.pack != nil || t.original != nil {
		fonts = append(fonts, "noto-sans")
	}
	builtins := len(fonts)
	for id := range t.assets.TitleFonts {
		if !slices.Contains(fonts, id) {
			fonts = append(fonts, id)
		}
	}
	slices.Sort(fonts[builtins:])
	brand := t.brandText()
	grade, seal, accent := s.GradeBlack != "", s.SealWidth > 0, brand != "" && !fixed.plainBackground()
	defaults := &editorDefaults{
		Typography: Typography{Title: text(s.Title, fixed.Title), Detail: text(s.Detail, fixed.Detail), PlainBackground: fixed.PlainBackground},
		Style: StyleOverrides{
			BrandText: &brand, VeilColor: s.VeilColor, VeilStrength: percent(s.VeilStrength), VeilCenter: percent(s.VeilCenter), VeilSpread: percent(s.VeilSpread),
			Grade: &grade, GradeBlack: s.GradeBlack, GradeWhite: s.GradeWhite, Frame: &s.Frame, Grain: &s.Grain, Accent: &accent,
			AccentColor: firstNonEmpty(s.Title.Accent, s.Title.Color), Seal: &seal,
			SealWidth: percent(s.SealWidth), SealRight: percent(s.SealRight), SealBottom: percent(s.SealBottom),
			SealOpacity: percent(coverNonZero(s.SealOpacity, .95)), DetailGap: percent(s.DetailGap), TextBottom: percent(s.TextBottom),
			GrainStrength: percent(coverNonZero(s.GrainStrength, .37)),
			FrameWidth:    intValue(coverNonZero(s.FrameWidth*1080, 2)),
			FrameInset:    percent(coverNonZero(s.FrameInset, .016)),
			FrameColor:    firstNonEmpty(s.FrameColor, "#f5f0e9"),
			FrameOpacity:  percent(coverNonZero(s.FrameOpacity, .30)),
		},
		Fonts: fonts, HasSeal: len(t.assets.SealPNG) > 0 || t.original != nil, Detail: s.DefaultDetail,
	}
	if brand != "" {
		defaults.Typography.Brand = text(s.Signature, fixed.Brand)
	}
	return defaults
}

func coverNonZero(value, fallback float64) float64 {
	if value != 0 {
		return value
	}
	return fallback
}

func intValue(value float64) *int {
	rounded := int(math.Round(value))
	return &rounded
}
