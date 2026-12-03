package main

import (
	"context"
	"encoding/json"
	"errors"
	"sort"
	"strings"
	"time"
)

func collect(ctx context.Context, s *store, sourceID string) (any, error) {
	return collectSelected(ctx, s, sourceID, nil)
}

func collectSelected(ctx context.Context, s *store, sourceID string, allowed map[string]bool) (any, error) {
	rows, err := s.list("source", 200)
	if err != nil {
		return nil, err
	}
	sources, err := decodeRows[Source](rows)
	if err != nil {
		return nil, err
	}
	results := []SourceResult{}
	total := 0
	for _, source := range sources {
		if !source.Enabled || (sourceID != "" && sourceID != source.ID) || (allowed != nil && !allowed[source.ID]) {
			continue
		}
		items, result := fetchSource(ctx, source)
		for _, item := range items {
			if _, err = s.put("item", item.ID, item); err != nil {
				return nil, err
			}
			observation := map[string]any{"item_id": item.ID, "source_id": item.SourceID, "upstream_id": item.UpstreamID, "observed_at": item.ObservedAt, "metrics": item.Metrics, "metric_scope": item.MetricScope}
			if _, err = s.put("observation", stableID("observation", observation), observation); err != nil {
				return nil, err
			}
		}
		if _, err = s.put("source_result", source.ID, result); err != nil {
			return nil, err
		}
		results = append(results, result)
		total += len(items)
	}
	return map[string]any{"source_results": results, "item_count": total, "observed_at": nowUTC()}, nil
}

func importItem(s *store, in input) (any, error) {
	if in.Item == nil {
		return nil, errors.New("缺少item")
	}
	var source Source
	if err := s.get("source", in.Item.SourceID, &source); err != nil {
		return nil, err
	}
	if source.Connector != "manual" {
		return nil, errors.New("手工导入需选择manual来源")
	}
	if strings.TrimSpace(in.Item.Title) == "" {
		return nil, errors.New("请填写内容标题")
	}
	items := normalizeItems([]SourceItem{*in.Item}, source, nowUTC())
	if len(items) != 1 {
		return nil, errors.New("内容链接或标题无效")
	}
	if _, err := s.put("item", items[0].ID, items[0]); err != nil {
		return nil, err
	}
	return map[string]any{"item": items[0]}, nil
}

func relevantScore(item SourceItem, profile CreatorProfile, keywords []string) int {
	text := strings.ToLower(item.Title + " " + item.Summary)
	for _, word := range profile.ExcludeKeywords {
		if word != "" && strings.Contains(text, strings.ToLower(word)) {
			return -1
		}
	}
	if item.Freshness == "stale" || item.Freshness == "future" {
		return -1
	}
	if item.Kind == "music" || item.Kind == "format" {
		return 1
	}
	all := append(append([]string{}, profile.Keywords...), keywords...)
	score := 0
	for _, word := range all {
		if word != "" && strings.Contains(text, strings.ToLower(word)) {
			score++
		}
	}
	if len(all) == 0 {
		return 1
	}
	return score
}

