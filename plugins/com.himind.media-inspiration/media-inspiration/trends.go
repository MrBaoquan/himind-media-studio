package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"time"
)

const douyinHotURL = "https://www.iesdouyin.com/web/api/v2/hotsearch/billboard/word/"

type TrendVideo struct {
	URL    string `json:"url"`
	Title  string `json:"title"`
	Author string `json:"author,omitempty"`
}
type TrendEntry struct {
	Item        SourceItem   `json:"item"`
	Rank        int          `json:"rank,omitempty"`
	RankChange  *int         `json:"rank_change,omitempty"`
	Author      string       `json:"author,omitempty"`
	SampleCount int          `json:"sample_count,omitempty"`
	Examples    []TrendVideo `json:"examples"`
}
type TrendSnapshot struct {
	ID             string       `json:"id"`
	ProfileID      string       `json:"profile_id"`
	Kind           string       `json:"kind"`
	Query          string       `json:"query"`
	Basis          string       `json:"basis"`
	ObservedAt     string       `json:"observed_at"`
	BoardUpdatedAt string       `json:"board_updated_at,omitempty"`
	SampleSize     int          `json:"sample_size,omitempty"`
	Identified     int          `json:"identified,omitempty"`
	Entries        []TrendEntry `json:"entries"`
	SHA256         string       `json:"response_sha256"`
}
type TrendStatus struct {
	ProfileID   string `json:"profile_id"`
	Kind        string `json:"kind"`
	Query       string `json:"query"`
	State       string `json:"state"`
	Message     string `json:"message,omitempty"`
	AttemptedAt string `json:"attempted_at"`
}
type trendMusicAction struct {
	ItemID    string `json:"item_id"`
	ProfileID string `json:"profile_id"`
	Saved     bool   `json:"saved"`
	JobID     string `json:"job_id,omitempty"`
	Status    string `json:"status,omitempty"`
	Message   string `json:"message,omitempty"`
	Files     []any  `json:"files,omitempty"`
	UpdatedAt string `json:"updated_at"`
}
type trendVideoAction struct {
	ItemID    string            `json:"item_id"`
	ProfileID string            `json:"profile_id"`
	Saved     bool              `json:"saved"`
	Audio     *trendMusicAction `json:"audio,omitempty"`
	Video     *trendMusicAction `json:"video,omitempty"`
	UpdatedAt string            `json:"updated_at"`
}

func trendKey(profile, kind string) string { return stableID("trend", []string{profile, kind}) }
func requireTrendProfile(s *store, id string) (CreatorProfile, error) {
	var p CreatorProfile
	if err := s.get("profile", id, &p); err != nil {
		return p, errors.New("请先选择已保存的创作配置")
	}
	return p, nil
}
func validTrendKind(kind string) bool { return kind == "topic" || kind == "video" || kind == "music" }
func trendStatus(s *store, in input, state, message string) error {
	_, err := s.put("trend_status", trendKey(in.ProfileID, in.Kind), TrendStatus{ProfileID: in.ProfileID, Kind: in.Kind, Query: in.Query, State: state, Message: message, AttemptedAt: nowUTC()})
	return err
}

// Only the documented public host is contacted. No browser session or credentials.
func refreshHotTopics(ctx context.Context, s *store, in input) (any, error) {
	if _, err := requireTrendProfile(s, in.ProfileID); err != nil {
		return nil, err
	}
	in.Kind = "topic"
	in.Query = ""
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, douyinHotURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "HiMind-Media-Inspiration/0.2 (public feed reader)")
	client := &http.Client{Timeout: 20 * time.Second, CheckRedirect: func(r *http.Request, _ []*http.Request) error {
		if r.URL.String() != douyinHotURL {
			return errors.New("热点来源发生重定向，请稍后重试")
		}
		return nil
	}}
	resp, err := client.Do(req)
	var data []byte
	if err == nil {
		defer resp.Body.Close()
		if resp.StatusCode != 200 {
			err = fmt.Errorf("热点来源返回 HTTP %d", resp.StatusCode)
		} else {
			data, err = io.ReadAll(io.LimitReader(resp.Body, sourceByteLimit+1))
		}
	}
	var snap TrendSnapshot
	if err == nil {
		snap, err = parseHotTopics(data, in.ProfileID, nowUTC())
	}
	if err != nil {
		message := "抖音热词暂不可用，已保留上次成功结果。"
		if e := trendStatus(s, in, "unavailable", message); e != nil {
			return nil, e
		}
		return map[string]any{"state": "unavailable", "message": message}, nil
	}
	return saveTrendSnapshot(ctx, s, snap)
}

