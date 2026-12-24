package api

import (
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

var timezonePattern = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_+/-]{0,63}$`)

type dateRange struct {
	From time.Time
	To   time.Time
}

func parseDateRange(c *gin.Context) (dateRange, bool) {
	now := time.Now().UTC()
	result := dateRange{From: now.AddDate(0, 0, -30), To: now}
	location := viewerLocation(c)
	var err error
	if value := c.Query("from"); value != "" {
		result.From, err = parseDate(value, false, location)
		if err != nil {
			respondError(c, http.StatusBadRequest, "invalid_date_range", "Invalid from date; use YYYY-MM-DD or RFC3339")
			return result, false
		}
	}
	if value := c.Query("to"); value != "" {
		result.To, err = parseDate(value, true, location)
		if err != nil {
			respondError(c, http.StatusBadRequest, "invalid_date_range", "Invalid to date; use YYYY-MM-DD or RFC3339")
			return result, false
		}
	}
	if result.From.After(result.To) || result.To.Sub(result.From) > 367*24*time.Hour {
		respondError(c, http.StatusBadRequest, "invalid_date_range", "Date range must be chronological and no longer than 366 days")
		return result, false
	}
	return result, true
}

// viewerLocation makes calendar dates mean days in the viewer's timezone, the
// same days that analytics buckets use.
func viewerLocation(c *gin.Context) *time.Location {
	location, err := time.LoadLocation(userTimezone(currentIdentity(c).User.Timezone))
	if err != nil {
		return time.UTC
	}
	return location
}

func parseDate(value string, end bool, location *time.Location) (time.Time, error) {
	if parsed, err := time.Parse(time.RFC3339, value); err == nil {
		return parsed.UTC(), nil
	}
	parsed, err := time.ParseInLocation("2006-01-02", value, location)
	if end {
		// PostgreSQL stores microseconds; a nanosecond would round into the next day.
		parsed = parsed.AddDate(0, 0, 1).Add(-time.Microsecond)
	}
	return parsed.UTC(), err
}

func sha256Sum(value string) string {
	hash := sha256.Sum256([]byte(value))
	return hex.EncodeToString(hash[:])
}

// userTimezone returns a zone name that is safe to embed in SQL. The strict
// pattern excludes quotes and whitespace; unknown names fall back to UTC.
func userTimezone(tz string) string {
	if !timezonePattern.MatchString(tz) {
		return "UTC"
	}
	if _, err := time.LoadLocation(tz); err != nil {
		return "UTC"
	}
	return tz
}

func combinedUsageSQL(tz string) string {
	zone := userTimezone(tz)
	return `WITH daily AS (
	SELECT (d.day::timestamp AT TIME ZONE '` + zone + `') AS observed_at,d.provider,d.model,d.harness,d.host_id,d.project_id,d.input_tokens,d.output_tokens,d.cache_read_tokens,d.cache_write_tokens,d.reasoning_tokens,d.sessions,d.prompts,d.steps,d.harness_cost_micros,d.source,d.data_quality
	FROM daily_usage d WHERE d.user_id=$1 AND d.day>=($2::timestamptz AT TIME ZONE '` + zone + `')::date AND d.day<=($3::timestamptz AT TIME ZONE '` + zone + `')::date
), detailed AS (
	SELECT e.observed_at,e.provider,e.model,e.harness,e.host_id,e.project_id,e.input_tokens,e.output_tokens,e.cache_read_tokens,e.cache_write_tokens,e.reasoning_tokens,NULL::bigint AS sessions,NULL::bigint AS prompts,e.request_count AS steps,e.harness_cost_micros,e.source,e.data_quality
	FROM usage_events e WHERE e.user_id=$1 AND e.observed_at BETWEEN $2 AND $3
	AND NOT (e.source='opencode-api' AND e.collection_method='session_snapshot' AND EXISTS(SELECT 1 FROM daily_usage d WHERE d.user_id=e.user_id AND d.source='opencode-stats' AND d.day=(e.observed_at AT TIME ZONE '` + zone + `')::date))
	AND NOT (e.source LIKE '%-otel-metrics' AND EXISTS(SELECT 1 FROM usage_events l WHERE l.user_id=e.user_id AND l.session_id=e.session_id AND l.source=replace(e.source,'-metrics','-logs') AND (l.observed_at AT TIME ZONE '` + zone + `')::date=(e.observed_at AT TIME ZONE '` + zone + `')::date))
), combined AS (SELECT * FROM daily UNION ALL SELECT * FROM detailed) `
}

func escapeLike(value string) string {
	replacer := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return replacer.Replace(value)
}

func (s *Server) overview(c *gin.Context) {
	rangeValue, ok := parseDateRange(c)
	if !ok {
		return
	}
	identity := currentIdentity(c)
	cte := combinedUsageSQL(identity.User.Timezone)
	filters, args := analyticsFilters(c, identity.User.ID, rangeValue)
	var totals struct {
		Input, Output, CacheRead, CacheWrite, Reasoning, Steps, HarnessCost *int64
		Sessions, Active, Projects                                          int64
	}
	query := cte + `SELECT sum(input_tokens),sum(output_tokens),sum(cache_read_tokens),sum(cache_write_tokens),sum(reasoning_tokens),sum(steps),sum(harness_cost_micros) FROM combined WHERE 1=1` + filters
	if err := s.store.Pool.QueryRow(c.Request.Context(), query, args...).Scan(&totals.Input, &totals.Output, &totals.CacheRead, &totals.CacheWrite, &totals.Reasoning, &totals.Steps, &totals.HarnessCost); err != nil {
		respondError(c, http.StatusInternalServerError, "analytics_failed", "Unable to calculate overview")
		return
	}
	var err error
	totals.Sessions, err = s.countSessions(c, identity.User.ID, rangeValue)
	if err != nil {
		respondError(c, http.StatusInternalServerError, "analytics_failed", "Unable to count sessions")
		return
	}
	_ = s.store.Pool.QueryRow(c.Request.Context(), `SELECT count(*) FROM agent_sessions WHERE user_id=$1 AND last_event_at>now()-interval '15 minutes' AND status NOT IN ('completed','interrupted')`, identity.User.ID).Scan(&totals.Active)
	_ = s.store.Pool.QueryRow(c.Request.Context(), `SELECT count(*) FROM projects WHERE user_id=$1`, identity.User.ID).Scan(&totals.Projects)
	var collectorsOnline int
	_ = s.store.Pool.QueryRow(c.Request.Context(), `SELECT count(*) FROM collectors WHERE user_id=$1 AND enabled AND revoked_at IS NULL AND last_heartbeat_at>now()-interval '3 minutes'`, identity.User.ID).Scan(&collectorsOnline)
	currencyCosts := []gin.H{}
	currencyRows, currencyErr := s.store.Pool.Query(c.Request.Context(), `SELECT currency,sum(CASE billing_cycle WHEN 'monthly' THEN price_minor ELSE price_minor/12 END) FROM subscriptions WHERE user_id=$1 AND active GROUP BY currency ORDER BY currency`, identity.User.ID)
	if currencyErr == nil {
		for currencyRows.Next() {
			var currency string
			var monthly int64
			if currencyRows.Scan(&currency, &monthly) == nil {
				currencyCosts = append(currencyCosts, gin.H{"currency": currency, "monthly_minor": monthly, "annualized_minor": monthly * 12})
			}
		}
		currencyRows.Close()
	}
	var monthlyMinor *int64
	var currency string
	if len(currencyCosts) == 1 {
		currency, _ = currencyCosts[0]["currency"].(string)
		monthly, _ := currencyCosts[0]["monthly_minor"].(int64)
		monthlyMinor = &monthly
	}
	c.JSON(http.StatusOK, gin.H{"range": rangeValue, "tokens": gin.H{"input": totals.Input, "output": totals.Output, "cache_read": totals.CacheRead, "cache_write": totals.CacheWrite, "reasoning": totals.Reasoning, "total_processed": totalProcessed(totals.Input, totals.Output, totals.CacheRead, totals.CacheWrite)}, "steps": totals.Steps, "sessions": totals.Sessions, "active_sessions": totals.Active, "projects": totals.Projects, "collectors_online": collectorsOnline, "harness_cost_micros": totals.HarnessCost, "monthly_subscription_minor": monthlyMinor, "monthly_subscription_currencies": currencyCosts, "currency": currency, "coverage": gin.H{"classification": "observed_usage", "message": "Totals describe observed telemetry only. Unknown categories are not converted to zero."}})
}

func analyticsFilters(c *gin.Context, userID string, rangeValue dateRange) (string, []any) {
	args := []any{userID, rangeValue.From, rangeValue.To}
	clauses := ""
	for _, item := range []struct {
		query  string
		column string
	}{{"provider", "combined.provider"}, {"model", "combined.model"}, {"harness", "combined.harness"}, {"project", "combined.project_id::text"}, {"host", "combined.host_id::text"}} {
		if value := strings.TrimSpace(c.Query(item.query)); value != "" {
			args = append(args, value)
			clauses += fmt.Sprintf(" AND %s=$%d", item.column, len(args))
		}
	}
	return clauses, args
}

// countSessions applies the same filters as the token totals shown next to it.
func (s *Server) countSessions(c *gin.Context, userID string, rangeValue dateRange) (int64, error) {
	filters, args := analyticsFilters(c, userID, rangeValue)
	var count int64
	err := s.store.Pool.QueryRow(c.Request.Context(), `SELECT count(*) FROM agent_sessions combined WHERE user_id=$1 AND coalesce(last_event_at,started_at,created_at)>=$2 AND coalesce(started_at,last_event_at,created_at)<=$3`+filters, args...).Scan(&count)
	return count, err
}

func (s *Server) tokenAnalytics(c *gin.Context) {
	rangeValue, ok := parseDateRange(c)
	if !ok {
		return
	}
	identity := currentIdentity(c)
	tz := userTimezone(identity.User.Timezone)
	filters, args := analyticsFilters(c, identity.User.ID, rangeValue)
	bucket := c.DefaultQuery("bucket", "day")
	if bucket != "hour" && bucket != "day" && bucket != "week" && bucket != "month" {
		respondError(c, http.StatusBadRequest, "invalid_bucket", "Bucket must be hour, day, week or month")
		return
	}
	query := combinedUsageSQL(tz) + `SELECT date_trunc('` + bucket + `',observed_at AT TIME ZONE '` + tz + `') AS bucket,sum(input_tokens),sum(output_tokens),sum(cache_read_tokens),sum(cache_write_tokens),sum(reasoning_tokens),sum(steps),sum(harness_cost_micros),count(*) AS observations FROM combined WHERE 1=1` + filters + ` GROUP BY bucket ORDER BY bucket LIMIT 1000`
	rows, err := s.store.Pool.Query(c.Request.Context(), query, args...)
	if err != nil {
		respondError(c, http.StatusInternalServerError, "analytics_failed", "Unable to calculate token analytics")
		return
	}
	defer rows.Close()
	series := []gin.H{}
	for rows.Next() {
		var bucketTime time.Time
		var input, output, read, write, reasoning, steps, cost *int64
		var observations int
		if err := rows.Scan(&bucketTime, &input, &output, &read, &write, &reasoning, &steps, &cost, &observations); err != nil {
			respondError(c, http.StatusInternalServerError, "analytics_failed", "Unable to read token analytics")
			return
		}
		series = append(series, tokenPoint(bucketTime, input, output, read, write, reasoning, steps, cost, observations))
	}
	if s.rowsFailed(c, rows) {
		return
	}
	c.JSON(http.StatusOK, gin.H{"series": series, "bucket": bucket, "range": rangeValue, "timezone": tz, "definitions": gin.H{"total_processed": "input + output + cache read + cache write; reasoning is not added again because sources commonly include it in output", "cache_hit_ratio": "cache read / (input + cache read + cache write), when denominator is observed", "source_precedence": "OpenCode daily official stats replace same-day cumulative session snapshots to prevent double counting"}})
}

func tokenPoint(bucket time.Time, input, output, read, write, reasoning, steps, cost *int64, observations int) gin.H {
	var ratio *float64
	if read != nil {
		var denominator int64
		for _, value := range []*int64{input, read, write} {
			if value != nil {
				denominator += *value
			}
		}
		if denominator > 0 {
			value := float64(*read) / float64(denominator)
			ratio = &value
		}
	}
	return gin.H{"bucket": bucket, "input": input, "output": output, "cache_read": read, "cache_write": write, "reasoning": reasoning, "total_processed": totalProcessed(input, output, read, write), "steps": steps, "harness_cost_micros": cost, "cache_hit_ratio": ratio, "observations": observations}
}

func totalProcessed(values ...*int64) *int64 {
	var total int64
	known := false
	for _, value := range values {
		if value != nil {
			total += *value
			known = true
		}
	}
	if !known {
		return nil
	}
	return &total
}

func (s *Server) dimensionAnalytics(c *gin.Context) {
	rangeValue, ok := parseDateRange(c)
	if !ok {
		return
	}
	dimension := c.DefaultQuery("dimension", "model")
	if dimension != "model" && dimension != "provider" && dimension != "harness" && dimension != "project" && dimension != "host" {
		respondError(c, http.StatusBadRequest, "invalid_dimension", "Unsupported analytics dimension")
		return
	}
	identity := currentIdentity(c)
	filters, args := analyticsFilters(c, identity.User.ID, rangeValue)
	column := "coalesce(combined." + dimension + ",'Unavailable')"
	joinClause := ""
	switch dimension {
	case "project":
		column = "coalesce(p.alias,combined.project_id::text,'Unavailable')"
		joinClause = " LEFT JOIN projects p ON p.id=combined.project_id AND p.user_id=$1"
	case "host":
		column = "coalesce(h.name,combined.host_id::text,'Unavailable')"
		joinClause = " LEFT JOIN hosts h ON h.id=combined.host_id AND h.user_id=$1"
	}
	query := combinedUsageSQL(identity.User.Timezone) + `SELECT ` + column + ` AS label,sum(combined.input_tokens),sum(combined.output_tokens),sum(combined.cache_read_tokens),sum(combined.cache_write_tokens),sum(combined.reasoning_tokens),sum(combined.steps),sum(combined.harness_cost_micros),count(DISTINCT combined.source) FROM combined` + joinClause + ` WHERE 1=1` + filters + ` GROUP BY label ORDER BY sum(coalesce(combined.input_tokens,0)+coalesce(combined.output_tokens,0)+coalesce(combined.cache_read_tokens,0)+coalesce(combined.cache_write_tokens,0)) DESC NULLS LAST LIMIT 100`
	rows, err := s.store.Pool.Query(c.Request.Context(), query, args...)
	if err != nil {
		respondError(c, http.StatusInternalServerError, "analytics_failed", "Unable to calculate comparison")
		return
	}
	defer rows.Close()
	items := []gin.H{}
	for rows.Next() {
		var label string
		var input, output, read, write, reasoning, steps, cost *int64
		var sources int
		if err := rows.Scan(&label, &input, &output, &read, &write, &reasoning, &steps, &cost, &sources); err == nil {
			items = append(items, gin.H{"label": label, "tokens": gin.H{"input": input, "output": output, "cache_read": read, "cache_write": write, "reasoning": reasoning, "total_processed": totalProcessed(input, output, read, write)}, "steps": steps, "harness_cost_micros": cost, "sources": sources})
		}
	}
	if s.rowsFailed(c, rows) {
		return
	}
	c.JSON(http.StatusOK, gin.H{"dimension": dimension, "items": items, "caveat": "Token volume and tool counts are not measures of code quality or productivity."})
}

func (s *Server) listSessions(c *gin.Context) {
	identity := currentIdentity(c)
	page := positiveInt(c.DefaultQuery("page", "1"), 1, 10000)
	pageSize := positiveInt(c.DefaultQuery("page_size", "30"), 1, 100)
	where := `s.user_id=$1`
	args := []any{identity.User.ID}
	for _, item := range []struct{ query, column string }{{"provider", "s.provider"}, {"model", "s.model"}, {"harness", "s.harness"}, {"project", "s.project_id::text"}, {"host", "s.host_id::text"}, {"status", "s.status"}} {
		if value := c.Query(item.query); value != "" {
			args = append(args, value)
			where += fmt.Sprintf(" AND %s=$%d", item.column, len(args))
		}
	}
	if fromVal := strings.TrimSpace(c.Query("from")); fromVal != "" {
		parsedFrom, err := parseDate(fromVal, false, viewerLocation(c))
		if err != nil {
			respondError(c, http.StatusBadRequest, "invalid_date_range", "Invalid from date; use YYYY-MM-DD or RFC3339")
			return
		}
		args = append(args, parsedFrom)
		where += fmt.Sprintf(" AND COALESCE(s.last_event_at,s.started_at,s.created_at)>=$%d", len(args))
	}
	if toVal := strings.TrimSpace(c.Query("to")); toVal != "" {
		parsedTo, err := parseDate(toVal, true, viewerLocation(c))
		if err != nil {
			respondError(c, http.StatusBadRequest, "invalid_date_range", "Invalid to date; use YYYY-MM-DD or RFC3339")
			return
		}
		args = append(args, parsedTo)
		where += fmt.Sprintf(" AND COALESCE(s.started_at,s.last_event_at,s.created_at)<=$%d", len(args))
	}
	if c.Query("starred") == "true" {
		where += " AND COALESCE(a.starred,false)=true"
	}
	if tag := strings.ToLower(strings.TrimSpace(c.Query("tag"))); tag != "" && len(tag) <= 32 {
		args = append(args, tag)
		where += fmt.Sprintf(" AND $%d = ANY(COALESCE(a.tags,'{}'))", len(args))
	}
	if query := strings.TrimSpace(c.Query("q")); query != "" {
		args = append(args, "%"+escapeLike(query)+"%")
		where += fmt.Sprintf(` AND (s.external_id ILIKE $%d ESCAPE '\' OR s.model ILIKE $%d ESCAPE '\' OR s.provider ILIKE $%d ESCAPE '\' OR COALESCE(a.note,'') ILIKE $%d ESCAPE '\')`, len(args), len(args), len(args), len(args))
	}
	var total int64
	if err := s.store.Pool.QueryRow(c.Request.Context(), `SELECT count(*) FROM agent_sessions s LEFT JOIN session_annotations a ON a.session_id=s.id WHERE `+where, args...).Scan(&total); err != nil {
		respondError(c, http.StatusInternalServerError, "database_error", "Unable to count sessions")
		return
	}
	sortColumn := "s.last_event_at"
	switch c.Query("sort") {
	case "started_at":
		sortColumn = "s.started_at"
	case "tokens":
		sortColumn = "total_tokens"
	case "model":
		sortColumn = "s.model"
	}
	direction := "DESC"
	if strings.EqualFold(c.Query("order"), "asc") {
		direction = "ASC"
	}
	args = append(args, pageSize, (page-1)*pageSize)
	query := `SELECT s.id,s.external_id,s.harness,s.provider,s.model,s.status,s.started_at,s.ended_at,s.last_event_at,s.source,s.data_quality,p.alias,u.input_tokens,u.output_tokens,u.cache_read_tokens,u.cache_write_tokens,u.reasoning_tokens,u.total_tokens,u.requests,u.errors,u.harness_cost_micros,COALESCE(a.starred,false),COALESCE(a.tags,'{}'),COALESCE(a.note,'') FROM agent_sessions s LEFT JOIN projects p ON p.id=s.project_id LEFT JOIN session_annotations a ON a.session_id=s.id LEFT JOIN LATERAL (SELECT sum(input_tokens) input_tokens,sum(output_tokens) output_tokens,sum(cache_read_tokens) cache_read_tokens,sum(cache_write_tokens) cache_write_tokens,sum(reasoning_tokens) reasoning_tokens,sum(total_tokens) total_tokens,sum(request_count) requests,count(error_category) errors,sum(harness_cost_micros) harness_cost_micros FROM usage_events e WHERE e.session_id=s.id) u ON true WHERE ` + where + ` ORDER BY ` + sortColumn + ` ` + direction + ` NULLS LAST LIMIT $` + strconv.Itoa(len(args)-1) + ` OFFSET $` + strconv.Itoa(len(args))
	rows, err := s.store.Pool.Query(c.Request.Context(), query, args...)
	if err != nil {
		respondError(c, http.StatusInternalServerError, "database_error", "Unable to load sessions")
		return
	}
	defer rows.Close()
	items := []gin.H{}
	for rows.Next() {
		item, err := scanSession(rows)
		if err == nil {
			items = append(items, item)
		}
	}
	if s.rowsFailed(c, rows) {
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "page": page, "page_size": pageSize, "total": total, "state_note": "Active means recently observed, not a provider-confirmed running state. Inactivity alone never marks a session completed."})
}

