package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestTimelineFontDiscoveryFallbackAndSafeNames(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "simhei.ttf"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	fonts := timelineFontCatalogIn([]string{root})
	if resolveTimelineFontIn("", fonts) != "SimHei" || resolveTimelineFontIn("Unknown font", fonts) != "SimHei" || resolveTimelineFontIn("", nil) != "" {
		t.Fatal(fonts)
	}
	fonts[0].Available = true
	if resolveTimelineFontIn("KaiTi", fonts) != "Microsoft YaHei" || resolveTimelineFontIn("SimHei", fonts) != "SimHei" {
		t.Fatal(fonts)
	}
	for _, family := range []string{"Arial,Injection", `Arial\fnInjected`, "Arial\nStyle:Injected", "Font{tag}", strings.Repeat("x", 81)} {
		if validTimelineFont(family) || validateTextStyle(&timelineTextStyle{FontFamily: family}) {
			t.Fatalf("unsafe family accepted: %q", family)
		}
	}
	for _, font := range fonts {
		if len(font.Files) != 0 {
			t.Fatal("discovery exposed font paths")
		}
	}
}

func TestCaptionTrackFontAtomicityLockAndRoundtrip(t *testing.T) {
	doc := textFixture()
	family := "SimHei"
	next, blockers := applyTimelineCommands(doc, []timelineCommand{{Op: "set_track_font", TrackID: "S1", FontFamily: &family}})
	if len(blockers) != 0 || next.Tracks[0].FontFamily != family || doc.Tracks[0].FontFamily != "" {
		t.Fatal(blockers, next)
	}
	data, _ := json.Marshal(next)
	var reopened timelineDoc
	if err := json.Unmarshal(data, &reopened); err != nil {
		t.Fatal(err)
	}
	if reopened.Tracks[0].FontFamily != family || subtitleCuesFromTimeline(reopened)[0].FontFamily != family {
		t.Fatal("caption font lost")
	}
	for _, lock := range []string{"track", "clip"} {
		locked := timelineEditCopy(doc)
		if lock == "track" {
			locked.Tracks[0].Locked = true
		} else {
			locked.Tracks[0].Clips[0].Locked = true
		}
		result, issues := applyTimelineCommands(locked, []timelineCommand{{Op: "set_track_font", TrackID: "S1", FontFamily: &family}})
		if len(issues) == 0 || !reflect.DeepEqual(result, locked) {
			t.Fatalf("%s lock lost: %v", lock, issues)
		}
	}
	bad := "Arial,Injection"
	result, issues := applyTimelineCommands(doc, []timelineCommand{{Op: "set_track_font", TrackID: "S1", FontFamily: &family}, {Op: "set_track_font", TrackID: "S1", FontFamily: &bad}})
	if len(issues) == 0 || !reflect.DeepEqual(result, doc) {
		t.Fatal("font batch was not atomic")
	}
	reset := ""
	result, issues = applyTimelineCommands(next, []timelineCommand{{Op: "set_track_font", TrackID: "S1", FontFamily: &reset}})
	if len(issues) != 0 || result.Tracks[0].FontFamily != "" {
		t.Fatal("default font reset failed")
	}
}

func TestTitleAndCaptionASSKeepResolvedSelectedFont(t *testing.T) {
	fonts := installedTimelineFonts()
	if resolveTimelineFontIn("", fonts) == "" {
		t.Skip("no installed catalog fonts")
	}
	family := resolveTimelineFont("SimHei")
	doc := textFixture()
	doc.Tracks[0].FontFamily = "SimHei"
	doc.Tracks = append(doc.Tracks, timelineTrack{ID: "TXT1", Kind: "subtitle", Role: "text", Clips: []timelineClip{{ID: "title", TrackID: "TXT1", DurationFrames: 30, Text: "字体 TEXT", TextStyle: &timelineTextStyle{FontFamily: "SimHei"}}}})
	for _, ass := range []string{timelineTitleASS(doc), defaultCaptionASS(subtitleCuesFromTimeline(doc), 1080, 1920)} {
		if !strings.Contains(ass, `\fn`+family+`\pos`) {
			t.Fatal("selected font not used", ass)
		}
	}
	doc.Tracks[0].Clips[0].TextStyle = &timelineTextStyle{FontFamily: "Not installed"}
	if got := subtitleCuesFromTimeline(doc)[0].FontFamily; got != "Not installed" {
		t.Fatal("missing original family request overwritten", got)
	}
	ass := defaultCaptionASS(subtitleCuesFromTimeline(doc), 1080, 1920)
	if strings.Contains(ass, `\fnNot installed`) || !strings.Contains(ass, `\fn`+resolveTimelineFont("")+`\pos`) {
		t.Fatal("missing font fallback differs", ass)
	}
}
