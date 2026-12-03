package main

import (
	"encoding/xml"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func readFCPXMLElements(t *testing.T, document string) []xml.StartElement {
	t.Helper()
	decoder := xml.NewDecoder(strings.NewReader(document))
	elements := make([]xml.StartElement, 0)
	for {
		token, err := decoder.Token()
		if err == io.EOF {
			return elements
		}
		if err != nil {
			t.Fatalf("parse FCPXML: %v", err)
		}
		if element, ok := token.(xml.StartElement); ok {
			elements = append(elements, element)
		}
	}
}

func elementAttrs(elements []xml.StartElement, name xml.Name) []map[string]string {
	result := make([]map[string]string, 0)
	for _, element := range elements {
		if element.Name.Local != name.Local {
			continue
		}
		attrs := make(map[string]string, len(element.Attr))
		for _, attr := range element.Attr {
			attrs[attr.Name.Local] = attr.Value
		}
		result = append(result, attrs)
	}
	return result
}

func TestFCPXMLKeepsRationalTimelineAndSoloAudio(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"video.mov", "voice.wav", "music.wav", "muted.wav"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte("fixture"), 0644); err != nil {
			t.Fatal(err)
		}
	}
	doc := timelineDoc{
		Schema: "himind.timeline.v1", Timebase: timelineTimebase{Num: 30000, Den: 1001},
		DurationFrames: 150, Canvas: timelineCanvas{Width: 1920, Height: 1080},
		Media: []timelineMediaRef{
			{ID: "video", Kind: "video", URI: "video.mov", DurationFrames: 300},
			{ID: "voice", Kind: "audio", URI: "voice.wav", DurationFrames: 300},
			{ID: "music", Kind: "audio", URI: "music.wav", DurationFrames: 300},
			{ID: "muted", Kind: "audio", URI: "muted.wav", DurationFrames: 300},
		},
		Tracks: []timelineTrack{
			{ID: "V1", Kind: "video", Clips: []timelineClip{{ID: "picture", MediaID: "video", TrackID: "V1", StartFrame: 15, DurationFrames: 30, SourceInFrame: 30, SourceOutFrame: 60}}},
			{ID: "A1", Kind: "audio", Role: "narration", Solo: true, Muted: true, Clips: []timelineClip{{ID: "voice-clip", MediaID: "voice", TrackID: "A1", StartFrame: 30, DurationFrames: 30, SourceInFrame: 45, SourceOutFrame: 75}}},
			{ID: "A2", Kind: "audio", Role: "music", Clips: []timelineClip{{ID: "music-clip", MediaID: "music", TrackID: "A2", StartFrame: 60, DurationFrames: 30, SourceInFrame: 90, SourceOutFrame: 120}}},
			{ID: "A3", Kind: "audio", Role: "sfx", Muted: true, Clips: []timelineClip{{ID: "muted-clip", MediaID: "muted", TrackID: "A3", DurationFrames: 30, SourceOutFrame: 30}}},
		},
	}

	document, _, err := timelineToFCPXML(root, doc)
	if err != nil {
		t.Fatal(err)
	}
	elements := readFCPXMLElements(t, document)
	format := elementAttrs(elements, xml.Name{Local: "format"})
	sequence := elementAttrs(elements, xml.Name{Local: "sequence"})
	assets := elementAttrs(elements, xml.Name{Local: "asset"})
	video := elementAttrs(elements, xml.Name{Local: "asset-clip"})
	audio := elementAttrs(elements, xml.Name{Local: "audio"})
	if len(format) != 1 || format[0]["frameDuration"] != "1001/30000s" || format[0]["name"] != "Himind 1920x1080 30000/1001fps" {
		t.Fatalf("format lost rational frame rate: %#v", format)
	}
	if len(sequence) != 1 || sequence[0]["duration"] != "1001/200s" {
		t.Fatalf("sequence duration must be 150 frames at 30000/1001: %#v", sequence)
	}
	if len(assets) != 4 || assets[0]["duration"] != "1001/100s" {
		t.Fatalf("asset durations must use exact rational seconds: %#v", assets)
	}
	if len(video) != 1 || video[0]["offset"] != "1001/2000s" || video[0]["duration"] != "1001/1000s" || video[0]["start"] != "1001/1000s" {
		t.Fatalf("video clip frame positions were not preserved: %#v", video)
	}
	if len(audio) != 1 || audio[0]["name"] != "voice-clip" || audio[0]["offset"] != "1001/1000s" {
		t.Fatalf("FCPXML audio differs from export Solo/Mute routing: %#v", audio)
	}

	doc.Tracks[1].Solo = false
	document, _, err = timelineToFCPXML(root, doc)
	if err != nil {
		t.Fatal(err)
	}
	audio = elementAttrs(readFCPXMLElements(t, document), xml.Name{Local: "audio"})
	if len(audio) != 1 || audio[0]["name"] != "music-clip" {
		t.Fatalf("without solo, only unmuted audio should be emitted: %#v", audio)
	}
}

func TestFCPXMLTimeDefaultsAndNegativeFrames(t *testing.T) {
	if got := fcpxmlTime(1, 0, 0); got != "1/30s" {
		t.Fatalf("invalid timebase fallback = %q", got)
	}
	if got := fcpxmlTime(-1, 30000, 1001); got != "0/1s" {
		t.Fatalf("negative frame time should clamp to zero: %q", got)
	}
}
