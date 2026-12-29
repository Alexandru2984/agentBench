//go:build linux

package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/Alexandru2984/agentbench/internal/adapters"
)

type resourceSampler struct {
	lastTime        time.Time
	lastCPU         uint64
	lastTotal       uint64
	lastAgentTime   time.Time
	lastAgentCPU    uint64
	agentPID        int
	agentStartTicks uint64
	agentLookup     backoff
}

func newResourceSampler() *resourceSampler { return &resourceSampler{} }

func (s *resourceSampler) Sample(ctx context.Context) (resourceSample, error) {
	sample := resourceSample{ObservedAt: time.Now().UTC(), Attribution: "host"}
	total, idle, err := cpuTimes()
	if err != nil {
		return sample, err
	}
	now := time.Now()
	if s.lastTotal > 0 && total > s.lastTotal {
		delta := total - s.lastTotal
		idleDelta := uint64(0)
		if idle > s.lastCPU {
			idleDelta = idle - s.lastCPU
		}
		if delta > 0 {
			value := float64(delta-idleDelta) * 100 / float64(delta)
			sample.CPUPercent = &value
		}
	}
	s.lastTotal, s.lastCPU, s.lastTime = total, idle, now
	used, totalMemory, err := memoryInfo()
	if err == nil {
		sample.MemoryUsedBytes, sample.MemoryTotalBytes = &used, &totalMemory
	}
	load, err := loadAverage()
	if err == nil {
		sample.Load1 = &load
	}
	var stat syscall.Statfs_t
	if syscall.Statfs("/", &stat) == nil {
		available := int64(stat.Bavail) * int64(stat.Bsize)
		sample.DiskAvailableBytes = &available
	}
	if readBytes, writeBytes, err := hostBlockIO(); err == nil {
		sample.HostIOReadBytes, sample.HostIOWriteBytes = &readBytes, &writeBytes
	}
	entries, err := os.ReadDir("/proc")
	if err == nil {
		count := 0
		for _, entry := range entries {
			if entry.IsDir() && isNumber(entry.Name()) {
				count++
			}
		}
		sample.ProcessCount = &count
	}
	if pid, err := s.openCodePID(ctx); err == nil {
		agentCPU, rss, startTicks, err := processStats(pid)
		if err == nil {
			sample.AgentRSSBytes = &rss
			if s.agentPID != pid || s.agentStartTicks != startTicks {
				s.lastAgentCPU = 0
				s.lastAgentTime = time.Time{}
				s.agentPID, s.agentStartTicks = pid, startTicks
			}
			if !s.lastAgentTime.IsZero() {
				elapsed := now.Sub(s.lastAgentTime).Seconds()
				if elapsed > 0 && agentCPU >= s.lastAgentCPU {
					value := float64(agentCPU-s.lastAgentCPU) / float64(sysconfSCClkTck) / elapsed * 100
					sample.AgentCPUPercent = &value
				}
			}
			s.lastAgentCPU, s.lastAgentTime = agentCPU, now
			sample.Attribution = "harness"
			if readBytes, writeBytes, readOps, writeOps, err := processIO(pid); err == nil {
				sample.AgentIOReadBytes, sample.AgentIOWriteBytes = &readBytes, &writeBytes
				sample.AgentIOReadOps, sample.AgentIOWriteOps = &readOps, &writeOps
			}
		}
	}
	return sample, nil
}

const sysconfSCClkTck = 100 // Linux USER_HZ on supported mainstream architectures.

func cpuTimes() (total, idle uint64, err error) {
	file, err := os.Open("/proc/stat")
	if err != nil {
		return
	}
	defer file.Close()
	scanner := bufio.NewScanner(file)
	if !scanner.Scan() {
		return 0, 0, errors.New("missing cpu line")
	}
	fields := strings.Fields(scanner.Text())
	if len(fields) < 5 || fields[0] != "cpu" {
		return 0, 0, errors.New("invalid cpu line")
	}
	for _, field := range fields[1:] {
		value, err := strconv.ParseUint(field, 10, 64)
		if err != nil {
			return 0, 0, err
		}
		total += value
	}
	idle, _ = strconv.ParseUint(fields[4], 10, 64)
	if len(fields) > 5 {
		iowait, _ := strconv.ParseUint(fields[5], 10, 64)
		idle += iowait
	}
	return total, idle, nil
}

func memoryInfo() (used, total int64, err error) {
	body, err := os.ReadFile("/proc/meminfo")
	if err != nil {
		return
	}
	var available int64
	for _, line := range strings.Split(string(body), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		value, _ := strconv.ParseInt(fields[1], 10, 64)
		switch fields[0] {
		case "MemTotal:":
			total = value * 1024
		case "MemAvailable:":
			available = value * 1024
		}
	}
	if total <= 0 {
		return 0, 0, errors.New("memory total unavailable")
	}
	return total - available, total, nil
}

