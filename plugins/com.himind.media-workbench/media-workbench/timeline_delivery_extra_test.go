package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestComplementSilenceRanges(t *testing.T) {
	spans := complementRanges([]silenceRange{{Start: 1, End: 2, Duration: 1}, {Start: 4, End: 5, Duration: 1}}, 6, 0.1, 0.35)
	if len(spans) != 3 {
		t.Fatalf("spans=%+v", spans)
	}
	if spans[0].Start != 0 || spans[0].End != 0.9 || spans[1].Start != 2.1 || spans[1].End != 3.9 || spans[2].Start != 5.1 {
		t.Fatalf("unexpected spans=%+v", spans)
	}
}

func TestFormatTimecode(t *testing.T) {
	if got := formatTimecode(65*30+12, 30); got != "00:01:05:12" {
		t.Fatalf("timecode=%s", got)
	}
}

func TestTimelineCommentsRoundTrip(t *testing.T) {
	root := t.TempDir()
	items := []timelineComment{{ID: "c1", ProjectID: "p1", Frame: 30, Timecode: "00:00:01:00", Text: "check", Status: "open", CreatedAt: "now"}}
	if err := saveTimelineComments(root, "p1", items); err != nil {
		t.Fatal(err)
	}
	loaded := loadTimelineComments(root, "p1")
	if len(loaded) != 1 || loaded[0].Text != "check" {
		t.Fatalf("loaded=%+v", loaded)
	}
}

func TestColorKeyframeExpr(t *testing.T) {
	keyframes := []timelineColorKeyframe{{Frame: 0, Brightness: -0.04}, {Frame: 30, Brightness: 0.08}, {Frame: 60, Brightness: -0.04}}
	expr := colorKeyframeExpr(keyframes, 30, 1, "brightness")
	if expr == "" || expr == "0" {
		t.Fatalf("empty expr")
	}
	if !strings.Contains(expr, "if(lt(t") {
		t.Fatalf("expr=%s", expr)
	}
}

func TestColorKeyframeHoldAndLegacyDuplicatePixels(t *testing.T) {
	if _, err := toolPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not installed")
	}
	// The first key is one second in, with an older duplicate at that frame.
	// Samples before it must hold .1; the later .3 key must still affect pixels.
	keys := []timelineColorKeyframe{{Frame: 30, Brightness: -.2}, {Frame: 30, Brightness: .1}, {Frame: 90, Brightness: .3}}
	expr := colorKeyframeExpr(keys, 30, 1, "brightness")
	filter := fmt.Sprintf("eq=eval=frame:brightness='%s',format=gray", expr)
	cmd := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "color=gray:s=16x16:r=30:d=4", "-vf", filter, "-f", "rawvideo", "-pix_fmt", "gray", "-")
	output, err := cmd.Output()
	if err != nil || len(output) != 120*16*16 {
		t.Fatalf("color samples: %v bytes=%d", err, len(output))
	}
	sample := func(frame int) int { return int(output[frame*16*16]) }
	if sample(0) != sample(20) || sample(0) != sample(30) {
		t.Fatalf("first key does not hold: %d %d %d", sample(0), sample(20), sample(30))
	}
	if sample(60) <= sample(30)+15 || sample(90) <= sample(60)+15 || sample(90) != sample(110) {
		t.Fatalf("later interpolation/hold lost: %d %d %d %d", sample(30), sample(60), sample(90), sample(110))
	}
	if len(keys) != 3 || keys[0].Brightness != -.2 {
		t.Fatal("render mutated original project keys")
	}
}

func TestSubtitleQAFindsTimingAndSafeAreaProblems(t *testing.T) {
	doc := timelineDoc{Schema: "himind.timeline.v1", Timebase: timelineTimebase{Num: 30, Den: 1}, DurationFrames: 300, Tracks: []timelineTrack{{ID: "S1", Kind: "subtitle", Clips: []timelineClip{{ID: "s1", TrackID: "S1", StartFrame: 10, DurationFrames: 100, Text: "这是一条明显超过安全区宽度并且需要重新拆分的超长字幕文本内容用于验证检测"}, {ID: "s2", TrackID: "S1", StartFrame: 50, DurationFrames: 100, Text: "重叠"}}}}}
	issues, warnings, checks := evaluateSubtitleTracks(doc)
	if len(issues) == 0 || len(warnings) == 0 {
		t.Fatalf("expected subtitle issues and warnings: issues=%v warnings=%v checks=%v", issues, warnings, checks)
	}
	if checks[0]["status"] != "failed" {
		t.Fatalf("expected failed safe-area check: %#v", checks)
	}
}

