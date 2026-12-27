package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/Alexandru2984/agentbench/internal/adapters"
	"github.com/Alexandru2984/agentbench/internal/auth"
	"github.com/Alexandru2984/agentbench/internal/telemetry"
	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"
	"github.com/jackc/pgx/v5"
)

type ingestJob struct {
	identity auth.Identity
	events   []telemetry.Event
	done     chan ingestResult
}

type ingestResult struct {
	Accepted   int      `json:"accepted"`
	Duplicates int      `json:"duplicates"`
	Rejected   int      `json:"rejected"`
	Errors     []string `json:"errors,omitempty"`
	err        error
}

func (s *Server) startWorkers(ctx context.Context) {
	for worker := 0; worker < 2; worker++ {
		go func() {
			for {
				select {
				case <-ctx.Done():
					return
				case job := <-s.ingest:
					result := s.persistEvents(ctx, job.identity, job.events)
					select {
					case job.done <- result:
					default:
					}
				}
			}
		}()
	}
	go func() {
		ticker := time.NewTicker(5 * time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if err := s.auth.CleanExpired(ctx); err != nil {
					s.logger.Error("expired credential cleanup failed", "error", err)
				}
				s.runAlerts(ctx)
			}
		}
	}()
	go s.maintenanceLoop(ctx)
	go s.webhookLoop(ctx)
}

func decodeStrict(c *gin.Context, destination any, maximum int64) error {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maximum)
	body, err := io.ReadAll(c.Request.Body)
	if err != nil {
		return err
	}
	if bytes.Contains(body, []byte(`\u0000`)) {
		return errors.New("NUL characters are not allowed")
	}
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.DisallowUnknownFields()
	decoder.UseNumber()
	if err := decoder.Decode(destination); err != nil {
		return err
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		return errors.New("only one JSON value is allowed")
	}
	if binding.Validator != nil {
		if err := binding.Validator.ValidateStruct(destination); err != nil {
			return err
		}
	}
	return nil
}

func (s *Server) ingestEvents(c *gin.Context) {
	var input struct {
		Events []telemetry.Event `json:"events" binding:"required"`
	}
	if err := decodeStrict(c, &input, 4<<20); err != nil {
		respondError(c, http.StatusBadRequest, "invalid_telemetry", "Telemetry JSON exceeds limits or contains unsupported fields")
		return
	}
	if len(input.Events) == 0 || len(input.Events) > telemetry.MaxBatchSize {
		respondError(c, http.StatusBadRequest, "invalid_batch", "A batch must contain between 1 and 100 events")
		return
	}
	result := ingestResult{}
	valid := make([]telemetry.Event, 0, len(input.Events))
	for i := range input.Events {
		if err := input.Events[i].Normalize(time.Now()); err != nil {
			result.Rejected++
			if len(result.Errors) < 10 {
				result.Errors = append(result.Errors, fmt.Sprintf("event %d: %s", i, err.Error()))
			}
			continue
		}
		valid = append(valid, input.Events[i])
	}
	if len(valid) > 0 {
		if s.workerCtx.Err() != nil {
			respondError(c, http.StatusServiceUnavailable, "server_shutting_down", "Server is shutting down; retry shortly")
			return
		}
		job := ingestJob{identity: currentIdentity(c), events: valid, done: make(chan ingestResult, 1)}
		select {
		case <-s.workerCtx.Done():
			respondError(c, http.StatusServiceUnavailable, "server_shutting_down", "Server is shutting down; retry shortly")
			return
		case s.ingest <- job:
		case <-c.Request.Context().Done():
			return
		default:
			respondError(c, http.StatusTooManyRequests, "ingestion_backpressure", "Ingestion queue is full; retry with backoff")
			return
		}
		select {
		case persisted := <-job.done:
			result.Accepted, result.Duplicates, result.err = persisted.Accepted, persisted.Duplicates, persisted.err
		case <-s.workerCtx.Done():
			respondError(c, http.StatusServiceUnavailable, "server_shutting_down", "Server is shutting down; retry with the same event identifiers")
			return
		case <-c.Request.Context().Done():
			return
		case <-time.After(8 * time.Second):
			respondError(c, http.StatusServiceUnavailable, "ingestion_timeout", "Ingestion is taking longer than expected; retry with the same event identifiers")
			return
		}
	}
	if result.err != nil {
		s.logger.Error("event ingestion failed", "error", result.err, "collector_id", currentIdentity(c).CollectorID)
		respondError(c, http.StatusInternalServerError, "ingestion_failed", "Unable to persist telemetry; retry with the same event identifiers")
		return
	}
	if result.Accepted > 0 {
		s.publishChange(c.Request.Context(), currentIdentity(c).User.ID)
	}
	c.JSON(http.StatusAccepted, result)
}

