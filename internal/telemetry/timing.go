package telemetry

import (
	"sort"
	"time"
)

type Interval struct {
	Start time.Time
	End   time.Time
}

// ActiveUnion returns wall-clock coverage without double-counting parallel work.
func ActiveUnion(intervals []Interval) time.Duration {
	valid := make([]Interval, 0, len(intervals))
	for _, interval := range intervals {
		if interval.End.After(interval.Start) {
			valid = append(valid, interval)
		}
	}
	if len(valid) == 0 {
		return 0
	}
	sort.Slice(valid, func(i, j int) bool { return valid[i].Start.Before(valid[j].Start) })
	var total time.Duration
	start, end := valid[0].Start, valid[0].End
	for _, interval := range valid[1:] {
		if interval.Start.After(end) {
			total += end.Sub(start)
			start, end = interval.Start, interval.End
			continue
		}
		if interval.End.After(end) {
			end = interval.End
		}
	}
	return total + end.Sub(start)
}

func Percentile(values []int64, percentile float64) *int64 {
	if len(values) == 0 || percentile < 0 || percentile > 1 {
		return nil
	}
	sorted := append([]int64(nil), values...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i] < sorted[j] })
	index := int(float64(len(sorted)-1) * percentile)
	return &sorted[index]
}
