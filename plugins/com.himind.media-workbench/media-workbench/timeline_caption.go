package main

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strings"
	"unicode"
)

//go:embed schemas/caption-layout.json
var captionLayoutJSON []byte

type captionLayoutSpec struct {
	ReferenceWidth   float64 `json:"reference_width"`
	FontFamily       string  `json:"font_family"`
	FontSize         float64 `json:"font_size"`
	LineHeight       float64 `json:"line_height"`
	Outline          float64 `json:"outline"`
	Shadow           float64 `json:"shadow"`
	BottomMargin     float64 `json:"bottom_margin"`
	HorizontalMargin float64 `json:"horizontal_margin"`
	WrapUnits        float64 `json:"wrap_units"`
	ASCIIWidth       float64 `json:"ascii_width"`
}

var defaultCaptionLayout = func() captionLayoutSpec {
	var value captionLayoutSpec
	if err := json.Unmarshal(captionLayoutJSON, &value); err != nil {
		panic("invalid application caption layout: " + err.Error())
	}
	return value
}()

// Keep deterministic line breaks across the WebView and renderer. Width is a
// layout estimate, not a claim that browser and libass glyph metrics are equal.
func captionLines(text string) []string {
	return captionLinesWithLimit(text, defaultCaptionLayout.WrapUnits)
}

func captionLinesWithLimit(text string, maxUnits float64) []string {
	text = strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
	var lines []string
	for _, paragraph := range strings.Split(strings.TrimSpace(text), "\n") {
		var line strings.Builder
		units := 0.0
		for _, char := range paragraph {
			width := 1.0
			if unicode.Is(unicode.M, char) || char == '\u200d' || char >= '\ufe00' && char <= '\ufe0f' {
				width = 0
			} else if char < 128 {
				width = defaultCaptionLayout.ASCIIWidth
			}
			if units+width > maxUnits && line.Len() > 0 {
				lines = append(lines, line.String())
				line.Reset()
				units = 0
			}
			line.WriteRune(char)
			units += width
		}
		lines = append(lines, line.String())
	}
	return lines
}

func defaultCaptionASS(cues []subtitleCue, width, height int) string {
	type boundary struct {
		at    float64
		cue   int
		start bool
	}
	var events []boundary
	for index, cue := range cues {
		if strings.TrimSpace(cue.Text) != "" && cue.End > cue.Start {
			events = append(events, boundary{cue.Start, index, true}, boundary{cue.End, index, false})
		}
	}
	if len(events) == 0 {
		return ""
	}
	sort.SliceStable(events, func(i, j int) bool { return events[i].at < events[j].at })
	layout := defaultCaptionLayout
	scale := float64(width) / layout.ReferenceWidth
	var body strings.Builder
	active := map[int]bool{}
	for index := 0; index < len(events); {
		at := events[index].at
		for index < len(events) && events[index].at == at {
			if events[index].start {
				active[events[index].cue] = true
			} else {
				delete(active, events[index].cue)
			}
			index++
		}
		if index == len(events) || len(active) == 0 {
			continue
		}
		ids := make([]int, 0, len(active))
		for id := range active {
			ids = append(ids, id)
		}
		sort.SliceStable(ids, func(i, j int) bool {
			return cues[ids[i]].Start < cues[ids[j]].Start || cues[ids[i]].Start == cues[ids[j]].Start && ids[i] < ids[j]
		})
		type captionLine struct {
			text, family, color string
			size, x, y, offset  float64
			align, bold         int
		}
		var lines []captionLine
		for _, id := range ids {
			cue := cues[id]
			row := captionLine{family: resolveTimelineFont(cue.FontFamily), color: "FFFFFF", size: layout.FontSize, x: .5, y: 1 - layout.BottomMargin, align: 2}
			if style := cue.TextStyle; style != nil {
				if style.FontSize > 0 {
					row.size = style.FontSize
				}
				if style.Color != "" {
					if rgb := strings.ToUpper(strings.TrimPrefix(style.Color, "#")); len(rgb) == 6 {
						row.color = rgb[4:6] + rgb[2:4] + rgb[:2]
					}
				}
				if style.Bold != nil && *style.Bold {
					row.bold = 1
				}
				switch style.CaptionAlign {
				case "left":
					row.x, row.align = layout.HorizontalMargin, 1
				case "right":
					row.x, row.align = 1-layout.HorizontalMargin, 3
				case "":
					if style.PositionX != nil {
						row.x = *style.PositionX
					}
				}
				if style.PositionY != nil {
					row.y = *style.PositionY
					row.align += 3
				}
			}
			maxUnits := min(layout.WrapUnits, layout.ReferenceWidth*(1-2*layout.HorizontalMargin)/row.size)
			for _, line := range captionLinesWithLimit(cue.Text, maxUnits) {
				row.text = line
				lines = append(lines, row)
			}
		}
		offset := 0.0
		for row := len(lines) - 1; row >= 0; row-- {
			lines[row].offset = offset
			offset += lines[row].size * scale * layout.LineHeight
		}
		for _, line := range lines {
			y := float64(height)*line.y - line.offset
			tags := fmt.Sprintf("{\\an%d\\q2\\fn%s\\pos(%.3f,%.3f)\\fs%.3f\\bord%.3f\\shad%.3f\\b%d\\c&H%s&}", line.align, line.family, float64(width)*line.x, y, line.size*scale, layout.Outline*scale, layout.Shadow*scale, line.bold, line.color)
			fmt.Fprintf(&body, "Dialogue: 0,%s,%s,Default,,0,0,0,,%s%s\n", assTimestamp(int(math.Round(at*100)), 100), assTimestamp(int(math.Round(events[index].at*100)), 100), tags, assPlainText(line.text))
		}
	}
	return fmt.Sprintf("[Script Info]\nScriptType: v4.00+\nPlayResX: %d\nPlayResY: %d\nScaledBorderAndShadow: yes\nWrapStyle: 2\n\n[V4+ Styles]\nFormat: Name, Fontname, Fontsize, PrimaryColour, SecondaryColour, OutlineColour, BackColour, Bold, Italic, Underline, StrikeOut, ScaleX, ScaleY, Spacing, Angle, BorderStyle, Outline, Shadow, Alignment, MarginL, MarginR, MarginV, Encoding\nStyle: Default,%s,%.3f,&H00FFFFFF,&H00FFFFFF,&H00000000,&H00000000,0,0,0,0,100,100,0,0,1,%.3f,%.3f,2,0,0,0,1\n\n[Events]\nFormat: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text\n%s", width, height, layout.FontFamily, layout.FontSize*scale, layout.Outline*scale, layout.Shadow*scale, body.String())
}
