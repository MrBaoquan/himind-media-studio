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
	Line   int     `json:"line,omitempty"`
	Align  string  `json:"align,omitempty"`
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

func paintStyle(canvas *image.RGBA, s Style, neutral, original bool) {
	w, h := canvas.Bounds().Dx(), canvas.Bounds().Dy()
	veil := parseColor(s.VeilColor)
	black, white := parseColor(s.GradeBlack), parseColor(s.GradeWhite)
	for y := 0; y < h; y++ {
		relativeY := float64(y) / float64(h)
		a := s.VeilStrength / (1 + math.Exp((relativeY-s.VeilCenter)/max(.01, s.VeilSpread)))
		if neutral {
			a = s.VeilStrength * clamp01((relativeY-s.VeilCenter)/max(.01, s.VeilSpread))
		}
		if original && relativeY > .69 {
			a = max(a, s.VeilStrength*verticalAlpha(relativeY)/.78)
		}
		veil.A = uint8(clamp01(a) * 255)
		for x := 0; x < w; x++ {
			if s.GradeBlack != "" {
				c := canvas.RGBAAt(x, y)
				l := (.2126*float64(c.R) + .7152*float64(c.G) + .0722*float64(c.B)) / 255
				canvas.SetRGBA(x, y, color.RGBA{uint8(float64(black.R)*(1-l) + float64(white.R)*l), uint8(float64(black.G)*(1-l) + float64(white.G)*l), uint8(float64(black.B)*(1-l) + float64(white.B)*l), 255})
			}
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
	return fitTextLines(f, text, s, width, nil)
}

func fitTextLines(f *opentype.Font, text string, s TextStyle, width float64, placements []TitleLinePlacement) (font.Face, []string, float64, error) {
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
		var lines []string
		if len(placements) > 0 {
			lines = strings.Split(text, "\n")
		} else {
			lines = balancedLines(face, text, lineWidth)
		}
		fits := len(lines) <= s.MaxLines
		for index, line := range lines {
			lines[index] = strings.TrimSpace(line)
			line = lines[index]
			extent := textWidth(face, line)
			if effects.active() {
				glyph, _ := font.BoundString(face, line)
				box := effects.bounds(glyph)
				extent = max(extent, float64(box.Max.X-box.Min.X)/64)
			}
			lineAvailable := available
			if len(placements) > 0 {
				placed := placements[index].apply(s, s.Y)
				switch placed.Align {
				case "left":
					lineAvailable = min(lineAvailable, (.96-placed.X)*width)
				case "right":
					lineAvailable = min(lineAvailable, (placed.X-.04)*width)
				default:
					lineAvailable = min(lineAvailable, 2*min(placed.X-.04, .96-placed.X)*width)
				}
			}
			if extent > lineAvailable+.1 {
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
		box := drawLine(canvas, face, line, s, effects, cursor, role, i)
		q.TextBoxes = append(q.TextBoxes, box)
		cursor = top + float64(i+1)*size*s.LineHeight
	}
	if len(lines) == 0 {
		return top
	}
	last := q.TextBoxes[len(q.TextBoxes)-1]
	return last.Y + last.Height
}

func drawLine(canvas *image.RGBA, face font.Face, line string, s TextStyle, effects textEffects, y float64, role string, index int) TextBox {
	glyph, _ := font.BoundString(face, line)
	bounds := effects.bounds(glyph)
	left := float64(bounds.Min.X) / 64
	width := float64(bounds.Max.X-bounds.Min.X) / 64
	x := s.X * float64(canvas.Bounds().Dx())
	switch s.Align {
	case "center":
		x -= width / 2
	case "right":
		x -= width
	}
	color := s.Color
	if index > 0 && s.Accent != "" {
		color = s.Accent
	}
	effects.draw(canvas, face, x-left, y-float64(bounds.Min.Y)/64, line, parseColor(color), glyph)
	return TextBox{Role: role, Align: s.Align, Text: line, X: x, Y: y, Width: width, Height: float64(bounds.Max.Y-bounds.Min.Y) / 64, Color: color}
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
	editable := in.StyleOverrides != nil
	fixed := s.FixedTypography
	if fixed == nil {
		fixed = &Typography{}
	}
	plain := coverValue(typography.PlainBackground, fixed.plainBackground())
	templateAccent := firstNonEmpty(s.Title.Accent, s.Title.Color)
	s = in.StyleOverrides.apply(s)
	if editable {
		s.Title.MaxLines = 2
		if s.TextBottom == 0 {
			s.TextBottom = .92
		}
	}
	w, h := float64(width), float64(height)
	resolveText := func(style TextStyle, face *opentype.Font, defaults, override *TextOverride) (TextStyle, *opentype.Font, error) {
		style, face, err := defaults.apply(style, face, fonts)
		if err != nil {
			return style, nil, err
		}
		style, face, err = override.apply(style, face, fonts)
		if editable {
			scale := min(1, h/w*.75)
			style.Size *= scale
			style.MinSize *= scale
		}
		return style, face, err
	}
	var err error
	s.Title, serif, err = resolveText(s.Title, serif, fixed.Title, typography.Title)
	if err != nil {
		return nil, Quality{}, nil, nil, err
	}
	detailStyle, detailFont, err := resolveText(s.Detail, sans, fixed.Detail, typography.Detail)
	if err != nil {
		return nil, Quality{}, nil, nil, err
	}
	canvas := image.NewRGBA(image.Rect(0, 0, width, height))
	xdraw.CatmullRom.Scale(canvas, canvas.Bounds(), src, cropRect(src.Bounds(), width, height, in.FocusX, in.FocusY), xdraw.Src, nil)
	if !plain {
		if neutral && !editable {
			paintNeutralGradient(canvas)
		} else {
			paintStyle(canvas, s, neutral, t.original != nil)
		}
	}
	in.Adjustments.apply(canvas)
	q := measureTitleZone(canvas, width, height)
	q.TextBoxes = []TextBox{}
	if s.Frame && (editable || !plain) {
		drawStyleFrame(canvas, s, w)
	}
	if editable && s.Grain {
		paintGrainWithStrength(canvas, s.GrainStrength)
	}
	if editable {
		if err := paintCoverSeal(canvas, s, t.assets.SealPNG); err != nil {
			return nil, q, nil, nil, err
		}
	}
	paint := newCoverLayers(canvas, in.PreviewOnly)
	var placements []TitleLinePlacement
	if in.TitleLayout != nil {
		placements = in.TitleLayout.Lines
	} else if t.EditableTitleLines && strings.Contains(title, "\n") {
		placements = make([]TitleLinePlacement, 2)
	}
	titleFace, lines, titleSize, err := fitTextLines(serif, title, s.Title, w, placements)
	if err != nil {
		if t.EditableTitleLines {
			return nil, q, nil, nil, fmt.Errorf("主标题放不下，请缩短文字、调整断行或把文字移回安全区")
		}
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
	titleEnd := s.Title.Y * h
	if t.EditableTitleLines {
		effects := s.Title.appearance.effects(titleSize, w)
		for index, line := range lines {
			y := s.Title.Y + float64(index)*titleSize*s.Title.LineHeight/h
			style := s.Title
			style.Y = y
			if len(placements) > 0 {
				style = placements[index].apply(style, y)
			}
			box := drawLine(paint.titleLine(index+1), titleFace, line, style, effects, style.Y*h, "title", index)
			box.Line, box.Align = index+1, style.Align
			q.TextBoxes = append(q.TextBoxes, box)
			titleEnd = math.Max(titleEnd, box.Y+box.Height)
			if box.Y+box.Height > s.TextBottom*h {
				return nil, q, nil, nil, fmt.Errorf("主标题第 %d 行超出标题区域，请上移", index+1)
			}
		}
	} else {
		titleEnd = drawLines(paint.text("title"), titleFace, lines, titleSize, s.Title, titleEnd, "title", &q)
	}
	detailTop := titleEnd + s.DetailGap*h
	detailPositioned := (typography.Detail != nil && typography.Detail.Y != nil) || (fixed.Detail != nil && fixed.Detail.Y != nil)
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
	signature := t.brandText()
	accentVisible := signature != "" && !plain
	if editable {
		signature = coverValue(in.StyleOverrides.BrandText, signature)
		accentVisible = coverValue(in.StyleOverrides.Accent, accentVisible)
		templateAccent = firstNonEmpty(in.StyleOverrides.AccentColor, templateAccent)
	}
	if signature != "" && t.SignatureCN+t.SignatureEN != "" {
		signatureStyle, signatureFont, err := resolveText(s.Signature, sans, fixed.Brand, typography.Brand)
		if err != nil {
			return nil, q, nil, nil, err
		}
		sigFace, _, err := newFace(signatureFont, signatureStyle.Size*w)
		if err != nil {
			return nil, q, nil, nil, err
		}
		defer sigFace.Close()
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
	}
	if accentVisible {
		x := s.Title.X * w
		if s.Title.Align == "center" {
			x -= .018 * w
		} else if s.Title.Align == "right" {
			x -= .036 * w
		}
		// Keep the decoration above the first line and inside the canvas.
		if editable {
			fillRect(canvas, x, max(0, s.Title.Y*h-.045*h), .036*w, math.Max(1, w*.0013), parseColor(templateAccent))
		} else {
			fillRect(paint.text("title"), x, s.Title.Y*h-.045*h, .036*w, math.Max(1, w*.0013), parseColor(templateAccent))
		}
	}
	if !editable && !plain {
		if err := paintCoverSeal(canvas, s, t.assets.SealPNG); err != nil {
			return nil, q, nil, nil, err
		}
	}
	for _, b := range q.TextBoxes {
		const rounding = 1e-6
		if b.X < w*.04-rounding || b.X+b.Width > w*.96+rounding || b.Y < h*.03-rounding || b.Y+b.Height > h*.92+rounding {
			if b.Line > 0 {
				return nil, q, nil, nil, fmt.Errorf("主标题第 %d 行超出安全区，请调整位置", b.Line)
			}
			return nil, q, nil, nil, fmt.Errorf("文字超出画面，请减小字号或调整位置")
		}
	}
	if typography.custom() || (editable && len(placements) > 0) {
		for i, first := range q.TextBoxes {
			for _, second := range q.TextBoxes[i+1:] {
				if (first.Role != second.Role || (len(placements) > 0 && first.Role == "title")) && first.X < second.X+second.Width && second.X < first.X+first.Width &&
					first.Y < second.Y+second.Height && second.Y < first.Y+first.Height {
					if len(placements) > 0 && first.Line > 0 {
						if second.Line > 0 {
							return nil, q, nil, nil, fmt.Errorf("主标题两行重叠，请移动其中一行")
						}
						return nil, q, nil, nil, fmt.Errorf("主标题第 %d 行与其他文字重叠，请调整位置", first.Line)
					}
					return nil, q, nil, nil, fmt.Errorf("封面文字重叠，请调整位置")
				}
			}
		}
	}
	if !editable && s.Grain && !plain {
		paintGrain(canvas)
	}
	warnings := []string{}
	if len([]rune(title)) > 24 || len([]rune(detail)) > 30 {
		warnings = append(warnings, "长文案已自适应排版，请检查手机缩略图可读性")
	}
	layers, err := paint.finish()
	return canvas, q, warnings, layers, err
}

func paintCoverSeal(canvas *image.RGBA, style Style, resource []byte) error {
	if style.SealWidth <= 0 || style.SealOpacity <= 0 || len(resource) == 0 {
		return nil
	}
	seal, err := png.Decode(bytes.NewReader(resource))
	if err != nil {
		return fmt.Errorf("印章资源损坏：%w", err)
	}
	w, h := canvas.Bounds().Dx(), canvas.Bounds().Dy()
	size := min(h, int(float64(w)*style.SealWidth))
	x := max(0, w-int(float64(w)*style.SealRight)-size)
	y := max(0, h-int(float64(h)*style.SealBottom)-size)
	xdraw.CatmullRom.Scale(canvas, image.Rect(x, y, x+size, y+size), seal, seal.Bounds(), xdraw.Over, nil)
	if style.SealOpacity > 0 && style.SealOpacity < 1 {
		for y := y; y < min(h, y+size); y++ {
			for x := x; x < min(w, x+size); x++ {
				offset := canvas.PixOffset(x, y)
				alpha := uint8(math.Round(float64(canvas.Pix[offset+3]) * style.SealOpacity))
				canvas.Pix[offset] = uint8(uint16(canvas.Pix[offset]) * uint16(alpha) / max(1, uint16(canvas.Pix[offset+3])))
				canvas.Pix[offset+1] = uint8(uint16(canvas.Pix[offset+1]) * uint16(alpha) / max(1, uint16(canvas.Pix[offset+3])))
				canvas.Pix[offset+2] = uint8(uint16(canvas.Pix[offset+2]) * uint16(alpha) / max(1, uint16(canvas.Pix[offset+3])))
				canvas.Pix[offset+3] = alpha
			}
		}
	}
	return nil
}

func drawStyleFrame(canvas *image.RGBA, style Style, width float64) {
	if style.FrameWidth <= 0 || style.FrameOpacity <= 0 {
		return
	}
	bounds := canvas.Bounds()
	line := max(1, int(math.Round(style.FrameWidth*width)))
	inset := int(math.Round(style.FrameInset * float64(bounds.Dx())))
	inset = min(inset, min(bounds.Dx(), bounds.Dy())/2-line)
	color := parseColor(style.FrameColor)
	color.A = uint8(math.Round(255 * clamp01(style.FrameOpacity)))
	fillRect(canvas, float64(inset), float64(inset), float64(bounds.Dx()-2*inset), float64(line), color)
	fillRect(canvas, float64(inset), float64(bounds.Dy()-inset-line), float64(bounds.Dx()-2*inset), float64(line), color)
	fillRect(canvas, float64(inset), float64(inset+line), float64(line), float64(bounds.Dy()-2*inset-2*line), color)
	fillRect(canvas, float64(bounds.Dx()-inset-line), float64(inset+line), float64(line), float64(bounds.Dy()-2*inset-2*line), color)
}
