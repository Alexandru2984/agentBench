package api

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

const (
	maintenanceInterval  = time.Hour
	retentionDaysPerRun  = 120
	notificationKeepDays = 180
	securityEventDays    = 400
	checkpointKeepDays   = 120
)

// maintenanceLoop applies every account's retention settings without anyone
// having to press a button. The first run is delayed so startup stays light.
func (s *Server) maintenanceLoop(ctx context.Context) {
	timer := time.NewTimer(2 * time.Minute)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
			s.runMaintenance(ctx)
			timer.Reset(maintenanceInterval)
		}
	}
}

func (s *Server) runMaintenance(ctx context.Context) {
	rows, err := s.store.Pool.Query(ctx, `SELECT s.user_id::text,u.timezone FROM settings s JOIN users u ON u.id=s.user_id`)
	if err != nil {
		s.logger.Error("retention schedule failed", "error", err)
		return
	}
	type account struct{ ID, Timezone string }
	accounts, err := pgx.CollectRows(rows, pgx.RowToStructByPos[account])
	if err != nil {
		s.logger.Error("retention schedule failed", "error", err)
		return
	}
	for _, user := range accounts {
		if ctx.Err() != nil {
			return
		}
		if err := s.notifySpike(ctx, user.ID, user.Timezone); err != nil {
			s.logger.Error("usage spike check failed", "error", err)
		}
		if _, err := s.applyRetention(ctx, user.ID); err != nil {
			s.logger.Error("scheduled retention failed", "error", err)
		}
	}
	for _, job := range []struct {
		query string
		days  int
	}{
		{`DELETE FROM notifications WHERE created_at<now()-make_interval(days => $1::int)`, notificationKeepDays},
		{`DELETE FROM security_events WHERE created_at<now()-make_interval(days => $1::int)`, securityEventDays},
		{`DELETE FROM otel_checkpoints WHERE updated_at<now()-make_interval(days => $1::int)`, checkpointKeepDays},
	} {
		if _, err := s.store.Pool.Exec(ctx, job.query, job.days); err != nil {
			s.logger.Error("maintenance cleanup failed", "error", err)
		}
	}
}

// expireDaySQL moves one local day of detailed events into daily aggregates.
// Deleting and aggregating in a single statement keeps the totals exact: only
// rows that were really removed are counted, and a later run for the same day
// (late events) adds to the aggregate instead of replacing it. Token metrics that
// duplicate request-level logs are dropped with the same precedence rule that
// the live analytics query applies.
func expireDaySQL(zone string) string {
	add := func(column string) string {
		return column + `=CASE WHEN daily_usage.` + column + ` IS NULL THEN EXCLUDED.` + column + ` WHEN EXCLUDED.` + column + ` IS NULL THEN daily_usage.` + column + ` ELSE daily_usage.` + column + `+EXCLUDED.` + column + ` END`
	}
	return `WITH expired AS (
	DELETE FROM usage_events WHERE user_id=$1 AND source<>'opencode-api' AND observed_at>=($2::date::timestamp AT TIME ZONE '` + zone + `') AND observed_at<(($2::date+1)::timestamp AT TIME ZONE '` + zone + `') RETURNING *
), counted AS (
	SELECT e.* FROM expired e WHERE NOT (e.source LIKE '%-otel-metrics' AND EXISTS(SELECT 1 FROM expired l WHERE l.session_id=e.session_id AND l.source=replace(e.source,'-metrics','-logs')))
), rolled AS (
	INSERT INTO daily_usage(user_id,day,host_id,project_id,harness,provider,model,source,input_tokens,output_tokens,cache_read_tokens,cache_write_tokens,reasoning_tokens,steps,harness_cost_micros,tool_calls,tool_failures,data_quality)
	SELECT user_id,$2::date,host_id,project_id,harness,coalesce(provider,''),coalesce(model,''),'event-rollup',sum(input_tokens),sum(output_tokens),sum(cache_read_tokens),sum(cache_write_tokens),sum(reasoning_tokens),sum(request_count),sum(harness_cost_micros),count(tool_category),count(error_category) FILTER (WHERE tool_category IS NOT NULL),'calculated'
	FROM counted GROUP BY user_id,host_id,project_id,harness,coalesce(provider,''),coalesce(model,'')
	ON CONFLICT(user_id,day,source,harness,provider,model,host_id,project_id) DO UPDATE SET ` +
		add("input_tokens") + `,` + add("output_tokens") + `,` + add("cache_read_tokens") + `,` + add("cache_write_tokens") + `,` + add("reasoning_tokens") + `,` + add("steps") + `,` + add("harness_cost_micros") + `,` + add("tool_calls") + `,` + add("tool_failures") + `,updated_at=now()
	RETURNING 1
) SELECT count(*) FROM expired`
}

func (s *Server) applyRetention(ctx context.Context, userID string) (map[string]any, error) {
	var resourceDays, eventDays, aggregateDays int
	var tz string
	if err := s.store.Pool.QueryRow(ctx, `SELECT s.retention_resource_days,s.retention_event_days,s.retention_aggregate_days,u.timezone FROM settings s JOIN users u ON u.id=s.user_id WHERE s.user_id=$1`, userID).Scan(&resourceDays, &eventDays, &aggregateDays, &tz); err != nil {
		return nil, err
	}
	zone := userTimezone(tz)
	result := map[string]any{"resource_deleted": 0, "events_deleted": 0, "aggregates_deleted": 0, "batch_limit": 5000}

	// Only whole local days expire, so a day is never split by the cutoff.
	rows, err := s.store.Pool.Query(ctx, `SELECT DISTINCT (observed_at AT TIME ZONE '`+zone+`')::date::text AS day FROM usage_events WHERE user_id=$1 AND source<>'opencode-api' AND observed_at<(((now() AT TIME ZONE '`+zone+`')::date-$2::int)::timestamp AT TIME ZONE '`+zone+`') ORDER BY day LIMIT $3`, userID, eventDays, retentionDaysPerRun)
	if err != nil {
		return result, err
	}
	var days []string
	for rows.Next() {
		var day string
		if err := rows.Scan(&day); err != nil {
			rows.Close()
			return result, err
		}
		days = append(days, day)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return result, err
	}
	expireDay := expireDaySQL(zone)
	eventsDeleted := 0
	for _, day := range days {
		var deleted int
		if err := s.store.Pool.QueryRow(ctx, expireDay, userID, day).Scan(&deleted); err != nil {
			return result, err
		}
		eventsDeleted += deleted
		result["events_deleted"] = eventsDeleted
	}

	for _, job := range []struct {
		name  string
		query string
		days  int
	}{
		{"resource_deleted", `DELETE FROM resource_samples WHERE id IN (SELECT id FROM resource_samples WHERE user_id=$1 AND observed_at<now()-make_interval(days => $2::int) LIMIT 5000)`, resourceDays},
		{"aggregates_deleted", `DELETE FROM daily_usage WHERE id IN (SELECT id FROM daily_usage WHERE user_id=$1 AND day<current_date-$2::int LIMIT 5000)`, aggregateDays},
	} {
		deleted := 0
		for batch := 0; batch < 20; batch++ {
			command, err := s.store.Pool.Exec(ctx, job.query, userID, job.days)
			if err != nil {
				return result, err
			}
			deleted += int(command.RowsAffected())
			if command.RowsAffected() < 5000 {
				break
			}
		}
		result[job.name] = deleted
	}
	return result, nil
}
