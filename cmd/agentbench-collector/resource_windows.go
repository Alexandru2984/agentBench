package main

import (
	"context"
	"os"
	"syscall"
	"time"
	"unsafe"
)

// Host figures come from kernel32. Windows has no load average, and per-process
// figures are not collected on this platform.
var (
	kernel32             = syscall.NewLazyDLL("kernel32.dll")
	getSystemTimes       = kernel32.NewProc("GetSystemTimes")
	globalMemoryStatusEx = kernel32.NewProc("GlobalMemoryStatusEx")
	getDiskFreeSpaceEx   = kernel32.NewProc("GetDiskFreeSpaceExW")
)

type memoryStatusEx struct {
	length, load                     uint32
	totalPhysical, availablePhysical uint64
	totalPageFile, availablePageFile uint64
	totalVirtual, availableVirtual   uint64
	availableExtendedVirtual         uint64
}

type resourceSampler struct{ lastIdle, lastTotal uint64 }

func newResourceSampler() *resourceSampler { return &resourceSampler{} }

func (s *resourceSampler) Sample(context.Context) (resourceSample, error) {
	sample := resourceSample{ObservedAt: time.Now().UTC(), Attribution: "host"}
	var idleTime, kernelTime, userTime syscall.Filetime
	if ok, _, err := getSystemTimes.Call(uintptr(unsafe.Pointer(&idleTime)), uintptr(unsafe.Pointer(&kernelTime)), uintptr(unsafe.Pointer(&userTime))); ok == 0 {
		return sample, err
	}
	// Kernel time already contains idle time.
	idle, total := ticks(idleTime), ticks(kernelTime)+ticks(userTime)
	if s.lastTotal > 0 && total > s.lastTotal && idle >= s.lastIdle {
		elapsed := total - s.lastTotal
		busy := float64(elapsed-min(idle-s.lastIdle, elapsed)) * 100 / float64(elapsed)
		sample.CPUPercent = &busy
	}
	s.lastIdle, s.lastTotal = idle, total

	memory := memoryStatusEx{}
	memory.length = uint32(unsafe.Sizeof(memory))
	if ok, _, _ := globalMemoryStatusEx.Call(uintptr(unsafe.Pointer(&memory))); ok != 0 && memory.totalPhysical >= memory.availablePhysical {
		totalBytes, used := int64(memory.totalPhysical), int64(memory.totalPhysical-memory.availablePhysical)
		sample.MemoryTotalBytes, sample.MemoryUsedBytes = &totalBytes, &used
	}
	drive := os.Getenv("SystemDrive")
	if drive == "" {
		drive = "C:"
	}
	if path, err := syscall.UTF16PtrFromString(drive + `\`); err == nil {
		var available, size, free uint64
		if ok, _, _ := getDiskFreeSpaceEx.Call(uintptr(unsafe.Pointer(path)), uintptr(unsafe.Pointer(&available)), uintptr(unsafe.Pointer(&size)), uintptr(unsafe.Pointer(&free))); ok != 0 {
			bytes := int64(available)
			sample.DiskAvailableBytes = &bytes
		}
	}
	return sample, nil
}

func ticks(value syscall.Filetime) uint64 {
	return uint64(value.HighDateTime)<<32 | uint64(value.LowDateTime)
}
