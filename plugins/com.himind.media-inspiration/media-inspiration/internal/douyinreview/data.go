package douyinreview

import (
	"encoding/json"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

type work struct {
	ID          string            `json:"id"`
	Title       string            `json:"title"`
	PublishedAt string            `json:"published_at,omitempty"`
	ObservedAt  string            `json:"observed_at,omitempty"`
	Metrics     map[string]string `json:"metrics"`
	Topics      []string          `json:"topics,omitempty"`
	PlaybackURL string            `json:"playback_url,omitempty"`
}

type comment struct {
	ID   string `json:"id"`
	Text string `json:"text"`
}

func object(value any) record {
	result, _ := value.(map[string]any)
	return result
}

func field(value record, names ...string) any {
	for _, name := range names {
		if found := value[name]; found != nil {
			return found
		}
	}
	return nil
}

func textField(value record, names ...string) string {
	text, _ := field(value, names...).(string)
	return strings.TrimSpace(text)
}

func decimal(value any) string {
	switch typed := value.(type) {
	case json.Number:
		return typed.String()
	case string:
		return typed
	default:
		return ""
	}
}

func integer(value any) (int64, bool) {
	number, err := strconv.ParseInt(decimal(value), 10, 64)
	return number, err == nil && number >= 0
}

func positiveID(value any) string {
	if number, ok := integer(value); ok && number > 0 {
		return strconv.FormatInt(number, 10)
	}
	return ""
}

func numberField(value record, names ...string) int64 {
	number, _ := integer(field(value, names...))
	return number
}

func timeField(value record, names ...string) string {
	raw := field(value, names...)
	if stamp, err := time.Parse(time.RFC3339, decimal(raw)); err == nil {
		return stamp.UTC().Format(time.RFC3339)
	}
	numeric, ok := integer(raw)
	if !ok || numeric < 946684800 {
		return ""
	}
	if numeric >= 1e15 {
		numeric /= 1000
	}
	if numeric < 1e12 {
		numeric *= 1000
	}
	stamp := time.UnixMilli(numeric)
	if stamp.Year() > 2100 {
		return ""
	}
	return stamp.UTC().Format(time.RFC3339)
}

func boundedText(value string, length int) string {
	if utf8.RuneCountInString(value) > length {
		return string([]rune(value)[:length]) + "…"
	}
	return value
}

func businessData(reply record) record {
	if data := object(reply["data"]); data != nil {
		return data
	}
	return reply
}

func responseLayers(reply record) []record {
	layers := []record{reply}
	for i := 0; i < len(layers) && len(layers) < 12; i++ {
		for _, key := range []string{"data", "Data", "result", "Result", "response", "Response"} {
			if layer := object(layers[i][key]); layer != nil {
				layers = append(layers, layer)
			}
		}
	}
	return layers
}

func rowsIn(reply record, keys ...string) ([]any, record, error) {
	layers := responseLayers(reply)
	for _, layer := range layers {
		base := object(field(layer, "BaseResp", "base_resp"))
		for _, value := range []any{field(layer, "status_code", "StatusCode", "error_code", "ErrorCode", "err_no"), field(base, "StatusCode", "status_code")} {
			if code, err := strconv.ParseInt(decimal(value), 10, 64); err == nil && code != 0 {
				return nil, nil, fail("DOUYIN_RESPONSE_ERROR", "抖音拒绝了这次数据查询")
			}
		}
	}
	for _, layer := range layers {
		for _, key := range keys {
			found, exists := layer[key]
			if !exists {
				continue
			}
			if rows, ok := found.([]any); ok {
				return rows, layer, nil
			}
			if byID := object(found); byID != nil {
				rows := make([]any, 0, len(byID))
				valid := len(byID) > 0
				for id, value := range byID {
					item := object(value)
					if positiveID(id) == "" || item == nil {
						valid = false
						break
					}
					if field(item, "aweme_id", "AwemeId", "item_id", "ItemId", "VideoId", "video_id") == nil {
						item["aweme_id"] = id
					}
					rows = append(rows, item)
				}
				if valid {
					return rows, layer, nil
				}
			}
			if found == nil {
				return nil, layer, nil
			}
		}
	}
	return nil, nil, fail("RESPONSE_FORMAT", "抖音返回了无法识别的数据，请检查 CLI 版本")
}

var workKeys = []string{"aweme_list", "AwemeList", "item_list", "ItemList", "video_list", "VideoList", "video_info_list", "VideoInfoList", "aweme_details", "AwemeDetails", "video_infos", "VideoInfos", "VideoInfo", "items", "Items", "list", "List", "data", "Data"}

func parseWorks(reply record) ([]work, record, error) {
	rows, pagination, err := rowsIn(reply, workKeys...)
	if err != nil {
		return nil, nil, err
	}
	works := make([]work, 0, len(rows))
	for _, row := range rows {
		item := object(row)
		outerID := positiveID(field(item, "aweme_id", "AwemeId", "item_id", "ItemId", "video_id", "VideoId"))
		if detail := object(field(item, "aweme_info", "AwemeInfo", "aweme_detail", "AwemeDetail", "video_info", "VideoInfo", "item", "Item")); detail != nil {
			item = detail
		}
		if detail := object(field(item, "ItemInfo", "item_info")); detail != nil {
			item = detail
		}
		base := object(field(item, "BaseInfo", "base_info"))
		id := positiveID(field(item, "aweme_id", "AwemeID", "AwemeId", "item_id", "ItemID", "ItemId", "video_id", "VideoID", "VideoId"))
		if id == "" {
			id = positiveID(field(base, "Id", "ID", "id"))
		}
		if id == "" {
			id = outerID
		}
		if id == "" {
			continue
		}
		metrics := map[string]string{}
		stats := object(field(item, "statistics", "Statistics", "stats", "Stats", "statistics_info", "StatisticsInfo"))
		fields := map[string][]string{
			"views":     {"PlayCountI64", "play_count", "PlayCount", "view_count", "ViewCount"},
			"likes":     {"DiggCountI64", "digg_count", "DiggCount", "like_count", "LikeCount"},
			"comments":  {"CommentCountI64", "comment_count", "CommentCount"},
			"shares":    {"ShareCountI64", "share_count", "ShareCount"},
			"favorites": {"CollectCountI64", "collect_count", "CollectCount", "favorite_count", "FavoriteCount"},
		}
		for key, aliases := range fields {
			raw := field(stats, aliases...)
			if raw == nil {
				raw = field(item, aliases...)
			}
			if n, ok := integer(raw); ok {
				metrics[key] = strconv.FormatInt(n, 10)
			}
		}
		title := firstWorkText(base, "ItemTitle", "Desc", "Caption")
		if title == "" {
			title = firstWorkText(item, "title", "Title", "desc", "Desc", "description", "Description", "caption", "Caption")
		}
		published := timeField(base, "CreateTime", "create_time", "PublishTime")
		if published == "" {
			published = timeField(item, "create_time", "CreateTime", "publish_time", "PublishTime", "published_at")
		}
		description := firstWorkText(base, "Desc", "Caption")
		share := object(field(item, "ShareInfo", "share_info"))
		works = append(works, work{ID: id, Title: boundedText(title, 300), PublishedAt: published, Metrics: metrics,
			Topics: workTopics(title, description), PlaybackURL: workPlaybackURL(textField(share, "Url", "url"), id)})
	}
	if len(rows) > 0 && len(works) == 0 {
		return nil, nil, fail("RESPONSE_FORMAT", "抖音作品数据缺少可识别的作品 ID")
	}
	return works, pagination, nil
}

var sharePath = regexp.MustCompile(`^/share/(?:video|note)/[1-9][0-9]{0,18}/?$`)

func workPlaybackURL(raw, id string) string {
	link, err := url.Parse(raw)
	if err != nil || link.Scheme != "https" || link.Host != "www.iesdouyin.com" || link.User != nil ||
		!sharePath.MatchString(link.Path) || !strings.HasSuffix(strings.TrimSuffix(link.Path, "/"), "/"+id) {
		return ""
	}
	path := "video"
	if strings.HasPrefix(link.Path, "/share/note/") {
		path = "note"
	}
	return "https://www.douyin.com/" + path + "/" + id
}

var topicPattern = regexp.MustCompile(`[#＃]([\p{L}\p{N}_·-]{1,48})`)

func workTopics(values ...string) []string {
	var topics []string
	seen := map[string]bool{}
	for _, value := range values {
		for _, match := range topicPattern.FindAllStringSubmatch(value, 16) {
			key := strings.ToLower(match[1])
			if seen[key] {
				continue
			}
			seen[key] = true
			topics = append(topics, match[1])
			if len(topics) == 16 {
				return topics
			}
		}
	}
	return topics
}

func firstWorkText(item record, fields ...string) string {
	for _, field := range fields {
		if value := textField(item, field); value != "" {
			return value
		}
	}
	return ""
}

func mergeWork(base, detail work) work {
	if detail.Title != "" {
		base.Title = detail.Title
	}
	if detail.PublishedAt != "" {
		base.PublishedAt = detail.PublishedAt
	}
	if len(detail.Topics) > 0 {
		base.Topics = detail.Topics
	}
	if detail.PlaybackURL != "" {
		base.PlaybackURL = detail.PlaybackURL
	}
	for name, value := range detail.Metrics {
		base.Metrics[name] = value
	}
	return base
}

func sortWorks(works []work) {
	sort.SliceStable(works, func(i, j int) bool {
		if works[i].PublishedAt != works[j].PublishedAt {
			return works[i].PublishedAt > works[j].PublishedAt
		}
		return works[i].ID > works[j].ID
	})
}

func moreRows(layer record) bool {
	value := field(layer, "has_more", "HasMore", "hasMore")
	b, _ := value.(bool)
	n, _ := integer(value)
	return b || n == 1
}

func parseComments(reply record) ([]comment, string, error) {
	rows, pagination, err := rowsIn(reply, "comments", "Comments", "comment_list", "CommentList", "items", "Items", "list", "List", "data", "Data")
	if err != nil {
		return nil, "", err
	}
	comments := make([]comment, 0, len(rows))
	for _, row := range rows {
		item := object(row)
		id := positiveID(field(item, "cid", "Cid", "comment_id", "CommentId", "CommentID", "id", "Id"))
		body := textField(item, "text", "Text", "content", "Content")
		if id != "" && body != "" {
			comments = append(comments, comment{ID: id, Text: boundedText(body, 500)})
		}
	}
	if len(rows) > 0 && len(comments) == 0 {
		return nil, "", fail("RESPONSE_FORMAT", "抖音返回了无法识别的评论数据")
	}
	next := ""
	if moreRows(pagination) {
		next = positiveID(field(pagination, "cursor", "Cursor", "next_cursor", "NextCursor"))
	}
	return comments, next, nil
}
