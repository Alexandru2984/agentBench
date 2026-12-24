package main

import (
	"context"
	"os/exec"
	"syscall"
	"time"
)

// Host figures come from tools that ship with macOS, so the collector stays
// free of cgo. Per-process figures are not collected on this platform.
type resourceSampler struct{}

func newResourceSampler() *resourceSampler { return &resourceSampler{} }

func (s *resourceSampler) Sample(ctx context.Context) (resourceSample, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	sample := resourceSample{ObservedAt: time.Now().UTC(), Attribution: "host"}
	// The first report of top covers the time since boot; the second, one second.
	output, err := systemTool(ctx, "/usr/bin/top", "-l", "2", "-n", "0", "-s", "1")
	if err != nil {
		return sample, err
	}
	if cpu, ok := parseTopCPU(output); ok {
		sample.CPUPercent = &cpu
	}
	if output, err = systemTool(ctx, "/usr/sbin/sysctl", "-n", "hw.memsize", "vm.loadavg"); err == nil {
		if total, load, ok := parseMemoryAndLoad(output); ok {
			sample.MemoryTotalBytes, sample.Load1 = &total, &load
		}
	}
	if output, err = systemTool(ctx, "/usr/bin/vm_stat"); err == nil {
		if used, ok := parseVMStat(output); ok {
			sample.MemoryUsedBytes = &used
		}
	}
	var stat syscall.Statfs_t
	if syscall.Statfs("/", &stat) == nil {
		available := int64(stat.Bavail) * int64(stat.Bsize)
		sample.DiskAvailableBytes = &available
	}
	return sample, nil
}

func systemTool(ctx context.Context, path string, arguments ...string) (string, error) {
	command := exec.CommandContext(ctx, path, arguments...)
	command.Env = []string{"LC_ALL=C"}
	output, err := command.Output()
	return string(output), err
}
