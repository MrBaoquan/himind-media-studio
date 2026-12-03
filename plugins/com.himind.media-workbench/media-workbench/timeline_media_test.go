package main

import (
	"encoding/json"
	"testing"
)

func TestTimelineMediaRefFromProbeKeepsMixedStreamDurationsSeparate(t *testing.T) {
	probe := ffprobeOutput{
		Streams: []ffprobeStream{
			{CodecType: "video", Width: 1920, Height: 1080, RFrameRate: "25/1", Duration: "8.0"},
			{CodecType: "audio", SampleRate: "48000", Channels: 2, Duration: "9.0"},
		},
	}
	probe.Format.Duration = "10.0"

	media := timelineMediaRefFromProbe("mixed", "media/mixed.mp4", probe)
	if media.Kind != "video" || media.VideoDurationSeconds != 8 || media.AudioDurationSeconds != 9 {
		t.Fatalf("stream durations were not kept independently: %+v", media)
	}
	if media.DurationFrames != 250 {
		t.Fatalf("container duration/frame rate compatibility changed: duration_frames=%d, want 250", media.DurationFrames)
	}
}

func TestTimelineMediaRefFromProbeDoesNotBorrowMixedStreamDuration(t *testing.T) {
	probe := ffprobeOutput{
		Streams: []ffprobeStream{
			{CodecType: "video", RFrameRate: "30/1"},
			{CodecType: "audio", Duration: "7.0"},
		},
	}
	probe.Format.Duration = "9.0"

	media := timelineMediaRefFromProbe("mixed", "media/mixed.mp4", probe)
	if media.VideoDurationSeconds != 0 || media.AudioDurationSeconds != 7 {
		t.Fatalf("missing video stream duration must remain unknown: %+v", media)
	}
}

func TestTimelineMediaRefFromProbeUsesContainerDurationForSingleStream(t *testing.T) {
	for _, test := range []struct {
		name      string
		stream    ffprobeStream
		wantVideo float64
		wantAudio float64
	}{
		{name: "video", stream: ffprobeStream{CodecType: "video", RFrameRate: "24/1"}, wantVideo: 5},
		{name: "audio", stream: ffprobeStream{CodecType: "audio"}, wantAudio: 5},
	} {
		t.Run(test.name, func(t *testing.T) {
			probe := ffprobeOutput{Streams: []ffprobeStream{test.stream}}
			probe.Format.Duration = "5.0"
			media := timelineMediaRefFromProbe(test.name, "media/source", probe)
			if media.VideoDurationSeconds != test.wantVideo || media.AudioDurationSeconds != test.wantAudio {
				t.Fatalf("unexpected single-stream duration fallback: %+v", media)
			}
		})
	}
}

func TestTimelineMediaDurationFieldsRoundTripAndRemainOptional(t *testing.T) {
	media := timelineMediaRef{ID: "m1", Kind: "video", URI: "media/a.mp4", VideoDurationSeconds: 8.25, AudioDurationSeconds: 8.5}
	encoded, err := json.Marshal(media)
	if err != nil {
		t.Fatal(err)
	}
	var decoded timelineMediaRef
	if err := json.Unmarshal(encoded, &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded.VideoDurationSeconds != media.VideoDurationSeconds || decoded.AudioDurationSeconds != media.AudioDurationSeconds {
		t.Fatalf("duration fields did not round-trip: %+v", decoded)
	}

	var legacy timelineMediaRef
	if err := json.Unmarshal([]byte(`{"id":"legacy","kind":"video","uri":"media/old.mp4","duration_frames":100}`), &legacy); err != nil {
		t.Fatal(err)
	}
	if legacy.VideoDurationSeconds != 0 || legacy.AudioDurationSeconds != 0 {
		t.Fatalf("legacy media must keep duration metadata unknown: %+v", legacy)
	}
}
