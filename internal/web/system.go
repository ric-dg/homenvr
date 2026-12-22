package web

import (
	"os/exec"
	"strings"
	"sync"
	"time"
)

// SystemInfo is the runtime machine snapshot. collectSystemInfo fills it per
// platform (system_windows.go, system_unix.go).
type SystemInfo struct {
	Hostname   string    `json:"hostname"`
	OS         string    `json:"os"`
	GoVersion  string    `json:"go_version"`
	CPUs       int       `json:"cpus"`
	Memory     MemInfo   `json:"memory"`
	Disk       DiskInfo  `json:"disk"`
	GPU        string    `json:"gpu"`
	Collecting string    `json:"-"`
	Collected  time.Time `json:"-"`
}

type MemInfo struct {
	Total   uint64  `json:"total_bytes"`
	Used    uint64  `json:"used_bytes"`
	Free    uint64  `json:"free_bytes"`
	UsedPct float64 `json:"used_pct"`
}

type DiskInfo struct {
	Total   uint64  `json:"total_bytes"`
	Free    uint64  `json:"free_bytes"`
	Used    uint64  `json:"used_bytes"`
	UsedPct float64 `json:"used_pct"`
}

// detectGPU reports the first NVIDIA GPU ("name, memory MiB"), or "" when
// nvidia-smi is missing or fails.
func detectGPU() string {
	out, err := exec.Command("nvidia-smi", "--query-gpu=name,memory.total", "--format=csv,noheader,nounits").CombinedOutput()
	if err != nil {
		return ""
	}
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	if len(lines) == 0 {
		return ""
	}
	return strings.TrimSpace(lines[0])
}

// systemInfoCache holds a periodically refreshed snapshot so the status
// endpoint never has to block on slow syscalls.
var (
	systemCacheMu   sync.Mutex
	systemCache     SystemInfo
	systemCacheTime time.Time
)

// CollectSystemInfo returns a cached system snapshot, refreshing at most
// every 30 seconds. Safe for concurrent use.
func CollectSystemInfo() SystemInfo {
	systemCacheMu.Lock()
	defer systemCacheMu.Unlock()
	if !systemCacheTime.IsZero() && time.Since(systemCacheTime) < 30*time.Second {
		return systemCache
	}
	systemCache = collectSystemInfo()
	systemCacheTime = time.Now()
	return systemCache
}
