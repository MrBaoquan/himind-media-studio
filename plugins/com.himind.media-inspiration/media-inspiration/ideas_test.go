package main

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"math/big"
	"path/filepath"
	"sync"
	"testing"
)

func ideaFixture(t *testing.T) (*store, ContextSnapshot, Idea) {
	t.Helper()
	t.Setenv("HIMIND_PLUGIN_DATA_ROOT", t.TempDir())
	s, err := openStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.close)
	snapshot := ContextSnapshot{Schema: schemaVersion, ID: "context-test", ReportDate: "2026-11-23", Profile: CreatorProfile{ID: "travel", Name: "旅行", Positioning: "城市", CreativePath: "short_montage", DurationSeconds: 10, DailyLimit: 6}, Items: []SourceItem{{ID: "item-one", SourceID: "city", Kind: "news", Title: "城市公共步道开放", URL: "https://example.org/one", PublishedAt: "2026-11-23T00:00:00Z"}, {ID: "music-one", Kind: "music", Title: "收藏音乐", MediaRef: map[string]any{"library_id": "music", "asset_id": "audio-one"}}}}
	if _, err := s.put("context", snapshot.ID, snapshot); err != nil {
		t.Fatal(err)
	}
	idea := Idea{Title: "城市步道", Angle: "从空中看城市变化", WhyNow: "公共步道开放", WhyRelevant: "城市生活", CreativePath: "short_montage", DurationSeconds: 10, SourceRefs: []string{"item-one"}, MusicRefs: []string{"music-one"}, AssetQueries: []string{"城市 航拍 步道"}, CopyCandidates: []CopyCandidate{{ID: "a", Main: "城市向水而生", Sub: "步道里的日常"}, {ID: "b", Main: "走进一座城", Sub: "沿着河流看家乡"}}}
	return s, snapshot, idea
}

func archiveFixture(t *testing.T, s *store, snapshot ContextSnapshot, ideas ...Idea) DailyDigest {
	t.Helper()
	value, err := archiveDigest(context.Background(), s, input{ContextID: snapshot.ID, Ideas: ideas, Summary: "本期城市话题"})
	if err != nil {
		t.Fatal(err)
	}
	return value.(map[string]any)["digest"].(DailyDigest)
}

func TestArchiveRejectsHallucinationsBeforeAnyWrites(t *testing.T) {
	s, snapshot, valid := ideaFixture(t)
	for _, mutate := range []func(*Idea){
		func(i *Idea) { i.SourceRefs = []string{"fabricated"} },
		func(i *Idea) { i.MusicRefs = []string{"item-one"} },
		func(i *Idea) { i.AssetRefs = []map[string]any{{"path": "invented.mp4"}} },
		func(i *Idea) { i.CopyCandidates = []CopyCandidate{{ID: "a", Main: "缺候选", Sub: "一个"}} },
		func(i *Idea) {
			i.Claims = []Claim{{ID: "claim", Text: "数据增加50%", EvidenceRefs: []string{"fabricated"}}}
		},
	} {
		data, _ := json.Marshal(valid)
		var invalid Idea
		json.Unmarshal(data, &invalid)
		mutate(&invalid)
		if _, err := archiveDigest(context.Background(), s, input{ContextID: snapshot.ID, Ideas: []Idea{valid, invalid}, Summary: "test"}); err == nil {
			t.Fatal("accepted fabricated or invalid candidate")
		}
	}
	var count int
	s.db.QueryRow("SELECT COUNT(*) FROM records WHERE kind IN ('idea','digest')").Scan(&count)
	if count != 0 {
		t.Fatalf("partial archive persisted: %d", count)
	}
}

func TestDigestListKeepsEverySameDayVersion(t *testing.T) {
	s, snapshot, idea := ideaFixture(t)
	first := archiveFixture(t, s, snapshot, idea)
	idea.CopyCandidates[0].Main = "新一版标题"
	second := archiveFixture(t, s, snapshot, idea)
	value, err := listDigests(s, input{ProfileID: snapshot.Profile.ID})
	if err != nil {
		t.Fatal(err)
	}
	items := value.(map[string]any)["digests"].([]DailyDigest)
	if len(items) != 2 || items[0].Revision != second.Revision || items[1].Revision != first.Revision {
		t.Fatal("same-day versions disappeared from history", items)
	}
	historical, err := getDigest(s, input{ID: first.ID, Revision: items[1].Revision, ProfileID: snapshot.Profile.ID})
	if err != nil {
		t.Fatal(err)
	}
	old := historical.(map[string]any)["ideas"].([]any)[0].(map[string]any)["idea"].(Idea)
	if old.CopyCandidates[0].Main != "城市向水而生" {
		t.Fatal("history showed current copy", old)
	}
}

