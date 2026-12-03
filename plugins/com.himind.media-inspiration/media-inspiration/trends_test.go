package main

import (
	"context"
	"encoding/json"
	"testing"
	"time"
)

func hotFixture(t *testing.T, at, words string) TrendSnapshot {
	t.Helper()
	data := []byte(`{"status_code":0,"active_time":"` + at + `","word_list":` + words + `}`)
	snap, err := parseHotTopics(data, "travel", "2026-11-24T13:00:00Z")
	if err != nil {
		t.Fatal(err)
	}
	return snap
}

func TestHotTopicsKeepBoardTimeSeparateFromPublication(t *testing.T) {
	snap := hotFixture(t, "2026-11-24 20:30:00", `[{"word":"城市夜景","hot_value":123},{"word":"城市夜景"}]`)
	if len(snap.Entries) != 1 || snap.Entries[0].Item.PublishedAt != "" || snap.BoardUpdatedAt != "2026-11-24T12:30:00Z" {
		t.Fatalf("incorrect timestamp semantics: %#v", snap)
	}
	for _, at := range []string{"2026-11-20 20:00:00", "2026-11-24 22:00:00", "unknown"} {
		if _, err := parseHotTopics([]byte(`{"active_time":"`+at+`","word_list":[{"word":"x"}]}`), "travel", "2026-11-24T13:00:00Z"); err == nil {
			t.Fatalf("accepted invalid board time %s", at)
		}
	}
}

func TestHotSnapshotsCompareDistinctBoardsAndIsolateProfiles(t *testing.T) {
	s, _, _ := ideaFixture(t)
	one := hotFixture(t, "2026-11-24 20:00:00", `[{"word":"A"},{"word":"B"}]`)
	if _, err := saveTrendSnapshot(context.Background(), s, one); err != nil {
		t.Fatal(err)
	}
	one.ObservedAt = "2026-11-24T13:01:00Z"
	if _, err := saveTrendSnapshot(context.Background(), s, one); err != nil {
		t.Fatal(err)
	}
	all, _ := readTrendSnapshots(s, "travel", "topic")
	if len(all) != 1 {
		t.Fatal("same board created fake history")
	}
	two := hotFixture(t, "2026-11-24 20:30:00", `[{"word":"B"},{"word":"A"}]`)
	two.ObservedAt = "2026-11-24T13:02:00Z"
	if _, err := saveTrendSnapshot(context.Background(), s, two); err != nil {
		t.Fatal(err)
	}
	all, _ = readTrendSnapshots(s, "travel", "topic")
	if len(all) != 2 || all[0].Entries[0].RankChange == nil || *all[0].Entries[0].RankChange != 1 {
		t.Fatalf("rank comparison incorrect: %#v", all)
	}
	other, _ := readTrendSnapshots(s, "other", "topic")
	if len(other) != 0 {
		t.Fatal("profile leaked")
	}
}

func TestMusicSamplesRequireStableIdentityAndPreserveFavorites(t *testing.T) {
	s, _, _ := ideaFixture(t)
	s.put("profile", "travel", CreatorProfile{ID: "travel"})
	data := []byte(`{"items":[{"music":{"provider_id":"123456","source_url":"https://www.douyin.com/music/123456","title":"曲目"},"video_count":1,"videos":[{"source_url":"https://www.douyin.com/video/987654","title":"作品"}]}],"sample_size":5,"identified":1,"basis":"search_sample"}`)
	snap, err := parseTrendSample(data, "travel", "music", "夜景", nowUTC())
	if err != nil {
		t.Fatal(err)
	}
	if len(snap.Entries) != 1 || snap.SampleSize != 5 || snap.Entries[0].SampleCount != 1 {
		t.Fatal("sample scope lost")
	}
	if _, err = saveTrendSnapshot(context.Background(), s, snap); err != nil {
		t.Fatal(err)
	}
	id := snap.Entries[0].Item.ID
	if _, err = saveTrendMusic(s, input{ProfileID: "travel", ID: id, Saved: true}); err != nil {
		t.Fatal(err)
	}
	snap.ObservedAt = time.Now().Add(time.Second).UTC().Format(time.RFC3339Nano)
	if _, err = saveTrendSnapshot(context.Background(), s, snap); err != nil {
		t.Fatal(err)
	}
	value, err := listTrends(s, input{ProfileID: "travel", Kind: "music"})
	if err != nil {
		t.Fatal(err)
	}
	if !value.(map[string]any)["actions"].(map[string]any)[id].(trendMusicAction).Saved {
		t.Fatal("refresh lost favorite")
	}
	if _, err = saveTrendMusic(s, input{ProfileID: "other", ID: id, Saved: true}); err == nil {
		t.Fatal("cross-profile favorite accepted")
	}
	for _, bad := range []string{`{"error":"unavailable"}`, `{"items":null}`} {
		if _, err = parseTrendSample([]byte(bad), "travel", "music", "", nowUTC()); err == nil {
			t.Fatal("failure treated as empty success")
		}
	}
	bad, _ := parseTrendSample([]byte(`{"items":[{"source_url":"https://www.douyin.com/video/12345?redirect=1","title":"bad"}]}`), "travel", "video", "", nowUTC())
	if len(bad.Entries) != 0 {
		t.Fatal("unstable source URL accepted")
	}
	if _, err = captureTrend(context.Background(), s, input{ProfileID: "travel", Kind: "music", SampleStep: "FAIL", WorkflowContext: map[string]any{"steps": map[string]any{"FAIL": map[string]any{"error": "unavailable"}}}}); err != nil {
		t.Fatal(err)
	}
	all, _ := readTrendSnapshots(s, "travel", "music")
	if len(all) != 2 {
		t.Fatal("failure replaced successful samples")
	}
}

