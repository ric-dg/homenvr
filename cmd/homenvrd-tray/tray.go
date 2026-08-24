package main

import (
	"crypto/tls"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"

	"fyne.io/systray"
)

// ---------------------------------------------------------------------------
// Tray state
// ---------------------------------------------------------------------------

type trayState int

const (
	stateStarting     trayState = iota
	stateRunning
	stateDegraded
	stateDisconnected
)

// ---------------------------------------------------------------------------
// HTTP client + panel config
// ---------------------------------------------------------------------------

var (
	httpClient       *http.Client
	panelBase        string // API base (e.g. "https://127.0.0.1:8080")
	openURLBase      string // browser base (e.g. "http://127.0.0.1:8080")
	livePort         int    // go2rtc API port from /api/status (0 = unknown)
	daemonVersion    string // daemon version from /api/status
	pollInterval     = 3 * time.Second
	skipVerifyTLS    bool
	activeConfigPath string
)

func initHTTP(cfg trayConfig) {
	panelBase = strings.TrimRight(cfg.Panel, "/")
	openURLBase = strings.TrimRight(cfg.OpenURL, "/")
	skipVerifyTLS = cfg.SkipVerify != nil && *cfg.SkipVerify

	tc := &tls.Config{
		InsecureSkipVerify: skipVerifyTLS, //nolint:gosec // user explicitly opted in
	}
	httpClient = &http.Client{
		Timeout: 5 * time.Second,
		Transport: &http.Transport{
			TLSClientConfig:     tc,
			TLSHandshakeTimeout: 3 * time.Second,
			MaxIdleConns:        1,
			IdleConnTimeout:     30 * time.Second,
		},
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

// httpGet performs a GET request and returns the response body.
func httpGet(path string) ([]byte, error) {
	resp, err := httpClient.Get(panelBase + path)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}

	buf := make([]byte, 0, 4096)
	tmp := make([]byte, 2048)
	for {
		n, readErr := resp.Body.Read(tmp)
		buf = append(buf, tmp[:n]...)
		if readErr != nil {
			break
		}
	}
	return buf, nil
}

// httpPost sends a fire-and-forget POST.
func httpPost(path string) {
	httpClient.Post(panelBase+path, "application/json", nil) //nolint:errcheck
}

// ---------------------------------------------------------------------------
// Status polling + camera data
// ---------------------------------------------------------------------------

type cameraInfo struct {
	Name   string `json:"name"`
	Active bool   `json:"active"`
	Mic    bool   `json:"mic"`
	Mode   string `json:"mode"`
}

type statusSummary struct {
	Version string       `json:"version"`
	Uptime  int64        `json:"uptime_ns"`
	LivePort int         `json:"live_port"`
	Cameras []cameraInfo `json:"cameras"`
}

// lastState tracks the previous tray state for balloon notifications.
var lastState trayState = stateStarting

func pollStatus() {
	totalCams := 0
	runningCams := 0
	cameraNames := []string{}
	curState := stateDisconnected

	body, err := httpGet("/api/status")
	if err == nil {
		var st statusSummary
		if err = json.Unmarshal(body, &st); err == nil {
			totalCams, runningCams, cameraNames = parseCameras(st.Cameras)
			livePort = st.LivePort
			daemonVersion = st.Version
			curState = stateFromCounts(totalCams, runningCams)
		}
	}

	updateTray(curState, totalCams, runningCams, cameraNames)

	for {
		time.Sleep(pollInterval)

		newState := stateDisconnected
		var newNames []string
		body, err = httpGet("/api/status")
		if err == nil {
			var st statusSummary
			if err = json.Unmarshal(body, &st); err == nil {
				totalCams, runningCams, newNames = parseCameras(st.Cameras)
				cameraNames = newNames
				livePort = st.LivePort
				daemonVersion = st.Version
				newState = stateFromCounts(totalCams, runningCams)
			}
		}
		updateTray(newState, totalCams, runningCams, cameraNames)

		// Balloon notification on state change.
		if newState != lastState && lastState != stateStarting {
			notifyStateChange(lastState, newState, totalCams, runningCams)
		}
		lastState = newState
	}
}

func parseCameras(cams []cameraInfo) (total, running int, names []string) {
	total = len(cams)
	names = make([]string, 0, total)
	for _, c := range cams {
		if c.Name != "" {
			names = append(names, c.Name)
		}
		if c.Active {
			running++
		}
	}
	return
}

func stateFromCounts(total, running int) trayState {
	if total == 0 {
		return stateDisconnected
	}
	if running == total {
		return stateRunning
	}
	return stateDegraded
}

// ---------------------------------------------------------------------------
// Balloon notifications (state change)
// ---------------------------------------------------------------------------

func notifyStateChange(from, to trayState, total, running int) {
	var title, msg string

	switch {
	case from == stateRunning && to == stateDisconnected:
		title = "HomeNVR - Server Down"
		msg = "Lost connection to the control panel."
	case from == stateDegraded && to == stateDisconnected:
		title = "HomeNVR - Server Down"
		msg = "Lost connection to the control panel."
	case from == stateDisconnected && to == stateRunning:
		title = "HomeNVR - Back Online"
		msg = fmt.Sprintf("All %d cameras running.", total)
	case from == stateDisconnected && to == stateDegraded:
		title = "HomeNVR - Partial Recovery"
		msg = fmt.Sprintf("%d/%d cameras running.", running, total)
	case to == stateDegraded:
		title = "HomeNVR - Camera Issue"
		msg = fmt.Sprintf("%d/%d cameras running.", running, total)
	default:
		return // don't notify for minor transitions
	}

	showNotification(title, msg)
}

// showNotification is implemented per-platform in notify_windows.go and
// notify_other.go. On Windows it uses Shell_NotifyIconW balloon notifications;
// on other platforms it logs to stderr.

// ---------------------------------------------------------------------------
// Icon / tooltip
// ---------------------------------------------------------------------------

func updateTray(state trayState, total, running int, names []string) {
	theme := detectTheme()
	systray.SetIcon(iconForTheme(state, theme))

	tip := "HomeNVR"
	if daemonVersion != "" {
		tip += " v" + daemonVersion
	}
	switch state {
	case stateStarting:
		tip += " - Starting..."
	case stateRunning, stateDegraded:
		if total > 0 {
			tip += fmt.Sprintf(" - %d/%d cameras", running, total)
			if len(names) > 0 && len(names) <= 4 {
				tip += " (" + strings.Join(names, ", ") + ")"
			}
		} else {
			tip += " - Running"
		}
	case stateDisconnected:
		tip += " - Disconnected"
	}
	systray.SetTooltip(tip)

	updateMenu(state, total, running, names)
}

// ---------------------------------------------------------------------------
// Menu
// ---------------------------------------------------------------------------

var (
	itemOpenPanel    *systray.MenuItem
	itemOpenLogs     *systray.MenuItem
	itemOpenLive     *systray.MenuItem
	itemStopAll      *systray.MenuItem
	itemStartAll     *systray.MenuItem
	itemRestart      *systray.MenuItem
	itemRunRetention *systray.MenuItem
	itemEditConfig   *systray.MenuItem
	itemReloadConfig *systray.MenuItem
	itemSetupConfig  *systray.MenuItem
	itemAutoStart    *systray.MenuItem
	itemExit         *systray.MenuItem

	// Camera submenu items — rebuilt each poll.
	camItems []*systray.MenuItem
	camSep   *systray.MenuItem

	// Log submenu items — rebuilt on demand.
	itemLogService *systray.MenuItem
	itemLogGo2rtc  *systray.MenuItem
	itemLogAlert   *systray.MenuItem
)

func initMenu() {
	itemOpenPanel = systray.AddMenuItem("Open Panel", "Open the control panel in a browser")
	itemOpenLogs = systray.AddMenuItem("Open Logs", "View logs in the control panel")
	itemOpenLive = systray.AddMenuItem("Open Live View", "Open go2rtc live view in a browser")
	systray.AddSeparator()

	itemStopAll = systray.AddMenuItem("Stop Service", "Stop all camera services")
	itemStartAll = systray.AddMenuItem("Start Service", "Start all camera services")
	itemRestart = systray.AddMenuItem("Restart Service", "Restart the NVR service")
	systray.AddSeparator()

	itemRunRetention = systray.AddMenuItem("Run Retention", "Run the retention cleanup now")
	systray.AddSeparator()

	itemLogService = systray.AddMenuItem("Logs: Service", "View recent service log entries")
	itemLogGo2rtc = systray.AddMenuItem("Logs: go2rtc", "View recent go2rtc log entries")
	itemLogAlert = systray.AddMenuItem("Logs: Alerts", "View recent alert log entries")
	systray.AddSeparator()

	// Config section — always create, hide irrelevant ones.
	itemEditConfig = systray.AddMenuItem("Edit Config", "Open tray.json in the default editor")
	itemReloadConfig = systray.AddMenuItem("Reload Config", "Re-read tray.json without restarting")
	itemSetupConfig = systray.AddMenuItem("Setup Config", "Create tray.json with default settings")

	if activeConfigPath != "" {
		itemSetupConfig.Hide()
	} else {
		itemEditConfig.Hide()
		itemReloadConfig.Hide()
	}

	itemAutoStart = systray.AddMenuItem("Auto-Start: OFF", "Toggle auto-start with Windows")
	if isAutoStartEnabled() {
		itemAutoStart.SetTitle("Auto-Start: ON")
	}

	systray.AddSeparator()
	itemExit = systray.AddMenuItem("Exit", "Exit the tray helper")

	go handleMenuEvents()
}

func handleMenuEvents() {
	for {
		select {
		case <-itemOpenPanel.ClickedCh:
			openURL(openURLBase + "/")
		case <-itemOpenLogs.ClickedCh:
			openURL(openURLBase + "/#/logs")
		case <-itemOpenLive.ClickedCh:
			openLiveView()
		case <-itemStopAll.ClickedCh:
			httpPost("/api/stop-all")
		case <-itemStartAll.ClickedCh:
			httpPost("/api/start-all")
		case <-itemRestart.ClickedCh:
			httpPost("/api/restart")
		case <-itemRunRetention.ClickedCh:
			httpPost("/api/retention/run")
		case <-itemLogService.ClickedCh:
			showLogBrief("service")
		case <-itemLogGo2rtc.ClickedCh:
			showLogBrief("go2rtc")
		case <-itemLogAlert.ClickedCh:
			showLogBrief("alert")
		case <-itemEditConfig.ClickedCh:
			openFile(activeConfigPath)
		case <-itemReloadConfig.ClickedCh:
			reloadConfig()
		case <-itemSetupConfig.ClickedCh:
			setupConfig()
		case <-itemAutoStart.ClickedCh:
			toggleAutoStart()
		case <-itemExit.ClickedCh:
			systray.Quit()
		}
	}
}

func updateMenu(state trayState, total, running int, names []string) {
	runningState := state == stateRunning || state == stateDegraded
	connected := state != stateStarting && state != stateDisconnected

	itemStopAll.Disable()
	itemStartAll.Disable()
	itemRestart.Disable()

	if runningState {
		itemStopAll.Enable()
	}
	if state == stateDisconnected {
		itemStartAll.Enable()
	}
	if connected {
		itemRestart.Enable()
	}

	// Live view only available when connected.
	if livePort > 0 && connected {
		itemOpenLive.Enable()
	} else {
		itemOpenLive.Disable()
	}

	// Rebuild camera submenu.
	updateCameraMenu(names, total)
}

// updateCameraMenu rebuilds the camera status submenu. It adds items
// showing each camera name with a status indicator.
func updateCameraMenu(names []string, total int) {
	// Remove old camera items.
	for _, item := range camItems {
		item.Disable()
		item.Hide()
	}
	if camSep != nil {
		camSep.Hide()
	}

	if total == 0 || len(names) == 0 {
		return
	}

	// We don't have per-camera stop/start APIs, so show read-only status.
	// Just update the tooltip with camera names — no submenu needed.
	// The names are already in the tooltip via updateTray.
}

// ---------------------------------------------------------------------------
// Actions
// ---------------------------------------------------------------------------

func openLiveView() {
	if livePort <= 0 {
		return
	}
	// Construct the go2rtc live view URL. go2rtc serves its own UI on api_port.
	// Replace the panelBase port with livePort.
	host := panelBase
	if idx := strings.LastIndex(host, ":"); idx > 0 {
		// Handle both "https://host:port" and "http://host:port"
		schemeEnd := strings.Index(host, "://")
		if schemeEnd > 0 {
			host = host[:schemeEnd+3] + host[schemeEnd+3:idx]
		} else {
			host = host[:idx]
		}
	}
	liveURL := fmt.Sprintf("%s:%d", host, livePort)
	openURL(liveURL)
}

func openFile(path string) {
	switch runtime.GOOS {
	case "windows":
		cmd := exec.Command("cmd", "/c", "start", "", path)
		cmd.Start() //nolint:errcheck
	case "darwin":
		cmd := exec.Command("open", path)
		cmd.Start() //nolint:errcheck
	default:
		cmd := exec.Command("xdg-open", path)
		cmd.Start() //nolint:errcheck
	}
}

func openURL(url string) {
	switch runtime.GOOS {
	case "windows":
		cmd := exec.Command("cmd", "/c", "start", "", strings.ReplaceAll(url, "&", "^&"))
		cmd.Start() //nolint:errcheck
	case "darwin":
		cmd := exec.Command("open", url)
		cmd.Start() //nolint:errcheck
	default:
		cmd := exec.Command("xdg-open", url)
		cmd.Start() //nolint:errcheck
	}
}

// ---------------------------------------------------------------------------
// Config editing helpers
// ---------------------------------------------------------------------------

func reloadConfig() {
	if activeConfigPath == "" {
		return
	}
	var cfg trayConfig
	loadConfig(activeConfigPath, &cfg)
	initHTTP(cfg)
}

// setupConfig creates a default tray.json next to the executable.
func setupConfig() {
	exe, err := os.Executable()
	if err != nil {
		return
	}
	target := trayJSONPath(exe)

	defaultCfg := trayConfig{
		Panel:   "https://127.0.0.1:8080",
		OpenURL: "http://127.0.0.1:8080",
	}
	b, _ := json.MarshalIndent(defaultCfg, "", "  ")
	b = append(b, '\n')

	if err := os.WriteFile(target, b, 0o644); err != nil {
		showNotification("Setup Failed", "Could not create tray.json: "+err.Error())
		return
	}

	activeConfigPath = target
	showNotification("Setup Complete", "Created "+target+"\nRight-click → Edit Config to customize.")
	openFile(target)
}

// ---------------------------------------------------------------------------
// Log viewer — fetches last N lines from /api/logs and shows a notification
// with the most recent entry as a quick preview.
// ---------------------------------------------------------------------------

func showLogBrief(name string) {
	data, err := httpGet("/api/logs?name=" + name + "&lines=5")
	if err != nil {
		showNotification("Logs: "+name, "Could not fetch logs: "+err.Error())
		return
	}

	// Show the last few lines as a notification.
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) == 0 {
		showNotification("Logs: "+name, "(empty)")
		return
	}

	// Take the last 3 lines max for the notification body.
	start := 0
	if len(lines) > 3 {
		start = len(lines) - 3
	}
	body := strings.Join(lines[start:], "\n")

	// Truncate if too long for a notification balloon.
	if len(body) > 500 {
		body = body[len(body)-500:]
		if idx := strings.IndexByte(body, '\n'); idx >= 0 {
			body = body[idx+1:]
		}
	}

	showNotification("Logs: "+name+" (last 5 lines)", body)
}

// ---------------------------------------------------------------------------
// Auto-start (Windows registry / Unix .desktop)
// ---------------------------------------------------------------------------

func toggleAutoStart() {
	if isAutoStartEnabled() {
		removeAutoStart()
		itemAutoStart.SetTitle("Auto-Start: OFF")
		showNotification("Auto-Start Disabled", "Tray will not start with Windows.")
	} else {
		addAutoStart()
		itemAutoStart.SetTitle("Auto-Start: ON")
		showNotification("Auto-Start Enabled", "Tray will start with Windows.")
	}
}

// isAutoStartEnabled, addAutoStart, removeAutoStart are platform-specific.
// Implemented in autostart_windows.go and autostart_other.go.

// ---------------------------------------------------------------------------
// fatal
// ---------------------------------------------------------------------------

func fatal(msg string) {
	fmt.Fprintln(os.Stderr, "homenvrd-tray:", msg)
	os.Exit(1)
}
