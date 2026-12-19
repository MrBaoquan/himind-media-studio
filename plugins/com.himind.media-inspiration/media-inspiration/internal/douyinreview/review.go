package douyinreview

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

type reviewService struct {
	cli      cliRunner
	dataRoot string
	now      func() time.Time
}

type snapshot struct {
	State        string `json:"state"`
	Days         int    `json:"days"`
	ObservedAt   string `json:"observed_at"`
	Works        []work `json:"works"`
	ListPartial  bool   `json:"list_partial,omitempty"`
	NextCursor   int64  `json:"next_cursor,omitempty"`
	DetailMisses int    `json:"detail_misses,omitempty"`
}

type observation struct {
	ObservedAt string            `json:"observed_at"`
	Metrics    map[string]string `json:"metrics"`
}

func (s reviewService) call(ctx context.Context, method string, in input) (any, error) {
	method = strings.Replace(method, "media.inspiration.douyin.", "media.douyin.", 1)
	switch method {
	case "media.douyin.connection.status":
		return s.status(ctx)
	case "media.douyin.connection.begin":
		return s.login(ctx, false)
	case "media.douyin.connection.complete":
		return s.login(ctx, true)
	}

	account, err := s.account(ctx, in.AccountKey)
	if err != nil {
		return nil, err
	}
	switch method {
	case "media.douyin.work.sync":
		if !validDays(in.Days) {
			return nil, fail("INVALID_RANGE", "请选择全部作品或最近 7、30、90 天")
		}
		return s.sync(ctx, account.AccountKey, in.Days, in.Resume)
	case "media.douyin.work.snapshot":
		if !validDays(in.Days) {
			return nil, fail("INVALID_RANGE", "请选择全部作品或最近 7、30、90 天")
		}
		result, err := s.latest(account.AccountKey, in.Days)
		if errors.Is(err, os.ErrNotExist) {
			return record{"state": "empty"}, nil
		}
		return result, err
	case "media.douyin.work.history":
		if positiveID(in.WorkID) != in.WorkID || in.WorkID == "" {
			return nil, fail("INVALID_WORK", "请选择有效作品")
		}
		return s.history(account.AccountKey, in.WorkID)
	case "media.douyin.comment.list":
		return s.comments(ctx, account.AccountKey, in)
	default:
		return nil, fail("UNKNOWN_METHOD", "未知能力")
	}
}

func (s reviewService) account(ctx context.Context, expected string) (connection, error) {
	state, err := s.status(ctx)
	if err != nil {
		return state, err
	}
	switch state.State {
	case "cli_missing":
		return state, fail("CLI_MISSING", "未找到抖音开放 CLI")
	case "login_required":
		return state, fail("AUTH_REQUIRED", "请先连接抖音账号")
	}
	if expected == "" || state.AccountKey != expected {
		return state, fail("ACCOUNT_CHANGED", "当前抖音账号已变化，请刷新后继续")
	}
	return state, nil
}

var workRanges = []int{0, 7, 30, 90}

func validDays(days int) bool {
	for _, daysOption := range workRanges {
		if days == daysOption {
			return true
		}
	}
	return false
}

func (s reviewService) sync(ctx context.Context, account string, days int, resume bool) (snapshot, error) {
	query, cancel := context.WithTimeout(ctx, 55*time.Second)
	defer cancel()
	now := s.now()
	var cutoff int64
	if days != 0 {
		cutoff = now.AddDate(0, 0, -days).UnixMilli()
	}
	cursor := now.UnixMilli()
	result := snapshot{State: "ready", Days: days, ObservedAt: now.UTC().Format(time.RFC3339), Works: []work{}}
	if resume {
		previous, err := s.latest(account, days)
		if err != nil {
			return snapshot{}, fail("SYNC_RESUME_UNAVAILABLE", "没有待继续的同步，请重新同步")
		}
		if previous.NextCursor == 0 {
			return previous, nil
		}
		result.Works = previous.Works
		result.DetailMisses = previous.DetailMisses
		cursor = previous.NextCursor
	}
	firstNew := len(result.Works)
	positions := map[string]int{}
	for index, item := range result.Works {
		positions[item.ID] = index
	}
	for page := 0; page < 4; page++ {
		params := record{"Count": 30, "MaxTime": cursor}
		if cutoff > 0 {
			params["MinTime"] = cutoff
		}
		data, _ := json.Marshal(params)
		reply, err := s.cli(query, "video", "list", "--data", string(data))
		if err != nil {
			if page == 0 {
				return snapshot{}, err
			}
			result.ListPartial = true
			result.NextCursor = cursor
			break
		}
		batch, pagination, err := parseWorks(reply)
		if err != nil {
			if page == 0 {
				return snapshot{}, err
			}
			result.ListPartial = true
			result.NextCursor = cursor
			break
		}
		for _, item := range batch {
			if _, duplicate := positions[item.ID]; !duplicate {
				item.ObservedAt = result.ObservedAt
				positions[item.ID] = len(result.Works)
				result.Works = append(result.Works, item)
			}
		}
		next := numberField(pagination, "Cursor", "cursor", "NextCursor", "next_cursor")
		more := moreRows(pagination)
		if !more && field(pagination, "HasMore", "has_more", "hasMore") == nil {
			more = next > cutoff && next < cursor
		}
		if !more || (next > 0 && next <= cutoff) {
			break
		}
		if next <= 0 || next >= cursor {
			if page == 0 && len(result.Works) == firstNew {
				return snapshot{}, fail("RESPONSE_FORMAT", "抖音返回了无效的作品分页游标")
			}
			result.ListPartial = true
			break
		}
		if page == 3 {
			result.NextCursor = next
			break
		}
		cursor = next
	}
	for start := firstNew; start < len(result.Works); start += 20 {
		end := min(start+20, len(result.Works))
		batch := result.Works[start:end]
		ids := make([]json.Number, 0, len(batch))
		allowed := map[string]bool{}
		for _, item := range batch {
			ids = append(ids, json.Number(item.ID))
			allowed[item.ID] = true
		}
		data, _ := json.Marshal(record{"VideoIds": ids})
		reply, err := s.cli(query, "video", "get", "--data", string(data))
		if err != nil {
			result.DetailMisses += len(batch)
			continue
		}
		details, _, err := parseWorks(reply)
		if err == nil {
			for _, detail := range details {
				if allowed[detail.ID] {
					i := positions[detail.ID]
					result.Works[i] = mergeWork(result.Works[i], detail)
					delete(allowed, detail.ID)
				}
			}
		}
		result.DetailMisses += len(allowed)
	}
	if _, err := s.account(ctx, account); err != nil {
		return snapshot{}, err
	}
	sortWorks(result.Works)
	if err := s.save(account, now, result); err != nil {
		return snapshot{}, fail("SNAPSHOT_SAVE_FAILED", "作品已查询，本地快照保存失败")
	}
	return result, nil
}

