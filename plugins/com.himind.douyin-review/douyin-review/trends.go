package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"
)

const douyinHotBoard = "https://www.iesdouyin.com/web/api/v2/hotsearch/billboard/word/"

type hotTopic struct {
	Title string `json:"title"`
	Heat  string `json:"heat"`
}

func hotTopics(ctx context.Context, now time.Time) (any, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, douyinHotBoard, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "HiMind-Douyin-Review/0.1 (public feed reader)")
	client := &http.Client{Timeout: 12 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	failed := fail("HOT_BOARD_UNAVAILABLE", "暂时无法刷新抖音热榜，请稍后重试")
	response, err := client.Do(req)
	if err != nil {
		return nil, failed
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, failed
	}
	const limit = 256 << 10
	body, err := io.ReadAll(io.LimitReader(response.Body, limit+1))
	if err != nil || len(body) > limit {
		return nil, failed
	}
	return parseHotBoard(body, now)
}

func parseHotBoard(body []byte, now time.Time) (any, error) {
	var raw struct {
		Status *int   `json:"status_code"`
		Time   string `json:"active_time"`
		Words  []struct {
			Word string      `json:"word"`
			Heat json.Number `json:"hot_value"`
		} `json:"word_list"`
	}
	chinaTime := time.FixedZone("CST", 8*60*60)
	failed := fail("HOT_BOARD_UNAVAILABLE", "抖音未返回可用的热榜")
	if json.Unmarshal(body, &raw) != nil || raw.Status == nil || *raw.Status != 0 {
		return nil, failed
	}
	updated, err := time.ParseInLocation(time.DateTime, raw.Time, chinaTime)
	if err != nil || updated.After(now.Add(10*time.Minute)) || now.Sub(updated) > 48*time.Hour {
		return nil, fail("HOT_BOARD_STALE", "抖音热榜更新时间不可用，请稍后重试")
	}
	items := make([]hotTopic, 0, 20)
	seen := map[string]bool{}
	for _, row := range raw.Words {
		title := strings.TrimSpace(row.Word)
		if title == "" || seen[title] {
			continue
		}
		seen[title] = true
		heat := ""
		if _, ok := integer(row.Heat); ok {
			heat = row.Heat.String()
		}
		items = append(items, hotTopic{Title: boundedText(title, 160), Heat: heat})
		if len(items) == 20 {
			break
		}
	}
	if len(items) == 0 {
		return nil, failed
	}
	return record{"state": "ready", "updated_at": updated.Format(time.RFC3339), "items": items}, nil
}
