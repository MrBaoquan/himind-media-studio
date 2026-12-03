package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"golang.org/x/net/html"
	"golang.org/x/net/html/charset"
)

const sourceByteLimit = 2 << 20

func bytesDigest(data []byte) string { h := sha256.Sum256(data); return hex.EncodeToString(h[:]) }

func validatePublicURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil {
		return errors.New("来源链接需为不含账号密码的HTTP(S)地址")
	}
	return nil
}

func fetchSource(ctx context.Context, source Source) ([]SourceItem, SourceResult) {
	result := SourceResult{SourceID: source.ID, UpstreamID: source.UpstreamID, State: "unavailable", ObservedAt: nowUTC()}
	fail := func(err error) ([]SourceItem, SourceResult) { result.Error = err.Error(); return nil, result }
	if err := validateSource(source); err != nil {
		return fail(err)
	}
	if source.Connector == "manual" {
		result.State = "manual"
		return []SourceItem{}, result
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, source.URL, nil)
	if err != nil {
		return fail(err)
	}
	request.Header.Set("User-Agent", "HiMind-Media-Inspiration/0.1 (public feed reader)")
	request.Header.Set("Accept", "application/json, application/rss+xml, application/atom+xml, text/html, */*")
	client := &http.Client{Timeout: 25 * time.Second, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= 4 {
			return errors.New("来源重定向过多")
		}
		return validatePublicURL(req.URL.String())
	}}
	response, err := client.Do(request)
	if err != nil {
		return fail(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return fail(fmt.Errorf("来源返回HTTP %d", response.StatusCode))
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, sourceByteLimit+1))
	if err != nil {
		return fail(err)
	}
	result.SHA256 = bytesDigest(data)
	if len(data) == 0 {
		result.State = "invalid_response"
		return fail(errors.New("来源返回空内容"))
	}
	if len(data) > sourceByteLimit {
		return fail(errors.New("来源响应超过2MB限制"))
	}
	var items []SourceItem
	switch source.Connector {
	case "rss":
		items, err = parseFeed(data)
	case "json":
		items, err = parseJSONSource(data, source)
	case "html-links":
		items, err = parseHTMLSource(data, source)
	}
	if err != nil {
		result.State = "invalid_response"
		return fail(err)
	}
	items = normalizeItems(items, source, result.ObservedAt)
	result.ItemCount = len(items)
	result.State = "ok"
	fresh := false
	for _, item := range items {
		if item.Freshness == "fresh" {
			fresh = true
		}
		if item.PublishedAt > result.LatestPublication {
			result.LatestPublication = item.PublishedAt
		}
	}
	if len(items) == 0 {
		result.State = "empty"
	} else if !fresh && result.LatestPublication != "" {
		result.State = "stale"
	} else if result.LatestPublication == "" {
		result.State = "publication_unknown"
	}
	return items, result
}

func normalizeItems(items []SourceItem, source Source, observed string) []SourceItem {
	output := []SourceItem{}
	seen := map[string]bool{}
	base, _ := url.Parse(source.URL)
	for _, item := range items {
		item.Title = strings.TrimSpace(item.Title)
		if item.Title == "" {
			continue
		}
		if item.URL != "" {
			u, err := url.Parse(strings.TrimSpace(item.URL))
			if err != nil {
				continue
			}
			if base != nil {
				u = base.ResolveReference(u)
			}
			u.Fragment = ""
			item.URL = u.String()
			if validatePublicURL(item.URL) != nil {
				continue
			}
		}
		identity := item.ExternalID
		if identity == "" {
			identity = item.URL
		}
		if identity == "" {
			identity = item.Title
		}
		item.ID = stableID("item", []string{source.ID, identity})
		if seen[item.ID] {
			continue
		}
		seen[item.ID] = true
		item.SourceID = source.ID
		item.UpstreamID = source.UpstreamID
		item.Kind = source.Kind
		item.ObservedAt = observed
		item.MetricScope = source.MetricScope
		item.PublishedAt = parsePublication(item.PublishedAt)
		item.Freshness = "unknown"
		if item.PublishedAt != "" {
			t, _ := time.Parse(time.RFC3339, item.PublishedAt)
			window := source.MaxAgeDays
			if window == 0 {
				window = 14
			}
			item.Freshness = "fresh"
			if time.Since(t) > time.Duration(window)*24*time.Hour {
				item.Freshness = "stale"
			}
			if t.After(time.Now().Add(24 * time.Hour)) {
				item.Freshness = "future"
			}
		}
		output = append(output, item)
		if len(output) >= 200 {
			break
		}
	}
	return output
}

func parsePublication(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	if n, err := strconv.ParseInt(value, 10, 64); err == nil && n > 1000000000 {
		if n > 100000000000 {
			n /= 1000
		}
		return time.Unix(n, 0).UTC().Format(time.RFC3339)
	}
	for _, layout := range []string{time.RFC3339Nano, time.RFC1123Z, time.RFC1123, time.RFC822Z, "2006-01-02 15:04:05", "2006-01-02", "2006/01/02"} {
		if t, err := time.Parse(layout, value); err == nil {
			return t.UTC().Format(time.RFC3339)
		}
	}
	return ""
}

