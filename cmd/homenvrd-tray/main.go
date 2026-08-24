// homenvrd-tray is a cross-platform system tray helper for the HomeNVR
// control panel. It runs in the logged-in user's session and talks to the
// panel's HTTP(S) API to show camera status and provide quick actions.
//
// Architecture:
//   - fyne.io/systray handles platform-specific tray icon creation, menu
//     display, and event routing (Win32 message loop on Windows, AppIndicator
//     on Linux, Cocoa on macOS).
//   - A goroutine polls /api/status every 3 s to update the tray icon state,
//     tooltip (with camera names), and balloon notifications on state change.
//   - Menu item state (enabled/disabled/checked) is updated on each poll,
//     eliminating the rebuild-race issues inherent in raw Win32 popup menus.
//
// Configuration is resolved in order (later wins):
//   1. Compiled defaults
//   2. Config file (tray.json next to the exe, or -config path)
//   3. Command-line flags
//
// Config file format (tray.json):
//
//	{
//	  "panel": "https://192.168.1.10:8080",
//	  "open_url": "http://192.168.1.10:8080",
//	  "skip_verify": true
//	}
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"runtime/debug"

	"fyne.io/systray"
)

// trayConfig is the JSON schema for tray.json.
type trayConfig struct {
	Panel      string `json:"panel"`
	OpenURL    string `json:"open_url"`
	SkipVerify *bool  `json:"skip_verify,omitempty"`
}

func main() {
	var (
		configPath  string
		panel       string
		openURL     string
		skipVerify  bool
		noSingleton bool
		showConfig  bool
	)

	flag.StringVar(&configPath, "config", "", "path to tray.json config file (default: auto-detect next to exe)")
	flag.StringVar(&panel, "panel", "", "control panel API base URL (e.g. https://127.0.0.1:8080)")
	flag.StringVar(&openURL, "open-url", "", "URL to open in browser (e.g. http://127.0.0.1:8080)")
	flag.BoolVar(&skipVerify, "skip-verify", false, "skip TLS certificate verification")
	flag.BoolVar(&noSingleton, "no-singleton", false, "allow multiple instances")
	flag.BoolVar(&showConfig, "print-config", false, "print resolved config and exit")
	flag.Parse()

	// --- Resolve config: defaults -> config file -> flags ---

	cfg := trayConfig{
		Panel:   "https://127.0.0.1:8080",
		OpenURL: "http://127.0.0.1:8080",
	}

	if cfgFile := findConfigFile(configPath); cfgFile != "" {
		activeConfigPath = cfgFile
		loadConfig(cfgFile, &cfg)
	}

	if panel != "" {
		cfg.Panel = panel
	}
	if openURL != "" {
		cfg.OpenURL = openURL
	}
	flag.Visit(func(f *flag.Flag) {
		if f.Name == "skip-verify" {
			cfg.SkipVerify = &skipVerify
		}
	})

	if showConfig {
		b, _ := json.MarshalIndent(cfg, "", "  ")
		fmt.Fprintln(os.Stdout, string(b))
		return
	}

	if !noSingleton && !trySingleton() {
		fatal("Another tray instance is already running.")
	}

	debug.SetGCPercent(50)
	debug.SetMemoryLimit(8 << 20)

	initHTTP(cfg)

	go func() {
		sig := make(chan os.Signal, 1)
		signal.Notify(sig, os.Interrupt)
		<-sig
		systray.Quit()
	}()

	systray.Run(onReady, onExit)
}

// findConfigFile locates the config file. If an explicit path was given and
// exists, use it. Otherwise look for tray.json next to the executable.
func findConfigFile(explicit string) string {
	if explicit != "" {
		if _, err := os.Stat(explicit); err == nil {
			return explicit
		}
		return ""
	}

	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	candidate := filepath.Join(filepath.Dir(exe), "tray.json")
	if _, err := os.Stat(candidate); err == nil {
		return candidate
	}
	return ""
}

// trayJSONPath returns the tray.json path next to a given executable path.
func trayJSONPath(exePath string) string {
	return filepath.Join(filepath.Dir(exePath), "tray.json")
}

// loadConfig reads a JSON config file and merges values into cfg.
func loadConfig(path string, cfg *trayConfig) {
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	var fileCfg trayConfig
	if err := json.Unmarshal(data, &fileCfg); err != nil {
		return
	}
	if fileCfg.Panel != "" {
		cfg.Panel = fileCfg.Panel
	}
	if fileCfg.OpenURL != "" {
		cfg.OpenURL = fileCfg.OpenURL
	}
	if fileCfg.SkipVerify != nil {
		cfg.SkipVerify = fileCfg.SkipVerify
	}
}

// onReady is called by systray.Run after the tray icon is created.
func onReady() {
	systray.SetTitle("HomeNVR")
	systray.SetIcon(iconForTheme(stateStarting, themeDark))

	initMenu()
	go pollStatus()
}

func onExit() {}
