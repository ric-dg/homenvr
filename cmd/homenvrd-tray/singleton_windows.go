//go:build windows

package main

import (
	"errors"
	"syscall"
	"unsafe"
)

var (
	kernel32         = syscall.NewLazyDLL("kernel32.dll")
	procCreateMutexW = kernel32.NewProc("CreateMutexW")
	procReleaseMutex = kernel32.NewProc("ReleaseMutex")
)

// trySingleton ensures only one tray instance runs per session using a
// named mutex. Returns false if another instance already holds it.
func trySingleton() bool {
	name, _ := syscall.UTF16PtrFromString("Global\\HomeNVR-Tray")
	h, _, err := procCreateMutexW.Call(0, 1, uintptr(unsafe.Pointer(name)))
	if h == 0 {
		return false
	}
	var errno syscall.Errno
	if errors.As(err, &errno) && errno == 183 { // ERROR_ALREADY_EXISTS
		procReleaseMutex.Call(h)
		return false
	}
	return true
}
