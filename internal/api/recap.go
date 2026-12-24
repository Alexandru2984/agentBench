package api

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
)

type recapDay struct {
	Day    string `json:"day"`
	Tokens int64  `json:"tokens"`
}

type recapModel struct {
	Model  string `json:"model"`
	Tokens int64  `json:"tokens"`
}

type recapTotals struct {
	Total         int64  `json:"total"`
	Input         int64  `json:"input"`
	Output        int64  `json:"output"`
	CacheRead     int64  `json:"cache_read"`
	CacheWrite    int64  `json:"cache_write"`
	HarnessCost   *int64 `json:"harness_cost_micros"`
	ModelsUsed    int    `json:"models_used"`
	HarnessesUsed int    `json:"harnesses_used"`
}

type recap struct {
	From          string       `json:"from"`
	To            string       `json:"to"`
	Tokens        recapTotals  `json:"tokens"`
	Days          []recapDay   `json:"days"`
	ActiveDays    int          `json:"active_days"`
	LongestStreak int          `json:"longest_streak"`
	CurrentStreak int          `json:"current_streak"`
	Busiest       *recapDay    `json:"busiest_day"`
	Models        []recapModel `json:"models"`
}

// buildRecap summarizes whole local days. It contains no project, host, session
// or account detail, so the same structure can back a public link.
func (s *Server) buildRecap(ctx context.Context, userID, tz string, from, until time.Time) (recap, error) {
	args := []any{userID, from, until}
	result := recap{From: from.Format("2006-01-02"), To: until.In(from.Location()).Format("2006-01-02"), Days: []recapDay{}, Models: []recapModel{}}
	days, err := s.dailyTotals(ctx, tz, "", args, midnight(until, from.Location()))
	if err != nil {
		return result, err
	}
	streak := 0
	for _, day := range days {
		if day.Date.Before(from) {
			continue
		}
		if day.Tokens == 0 {
			// The current day may simply not have started yet.
			if !day.Date.Equal(days[len(days)-1].Date) {
				streak = 0
			}
			continue
		}
		item := recapDay{Day: day.Date.Format("2006-01-02"), Tokens: day.Tokens}
		result.Days = append(result.Days, item)
		result.ActiveDays++
		streak++
		result.LongestStreak = max(result.LongestStreak, streak)
		if result.Busiest == nil || item.Tokens > result.Busiest.Tokens {
			result.Busiest = &item
		}
	}
	result.CurrentStreak = streak
	cte := combinedUsageSQL(tz)
	totals := &result.Tokens
	if err := s.store.Pool.QueryRow(ctx, cte+`SELECT coalesce(sum(input_tokens),0)::bigint,coalesce(sum(output_tokens),0)::bigint,coalesce(sum(cache_read_tokens),0)::bigint,coalesce(sum(cache_write_tokens),0)::bigint,sum(harness_cost_micros)::bigint,count(DISTINCT nullif(model,'')),count(DISTINCT harness) FROM combined`, args...).Scan(&totals.Input, &totals.Output, &totals.CacheRead, &totals.CacheWrite, &totals.HarnessCost, &totals.ModelsUsed, &totals.HarnessesUsed); err != nil {
		return result, err
	}
	totals.Total = totals.Input + totals.Output + totals.CacheRead + totals.CacheWrite
	rows, err := s.store.Pool.Query(ctx, cte+`SELECT model,sum(coalesce(input_tokens,0)+coalesce(output_tokens,0)+coalesce(cache_read_tokens,0)+coalesce(cache_write_tokens,0))::bigint AS tokens FROM combined WHERE model<>'' GROUP BY model HAVING sum(coalesce(input_tokens,0)+coalesce(output_tokens,0)+coalesce(cache_read_tokens,0)+coalesce(cache_write_tokens,0))>0 ORDER BY tokens DESC,model LIMIT 5`, args...)
	if err != nil {
		return result, err
	}
	result.Models, err = pgx.CollectRows(rows, pgx.RowToStructByPos[recapModel])
	return result, err
}

// yearInReview is the private year in review. Hour, weekday and session details stay
// here and are never part of a public link.
func (s *Server) yearInReview(c *gin.Context) {
	identity := currentIdentity(c)
	location := viewerLocation(c)
	now := time.Now().In(location)
	year, err := strconv.Atoi(c.DefaultQuery("year", strconv.Itoa(now.Year())))
	if err != nil || year < 2020 || year > now.Year() {
		respondError(c, http.StatusBadRequest, "validation_error", "Choose a year between 2020 and the current one")
		return
	}
	from := time.Date(year, 1, 1, 0, 0, 0, 0, location)
	until := time.Date(year+1, 1, 1, 0, 0, 0, 0, location).Add(-time.Microsecond)
	if until.After(now) {
		until = now
	}
	fail := func(err error) {
		s.logger.Error("year in review failed", "request_id", c.GetString("requestID"), "error", err)
		respondError(c, http.StatusInternalServerError, "analytics_failed", "Unable to build the year in review")
	}
	summary, err := s.buildRecap(c.Request.Context(), identity.User.ID, identity.User.Timezone, from, until)
	if err != nil {
		fail(err)
		return
	}
	var sessions int64
	var longest *float64
	if err := s.store.Pool.QueryRow(c.Request.Context(), `SELECT count(*),max(EXTRACT(epoch FROM last_event_at-started_at))::float8 FROM agent_sessions WHERE user_id=$1 AND coalesce(started_at,last_event_at,created_at) BETWEEN $2 AND $3`, identity.User.ID, from, until).Scan(&sessions, &longest); err != nil {
		fail(err)
		return
	}
	zone := userTimezone(identity.User.Timezone)
	var hour, weekday *int
	if err := s.store.Pool.QueryRow(c.Request.Context(), `WITH e AS (SELECT observed_at AT TIME ZONE '`+zone+`' AS local FROM usage_events WHERE user_id=$1 AND observed_at BETWEEN $2 AND $3) SELECT mode() WITHIN GROUP (ORDER BY EXTRACT(hour FROM local)::int),mode() WITHIN GROUP (ORDER BY EXTRACT(dow FROM local)::int) FROM e`, identity.User.ID, from, until).Scan(&hour, &weekday); err != nil {
		fail(err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"year": year, "complete": until.Before(now), "recap": summary, "sessions": sessions, "longest_session_seconds": longest, "peak_hour": hour, "peak_weekday": weekday})
}