func prepareContext(ctx context.Context, s *store, in input) (any, error) {
	if len(in.ItemIDs) > 12 {
		return nil, errors.New("一次最多选择12条热点线索")
	}
	var profile CreatorProfile
	if err := s.get("profile", in.ProfileID, &profile); err != nil {
		return nil, errors.New("请先选择已保存的创作配置")
	}
	date := in.ReportDate
	if date == "" {
		date = time.Now().Format("2006-01-02")
	}
	if _, err := time.Parse("2006-01-02", date); err != nil {
		return nil, errors.New("report_date需为YYYY-MM-DD")
	}
	rows, err := s.list("subscription", 200)
	if err != nil {
		return nil, err
	}
	subscriptions, err := decodeRows[Subscription](rows)
	if err != nil {
		return nil, err
	}
	merged := Subscription{ID: "resolved", ProfileID: profile.ID}
	sourceSet := map[string]bool{}
	for _, sub := range subscriptions {
		if sub.ProfileID != profile.ID {
			continue
		}
		merged.Keywords = append(merged.Keywords, sub.Keywords...)
		for _, id := range sub.SourceIDs {
			sourceSet[id] = true
		}
		if sub.WindowDays > merged.WindowDays {
			merged.WindowDays = sub.WindowDays
		}
	}
	if len(sourceSet) == 0 {
		return nil, errors.New("当前创作配置尚未订阅来源")
	}
	if in.Refresh && len(in.ItemIDs) == 0 {
		if _, err = collectSelected(ctx, s, "", sourceSet); err != nil {
			return nil, err
		}
	}
	sourceRows, err := s.list("source", 200)
	if err != nil {
		return nil, err
	}
	sources, err := decodeRows[Source](sourceRows)
	if err != nil {
		return nil, err
	}
	enabled := map[string]bool{}
	for _, source := range sources {
		enabled[source.ID] = source.Enabled
	}
	for id := range sourceSet {
		merged.SourceIDs = append(merged.SourceIDs, id)
	}
	sort.Strings(merged.SourceIDs)
	rows, err = s.list("item", 2000)
	if err != nil {
		return nil, err
	}
	items, err := decodeRows[SourceItem](rows)
	if err != nil {
		return nil, err
	}
	selected := []SourceItem{}
	focused := map[string]bool{}
	for _, id := range in.ItemIDs {
		focused[id] = true
	}
	for _, item := range items {
		if len(focused) > 0 && !focused[item.ID] {
			continue
		}
		if !enabled[item.SourceID] || !sourceSet[item.SourceID] {
			continue
		}
		matched := false
		for _, sub := range subscriptions {
			if sub.ProfileID != profile.ID || !containsSource(sub.SourceIDs, item.SourceID) || (len(focused) == 0 && relevantScore(item, profile, sub.Keywords) <= 0) {
				continue
			}
			date := item.PublishedAt
			if date == "" {
				date = item.ObservedAt
			}
			published, parseErr := time.Parse(time.RFC3339Nano, date)
			if parseErr != nil || published.After(time.Now().Add(24*time.Hour)) || time.Since(published) > time.Duration(sub.WindowDays)*24*time.Hour {
				continue
			}
			matched = true
			break
		}
		if !matched {
			continue
		}
		selected = append(selected, item)
	}
	sort.SliceStable(selected, func(i, j int) bool {
		return relevantScore(selected[i], profile, merged.Keywords) > relevantScore(selected[j], profile, merged.Keywords)
	})
	if len(selected) > 60 {
		selected = selected[:60]
	}
	results := []SourceResult{}
	for _, id := range merged.SourceIDs {
		var result SourceResult
		if err := s.get("source_result", id, &result); err == nil {
			results = append(results, result)
		}
	}
	recent := []string{}
	rows, err = s.list("idea", 200)
	if err != nil {
		return nil, err
	}
	for _, raw := range rows {
		var idea Idea
		if err = json.Unmarshal(raw, &idea); err != nil {
			return nil, err
		}
		if idea.ProfileID == profile.ID {
			recent = append(recent, idea.Title)
		}
		if len(recent) >= 30 {
			break
		}
	}
	if len(focused) > 0 && len(selected) != len(focused) {
		return nil, errors.New("所选线索已过期、停用或不属于当前配置，请重新选择")
	}
	scope := ""
	if len(focused) > 0 {
		scope = "focused"
		profile.DailyLimit = 1
	}
	snapshot := ContextSnapshot{Scope: scope, Schema: schemaVersion, ReportDate: date, Profile: profile, ProfileSHA256: digest(profile), Subscription: merged, Items: selected, SourceResults: results, RecentIdeas: recent, CreatedAt: nowUTC()}
	snapshot.ID = stableID("context", snapshot)
	artifact, err := s.artifact(snapshot.ID, "media_inspiration_context", snapshot)
	if err != nil {
		return nil, err
	}
	artifact["artifact_id"] = "media-inspiration-context"
	if _, err = s.put("context", snapshot.ID, snapshot); err != nil {
		return nil, err
	}
	return map[string]any{"context": snapshot, "artifacts": []any{artifact}, "candidate_count": len(selected)}, nil
}

func containsSource(ids []string, id string) bool {
	for _, value := range ids {
		if value == id {
			return true
		}
	}
	return false
}