func loadAverage() (float64, error) {
	body, err := os.ReadFile("/proc/loadavg")
	if err != nil {
		return 0, err
	}
	fields := strings.Fields(string(body))
	if len(fields) == 0 {
		return 0, errors.New("load unavailable")
	}
	return strconv.ParseFloat(fields[0], 64)
}

// openCodePID asks OpenCode for its shared server once and then follows that process. The
// start time tells a reused PID apart.
func (s *resourceSampler) openCodePID(ctx context.Context) (int, error) {
	if s.agentPID > 0 {
		if _, _, startTicks, err := processStats(s.agentPID); err == nil && startTicks == s.agentStartTicks {
			return s.agentPID, nil
		}
		s.agentPID = 0
	}
	if !s.agentLookup.ready(time.Now()) {
		return 0, errors.New("shared OpenCode PID unavailable")
	}
	pid, err := lookUpOpenCodePID(ctx)
	s.agentLookup.record(time.Now(), err)
	return pid, err
}

func lookUpOpenCodePID(ctx context.Context) (int, error) {
	runCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	output, err := adapters.ExecRunner{}.Run(runCtx, "api", "get", "/api/info")
	if err != nil {
		return 0, err
	}
	var info struct {
		PID int `json:"pid"`
	}
	if err := json.Unmarshal(output, &info); err != nil || info.PID <= 0 {
		return 0, errors.New("shared OpenCode PID unavailable")
	}
	return info.PID, nil
}

func processStats(pid int) (cpuTicks uint64, rssBytes int64, startTicks uint64, err error) {
	stat, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return
	}
	// The executable name is parenthesized and may contain spaces; fields after it are stable.
	close := bytes.LastIndexByte(stat, ')')
	if close < 0 {
		return 0, 0, 0, errors.New("invalid proc stat")
	}
	fields := strings.Fields(string(stat[close+1:]))
	if len(fields) < 22 {
		return 0, 0, 0, errors.New("invalid proc stat fields")
	}
	user, _ := strconv.ParseUint(fields[11], 10, 64)
	system, _ := strconv.ParseUint(fields[12], 10, 64)
	cpuTicks = user + system
	rssPages, _ := strconv.ParseInt(fields[21], 10, 64)
	startTicks, _ = strconv.ParseUint(fields[19], 10, 64)
	return cpuTicks, rssPages * int64(os.Getpagesize()), startTicks, nil
}

func processIO(pid int) (readBytes, writeBytes, readOps, writeOps int64, err error) {
	body, err := os.ReadFile(fmt.Sprintf("/proc/%d/io", pid))
	if err != nil {
		return
	}
	for _, line := range strings.Split(string(body), "\n") {
		fields := strings.Fields(line)
		if len(fields) != 2 {
			continue
		}
		value, parseErr := strconv.ParseInt(fields[1], 10, 64)
		if parseErr != nil || value < 0 {
			return 0, 0, 0, 0, errors.New("invalid process IO counter")
		}
		switch fields[0] {
		case "read_bytes:":
			readBytes = value
		case "write_bytes:":
			writeBytes = value
		case "syscr:":
			readOps = value
		case "syscw:":
			writeOps = value
		}
	}
	return
}

func hostBlockIO() (readBytes, writeBytes int64, err error) {
	body, err := os.ReadFile("/proc/diskstats")
	if err != nil {
		return
	}
	for _, line := range strings.Split(string(body), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 10 || !baseBlockDevice(fields[2]) {
			continue
		}
		sectorsRead, err1 := strconv.ParseInt(fields[5], 10, 64)
		sectorsWritten, err2 := strconv.ParseInt(fields[9], 10, 64)
		if err1 != nil || err2 != nil || sectorsRead < 0 || sectorsWritten < 0 {
			return 0, 0, errors.New("invalid diskstats counters")
		}
		readBytes += sectorsRead * 512
		writeBytes += sectorsWritten * 512
	}
	return
}

func baseBlockDevice(name string) bool {
	if strings.HasPrefix(name, "loop") || strings.HasPrefix(name, "ram") || strings.HasPrefix(name, "zram") || strings.HasPrefix(name, "dm-") || strings.HasPrefix(name, "md") {
		return false
	}
	if strings.HasPrefix(name, "nvme") {
		return !strings.Contains(name, "p")
	}
	if strings.HasPrefix(name, "sd") || strings.HasPrefix(name, "vd") || strings.HasPrefix(name, "xvd") {
		last := name[len(name)-1]
		return last < '0' || last > '9'
	}
	return false
}

func isNumber(value string) bool {
	for _, char := range value {
		if char < '0' || char > '9' {
			return false
		}
	}
	return value != ""
}
