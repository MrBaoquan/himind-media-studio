package main

import (
	"testing"
	"time"
)

func TestDramaSeriesVersionAdvancesWithRepeatedOrBackwardClock(t *testing.T) {
	previous := "2026-11-12T08:00:00Z"
	for _, current := range []string{previous, "2026-11-12T07:59:59Z"} {
		got, err := time.Parse(time.RFC3339Nano, nextDramaSeriesStamp(previous, current))
		old, _ := time.Parse(time.RFC3339Nano, previous)
		if err != nil || !got.After(old) {
			t.Fatalf("version failed to advance: %s, %v", got, err)
		}
	}
}

func TestDramaSeriesConcurrentDraftsOnlyOneCanSave(t *testing.T) {
	root := t.TempDir()
	first, rpcErr := dramaSeriesSaveCapability(requestInput{WorkspaceRoot: root, Series: map[string]any{"title": "并发验收"}})
	if rpcErr != nil {
		t.Fatal(rpcErr.Message)
	}
	base := asMap(asMap(first)["series"])
	start := make(chan struct{})
	results := make(chan bool, 2)
	for _, title := range []string{"修改甲", "修改乙"} {
		draft := cloneMapAny(base)
		draft["title"] = title
		go func() {
			<-start
			_, err := dramaSeriesSaveCapability(requestInput{WorkspaceRoot: root, Series: draft})
			results <- err == nil
		}()
	}
	close(start)
	passed := 0
	for range 2 {
		if <-results {
			passed++
		}
	}
	if passed != 1 {
		t.Fatalf("expected one writer, got %d", passed)
	}
}

func TestDramaSeriesStaleDraftDoesNotOverwriteSavedSeries(t *testing.T) {
	root := t.TempDir()
	first, rpcErr := dramaSeriesSaveCapability(requestInput{WorkspaceRoot: root, Series: map[string]any{"title": "恢复验收系列"}})
	if rpcErr != nil {
		t.Fatal(rpcErr.Message)
	}
	stale := cloneMapAny(asMap(asMap(first)["series"]))
	newer := cloneMapAny(stale)
	newer["title"] = "另一处已保存的系列标题"
	if _, rpcErr = dramaSeriesSaveCapability(requestInput{WorkspaceRoot: root, Series: newer}); rpcErr != nil {
		t.Fatal(rpcErr.Message)
	}
	stale["title"] = "旧本机草稿"
	if _, rpcErr = dramaSeriesSaveCapability(requestInput{WorkspaceRoot: root, Series: stale}); rpcErr == nil {
		t.Fatal("stale draft overwrote a newer series")
	}
	stored, err := loadDramaSeries(root, asString(stale["id"]))
	if err != nil {
		t.Fatal(err)
	}
	if asString(stored["title"]) != "另一处已保存的系列标题" {
		t.Fatal("newer saved title was changed")
	}
}

func TestDramaSeriesCreatesEpisodeAndBoard(t *testing.T) {
	root := t.TempDir()
	saved, rpcErr := dramaSeriesSaveCapability(requestInput{
		WorkspaceRoot: root,
		Series: map[string]any{
			"title": "夜班公交", "logline": "末班车上每个人都带着一个未说完的故事",
			"genre": "都市悬疑", "story_bible": map[string]any{"theme": "回家", "world_rules": []any{"故事发生在同一辆夜班公交"}},
			"character_bible": []any{map[string]any{"id": "char-lin", "name": "林默", "appearance": "黑色雨衣", "wardrobe": "灰色围巾", "voice_profile": map[string]any{"provider": "piper", "voice": "zh_CN-huayan-medium"}, "reference_assets": []any{"asset-lin-front"}, "status": "approved"}},
		},
	})
	if rpcErr != nil {
		t.Fatal(rpcErr.Message)
	}
	series := asMap(asMap(saved)["series"])
	seriesID := asString(series["id"])
	created, rpcErr := dramaEpisodeCreateCapability(requestInput{
		WorkspaceRoot: root, SeriesID: seriesID,
		Episode: map[string]any{"title": "第一站", "number": 1, "goal": "林默发现乘客的秘密", "target_duration_seconds": 75, "copy_characters": true},
	})
	if rpcErr != nil {
		t.Fatal(rpcErr.Message)
	}
	createdMap := asMap(created)
	creative := createdMap["creative"].(creativePackage)
	if asString(creative.Links["series_id"]) != seriesID || asString(creative.Links["episode_id"]) == "" {
		t.Fatalf("episode lineage missing: %#v", creative.Links)
	}
	characters := asMapSlice(creative.Characters["items"])
	if len(characters) != 1 || asString(characters[0]["continuity_key"]) != "char-lin" {
		t.Fatalf("character bible not copied: %#v", characters)
	}
	boardResult, rpcErr := dramaProductionBoardCapability(requestInput{WorkspaceRoot: root, SeriesID: seriesID})
	if rpcErr != nil {
		t.Fatal(rpcErr.Message)
	}
	board := asMap(asMap(boardResult)["board"])
	if asInt(board["episode_count"]) != 1 {
		t.Fatalf("episode_count = %#v", board["episode_count"])
	}
	rows := asMapSlice(board["episodes"])
	if len(rows) != 1 || asInt(rows[0]["readiness_percent"]) <= 0 {
		t.Fatalf("unexpected board rows: %#v", rows)
	}
	if asMap(board["continuity"])["issue_count"] == nil {
		t.Fatal("continuity summary missing")
	}
}