func parseHotTopics(data []byte, profile, observed string) (TrendSnapshot, error) {
	var raw struct {
		Status int    `json:"status_code"`
		Active string `json:"active_time"`
		Words  []struct {
			Word string  `json:"word"`
			Heat float64 `json:"hot_value"`
		} `json:"word_list"`
	}
	snap := TrendSnapshot{ProfileID: profile, Kind: "topic", Basis: "douyin_public_hotwords", ObservedAt: observed, Entries: []TrendEntry{}, SHA256: bytesDigest(data)}
	if len(data) == 0 || len(data) > sourceByteLimit || json.Unmarshal(data, &raw) != nil || raw.Status != 0 || len(raw.Words) == 0 {
		return snap, errors.New("热词来源未返回有效榜单")
	}
	loc := time.FixedZone("Asia/Shanghai", 8*3600)
	t, err := time.ParseInLocation("2006-01-02 15:04:05", raw.Active, loc)
	if err != nil {
		return snap, errors.New("榜单缺少有效更新时间")
	}
	at, err := time.Parse(time.RFC3339Nano, observed)
	if err != nil {
		return snap, err
	}
	if at.Sub(t) > 48*time.Hour || t.After(at.Add(10*time.Minute)) {
		return snap, errors.New("榜单时间已过期或在未来")
	}
	snap.BoardUpdatedAt = t.UTC().Format(time.RFC3339)
	source := trendKey(profile, "topic")
	seen := map[string]bool{}
	for i, w := range raw.Words {
		title := strings.TrimSpace(w.Word)
		if title == "" || seen[title] || len([]rune(title)) > 200 {
			continue
		}
		seen[title] = true
		item := SourceItem{ID: stableID("item", []string{source, title}), SourceID: source, UpstreamID: "douyin-public-hotwords", ExternalID: title, Kind: "topic", Title: title, URL: "https://www.douyin.com/search/" + url.PathEscape(title), ObservedAt: observed, Freshness: "unknown", Metrics: map[string]float64{"hot_value": w.Heat}, MetricScope: "抖音公开热词榜热度；不是视频榜或音乐榜", Evidence: map[string]any{"basis": snap.Basis, "rank": i + 1, "board_updated_at": snap.BoardUpdatedAt, "source_url": douyinHotURL}}
		snap.Entries = append(snap.Entries, TrendEntry{Item: item, Rank: i + 1, Examples: []TrendVideo{}})
		if len(snap.Entries) >= 50 {
			break
		}
	}
	return snap, nil
}

