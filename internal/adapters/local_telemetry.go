package adapters

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

const maxTelemetryResponse = 16 << 20

type LocalTelemetryRequest struct {
	Operation  string    `json:"operation"`
	Repository string    `json:"repository,omitempty"`
	From       time.Time `json:"from,omitempty"`
	To         time.Time `json:"to,omitempty"`
}

type LocalTelemetryResponse struct {
	Stats      OpenCodeStats     `json:"stats"`
	Sessions   []OpenCodeSession `json:"sessions"`
	Repository string            `json:"repository"`
	Git        GitStats          `json:"git"`
}

func RequestLocalTelemetry(ctx context.Context, path string, input LocalTelemetryRequest) (LocalTelemetryResponse, error) {
	var result LocalTelemetryResponse
	body, err := json.Marshal(input)
	if err != nil {
		return result, err
	}
	transport := &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "unix", path)
	}, DisableKeepAlives: true}
	defer transport.CloseIdleConnections()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://localhost/snapshot", bytes.NewReader(body))
	if err != nil {
		return result, err
	}
	res, err := (&http.Client{Transport: transport, Timeout: 55 * time.Second}).Do(req)
	if err != nil {
		return result, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return result, errors.New("local telemetry request failed")
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, maxTelemetryResponse+1))
	if err != nil || len(data) > maxTelemetryResponse {
		return result, errors.New("invalid telemetry response")
	}
	err = json.Unmarshal(data, &result)
	return result, err
}

// ServeLocalTelemetry accepts only the fixed telemetry operations over a private Unix socket.
// Filesystem access is limited to repository metadata and the configured repository roots.
func ServeLocalTelemetry(ctx context.Context, path string, roots []string, runner CommandRunner) error {
	if !filepath.IsAbs(path) || len(roots) == 0 {
		return errors.New("local socket and repository roots are required")
	}
	// The service owns its private runtime directory. Refuse to unlink anything else.
	if info, err := os.Lstat(path); err == nil {
		if info.Mode()&os.ModeSocket == 0 {
			return errors.New("local socket path already exists")
		}
		if err := os.Remove(path); err != nil {
			return err
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	listener, err := net.Listen("unix", path)
	if err != nil {
		return err
	}
	defer listener.Close()
	if err := os.Chmod(path, 0660); err != nil {
		return err
	}
	slots := make(chan struct{}, 1)
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/snapshot" || r.URL.RawQuery != "" {
			http.Error(w, "unsupported request", http.StatusBadRequest)
			return
		}
		select {
		case slots <- struct{}{}:
			defer func() { <-slots }()
		default:
			http.Error(w, "busy", http.StatusTooManyRequests)
			return
		}
		var input LocalTelemetryRequest
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&input); err != nil || dec.Decode(new(any)) != io.EOF {
			http.Error(w, "invalid request", 400)
			return
		}
		requestCtx, cancel := context.WithTimeout(r.Context(), 45*time.Second)
		defer cancel()
		var result LocalTelemetryResponse
		var err error
		switch input.Operation {
		case "opencode":
			if input.Repository != "" || !input.From.IsZero() || !input.To.IsZero() {
				http.Error(w, "invalid request", 400)
				return
			}
			result.Stats, err = CollectOpenCodeStats(requestCtx, runner, 0)
			if err == nil {
				result.Sessions, err = CollectOpenCodeSessions(requestCtx, runner, 100)
			}
		case "repository", "git":
			result.Repository, err = RegisteredRepository(input.Repository, roots)
			if err == nil && input.Operation == "git" {
				if input.From.IsZero() || input.To.IsZero() || input.From.After(input.To) || input.To.Sub(input.From) > 366*24*time.Hour {
					http.Error(w, "invalid date range", 400)
					return
				}
				result.Git, err = CollectGitStats(requestCtx, result.Repository, input.From, input.To)
			}
		default:
			http.Error(w, "unsupported operation", 400)
			return
		}
		if err != nil {
			http.Error(w, "telemetry unavailable", 502)
			return
		}
		data, err := json.Marshal(result)
		if err != nil || len(data) > maxTelemetryResponse {
			http.Error(w, "telemetry unavailable", 502)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(data)
	})
	srv := &http.Server{Handler: handler, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 5 * time.Second, WriteTimeout: 55 * time.Second, MaxHeaderBytes: 4096, IdleTimeout: 5 * time.Second}
	go func() { <-ctx.Done(); _ = srv.Close() }()
	err = srv.Serve(listener)
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}
