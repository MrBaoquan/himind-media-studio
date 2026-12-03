package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestFeedsPreservePublicationAndCanonicalIdentity(t *testing.T) {
	for _, feed := range []string{
		`<rss><channel><item><guid>one</guid><title>一条旧资料</title><link>https://example.com/a#section</link><pubDate>2020-01-01</pubDate></item></channel></rss>`,
		`<feed xmlns="http://www.w3.org/2005/Atom"><entry><id>one</id><title>一条旧资料</title><link rel="alternate" href="https://example.com/a#section"/><published>2020-01-01T00:00:00Z</published></entry></feed>`,
	} {
		items, err := parseFeed([]byte(feed))
		if err != nil {
			t.Fatal(err)
		}
		source := Source{ID: "test", Kind: "news", UpstreamID: "example", URL: "https://example.com/", MaxAgeDays: 14}
		items = normalizeItems(append(items, items...), source, nowUTC())
		if len(items) != 1 || items[0].URL != "https://example.com/a" || items[0].Freshness != "stale" || items[0].PublishedAt != "2020-01-01T00:00:00Z" {
			t.Fatalf("old/duplicate data became fresh: %#v", items)
		}
	}
}

func TestHTMLAndJSONAdaptersUseConfiguration(t *testing.T) {
	source := Source{ID: "site", Name: "公开栏目", Connector: "html-links", Kind: "news", UpstreamID: "example", URL: "https://example.com/", URLPattern: `/news/\d+\.html$`}
	items, err := parseHTMLSource([]byte(`<a href="/navigation">导航入口</a><a href="/news/1.html"><strong>一条公开新闻标题</strong></a>`), source)
	if err != nil {
		t.Fatal(err)
	}
	items = normalizeItems(items, source, nowUTC())
	if len(items) != 1 || items[0].URL != "https://example.com/news/1.html" || items[0].Freshness != "unknown" {
		t.Fatalf("unexpected extraction: %#v", items)
	}
	source.Mapping = map[string]string{"items": "data.entries", "id": "key", "title": "label", "url_prefix": "https://example.com/news/", "metric": "count"}
	items, err = parseJSONSource([]byte(`{"data":{"entries":[{"key":"m1","label":"音乐参考","count":12}]}}`), source)
	if err != nil || len(items) != 1 || items[0].ExternalID != "m1" || items[0].Metrics["value"] != 12 {
		t.Fatalf("mapping failed: %#v %v", items, err)
	}
	if _, err = parseJSONSource([]byte(`{"data":{}}`), source); err == nil {
		t.Fatal("a missing array must not look like a valid empty board")
	}
}

func TestEmptyHTTP200IsUnavailableAndOldFeedIsStale(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/old" {
			w.Write([]byte(`<rss><channel><item><title>旧新闻条目</title><link>https://example.com/a</link><pubDate>2020-01-01</pubDate></item></channel></rss>`))
		}
	}))
	defer server.Close()
	source := Source{ID: "empty", Name: "空响应", Connector: "json", Kind: "topic", UpstreamID: "same-upstream", URL: server.URL, Enabled: true}
	items, result := fetchSource(context.Background(), source)
	if len(items) != 0 || result.State != "invalid_response" || !strings.Contains(result.Error, "空内容") {
		t.Fatalf("empty HTTP200 passed: %#v", result)
	}
	source.Connector = "rss"
	source.URL = server.URL + "/old"
	items, result = fetchSource(context.Background(), source)
	if len(items) != 1 || result.State != "stale" {
		t.Fatalf("stale source passed as current: %#v", result)
	}
}

func TestBusinessSelectionIsIndependentOfConnector(t *testing.T) {
	regional := CreatorProfile{Keywords: []string{"安徽"}, ExcludeKeywords: []string{"排除"}}
	software := CreatorProfile{Keywords: []string{"软件"}}
	for _, row := range []struct {
		title              string
		regional, software bool
	}{{"安徽航拍", true, false}, {"软件工具", false, true}, {"安徽排除", false, false}} {
		item := SourceItem{Title: row.title, Freshness: "unknown"}
		if (relevantScore(item, regional, nil) > 0) != row.regional || (relevantScore(item, software, nil) > 0) != row.software {
			t.Fatalf("business selection leaked: %s", row.title)
		}
	}
}