func (s *Server) persistEvents(ctx context.Context, identity auth.Identity, events []telemetry.Event) ingestResult {
	tx, err := s.store.Pool.Begin(ctx)
	if err != nil {
		return ingestResult{err: err}
	}
	defer func() { _ = tx.Rollback(ctx) }()
	result := s.persistEventsTx(ctx, tx, identity, events)
	if result.err != nil {
		return result
	}
	result.err = tx.Commit(ctx)
	return result
}

// sessionSource folds the metric and log signals of one exporter together.
// Keeping them apart would list every session twice and stop request-level logs
// from taking precedence over the metrics that repeat them.
func sessionSource(source string) string {
	if base, ok := strings.CutSuffix(source, "-otel-metrics"); ok {
		return base + "-otel"
	}
	if base, ok := strings.CutSuffix(source, "-otel-logs"); ok {
		return base + "-otel"
	}
	return source
}

func (s *Server) persistEventsTx(ctx context.Context, tx pgx.Tx, identity auth.Identity, events []telemetry.Event) ingestResult {
	result := ingestResult{}
	for _, event := range events {
		var sessionID *string
		var projectID *string
		if event.ProjectExternalID != "" {
			var id string
			alias := "Project " + shortHash(event.ProjectExternalID)
			err := tx.QueryRow(ctx, `INSERT INTO projects(user_id,host_id,external_id,alias) VALUES($1,$2,$3,$4) ON CONFLICT(user_id,external_id) DO UPDATE SET host_id=EXCLUDED.host_id RETURNING id`, identity.User.ID, identity.HostID, event.ProjectExternalID, alias).Scan(&id)
			if err != nil {
				result.err = err
				return result
			}
			projectID = &id
		}
		if event.ExternalSessionID != "" {
			var id string
			err := tx.QueryRow(ctx, `INSERT INTO agent_sessions(user_id,host_id,project_id,external_id,harness,provider,model,started_at,last_event_at,source,source_version,data_quality) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$8,$9,$10,$11)
				ON CONFLICT(user_id,source,external_id) DO UPDATE SET started_at=LEAST(agent_sessions.started_at,EXCLUDED.started_at),last_event_at=GREATEST(agent_sessions.last_event_at,EXCLUDED.last_event_at),provider=COALESCE(EXCLUDED.provider,agent_sessions.provider),model=COALESCE(EXCLUDED.model,agent_sessions.model),project_id=COALESCE(EXCLUDED.project_id,agent_sessions.project_id),updated_at=now() RETURNING id`, identity.User.ID, identity.HostID, projectID, event.ExternalSessionID, event.Harness, nullable(event.Provider), nullable(event.Model), event.ObservedAt, sessionSource(event.Source), event.SourceVersion, event.DataQuality).Scan(&id)
			if err != nil {
				result.err = err
				return result
			}
			sessionID = &id
		}
		fingerprint := event.Fingerprint(identity.User.ID)
		command, err := tx.Exec(ctx, `INSERT INTO usage_events(user_id,session_id,host_id,project_id,observed_at,source,source_version,collection_method,external_event_id,fingerprint,harness,provider,model,input_tokens,output_tokens,cache_read_tokens,cache_write_tokens,reasoning_tokens,total_tokens,request_count,turn_count,duration_ms,time_to_first_token_ms,tool_category,tool_duration_ms,error_category,retry_count,harness_cost_micros,data_quality,attributes)
			VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21,$22,$23,$24,$25,$26,$27,$28,$29,'{}') ON CONFLICT DO NOTHING`, identity.User.ID, sessionID, identity.HostID, projectID, event.ObservedAt, event.Source, event.SourceVersion, event.CollectionMethod, event.ExternalEventID, fingerprint[:], event.Harness, nullable(event.Provider), nullable(event.Model), event.InputTokens, event.OutputTokens, event.CacheReadTokens, event.CacheWriteTokens, event.ReasoningTokens, event.TotalTokens(), event.RequestCount, event.TurnCount, event.DurationMS, event.TimeToFirstTokenMS, nullable(event.ToolCategory), event.ToolDurationMS, nullable(event.ErrorCategory), event.RetryCount, event.HarnessCostMicros, event.DataQuality)
		if err != nil {
			result.err = err
			return result
		}
		if command.RowsAffected() == 1 {
			result.Accepted++
		} else {
			result.Duplicates++
		}
	}
	return result
}

