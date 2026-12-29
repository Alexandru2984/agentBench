package main

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/Alexandru2984/agentbench/internal/adapters"
)

const version = "0.4.0"

type envelope struct {
	Path  string          `json:"path"`
	Body  json.RawMessage `json:"body"`
	Count int             `json:"count"`
}

type collector struct {
	server       string
	token        string
	client       *http.Client
	spool        *spool
	logger       *slog.Logger
	resources    *resourceSampler
	openCode     backoff
	retryAttempt int
	nextRetry    time.Time
}

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	if err := run(logger); err != nil {
		logger.Error("collector stopped", "error", err)
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	server := strings.TrimRight(os.Getenv("AGENTBENCH_SERVER"), "/")
	token := os.Getenv("AGENTBENCH_COLLECTOR_TOKEN")
	parsed, err := url.Parse(server)
	if err != nil || token == "" || parsed.Host == "" || parsed.Scheme != "https" && !loopbackHTTP(parsed) {
		return errors.New("AGENTBENCH_SERVER must use HTTPS (or loopback HTTP) and AGENTBENCH_COLLECTOR_TOKEN is required")
	}
	spoolPath := os.Getenv("AGENTBENCH_SPOOL")
	if spoolPath == "" {
		spoolPath = "agentbench-collector.spool"
	}
	buffer, err := openSpool(spoolPath, 2000)
	if err != nil {
		return err
	}
	interval := durationEnv("AGENTBENCH_OPENCODE_INTERVAL", 60*time.Second)
	resourceInterval := durationEnv("AGENTBENCH_RESOURCE_INTERVAL", 30*time.Second)
	if interval < 15*time.Second || resourceInterval < 15*time.Second {
		return errors.New("collection intervals must be at least 15 seconds")
	}
	c := &collector{server: server, token: token, client: &http.Client{Timeout: 15 * time.Second, Transport: &http.Transport{TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12}, MaxIdleConns: 2, IdleConnTimeout: 60 * time.Second}}, spool: buffer, logger: logger, resources: newResourceSampler()}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	brokerErrors := make(chan error, 1)
	if socket := os.Getenv("AGENTBENCH_LOCAL_TELEMETRY_SOCKET"); socket != "" {
		roots := strings.Split(os.Getenv("AGENTBENCH_LOCAL_REPO_ROOTS"), ",")
		go func() {
			if err := adapters.ServeLocalTelemetry(ctx, socket, roots, adapters.ExecRunner{}); err != nil {
				brokerErrors <- err
			}
		}()
	}
	c.heartbeat(ctx, "")
	c.flush(ctx)
	if os.Getenv("AGENTBENCH_OPENCODE_ENABLED") != "false" {
		c.collectOpenCode(ctx)
	}
	if os.Getenv("AGENTBENCH_RESOURCES_ENABLED") != "false" {
		c.collectResources(ctx)
	}
	opencodeTicker := time.NewTicker(interval)
	resourceTicker := time.NewTicker(resourceInterval)
	heartbeatTicker := time.NewTicker(30 * time.Second)
	flushTicker := time.NewTicker(15 * time.Second)
	defer opencodeTicker.Stop()
	defer resourceTicker.Stop()
	defer heartbeatTicker.Stop()
	defer flushTicker.Stop()
	for {
		select {
		case err := <-brokerErrors:
			return fmt.Errorf("local telemetry socket: %w", err)
		case <-ctx.Done():
			c.heartbeat(context.Background(), "collector shutting down")
			return nil
		case <-opencodeTicker.C:
			if os.Getenv("AGENTBENCH_OPENCODE_ENABLED") != "false" {
				c.collectOpenCode(ctx)
			}
		case <-resourceTicker.C:
			if os.Getenv("AGENTBENCH_RESOURCES_ENABLED") != "false" {
				c.collectResources(ctx)
			}
		case <-heartbeatTicker.C:
			c.heartbeat(ctx, "")
		case <-flushTicker.C:
			c.flush(ctx)
		}
	}
}

func loopbackHTTP(parsed *url.URL) bool {
	return parsed.Scheme == "http" && (parsed.Hostname() == "127.0.0.1" || parsed.Hostname() == "localhost" || parsed.Hostname() == "::1")
}

func durationEnv(key string, fallback time.Duration) time.Duration {
	seconds, err := strconv.Atoi(os.Getenv(key))
	if err != nil {
		return fallback
	}
	return time.Duration(seconds) * time.Second
}

// backoff spaces out attempts after consecutive failures. An OpenCode command that finds no
// shared server starts its own, which is far too expensive to repeat every few seconds.
type backoff struct {
	failures int
	next     time.Time
}

const maxOpenCodeBackoff = 15 * time.Minute

func (b *backoff) ready(now time.Time) bool { return !now.Before(b.next) }

