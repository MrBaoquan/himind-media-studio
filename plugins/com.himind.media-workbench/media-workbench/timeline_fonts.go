package main

import (
	_ "embed"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// This bounded catalog names families shared by Windows WebView and libass.
// Font binaries remain installed system resources and are never redistributed.
//
//go:embed schemas/timeline-fonts.json
var timelineFontsJSON []byte

type timelineFont struct {
	Family    string   `json:"family"`
	Label     string   `json:"label"`
	Files     []string `json:"files,omitempty"`
	Available bool     `json:"available"`
}

var timelineFonts = func() struct {
	DefaultFamily string         `json:"default_family"`
	Fonts         []timelineFont `json:"fonts"`
} {
	var value struct {
		DefaultFamily string         `json:"default_family"`
		Fonts         []timelineFont `json:"fonts"`
	}
	if err := json.Unmarshal(timelineFontsJSON, &value); err != nil {
		panic(err)
	}
	return value
}()

var timelineFontName = regexp.MustCompile(`^[\p{L}\p{N} _-]{1,80}$`)

func validTimelineFont(family string) bool {
	return family == "" || timelineFontName.MatchString(family)
}

func timelineFontCatalogIn(roots []string) []timelineFont {
	fonts := make([]timelineFont, 0, len(timelineFonts.Fonts))
	for _, item := range timelineFonts.Fonts {
		item.Available = false
		for _, root := range roots {
			for _, file := range item.Files {
				if info, err := os.Stat(filepath.Join(root, file)); err == nil && info.Mode().IsRegular() {
					item.Available = true
				}
			}
		}
		item.Files = nil
		fonts = append(fonts, item)
	}
	return fonts
}

func installedTimelineFonts() []timelineFont {
	var roots []string
	if root := os.Getenv("WINDIR"); root != "" {
		roots = append(roots, filepath.Join(root, "Fonts"))
	}
	if root := os.Getenv("LOCALAPPDATA"); root != "" {
		roots = append(roots, filepath.Join(root, "Microsoft", "Windows", "Fonts"))
	}
	return timelineFontCatalogIn(roots)
}

func resolveTimelineFontIn(requested string, fonts []timelineFont) string {
	fallback := ""
	for _, font := range fonts {
		if !font.Available {
			continue
		}
		if fallback == "" || font.Family == timelineFonts.DefaultFamily {
			fallback = font.Family
		}
		if requested != "" && font.Family == requested {
			return requested
		}
	}
	return fallback
}

func resolveTimelineFont(requested string) string {
	return resolveTimelineFontIn(requested, installedTimelineFonts())
}

func timelineFontList() any {
	fonts := installedTimelineFonts()
	return map[string]any{"fonts": fonts, "fallback_family": resolveTimelineFontIn("", fonts)}
}

func timelineSetTrackFont(doc timelineDoc, command timelineCommand) (timelineDoc, []string) {
	index := timelineTrackIndex(&doc, command.TrackID)
	if index < 0 {
		return doc, []string{"TRACK_NOT_FOUND: " + command.TrackID}
	}
	track := &doc.Tracks[index]
	if track.Kind != "subtitle" || track.Role == "text" {
		return doc, []string{"CAPTION_TRACK_REQUIRED"}
	}
	if track.Locked {
		return doc, []string{"TRACK_LOCKED: " + track.ID}
	}
	for _, clip := range track.Clips {
		if clip.Locked {
			return doc, []string{"CLIP_LOCKED: " + clip.ID}
		}
	}
	if command.FontFamily == nil || !validTimelineFont(*command.FontFamily) {
		return doc, []string{"FONT_FAMILY_INVALID"}
	}
	track.FontFamily = *command.FontFamily
	return doc, nil
}

func captionFontFamily(clip timelineClip, track timelineTrack) string {
	if clip.TextStyle != nil && strings.TrimSpace(clip.TextStyle.FontFamily) != "" {
		return clip.TextStyle.FontFamily
	}
	return track.FontFamily
}
