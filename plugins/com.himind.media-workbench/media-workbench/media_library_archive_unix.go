//go:build !windows

package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
)

func lockArchiveIntent(root, id string) (func(), error) {
	if !idPattern.MatchString(id) {
		return nil, fmt.Errorf("归档任务编号无效")
	}
	path := filepath.Join(archiveDirectory(root), ".locks", id+".lock")
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		return nil, fmt.Errorf("ARCHIVE_RUNNING: %w", err)
	}
	return func() { f.Close() }, nil
}
func hideArchiveWorker(command *exec.Cmd) {}
