package api

import (
	"context"
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/Alexandru2984/agentbench/internal/adapters"
	"github.com/Alexandru2984/agentbench/internal/auth"
	"github.com/Alexandru2984/agentbench/internal/telemetry"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
)

func (s *Server) otlpMetrics(c *gin.Context) { s.handleOTLP(c) }
func (s *Server) otlpLogs(c *gin.Context)    { s.handleOTLP(c) }

func (s *Server) handleOTLP(c *gin.Context) {
	if c.ContentType() != "application/json" {
		respondError(c, http.StatusUnsupportedMediaType, "otlp_json_required", "This lightweight receiver supports OTLP HTTP/JSON; configure http/json, not gRPC or protobuf")
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 4<<20)
	body, err := io.ReadAll(c.Request.Body)
	if err != nil {
		respondError(c, http.StatusRequestEntityTooLarge, "payload_too_large", "OTLP payload exceeds 4 MiB")
		return
	}
	parsed, err := adapters.ParseOTLP(body, time.Now())
	if err != nil {
		respondError(c, http.StatusBadRequest, "invalid_otlp", "Invalid OTLP JSON")
		return
	}
	identity := currentIdentity(c)
	accepted, rejected, err := s.persistOTLP(c.Request.Context(), identity, parsed)
	if err != nil {
		s.logger.Error("OTLP ingestion failed", "error", err, "collector_id", identity.CollectorID)
		respondError(c, http.StatusServiceUnavailable, "ingestion_failed", "Unable to persist OTLP observations; retry with backoff")
		return
	}
	if accepted > 0 {
		s.publishChange(c.Request.Context(), identity.User.ID)
	}
	c.JSON(http.StatusOK, gin.H{"accepted": accepted, "rejected": rejected, "partial": rejected > 0, "sensitive_attributes": "discarded at parse boundary"})
}

// persistOTLP stores one export atomically. Counter checkpoints and the events
// derived from them commit together, so a crash can neither lose nor repeat a
// delta: the exporter retries the whole request.
func (s *Server) persistOTLP(ctx context.Context, identity auth.Identity, parsed adapters.OTLPResult) (int, int, error) {
	tx, err := s.store.Pool.Begin(ctx)
	if err != nil {
		return 0, 0, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	rejected := parsed.Rejected
	events := make([]telemetry.Event, 0, len(parsed.Deltas))
	for _, delta := range parsed.Deltas {
		event := delta.Event
		// Validate before touching the checkpoint; a rejected event must not advance it.
		if err := event.Normalize(time.Now()); err != nil {
			rejected++
			continue
		}
		if delta.Cumulative {
			value, skip, err := applyCumulativeDelta(ctx, tx, identity.CollectorID, delta)
			if err != nil {
				return 0, 0, err
			}
			if skip {
				continue
			}
			replaceEventValue(&event, value)
		}
		events = append(events, event)
	}
	result := s.persistEventsTx(ctx, tx, identity, events)
	if result.err != nil {
		return 0, 0, result.err
	}
	return result.Accepted, rejected, tx.Commit(ctx)
}

func applyCumulativeDelta(ctx context.Context, tx pgx.Tx, collectorID string, delta adapters.SeriesDelta) (int64, bool, error) {
	var previous int64
	var previousAt time.Time
	err := tx.QueryRow(ctx, `SELECT last_value,last_timestamp FROM otel_checkpoints WHERE collector_id=$1 AND series_key=$2 FOR UPDATE`, collectorID, delta.SeriesKey[:]).Scan(&previous, &previousAt)
	notFound := errors.Is(err, pgx.ErrNoRows)
	if err != nil && !notFound {
		return 0, false, err
	}
	value := delta.Current
	skip := false
	switch {
	case notFound:
		// A counter that started recently has only counted usage nobody has seen
		// yet. Older or undated counters are a baseline, not new usage.
		age := delta.Event.ObservedAt.Sub(delta.StartedAt)
		skip = delta.StartedAt.IsZero() || age < 0 || age > 24*time.Hour || value == 0
	case !delta.Event.ObservedAt.After(previousAt):
		// A retried or reordered export must not look like a counter reset.
		return 0, true, nil
	case delta.Current >= previous:
		value = delta.Current - previous
		skip = value == 0
	}
	_, err = tx.Exec(ctx, `INSERT INTO otel_checkpoints(collector_id,series_key,last_value,last_timestamp) VALUES($1,$2,$3,$4) ON CONFLICT(collector_id,series_key) DO UPDATE SET last_value=EXCLUDED.last_value,last_timestamp=EXCLUDED.last_timestamp,updated_at=now()`, collectorID, delta.SeriesKey[:], delta.Current, delta.Event.ObservedAt)
	return value, skip, err
}

func replaceEventValue(event *telemetry.Event, value int64) {
	switch {
	case event.OutputTokens != nil && event.ReasoningTokens != nil:
		event.OutputTokens, event.ReasoningTokens = &value, &value
	case event.InputTokens != nil:
		event.InputTokens = &value
	case event.OutputTokens != nil:
		event.OutputTokens = &value
	case event.CacheReadTokens != nil:
		event.CacheReadTokens = &value
	case event.CacheWriteTokens != nil:
		event.CacheWriteTokens = &value
	case event.ReasoningTokens != nil:
		event.ReasoningTokens = &value
	case event.HarnessCostMicros != nil:
		event.HarnessCostMicros = &value
	}
}