func readTrendSnapshots(s *store, profile, kind string) ([]TrendSnapshot, error) {
	rows, err := s.list("trend_snapshot", 500)
	if err != nil {
		return nil, err
	}
	all, err := decodeRows[TrendSnapshot](rows)
	if err != nil {
		return nil, err
	}
	out := []TrendSnapshot{}
	for _, v := range all {
		if v.ProfileID == profile && (kind == "" || v.Kind == kind) {
			out = append(out, v)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].ObservedAt > out[j].ObservedAt })
	return out, nil
}
func saveTrendSnapshot(ctx context.Context, s *store, snap TrendSnapshot) (any, error) {
	sourceID := trendKey(snap.ProfileID, snap.Kind)
	prior, err := readTrendSnapshots(s, snap.ProfileID, snap.Kind)
	if err != nil {
		return nil, err
	}
	if snap.Kind == "topic" {
		for _, old := range prior {
			if old.BoardUpdatedAt == snap.BoardUpdatedAt {
				snap.ID = old.ID
				break
			}
			if old.BoardUpdatedAt < snap.BoardUpdatedAt {
				ranks := map[string]int{}
				for _, e := range old.Entries {
					ranks[e.Item.ID] = e.Rank
				}
				for i := range snap.Entries {
					if rank, ok := ranks[snap.Entries[i].Item.ID]; ok {
						d := rank - snap.Entries[i].Rank
						snap.Entries[i].RankChange = &d
					}
				}
				break
			}
		}
	}
	if snap.ID == "" {
		snap.ID = stableID("hot", []any{snap.ProfileID, snap.Kind, snap.Query, snap.BoardUpdatedAt, snap.ObservedAt, snap.Entries})
	}
	// Re-observing the same board must not manufacture a second trend point.
	for _, old := range prior {
		if old.ID == snap.ID {
			if err = trendStatus(s, input{ProfileID: snap.ProfileID, Kind: snap.Kind, Query: snap.Query}, "ready", ""); err != nil {
				return nil, err
			}
			return map[string]any{"snapshot": old, "reused": true}, nil
		}
	}
	err = s.writeTransaction(ctx, func(conn *sql.Conn) error {
		source := Source{ID: sourceID, Name: map[string]string{"topic": "抖音公开热词", "video": "抖音参考视频样本", "music": "抖音用曲样本"}[snap.Kind], Connector: "manual", Kind: snap.Kind, UpstreamID: "douyin-" + snap.Kind, Enabled: true, MaxAgeDays: 2, MetricScope: "观察记录，不等同全站热榜或使用授权"}
		var existing Source
		if e := readRecord(ctx, conn, "source", sourceID, 0, &existing); e == nil {
			source.Enabled = existing.Enabled
		} else if !errors.Is(e, sql.ErrNoRows) {
			return e
		}
		if _, e := putRevision(ctx, conn, "source", sourceID, func(int) any { return source }); e != nil {
			return e
		}
		subID := stableID("trend-sub", snap.ProfileID)
		sub := Subscription{ID: subID, ProfileID: snap.ProfileID, SourceIDs: []string{}, WindowDays: 2}
		if e := readRecord(ctx, conn, "subscription", subID, 0, &sub); e != nil && !errors.Is(e, sql.ErrNoRows) {
			return e
		}
		if !containsSource(sub.SourceIDs, sourceID) {
			sub.SourceIDs = append(sub.SourceIDs, sourceID)
		}
		if _, e := putRevision(ctx, conn, "subscription", subID, func(int) any { return sub }); e != nil {
			return e
		}
		for _, entry := range snap.Entries {
			item := entry.Item
			if _, e := putRevision(ctx, conn, "item", item.ID, func(int) any { return item }); e != nil {
				return e
			}
		}
		_, e := putRevision(ctx, conn, "trend_snapshot", snap.ID, func(int) any { return snap })
		return e
	})
	if err != nil {
		return nil, err
	}
	if err = trendStatus(s, input{ProfileID: snap.ProfileID, Kind: snap.Kind, Query: snap.Query}, "ready", ""); err != nil {
		return nil, err
	}
	return map[string]any{"snapshot": snap, "reused": false}, nil
}

func captureTrend(ctx context.Context, s *store, in input) (any, error) {
	if _, err := requireTrendProfile(s, in.ProfileID); err != nil {
		return nil, err
	}
	if in.Kind != "video" && in.Kind != "music" {
		return nil, errors.New("样本类型无效")
	}
	out := trendReceipt(in)
	if out == nil || out["items"] == nil {
		message := "官网探索未完成，已保留上次结果；请检查抖音连接或运行记录。"
		if err := trendStatus(s, in, "unavailable", message); err != nil {
			return nil, err
		}
		return map[string]any{"state": "unavailable", "message": message}, nil
	}
	data, err := json.Marshal(out)
	if err != nil {
		return nil, err
	}
	snap, err := parseTrendSample(data, in.ProfileID, in.Kind, in.Query, nowUTC())
	if err != nil {
		return nil, err
	}
	return saveTrendSnapshot(ctx, s, snap)
}

var stableDouyinVideo = regexp.MustCompile(`^https://www\.douyin\.com/video/[0-9]{5,30}$`)