func TestFocusedHotspotDoesNotReplaceDailyDigest(t *testing.T) {
	s, snapshot, idea := ideaFixture(t)
	s.put("profile", "travel", snapshot.Profile)
	daily := archiveFixture(t, s, snapshot, idea)
	source := trendKey("travel", "topic")
	s.put("source", source, Source{ID: source, Enabled: true})
	s.put("subscription", "hot-sub", Subscription{ID: "hot-sub", ProfileID: "travel", SourceIDs: []string{source}, WindowDays: 2, Keywords: []string{"不匹配"}})
	item := SourceItem{ID: "hot-selected", SourceID: source, Kind: "topic", Title: "无关键词的显式选择", ObservedAt: nowUTC()}
	s.put("item", item.ID, item)
	v, err := prepareContext(context.Background(), s, input{ProfileID: "travel", ItemIDs: []string{item.ID}, Refresh: true})
	if err != nil {
		t.Fatal(err)
	}
	focused := v.(map[string]any)["context"].(ContextSnapshot)
	if focused.Scope != "focused" || focused.Profile.DailyLimit != 1 || len(focused.Items) != 1 {
		t.Fatal("focused selection not honored")
	}
	var persisted CreatorProfile
	s.get("profile", "travel", &persisted)
	if persisted.DailyLimit != 6 {
		t.Fatal("focused run changed daily quota")
	}
	idea.SourceRefs = []string{item.ID}
	idea.MusicRefs = []string{}
	idea.Title = "热点切入"
	archiveFixture(t, s, focused, idea)
	digests, err := listDigests(s, input{ProfileID: "travel"})
	if err != nil {
		t.Fatal(err)
	}
	encoded, _ := json.Marshal(digests)
	var result struct {
		Digests []DailyDigest `json:"digests"`
	}
	json.Unmarshal(encoded, &result)
	if len(result.Digests) != 1 || result.Digests[0].ID != daily.ID {
		t.Fatal("focused run displaced daily digest")
	}
	for _, change := range []func(){func() {
		item.ObservedAt = time.Now().Add(-72 * time.Hour).UTC().Format(time.RFC3339)
		s.put("item", item.ID, item)
	}, func() {
		item.ObservedAt = nowUTC()
		s.put("item", item.ID, item)
		s.put("source", source, Source{ID: source, Enabled: false})
	}} {
		change()
		if _, err = prepareContext(context.Background(), s, input{ProfileID: "travel", ItemIDs: []string{item.ID}}); err == nil {
			t.Fatal("expired/disabled focused source accepted")
		}
	}
}

func TestVideoActionsKeepSeparateReceiptsAndProfileOwnership(t *testing.T) {
	s, _, _ := ideaFixture(t)
	s.put("profile", "travel", CreatorProfile{ID: "travel"})
	s.put("profile", "other", CreatorProfile{ID: "other"})
	item := SourceItem{ID: "selected-video", SourceID: trendKey("travel", "video"), Kind: "video", URL: "https://www.douyin.com/video/123456789", Title: "视频"}
	s.put("item", item.ID, item)
	if _, err := saveTrendVideo(s, input{ProfileID: "travel", ID: item.ID, Saved: true}); err != nil {
		t.Fatal(err)
	}
	receipt := func(profile, mode, url, purpose string) (any, error) {
		return recordVideoReceipt(s, input{ProfileID: profile, ID: item.ID, Mode: mode, SampleStep: "RESULT", WorkflowContext: map[string]any{"steps": map[string]any{"RESULT": map[string]any{"job_id": "acq-12345678901234567890123456789012", "url": url, "purpose": purpose, "status": "completed", "files": []any{map[string]any{"library_item_id": "real-item"}}}}}})
	}
	for _, bad := range []struct{ profile, mode, url, purpose string }{
		{"other", "video", item.URL, ""}, {"travel", "unknown", item.URL, ""}, {"travel", "video", "https://www.douyin.com/video/999", ""}, {"travel", "audio", item.URL, ""}, {"travel", "video", item.URL, "bgm"},
	} {
		if _, err := receipt(bad.profile, bad.mode, bad.url, bad.purpose); err == nil {
			t.Fatalf("invalid receipt accepted: %#v", bad)
		}
	}
	if _, err := receipt("travel", "audio", item.URL, "bgm"); err != nil {
		t.Fatal(err)
	}
	if _, err := receipt("travel", "video", item.URL, ""); err != nil {
		t.Fatal(err)
	}
	result, err := saveTrendVideo(s, input{ProfileID: "travel", ID: item.ID, Saved: false})
	if err != nil {
		t.Fatal(err)
	}
	a := result.(trendVideoAction)
	if a.Saved || a.Audio == nil || a.Video == nil || len(a.Audio.Files) != 1 || len(a.Video.Files) != 1 {
		t.Fatalf("receipt/bookmark state overwritten: %#v", a)
	}
	result, err = listTrends(s, input{ProfileID: "other", Kind: "video"})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.(map[string]any)["actions"].(map[string]any)) != 0 {
		t.Fatal("cross-profile receipts leaked")
	}
}