func TestTimelineMediaSpecEvaluationReportsLowResolutionAndFrameRateMismatch(t *testing.T) {
	if _, err := toolPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not installed")
	}
	root := t.TempDir()
	path := filepath.Join(root, "source.mp4")
	cmd := exec.Command("ffmpeg", "-hide_banner", "-loglevel", "error", "-f", "lavfi", "-i", "color=c=red:s=160x90:d=1:r=10", "-pix_fmt", "yuv420p", "-y", path)
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("fixture: %v: %s", err, output)
	}
	doc := timelineDoc{
		Schema: "himind.timeline.v1", Timebase: timelineTimebase{Num: 30, Den: 1},
		DurationFrames: 30, Canvas: timelineCanvas{Width: 1080, Height: 1920},
		Tracks: []timelineTrack{{ID: "V1", Kind: "video", Clips: []timelineClip{{
			ID: "clip-1", MediaID: "media-1", TrackID: "V1", DurationFrames: 30, SourceOutFrame: 30,
		}}}},
	}
	result := timelineQAEvaluation(root, requestInput{
		Timeline: doc, MediaPaths: map[string]string{"media-1": "source.mp4"}, DeliveryPreset: "douyin",
	})
	check := result["checks"].([]map[string]any)
	mediaSpecs := map[string]any(nil)
	for _, item := range check {
		if item["id"] == "media_specs" {
			mediaSpecs = item
		}
	}
	if mediaSpecs == nil || mediaSpecs["status"] != "warning" {
		t.Fatalf("expected media_specs warning, got %#v", mediaSpecs)
	}
	items := mediaSpecs["items"].([]map[string]any)
	if len(items) != 1 || items[0]["width"] != 160 || items[0]["height"] != 90 {
		t.Fatalf("unexpected media spec: %#v", items)
	}
	codes := items[0]["codes"].([]string)
	if !stringSliceContains(codes, "MEDIA_BELOW_TARGET_RESOLUTION") || !stringSliceContains(codes, "MEDIA_FPS_MISMATCH") {
		t.Fatalf("expected resolution and fps findings, got %v", codes)
	}
	if result["passed"] != true || result["quality_state"] != "attention" {
		t.Fatalf("quality findings should be visible without blocking export: %#v", result)
	}
}

func TestTimelineMediaSpecsUseRotatedDisplayAndPerClipFit(t *testing.T) {
	ffmpeg, err := toolPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg not installed")
	}
	root := t.TempDir()
	for _, args := range [][]string{
		{"-f", "lavfi", "-i", "color=red:s=192x108:d=1:r=30", "-pix_fmt", "yuv420p", "horizontal.mp4"},
		{"-display_rotation", "-90", "-i", "horizontal.mp4", "-c", "copy", "rotated.mp4"},
	} {
		cmd := exec.Command(ffmpeg, append([]string{"-v", "error"}, args...)...)
		cmd.Dir = root
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("fixture: %v: %s", err, out)
		}
	}
	clip := func(id, media string, start int, transform *timelineTransform) timelineClip {
		return timelineClip{ID: id, MediaID: media, TrackID: "V1", StartFrame: start, DurationFrames: 10, SourceOutFrame: 10, Transform: transform}
	}
	doc := timelineDoc{Timebase: timelineTimebase{Num: 30, Den: 1}, Canvas: timelineCanvas{Width: 108, Height: 192},
		Tracks: []timelineTrack{{ID: "V1", Kind: "video", Clips: []timelineClip{
			clip("vertical", "rotated", 0, nil),
			clip("fit", "horizontal", 10, &timelineTransform{Fit: "contain"}),
			clip("fill", "horizontal", 20, nil),
		}}}}
	check, blockers, _ := timelineMediaSpecEvaluation(root, requestInput{Timeline: doc,
		MediaPaths: map[string]string{"rotated": "rotated.mp4", "horizontal": "horizontal.mp4"}})
	items := check["items"].([]map[string]any)
	if len(blockers) != 0 || len(items) != 3 {
		t.Fatalf("specs: %v; %v", blockers, items)
	}
	rotated := items[0]
	if rotated["width"] != 108 || rotated["height"] != 192 || rotated["coded_width"] != 192 ||
		rotated["rotation"] != -90 || rotated["scale"] != 1.0 || len(rotated["codes"].([]string)) != 0 {
		t.Fatalf("rotated source should match the vertical canvas: %v", rotated)
	}
	if stringSliceContains(items[1]["codes"].([]string), "MEDIA_BELOW_TARGET_RESOLUTION") ||
		!stringSliceContains(items[2]["codes"].([]string), "MEDIA_BELOW_TARGET_RESOLUTION") {
		t.Fatalf("contain and cover of the same source need different scale warnings: %v", items)
	}
	if width, height := proxySourceDimensions(filepath.Join(root, "rotated.mp4")); width != 108 || height != 192 {
		t.Fatalf("proxy framing must receive the original display size: %d×%d", width, height)
	}
}

