package web

import (
	"os"
	"runtime"
	"syscall"
	"time"
	"unsafe"
)

var (
	kernel32                 = syscall.NewLazyDLL("kernel32.dll")
	procGlobalMemoryStatusEx = kernel32.NewProc("GlobalMemoryStatusEx")
	procGetDiskFreeSpaceExW  = kernel32.NewProc("GetDiskFreeSpaceExW")
)

// https://learn.microsoft.com/en-us/windows/win32/api/sysinfoapi/ns-sysinfoapi-memorystatusex
type memoryStatusEx struct {
	DwLength        uint32
	DwMemoryLoad    uint32
	ullTotalPhys    uint64
	ullAvailPhys    uint64
	ullTotalPage    uint64
	ullAvailPage    uint64
	ullTotalVirtual uint64
	ullAvailVirtual uint64
	_               [8]byte // ullAvailExtendedVirtual (reserved)
}

func collectSystemInfo() SystemInfo {
	hostname, _ := os.Hostname()
	st := SystemInfo{
		Hostname:  hostname,
		OS:        runtime.GOOS,
		GoVersion: runtime.Version(),
		CPUs:      runtime.NumCPU(),
		Collected: time.Now(),
	}

	// Memory via GlobalMemoryStatusEx
	var mem memoryStatusEx
	mem.DwLength = uint32(unsafe.Sizeof(mem))
	procGlobalMemoryStatusEx.Call(uintptr(unsafe.Pointer(&mem)))
	if mem.DwLength > 0 {
		st.Memory = MemInfo{
			Total:   mem.ullTotalPhys,
			Used:    mem.ullTotalPhys - mem.ullAvailPhys,
			Free:    mem.ullAvailPhys,
			UsedPct: float64(mem.DwMemoryLoad),
		}
	}

	// Disk for C:\
	st.Disk = diskInfo("C:\\")

	// GPU via nvidia-smi
	st.GPU = detectGPU()

	return st
}

func diskInfo(path string) DiskInfo {
	var freeBytesAvailable, totalBytes, totalFreeBytes uint64
	p, _ := syscall.UTF16PtrFromString(path)
	procGetDiskFreeSpaceExW.Call(
		uintptr(unsafe.Pointer(p)),
		uintptr(unsafe.Pointer(&freeBytesAvailable)),
		uintptr(unsafe.Pointer(&totalBytes)),
		uintptr(unsafe.Pointer(&totalFreeBytes)),
	)
	if totalBytes == 0 {
		return DiskInfo{}
	}
	return DiskInfo{
		Total:   totalBytes,
		Free:    totalFreeBytes,
		Used:    totalBytes - totalFreeBytes,
		UsedPct: float64(totalBytes-totalFreeBytes) / float64(totalBytes) * 100,
	}
}
