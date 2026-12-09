package cover

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"strconv"
	"strings"
	"unicode"

	xdraw "golang.org/x/image/draw"
	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
)

type TextBox struct {
	Role   string  `json:"role"`
	Text   string  `json:"text"`
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
	Color  string  `json:"color,omitempty"`
}

func parseColor(s string) color.NRGBA {
	v, _ := strconv.ParseUint(strings.TrimPrefix(s, "#"), 16, 32)
	return color.NRGBA{uint8(v >> 16), uint8(v >> 8), uint8(v), 255}
}

func paintStyle(canvas *image.RGBA, s Style) {
	w, h := canvas.Bounds().Dx(), canvas.Bounds().Dy()
	veil := parseColor(s.VeilColor)
	black, white := parseColor(s.GradeBlack), parseColor(s.GradeWhite)
	for y := 0; y < h; y++ {
		a := s.VeilStrength / (1 + math.Exp((float64(y)/float64(h)-s.VeilCenter)/s.VeilSpread))
		for x := 0; x < w; x++ {
			if s.GradeBlack != "" {
				c := canvas.RGBAAt(x, y)
				l := (.2126*float64(c.R) + .7152*float64(c.G) + .0722*float64(c.B)) / 255
				canvas.SetRGBA(x, y, color.RGBA{uint8(float64(black.R)*(1-l) + float64(white.R)*l), uint8(float64(black.G)*(1-l) + float64(white.G)*l), uint8(float64(black.B)*(1-l) + float64(white.B)*l), 255})
			}
			veil.A = uint8(a * 255)
			blendPixel(canvas, x, y, veil)
		}
	}
}

// Balanced two-line wrapping respects explicit breaks and avoids punctuation at
// the beginning of a line. The complete copy is retained; nothing is truncated.
func balancedLines(face font.Face, text string, width float64) []string {
	if strings.Contains(text, "\n") || textWidth(face, text) <= width {
		return wrapText(face, text, width)
	}
	runes := []rune(text)
	best := math.MaxFloat64
	split := -1
	for i := 1; i < len(runes); i++ {
		left, right := strings.TrimSpace(string(runes[:i])), strings.TrimSpace(string(runes[i:]))
		lw, rw := textWidth(face, left), textWidth(face, right)
		if left == "" || right == "" || lw > width || rw > width {
			continue
		}
		cost := math.Abs(lw-rw) / width
		if strings.ContainsRune("，。！？、；：,.!?;:）》】”’", runes[i]) {
			cost += 10
		}
		if strings.ContainsRune("《（【“‘", runes[i-1]) {
			cost += 10
		}
		if strings.ContainsRune("，。！？、；：,.!?;:", runes[i-1]) || unicode.IsSpace(runes[i-1]) {
			cost -= .3
		}
		if unicode.IsLetter(runes[i-1]) && unicode.IsLetter(runes[i]) && runes[i-1] < 128 && runes[i] < 128 {
			cost += 2
		}
		if cost < best {
			best, split = cost, i
		}
	}
	if split > 0 {
		return []string{strings.TrimSpace(string(runes[:split])), strings.TrimSpace(string(runes[split:]))}
	}
	return wrapText(face, text, width)
}

func fitText(f *opentype.Font, text string, s TextStyle, width float64) (font.Face, []string, float64, error) {
	for size := s.Size * width; size >= s.MinSize*width-.01; size -= math.Max(width/1536, .5) {
		face, _, err := newFace(f, size)
		if err != nil {
			return nil, nil, 0, err
		}
		effects := s.appearance.effects(size, width)
		available := s.Width * width
		lineWidth := available
		if effects.Outline && effects.OutlineWidth > 0 {
			lineWidth -= float64(effects.outline * 2)
		}
		lines := balancedLines(face, text, lineWidth)
		fits := len(lines) <= s.MaxLines
		for _, line := range lines {
			extent := textWidth(face, line)
			if effects.active() {
				glyph, _ := font.BoundString(face, line)
				box := effects.bounds(glyph)
				extent = max(extent, float64(box.Max.X-box.Min.X)/64)
			}
			if extent > available+.1 {
				fits = false
			}
		}
		if fits {
			return face, lines, size, nil
		}
		face.Close()
	}
	return nil, nil, 0, fmt.Errorf("文字超出可排版范围，请减小字号、调整位置或换行")
}

