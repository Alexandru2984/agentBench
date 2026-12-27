package adapters

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestLocalTelemetryRepositoryBoundary(t *testing.T) {
	root := t.TempDir()
	repo := filepath.Join(root, "repo")
	if err := os.MkdirAll(filepath.Join(repo, ".git"), 0700); err != nil {
		t.Fatal(err)
	}
	socket := filepath.Join(t.TempDir(), "collector.sock")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	errs := make(chan error, 1)
	go func() { errs <- ServeLocalTelemetry(ctx, socket, []string{root}, fakeRunner{}) }()
	for i := 0; i < 100; i++ {
		if info, err := os.Stat(socket); err == nil && info.Mode().Perm() == 0660 {
			break
		}
		select {
		case err := <-errs:
			t.Fatal(err)
		default:
		}
		time.Sleep(10 * time.Millisecond)
	}
	got, err := RequestLocalTelemetry(ctx, socket, LocalTelemetryRequest{Operation: "repository", Repository: repo})
	if err != nil || got.Repository != repo {
		t.Fatalf("repository: %q, %v", got.Repository, err)
	}
	outside := filepath.Join(t.TempDir(), "other")
	if err := os.MkdirAll(filepath.Join(outside, ".git"), 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := RequestLocalTelemetry(ctx, socket, LocalTelemetryRequest{Operation: "repository", Repository: outside}); err == nil {
		t.Fatal("outside repository accepted")
	}
	if _, err := RequestLocalTelemetry(ctx, socket, LocalTelemetryRequest{Operation: "command", Repository: repo}); err == nil {
		t.Fatal("arbitrary operation accepted")
	}
	cancel()
	select {
	case err := <-errs:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("socket did not stop")
	}
}
