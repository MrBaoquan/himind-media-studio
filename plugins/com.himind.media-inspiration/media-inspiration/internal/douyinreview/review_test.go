package douyinreview

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestCLIPrefersAgentEnvironment(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "douyin-open-cli.exe")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HIMIND_ENV_JSON", `{"schema_version":1}`)
	t.Setenv(managedCLI, path)
	if resolved, err := cliPath(); err != nil || resolved != path {
		t.Fatalf("managed CLI resolution: %q, %v", resolved, err)
	}
	t.Setenv(managedCLI, "")
	legacy := filepath.Join(root, "douyin-open-cli", "bin")
	if err := os.MkdirAll(legacy, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(legacy, "douyin-open-cli.exe"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("LOCALAPPDATA", root)
	t.Setenv("PATH", root)
	var failure *reviewError
	if _, err := cliPath(); !errors.As(err, &failure) || failure.code != "CLI_MISSING" {
		t.Fatalf("expected managed dependency to remain missing, got %v", err)
	}
	s := reviewService{cli: runCLI}
	status, err := s.status(context.Background())
	if err != nil || status.State != "cli_missing" || !status.ManagedRuntime {
		t.Fatalf("unexpected dependency state: %+v, %v", status, err)
	}
	t.Setenv("HIMIND_ENV_JSON", `{"schema_version":1,"missing":[{"id":"douyin-open-cli","reason":"未知环境 id: douyin-open-cli"}]}`)
	if managedRuntimeAvailable() {
		t.Fatal("legacy host cannot manage a declared tool")
	}
	if resolved, err := cliPath(); err != nil || !filepath.IsAbs(resolved) {
		t.Fatalf("legacy CLI resolution: %q, %v", resolved, err)
	}
}

func reply(t *testing.T, data string) record {
	t.Helper()
	decoder := json.NewDecoder(strings.NewReader(data))
	decoder.UseNumber()
	var result record
	if err := decoder.Decode(&result); err != nil {
		t.Fatal(err)
	}
	return result
}

func TestSyncKeepsExactIDsAndMissingMetrics(t *testing.T) {
	const id = "7412345678912345678"
	const otherID = "7412345678912345679"
	now := time.UnixMilli(1800000000000)
	openID := "personal-account"
	var calls []string
	s := reviewService{dataRoot: t.TempDir(), now: func() time.Time { return now }}
	s.cli = func(_ context.Context, args ...string) (record, error) {
		command := strings.Join(args[:2], " ")
		calls = append(calls, command)
		switch command {
		case "auth status":
			return record{"data": record{"logged_in": true, "open_id": openID}}, nil
		case "video list":
			if strings.Contains(args[3], "1799999000000") {
				return reply(t, `{"ok":true,"data":{"AwemeList":[{"AwemeId":7412345678912345679,"Desc":"第二条作品"}],"HasMore":false}}`), nil
			}
			return reply(t, `{"ok":true,"data":{"AwemeList":[{"AwemeId":7412345678912345678,"Desc":"第一条作品","Statistics":{"CommentCount":0}}],"HasMore":true,"Cursor":1799999000000}}`), nil
		case "video get":
			if args[3] != `{"VideoIds":[7412345678912345678,7412345678912345679]}` {
				t.Fatal(args)
			}
			return reply(t, `{"ok":true,"data":{"data":{"VideoInfos":{"7412345678912345678":{"Statistics":{"PlayCount":9007199254740993,"DiggCount":null}}}}}}`), nil
		case "comment list":
			if args[3] != id || args[7] != "0" {
				t.Fatal(args)
			}
			return reply(t, `{"ok":true,"data":{"CommentList":[{"CommentID":7412345678912345111,"Text":"评论证据","User":{"Name":"不输出"}}],"HasMore":true,"Cursor":20}}`), nil
		default:
			t.Fatalf("unexpected CLI command %s", command)
			return nil, nil
		}
	}
	ctx := context.Background()
	account, err := s.status(ctx)
	if err != nil || len(account.AccountKey) != 64 || strings.Contains(account.AccountKey, openID) {
		t.Fatalf("unexpected account %#v %v", account, err)
	}
	calls = nil
	value, err := s.call(ctx, "media.douyin.work.sync", input{AccountKey: account.AccountKey, Days: 30})
	if err != nil {
		t.Fatal(err)
	}
	result := value.(snapshot)
	if !slices.Equal(calls, []string{"auth status", "video list", "video list", "video get", "auth status"}) {
		t.Fatal(calls)
	}
	if result.DetailMisses != 1 || result.ListPartial || len(result.Works) != 2 || result.Works[0].ID != otherID {
		t.Fatalf("unexpected result %+v", result)
	}
	metrics := result.Works[1].Metrics
	if len(metrics) != 2 || metrics["comments"] != "0" || metrics["views"] != "9007199254740993" {
		t.Fatal(metrics)
	}
	cached, err := s.latest(account.AccountKey, 30)
	if err != nil || cached.ObservedAt != result.ObservedAt {
		t.Fatalf("unexpected cache %+v %v", cached, err)
	}
	history, err := s.history(account.AccountKey, id)
	if err != nil || len(history.(record)["items"].([]observation)) != 1 {
		t.Fatalf("unexpected history %+v %v", history, err)
	}
	found, err := s.call(ctx, "media.douyin.comment.list", input{AccountKey: account.AccountKey, WorkID: id})
	if err != nil {
		t.Fatal(err)
	}
	commentData, _ := json.Marshal(found)
	if strings.Contains(string(commentData), "不输出") || !strings.Contains(string(commentData), `"next_cursor":"20"`) {
		t.Fatal(string(commentData))
	}
	openID = "different-account"
	calls = nil
	if _, err := s.call(ctx, "media.douyin.work.snapshot", input{AccountKey: account.AccountKey, Days: 30}); err == nil || !slices.Equal(calls, []string{"auth status"}) {
		t.Fatalf("unexpected cross-account read %v %v", calls, err)
	}
}

func TestSyncDoesNotReplaceSnapshotOnUnknownResponse(t *testing.T) {
	ctx := context.Background()
	now := time.UnixMilli(1800000000000)
	s := reviewService{dataRoot: t.TempDir(), now: func() time.Time { return now }}
	s.cli = func(_ context.Context, args ...string) (record, error) {
		switch args[0] {
		case "auth":
			return record{"data": record{"logged_in": true, "open_id": "personal-account"}}, nil
		default:
			return reply(t, `{"ok":true,"data":{"unexpected":[]}}`), nil
		}
	}
	account, err := s.status(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.save(account.AccountKey, now.Add(-time.Hour), snapshot{ObservedAt: "previous", Days: 30}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.sync(ctx, account.AccountKey, 30, false); err == nil {
		t.Fatal("accepted unsupported response shape")
	}
	cached, err := s.latest(account.AccountKey, 30)
	if err != nil || cached.ObservedAt != "previous" {
		t.Fatalf("unexpected cache %+v %v", cached, err)
	}
}

func TestOfficialNestedWorksAndResumeAcrossBatches(t *testing.T) {
	ctx := context.Background()
	start := time.UnixMilli(1800000000000)
	now := start
	page := 0
	s := reviewService{dataRoot: t.TempDir(), now: func() time.Time { return now }}
	s.cli = func(_ context.Context, args ...string) (record, error) {
		switch strings.Join(args[:2], " ") {
		case "auth status":
			return record{"data": record{"logged_in": true, "open_id": "test-account"}}, nil
		case "video list":
			request := reply(t, args[3])
			if _, constrained := request["MinTime"]; constrained {
				t.Fatal("all works must omit the lower bound")
			}
			expected := start.UnixMilli() - int64(page)*100000
			if numberField(request, "MaxTime") != expected {
				t.Fatalf("page %d: unexpected request %v", page, request)
			}
			page++
			id := json.Number(strconv.FormatInt(7412345678912345600+int64(page), 10))
			item := record{"ItemInfo": record{
				"BaseInfo":       record{"Id": id, "CreateTime": json.Number("1735689600"), "ItemTitle": "", "Desc": "样本"},
				"StatisticsInfo": record{"CommentCountI64": json.Number("0"), "DiggCountI64": json.Number("3")},
			}}
			return record{"ok": true, "data": record{"data": record{
				"HasMore": page < 5, "Cursor": json.Number(strconv.FormatInt(expected-100000, 10)), "AwemeList": []any{item},
			}}}, nil
		case "video get":
			items := map[string]any{}
			for _, id := range reply(t, args[3])["VideoIds"].([]any) {
				items[decimal(id)] = record{"ItemInfo": record{"StatisticsInfo": record{"ShareCountI64": json.Number("4")}}}
			}
			return record{"ok": true, "data": record{"data": record{"VideoInfo": items}}}, nil
		default:
			return nil, fail("UNEXPECTED_CLI", "unexpected command")
		}
	}
	account, err := s.status(ctx)
	if err != nil {
		t.Fatal(err)
	}
	batch, err := s.sync(ctx, account.AccountKey, 0, false)
	if err != nil || len(batch.Works) != 4 || batch.NextCursor != start.UnixMilli()-400000 || batch.ListPartial {
		t.Fatalf("unexpected first batch %+v %v", batch, err)
	}
	now = start.Add(time.Minute)
	final, err := s.sync(ctx, account.AccountKey, 0, true)
	if err != nil || len(final.Works) != 5 || final.NextCursor != 0 || final.DetailMisses != 0 {
		t.Fatalf("unexpected final batch %+v %v", final, err)
	}
	item := final.Works[4]
	if item.ID != "7412345678912345601" || item.Title != "样本" || item.ObservedAt != batch.ObservedAt ||
		item.PublishedAt != "2025-01-01T00:00:00Z" || item.Metrics["likes"] != "3" ||
		item.Metrics["comments"] != "0" || item.Metrics["shares"] != "4" || item.Metrics["views"] != "" {
		t.Fatalf("unexpected normalized work %+v", item)
	}
	history, err := s.history(account.AccountKey, item.ID)
	if err != nil || len(history.(record)["items"].([]observation)) != 1 {
		t.Fatalf("unexpected history %+v %v", history, err)
	}
}
