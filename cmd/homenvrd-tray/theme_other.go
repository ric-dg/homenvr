//go:build !windows

package main

// detectTheme returns dark theme by default on non-Windows platforms.
// Linux/macOS theme detection can be added later (e.g. dconf, defaults).
func detectTheme() iconTheme {
	return themeDark
}