func nullable(value string) any {
	if value == "" {
		return nil
	}
	return value
}

func shortHash(value string) string {
	fingerprint := sha256Sum(value)
	return fingerprint[:8]
}

func (s *Server) ingestOpenCodeStats(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 4<<20)
	stats, err := adapters.ParseOpenCodeStats(c.Request.Body)
	if err != nil {
		respondError(c, http.StatusBadRequest, "invalid_opencode_stats", "Unsupported OpenCode stats document")
		return
	}
	if err := s.persistOpenCodeStats(c.Request.Context(), currentIdentity(c), stats); err != nil {
		s.logger.Error("OpenCode stats import failed", "error", err)
		respondError(c, http.StatusBadRequest, "opencode_import_failed", "Unable to import OpenCode stats; verify the time range and counters")
		return
	}
	s.publishChange(c.Request.Context(), currentIdentity(c).User.ID)
	c.JSON(http.StatusAccepted, gin.H{"imported": true, "models": len(stats.Models)})
}

func (s *Server) persistOpenCodeStats(ctx context.Context, identity auth.Identity, stats adapters.OpenCodeStats) error {
	from, to := adapters.Milliseconds(stats.Range.From), adapters.Milliseconds(stats.Range.To)
	if to.Sub(from) < 0 || to.Sub(from) > 32*time.Hour {
		return errors.New("only daily OpenCode stats ranges are accepted")
	}
	// The range starts at local midnight on the collecting host, so the calendar
	// day must be resolved with that host's offset, not the viewer's timezone.
	location := time.Local
	if stats.UTCOffsetMinutes != nil && *stats.UTCOffsetMinutes >= -14*60 && *stats.UTCOffsetMinutes <= 14*60 {
		location = time.FixedZone("collector", *stats.UTCOffsetMinutes*60)
	}
	day := from.In(location).Format("2006-01-02")
	tx, err := s.store.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	cost, err := adapters.USDToMicros(stats.Cost)
	if err != nil {
		return err
	}
	// Model rows hold usage. The overall row holds non-additive session/prompt metadata.
	overallOnly := len(stats.Models) == 0
	var overallSteps *int64
	if overallOnly {
		overallSteps = &stats.Steps
	}
	if err := upsertDaily(ctx, tx, identity, day, "", "", &stats.Sessions, &stats.Prompts, overallSteps, tokenPointers(stats.Tokens, overallOnly), costIf(overallOnly, cost), &stats.Tools.Totals.Calls, &stats.Tools.Totals.Failed); err != nil {
		return err
	}
	for _, model := range stats.Models {
		cost, err := adapters.USDToMicros(model.Cost)
		if err != nil {
			return err
		}
		if model.Model.ID == "" || model.Model.ProviderID == "" || len(model.Model.ID) > 256 || len(model.Model.ProviderID) > 256 {
			return errors.New("invalid model identifier")
		}
		if err := upsertDaily(ctx, tx, identity, day, model.Model.ProviderID, model.Model.ID, nil, nil, &model.Steps, tokenPointers(model.Tokens, true), cost, nil, nil); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

func tokenPointers(tokens adapters.TokenUsage, include bool) [5]*int64 {
	if !include {
		return [5]*int64{}
	}
	return [5]*int64{&tokens.Input, &tokens.Output, &tokens.Cache.Read, &tokens.Cache.Write, &tokens.Reasoning}
}

func costIf(include bool, value *int64) *int64 {
	if include {
		return value
	}
	return nil
}

func upsertDaily(ctx context.Context, tx pgx.Tx, identity auth.Identity, day, provider, model string, sessions, prompts, steps *int64, tokens [5]*int64, cost *int64, toolCalls, toolFailures *int64) error {
	_, err := tx.Exec(ctx, `INSERT INTO daily_usage(user_id,day,host_id,harness,provider,model,source,sessions,prompts,steps,input_tokens,output_tokens,cache_read_tokens,cache_write_tokens,reasoning_tokens,tool_calls,tool_failures,harness_cost_micros) VALUES($1,$2,$3,'opencode',$4,$5,'opencode-stats',$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16)
		ON CONFLICT(user_id,day,source,harness,provider,model,host_id,project_id) DO UPDATE SET sessions=EXCLUDED.sessions,prompts=EXCLUDED.prompts,steps=EXCLUDED.steps,input_tokens=EXCLUDED.input_tokens,output_tokens=EXCLUDED.output_tokens,cache_read_tokens=EXCLUDED.cache_read_tokens,cache_write_tokens=EXCLUDED.cache_write_tokens,reasoning_tokens=EXCLUDED.reasoning_tokens,tool_calls=EXCLUDED.tool_calls,tool_failures=EXCLUDED.tool_failures,harness_cost_micros=EXCLUDED.harness_cost_micros,updated_at=now()`, identity.User.ID, day, identity.HostID, provider, model, sessions, prompts, steps, tokens[0], tokens[1], tokens[2], tokens[3], tokens[4], toolCalls, toolFailures, cost)
	return err
}

func (s *Server) collectOpenCode(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), 60*time.Second)
	defer cancel()
	identity := currentIdentity(c)
	hostID, err := s.ensureLocalHost(ctx, identity.User.ID)
	if err != nil {
		respondError(c, http.StatusInternalServerError, "host_failed", "Unable to initialize the local host")
		return
	}
	identity.HostID = hostID
	var stats adapters.OpenCodeStats
	var sessions []adapters.OpenCodeSession
	if s.cfg.LocalTelemetrySocket != "" {
		snapshot, err := adapters.RequestLocalTelemetry(ctx, s.cfg.LocalTelemetrySocket, adapters.LocalTelemetryRequest{Operation: "opencode"})
		if err != nil {
			respondError(c, http.StatusBadGateway, "opencode_unavailable", "The local telemetry collector is unavailable")
			return
		}
		stats, sessions = snapshot.Stats, snapshot.Sessions
	} else {
		runner := adapters.ExecRunner{}
		stats, err = adapters.CollectOpenCodeStats(ctx, runner, 0)
		if err == nil {
			sessions, err = adapters.CollectOpenCodeSessions(ctx, runner, 100)
		}
		if err != nil {
			respondError(c, http.StatusBadGateway, "opencode_unavailable", "The official OpenCode telemetry is unavailable")
			return
		}
	}
	if err := s.persistOpenCodeStats(ctx, identity, stats); err != nil {
		respondError(c, http.StatusBadRequest, "opencode_import_failed", "Unable to normalize OpenCode stats")
		return
	}
	accepted, err := s.persistOpenCodeSessions(ctx, identity, sessions)
	if err != nil {
		s.logger.Error("OpenCode session import failed", "error", err)
		respondError(c, http.StatusInternalServerError, "session_import_failed", "Unable to persist OpenCode sessions")
		return
	}
	s.publishChange(ctx, identity.User.ID)
	c.JSON(http.StatusOK, gin.H{"stats_imported": true, "sessions_observed": len(sessions), "snapshots_written": accepted, "live_events": "passive API snapshots; no global configuration changed"})
}

