//go:build windows

package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"unsafe"
)

var archiveLockFileEx = syscall.NewLazyDLL("kernel32.dll").NewProc("LockFileEx")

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
	overlapped := syscall.Overlapped{}
	r, _, e := archiveLockFileEx.Call(f.Fd(), 3, 0, 1, 0, uintptr(unsafe.Pointer(&overlapped)))
	if r == 0 {
		f.Close()
		return nil, fmt.Errorf("ARCHIVE_RUNNING: %v", e)
	}
	return func() { f.Close() }, nil
}
func hideArchiveWorker(command *exec.Cmd) {
	command.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
}