func TestTimelineMediaSpecEvaluationHoldsStillImageForClipDuration(t *testing.T) {
	ffmpeg, err := toolPath("ffmpeg")
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	path := filepath.Join(root, "source.jpg")
	cmd := exec.Command(ffmpeg, "-v", "error", "-f", "lavfi", "-i", "color=c=blue:s=108x240", "-frames:v", "1", "-y", path)
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("fixture: %v: %s", err, output)
	}
	doc := timelineDoc{
		Schema: "himind.timeline.v1", Timebase: timelineTimebase{Num: 30, Den: 1},
		DurationFrames: 90, Canvas: timelineCanvas{Width: 108, Height: 192},
		Tracks: []timelineTrack{{ID: "V1", Kind: "video", Clips: []timelineClip{{
			ID: "still", MediaID: "photo", TrackID: "V1", DurationFrames: 90, SourceOutFrame: 90,
		}}}},
	}
	check, blockers, warnings := timelineMediaSpecEvaluation(root, requestInput{Timeline: doc, MediaPaths: map[string]string{"photo": "source.jpg"}})
	items := check["items"].([]map[string]any)
	if len(items) != 1 || items[0]["kind"] != "image" || len(blockers) != 0 {
		t.Fatalf("still image must remain usable for three seconds: items=%v blockers=%v", items, blockers)
	}
	if !stringSliceContains(warnings, "MEDIA_ASPECT_RATIO_MISMATCH: photo") {
		t.Fatalf("image framing warning must remain visible: %v", warnings)
	}
}

func TestTimelineMediaSpecEvaluationBlocksSourceRangeBeyondFile(t *testing.T) {
	if _, err := toolPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not installed")
	}
	root := t.TempDir()
	path := filepath.Join(root, "source.mp4")
	cmd := exec.Command("ffmpeg", "-hide_banner", "-loglevel", "error", "-f", "lavfi", "-i", "color=c=blue:s=160x90:d=1:r=10", "-pix_fmt", "yuv420p", "-y", path)
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("fixture: %v: %s", err, output)
	}
	doc := timelineDoc{
		Schema: "himind.timeline.v1", Timebase: timelineTimebase{Num: 10, Den: 1},
		DurationFrames: 20, Canvas: timelineCanvas{Width: 160, Height: 90},
		Tracks: []timelineTrack{{ID: "V1", Kind: "video", Clips: []timelineClip{{
			ID: "clip-1", MediaID: "media-1", TrackID: "V1", DurationFrames: 20, SourceOutFrame: 20,
		}}}},
	}
	result := timelineQAEvaluation(root, requestInput{Timeline: doc, MediaPaths: map[string]string{"media-1": "source.mp4"}})
	if result["passed"] != false || result["quality_state"] != "blocked" {
		t.Fatalf("expected source-range block: %#v", result)
	}
	if !stringSliceContains(result["blockers"].([]string), "MEDIA_SOURCE_RANGE_EXCEEDS_DURATION: media-1") {
		t.Fatalf("expected source-range blocker: %#v", result["blockers"])
	}
}
func TestTimelineSyncCheckIgnoresSourceRightsWarnings(t *testing.T) {
	commercialUse := false
	makeDoc := func(gap bool) timelineDoc {
		clips := []timelineClip{{ID: "clip-1", MediaID: "media-1", TrackID: "V1", DurationFrames: 300, SourceOutFrame: 300}}
		if gap {
			clips = []timelineClip{
				{ID: "clip-1", MediaID: "media-1", TrackID: "V1", DurationFrames: 100, SourceOutFrame: 100},
				{ID: "clip-2", MediaID: "media-1", TrackID: "V1", StartFrame: 110, DurationFrames: 190, SourceInFrame: 110, SourceOutFrame: 300},
			}
		}
		return timelineDoc{
			Schema: "himind.timeline.v1", Timebase: timelineTimebase{Num: 30, Den: 1},
			DurationFrames: 300, Canvas: timelineCanvas{Width: 1080, Height: 1920},
			Tracks: []timelineTrack{{ID: "V1", Kind: "video", Clips: clips}},
			Media:  []timelineMediaRef{{ID: "media-1", Kind: "video", SourceManifestRef: "source-1", RightsStatus: "verified", CommercialUse: &commercialUse}},
		}
	}
	runQA := func(doc timelineDoc) map[string]any {
		root := t.TempDir()
		if err := os.WriteFile(filepath.Join(root, "source.mp4"), []byte("fixture"), 0600); err != nil {
			t.Fatal(err)
		}
		return timelineQAEvaluation(root, requestInput{Timeline: doc, MediaPaths: map[string]string{"media-1": "source.mp4"}})
	}
	status := func(result map[string]any, id string) string {
		for _, check := range result["checks"].([]map[string]any) {
			if check["id"] == id {
				return check["status"].(string)
			}
		}
		t.Fatalf("missing %q check: %#v", id, result["checks"])
		return ""
	}
	continuous := runQA(makeDoc(false))
	if status(continuous, "source_rights") != "warning" || status(continuous, "sync") != "passed" {
		t.Fatalf("source-rights warning leaked into sync status: %#v", continuous["checks"])
	}
	if continuous["passed"] != true {
		t.Fatalf("non-blocking source-rights warning should not block QA: %#v", continuous)
	}
	withGap := runQA(makeDoc(true))
	if status(withGap, "sync") != "failed" {
		t.Fatalf("track gap should fail sync check: %#v", withGap["checks"])
	}
}
