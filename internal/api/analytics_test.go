package api

import (
	"testing"
	"time"
)

func TestParseDateRangeBoundaries(t *testing.T) {
	day, err := parseDate("2026-10-25", true, time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	if day.Hour() != 23 || day.Minute() != 59 {
		t.Fatalf("unexpected day end: %s", day)
	}
	if _, err := parseDate("not-a-date", false, time.UTC); err == nil {
		t.Fatal("invalid date accepted")
	}
	// 2026-10-25 has 25 hours in Bucharest because daylight saving time ends.
	bucharest, err := time.LoadLocation("Europe/Bucharest")
	if err != nil {
		t.Fatal(err)
	}
	from, _ := parseDate("2026-10-25", false, bucharest)
	to, _ := parseDate("2026-10-25", true, bucharest)
	if from.Hour() != 21 || to.Sub(from) != 25*time.Hour-time.Microsecond {
		t.Fatalf("local day resolved to %s - %s", from, to)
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
