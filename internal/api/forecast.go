package api

import (
	"context"
	"fmt"
	"math"
	"net/http"
	"time"

	"github.com/Alexandru2984/agentbench/internal/stats"
	"github.com/gin-gonic/gin"
)

const (
	forecastHistoryDays = 28
	forecastMinimumDays = 7
	anomalyWindowDays   = 28
	anomalyMinimumDays  = 10
	anomalyScore        = 3.5
	anomalyMinimumRatio = 1.5
)

type dailyTotal struct {
	Date       time.Time
	Tokens     int64
	CostMicros int64
}

type usageForecast struct {
	Projected int64 `json:"projected"`
	Low       int64 `json:"low"`
	High      int64 `json:"high"`
}

type usageAnomaly struct {
	Date   string  `json:"date"`
	Tokens int64   `json:"tokens"`
	Median int64   `json:"median"`
	Ratio  float64 `json:"ratio"`
	Score  float64 `json:"score"`
}

func midnight(at time.Time, location *time.Location) time.Time {
	local := at.In(location)
	return time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, location)
}

// dailyTotals returns one entry per local day from the first observed day to
// today. Days without observations count as zero usage, which they were.
func (s *Server) dailyTotals(ctx context.Context, tz, filters string, args []any, today time.Time) ([]dailyTotal, error) {
	day := `(observed_at AT TIME ZONE '` + userTimezone(tz) + `')::date`
	rows, err := s.store.Pool.Query(ctx, combinedUsageSQL(tz)+`SELECT `+day+`,coalesce(sum(coalesce(input_tokens,0)+coalesce(output_tokens,0)+coalesce(cache_read_tokens,0)+coalesce(cache_write_tokens,0)),0)::bigint,coalesce(sum(harness_cost_micros),0)::bigint FROM combined WHERE 1=1`+filters+` GROUP BY 1 ORDER BY 1`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	totals := []dailyTotal{}
	appendDay := func(item dailyTotal) {
		for len(totals) > 0 && totals[len(totals)-1].Date.AddDate(0, 0, 1).Before(item.Date) {
			totals = append(totals, dailyTotal{Date: totals[len(totals)-1].Date.AddDate(0, 0, 1)})
		}
		totals = append(totals, item)
	}
	for rows.Next() {
		var date time.Time
		var item dailyTotal
		if err := rows.Scan(&date, &item.Tokens, &item.CostMicros); err != nil {
			return nil, err
		}
		item.Date = time.Date(date.Year(), date.Month(), date.Day(), 0, 0, 0, 0, today.Location())
		if item.Date.After(today) {
			continue
		}
		appendDay(item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(totals) > 0 && totals[len(totals)-1].Date.Before(today) {
		appendDay(dailyTotal{Date: today})
	}
	return totals, nil
}

// projectMonth extends month-to-date usage with the recent daily average. With
// four full weeks of history the average is taken per weekday, because weekends
// usually differ. The range is an 80% interval that treats days as independent.
func projectMonth(days []dailyTotal, today time.Time, value func(dailyTotal) int64) (usageForecast, int64, bool) {
	var monthToDate, todayValue int64
	history := []dailyTotal{}
	for _, day := range days {
		if day.Date.Year() == today.Year() && day.Date.Month() == today.Month() {
			monthToDate += value(day)
		}
		if day.Date.Equal(today) {
			todayValue = value(day)
		} else {
			history = append(history, day)
		}
	}
	if len(history) < forecastMinimumDays {
		return usageForecast{}, monthToDate, false
	}
	history = history[max(0, len(history)-forecastHistoryDays):]
	var sum float64
	byWeekday := [7][]float64{}
	for _, day := range history {
		sum += float64(value(day))
		byWeekday[day.Date.Weekday()] = append(byWeekday[day.Date.Weekday()], float64(value(day)))
	}
	average := sum / float64(len(history))
	expected := func(weekday time.Weekday) float64 {
		if len(history) < forecastHistoryDays {
			return average
		}
		var total float64
		for _, item := range byWeekday[weekday] {
			total += item
		}
		return total / float64(len(byWeekday[weekday]))
	}
	var squares float64
	for _, day := range history {
		difference := float64(value(day)) - expected(day.Date.Weekday())
		squares += difference * difference
	}
	deviation := math.Sqrt(squares / float64(max(1, len(history)-1)))
	remaining := 0
	projected := float64(monthToDate - todayValue)
	for day := today; day.Month() == today.Month(); day = day.AddDate(0, 0, 1) {
		estimate := expected(day.Weekday())
		if day.Equal(today) {
			estimate = math.Max(estimate, float64(todayValue))
		}
		projected += estimate
		remaining++
	}
	margin := 1.2816 * deviation * math.Sqrt(float64(remaining))
	return usageForecast{Projected: int64(math.Round(projected)), Low: max(monthToDate, int64(math.Round(projected-margin))), High: int64(math.Round(projected + margin))}, monthToDate, true
}

// usageAnomalies compares each complete day with the active days before it.
// Only increases are reported: a quiet day is not a problem to investigate.
func usageAnomalies(days []dailyTotal, today, since time.Time) []usageAnomaly {
	found := []usageAnomaly{}
	for index, day := range days {
		if day.Date.Before(since) || !day.Date.Before(today) || day.Tokens == 0 {
			continue
		}
		history := []float64{}
		for _, previous := range days[max(0, index-anomalyWindowDays):index] {
			if previous.Tokens > 0 {
				history = append(history, float64(previous.Tokens))
			}
		}
		if len(history) < anomalyMinimumDays {
			continue
		}
		score, median := stats.RobustScore(float64(day.Tokens), history)
		if ratio := float64(day.Tokens) / median; score >= anomalyScore && ratio >= anomalyMinimumRatio {
			found = append(found, usageAnomaly{Date: day.Date.Format("2006-01-02"), Tokens: day.Tokens, Median: int64(math.Round(median)), Ratio: math.Round(ratio*10) / 10, Score: math.Round(score*10) / 10})
		}
	}
	return found
}

func (s *Server) forecast(c *gin.Context) {
	identity := currentIdentity(c)
	today := midnight(time.Now(), viewerLocation(c))
	filters, args := analyticsFilters(c, identity.User.ID, dateRange{From: today.AddDate(0, 0, -62), To: time.Now().UTC()})
	days, err := s.dailyTotals(c.Request.Context(), identity.User.Timezone, filters, args, today)
	if err != nil {
		s.logger.Error("forecast failed", "error", err)
		respondError(c, http.StatusInternalServerError, "analytics_failed", "Unable to calculate the forecast")
		return
	}
	monthEnd := time.Date(today.Year(), today.Month()+1, 0, 0, 0, 0, 0, today.Location())
	response := gin.H{"month": today.Format("2006-01"), "month_end": monthEnd.Format("2006-01-02"), "anomalies": usageAnomalies(days, today, today.AddDate(0, 0, -30)), "tokens": nil, "cost_micros": nil,
		"method": "Month to date plus the average of the last 28 days (per weekday when four full weeks exist). The range is an 80% interval. Spikes are days with a robust score of at least 3.5 and 1.5 times the median of the previous active days."}
	tokens, tokensToDate, ready := projectMonth(days, today, func(day dailyTotal) int64 { return day.Tokens })
	cost, costToDate, _ := projectMonth(days, today, func(day dailyTotal) int64 { return day.CostMicros })
	response["month_to_date"] = gin.H{"tokens": tokensToDate, "cost_micros": costToDate}
	response["history_days"] = max(0, len(days)-1)
	response["minimum_history_days"] = forecastMinimumDays
	if ready {
		response["tokens"] = tokens
		if cost.High > 0 {
			response["cost_micros"] = cost
		}
	}
	c.JSON(http.StatusOK, response)
}

// notifySpike tells a user once about an unusual previous day.
func (s *Server) notifySpike(ctx context.Context, userID, tz string) error {
	location, err := time.LoadLocation(userTimezone(tz))
	if err != nil {
		return err
	}
	today := midnight(time.Now(), location)
	days, err := s.dailyTotals(ctx, tz, "", []any{userID, today.AddDate(0, 0, -anomalyWindowDays-2), today}, today)
	if err != nil {
		return err
	}
	for _, spike := range usageAnomalies(days, today, today.AddDate(0, 0, -1)) {
		message := fmt.Sprintf("%s used %d tokens, %.1f times the typical active day (%d).", spike.Date, spike.Tokens, spike.Ratio, spike.Median)
		if err := s.notifier.Notify(ctx, userID, "usage-spike:"+spike.Date, "warning", "Unusual token usage", message, 7*24*time.Hour); err != nil {
			return err
		}
	}
	return nil
}
