package main

import (
	"encoding/json"
	"os/exec"
	"strings"
	"testing"
)

func TestTextReallyRendersWithoutCaptionBurnSwitch(t *testing.T) {
	if _, err := toolPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not installed")
	}
	root := t.TempDir()
	makeColorClip(t, root, "black.mp4", "black")
	doc := timelineDoc{Schema: "himind.timeline.v1", Timebase: timelineTimebase{Num: 10, Den: 1}, DurationFrames: 10, Canvas: timelineCanvas{Width: 160, Height: 90}, Tracks: []timelineTrack{
		{ID: "V1", Kind: "video", Index: 1, Clips: []timelineClip{{ID: "v", TrackID: "V1", MediaID: "m", DurationFrames: 10, SourceOutFrame: 10}}},
		{ID: "TXT1", Kind: "subtitle", Role: "text", Index: 2, Clips: []timelineClip{{ID: "title", TrackID: "TXT1", StartFrame: 3, DurationFrames: 4, Text: "测试 TEXT", TextStyle: &timelineTextStyle{FontSize: 100}}}},
	}}
	r, rpcErr := timelineExportCapability(requestInput{WorkspaceRoot: root, Timeline: doc, MediaPaths: map[string]string{"m": "black.mp4"}, OutputPath: "title.mp4", BurnSubtitles: false})
	if rpcErr != nil {
		t.Fatal(rpcErr)
	}
	result := r.(map[string]any)
	if result["ok"] == false {
		t.Fatalf("blocked: %+v", result)
	}
	for _, sample := range []struct {
		at      string
		visible bool
	}{{"0.1", false}, {"0.4", true}, {"0.8", false}} {
		cmd := exec.Command("ffmpeg", "-hide_banner", "-loglevel", "error", "-ss", sample.at, "-i", root+"/title.mp4", "-frames:v", "1", "-pix_fmt", "gray", "-f", "rawvideo", "-")
		pixels, err := cmd.Output()
		if err != nil {
			t.Fatal(err)
		}
		var max byte
		for _, p := range pixels {
			if p > max {
				max = p
			}
		}
		if sample.visible && max < 150 || !sample.visible && max > 30 {
			t.Fatalf("at %s visible=%v max=%d", sample.at, sample.visible, max)
		}
	}
}

func textFixture() timelineDoc {
	return timelineDoc{Schema: "himind.timeline.v1", Timebase: timelineTimebase{Num: 30000, Den: 1001}, DurationFrames: 300, Canvas: timelineCanvas{Width: 2160, Height: 3840}, Tracks: []timelineTrack{{ID: "S1", Kind: "subtitle", Role: "caption", Clips: []timelineClip{{ID: "caption", TrackID: "S1", DurationFrames: 60, Text: "台词"}}}}}
}
func TestOrdinaryTextInsertUpdateAndRoundtrip(t *testing.T) {
	doc := textFixture()
	clip := timelineClip{ID: "title", TrackID: "TXT1", StartFrame: 30, DurationFrames: 90, Text: "标题\n第二行", TextStyle: &timelineTextStyle{FontSize: 80, Color: "#12ABEF"}}
	next, issues := applyTimelineCommands(doc, []timelineCommand{{Op: "add_track", TrackID: "TXT1", TrackKind: "subtitle", TrackRole: "text"}, {Op: "overwrite", TrackID: "TXT1", AtFrame: 30, Clip: &clip}})
	if len(issues) > 0 || len(validateTimeline(next)) > 0 {
		t.Fatalf("insert: %v %v", issues, validateTimeline(next))
	}
	if next.Tracks[0].Clips[0].Text != "台词" {
		t.Fatal("caption changed")
	}
	clip.Text = "新标题"
	next, issues = applyTimelineCommands(next, []timelineCommand{{Op: "update_clip", TrackID: "TXT1", ClipID: "title", Clip: &clip}})
	if len(issues) > 0 {
		t.Fatal(issues)
	}
	data, _ := json.Marshal(next)
	var restored timelineDoc
	if err := json.Unmarshal(data, &restored); err != nil {
		t.Fatal(err)
	}
	if restored.Tracks[1].Clips[0].TextStyle.Color != "#12ABEF" || restored.Tracks[1].Role != "text" {
		t.Fatal("style lost")
	}
	if cues := subtitleCuesFromTimeline(restored); len(cues) != 1 || cues[0].Text != "台词" {
		t.Fatalf("titles leaked into dialogue: %+v", cues)
	}
}
func TestTitleExportTimingLayerMuteAndStyleValidation(t *testing.T) {
	doc := textFixture()
	zero := 0.0
	doc.Tracks = append(doc.Tracks, timelineTrack{ID: "TXT1", Kind: "subtitle", Role: "text", Index: 2, Clips: []timelineClip{{ID: "t", TrackID: "TXT1", StartFrame: 30, DurationFrames: 90, Text: "标题\n第二行", TextStyle: &timelineTextStyle{FontSize: 80, Color: "#12ABEF", PositionX: &zero}}}})
	ass := timelineTitleASS(doc)
	for _, want := range []string{"PlayResX: 2160", "0:00:01.00,0:00:04.00", `\pos(0.000,1920.000)`, `\fs160.000`, `\c&HEFAB12&`, `标题\N第二行`} {
		if !strings.Contains(ass, want) {
			t.Fatalf("missing %q: %s", want, ass)
		}
	}
	if strings.Contains(ass, "台词") {
		t.Fatal("caption exported twice")
	}
	doc.Tracks[1].Muted = true
	if timelineTitleASS(doc) != "" {
		t.Fatal("hidden title exported")
	}
	for _, style := range []*timelineTextStyle{{FontSize: 999}, {Color: "red'"}, {PositionX: func() *float64 { v := 1.1; return &v }()}} {
		if validateTextStyle(style) {
			t.Fatalf("invalid accepted: %+v", style)
		}
	}
}
