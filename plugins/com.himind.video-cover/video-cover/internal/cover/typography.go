package cover

import (
	"fmt"
	"math"

	"golang.org/x/image/font/opentype"
)

type TextOverride struct {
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

type Typography struct {
	Title           *TextOverride `json:"title,omitempty"`
	Detail          *TextOverride `json:"detail,omitempty"`
	Brand           *TextOverride `json:"brand,omitempty"`
	PlainBackground *bool         `json:"plain_background,omitempty"`
}

func (t *Typography) custom() bool {
	return t != nil && (t.Title != nil || t.Detail != nil || t.Brand != nil || t.PlainBackground != nil)
}

func (t *Typography) plainBackground() bool {
	return t != nil && coverValue(t.PlainBackground, false)
}

func coverValue[T any](value *T, fallback T) T {
	if value != nil {
		return *value
	}
	return fallback
}

func (o *TextOverride) applyAppearance(base TextAppearance) TextAppearance {
	if o == nil {
		return base
	}
	base.Bold = coverValue(o.Bold, base.Bold)
	base.Italic = coverValue(o.Italic, base.Italic)
	base.Underline = coverValue(o.Underline, base.Underline)
	base.Outline = coverValue(o.Outline, base.Outline)
	base.Shadow = coverValue(o.Shadow, base.Shadow)
	if o.OutlineWidth != 0 {
		base.OutlineWidth = o.OutlineWidth
	}
	if o.OutlineColor != "" {
		base.OutlineColor = o.OutlineColor
	}
	return base
}

func (t *Typography) customNeutralLayout() bool {
	if t == nil {
		return false
	}
	if t.plainBackground() {
		return true
	}
	for _, layer := range []*TextOverride{t.Title, t.Detail} {
		if layer != nil && (layer.Font != "" || layer.FontSize != 0 || layer.X != nil || layer.Y != nil ||
			layer.Align != "" || layer.Width != 0 || layer.LineHeight != 0 || layer.Accent != "" || layer.applyAppearance(TextAppearance{}).active()) {
			return true
		}
	}
	return false
}

func (t *Typography) validate(fonts map[string][]byte, hasBrand bool) error {
	if t == nil {
		return nil
	}
	if t.Brand != nil && !hasBrand {
		return fmt.Errorf("当前模板没有品牌文字")
	}
	for _, item := range []*TextOverride{t.Title, t.Detail, t.Brand} {
		if item == nil {
			continue
		}
		if item.Font != "" && len(fonts[item.Font]) == 0 {
			return fmt.Errorf("所选封面字体不可用，请重新选择")
		}
		if item.Color != "" && !colorPattern.MatchString(item.Color) {
			return fmt.Errorf("文字颜色须为 #RRGGBB")
		}
		if item.OutlineColor != "" && !colorPattern.MatchString(item.OutlineColor) {
			return fmt.Errorf("描边颜色须为 #RRGGBB")
		}
		if item.Accent != "" && !colorPattern.MatchString(item.Accent) {
			return fmt.Errorf("强调色须为 #RRGGBB")
		}
		if item.OutlineWidth < 0 || item.OutlineWidth > 24 {
			return fmt.Errorf("描边粗细须在 1–24 px 之间")
		}
		if item.FontSize != 0 && (item.FontSize < 16 || item.FontSize > 240) {
			return fmt.Errorf("字号须在 16–240 px 之间")
		}
		if (item.X != nil && (*item.X < 4 || *item.X > 96)) || (item.Y != nil && (*item.Y < 3 || *item.Y > 92)) {
			return fmt.Errorf("文字位置超出可调范围")
		}
		if (item.Width != 0 && (item.Width < 10 || item.Width > 92)) ||
			(item.LineHeight != 0 && (item.LineHeight < 70 || item.LineHeight > 250)) {
			return fmt.Errorf("文字宽度须在 10%%–92%% 之间，行高须在 70%%–250%% 之间")
		}
		switch item.Align {
		case "", "left", "center", "right":
		default:
			return fmt.Errorf("文字对齐方式无效")
		}
	}
	return nil
}

func (o *TextOverride) apply(style TextStyle, face *opentype.Font, fonts map[string][]byte) (TextStyle, *opentype.Font, error) {
	if o == nil {
		return style, face, nil
	}
	if o.Width != 0 {
		style.Width = float64(o.Width) / 100
	}
	if o.Align != "" {
		style = (TitleLinePlacement{Align: o.Align}).apply(style, style.Y)
	}
	if o.X != nil {
		style.X = float64(*o.X) / 100
		if o.Align == "" {
			style.Align = "center"
			if o.Width == 0 {
				style.Width = math.Min(style.X-.04, .96-style.X) * 2
			}
		}
	}
	if o.Y != nil {
		style.Y = float64(*o.Y) / 100
	}
	if o.FontSize != 0 {
		style.Size = float64(o.FontSize) / 1080
		style.MinSize = style.Size
	}
	if o.Color != "" {
		style.Color, style.Accent = o.Color, o.Color
	}
	if o.Accent != "" {
		style.Accent = o.Accent
	}
	if o.LineHeight != 0 {
		style.LineHeight = float64(o.LineHeight) / 100
	}
	style.appearance = o.applyAppearance(style.appearance)
	if o.Font != "" {
		loaded, err := opentype.Parse(fonts[o.Font])
		if err != nil {
			return style, nil, fmt.Errorf("加载封面字体失败：%w", err)
		}
		face = loaded
	}
	return style, face, nil
}

func (o *TextOverride) colorOverride() string {
	if o == nil {
		return ""
	}
	return o.Color
}

func neutralTypographyStyle() Style {
	return Style{
		Title:      TextStyle{X: .08, Y: .72, Width: .84, Size: .058, MinSize: .04, LineHeight: 1.3, MaxLines: 3, Color: "#ffffff", Align: "left"},
		Detail:     TextStyle{X: .08, Width: .84, Size: .032, MinSize: .022, LineHeight: 1.5, MaxLines: 2, Color: "#f0f0f0", Align: "left"},
		DetailGap:  .012,
		TextBottom: .92,
		VeilColor:  "#000000", VeilStrength: .78, VeilCenter: .5, VeilSpread: .5,
	}
}
