package main

import (
	"encoding/binary"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func transcriptionFixture() timelineDoc {
	return timelineDoc{Schema: "himind.timeline.v1", Revision: 3, Timebase: timelineTimebase{Num: 30, Den: 1}, DurationFrames: 150, Canvas: timelineCanvas{Width: 640, Height: 360}, Tracks: []timelineTrack{{ID: "A1", Kind: "audio", Clips: []timelineClip{{ID: "voice", TrackID: "A1", MediaID: "sound", StartFrame: 60, DurationFrames: 30, SourceInFrame: 30, SourceOutFrame: 60, Speed: 1}}}}}
}

func transcriptionSource(doc timelineDoc) timelineTranscriptionSource {
	return timelineTranscriptionSource{Schema: "himind.timeline.transcription-source.v1", TimelineSHA256: transcriptionTimelineHash(doc), TimelineRevision: doc.Revision, StartFrame: 60, DurationFrames: 30, SampleRate: 16000}
}

func TestTranscriptionRejectsInvalidSourcesAndHonorsSoloMute(t *testing.T) {
	doc := transcriptionFixture()
	before := timelineEditCopy(doc)
	for _, request := range []timelineTranscriptionInput{{Scope: "clip", TrackID: "A1", ClipID: "missing"}, {Scope: "range", StartFrame: -1, EndFrame: 30}, {Scope: "range", StartFrame: 30, EndFrame: 30}, {Scope: "range", EndFrame: 151}, {Scope: "range", EndFrame: 30}, {Scope: "unrecognized"}} {
		if _, _, _, err := transcriptionAudioSelection(doc, request); err == nil {
			t.Fatal("invalid or empty source accepted", request)
		}
	}
	muted := timelineEditCopy(doc)
	muted.Tracks[0].Muted = true
	if _, _, _, err := transcriptionAudioSelection(muted, timelineTranscriptionInput{Scope: "track", TrackID: "A1"}); err == nil {
		t.Fatal("muted track transcribed")
	}
	muted.Tracks[0].Solo = true
	if _, _, _, err := transcriptionAudioSelection(muted, timelineTranscriptionInput{Scope: "track", TrackID: "A1"}); err != nil {
		t.Fatal("solo must match program audio", err)
	}
	long := timelineEditCopy(doc)
	long.DurationFrames = 18001
	if _, _, _, err := transcriptionAudioSelection(long, timelineTranscriptionInput{Scope: "track", TrackID: "A1"}); err == nil {
		t.Fatal("overlong upload accepted")
	}
	if !reflect.DeepEqual(doc, before) {
		t.Fatal("source selection mutated caller")
	}
}

func TestTranscriptionUsesOnlyTrueTimestampsAndRejectsStaleSource(t *testing.T) {
	doc := transcriptionFixture()
	source := transcriptionSource(doc)
	segment := func(start, end float64, text string) any {
		return map[string]any{"start": start, "end": end, "text": text}
	}
	preview, err := transcriptionCues(doc, source, map[string]any{"state": "ready", "segments": []any{segment(.5, 2, "歌词后半句"), segment(0, .5, "对白前半句"), segment(2, 3, "范围之外")}})
	if err != nil {
		t.Fatal(err)
	}
	cues := preview["cues"].([]subtitleCue)
	if !reflect.DeepEqual(cues, []subtitleCue{{Start: 2, End: 2.5, Text: "对白前半句"}, {Start: 2.5, End: 3, Text: "歌词后半句"}}) || preview["clipped_count"] != 1 || preview["skipped_count"] != 1 {
		t.Fatal(preview)
	}
	for _, speed := range []float64{.5, 2} {
		changed := timelineEditCopy(doc)
		changed.Tracks[0].Clips[0].Speed = speed
		if _, err := transcriptionCues(changed, source, map[string]any{"segments": []any{segment(0, .5, "旧结果")}}); err == nil {
			t.Fatal("stale source accepted")
		}
		mapped, err := transcriptionCues(changed, transcriptionSource(changed), map[string]any{"segments": []any{segment(0, .5, "节目时间")}})
		if err != nil || mapped["cues"].([]subtitleCue)[0].End != 2.5 {
			t.Fatal("speed applied twice", mapped, err)
		}
	}
	for _, input := range []map[string]any{{"text": "没有时间码的对白"}, {"text": "只有歌词文字"}, {}} {
		preview, err := transcriptionCues(doc, source, input)
		if err != nil || preview["can_apply"] != false || len(preview["cues"].([]subtitleCue)) != 0 {
			t.Fatal("untimed text fabricated as cues", preview, err)
		}
	}
	preview, err = transcriptionCues(doc, source, map[string]any{"speaker_turns": []any{segment(.1, .4, "真实声段")}})
	if err != nil || preview["timing_source"] != "provider_speaker_turns" {
		t.Fatal(preview, err)
	}
	for _, raw := range []any{segment(-1, 1, "负时码"), segment(0, 0, "零长"), segment(1, .5, "倒置"), segment(0, .5, " "), map[string]any{"text": "无时间"}, map[string]any{"start": "0", "end": 1, "text": "类型错误"}, segment(math.NaN(), 1, "非数"), segment(0, math.Inf(1), "无限")} {
		if _, err := transcriptionCues(doc, source, map[string]any{"segments": []any{segment(0, .5, "有效前项"), raw}}); err == nil {
			t.Fatal("malformed batch accepted", raw)
		}
	}
	fractional := timelineEditCopy(doc)
	fractional.Timebase = timelineTimebase{Num: 30000, Den: 1001}
	mapped, err := transcriptionCues(fractional, transcriptionSource(fractional), map[string]any{"segments": []any{segment(0, .00001, "不足帧"), segment(0, .5, "有理帧率")}})
	if err != nil || mapped["skipped_count"] != 1 || len(mapped["cues"].([]subtitleCue)) != 1 {
		t.Fatal(mapped, err)
	}
}

func TestTranscriptionRealAudioCropSpeedRangeAndReceiptIntegrity(t *testing.T) {
	if _, err := toolPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not installed")
	}
	root := t.TempDir()
	sourcePath := filepath.Join(root, "source.wav")
	command := exec.Command("ffmpeg", "-hide_banner", "-loglevel", "error", "-f", "lavfi", "-i", "anullsrc=r=48000:cl=mono:d=1", "-f", "lavfi", "-i", "sine=frequency=1000:sample_rate=48000:duration=3", "-filter_complex", "[0:a][1:a]concat=n=2:v=0:a=1[a]", "-map", "[a]", sourcePath)
	if data, err := command.CombinedOutput(); err != nil {
		t.Fatal(err, string(data))
	}
	for _, speed := range []float64{.5, 1, 2} {
		doc := transcriptionFixture()
		doc.Tracks[0].Clips[0].Speed = speed
		doc.Tracks[0].Clips[0].SourceOutFrame = 30 + int(30*speed)
		for _, scope := range []string{"clip", "track", "range"} {
			in := requestInput{WorkspaceRoot: root, Timeline: doc, MediaPaths: map[string]string{"sound": "source.wav"}, Transcription: &timelineTranscriptionInput{Scope: scope, TrackID: "A1", ClipID: "voice", StartFrame: 75, EndFrame: 90}}
			value, rpcErr := timelineTranscriptionPrepareCapability(in)
			if rpcErr != nil {
				t.Fatal(rpcErr)
			}
			result := value.(map[string]any)
			receipt := result["source"].(timelineTranscriptionSource)
			data, err := exec.Command("ffmpeg", "-v", "error", "-i", result["file"].(string), "-f", "f32le", "-ac", "1", "-ar", "16000", "pipe:1").Output()
			if err != nil {
				t.Fatal(err)
			}
			want := 16000
			offset := 0
			if scope == "track" {
				want = 80000
				offset = 2 * 16000
			}
			if scope == "range" {
				want = 8000
			}
			if len(data)/4 != want {
				t.Fatalf("%s speed %g duration: %d != %d", scope, speed, len(data)/4, want)
			}
			if scope == "track" {
				for i := 0; i < 16000; i++ {
					if math.Abs(float64(math.Float32frombits(binary.LittleEndian.Uint32(data[4*i:])))) > .0001 {
						t.Fatal("leading programme silence was lost")
					}
				}
			}
			energy := 0.0
			for i := offset + 1600; i < offset+3200; i++ {
				x := float64(math.Float32frombits(binary.LittleEndian.Uint32(data[4*i:])))
				energy += x * x
			}
			if math.Sqrt(energy/1600) < .03 {
				first, last := -1, -1
				for i := 0; i < len(data)/4; i++ {
					x := math.Float32frombits(binary.LittleEndian.Uint32(data[4*i:]))
					if math.Abs(float64(x)) > .03 {
						if first < 0 {
							first = i
						}
						last = i
					}
				}
				t.Fatal("expected cropped source tone, got silence", scope, speed, "first/last audible sample", first, last, "receipt", receipt)
			}
			if result["provider_called"] != false || result["timeline_modified"] != false {
				t.Fatal(result)
			}
			previewInput := in
			previewInput.Transcription = &timelineTranscriptionInput{Source: &receipt, ProviderResult: map[string]any{"segments": []any{map[string]any{"start": float64(0), "end": .25, "text": "测试时间码"}}}}
			if _, err := timelineTranscriptionPreviewCapability(previewInput); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(result["file"].(string), []byte("changed"), 0600); err != nil {
				t.Fatal(err)
			}
			if _, err := timelineTranscriptionPreviewCapability(previewInput); err == nil || !strings.Contains(err.Message, "已改变") {
				t.Fatal("changed source accepted", err)
			}
		}
	}
}