func (s reviewService) comments(ctx context.Context, account string, in input) (any, error) {
	if in.WorkID == "" || positiveID(in.WorkID) != in.WorkID || (in.Cursor != "" && positiveID(in.Cursor) != in.Cursor) {
		return nil, fail("INVALID_WORK", "请选择有效作品")
	}
	found := false
	for _, days := range workRanges {
		latest, err := s.latest(account, days)
		if err != nil {
			continue
		}
		for _, item := range latest.Works {
			found = found || item.ID == in.WorkID
		}
	}
	if !found {
		return nil, fail("WORK_NOT_SYNCED", "请先同步这个账号的作品")
	}
	cursor := in.Cursor
	if cursor == "" {
		cursor = "0"
	}
	reply, err := s.cli(ctx, "comment", "list", "--video-id", in.WorkID, "--page-size", "20", "--page-token", cursor)
	if err != nil {
		return nil, err
	}
	items, next, err := parseComments(reply)
	if err != nil {
		return nil, err
	}
	if _, err := s.account(ctx, account); err != nil {
		return nil, err
	}
	if next == cursor {
		next = ""
	}
	return record{"state": "ready", "items": items, "next_cursor": next}, nil
}

func (s reviewService) snapshotDir(account string, days int) (string, error) {
	if !filepath.IsAbs(s.dataRoot) || len(account) != 64 || strings.IndexFunc(account, func(r rune) bool {
		return !strings.ContainsRune("0123456789abcdef", r)
	}) != -1 {
		return "", fail("STORAGE_UNAVAILABLE", "插件数据目录不可用")
	}
	return filepath.Join(s.dataRoot, "snapshots", account, strconv.Itoa(days)), nil
}

func (s reviewService) save(account string, at time.Time, result snapshot) error {
	dir, err := s.snapshotDir(account, result.Days)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	file, err := os.CreateTemp(dir, ".snapshot-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	writeErr := json.NewEncoder(file).Encode(result)
	closeErr := file.Close()
	if err := errors.Join(writeErr, closeErr); err != nil {
		return err
	}
	return os.Rename(file.Name(), filepath.Join(dir, at.UTC().Format("20060102T150405.000000000")+".json"))
}

func (s reviewService) snapshots(account string, days int, limit int) ([]snapshot, error) {
	dir, err := s.snapshotDir(account, days)
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	result := make([]snapshot, 0, limit)
	for i := len(entries) - 1; i >= 0 && len(result) < limit; i-- {
		entry := entries[i]
		if entry.IsDir() || entry.Type()&os.ModeSymlink != 0 || filepath.Ext(entry.Name()) != ".json" {
			continue
		}
		file, err := os.Open(filepath.Join(dir, entry.Name()))
		if err != nil {
			return nil, err
		}
		var item snapshot
		decodeErr := json.NewDecoder(file).Decode(&item)
		file.Close()
		if decodeErr != nil {
			return nil, decodeErr
		}
		result = append(result, item)
	}
	return result, nil
}

func (s reviewService) latest(account string, days int) (snapshot, error) {
	list, err := s.snapshots(account, days, 1)
	if err != nil {
		return snapshot{}, err
	}
	if len(list) == 0 {
		return snapshot{}, os.ErrNotExist
	}
	return list[0], nil
}

func (s reviewService) history(account, id string) (any, error) {
	byTime := make(map[string]observation)
	for _, days := range workRanges {
		list, err := s.snapshots(account, days, 30)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		for _, snapshot := range list {
			for _, item := range snapshot.Works {
				if item.ID == id && len(item.Metrics) > 0 {
					observedAt := item.ObservedAt
					if observedAt == "" {
						observedAt = snapshot.ObservedAt
					}
					byTime[observedAt] = observation{observedAt, item.Metrics}
				}
			}
		}
	}
	items := make([]observation, 0, len(byTime))
	for _, item := range byTime {
		items = append(items, item)
	}
	sort.Slice(items, func(i, j int) bool { return items[i].ObservedAt > items[j].ObservedAt })
	return record{"state": "ready", "items": items[:min(len(items), 30)]}, nil
}