type rowScanner interface{ Scan(...any) error }

func scanSession(row rowScanner) (gin.H, error) {
	var id, external, harness, status, source, quality, note string
	var provider, model, project *string
	var started, ended, last *time.Time
	var input, output, read, write, reasoning, totalTokens, requests, errorsCount, cost *int64
	var starred bool
	var tags []string
	err := row.Scan(&id, &external, &harness, &provider, &model, &status, &started, &ended, &last, &source, &quality, &project, &input, &output, &read, &write, &reasoning, &totalTokens, &requests, &errorsCount, &cost, &starred, &tags, &note)
	if tags == nil {
		tags = []string{}
	}
	return gin.H{"id": id, "external_id": external, "harness": harness, "provider": provider, "model": model, "status": status, "started_at": started, "ended_at": ended, "last_event_at": last, "source": source, "data_quality": quality, "project": project, "tokens": gin.H{"input": input, "output": output, "cache_read": read, "cache_write": write, "reasoning": reasoning, "total_processed": totalTokens}, "requests": requests, "errors": errorsCount, "harness_cost_micros": cost, "duration_seconds": durationSeconds(started, ended, last), "starred": starred, "tags": tags, "note": note}, err
}

func durationSeconds(started, ended, last *time.Time) *int64 {
	if started == nil {
		return nil
	}
	end := last
	if ended != nil {
		end = ended
	}
	if end == nil || end.Before(*started) {
		return nil
	}
	seconds := int64(end.Sub(*started).Seconds())
	return &seconds
}

