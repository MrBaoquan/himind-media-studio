package cover

import (
	"image"
	"image/color"
	"image/draw"
	"math"

	"golang.org/x/image/font"
	"golang.org/x/image/math/fixed"
)

type TextAppearance struct {
	Bold         bool   `json:"bold,omitempty"`
	Italic       bool   `json:"italic,omitempty"`
	Underline    bool   `json:"underline,omitempty"`
	Outline      bool   `json:"outline,omitempty"`
	Shadow       bool   `json:"shadow,omitempty"`
	OutlineWidth int    `json:"outline_width,omitempty"`
	OutlineColor string `json:"outline_color,omitempty"`
}

type textEffects struct {
	TextAppearance
	bold, outline, underline, underlineGap, shadow int
}

func (a TextAppearance) active() bool {
	return a.Bold || a.Italic || a.Underline || a.Outline || a.Shadow
}

func (a TextAppearance) effects(size, canvasWidth float64) textEffects {
	e := textEffects{TextAppearance: a}
	if a.Bold {
		e.bold = max(1, int(math.Round(size*.023)))
	}
	if a.Outline {
		e.outline = max(1, int(math.Round(size*.025)))
		if a.OutlineWidth > 0 {
			e.outline = max(1, int(math.Round(float64(a.OutlineWidth)*canvasWidth/1080)))
		}
	}
	if a.Underline {
		e.underline = max(1, int(math.Round(size*.045)))
		e.underlineGap = max(1, int(math.Round(size*.07)))
	}
	if a.Shadow {
		e.shadow = max(1, int(math.Round(size*.045)))
	}
	return e
}

const italicShear = .20

func (e textEffects) body(bounds fixed.Rectangle26_6) image.Rectangle {
	return image.Rect(bounds.Min.X.Floor(), bounds.Min.Y.Floor(), bounds.Max.X.Ceil()+e.bold, bounds.Max.Y.Ceil()+e.bold)
}

func (e textEffects) bounds(glyph fixed.Rectangle26_6) fixed.Rectangle26_6 {
	if !e.active() {
		return glyph
	}
	box := e.body(glyph)
	if e.Italic {
		box.Max.X += int(math.Ceil(float64(box.Dy()) * italicShear))
	}
	if e.Underline {
		box.Max.Y = max(0, box.Max.Y) + e.underlineGap + e.underline
	}
	box = box.Inset(-e.outline)
	box.Max = box.Max.Add(image.Pt(e.shadow, e.shadow))
	return fixed.R(box.Min.X, box.Min.Y, box.Max.X, box.Max.Y)
}

func (e textEffects) draw(dst *image.RGBA, face font.Face, x, baseline float64, text string, fill color.NRGBA, glyph fixed.Rectangle26_6) {
	if !e.active() {
		drawText(dst, face, x, baseline, text, fill, 0)
		return
	}
	body := e.body(glyph)
	mask := image.NewAlpha(body)
	d := font.Drawer{Dst: mask, Src: image.Opaque, Face: face}
	for _, offset := range []image.Point{{}, {X: e.bold}, {Y: e.bold}, {X: e.bold, Y: e.bold}} {
		d.Dot = fixed.P(offset.X, offset.Y)
		d.DrawString(text)
		if e.bold == 0 {
			break
		}
	}
	box := e.bounds(glyph)
	shape := image.NewAlpha(image.Rect(box.Min.X.Floor(), box.Min.Y.Floor(), box.Max.X.Ceil(), box.Max.Y.Ceil()))
	if e.Italic {
		for y := body.Min.Y; y < body.Max.Y; y++ {
			shift := int(math.Round(float64(body.Max.Y-1-y) * italicShear))
			row := image.Rect(body.Min.X, y, body.Max.X, y+1)
			draw.Draw(shape, row.Add(image.Pt(shift, 0)), mask, row.Min, draw.Src)
		}
	} else {
		draw.Draw(shape, body, mask, body.Min, draw.Src)
	}
	if e.Underline {
		y := max(0, body.Max.Y) + e.underlineGap
		draw.Draw(shape, image.Rect(body.Min.X, y, body.Max.X, y+e.underline), image.Opaque, image.Point{}, draw.Src)
	}
	origin := image.Pt(int(math.Round(x)), int(math.Round(baseline)))
	paint := func(mask *image.Alpha, offset image.Point, ink color.NRGBA) {
		draw.DrawMask(dst, mask.Bounds().Add(origin).Add(offset), image.NewUniform(ink), image.Point{}, mask, mask.Bounds().Min, draw.Over)
	}
	if e.Shadow {
		paint(shape, image.Pt(e.shadow, e.shadow), color.NRGBA{0, 0, 0, 155})
	}
	if e.Outline {
		edge := color.NRGBA{20, 20, 20, 255}
		if .2126*float64(fill.R)+.7152*float64(fill.G)+.0722*float64(fill.B) < 125 {
			edge = color.NRGBA{255, 255, 255, 255}
		}
		if e.OutlineColor != "" {
			edge = parseColor(e.OutlineColor)
		}
		paint(dilateOutline(shape, e.outline), image.Point{}, edge)
	}
	paint(shape, image.Point{}, fill)
}

// Each disk row is a horizontal maximum filter, shared by its two vertical offsets.
func dilateOutline(shape *image.Alpha, radius int) *image.Alpha {
	out := image.NewAlpha(shape.Rect)
	width, height := shape.Rect.Dx(), shape.Rect.Dy()
	queue := make([]int, width)
	for dy := 0; dy <= radius; dy++ {
		dx := int(math.Sqrt(float64(radius*radius - dy*dy)))
		for y := 0; y < height; y++ {
			row := shape.Pix[y*shape.Stride:][:width]
			top, bottom := y-dy, y+dy
			head, tail, next := 0, 0, 0
			for x := 0; x < width; x++ {
				for next < min(width, x+dx+1) {
					for tail > head && row[queue[tail-1]] <= row[next] {
						tail--
					}
					queue[tail] = next
					tail++
					next++
				}
				for queue[head] < x-dx {
					head++
				}
				alpha := row[queue[head]]
				if top >= 0 {
					index := top*out.Stride + x
					out.Pix[index] = max(out.Pix[index], alpha)
				}
				if dy != 0 && bottom < height {
					index := bottom*out.Stride + x
					out.Pix[index] = max(out.Pix[index], alpha)
				}
			}
		}
	}
	return out
}
