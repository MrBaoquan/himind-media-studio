package main

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"math/big"
	"net/url"
	"path/filepath"
	"sort"
	"strings"
)

func fcpxmlTime(frames, num, den int) string {
	if num <= 0 {
		num = 30
	}
	if den <= 0 {
		den = 1
	}
	if frames < 0 {
		frames = 0
	}
	seconds := new(big.Rat).SetInt64(int64(frames))
	seconds.Mul(seconds, new(big.Rat).SetInt64(int64(den)))
	seconds.Quo(seconds, new(big.Rat).SetInt64(int64(num)))
	return seconds.Num().String() + "/" + seconds.Denom().String() + "s"
}

func fcpxmlEscape(value string) string {
	var buffer bytes.Buffer
	_ = xml.EscapeText(&buffer, []byte(value))
	return buffer.String()
}

func fcpxmlFileURL(path string) string {
	normalized := filepath.ToSlash(path)
	if !strings.HasPrefix(normalized, "/") {
		normalized = "/" + normalized
	}
	return (&url.URL{Scheme: "file", Path: normalized}).String()
}

// timelineToFCPXML emits an exchange document for Resolve import. The primary
// video track becomes the spine; connected audio tracks are emitted as audio
// clips. Internal Himind fields remain in the handoff manifest.
func timelineToFCPXML(root string, doc timelineDoc) (string, []string, error) {
	num, den := doc.Timebase.Num, doc.Timebase.Den
	if num <= 0 {
		num = 30
	}
	if den <= 0 {
		den = 1
	}
	primary := primaryVideoTrack(doc)
	if primary == nil {
		return "", nil, fmt.Errorf("timeline has no non-empty video track")
	}
	used := map[string]bool{}
	for _, track := range doc.Tracks {
		for _, clip := range track.Clips {
			if clip.MediaID != "" {
				used[clip.MediaID] = true
			}
		}
	}
	type assetRecord struct {
		Ref         string
		Media       timelineMediaRef
		Absolute    string
		SourceFrame int
	}
	assets := make([]assetRecord, 0, len(doc.Media))
	assetByID := map[string]assetRecord{}
	for _, media := range doc.Media {
		if !used[media.ID] || media.Kind == "subtitle" {
			continue
		}
		absolute, err := workspaceFile(root, media.URI)
		if err != nil {
			return "", nil, fmt.Errorf("media %s: %w", media.ID, err)
		}
		sourceFrame := media.DurationFrames
		for _, track := range doc.Tracks {
			for _, clip := range track.Clips {
				if clip.MediaID == media.ID && clip.SourceOutFrame > sourceFrame {
					sourceFrame = clip.SourceOutFrame
				}
			}
		}
		if sourceFrame <= 0 {
			sourceFrame = doc.DurationFrames
		}
		record := assetRecord{
			Ref:   fmt.Sprintf("r%d", len(assets)+2),
			Media: media, Absolute: absolute, SourceFrame: sourceFrame,
		}
		assets = append(assets, record)
		assetByID[media.ID] = record
	}
	sort.SliceStable(assets, func(i, j int) bool { return assets[i].Media.ID < assets[j].Media.ID })

	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n")
	b.WriteString(`<!DOCTYPE fcpxml>` + "\n")
	rateName := new(big.Rat).SetFrac(big.NewInt(int64(num)), big.NewInt(int64(den))).RatString()
	b.WriteString(fmt.Sprintf(`<fcpxml version="1.9"><resources><format id="r1" name="Himind %dx%d %sfps" frameDuration="%s" width="%d" height="%d"/>`, doc.Canvas.Width, doc.Canvas.Height, rateName, fcpxmlTime(1, num, den), doc.Canvas.Width, doc.Canvas.Height))
	for _, asset := range assets {
		hasAudio := asset.Media.Kind == "audio" || asset.Media.Kind == "video"
		b.WriteString(fmt.Sprintf(`<asset id="%s" name="%s" uid="%s" start="0s" duration="%s" hasVideo="%d" hasAudio="%d" audioSources="%d" audioChannels="2"><media-rep kind="original-media" src="%s"/></asset>`, asset.Ref, fcpxmlEscape(asset.Media.ID), fcpxmlEscape(asset.Media.SHA256), fcpxmlTime(asset.SourceFrame, num, den), boolInt(asset.Media.Kind != "audio"), boolInt(hasAudio), boolInt(hasAudio), fcpxmlEscape(fcpxmlFileURL(asset.Absolute))))
	}
	b.WriteString(`</resources><library><event name="HiMind"><project name="`)
	b.WriteString(fcpxmlEscape("Himind Timeline"))
	b.WriteString(fmt.Sprintf(`"><sequence format="r1" duration="%s" tcStart="0s" tcFormat="NDF" audioLayout="stereo" audioRate="48k"><spine>`, fcpxmlTime(doc.DurationFrames, num, den)))
	primaryClips := append([]timelineClip(nil), primary.Clips...)
	sort.SliceStable(primaryClips, func(i, j int) bool { return primaryClips[i].StartFrame < primaryClips[j].StartFrame })
	for _, clip := range primaryClips {
		asset, ok := assetByID[clip.MediaID]
		if !ok {
			continue
		}
		b.WriteString(fmt.Sprintf(`<asset-clip ref="%s" name="%s" offset="%s" duration="%s" start="%s" tcFormat="NDF" audioRole="dialogue"/>`, asset.Ref, fcpxmlEscape(clip.ID), fcpxmlTime(clip.StartFrame, num, den), fcpxmlTime(clip.DurationFrames, num, den), fcpxmlTime(clip.SourceInFrame, num, den)))
	}
	b.WriteString(`</spine>`)
	lane := -1
	for _, track := range doc.Tracks {
		if track.Kind != "audio" || !audioTrackAudible(doc, track) {
			continue
		}
		clips := append([]timelineClip(nil), track.Clips...)
		sort.SliceStable(clips, func(i, j int) bool { return clips[i].StartFrame < clips[j].StartFrame })
		for _, clip := range clips {
			asset, ok := assetByID[clip.MediaID]
			if !ok {
				continue
			}
			b.WriteString(fmt.Sprintf(`<audio ref="%s" name="%s" offset="%s" duration="%s" start="%s" lane="%d" role="%s"/>`, asset.Ref, fcpxmlEscape(clip.ID), fcpxmlTime(clip.StartFrame, num, den), fcpxmlTime(clip.DurationFrames, num, den), fcpxmlTime(clip.SourceInFrame, num, den), lane, fcpxmlEscape(track.Role)))
		}
		lane--
	}
	b.WriteString(`</sequence></project></event></library></fcpxml>`)
	lossy := []string{}
	if len(doc.Tracks) > 1 {
		lossy = append(lossy, "FCPXML_HANDOFF_PRESERVES_PRIMARY_VIDEO_AND_AUDIO_TRACKS_ONLY")
	}
	if len(doc.Tracks) > 0 {
		for _, track := range doc.Tracks {
			if track.Kind == "subtitle" {
				lossy = append(lossy, "SUBTITLE_TRACK_REQUIRES_SEPARATE_SIDECAR_IN_RESOLVE")
				break
			}
		}
	}
	return b.String(), uniqueSortedNonEmptyStrings(lossy), nil
}

func boolInt(value bool) int {
	if value {
		return 1
	}
	return 0
}

const sourceOutDummy = 0