func (s *Server) sessionDetail(c *gin.Context) {
	if !isValidUUID(c.Param("id")) {
		respondError(c, http.StatusNotFound, "not_found", "Session not found")
		return
	}
	identity := currentIdentity(c)
	row := s.store.Pool.QueryRow(c.Request.Context(), `SELECT s.id,s.external_id,s.harness,s.provider,s.model,s.status,s.started_at,s.ended_at,s.last_event_at,s.source,s.data_quality,p.alias,u.input_tokens,u.output_tokens,u.cache_read_tokens,u.cache_write_tokens,u.reasoning_tokens,u.total_tokens,u.requests,u.errors,u.harness_cost_micros,COALESCE(a.starred,false),COALESCE(a.tags,'{}'),COALESCE(a.note,'') FROM agent_sessions s LEFT JOIN projects p ON p.id=s.project_id LEFT JOIN session_annotations a ON a.session_id=s.id LEFT JOIN LATERAL (SELECT sum(input_tokens) input_tokens,sum(output_tokens) output_tokens,sum(cache_read_tokens) cache_read_tokens,sum(cache_write_tokens) cache_write_tokens,sum(reasoning_tokens) reasoning_tokens,sum(total_tokens) total_tokens,sum(request_count) requests,count(error_category) errors,sum(harness_cost_micros) harness_cost_micros FROM usage_events e WHERE e.session_id=s.id) u ON true WHERE s.id=$1 AND s.user_id=$2`, c.Param("id"), identity.User.ID)
	item, err := scanSession(row)
	if err != nil {
		respondError(c, http.StatusNotFound, "not_found", "Session not found")
		return
	}
	var p50, p90, p95, p99 *float64
	_ = s.store.Pool.QueryRow(c.Request.Context(), `SELECT percentile_cont(.5) within group(order by duration_ms),percentile_cont(.9) within group(order by duration_ms),percentile_cont(.95) within group(order by duration_ms),CASE WHEN count(*)>=100 THEN percentile_cont(.99) within group(order by duration_ms) END FROM usage_events WHERE session_id=$1 AND duration_ms IS NOT NULL`, c.Param("id")).Scan(&p50, &p90, &p95, &p99)
	item["latency_ms"] = gin.H{"p50": p50, "p90": p90, "p95": p95, "p99": p99, "p99_minimum_samples": 100, "meaning": "Client-observed end-to-end request duration; not pure model inference time"}
	c.JSON(http.StatusOK, item)
}