func TestRegenerationPinsHistoryAndPreservesFeedbackAndAdoption(t *testing.T) {
	s, snapshot, idea := ideaFixture(t)
	first := archiveFixture(t, s, snapshot, idea)
	id := first.Ideas[0].ID
	if _, err := setFeedback(s, input{IdeaID: id, Feedback: "saved"}); err != nil {
		t.Fatal(err)
	}
	prepared, err := prepareAdoption(context.Background(), s, input{IdeaID: id, IdeaRevision: 1, CopyID: "a"})
	if err != nil {
		t.Fatal(err)
	}
	old := prepared.(map[string]any)["adoption"].(Adoption)
	idea.CopyCandidates[0].Main = "新的候选文字"
	second := archiveFixture(t, s, snapshot, idea)
	if second.Revision != 2 || second.Ideas[0].Revision != 2 {
		t.Fatal("regeneration did not create versions", second)
	}
	var historical Idea
	if err = readRecord(context.Background(), s.db, "idea", id, first.Ideas[0].Revision, &historical); err != nil {
		t.Fatal(err)
	}
	if historical.CopyCandidates[0].Main != "城市向水而生" {
		t.Fatal("old digest copy drifted")
	}
	got, err := getIdea(s, input{IdeaID: id})
	if err != nil {
		t.Fatal(err)
	}
	if got.(map[string]any)["feedback"].(IdeaFeedback).State != "saved" {
		t.Fatal("feedback overwritten")
	}
	retry, err := prepareAdoption(context.Background(), s, input{IdeaID: id, IdeaRevision: 1, CopyID: "a"})
	if err != nil {
		t.Fatal(err)
	}
	if digest(retry.(map[string]any)["idea_seed"]) != old.PayloadSHA256 {
		t.Fatal("adoption payload drifted")
	}
	if _, err = prepareAdoption(context.Background(), s, input{IdeaID: id, CopyID: "a"}); err == nil {
		t.Fatal("adopted floating latest revision")
	}
	if _, err = completeAdoption(context.Background(), s, input{AdoptionID: old.ID, Receipt: map[string]any{"creative_id": "fake"}}); err == nil {
		t.Fatal("invalid receipt marked adoption completed")
	}
	var pending Adoption
	s.get("adoption", old.ID, &pending)
	if pending.State != "prepared" {
		t.Fatal("failed import lost retry state")
	}
	hash := sha256.Sum256([]byte(old.ID))
	receipt := map[string]any{"adoption_id": old.ID, "creative_id": "creative-" + new(big.Int).SetBytes(hash[:16]).String(), "creative_revision": 1, "payload_sha256": old.PayloadSHA256}
	for i := 0; i < 2; i++ {
		if _, err = completeAdoption(context.Background(), s, input{AdoptionID: old.ID, Receipt: receipt}); err != nil {
			t.Fatal(err)
		}
	}
	s.get("adoption", old.ID, &pending)
	if pending.State != "completed" || pending.CreativeID == "" {
		t.Fatal("completion missing")
	}
	view, err := getDigest(s, input{ID: first.ID, Revision: 1})
	if err != nil {
		t.Fatal(err)
	}
	oldView := view.(map[string]any)["ideas"].([]any)[0].(map[string]any)["idea"].(Idea)
	if oldView.CopyCandidates[0].Main != "城市向水而生" {
		t.Fatal("historical UI projection used latest idea")
	}
}

func TestArchiveRetriesAcrossConnectionsAreIdempotent(t *testing.T) {
	s, snapshot, idea := ideaFixture(t)
	// Use another independent SQLite handle to the same workspace database.
	secondDB, err := openStoreFromRootForTest(s)
	if err != nil {
		t.Fatal(err)
	}
	defer secondDB.close()
	var wg sync.WaitGroup
	failures := make(chan error, 8)
	for n := 0; n < 8; n++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			target := s
			if n%2 == 1 {
				target = secondDB
			}
			_, err := archiveDigest(context.Background(), target, input{ContextID: snapshot.ID, Ideas: []Idea{idea}, Summary: "same"})
			if err != nil {
				failures <- err
			}
		}(n)
	}
	wg.Wait()
	close(failures)
	for err := range failures {
		t.Fatal(err)
	}
	var revision int
	if err = s.db.QueryRow("SELECT revision FROM records WHERE kind='digest'").Scan(&revision); err != nil {
		t.Fatal(err)
	}
	if revision != 1 {
		t.Fatalf("retry added revisions: %d", revision)
	}
}

func openStoreFromRootForTest(s *store) (*store, error) {
	db, err := sql.Open("sqlite", filepath.Join(s.root, "inspiration.db"))
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if _, err = db.Exec("PRAGMA busy_timeout=10000"); err != nil {
		db.Close()
		return nil, err
	}
	return &store{db: db, root: s.root}, nil
}

func TestIndependentProfilesAndExplicitWorkflowSteps(t *testing.T) {
	s, snapshot, idea := ideaFixture(t)
	first := archiveFixture(t, s, snapshot, idea)
	snapshot.ID = "context-software"
	snapshot.Profile.ID = "software"
	snapshot.Profile.CreativePath = "explainer"
	snapshot.Items[0].Title = "开发工具发布"
	idea.Title = "开发工具如何提效"
	idea.CreativePath = "explainer"
	s.put("context", snapshot.ID, snapshot)
	value, err := archiveDigest(context.Background(), s, input{ContextStep: "collect", IdeasStep: "generate", WorkflowContext: map[string]any{"steps": map[string]any{"collect": map[string]any{"context": map[string]any{"id": snapshot.ID}}, "generate": map[string]any{"ideas": []Idea{idea}, "summary": "软件选题"}}}})
	if err != nil {
		t.Fatal(err)
	}
	second := value.(map[string]any)["digest"].(DailyDigest)
	if first.ID == second.ID || first.Ideas[0].ID == second.Ideas[0].ID {
		t.Fatal("profiles share IDs")
	}
	if _, err = getIdea(s, input{IdeaID: first.Ideas[0].ID, ProfileID: "software"}); err == nil {
		t.Fatal("profile mismatch accepted")
	}
}
