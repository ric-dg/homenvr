//go:build windows

package main

import (
	"os"
	"path/filepath"

	"golang.org/x/sys/windows/registry"
)

const autoStartKey = `Software\Microsoft\Windows\CurrentVersion\Run`
const autoStartName = "HomeNVR-Tray"

func isAutoStartEnabled() bool {
	key, err := registry.OpenKey(registry.CURRENT_USER, autoStartKey, registry.READ)
	if err != nil {
		return false
	}
	defer key.Close()

	val, _, err := key.GetStringValue(autoStartName)
	if err != nil || val == "" {
		return false
	}
	// Verify the entry still points to an existing file.
	_, err = os.Stat(val)
	return err == nil
}

func addAutoStart() {
	exe, err := os.Executable()
	if err != nil {
		return
	}

	// Resolve to absolute path (handle symlinks, etc.).
	exe, err = filepath.EvalSymlinks(exe)
	if err != nil {
		return
	}

	key, err := registry.OpenKey(registry.CURRENT_USER, autoStartKey, registry.SET_VALUE)
	if err != nil {
		// Try to create the key.
		key, _, err = registry.CreateKey(registry.CURRENT_USER, autoStartKey, registry.SET_VALUE)
		if err != nil {
			return
		}
	}
	defer key.Close()

	// Value format: "C:\path\to\homenvrd-tray.exe" -skip-verify
	val := `"` + exe + `"`
	if skipVerifyTLS {
		val += " -skip-verify"
	}
	if activeConfigPath != "" {
		val += ` -config "` + activeConfigPath + `"`
	}

	key.SetStringValue(autoStartName, val)
}

func removeAutoStart() {
	key, err := registry.OpenKey(registry.CURRENT_USER, autoStartKey, registry.SET_VALUE)
	if err != nil {
		return
	}
	defer key.Close()

	key.DeleteValue(autoStartName)
}
