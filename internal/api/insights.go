package api

import (
	"fmt"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

type periodMetrics struct {
	TotalTokens   *int64   `json:"total_tokens"`
	CacheHitRatio *float64 `json:"cache_hit_ratio"`
	Steps         *int64   `json:"steps"`
	Sessions      int64    `json:"sessions"`
	CostMicros    *int64   `json:"harness_cost_micros"`
	Errors        int64    `json:"errors"`
}

func (s *Server) queryPeriodMetrics(c *gin.Context, userID, tz string, r dateRange) (periodMetrics, error) {
	var m periodMetrics
	cte := combinedUsageSQL(tz)
	filters, args := analyticsFilters(c, userID, r)
	var input, output, read, write, steps, cost *int64
	if err := s.store.Pool.QueryRow(c.Request.Context(), cte+`SELECT sum(combined.input_tokens),sum(combined.output_tokens),sum(combined.cache_read_tokens),sum(combined.cache_write_tokens),sum(combined.steps),sum(combined.harness_cost_micros) FROM combined WHERE 1=1`+filters, args...).Scan(&input, &output, &read, &write, &steps, &cost); err != nil {
		return m, err
	}
	m.TotalTokens = totalProcessed(input, output, read, write)
	m.Steps = steps
	m.CostMicros = cost
	if read != nil {
		var denom int64
		for _, v := range []*int64{input, read, write} {
			if v != nil {
				denom += *v
			}
		}
		if denom > 0 {
			ratio := float64(*read) / float64(denom)
			m.CacheHitRatio = &ratio
		}
	}
	_ = s.store.Pool.QueryRow(c.Request.Context(), `SELECT count(DISTINCT source||':'||external_id) FROM agent_sessions WHERE user_id=$1 AND (started_at BETWEEN $2 AND $3 OR last_event_at BETWEEN $2 AND $3)`, userID, r.From, r.To).Scan(&m.Sessions)
	_ = s.store.Pool.QueryRow(c.Request.Context(), `SELECT count(*) FROM usage_events WHERE user_id=$1 AND observed_at BETWEEN $2 AND $3 AND error_category IS NOT NULL`, userID, r.From, r.To).Scan(&m.Errors)
	return m, nil
}

func deltaPercentInt(current, previous *int64) *float64 {
	if current == nil || previous == nil || *previous <= 0 {
		return nil
	}
	v := (float64(*current) - float64(*previous)) / float64(*previous) * 100
	return &v
}

func deltaPercentCount(current, previous int64) *float64 {
	if previous <= 0 {
		return nil
	}
	v := (float64(current) - float64(previous)) / float64(previous) * 100
	return &v
}

func deltaPercentRatio(current, previous *float64) *float64 {
	if current == nil || previous == nil {
		return nil
	}
	// Percentage-point delta for ratios (e.g. +4.2pp).
	v := (*current - *previous) * 100
	return &v
}

func (s *Server) analyticsInsights(c *gin.Context) {
	rangeValue, ok := parseDateRange(c)
	if !ok {
		return
	}
	identity := currentIdentity(c)
	tz := userTimezone(identity.User.Timezone)
	cte := combinedUsageSQL(tz)

	// 1. Period-over-period comparison
	current, err := s.queryPeriodMetrics(c, identity.User.ID, tz, rangeValue)
	if err != nil {
		respondError(c, http.StatusInternalServerError, "analytics_failed", "Unable to compute insights")
		return
	}
	span := rangeValue.To.Sub(rangeValue.From)
	if span < 24*time.Hour {
		span = 24 * time.Hour
	}
	prevRange := dateRange{From: rangeValue.From.Add(-span - time.Nanosecond), To: rangeValue.From.Add(-time.Nanosecond)}
	previous, _ := s.queryPeriodMetrics(c, identity.User.ID, tz, prevRange)

	// 2. Daily activity heatmap (at least 90 days ending at rangeValue.To for calendar view)
	heatmapFrom := rangeValue.From
	ninetyDays := rangeValue.To.AddDate(0, 0, -90)
	if ninetyDays.Before(heatmapFrom) {
		heatmapFrom = ninetyDays
	}
	heatFilters, heatArgs := analyticsFilters(c, identity.User.ID, dateRange{From: heatmapFrom, To: rangeValue.To})
	heatRows, err := s.store.Pool.Query(c.Request.Context(), cte+`SELECT to_char((combined.observed_at AT TIME ZONE '`+tz+`')::date,'YYYY-MM-DD') AS day,sum(coalesce(combined.input_tokens,0)+coalesce(combined.output_tokens,0)+coalesce(combined.cache_read_tokens,0)+coalesce(combined.cache_write_tokens,0)),sum(combined.harness_cost_micros),count(*) FROM combined WHERE 1=1`+heatFilters+` GROUP BY day ORDER BY day LIMIT 370`, heatArgs...)
	dailyHeatmap := []gin.H{}
	if err == nil {
		for heatRows.Next() {
			var day string
			var tokens int64
			var cost *int64
			var obs int
			if heatRows.Scan(&day, &tokens, &cost, &obs) == nil {
				dailyHeatmap = append(dailyHeatmap, gin.H{"day": day, "tokens": tokens, "harness_cost_micros": cost, "observations": obs})
			}
		}
		heatRows.Close()
	}

	// 3. 7x24 Hourly punchcard from event-level observations
	punchRows, err := s.store.Pool.Query(c.Request.Context(), `SELECT EXTRACT(DOW FROM observed_at AT TIME ZONE '`+tz+`')::int AS dow, EXTRACT(HOUR FROM observed_at AT TIME ZONE '`+tz+`')::int AS hour, COALESCE(sum(total_tokens),0), count(*) FROM usage_events WHERE user_id=$1 AND observed_at BETWEEN $2 AND $3 GROUP BY dow, hour ORDER BY dow, hour`, identity.User.ID, rangeValue.From, rangeValue.To)
	punchcard := []gin.H{}
	var peakDow, peakHour int
	var peakEvents int64
	if err == nil {
		for punchRows.Next() {
			var dow, hour int
			var tokens, count int64
			if punchRows.Scan(&dow, &hour, &tokens, &count) == nil {
				punchcard = append(punchcard, gin.H{"dow": dow, "hour": hour, "tokens": tokens, "events": count})
				if count > peakEvents {
					peakEvents = count
					peakDow = dow
					peakHour = hour
				}
			}
		}
		punchRows.Close()
	}

	// 4. Tool & Error breakdowns
	tools := []gin.H{}
	toolRows, err := s.store.Pool.Query(c.Request.Context(), `SELECT tool_category, count(*), count(error_category), avg(tool_duration_ms) FROM usage_events WHERE user_id=$1 AND observed_at BETWEEN $2 AND $3 AND tool_category IS NOT NULL GROUP BY tool_category ORDER BY count(*) DESC LIMIT 12`, identity.User.ID, rangeValue.From, rangeValue.To)
	if err == nil {
		for toolRows.Next() {
			var cat string
			var calls, errs int64
			var avgMS *float64
			if toolRows.Scan(&cat, &calls, &errs, &avgMS) == nil {
				tools = append(tools, gin.H{"category": cat, "calls": calls, "errors": errs, "avg_duration_ms": avgMS})
			}
		}
		toolRows.Close()
	}

	errBreakdown := []gin.H{}
	errRows, err := s.store.Pool.Query(c.Request.Context(), `SELECT error_category, count(*) FROM usage_events WHERE user_id=$1 AND observed_at BETWEEN $2 AND $3 AND error_category IS NOT NULL GROUP BY error_category ORDER BY count(*) DESC LIMIT 12`, identity.User.ID, rangeValue.From, rangeValue.To)
	if err == nil {
		for errRows.Next() {
			var cat string
			var count int64
			if errRows.Scan(&cat, &count) == nil {
				errBreakdown = append(errBreakdown, gin.H{"category": cat, "count": count})
			}
		}
		errRows.Close()
	}

	// 5. Factual highlights (strictly derived from observed data, never invented)
	highlights := []gin.H{}
	if current.CacheHitRatio != nil {
		tone := "info"
		if *current.CacheHitRatio >= 0.6 {
			tone = "good"
		} else if *current.CacheHitRatio < 0.25 {
			tone = "warn"
		}
		highlights = append(highlights, gin.H{
			"id":    "cache_efficiency",
			"tone":  tone,
			"title": fmt.Sprintf("Observed cache-hit ratio: %.1f%%", *current.CacheHitRatio*100),
			"body":  "Ratio of cache-read tokens to total prompt-side tokens (input + cache read + cache write) in the selected range.",
		})
	}
	if peakEvents > 0 {
		dayNames := []string{"Sun", "Mon", "Tue", "Wed", "Thu", "Fri", "Sat"}
		highlights = append(highlights, gin.H{
			"id":    "peak_window",
			"tone":  "info",
			"title": fmt.Sprintf("Busiest observed window: %s %02d:00 (%s)", dayNames[peakDow%7], peakHour, tz),
			"body":  fmt.Sprintf("%d event observations recorded in this day/hour slot during the selected period.", peakEvents),
		})
	}
	if current.Errors > 0 {
		highlights = append(highlights, gin.H{
			"id":    "observed_errors",
			"tone":  "warn",
			"title": fmt.Sprintf("%d error events observed", current.Errors),
			"body":  "Inspect the error category breakdown and Session Explorer to identify failing tools or provider retries.",
		})
	}

	c.JSON(http.StatusOK, gin.H{
		"range":    rangeValue,
		"timezone": tz,
		"period_comparison": gin.H{
			"current":  current,
			"previous": previous,
			"deltas": gin.H{
				"total_tokens_pct":    deltaPercentInt(current.TotalTokens, previous.TotalTokens),
				"cache_hit_pp":        deltaPercentRatio(current.CacheHitRatio, previous.CacheHitRatio),
				"sessions_pct":        deltaPercentCount(current.Sessions, previous.Sessions),
				"steps_pct":           deltaPercentInt(current.Steps, previous.Steps),
				"harness_cost_pct":    deltaPercentInt(current.CostMicros, previous.CostMicros),
				"errors_pct":          deltaPercentCount(current.Errors, previous.Errors),
			},
		},
		"daily_heatmap":   dailyHeatmap,
		"hourly_punchcard": punchcard,
		"tools":           tools,
		"errors":          errBreakdown,
		"highlights":      highlights,
		"methodology":     "Insights summarize observed metadata only. Period deltas compare equal-length chronological windows and remain null when the baseline is zero or unavailable.",
	})
}

func (s *Server) exportReportJSON(c *gin.Context) {
	rangeValue, ok := parseDateRange(c)
	if !ok {
		return
	}
	identity := currentIdentity(c)
	tz := userTimezone(identity.User.Timezone)
	cte := combinedUsageSQL(tz)
	filters, args := analyticsFilters(c, identity.User.ID, rangeValue)

	summary, err := s.queryPeriodMetrics(c, identity.User.ID, tz, rangeValue)
	if err != nil {
		respondError(c, http.StatusInternalServerError, "export_failed", "Unable to build report")
		return
	}

	modelRows, err := s.store.Pool.Query(c.Request.Context(), cte+`SELECT coalesce(combined.model,'Unavailable'),sum(combined.input_tokens),sum(combined.output_tokens),sum(combined.cache_read_tokens),sum(combined.cache_write_tokens),sum(combined.harness_cost_micros) FROM combined WHERE 1=1`+filters+` GROUP BY 1 ORDER BY sum(coalesce(combined.input_tokens,0)+coalesce(combined.output_tokens,0)+coalesce(combined.cache_read_tokens,0)+coalesce(combined.cache_write_tokens,0)) DESC NULLS LAST LIMIT 100`, args...)
	models := []gin.H{}
	if err == nil {
		for modelRows.Next() {
			var label string
			var in, out, cr, cw, cost *int64
			if modelRows.Scan(&label, &in, &out, &cr, &cw, &cost) == nil {
				models = append(models, gin.H{"model": label, "input": in, "output": out, "cache_read": cr, "cache_write": cw, "total_processed": totalProcessed(in, out, cr, cw), "harness_cost_micros": cost})
			}
		}
		modelRows.Close()
	}

	dailyRows, err := s.store.Pool.Query(c.Request.Context(), cte+`SELECT date_trunc('day',combined.observed_at AT TIME ZONE '`+tz+`') AS bucket,sum(combined.input_tokens),sum(combined.output_tokens),sum(combined.cache_read_tokens),sum(combined.cache_write_tokens),sum(combined.reasoning_tokens),sum(combined.steps),sum(combined.harness_cost_micros),count(*) FROM combined WHERE 1=1`+filters+` GROUP BY bucket ORDER BY bucket LIMIT 1000`, args...)
	daily := []gin.H{}
	if err == nil {
		for dailyRows.Next() {
			var b time.Time
			var in, out, cr, cw, rsn, st, cost *int64
			var obs int
			if dailyRows.Scan(&b, &in, &out, &cr, &cw, &rsn, &st, &cost, &obs) == nil {
				daily = append(daily, tokenPoint(b, in, out, cr, cw, rsn, st, cost, obs))
			}
		}
		dailyRows.Close()
	}

	c.Header("Content-Disposition", `attachment; filename="agentbench-report.json"`)
	c.JSON(http.StatusOK, gin.H{
		"schema_version": 1,
		"exported_at":    time.Now().UTC(),
		"timezone":       tz,
		"range":          rangeValue,
		"summary":        summary,
		"models":         models,
		"daily":          daily,
		"privacy_notice": "This export contains aggregated operational metadata only; no prompts, responses, source code or credentials are included.",
	})
}
