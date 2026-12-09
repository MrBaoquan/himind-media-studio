package main

import (
	"fmt"
	"math"
	"os"
	"regexp"
	"sort"
	"strings"
)

// Ordinary text shares the existing timed text track, distinguished from captions
// by role=text. It never enters dialogue search/rough-cut or the caption burn switch.
type timelineTextStyle struct {
	CaptionAlign string   `json:"caption_align,omitempty"`
	FontFamily   string   `json:"font_family,omitempty"`
	FontSize     float64  `json:"font_size,omitempty"`
	Color        string   `json:"color,omitempty"`
	Bold         *bool    `json:"bold,omitempty"`
	PositionX    *float64 `json:"position_x,omitempty"`
	PositionY    *float64 `json:"position_y,omitempty"`
}

func validateTextStyle(style *timelineTextStyle) bool {
	if style == nil {
		return true
	}
	if !validTimelineFont(style.FontFamily) {
		return false
	}
	switch style.CaptionAlign {
	case "", "left", "center", "right":
	default:
		return false
	}
	if style.FontSize != 0 && (math.IsNaN(style.FontSize) || math.IsInf(style.FontSize, 0) || style.FontSize < 12 || style.FontSize > 200) {
		return false
	}
	if style.Color != "" && !regexp.MustCompile(`^#[0-9a-fA-F]{6}$`).MatchString(style.Color) {
		return false
	}
	for _, p := range []*float64{style.PositionX, style.PositionY} {
		if p != nil && (math.IsNaN(*p) || math.IsInf(*p, 0) || *p < 0 || *p > 1) {
			return false
		}
	}
	return true
}

func assTimestamp(frame int, fps float64) string {
	cs := int(math.Round(float64(frame) * 100 / fps))
	return fmt.Sprintf("%d:%02d:%02d.%02d", cs/360000, cs/6000%60, cs/100%60, cs%100)
}

func assPlainText(text string) string {
	// Prevent user content from becoming ASS tags or line-break escapes.
	text = strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
	return strings.NewReplacer("\\", "\\\u2060", "{", "\\{", "}", "\\}", "\n", "\\N").Replace(text)
}

func timelineTitleASS(doc timelineDoc) string {
	var body strings.Builder
	fps := float64(doc.Timebase.Num) / float64(doc.Timebase.Den)
	tracks := append([]timelineTrack(nil), doc.Tracks...)
	sort.SliceStable(tracks, func(i, j int) bool { return tracks[i].Index < tracks[j].Index })
	count := 0
	for _, track := range tracks {
		if track.Kind != "subtitle" || track.Role != "text" || track.Muted {
			continue
		}
		for _, clip := range track.Clips {
			if strings.TrimSpace(clip.Text) == "" {
				continue
			}
			size, x, y, color, bold := 64.0, 0.5, 0.5, "FFFFFF", -1
			if s := clip.TextStyle; s != nil {
				if s.FontSize != 0 {
					size = s.FontSize
				}
				if s.Color != "" {
					color = strings.ToUpper(strings.TrimPrefix(s.Color, "#"))
				}
				if s.PositionX != nil {
					x = *s.PositionX
				}
				if s.PositionY != nil {
					y = *s.PositionY
				}
				if s.Bold != nil && !*s.Bold {
					bold = 0
				}
			}
			bgr := color[4:6] + color[2:4] + color[0:2]
			scale := float64(doc.Canvas.Width) / 1080
			// Center anchors and explicit size use the same canvas coordinates as preview.
			family := ""
			if clip.TextStyle != nil {
				family = clip.TextStyle.FontFamily
			}
			tags := fmt.Sprintf("{\\an5\\q2\\fn%s\\pos(%.3f,%.3f)\\fs%.3f\\b%d\\c&H%s&\\bord%.3f\\shad0}", resolveTimelineFont(family), x*float64(doc.Canvas.Width), y*float64(doc.Canvas.Height), size*scale, bold, bgr, 2*scale)
			fmt.Fprintf(&body, "Dialogue: %d,%s,%s,Default,,0,0,0,,%s%s\n", count, assTimestamp(clip.StartFrame, fps), assTimestamp(clipEnd(clip), fps), tags, assPlainText(clip.Text))
			count++
		}
	}
	if count == 0 {
		return ""
	}
	return fmt.Sprintf("[Script Info]\nScriptType: v4.00+\nPlayResX: %d\nPlayResY: %d\nScaledBorderAndShadow: yes\nWrapStyle: 2\n\n[V4+ Styles]\nFormat: Name, Fontname, Fontsize, PrimaryColour, SecondaryColour, OutlineColour, BackColour, Bold, Italic, Underline, StrikeOut, ScaleX, ScaleY, Spacing, Angle, BorderStyle, Outline, Shadow, Alignment, MarginL, MarginR, MarginV, Encoding\nStyle: Default,Microsoft YaHei,64,&H00FFFFFF,&H00FFFFFF,&H00000000,&H00000000,-1,0,0,0,100,100,0,0,1,2,0,5,0,0,0,1\n\n[Events]\nFormat: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text\n%s", doc.Canvas.Width, doc.Canvas.Height, body.String())
}

func writeTimelineTitles(path string, doc timelineDoc) (bool, error) {
	content := timelineTitleASS(doc)
	if content == "" {
		return false, nil
	}
	return true, os.WriteFile(path, []byte(content), 0644)
}
