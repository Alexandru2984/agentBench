//go:build linux

package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// fakeOpenCode installs an `opencode` that records each start and then runs body.
func fakeOpenCode(t *testing.T, body string) (starts func() []string) {
	t.Helper()
	directory := t.TempDir()
	record := filepath.Join(directory, "starts")
	binary := filepath.Join(directory, "opencode")
	script := fmt.Sprintf("#!/bin/sh\necho \"$1 token=${AGENTBENCH_COLLECTOR_TOKEN:-none}\" >> %s\n%s\n", record, body)
	if err := os.WriteFile(binary, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AGENTBENCH_OPENCODE_BINARY", binary)
	t.Setenv("AGENTBENCH_COLLECTOR_TOKEN", "synthetic")
	return func() []string {
		content, err := os.ReadFile(record)
		if err != nil {
			return nil
		}
		return strings.Split(strings.TrimSpace(string(content)), "\n")
	}
}

func TestBackoffGrowsAndResets(t *testing.T) {
	now := time.Now()
	var b backoff
	for _, want := range []time.Duration{1, 2, 4, 8, 15, 15} {
		if !b.ready(now) {
			t.Fatal("an attempt was refused after its delay")
		}
		b.record(now, errors.New("unavailable"))
		if got := b.next.Sub(now); got != want*time.Minute {
			t.Fatalf("delay = %v, want %v", got, want*time.Minute)
		}
		if b.ready(now.Add(want*time.Minute - time.Second)) {
			t.Fatal("an attempt was allowed before its delay")
		}
		now = b.next
	}
	b.record(now, nil)
	if !b.ready(now) || b.failures != 0 {
		t.Error("success did not clear the delay")
	}
}

func TestUnavailableOpenCodeIsNotStartedOnEveryTick(t *testing.T) {
	starts := fakeOpenCode(t, "exit 1")
	buffer, err := openSpool(filepath.Join(t.TempDir(), "spool"), 10)
	if err != nil {
		t.Fatal(err)
	}
	c := &collector{spool: buffer, logger: slog.New(slog.NewTextHandler(io.Discard, nil)), resources: newResourceSampler()}
	for tick := 0; tick < 5; tick++ {
		c.collectOpenCode(context.Background())
		if sample, err := c.resources.Sample(context.Background()); err != nil || sample.Attribution != "host" {
			t.Fatalf("sample = %+v, %v", sample, err)
		}
	}
	if got := starts(); len(got) != 2 {
		t.Errorf("OpenCode started %d times, want one stats and one api call: %v", len(got), got)
	}
}

func TestSharedOpenCodeProcessIsLookedUpOnce(t *testing.T) {
	starts := fakeOpenCode(t, fmt.Sprintf(`echo '{"pid":%d}'`, os.Getpid()))
	sampler := newResourceSampler()
	for tick := 0; tick < 3; tick++ {
		sample, err := sampler.Sample(context.Background())
		if err != nil || sample.Attribution != "harness" || sample.AgentRSSBytes == nil {
			t.Fatalf("sample = %+v, %v", sample, err)
		}
	}
	if got := starts(); len(got) != 1 || got[0] != "api token=none" {
		t.Errorf("OpenCode starts = %v, want one without the collector token", got)
	}
	sampler.agentStartTicks++ // the PID now belongs to another process
	if _, err := sampler.Sample(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := starts(); len(got) != 2 {
		t.Errorf("a replaced process was looked up %d times, want 2", len(got))
	}
}