func (s *Server) ensureLocalHost(ctx context.Context, userID string) (string, error) {
	var id string
	err := s.store.Pool.QueryRow(ctx, `INSERT INTO hosts(user_id,name,pseudonym) VALUES($1,'Local machine','local') ON CONFLICT(user_id,pseudonym) DO UPDATE SET name=EXCLUDED.name RETURNING id`, userID).Scan(&id)
	return id, err
}

func (s *Server) persistOpenCodeSessions(ctx context.Context, identity auth.Identity, sessions []adapters.OpenCodeSession) (int, error) {
	accepted := 0
	for _, item := range sessions {
		if item.ID == "" || item.ProjectID == "" || item.Time.Created <= 0 || item.Time.Updated < item.Time.Created {
			continue
		}
		provider, model := "", ""
		if item.Model != nil {
			provider, model = item.Model.ProviderID, item.Model.ID
		}
		cost, err := adapters.USDToMicros(item.Cost)
		if err != nil {
			return accepted, err
		}
		observed := adapters.Milliseconds(item.Time.Created)
		event := telemetry.Event{ObservedAt: observed, Source: "opencode-api", SourceVersion: "2.5.0", CollectionMethod: "session_snapshot", ExternalEventID: item.ID, ExternalSessionID: item.ID, ProjectExternalID: item.ProjectID, Harness: "opencode", Provider: provider, Model: model, InputTokens: &item.Tokens.Input, OutputTokens: &item.Tokens.Output, CacheReadTokens: &item.Tokens.Cache.Read, CacheWriteTokens: &item.Tokens.Cache.Write, ReasoningTokens: &item.Tokens.Reasoning, HarnessCostMicros: cost, DataQuality: telemetry.HarnessReported}
		if err := event.Normalize(time.Now()); err != nil {
			continue
		}
		// Snapshots update the same source event, never add another request or token delta.
		result := s.persistSessionSnapshot(ctx, identity, event, item)
		if err := result; err != nil {
			return accepted, err
		}
		accepted++
	}
	return accepted, nil
}

