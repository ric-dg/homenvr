//go:build !windows

package main

// Auto-start is not implemented on non-Windows platforms.
// Linux: could use ~/.config/autostart/*.desktop
// macOS: could use ~/Library/LaunchAgents/*.plist

func isAutoStartEnabled() bool { return false }
func addAutoStart()            {}
func removeAutoStart()         {}
