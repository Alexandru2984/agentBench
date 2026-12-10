package api

import (
	"testing"
	"time"
)

func TestParseDateRangeBoundaries(t *testing.T) {
	day, err := parseDate("2026-10-25", true)
	if err != nil {
		t.Fatal(err)
	}
	if day.Hour() != 23 || day.Minute() != 59 {
		t.Fatalf("unexpected day end: %s", day)
	}
	if _, err := parseDate("not-a-date", false); err == nil {
		t.Fatal("invalid date accepted")
	}
}

func TestDurationUnknown(t *testing.T) {
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	if durationSeconds(nil, nil, nil) != nil {
		t.Fatal("unknown start became zero")
	}
	if got := durationSeconds(&start, nil, &start); got == nil || *got != 0 {
		t.Fatalf("observed zero duration not preserved: %v", got)
	}
}

func TestCSVFormulaPrefix(t *testing.T) {
	for _, value := range []string{"=1+1", "+cmd", "-cmd", "@formula"} {
		if got := sanitizeCSVCell(value); got != "'"+value {
			t.Fatalf("unsafe CSV cell %q -> %q", value, got)
		}
	}
}
