package main

import (
	"context"
	"testing"
)

func TestInteractiveTrendReceiptsKeepProfileURLAndPurposeChecks(t *testing.T) {
	s, _, _ := ideaFixture(t)
	if _, err := s.put("profile", "travel", CreatorProfile{ID: "travel"}); err != nil {
		t.Fatal(err)
	}
	result, err := captureTrend(context.Background(), s, input{ProfileID: "travel", Kind: "video", Query: "topic", Receipt: map[string]any{"items": []any{map[string]any{"source_url": "https://www.douyin.com/video/123456789", "title": "real video"}}}})
	if err != nil {
		t.Fatal(err)
	}
	snapshot := result.(map[string]any)["snapshot"].(TrendSnapshot)
	item := snapshot.Entries[0].Item
	receipt := map[string]any{"job_id": "acq-12345678901234567890123456789012", "url": item.URL, "purpose": "bgm", "status": "completed", "files": []any{map[string]any{"library_item_id": "real-item"}}}
	in := input{ProfileID: "travel", ID: item.ID, Mode: "audio", Receipt: receipt}
	if _, err := recordVideoReceipt(s, in); err != nil {
		t.Fatal(err)
	}
	for _, invalid := range []input{{ProfileID: "other", ID: item.ID, Mode: "audio", Receipt: receipt}, {ProfileID: "travel", ID: item.ID, Mode: "video", Receipt: receipt}} {
		if _, err := recordVideoReceipt(s, invalid); err == nil {
			t.Fatal("direct receipt bypassed profile or media purpose")
		}
	}
	receipt["url"] = "https://www.douyin.com/video/999999999"
	if _, err := recordVideoReceipt(s, in); err == nil {
		t.Fatal("direct receipt accepted a different source URL")
	}
}