func parseTrendSample(data []byte, profile, kind, query, observed string) (TrendSnapshot, error) {
	snap := TrendSnapshot{ProfileID: profile, Kind: kind, Query: query, Basis: "search_sample", ObservedAt: observed, Entries: []TrendEntry{}, SHA256: bytesDigest(data)}
	var raw struct {
		Items      []json.RawMessage `json:"items"`
		SampleSize int               `json:"sample_size"`
		Identified int               `json:"identified"`
		Basis      string            `json:"basis"`
	}
	if len(data) > sourceByteLimit || json.Unmarshal(data, &raw) != nil || raw.Items == nil {
		return snap, errors.New("探索结果无效")
	}
	snap.SampleSize = raw.SampleSize
	snap.Identified = raw.Identified
	source := trendKey(profile, kind)
	makeVideo := func(m map[string]any) TrendVideo {
		v := TrendVideo{URL: valueText(m["source_url"]), Title: plainText(valueText(m["title"])), Author: plainText(valueText(m["author"]))}
		if !stableDouyinVideo.MatchString(v.URL) {
			v.URL = ""
		}
		return v
	}
	seen := map[string]bool{}
	for _, body := range raw.Items {
		var m map[string]any
		if json.Unmarshal(body, &m) != nil {
			continue
		}
		entry := TrendEntry{Examples: []TrendVideo{}}
		if kind == "video" {
			v := makeVideo(m)
			if v.URL == "" {
				continue
			}
			entry.Item = SourceItem{ExternalID: v.URL, Title: v.Title, URL: v.URL, Metrics: map[string]float64{}}
			entry.Author = v.Author
			entry.Examples = []TrendVideo{v}
		} else {
			music, _ := m["music"].(map[string]any)
			if music == nil {
				continue
			}
			id := valueText(music["provider_id"])
			musicURL := valueText(music["source_url"])
			if musicURL != "https://www.douyin.com/music/"+id || !regexp.MustCompile(`^[0-9]{5,30}$`).MatchString(id) {
				continue
			}
			entry.Author = plainText(valueText(music["author"]))
			entry.Item = SourceItem{ExternalID: id, Title: plainText(valueText(music["title"])), URL: musicURL, Metrics: map[string]float64{}}
			if n, ok := m["video_count"].(float64); ok {
				entry.SampleCount = int(n)
			}
			if videos, ok := m["videos"].([]any); ok {
				for _, v := range videos {
					vm, _ := v.(map[string]any)
					v := makeVideo(vm)
					if v.URL != "" {
						entry.Examples = append(entry.Examples, v)
					}
				}
			}
			if entry.SampleCount < 0 || entry.SampleCount > len(entry.Examples) || raw.Basis != "search_sample" {
				return snap, errors.New("音乐样本口径无效")
			}
			entry.Item.Metrics["sample_video_count"] = float64(entry.SampleCount)
		}
		if entry.Item.Title == "" || seen[entry.Item.ExternalID] {
			continue
		}
		seen[entry.Item.ExternalID] = true
		entry.Item.ID = stableID("item", []string{source, entry.Item.ExternalID})
		entry.Item.SourceID = source
		entry.Item.UpstreamID = "douyin-" + kind
		entry.Item.Kind = kind
		entry.Item.ObservedAt = observed
		entry.Item.Freshness = "unknown"
		entry.Item.MetricScope = "关键词探索样本，不代表抖音全站热门排名"
		entry.Item.Evidence = map[string]any{"basis": "search_sample", "query": query, "sample_size": snap.SampleSize, "sample_count": entry.SampleCount, "examples": entry.Examples, "author": entry.Author}
		snap.Entries = append(snap.Entries, entry)
		if len(snap.Entries) >= 60 {
			break
		}
	}
	if kind == "video" {
		snap.SampleSize = len(snap.Entries)
	}
	return snap, nil
}

func listTrends(s *store, in input) (any, error) {
	if _, err := requireTrendProfile(s, in.ProfileID); err != nil {
		return nil, err
	}
	if !validTrendKind(in.Kind) {
		in.Kind = "topic"
	}
	all, err := readTrendSnapshots(s, in.ProfileID, in.Kind)
	if err != nil {
		return nil, err
	}
	var current *TrendSnapshot
	history := []map[string]any{}
	for i := range all {
		snap := &all[i]
		history = append(history, map[string]any{"id": snap.ID, "kind": snap.Kind, "query": snap.Query, "observed_at": snap.ObservedAt, "board_updated_at": snap.BoardUpdatedAt, "count": len(snap.Entries)})
		if current == nil && (in.ID == "" || in.ID == snap.ID) {
			current = snap
		}
	}
	var status TrendStatus
	_ = s.get("trend_status", trendKey(in.ProfileID, in.Kind), &status)
	actions := map[string]any{}
	rows, err := s.list("trend_action", 1000)
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		var a trendMusicAction
		if json.Unmarshal(r, &a) == nil && a.ProfileID == in.ProfileID {
			actions[a.ItemID] = a
		}
	}
	videoRows, err := s.list("trend_video_action", 1000)
	if err != nil {
		return nil, err
	}
	for _, r := range videoRows {
		var a trendVideoAction
		if json.Unmarshal(r, &a) == nil && a.ProfileID == in.ProfileID {
			actions[a.ItemID] = a
		}
	}
	return map[string]any{"snapshot": current, "history": history, "status": status, "actions": actions}, nil
}