func (s *Server) sessionTimeline(c *gin.Context) {
	if !isValidUUID(c.Param("id")) {
		respondError(c, http.StatusNotFound, "not_found", "Session not found")
		return
	}
	rows, err := s.store.Pool.Query(c.Request.Context(), `SELECT e.id,e.observed_at,e.collection_method,e.provider,e.model,e.input_tokens,e.output_tokens,e.cache_read_tokens,e.cache_write_tokens,e.reasoning_tokens,e.request_count,e.duration_ms,e.time_to_first_token_ms,e.tool_category,e.tool_duration_ms,e.error_category,e.retry_count,e.data_quality FROM usage_events e JOIN agent_sessions s ON s.id=e.session_id WHERE e.session_id=$1 AND s.user_id=$2 ORDER BY e.observed_at,e.id LIMIT 500`, c.Param("id"), currentIdentity(c).User.ID)
	if err != nil {
		respondError(c, http.StatusInternalServerError, "database_error", "Unable to load timeline")
		return
	}
	defer rows.Close()
	items := []gin.H{}
	for rows.Next() {
		var id int64
		var observed time.Time
		var method, quality string
		var provider, model, tool, errorCategory *string
		var input, output, read, write, reasoning, requests, duration, ttft, toolDuration, retries *int64
		if err := rows.Scan(&id, &observed, &method, &provider, &model, &input, &output, &read, &write, &reasoning, &requests, &duration, &ttft, &tool, &toolDuration, &errorCategory, &retries, &quality); err == nil {
			items = append(items, gin.H{"id": id, "observed_at": observed, "collection_method": method, "provider": provider, "model": model, "input_tokens": input, "output_tokens": output, "cache_read_tokens": read, "cache_write_tokens": write, "reasoning_tokens": reasoning, "requests": requests, "duration_ms": duration, "time_to_first_token_ms": ttft, "tool_duration_ms": toolDuration, "tool_category": tool, "error_category": errorCategory, "retry_count": retries, "data_quality": quality})
		}
	}
	if s.rowsFailed(c, rows) {
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "timing_note": "Parallel intervals are not summed as wall-clock time. Unknown timing remains unavailable."})
}