func drawLines(canvas *image.RGBA, face font.Face, lines []string, size float64, s TextStyle, top float64, role string, q *Quality) float64 {
	w := float64(canvas.Bounds().Dx())
	effects := s.appearance.effects(size, w)
	cursor := top
	for i, line := range lines {
		glyph, _ := font.BoundString(face, line)
		bounds := effects.bounds(glyph)
		left := float64(bounds.Min.X) / 64
		right := float64(bounds.Max.X) / 64
		x := s.X * w
		if s.Align == "center" {
			x -= (right - left) / 2
		}
		baseline := cursor - float64(bounds.Min.Y)/64
		color := s.Color
		if i > 0 && s.Accent != "" {
			color = s.Accent
		}
		effects.draw(canvas, face, x-left, baseline, line, parseColor(color), glyph)
		box := TextBox{Role: role, Text: line, X: x, Y: cursor, Width: right - left, Height: float64(bounds.Max.Y-bounds.Min.Y) / 64, Color: color}
		q.TextBoxes = append(q.TextBoxes, box)
		cursor = top + float64(i+1)*size*s.LineHeight
	}
	if len(lines) == 0 {
		return top
	}
	last := q.TextBoxes[len(q.TextBoxes)-1]
	return last.Y + last.Height
}

func renderStyle(src image.Image, t templateSpec, serif, sans *opentype.Font, fonts map[string][]byte, width, height int, in RenderInput) (*image.RGBA, Quality, []string, []PreviewLayer, error) {
	s := t.style
	neutral := t.ID == NeutralTemplateID
	if neutral {
		s = neutralTypographyStyle()
		serif = sans
	}
	title, detail := in.Title, in.Detail
	typography := in.Typography
	if typography == nil {
		typography = &Typography{}
	}
	templateAccent := firstNonEmpty(s.Title.Accent, s.Title.Color)
	var err error
	s.Title, serif, err = typography.Title.apply(s.Title, serif, fonts)
	if err != nil {
		return nil, Quality{}, nil, nil, err
	}
	detailStyle, detailFont, err := typography.Detail.apply(s.Detail, sans, fonts)
	if err != nil {
		return nil, Quality{}, nil, nil, err
	}
	w, h := float64(width), float64(height)
	canvas := image.NewRGBA(image.Rect(0, 0, width, height))
	xdraw.CatmullRom.Scale(canvas, canvas.Bounds(), src, cropRect(src.Bounds(), width, height, in.FocusX, in.FocusY), xdraw.Src, nil)
	if !typography.PlainBackground {
		if neutral {
			paintNeutralGradient(canvas)
		} else {
			paintStyle(canvas, s)
		}
	}
	in.Adjustments.apply(canvas)
	q := measureTitleZone(canvas, width, height)
	q.TextBoxes = []TextBox{}
	if s.Frame && !typography.PlainBackground {
		drawFrame(canvas, w/BaseWidth)
	}
	paint := newCoverLayers(canvas, in.PreviewOnly)
	titleFace, lines, titleSize, err := fitText(serif, title, s.Title, w)
	if err != nil {
		return nil, q, nil, nil, fmt.Errorf("主标题：%w", err)
	}
	defer titleFace.Close()
	detailFace, details, detailSize, err := fitText(detailFont, detail, detailStyle, w)
	if err != nil {
		return nil, q, nil, nil, fmt.Errorf("副标题：%w", err)
	}
	defer detailFace.Close()
	q.TitleLines, q.DetailLines = len(lines), len(details)
	q.TitleFontSize, q.DetailFontSize = titleSize, detailSize
	titleEnd := drawLines(paint.text("title"), titleFace, lines, titleSize, s.Title, s.Title.Y*h, "title", &q)
	detailTop := titleEnd + s.DetailGap*h
	detailPositioned := typography.Detail != nil && typography.Detail.Y != nil
	if detailPositioned {
		detailTop = detailStyle.Y * h
	}
	detailEnd := drawLines(paint.text("detail"), detailFace, details, detailSize, detailStyle, detailTop, "detail", &q)
	textBottom := s.TextBottom
	if typography.Title != nil && typography.Title.Y != nil {
		textBottom = .92
	}
	if titleEnd > textBottom*h || (!detailPositioned && len(details) > 0 && detailEnd > textBottom*h) {
		return nil, q, nil, nil, fmt.Errorf("主副标题超过文字安全区，请上移主标题或减小字号")
	}
	if t.pack != nil && (t.pack.Brand.CN != "" || t.pack.Brand.EN != "") {
		signatureStyle, signatureFont, err := typography.Brand.apply(s.Signature, sans, fonts)
		if err != nil {
			return nil, q, nil, nil, err
		}
		sigFace, _, err := newFace(signatureFont, signatureStyle.Size*w)
		if err != nil {
			return nil, q, nil, nil, err
		}
		defer sigFace.Close()
		signature := t.pack.Brand.CN
		if signature == "" {
			signature = t.pack.Brand.EN
		} else if t.pack.Brand.EN != "" {
			signature += " · " + t.pack.Brand.EN
		}
		extent := textWidth(sigFace, signature)
		if signatureStyle.appearance.active() {
			glyph, _ := font.BoundString(sigFace, signature)
			box := signatureStyle.appearance.effects(signatureStyle.Size*w, w).bounds(glyph)
			extent = max(extent, float64(box.Max.X-box.Min.X)/64)
		}
		if extent > signatureStyle.Width*w {
			return nil, q, nil, nil, fmt.Errorf("品牌字超出画面，请减小字号或调整位置")
		}
		drawLines(paint.text("brand"), sigFace, []string{signature}, signatureStyle.Size*w, signatureStyle, signatureStyle.Y*h, "brand", &q)
		if !typography.PlainBackground {
			accent := parseColor(templateAccent)
			x := s.Title.X * w
			if s.Title.Align == "center" {
				x -= .018 * w
			}
			fillRect(paint.text("title"), x, s.Title.Y*h-.045*h, .036*w, math.Max(1, w*.0013), accent)
		}
	}
	if s.SealWidth > 0 && len(t.assets.SealPNG) > 0 && !typography.PlainBackground {
		seal, err := png.Decode(bytes.NewReader(t.assets.SealPNG))
		if err != nil {
			return nil, q, nil, nil, fmt.Errorf("印章资源损坏：%w", err)
		}
		size := int(w * s.SealWidth)
		x := width - int(w*s.SealRight) - size
		y := height - int(h*s.SealBottom) - size
		xdraw.CatmullRom.Scale(canvas, image.Rect(x, y, x+size, y+size), seal, seal.Bounds(), xdraw.Over, nil)
	}
	for _, b := range q.TextBoxes {
		if b.X < w*.04 || b.X+b.Width > w*.96 || b.Y < h*.03 || b.Y+b.Height > h*.92 {
			return nil, q, nil, nil, fmt.Errorf("文字超出画面，请减小字号或调整位置")
		}
	}
	if typography.custom() {
		for i, first := range q.TextBoxes {
			for _, second := range q.TextBoxes[i+1:] {
				if first.Role != second.Role && first.X < second.X+second.Width && second.X < first.X+first.Width &&
					first.Y < second.Y+second.Height && second.Y < first.Y+first.Height {
					return nil, q, nil, nil, fmt.Errorf("封面文字重叠，请调整位置")
				}
			}
		}
	}
	if s.Grain && !typography.PlainBackground {
		paintGrain(canvas)
	}
	warnings := []string{}
	if len([]rune(title)) > 24 || len([]rune(detail)) > 30 {
		warnings = append(warnings, "长文案已自适应排版，请检查手机缩略图可读性")
	}
	layers, err := paint.finish()
	return canvas, q, warnings, layers, err
}
