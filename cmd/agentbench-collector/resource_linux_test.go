//go:build linux

package main

import "testing"

func TestBaseBlockDeviceAvoidsPartitionDoubleCounting(t *testing.T) {
	for name, want := range map[string]bool{"sda": true, "sda1": false, "vdb": true, "nvme0n1": true, "nvme0n1p1": false, "dm-0": false, "loop0": false, "sr0": false} {
		if got := baseBlockDevice(name); got != want {
			t.Errorf("baseBlockDevice(%q) = %v, want %v", name, got, want)
		}
	}
}