func (s *Server) exportUsageCSV(c *gin.Context) {
	rangeValue, ok := parseDateRange(c)
	if !ok {
		return
	}
	identity := currentIdentity(c)
	filters, args := analyticsFilters(c, identity.User.ID, rangeValue)
	rows, err := s.store.Pool.Query(c.Request.Context(), combinedUsageSQL(identity.User.Timezone)+`SELECT observed_at,source,coalesce(harness,''),coalesce(provider,''),coalesce(model,''),input_tokens,output_tokens,cache_read_tokens,cache_write_tokens,reasoning_tokens,steps,harness_cost_micros,data_quality FROM combined WHERE 1=1`+filters+` ORDER BY observed_at LIMIT 100000`, args...)
	if err != nil {
		respondError(c, http.StatusInternalServerError, "export_failed", "Unable to export usage")
		return
	}
	defer rows.Close()
	location, err := time.LoadLocation(userTimezone(identity.User.Timezone))
	if err != nil {
		location = time.UTC
	}
	c.Header("Content-Type", "text/csv; charset=utf-8")
	c.Header("Content-Disposition", `attachment; filename="agentbench-usage.csv"`)
	writer := csv.NewWriter(c.Writer)
	_ = writer.Write([]string{"observed_at", "source", "harness", "provider", "model", "input_tokens", "output_tokens", "cache_read_tokens", "cache_write_tokens", "reasoning_tokens", "steps", "harness_cost_micro_usd", "data_quality"})
	for rows.Next() {
		values := make([]string, 13)
		var observed time.Time
		var input, output, read, write, reasoning, steps, cost *int64
		if err := rows.Scan(&observed, &values[1], &values[2], &values[3], &values[4], &input, &output, &read, &write, &reasoning, &steps, &cost, &values[12]); err != nil {
			continue
		}
		values[0] = observed.In(location).Format(time.RFC3339)
		for index, number := range []*int64{input, output, read, write, reasoning, steps, cost} {
			if number != nil {
				values[index+5] = strconv.FormatInt(*number, 10)
			}
		}
		for index, value := range values {
			values[index] = sanitizeCSVCell(value)
		}
		_ = writer.Write(values)
	}
	writer.Flush()
}

func positiveInt(value string, minimum, maximum int) int {
	parsed, err := strconv.Atoi(value)
	if err != nil || parsed < minimum {
		return minimum
	}
	if parsed > maximum {
		return maximum
	}
	return parsed
}
