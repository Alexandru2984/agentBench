package adapters

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestFetchOpenCodeGoUsage(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer synthetic-key" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"usage":{"rolling":{"status":"ok","percent":30,"resetsAt":"2026-11-21T15:00:00.000Z"},"weekly":{"status":"rate-limited","percent":100,"resetsAt":"2026-11-23T00:00:00.000Z"},"monthly":{"status":"ok","percent":50,"resetsAt":"2026-12-01T00:00:00.000Z"}}}`))
	}))
	defer server.Close()
	usage, err := fetchOpenCodeGoUsage(context.Background(), server.Client(), server.URL, "synthetic-key")
	if err != nil {
		t.Fatal(err)
	}
	if usage.Usage.Rolling.Percent != 30 || usage.Usage.Weekly.Status != "rate-limited" {
		t.Fatalf("unexpected usage: %+v", usage)
	}
	if usage.Usage.Monthly.ResetsAt.Before(time.Now().AddDate(-1, 0, 0)) {
		t.Fatal("reset timestamp not parsed")
	}
}

func TestFetchOpenCodeGoUsageRejectsInvalidMeter(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"usage":{"rolling":{"status":"ok","percent":101,"resetsAt":"2026-11-21T15:00:00.000Z"},"weekly":{"status":"ok","percent":1,"resetsAt":"2026-11-23T00:00:00.000Z"},"monthly":{"status":"ok","percent":2,"resetsAt":"2026-12-01T00:00:00.000Z"}}}`))
	}))
	defer server.Close()
	if _, err := fetchOpenCodeGoUsage(context.Background(), server.Client(), server.URL, "synthetic-key"); err == nil {
		t.Fatal("invalid percentage accepted")
	}
}
