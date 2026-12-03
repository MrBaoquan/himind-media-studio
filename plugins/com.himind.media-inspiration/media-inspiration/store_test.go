package main

import (
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
)

func TestConcurrentRevisionsCommitWithoutLostWrites(t *testing.T) {
	t.Setenv("HIMIND_PLUGIN_DATA_ROOT", t.TempDir())
	workspace := t.TempDir()
	first, err := openStore(workspace)
	if err != nil {
		t.Fatal(err)
	}
	defer first.close()
	second, err := openStore(workspace)
	if err != nil {
		t.Fatal(err)
	}
	defer second.close()
	var wg sync.WaitGroup
	failures := make(chan error, 16)
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			s := first
			if n%2 == 1 {
				s = second
			}
			_, err := s.put("profile", "shared", map[string]int{"n": n})
			if err != nil {
				failures <- err
			}
		}(i)
	}
	wg.Wait()
	close(failures)
	for err := range failures {
		t.Fatal(err)
	}
	var revision, count int
	if err = first.db.QueryRow("SELECT revision FROM records WHERE kind='profile' AND id='shared'").Scan(&revision); err != nil {
		t.Fatal(err)
	}
	if err = first.db.QueryRow("SELECT COUNT(*) FROM revisions WHERE kind='profile' AND id='shared'").Scan(&count); err != nil {
		t.Fatal(err)
	}
	if revision != 16 || count != 16 {
		t.Fatalf("lost history: current=%d history=%d", revision, count)
	}
}

func TestSnapshotDigestUsesActualBytesAndRejectsOverwrite(t *testing.T) {
	t.Setenv("HIMIND_PLUGIN_DATA_ROOT", t.TempDir())
	s, err := openStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.close()
	artifact, err := s.artifact("context-one", "context", map[string]string{"title": "资料"})
	if err != nil {
		t.Fatal(err)
	}
	path := strings.TrimPrefix(artifact["uri"].(string), "file:///")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if artifact["sha256"] != bytesDigest(data) {
		t.Fatal("artifact digest does not match actual bytes")
	}
	if _, err = s.artifact("context-one", "context", map[string]string{"title": "覆盖"}); err == nil {
		t.Fatal("immutable snapshot was overwritten")
	}
}

func TestStoreSeparatesWorkspacesAndFeedback(t *testing.T) {
	t.Setenv("HIMIND_PLUGIN_DATA_ROOT", t.TempDir())
	one, err := openStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer one.close()
	two, err := openStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer two.close()
	if one.root == two.root {
		t.Fatal("workspaces share private data")
	}
	if _, err = one.put("feedback", "idea-one", map[string]string{"state": "saved"}); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 3; i++ {
		if _, err = one.put("digest", "today", map[string]string{"revision": fmt.Sprint(i)}); err != nil {
			t.Fatal(err)
		}
	}
	var feedback map[string]string
	if err = one.get("feedback", "idea-one", &feedback); err != nil || feedback["state"] != "saved" {
		t.Fatal("regeneration lost feedback", err)
	}
	if err = two.get("feedback", "idea-one", &feedback); err == nil {
		t.Fatal("private feedback leaked across workspaces")
	}
}
