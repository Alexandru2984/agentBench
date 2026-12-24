package main

import (
	"regexp"
	"strconv"
	"strings"
)

// Parsers for the output of macOS system tools. They build on every platform
// so that their tests do too.
var (
	topIdlePattern  = regexp.MustCompile(`CPU usage:.*?([0-9.]+)% idle`)
	pageSizePattern = regexp.MustCompile(`page size of (\d+) bytes`)
)

func parseTopCPU(output string) (float64, bool) {
	matches := topIdlePattern.FindAllStringSubmatch(output, -1)
	if len(matches) < 2 {
		return 0, false
	}
	idle, err := strconv.ParseFloat(matches[len(matches)-1][1], 64)
	if err != nil || idle < 0 || idle > 100 {
		return 0, false
	}
	return 100 - idle, true
}

func parseMemoryAndLoad(output string) (total int64, load float64, ok bool) {
	fields := strings.Fields(strings.NewReplacer("{", " ", "}", " ").Replace(output))
	if len(fields) < 2 {
		return 0, 0, false
	}
	total, err := strconv.ParseInt(fields[0], 10, 64)
	if err != nil || total <= 0 {
		return 0, 0, false
	}
	load, err = strconv.ParseFloat(fields[1], 64)
	return total, load, err == nil && load >= 0
}

// parseVMStat counts memory the way Activity Monitor does: application memory,
// wired memory and compressed memory. File cache is not included.
func parseVMStat(output string) (int64, bool) {
	size := pageSizePattern.FindStringSubmatch(output)
	if size == nil {
		return 0, false
	}
	pageSize, err := strconv.ParseInt(size[1], 10, 64)
	if err != nil || pageSize <= 0 || pageSize > 1<<20 {
		return 0, false
	}
	pages := map[string]int64{}
	for _, line := range strings.Split(output, "\n") {
		name, value, found := strings.Cut(line, ":")
		if !found {
			continue
		}
		if count, err := strconv.ParseInt(strings.TrimSuffix(strings.TrimSpace(value), "."), 10, 64); err == nil && count >= 0 && count < 1<<40 {
			pages[name] = count
		}
	}
	for _, name := range []string{"Anonymous pages", "Pages wired down", "Pages occupied by compressor"} {
		if _, found := pages[name]; !found {
			return 0, false
		}
	}
	application := max(pages["Anonymous pages"]-pages["Pages purgeable"], 0)
	return (application + pages["Pages wired down"] + pages["Pages occupied by compressor"]) * pageSize, true
}
