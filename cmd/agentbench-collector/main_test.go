package main

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"testing"
	"time"
)

func TestLoopbackHTTP(t *testing.T) {
	for _, test := range []struct {
		raw  string
		want bool
	}{{"http://127.0.0.1:18120", true}, {"http://localhost:18120", true}, {"http://example.com", false}, {"https://usage.micutu.com", false}} {
		parsed, _ := url.Parse(test.raw)
		if got := loopbackHTTP(parsed); got != test.want {
			t.Errorf("%s = %v", test.raw, got)
		}
	}
}

func TestDurationEnv(t *testing.T) {
	t.Setenv("TEST_INTERVAL", "30")
	if got := durationEnv("TEST_INTERVAL", time.Minute); got != 30*time.Second {
		t.Fatal(got)
	}
}

func TestRefusedCredentialKeepsTelemetryQueued(t *testing.T) {
	for status, wantQueued := range map[int]int{http.StatusUnauthorized: 1, http.StatusForbidden: 1, http.StatusRequestTimeout: 1, http.StatusBadGateway: 1, http.StatusBadRequest: 0, http.StatusAccepted: 0} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(status) }))
		buffer, err := openSpool(filepath.Join(t.TempDir(), "spool"), 10)
		if err != nil {
			t.Fatal(err)
		}
		buffer.add(envelope{Path: "/api/v1/ingest/resources", Body: []byte(`{}`), Count: 1})
		c := &collector{server: server.URL, token: "synthetic", client: server.Client(), spool: buffer, logger: slog.New(slog.NewTextHandler(io.Discard, nil))}
		c.flush(context.Background())
		server.Close()
		if got := buffer.len(); got != wantQueued {
			t.Errorf("status %d left %d queued, want %d", status, got, wantQueued)
		}
	}
}
