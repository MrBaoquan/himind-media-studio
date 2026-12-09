package main

import (
	"fmt"
	"os/exec"
	"reflect"
	"strings"
	"testing"
)

func TestCaptionLayoutWrapAndOverlapBoundaries(t *testing.T) {
	for _, sample := range []struct {
		text string
		want []string
	}{
		{"一二三四五六七八九十一二三四五六七", []string{"一二三四五六七八九十一二三四五六", "七"}},
		{"  第一行\r\n第二行\r第三行  ", []string{"第一行", "第二行", "第三行"}},
		{strings.Repeat("a", 30), []string{strings.Repeat("a", 29), "a"}},
		{strings.Repeat("一", 16) + "\u0301二", []string{strings.Repeat("一", 16) + "\u0301", "二"}},
	} {
		if got := captionLines(sample.text); !reflect.DeepEqual(got, sample.want) {
			t.Fatalf("wrap %q: %#v", sample.text, got)
		}
	}
	ass := defaultCaptionASS([]subtitleCue{{Start: 1.001, End: 2.002, Text: "first"}, {Start: 1.5, End: 2.5, Text: "second"}}, 1080, 1920)
	for _, want := range []string{"PlayResX: 1080", "PlayResY: 1920", "0:00:01.00,0:00:01.50", "0:00:01.50,0:00:02.00", "0:00:02.00,0:00:02.50", `\pos(540.000,1696.400)`, `\pos(540.000,1766.400)`, `\fs56.000\bord2.000\shad1.000`} {
		if !strings.Contains(ass, want) {
			t.Fatalf("missing %q: %s", want, ass)
		}
	}
	if strings.Count(ass, "Dialogue:") != 4 {
		t.Fatal("overlap must split into four explicit line events", ass)
	}
	if defaultCaptionASS([]subtitleCue{{Start: 1, End: 2, Text: " "}, {Start: 2, End: 2, Text: "empty"}}, 1080, 1920) != "" {
		t.Fatal("blank or empty cues produced captions")
	}
}

func TestCaptionPlainTextCannotBecomeASSTags(t *testing.T) {
	ass := defaultCaptionASS([]subtitleCue{{Start: 0, End: 1, Text: `safe {\pos(0,0)}\N`}}, 1080, 1920)
	if strings.Contains(ass, `safe {\pos`) || !strings.Contains(ass, `\{`) || !strings.Contains(ass, "\\\u2060") {
		t.Fatal("caption content became formatting", ass)
	}
}

func TestCaptionStyleUsesSameNormalizedAnchorAt4K(t *testing.T) {
	x, y, bold := .3, .82, true
	style := &timelineTextStyle{CaptionAlign: "right", FontSize: 48, PositionX: &x, PositionY: &y, Bold: &bold, Color: "#E7E6E1"}
	ass := defaultCaptionASS([]subtitleCue{{Start: 0, End: 1, Text: "前半句，后半句\n下一行", TextStyle: style}}, 2160, 3840)
	for _, want := range []string{`\an6\q2`, `\pos(2030.400,3028.800)\fs96.000`, `\pos(2030.400,3148.800)\fs96.000`, `\b1\c&HE1E6E7&`, "前半句，后半句", "下一行"} {
		if !strings.Contains(ass, want) {
			t.Fatalf("missing %q: %s", want, ass)
		}
	}
}

func TestCaptionDefaultExportActuallyRendersAndKeepsBurnMuteAndCustomStyle(t *testing.T) {
	if _, err := toolPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not installed")
	}
	root := t.TempDir()
	makeColorClip(t, root, "black.mp4", "black")
	for _, sample := range []struct {
		name        string
		burn, muted bool
		style       string
		wantCaption bool
	}{
		{"default", true, false, "", true},
		{"no-burn", false, false, "", false},
		{"muted", true, true, "", false},
		{"custom", true, false, "FontName=Microsoft YaHei,FontSize=20,Alignment=8,MarginV=10", true},
	} {
		t.Run(sample.name, func(t *testing.T) {
			doc := timelineDoc{Schema: "himind.timeline.v1", Timebase: timelineTimebase{Num: 10, Den: 1}, DurationFrames: 10, Canvas: timelineCanvas{Width: 640, Height: 360}, Tracks: []timelineTrack{
				{ID: "V1", Kind: "video", Clips: []timelineClip{{ID: "v", TrackID: "V1", MediaID: "m", DurationFrames: 10, SourceOutFrame: 10}}},
				{ID: "S1", Kind: "subtitle", Role: "caption", Index: 1, Muted: sample.muted, Clips: []timelineClip{{ID: "c", TrackID: "S1", StartFrame: 3, DurationFrames: 4, Text: "字幕 CAPTION"}}},
			}}
			output := sample.name + ".mp4"
			r, rpcErr := timelineExportCapability(requestInput{WorkspaceRoot: root, Timeline: doc, MediaPaths: map[string]string{"m": "black.mp4"}, OutputPath: output, BurnSubtitles: sample.burn, SubtitleStyle: sample.style})
			if rpcErr != nil {
				t.Fatal(rpcErr)
			}
			if r.(map[string]any)["ok"] == false {
				t.Fatal(r)
			}
			for _, at := range []float64{.1, .4, .8} {
				pixels, err := exec.Command("ffmpeg", "-hide_banner", "-loglevel", "error", "-ss", fmt.Sprintf("%.1f", at), "-i", root+"/"+output, "-frames:v", "1", "-pix_fmt", "gray", "-f", "rawvideo", "-").Output()
				if err != nil || len(pixels) != 640*360 {
					t.Fatalf("frame: %d %v", len(pixels), err)
				}
				white, top := 0, 0
				for index, p := range pixels {
					if p > 150 {
						white++
						if index/640 < 180 {
							top++
						}
					}
				}
				visible := sample.wantCaption && at == .4
				if visible && white < 20 || !visible && white != 0 {
					t.Fatalf("at %g visible=%v white=%d", at, visible, white)
				}
				if visible && ((sample.style == "" && top != 0) || (sample.style != "" && top == 0)) {
					t.Fatalf("default bottom/custom top not respected: white=%d top=%d", white, top)
				}
			}
		})
	}
}