type feedEntry struct {
	ID    string `xml:"id"`
	GUID  string `xml:"guid"`
	Title string `xml:"title"`
	Links []struct {
		Href string `xml:"href,attr"`
		Rel  string `xml:"rel,attr"`
		Text string `xml:",chardata"`
	} `xml:"link"`
	Description string `xml:"description"`
	Summary     string `xml:"summary"`
	Published   string `xml:"published"`
	Updated     string `xml:"updated"`
	PubDate     string `xml:"pubDate"`
}

func parseFeed(data []byte) ([]SourceItem, error) {
	var feed struct {
		Channel struct {
			Items []feedEntry `xml:"item"`
		} `xml:"channel"`
		Entries []feedEntry `xml:"entry"`
	}
	decoder := xml.NewDecoder(strings.NewReader(string(data)))
	decoder.CharsetReader = charset.NewReaderLabel
	if err := decoder.Decode(&feed); err != nil {
		return nil, err
	}
	entries := append(feed.Channel.Items, feed.Entries...)
	items := []SourceItem{}
	for _, entry := range entries {
		link := ""
		for _, candidate := range entry.Links {
			if candidate.Rel == "" || candidate.Rel == "alternate" {
				link = first(candidate.Href, candidate.Text)
				break
			}
		}
		items = append(items, SourceItem{ExternalID: first(entry.GUID, entry.ID), Title: entry.Title, URL: link, Summary: plainText(first(entry.Description, entry.Summary)), PublishedAt: first(entry.PubDate, entry.Published, entry.Updated)})
	}
	return items, nil
}

func first(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

func jsonPath(value any, path string) any {
	if path == "" {
		return value
	}
	for _, key := range strings.Split(path, ".") {
		object, ok := value.(map[string]any)
		if !ok {
			return nil
		}
		value = object[key]
	}
	return value
}
func valueText(value any) string {
	if value == nil {
		return ""
	}
	switch v := value.(type) {
	case string:
		return v
	default:
		return fmt.Sprint(v)
	}
}

func parseJSONSource(data []byte, source Source) ([]SourceItem, error) {
	var payload any
	if err := json.Unmarshal(data, &payload); err != nil {
		return nil, err
	}
	rows, ok := jsonPath(payload, source.Mapping["items"]).([]any)
	if !ok {
		return nil, errors.New("JSON来源缺少配置的条目数组")
	}
	items := []SourceItem{}
	for _, row := range rows {
		field := func(key string) string {
			path := source.Mapping[key]
			if path == "" {
				return ""
			}
			return valueText(jsonPath(row, path))
		}
		item := SourceItem{ExternalID: field("id"), Title: field("title"), URL: field("url"), Summary: field("summary"), PublishedAt: field("published_at")}
		if item.URL == "" && source.Mapping["url_prefix"] != "" {
			item.URL = source.Mapping["url_prefix"] + url.PathEscape(item.ExternalID)
		}
		if metric, err := strconv.ParseFloat(field("metric"), 64); err == nil {
			item.Metrics = map[string]float64{"value": metric}
		}
		items = append(items, item)
	}
	return items, nil
}

func nodeText(node *html.Node) string {
	if node.Type == html.TextNode {
		return node.Data
	}
	if node.Data == "script" || node.Data == "style" {
		return ""
	}
	var b strings.Builder
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		b.WriteString(nodeText(child))
	}
	return b.String()
}
func plainText(value string) string {
	doc, err := html.Parse(strings.NewReader(value))
	if err != nil {
		return ""
	}
	return strings.Join(strings.Fields(nodeText(doc)), " ")
}

func parseHTMLSource(data []byte, source Source) ([]SourceItem, error) {
	doc, err := html.Parse(strings.NewReader(string(data)))
	if err != nil {
		return nil, err
	}
	var pattern *regexp.Regexp
	if source.URLPattern != "" {
		pattern, err = regexp.Compile(source.URLPattern)
		if err != nil {
			return nil, err
		}
	}
	items := []SourceItem{}
	var walk func(*html.Node)
	walk = func(node *html.Node) {
		if node.Type == html.ElementNode && node.Data == "a" {
			href, title := "", ""
			for _, attr := range node.Attr {
				if attr.Key == "href" {
					href = strings.TrimSpace(attr.Val)
				}
				if attr.Key == "title" {
					title = attr.Val
				}
			}
			if href != "" && (pattern == nil || pattern.MatchString(href)) {
				title = first(title, strings.Join(strings.Fields(nodeText(node)), " "))
				if len([]rune(title)) >= 6 {
					items = append(items, SourceItem{Title: title, URL: href})
				}
			}
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	walk(doc)
	return items, nil
}
