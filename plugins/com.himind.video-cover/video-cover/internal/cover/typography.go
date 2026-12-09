package cover

import (
	"fmt"
	"math"

	"golang.org/x/image/font/opentype"
)

type TextOverride struct {
	TextAppearance
	Font     string `json:"font,omitempty"`
	FontSize int    `json:"font_size,omitempty"`
	X        *int   `json:"x,omitempty"`
	Y        *int   `json:"y,omitempty"`
	Color    string `json:"color,omitempty"`
}

type Typography struct {
	Title           *TextOverride `json:"title,omitempty"`
	Detail          *TextOverride `json:"detail,omitempty"`
	Brand           *TextOverride `json:"brand,omitempty"`
	PlainBackground bool          `json:"plain_background,omitempty"`
}

func (t *Typography) custom() bool {
	return t != nil && (t.Title != nil || t.Detail != nil || t.Brand != nil || t.PlainBackground)
}

func (t *Typography) customNeutralLayout() bool {
	if t == nil {
		return false
	}
	if t.PlainBackground {
		return true
	}
	for _, layer := range []*TextOverride{t.Title, t.Detail} {
		if layer != nil && (layer.Font != "" || layer.FontSize != 0 || layer.X != nil || layer.Y != nil || layer.TextAppearance.active()) {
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
		if item.OutlineWidth < 0 || item.OutlineWidth > 24 {
			return fmt.Errorf("描边粗细须在 1–24 px 之间")
		}
		if item.FontSize != 0 && (item.FontSize < 16 || item.FontSize > 240) {
			return fmt.Errorf("字号须在 16–240 px 之间")
		}
		if (item.X != nil && (*item.X < 10 || *item.X > 90)) || (item.Y != nil && (*item.Y < 3 || *item.Y > 90)) {
			return fmt.Errorf("文字位置超出可调范围")
		}
	}
	return nil
}

func (o *TextOverride) apply(style TextStyle, face *opentype.Font, fonts map[string][]byte) (TextStyle, *opentype.Font, error) {
	if o == nil {
		return style, face, nil
	}
	if o.X != nil {
		style.X = float64(*o.X) / 100
		style.Align = "center"
		style.Width = math.Min(style.X-.04, .96-style.X) * 2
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
	style.appearance = o.TextAppearance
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
	}
}
