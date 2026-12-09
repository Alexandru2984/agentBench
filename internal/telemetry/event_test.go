package telemetry

import (
	"strings"
	"testing"
	"time"
)

func i64(v int64) *int64 { return &v }

func validEvent() Event {
	return Event{ObservedAt: time.Now(), Source: "fixture", Harness: "opencode", ExternalEventID: "event-1", CollectionMethod: "json", DataQuality: HarnessReported}
}

func TestNormalizeRejectsSensitiveAndInvalidValues(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*Event)
	}{
		{"prompt attribute", func(e *Event) { e.Attributes = []byte(`{"prompt":"SYNTHETIC_PRIVATE_PROMPT"}`) }},
		{"unknown quality", func(e *Event) { e.DataQuality = "perfect" }},
		{"negative tokens", func(e *Event) { e.InputTokens = i64(-1) }},
		{"future timestamp", func(e *Event) { e.ObservedAt = time.Now().Add(48 * time.Hour) }},
		{"newline identifier", func(e *Event) { e.Model = "model\ninjected" }},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			event := validEvent()
			test.mutate(&event)
			if err := event.Normalize(time.Now()); err == nil {
				t.Fatal("expected validation error")
			}
		})
	}
}

func TestTotalTokensDoesNotDoubleCountReasoning(t *testing.T) {
	event := validEvent()
	event.InputTokens, event.OutputTokens = i64(100), i64(30)
	event.CacheReadTokens, event.CacheWriteTokens, event.ReasoningTokens = i64(500), i64(40), i64(20)
	if got := event.TotalTokens(); got == nil || *got != 670 {
		t.Fatalf("unexpected total: %v", got)
	}
	empty := validEvent()
	if empty.TotalTokens() != nil {
		t.Fatal("unknown token counts must not become zero")
	}
}

func TestFingerprintStable(t *testing.T) {
	event := validEvent()
	a, b := event.Fingerprint("user"), event.Fingerprint("user")
	if a != b {
		t.Fatal("fingerprint is not stable")
	}
	event.ExternalEventID = strings.Repeat("x", 2)
	if a == event.Fingerprint("user") {
		t.Fatal("fingerprint did not change")
	}
}

func TestActiveUnionAndPercentiles(t *testing.T) {
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	got := ActiveUnion([]Interval{{base, base.Add(10 * time.Second)}, {base.Add(5 * time.Second), base.Add(15 * time.Second)}, {base.Add(20 * time.Second), base.Add(25 * time.Second)}})
	if got != 20*time.Second {
		t.Fatalf("active union = %s", got)
	}
	if got := Percentile([]int64{100, 10, 50}, .5); got == nil || *got != 50 {
		t.Fatalf("median = %v", got)
	}
	if Percentile(nil, .95) != nil {
		t.Fatal("empty percentile should be unknown")
	}
}
