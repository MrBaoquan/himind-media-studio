//go:build windows

package main

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"time"
	"unsafe"
)

const (
	lockfileFailImmediately = 0x00000001
	lockfileExclusiveLock   = 0x00000002
	errorLockViolation      = syscall.Errno(33)
)

var (
	kernel32         = syscall.NewLazyDLL("kernel32.dll")
	procLockFileEx   = kernel32.NewProc("LockFileEx")
	procUnlockFileEx = kernel32.NewProc("UnlockFileEx")
)

func acquireCreativeFileLock(root, creativeID string, timeout time.Duration) (func(), error) {
	path, err := creativeLockPath(root, creativeID)
	if err != nil {
		return nil, err
	}
	return acquireFilePathLock(path, timeout)
}

func acquireFilePathLock(path string, timeout time.Duration) (func(), error) {
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return nil, err
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	overlapped := new(syscall.Overlapped)
	deadline := time.Now().Add(timeout)
	for {
		result, _, callErr := procLockFileEx.Call(
			file.Fd(),
			lockfileExclusiveLock|lockfileFailImmediately,
			0,
			1,
			0,
			uintptr(unsafe.Pointer(overlapped)),
		)
		if result != 0 {
			break
		}
		if !errors.Is(callErr, errorLockViolation) && callErr != syscall.ERROR_IO_PENDING {
			file.Close()
			return nil, callErr
		}
		if time.Now().After(deadline) {
			file.Close()
			return nil, errors.New("creative is busy; retry after the current write finishes")
		}
		time.Sleep(20 * time.Millisecond)
	}
	return func() {
		_, _, _ = procUnlockFileEx.Call(
			file.Fd(),
			0,
			1,
			0,
			uintptr(unsafe.Pointer(overlapped)),
		)
		_ = file.Close()
	}, nil
}
