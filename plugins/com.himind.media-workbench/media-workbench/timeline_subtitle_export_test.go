package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTimelineSubtitleExportWritesWorkspaceSRTWithoutChangingTimeline(t *testing.T) {
	root := t.TempDir()
	doc := timelineDoc{
		Schema:         "himind.timeline.v1",
		Revision:       17,
		Timebase:       timelineTimebase{Num: 30000, Den: 1001},
		DurationFrames: 1000,
		Tracks: []timelineTrack{
			{ID: "S1", Kind: "subtitle", Role: "caption", Clips: []timelineClip{{ID: "one", TrackID: "S1", StartFrame: 1, DurationFrames: 30, Text: "第一行\n第二行"}}},
			{ID: "S2", Kind: "subtitle", Role: "caption", Clips: []timelineClip{{ID: "two", TrackID: "S2", StartFrame: 2, DurationFrames: 8, Text: "重叠字幕"}}},
			{ID: "S3", Kind: "subtitle", Role: "caption", Muted: true, Clips: []timelineClip{{ID: "muted", TrackID: "S3", StartFrame: 40, DurationFrames: 10, Text: "静音字幕"}}},
			{ID: "TXT1", Kind: "subtitle", Role: "text", Clips: []timelineClip{{ID: "title", TrackID: "TXT1", StartFrame: 0, DurationFrames: 30, Text: "画面标题"}}},
		},
	}
	before := doc
	value, rpcErr := timelineSubtitleExportCapability(requestInput{WorkspaceRoot: root, Timeline: doc})
	if rpcErr != nil {
		t.Fatal(rpcErr.Message)
	}
	result := value.(map[string]any)
	if result["state"] != "ready" || result["cue_count"] != 2 {
		t.Fatalf("unexpected export result: %#v", result)
	}
	path := filepath.Join(root, filepath.FromSlash(result["path"].(string)))
	relative, err := filepath.Rel(root, path)
	if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		t.Fatalf("export escaped workspace: %s (%v)", path, err)
	}
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	want := "1\n00:00:00,033 --> 00:00:01,034\n第一行\n第二行\n\n2\n00:00:00,067 --> 00:00:00,334\n重叠字幕\n\n"
	if string(content) != want {
		t.Fatalf("unexpected SRT content:\n%s", content)
	}
	if int64(len(content)) != result["size"].(int64) {
		t.Fatalf("reported size does not match file: result=%v actual=%d", result["size"], len(content))
	}
	if doc.Revision != before.Revision || len(doc.Tracks) != len(before.Tracks) || doc.Tracks[0].Clips[0].Text != before.Tracks[0].Clips[0].Text {
		t.Fatal("export mutated the input timeline")
	}
}

func TestTimelineSubtitleExportRejectsEmptyAndOversizedSRT(t *testing.T) {
	root := t.TempDir()
	_, rpcErr := timelineSubtitleExportCapability(requestInput{WorkspaceRoot: root, Timeline: timelineDoc{}})
	if rpcErr == nil || rpcErr.Code != -32602 {
		t.Fatalf("expected empty subtitle input to be rejected, got %#v", rpcErr)
	}
	doc := timelineDoc{
		Timebase: timelineTimebase{Num: 30, Den: 1},
		Tracks:   []timelineTrack{{ID: "S1", Kind: "subtitle", Role: "caption", Clips: []timelineClip{{ID: "large", TrackID: "S1", StartFrame: 0, DurationFrames: 30, Text: strings.Repeat("x", maxSubtitleSRTExportBytes)}}}},
	}
	_, rpcErr = timelineSubtitleExportCapability(requestInput{WorkspaceRoot: root, Timeline: doc})
	if rpcErr == nil || rpcErr.Code != -32602 {
		t.Fatalf("expected oversized SRT to be rejected, got %#v", rpcErr)
	}
}

func TestTimelineSubtitleExportRejectsWhitespaceOnlyLinesBeforeWriting(t *testing.T) {
	for name, text := range map[string]string{
		"empty":         "第一行\n\n第二行",
		"spaces":        "第一行\n   \n第二行",
		"tab":           "第一行\n\t\n第二行",
		"mixed":         "第一行\n \t \n第二行",
		"crlf":          "第一行\r\n \t \r\n第二行",
		"cr":            "第一行\r \r第二行",
		"unicode-space": "第一行\n\u00a0\n第二行",
	} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			doc := timelineDoc{Timebase: timelineTimebase{Num: 30, Den: 1}, Tracks: []timelineTrack{{ID: "S1", Kind: "subtitle", Role: "caption", Clips: []timelineClip{{ID: "one", TrackID: "S1", DurationFrames: 30, Text: text}}}}}
			_, rpcErr := timelineSubtitleExportCapability(requestInput{WorkspaceRoot: root, Timeline: doc})
			if rpcErr == nil || rpcErr.Code != -32602 || !strings.Contains(rpcErr.Message, "blank line that SRT cannot preserve") {
				t.Fatalf("SRT paragraph separator was accepted: %#v", rpcErr)
			}
			if _, err := os.Stat(filepath.Join(root, ".himind-media")); !os.IsNotExist(err) {
				t.Fatalf("rejected export must not create directories or files: %v", err)
			}
			if doc.Tracks[0].Clips[0].Text != text {
				t.Fatal("validation changed the source caption")
			}
		})
	}
}

func TestTimelineSubtitleExportKeepsNonemptyIndentedLines(t *testing.T) {
	for _, test := range []struct{ text, want string }{
		{"第一行\n  第二行", "第一行\n  第二行"},
		{"第一行\r\n\t第二行", "第一行\n\t第二行"},
	} {
		root := t.TempDir()
		doc := timelineDoc{Timebase: timelineTimebase{Num: 30, Den: 1}, Tracks: []timelineTrack{{ID: "S1", Kind: "subtitle", Role: "caption", Clips: []timelineClip{{ID: "one", TrackID: "S1", DurationFrames: 30, Text: test.text}}}}}
		value, rpcErr := timelineSubtitleExportCapability(requestInput{WorkspaceRoot: root, Timeline: doc})
		if rpcErr != nil {
			t.Fatal(rpcErr.Message)
		}
		content, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(value.(map[string]any)["path"].(string))))
		if err != nil || string(content) != "1\n00:00:00,000 --> 00:00:01,000\n"+test.want+"\n\n" {
			t.Fatalf("nonempty multiline text changed: %q (%v)", content, err)
		}
	}
}
