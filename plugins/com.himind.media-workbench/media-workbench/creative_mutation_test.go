package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"himind-plugin/media-workbench/internal/himindjsonrpc"
)

func TestLockCreativeMutationSerializesConcurrentWriters(t *testing.T) {
	root := t.TempDir()
	const workers = 8
	var active int
	var peak int
	var mu sync.Mutex
	var wg sync.WaitGroup
	for index := 0; index < workers; index++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			unlock, err := lockCreativeMutation(root, "creative-lock-test")
			if err != nil {
				t.Error(err)
				return
			}
			defer unlock()
			mu.Lock()
			active++
			if active > peak {
				peak = active
			}
			mu.Unlock()
			time.Sleep(2 * time.Millisecond)
			mu.Lock()
			active--
			mu.Unlock()
		}()
	}
	wg.Wait()
	if peak != 1 {
		t.Fatalf("creative mutation lock allowed %d concurrent writers", peak)
	}
}

func TestEnsureCreativeSnapshotRejectsChangedRevisionToken(t *testing.T) {
	root := t.TempDir()
	item := seedShotCreative(t, root)
	if err := ensureCreativeSnapshot(root, item.ID, item.UpdatedAt); err != nil {
		t.Fatalf("matching snapshot should pass: %v", err)
	}
	if err := ensureCreativeSnapshot(root, item.ID, "2000-01-01T00:00:00Z"); err == nil {
		t.Fatal("stale snapshot should fail")
	}
}

func TestCreativeLockIsScopedByCreativeID(t *testing.T) {
	root := t.TempDir()
	unlockA, err := lockCreativeMutation(root, "creative-a")
	if err != nil {
		t.Fatal(err)
	}
	defer unlockA()
	done := make(chan struct{})
	go func() {
		unlockB, lockErr := lockCreativeMutation(root, "creative-b")
		if lockErr == nil {
			unlockB()
		}
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("different creative IDs must not block each other")
	}
}

func TestShotAttachAssetRejectsSecondWriterAfterFirstCommits(t *testing.T) {
	root := t.TempDir()
	item := seedShotCreative(t, root)
	if err := ensureCreativeSnapshot(root, item.ID, item.UpdatedAt); err != nil {
		t.Fatal(err)
	}
	unlock, err := lockCreativeMutation(root, item.ID)
	if err != nil {
		t.Fatal(err)
	}
	latest, err := loadCreative(root, item.ID)
	if err != nil {
		t.Fatal(err)
	}
	latest.Revision++
	if err := writeCreative(root, &latest); err != nil {
		t.Fatal(err)
	}
	unlock()
	advanced, err := loadCreative(root, item.ID)
	if err != nil {
		t.Fatal(err)
	}
	if advanced.UpdatedAt == item.UpdatedAt {
		t.Fatalf("fixture did not advance updated_at: %q", advanced.UpdatedAt)
	}
	if err := ensureCreativeSnapshot(root, item.ID, item.UpdatedAt); err == nil || !strings.Contains(err.Error(), "creative was changed") {
		t.Fatalf("stale writer should be rejected, got %v", err)
	}
}

