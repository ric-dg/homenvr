//go:build !windows

package main

import "log"

// showNotification displays a desktop notification.
// On non-Windows platforms, falls back to logging to stderr.
// Linux: could use notify-send or D-Bus org.freedesktop.Notifications.
// macOS: could use osascript or NSUserNotification.
func showNotification(title, msg string) {
	log.Printf("[%s] %s", title, msg)
}
