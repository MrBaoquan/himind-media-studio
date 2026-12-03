package main

import (
	"context"
	"testing"
	"time"
)

func TestContextKeepsSubscriptionWindowsAndDisabledSourcesSeparate(t *testing.T) {
	s, _, _ := ideaFixture(t)
	p := CreatorProfile{ID: "scope", Name: "通用", Positioning: "记录", DurationSeconds: 10, CreativePath: "short_montage", DailyLimit: 6}
	s.put("profile", p.ID, p)
	for _, id := range []string{"short", "long", "disabled"} {
		s.put("source", id, Source{ID: id, Name: id, Connector: "manual", Kind: "reference", Enabled: id != "disabled"})
	}
	s.put("subscription", "short", Subscription{ID: "short", ProfileID: p.ID, SourceIDs: []string{"short", "disabled"}, WindowDays: 1, Keywords: []string{"城市"}})
	s.put("subscription", "long", Subscription{ID: "long", ProfileID: p.ID, SourceIDs: []string{"long"}, WindowDays: 30, Keywords: []string{"代码"}})
	items := []SourceItem{
		{ID: "old-short", SourceID: "short", Title: "城市旧闻", PublishedAt: time.Now().Add(-48 * time.Hour).Format(time.RFC3339)},
		{ID: "old-long", SourceID: "long", Title: "代码发布", PublishedAt: time.Now().Add(-48 * time.Hour).Format(time.RFC3339)},
		{ID: "mixed-keywords", SourceID: "short", Title: "代码工具", PublishedAt: nowUTC()},
		{ID: "disabled-item", SourceID: "disabled", Title: "城市消息", PublishedAt: nowUTC()},
		{ID: "unknown-expired", SourceID: "short", Title: "城市笔记", ObservedAt: time.Now().Add(-72 * time.Hour).Format(time.RFC3339)},
		{ID: "new-short", SourceID: "short", Title: "城市新景", ObservedAt: nowUTC()},
	}
	for _, item := range items {
		s.put("item", item.ID, item)
	}
	result, err := prepareContext(context.Background(), s, input{ProfileID: p.ID})
	if err != nil {
		t.Fatal(err)
	}
	snapshot := result.(map[string]any)["context"].(ContextSnapshot)
	got := map[string]bool{}
	for _, item := range snapshot.Items {
		got[item.ID] = true
	}
	if len(got) != 2 || !got["old-long"] || !got["new-short"] {
		t.Fatalf("subscription boundary leaked: %#v", got)
	}
}
