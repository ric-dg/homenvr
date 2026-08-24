//go:build windows

package main

import (
	"golang.org/x/sys/windows/registry"
)

// detectTheme checks the Windows registry for the app theme preference.
// Returns themeLight if the user has light mode enabled, themeDark otherwise.
func detectTheme() iconTheme {
	key, err := registry.OpenKey(
		registry.CURRENT_USER,
		`Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`,
		registry.READ,
	)
	if err != nil {
		return themeDark
	}
	defer key.Close()

	val, _, err := key.GetIntegerValue("AppsUseLightTheme")
	if err != nil {
		return themeDark
	}
	if val == 1 {
		return themeLight
	}
	return themeDark
}
