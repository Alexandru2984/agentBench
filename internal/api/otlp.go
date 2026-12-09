package api

import (
	"context"
	"io"
	"net/http"
	"time"

	"github.com/Alexandru2984/agentbench/internal/adapters"
	"github.com/Alexandru2984/agentbench/internal/telemetry"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
)

func (s *Server) otlpMetrics(c *gin.Context) { s.handleOTLP(c) }
func (s *Server) otlpLogs(c *gin.Context)    { s.handleOTLP(c) }

func (s *Server) handleOTLP(c *gin.Context) {
	if contentType := c.GetHeader("Content-Type"); contentType != "application/json" && contentType != "application/json; charset=utf-8" {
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
	accepted, rejected := 0, parsed.Rejected
	for _, delta := range parsed.Deltas {
		event := delta.Event
		if delta.Cumulative {
			value, skip, err := s.applyCumulativeDelta(c.Request.Context(), identity.CollectorID, delta)
			if err != nil {
				respondError(c, http.StatusInternalServerError, "checkpoint_failed", "Unable to process cumulative metric checkpoint")
				return
			}
			if skip {
				continue
			}
			replaceEventValue(&event, value)
		}
		if err := event.Normalize(time.Now()); err != nil {
			rejected++
			continue
		}
		result := s.persistEvents(c.Request.Context(), identity, []telemetry.Event{event})
		if result.err != nil {
			respondError(c, http.StatusInternalServerError, "ingestion_failed", "Unable to persist OTLP observation")
			return
		}
		accepted += result.Accepted
	}
	if accepted > 0 {
		s.publishChange(c.Request.Context(), identity.User.ID)
	}
	c.JSON(http.StatusOK, gin.H{"accepted": accepted, "rejected": rejected, "partial": rejected > 0, "sensitive_attributes": "discarded at parse boundary"})
}

func (s *Server) applyCumulativeDelta(ctx context.Context, collectorID string, delta adapters.SeriesDelta) (int64, bool, error) {
	tx, err := s.store.Pool.Begin(ctx)
	if err != nil {
		return 0, false, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var previous int64
	err = tx.QueryRow(ctx, `SELECT last_value FROM otel_checkpoints WHERE collector_id=$1 AND series_key=$2 FOR UPDATE`, collectorID, delta.SeriesKey[:]).Scan(&previous)
	notFound := err == pgx.ErrNoRows
	if err != nil && !notFound {
		return 0, false, err
	}
	value := delta.Current
	skip := false
	if notFound {
		// The first observation of an existing cumulative series is a baseline,
		// not historical delta usage. It must not be counted again.
		skip = true
	} else if delta.Current >= previous {
		value = delta.Current - previous
		skip = value == 0
	} else {
		// A lower value indicates a counter reset; count only the new counter.
		value = delta.Current
	}
	_, err = tx.Exec(ctx, `INSERT INTO otel_checkpoints(collector_id,series_key,last_value,last_timestamp) VALUES($1,$2,$3,$4) ON CONFLICT(collector_id,series_key) DO UPDATE SET last_value=EXCLUDED.last_value,last_timestamp=EXCLUDED.last_timestamp,updated_at=now()`, collectorID, delta.SeriesKey[:], delta.Current, delta.Event.ObservedAt)
	if err != nil {
		return 0, false, err
	}
	return value, skip, tx.Commit(ctx)
}

func replaceEventValue(event *telemetry.Event, value int64) {
	switch {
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