func requireTrendVideo(s *store, in input) (SourceItem, error) {
	var item SourceItem
	if err := s.get("item", in.ID, &item); err != nil || item.Kind != "video" || item.SourceID != trendKey(in.ProfileID, "video") {
		return item, errors.New("视频不属于当前创作配置")
	}
	return item, nil
}
func saveTrendVideo(s *store, in input) (any, error) {
	if _, err := requireTrendVideo(s, in); err != nil {
		return nil, err
	}
	key := stableID("video-action", []string{in.ProfileID, in.ID})
	a := trendVideoAction{ItemID: in.ID, ProfileID: in.ProfileID}
	if err := s.get("trend_video_action", key, &a); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	a.Saved, a.UpdatedAt = in.Saved, nowUTC()
	_, err := s.put("trend_video_action", key, a)
	return a, err
}
func recordVideoReceipt(s *store, in input) (any, error) {
	item, err := requireTrendVideo(s, in)
	if err != nil {
		return nil, err
	}
	if in.Mode != "audio" && in.Mode != "video" {
		return nil, errors.New("采集类型无效")
	}
	out := trendReceipt(in)
	id := valueText(out["job_id"])
	if !regexp.MustCompile(`^acq-[a-f0-9]{32}$`).MatchString(id) || valueText(out["url"]) != item.URL {
		return nil, errors.New("采集回执与所选视频不匹配")
	}
	if (in.Mode == "audio") != (valueText(out["purpose"]) == "bgm") {
		return nil, errors.New("采集回执类型不匹配")
	}
	key := stableID("video-action", []string{in.ProfileID, in.ID})
	a := trendVideoAction{ItemID: in.ID, ProfileID: in.ProfileID}
	if err = s.get("trend_video_action", key, &a); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	receipt := &trendMusicAction{ItemID: in.ID, ProfileID: in.ProfileID, JobID: id, Status: valueText(out["status"]), Message: valueText(out["message"]), UpdatedAt: nowUTC()}
	receipt.Files, _ = out["files"].([]any)
	if in.Mode == "audio" {
		a.Audio = receipt
	} else {
		a.Video = receipt
	}
	a.UpdatedAt = nowUTC()
	_, err = s.put("trend_video_action", key, a)
	return a, err
}

// Scheduled workflows supply step outputs; interactive actions supply the
// original media-library receipt directly. Both use the same identity checks.
func trendReceipt(in input) map[string]any {
	if in.Receipt != nil {
		return in.Receipt
	}
	steps, _ := in.WorkflowContext["steps"].(map[string]any)
	out, _ := steps[in.SampleStep].(map[string]any)
	return out
}
func saveTrendMusic(s *store, in input) (any, error) {
	var item SourceItem
	if err := s.get("item", in.ID, &item); err != nil {
		return nil, errors.New("音乐引用不存在")
	}
	if item.Kind != "music" || item.SourceID != trendKey(in.ProfileID, "music") {
		return nil, errors.New("音乐不属于当前创作配置")
	}
	key := stableID("music-action", []string{in.ProfileID, in.ID})
	var a trendMusicAction
	err := s.get("trend_action", key, &a)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	a.ItemID = in.ID
	a.ProfileID = in.ProfileID
	a.Saved = in.Saved
	a.UpdatedAt = nowUTC()
	_, err = s.put("trend_action", key, a)
	return a, err
}
func recordMusicReceipt(s *store, in input) (any, error) {
	steps, _ := in.WorkflowContext["steps"].(map[string]any)
	out, _ := steps[in.SampleStep].(map[string]any)
	if out == nil {
		return nil, errors.New("媒体库没有返回采集回执，请查看运行记录")
	}
	id := valueText(out["job_id"])
	if !regexp.MustCompile(`^acq-[a-f0-9]{32}$`).MatchString(id) {
		return nil, errors.New("媒体库回执缺少任务编号")
	}
	var item SourceItem
	if err := s.get("item", in.ID, &item); err != nil || item.SourceID != trendKey(in.ProfileID, "music") {
		return nil, errors.New("音乐引用不属于当前配置")
	}
	key := stableID("music-action", []string{in.ProfileID, in.ID})
	a := trendMusicAction{ItemID: in.ID, ProfileID: in.ProfileID}
	_ = s.get("trend_action", key, &a)
	a.JobID = id
	a.Status = valueText(out["status"])
	a.UpdatedAt = nowUTC()
	a.Files, _ = out["files"].([]any)
	_, err := s.put("trend_action", key, a)
	return a, err
}
