//go:build linux || darwin || windows

package main

import (
	"context"
	"runtime"
	"testing"
	"time"
)

// Reads the real host. CI runs it on Linux, macOS and Windows.
func TestHostResourceSample(t *testing.T) {
	sampler := newResourceSampler()
	if _, err := sampler.Sample(context.Background()); err != nil {
		t.Fatal(err)
	}
	time.Sleep(1100 * time.Millisecond)
	sample, err := sampler.Sample(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if sample.CPUPercent == nil || *sample.CPUPercent < 0 || *sample.CPUPercent > 100 {
		t.Errorf("CPU percent = %v", sample.CPUPercent)
	}
	if sample.MemoryUsedBytes == nil || sample.MemoryTotalBytes == nil || *sample.MemoryUsedBytes <= 0 || *sample.MemoryUsedBytes > *sample.MemoryTotalBytes {
		t.Errorf("memory = %v of %v", sample.MemoryUsedBytes, sample.MemoryTotalBytes)
	}
	if sample.DiskAvailableBytes == nil || *sample.DiskAvailableBytes <= 0 {
		t.Errorf("available disk = %v", sample.DiskAvailableBytes)
	}
	if (sample.Load1 == nil) != (runtime.GOOS == "windows") {
		t.Errorf("load average = %v on %s", sample.Load1, runtime.GOOS)
	}
}