func TestCreativeMutationLockWaitersCannotEnterTogether(t *testing.T) {
	root := t.TempDir()
	unlock, err := lockCreativeMutation(root, "creative-race")
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	entered := make(chan struct{}, 1)
	for i := 0; i < 3; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			inner, lockErr := lockCreativeMutation(root, "creative-race")
			if lockErr != nil {
				t.Error(lockErr)
				return
			}
			entered <- struct{}{}
			time.Sleep(time.Millisecond)
			<-entered
			inner()
		}()
	}
	time.Sleep(5 * time.Millisecond)
	unlock()
	wg.Wait()
	if len(entered) != 0 {
		t.Fatalf("mutation queue leaked %d active writers", len(entered))
	}
}
func TestNowProducesDistinctSubsecondTokens(t *testing.T) {
	first := now()
	time.Sleep(time.Microsecond)
	second := now()
	if first == second {
		t.Fatalf("updated_at tokens collided across microsecond writes: %q", first)
	}
	if !strings.Contains(first, ".") {
		t.Fatalf("updated_at should carry subsecond precision: %q", first)
	}
}
func TestCreativeUpdateHandlerRejectsConcurrentStaleSnapshot(t *testing.T) {
	root := t.TempDir()
	item := seedShotCreative(t, root)
	params := mustJSON(t, map[string]any{
		"workspace_root":      filepath.ToSlash(root),
		"creative_id":         item.ID,
		"expected_updated_at": item.UpdatedAt,
		"section":             "research",
		"value":               map[string]any{"mode": "none", "claims": []any{}, "sources": []any{}},
	})
	type result struct {
		err *himindjsonrpc.Error
	}
	results := make(chan result, 2)
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, rpcErr := handle(himindjsonrpc.Request{Method: "media.workbench.creative.update", Params: params})
			results <- result{err: rpcErr}
		}()
	}
	wg.Wait()
	close(results)
	successes, stale := 0, 0
	for outcome := range results {
		if outcome.err == nil {
			successes++
		} else if strings.Contains(outcome.err.Message, "creative was changed") {
			stale++
		} else {
			t.Fatalf("unexpected update error: %v", outcome.err)
		}
	}
	if successes != 1 || stale != 1 {
		t.Fatalf("expected one success and one stale rejection, got success=%d stale=%d", successes, stale)
	}
	loaded, err := loadCreative(root, item.ID)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Revision != item.Revision+1 {
		t.Fatalf("concurrent update wrote %d revisions, want 1", loaded.Revision-item.Revision)
	}
}
func TestCreativeFileLockBlocksSeparateProcess(t *testing.T) {
	root := t.TempDir()
	unlock, err := lockCreativeMutationWithTimeout(root, "creative-cross-process", 2*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	release := sync.OnceFunc(unlock)
	defer release()
	readyPath := filepath.Join(root, "probe-ready")
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	command := exec.Command(exe, "-test.v", "-test.run=^TestCreativeFileLockProbeProcess$")
	command.Env = append(os.Environ(),
		"HIMIND_LOCK_PROBE=1",
		"HIMIND_LOCK_ROOT="+root,
		"HIMIND_LOCK_READY="+readyPath,
	)
	var stdout bytes.Buffer
	command.Stdout = &stdout
	command.Stderr = os.Stderr
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if command.ProcessState == nil {
			_ = command.Process.Kill()
			_ = command.Wait()
		}
	})
	deadline := time.Now().Add(10 * time.Second)
	for {
		if _, err := os.Stat(readyPath); err == nil {
			break
		} else if !os.IsNotExist(err) {
			t.Fatal(err)
		}
		if time.Now().After(deadline) {
			t.Fatal("probe process did not become ready")
		}
		time.Sleep(5 * time.Millisecond)
	}
	time.Sleep(400 * time.Millisecond)
	release()
	if err := command.Wait(); err != nil {
		t.Fatalf("probe process failed: %v", err)
	}
	output := stdout.String()
	marker := strings.LastIndex(output, "WAIT=")
	if marker < 0 {
		t.Fatalf("probe did not report lock wait: %s", output)
	}
	waitValue := output[marker+len("WAIT="):]
	if end := strings.IndexAny(waitValue, " \r\n"); end >= 0 {
		waitValue = waitValue[:end]
	}
	waitSeconds, err := strconv.ParseFloat(waitValue, 64)
	if err != nil {
		t.Fatalf("parse probe wait %q: %v", waitValue, err)
	}
	if waitSeconds < 0.25 {
		t.Fatalf("cross-process wait too short: %.3fs", waitSeconds)
	}
}
func TestCreativeFileLockProbeProcess(t *testing.T) {
	if os.Getenv("HIMIND_LOCK_PROBE") != "1" {
		t.Skip("lock probe helper")
	}
	started := time.Now()
	if err := os.WriteFile(os.Getenv("HIMIND_LOCK_READY"), []byte("ready"), 0o644); err != nil {
		t.Fatal(err)
	}
	unlock, err := lockCreativeMutationWithTimeout(os.Getenv("HIMIND_LOCK_ROOT"), "creative-cross-process", 3*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()
	_, _ = os.Stdout.WriteString("\nWAIT=" + strconv.FormatFloat(time.Since(started).Seconds(), 'f', 3, 64) + "\n")
}
