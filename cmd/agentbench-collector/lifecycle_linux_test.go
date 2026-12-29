//go:build linux

package main

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

func quiet() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

// fakeServer records what the collector delivers. While down it answers 503.
type fakeServer struct {
	*httptest.Server
	mu       sync.Mutex
	down     bool
	received []string
}

func newFakeServer(t *testing.T) *fakeServer {
	t.Helper()
	s := &fakeServer{}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.down {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		s.received = append(s.received, strings.TrimPrefix(r.URL.Path, "/api/v1/ingest/")+" "+string(body))
	}))
	t.Cleanup(s.Close)
	return s
}

func (s *fakeServer) setDown(down bool) { s.mu.Lock(); s.down = down; s.mu.Unlock() }
func (s *fakeServer) deliveries() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.received...)
}

func TestShutdownIsPromptWhileOpenCodeHangs(t *testing.T) {
	server := newFakeServer(t)
	starts := fakeOpenCode(t, "sleep 300")
	t.Setenv("AGENTBENCH_SERVER", server.URL)
	t.Setenv("AGENTBENCH_SPOOL", filepath.Join(t.TempDir(), "spool"))
	t.Setenv("AGENTBENCH_LOCAL_TELEMETRY_SOCKET", "")

	stopped := make(chan error, 1)
	go func() { stopped <- run(quiet()) }()
	for deadline := time.Now().Add(10 * time.Second); len(starts()) == 0; time.Sleep(5 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("OpenCode was not started")
		}
	}
	// run already listens for the signal, as it does under systemd.
	if err := syscall.Kill(syscall.Getpid(), syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-stopped:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the collector waited for OpenCode instead of stopping")
	}
	got := server.deliveries()
	if len(got) == 0 || !strings.Contains(got[len(got)-1], "collector shutting down") {
		t.Errorf("last delivery = %v, want the shutdown heartbeat", got)
	}
}

func TestQueuedTelemetryArrivesInOrderAfterReconnection(t *testing.T) {
	server := newFakeServer(t)
	buffer, err := openSpool(filepath.Join(t.TempDir(), "spool"), 10)
	if err != nil {
		t.Fatal(err)
	}
	c := &collector{server: server.URL, token: "synthetic", client: server.Client(), spool: buffer, logger: quiet()}
	server.setDown(true)
	for _, body := range []string{`{"n":1}`, `{"n":2}`, `{"n":3}`} {
		buffer.add(envelope{Path: "/api/v1/ingest/resources", Body: json.RawMessage(body), Count: 1})
	}
	c.flush(context.Background())
	if buffer.len() != 3 || !c.nextRetry.After(time.Now()) {
		t.Fatalf("after a failure: %d queued, retry at %v", buffer.len(), c.nextRetry)
	}
	server.setDown(false)
	c.flush(context.Background())
	if got := server.deliveries(); len(got) != 0 {
		t.Fatalf("sent before the retry time: %v", got)
	}
	c.nextRetry = time.Now().Add(-time.Second)
	c.flush(context.Background())
	if got := strings.Join(server.deliveries(), ","); got != `resources {"n":1},resources {"n":2},resources {"n":3}` {
		t.Errorf("deliveries = %s", got)
	}
	if buffer.len() != 0 || c.retryAttempt != 0 || !c.nextRetry.IsZero() {
		t.Errorf("after recovery: %d queued, attempt %d, retry at %v", buffer.len(), c.retryAttempt, c.nextRetry)
	}
}

// The statistics command works but the session endpoint does not: the statistics are kept and the
// next attempt waits.
func TestUnavailableSessionEndpointKeepsStatisticsAndBacksOff(t *testing.T) {
	stats := `{"range":{"from":1796680800000,"to":1796767200000},"sessions":1,"subagents":0,"prompts":1,"steps":1,"tokens":{"input":1,"output":1,"reasoning":0,"cache":{"read":0,"write":0}},"cost":0,"tools":{"mode":"all","totals":{"calls":0,"succeeded":0,"failed":0,"unfinished":0},"usage":[]},"activeDays":1,"streak":1,"activity":[],"models":[]}`
	starts := fakeOpenCode(t, `[ "$1" = stats ] && { echo '`+stats+`'; exit 0; }; exit 1`)
	buffer, err := openSpool(filepath.Join(t.TempDir(), "spool"), 10)
	if err != nil {
		t.Fatal(err)
	}
	c := &collector{spool: buffer, logger: quiet(), resources: newResourceSampler()}
	c.collectOpenCode(context.Background())
	c.collectOpenCode(context.Background())
	if got := starts(); len(got) != 2 {
		t.Errorf("OpenCode starts = %v, want one stats and one api call", got)
	}
	if buffer.len() != 1 || buffer.first().Path != "/api/v1/ingest/opencode/stats" {
		t.Errorf("%d envelopes queued, want the statistics", buffer.len())
	}
	if c.openCode.ready(time.Now()) {
		t.Error("the next attempt does not wait")
	}
}
