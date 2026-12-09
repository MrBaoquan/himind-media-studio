package main

import (
	"slices"
	"testing"
	"time"
)

func TestHotBoardRetainsOrderAndChecksFreshness(t *testing.T) {
	raw := []byte(`{"status_code":0,"active_time":"2026-12-04 22:30:00","word_list":[{"word":"话题甲","hot_value":9007199254740993},{"word":"话题甲","hot_value":400},{"word":"话题乙"}]}`)
	now := time.Date(2026, 12, 4, 14, 33, 0, 0, time.UTC)
	value, err := parseHotBoard(raw, now)
	if err != nil {
		t.Fatal(err)
	}
	result := value.(record)
	items := result["items"].([]hotTopic)
	if result["updated_at"] != "2026-12-04T22:30:00+08:00" || !slices.Equal(items, []hotTopic{{"话题甲", "9007199254740993"}, {"话题乙", ""}}) {
		t.Fatalf("unexpected normalized board %+v", result)
	}
	if _, err := parseHotBoard(raw, now.Add(49*time.Hour)); err == nil {
		t.Fatal("accepted a stale hot board")
	}
}

func TestWorkTopicsUsesFullDescriptionAndDeduplicates(t *testing.T) {
	raw := reply(t, `{"data":{"data":{"AwemeList":[{"ItemInfo":{"BaseInfo":{"Id":7412345678912345601,"ItemTitle":"轨道开通 #城市","Desc":"话题 ＃线路 #城市 #Rail #rail"}}}]}}}`)
	works, _, err := parseWorks(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(works) != 1 || !slices.Equal(works[0].Topics, []string{"城市", "线路", "Rail"}) {
		t.Fatalf("unexpected normalized works %+v", works)
	}
}
