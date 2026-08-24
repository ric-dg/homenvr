//go:build !windows

package main

import (
	"os"
	"path/filepath"
	"syscall"
)

// trySingleton ensures only one tray instance runs per session using a
// lock file. Returns false if another instance already holds the lock.
func trySingleton() bool {
	lockDir := filepath.Join(os.TempDir(), "homenvr-tray")
	if err := os.MkdirAll(lockDir, 0o700); err != nil {
		return true // can't create dir — let it run anyway
	}

	lockFile := filepath.Join(lockDir, "tray.lock")
	f, err := os.OpenFile(lockFile, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return true
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		return false // another instance holds the lock
	}
	// Lock held — file stays open for process lifetime; OS releases on exit.
	return true
}
