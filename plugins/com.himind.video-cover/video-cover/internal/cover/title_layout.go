package cover

import (
	"fmt"
	"strings"
)

type TitleLinePlacement struct {
	Align string `json:"align,omitempty"`
	X     *int   `json:"x,omitempty"`
	Y     *int   `json:"y,omitempty"`
}

type TitleLayout struct {
	Lines []TitleLinePlacement `json:"lines"`
}

func (layout *TitleLayout) validate(title string, editable bool) error {
	if layout == nil {
		return nil
	}
	if !editable {
		return fmt.Errorf("当前封面模板不支持逐行调整标题")
	}
	parts := strings.Split(title, "\n")
	if len(layout.Lines) == 0 || len(layout.Lines) > 2 || len(parts) != len(layout.Lines) {
		return fmt.Errorf("请为主标题保留一至两行，并逐行填写文字")
	}
	for index, line := range layout.Lines {
		if strings.TrimSpace(parts[index]) == "" {
			return fmt.Errorf("请填写主标题第 %d 行", index+1)
		}
		switch line.Align {
		case "", "left", "center", "right":
		default:
			return fmt.Errorf("主标题第 %d 行的对齐方式无效", index+1)
		}
		if (line.X != nil && (*line.X < 4 || *line.X > 96)) || (line.Y != nil && (*line.Y < 3 || *line.Y > 92)) {
			return fmt.Errorf("主标题第 %d 行的位置超出安全区", index+1)
		}
	}
	return nil
}

func (line TitleLinePlacement) apply(style TextStyle, y float64) TextStyle {
	style.Y = y
	if line.Align != "" {
		left := style.X
		if style.Align == "center" {
			left -= style.Width / 2
		} else if style.Align == "right" {
			left -= style.Width
		}
		style.Align = line.Align
		style.X = left
		if line.Align == "center" {
			style.X += style.Width / 2
		} else if line.Align == "right" {
			style.X += style.Width
		}
	}
	if line.X != nil {
		style.X = float64(*line.X) / 100
	}
	if line.Y != nil {
		style.Y = float64(*line.Y) / 100
	}
	return style
}