func (b *backoff) record(now time.Time, err error) {
	if err == nil {
		*b = backoff{}
		return
	}
	delay := maxOpenCodeBackoff
	if b.failures < 4 {
		delay = time.Minute << b.failures
	}
	b.failures++
	b.next = now.Add(delay)
}

// collectOpenCode sends cumulative counters, so a delayed run loses no data.
func (c *collector) collectOpenCode(ctx context.Context) {
	if !c.openCode.ready(time.Now()) {
		return
	}
	runCtx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	stats, err := adapters.CollectOpenCodeStats(runCtx, adapters.ExecRunner{}, 0)
	c.openCode.record(time.Now(), err)
	if err != nil {
		c.logger.Warn("OpenCode stats collection failed", "error", err, "retry_at", c.openCode.next.UTC())
		return
	}
	_, offsetSeconds := time.Now().Zone()
	offsetMinutes := offsetSeconds / 60
	stats.UTCOffsetMinutes = &offsetMinutes
	statsBody, _ := json.Marshal(stats)
	c.spool.add(envelope{Path: "/api/v1/ingest/opencode/stats", Body: statsBody, Count: 1})
	sessions, err := adapters.CollectOpenCodeSessions(runCtx, adapters.ExecRunner{}, 1)
	c.openCode.record(time.Now(), err)
	if err != nil {
		c.logger.Warn("OpenCode session collection failed", "error", err)
		return
	}
	for start := 0; start < len(sessions); start += 100 {
		end := start + 100
		if end > len(sessions) {
			end = len(sessions)
		}
		body, _ := json.Marshal(map[string]any{"sessions": sessions[start:end]})
		c.spool.add(envelope{Path: "/api/v1/ingest/opencode/sessions", Body: body, Count: end - start})
	}
	c.flush(ctx)
}

func (c *collector) collectResources(ctx context.Context) {
	sample, err := c.resources.Sample(ctx)
	if err != nil {
		c.logger.Debug("resource sample unavailable", "error", err)
		return
	}
	body, _ := json.Marshal(map[string]any{"samples": []resourceSample{sample}})
	c.spool.add(envelope{Path: "/api/v1/ingest/resources", Body: body, Count: 1})
}

func (c *collector) heartbeat(ctx context.Context, message string) {
	body, _ := json.Marshal(map[string]string{"version": version, "error": message})
	requestCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := c.send(requestCtx, envelope{Path: "/api/v1/ingest/heartbeat", Body: body}); err != nil {
		c.logger.Debug("heartbeat failed", "error", err)
	}
}

func (c *collector) flush(ctx context.Context) {
	if time.Now().Before(c.nextRetry) {
		return
	}
	for c.spool.len() > 0 {
		item := c.spool.first()
		if err := c.send(ctx, item); err != nil {
			if c.retryAttempt < 8 {
				c.retryAttempt++
			}
			backoff := time.Duration(1<<c.retryAttempt) * time.Second
			if backoff > 5*time.Minute {
				backoff = 5 * time.Minute
			}
			c.nextRetry = time.Now().Add(backoff)
			c.logger.Debug("spool delivery deferred", "queued_events", c.spool.len(), "retry_seconds", int(backoff.Seconds()), "error", err)
			return
		}
		c.spool.removeFirst()
		c.retryAttempt = 0
		c.nextRetry = time.Time{}
	}
}

func (c *collector) send(ctx context.Context, item envelope) error {
	switch item.Path {
	case "/api/v1/ingest/events", "/api/v1/ingest/opencode/stats", "/api/v1/ingest/opencode/sessions", "/api/v1/ingest/resources", "/api/v1/ingest/heartbeat":
	default:
		return fmt.Errorf("unsupported spool destination")
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, c.server+item.Path, bytes.NewReader(item.Body))
	if err != nil {
		return err
	}
	request.Header.Set("Authorization", "Bearer "+c.token)
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("User-Agent", "AgentBench-Collector/"+version)
	response, err := c.client.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 1<<20))
	switch response.StatusCode {
	case http.StatusBadRequest, http.StatusRequestEntityTooLarge, http.StatusUnsupportedMediaType, http.StatusUnprocessableEntity:
		// Retrying cannot fix the envelope itself. Every other failure, including a
		// revoked token or a proxy error, keeps the data in the bounded spool.
		c.logger.Error("server rejected telemetry; dropping invalid envelope", "status", response.StatusCode, "path", item.Path)
		return nil
	case http.StatusUnauthorized, http.StatusForbidden:
		c.logger.Error("collector credential was refused; telemetry stays queued", "status", response.StatusCode)
	}
	if response.StatusCode >= 300 {
		return fmt.Errorf("server returned %s", response.Status)
	}
	return nil
}
