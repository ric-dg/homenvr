//go:build windows

package main

import (
	"fmt"
	"os/exec"
)

// showNotification displays a Windows toast notification via PowerShell.
// Works on Windows 10+ without any external dependencies.
func showNotification(title, msg string) {
	// Escape single quotes in title and message for PowerShell string literals.
	escapedTitle := escapePS(title)
	escapedMsg := escapePS(msg)

	psScript := fmt.Sprintf(
		`[Windows.UI.Notifications.ToastNotificationManager, Windows.UI.Notifications, ContentType = WindowsRuntime] | Out-Null
[Windows.Data.Xml.Dom.XmlDocument, Windows.Data.Xml.Dom, ContentType = WindowsRuntime] | Out-Null
$template = @"
<toast duration="short">
  <visual>
    <binding template="ToastGeneric">
      <text>%s</text>
      <text>%s</text>
    </binding>
  </visual>
</toast>
"@
$xml = New-Object Windows.Data.Xml.Dom.XmlDocument
$xml.LoadXml($template)
$toast = [Windows.UI.Notifications.ToastNotification]::new($xml)
[Windows.UI.Notifications.ToastNotificationManager]::CreateToastNotifier("HomeNVR").Show($toast)`,
		escapedTitle, escapedMsg,
	)

	cmd := exec.Command("powershell", "-NoProfile", "-NonInteractive", "-Command", psScript)
	cmd.Start() //nolint:errcheck
}

func escapePS(s string) string {
	// PowerShell here-strings don't need quote escaping, but the XML
	// template needs < and > escaped if they appear in the text.
	result := ""
	for _, r := range s {
		switch r {
		case '<':
			result += "&lt;"
		case '>':
			result += "&gt;"
		case '&':
			result += "&amp;"
		default:
			result += string(r)
		}
	}
	return result
}
