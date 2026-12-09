package main

import (
	"errors"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const creativeLockTimeout = 90 * time.Second

var creativeMutationLocks sync.Map
var creativeMutationHeld sync.Map

func lockCreativeMutation(root, creativeID string) (func(), error) {
	return lockCreativeMutationWithTimeout(root, creativeID, creativeLockTimeout)
}

func lockCreativeMutationIfNeeded(root, creativeID string) (func(), error) {
	if creativeMutationIsHeld(root, creativeID) {
		return func() {}, nil
	}
	return lockCreativeMutation(root, creativeID)
}

func lockCreativeMutationWithTimeout(root, creativeID string, timeout time.Duration) (func(), error) {
	key := creativeMutationKey(root, creativeID)
	value, _ := creativeMutationLocks.LoadOrStore(key, &sync.Mutex{})
	mutex := value.(*sync.Mutex)
	acquired := make(chan struct{})
	go func() {
		mutex.Lock()
		close(acquired)
	}()
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case <-acquired:
	case <-timer.C:
		return nil, errors.New("creative is busy; retry after the current write finishes")
	}
	fileUnlock, err := acquireCreativeFileLock(root, creativeID, timeout)
	if err != nil {
		mutex.Unlock()
		return nil, err
	}
	markCreativeMutationHeld(root, creativeID, true)
	return func() {
		markCreativeMutationHeld(root, creativeID, false)
		fileUnlock()
		mutex.Unlock()
	}, nil
}

func creativeMutationKey(root, creativeID string) string {
	return filepath.Clean(root) + "\x00" + strings.TrimSpace(creativeID)
}

func markCreativeMutationHeld(root, creativeID string, held bool) {
	if held {
		creativeMutationHeld.Store(creativeMutationKey(root, creativeID), true)
		return
	}
	creativeMutationHeld.Delete(creativeMutationKey(root, creativeID))
}

func creativeMutationIsHeld(root, creativeID string) bool {
	_, ok := creativeMutationHeld.Load(creativeMutationKey(root, creativeID))
	return ok
}

func creativeLockPath(root, creativeID string) (string, error) {
	id := strings.TrimSpace(creativeID)
	if !strings.HasPrefix(id, "creative-") || !idPattern.MatchString(id) {
		return "", errors.New("invalid creative_id")
	}
	return filepath.Join(creativeRoot(root, id), ".mutation.lock"), nil
}

func ensureCreativeSnapshot(root, creativeID, expected string) error {
	if strings.TrimSpace(expected) == "" {
		return nil
	}
	item, err := loadCreative(root, creativeID)
	if err != nil {
		return err
	}
	if item.UpdatedAt != expected {
		return errors.New("creative was changed; refresh creative.get before writing")
	}
	return nil
}

func isCreativeSnapshotError(err error) bool {
	return err != nil && strings.Contains(err.Error(), "creative was changed")
}

// Capabilities that perform a creative read-modify-write. Keep this list
// explicit so read-only inspection can run concurrently while all writers
// share the same file lock.
func creativeMutationCapability(method string) bool {
	switch method {
	case "media.workbench.creative.code-plan",
		"media.workbench.library.apply",
		"media.workbench.creative.ai-draft.plan",
		"media.workbench.creative.ai-draft.apply",
		"media.workbench.creative.ai-draft.undo",
		"media.workbench.creative.update",
		"media.workbench.creative.approve",
		"media.workbench.creative.materialize",
		"media.workbench.storyboard.grid.update",
		"media.workbench.atelier.canvas.save",
		"media.workbench.canvas.v2.save",
		"media.workbench.canvas.action-plan.apply",
		"media.workbench.canvas.action-plan.execute",
		"media.workbench.canvas.action-plan.recover",
		"media.workbench.canvas.action-plan.retry",
		"media.workbench.canvas.action-plan.cancel",
		"media.workbench.canvas.action-plan.undo",
		"media.workbench.atelier.proposal.create",
		"media.workbench.atelier.proposal.apply",
		"media.workbench.atelier.proposal.undo",
		"media.workbench.atelier.proposal.reject",
		"media.workbench.shot.proposal.create",
		"media.workbench.shot.proposal.apply",
		"media.workbench.continuity.review.update",
		"media.workbench.continuity.policy.set",
		"media.workbench.native-audio.import",
		"media.workbench.shot.identity.confirm",
		"media.workbench.shot.assign",
		"media.workbench.shot.produce",
		"media.workbench.shot.attach-asset",
		"media.workbench.shot.source.link",
		"media.workbench.shot.resource.link",
		"media.workbench.shot.video-job",
		"media.workbench.shot.take",
		"media.workbench.shot.take.qa",
		"media.workbench.shot.qa-batch",
		"media.workbench.timeline.from-creative":
		return true
	default:
		return false
	}
}