func (s *Server) persistSessionSnapshot(ctx context.Context, identity auth.Identity, event telemetry.Event, item adapters.OpenCodeSession) error {
	tx, err := s.store.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var projectID string
	if err := tx.QueryRow(ctx, `INSERT INTO projects(user_id,host_id,external_id,alias) VALUES($1,$2,$3,$4) ON CONFLICT(user_id,external_id) DO UPDATE SET host_id=EXCLUDED.host_id RETURNING id`, identity.User.ID, identity.HostID, item.ProjectID, "Project "+shortHash(item.ProjectID)).Scan(&projectID); err != nil {
		return err
	}
	status := "unknown"
	var ended any
	switch item.Outcome {
	case "succeeded":
		status, ended = "completed", adapters.Milliseconds(item.Time.Updated)
	case "failed":
		status, ended = "interrupted", adapters.Milliseconds(item.Time.Updated)
	case "interrupted":
		status, ended = "interrupted", adapters.Milliseconds(item.Time.Updated)
	}
	var sessionID string
	if err := tx.QueryRow(ctx, `INSERT INTO agent_sessions(user_id,host_id,project_id,external_id,harness,provider,model,status,started_at,ended_at,last_event_at,source,source_version,data_quality) VALUES($1,$2,$3,$4,'opencode',$5,$6,$7,$8,$9,$10,'opencode-api','2.5.0','harness_reported') ON CONFLICT(user_id,source,external_id) DO UPDATE SET provider=EXCLUDED.provider,model=EXCLUDED.model,status=EXCLUDED.status,ended_at=EXCLUDED.ended_at,last_event_at=EXCLUDED.last_event_at,project_id=EXCLUDED.project_id,updated_at=now() RETURNING id`, identity.User.ID, identity.HostID, projectID, item.ID, nullable(event.Provider), nullable(event.Model), status, adapters.Milliseconds(item.Time.Created), ended, adapters.Milliseconds(item.Time.Updated)).Scan(&sessionID); err != nil {
		return err
	}
	fingerprint := event.Fingerprint(identity.User.ID)
	_, err = tx.Exec(ctx, `INSERT INTO usage_events(user_id,session_id,host_id,project_id,observed_at,source,source_version,collection_method,external_event_id,fingerprint,harness,provider,model,input_tokens,output_tokens,cache_read_tokens,cache_write_tokens,reasoning_tokens,total_tokens,harness_cost_micros,data_quality) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21) ON CONFLICT(user_id,source,external_event_id) DO UPDATE SET observed_at=EXCLUDED.observed_at,fingerprint=EXCLUDED.fingerprint,provider=EXCLUDED.provider,model=EXCLUDED.model,input_tokens=EXCLUDED.input_tokens,output_tokens=EXCLUDED.output_tokens,cache_read_tokens=EXCLUDED.cache_read_tokens,cache_write_tokens=EXCLUDED.cache_write_tokens,reasoning_tokens=EXCLUDED.reasoning_tokens,total_tokens=EXCLUDED.total_tokens,harness_cost_micros=EXCLUDED.harness_cost_micros,ingested_at=now()`, identity.User.ID, sessionID, identity.HostID, projectID, event.ObservedAt, event.Source, event.SourceVersion, event.CollectionMethod, event.ExternalEventID, fingerprint[:], event.Harness, nullable(event.Provider), nullable(event.Model), event.InputTokens, event.OutputTokens, event.CacheReadTokens, event.CacheWriteTokens, event.ReasoningTokens, event.TotalTokens(), event.HarnessCostMicros, event.DataQuality)
	if err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *Server) heartbeat(c *gin.Context) {
	var input struct {
		Version string `json:"version" binding:"max=64"`
		Error   string `json:"error" binding:"max=256"`
	}
	if err := decodeStrict(c, &input, 16<<10); err != nil {
		respondError(c, http.StatusBadRequest, "validation_error", "Invalid heartbeat")
		return
	}
	_, err := s.store.Pool.Exec(c.Request.Context(), `UPDATE collectors SET version=$1,last_error=$2,last_heartbeat_at=now() WHERE id=$3`, input.Version, input.Error, currentIdentity(c).CollectorID)
	if err != nil {
		respondError(c, http.StatusInternalServerError, "heartbeat_failed", "Unable to record heartbeat")
		return
	}
	c.JSON(http.StatusOK, gin.H{"accepted": true, "server_time": time.Now().UTC()})
}
