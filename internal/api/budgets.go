package api

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

type budgetRuleInput struct {
	Name      string `json:"name" binding:"required,min=1,max=120"`
	Metric    string `json:"metric" binding:"required,oneof=daily_tokens monthly_tokens daily_cost_micros monthly_cost_micros daily_errors"`
	Threshold int64  `json:"threshold" binding:"required,gt=0"`
	Harness   string `json:"harness" binding:"max=80"`
	Provider  string `json:"provider" binding:"max=80"`
	Model     string `json:"model" binding:"max=160"`
	Enabled   bool   `json:"enabled"`
}

type budgetRule struct {
	ID        string
	UserID    string
	Name      string
	Metric    string
	Threshold int64
	Harness   string
	Provider  string
	Model     string
	Enabled   bool
	CreatedAt time.Time
}

func (s *Server) listBudgets(c *gin.Context) {
	identity := currentIdentity(c)
	tz := userTimezone(identity.User.Timezone)
	rows, err := s.store.Pool.Query(c.Request.Context(), `SELECT id,user_id,name,metric,threshold,harness,provider,model,enabled,created_at FROM budget_rules WHERE user_id=$1 ORDER BY enabled DESC,created_at DESC`, identity.User.ID)
	if err != nil {
		respondError(c, http.StatusInternalServerError, "database_error", "Unable to load budget rules")
		return
	}
	defer rows.Close()
	var rules []budgetRule
	for rows.Next() {
		var r budgetRule
		if rows.Scan(&r.ID, &r.UserID, &r.Name, &r.Metric, &r.Threshold, &r.Harness, &r.Provider, &r.Model, &r.Enabled, &r.CreatedAt) == nil {
			rules = append(rules, r)
		}
	}
	if s.rowsFailed(c, rows) {
		return
	}
	rows.Close()

	items := make([]gin.H, 0, len(rules))
	for _, r := range rules {
		current, periodStart, periodEnd, evalErr := s.evaluateBudgetRule(c.Request.Context(), r, tz)
		status := "ok"
		var pct float64
		if evalErr == nil && r.Threshold > 0 {
			pct = float64(current) / float64(r.Threshold) * 100
			if current >= r.Threshold {
				status = "exceeded"
			} else if pct >= 80 {
				status = "warning"
			}
		}
		if !r.Enabled {
			status = "paused"
		}
		items = append(items, gin.H{
			"id":            r.ID,
			"name":          r.Name,
			"metric":        r.Metric,
			"threshold":     r.Threshold,
			"harness":       r.Harness,
			"provider":      r.Provider,
			"model":         r.Model,
			"enabled":       r.Enabled,
			"created_at":    r.CreatedAt,
			"current_value": current,
			"percent_used":  pct,
			"status":        status,
			"period_start":  periodStart,
			"period_end":    periodEnd,
		})
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "note": "Guardrails evaluate observed telemetry only; AgentBench never interrupts running agents or alters provider billing limits."})
}

func (s *Server) createBudget(c *gin.Context) {
	var input budgetRuleInput
	if err := decodeStrict(c, &input, 32<<10); err != nil {
		respondError(c, http.StatusBadRequest, "validation_error", "Invalid budget rule fields")
		return
	}
	identity := currentIdentity(c)
	var count int
	if err := s.store.Pool.QueryRow(c.Request.Context(), `SELECT count(*) FROM budget_rules WHERE user_id=$1`, identity.User.ID).Scan(&count); err == nil && count >= 50 {
		respondError(c, http.StatusConflict, "limit_reached", "Maximum of 50 budget rules per account reached")
		return
	}
	var id string
	err := s.store.Pool.QueryRow(c.Request.Context(), `INSERT INTO budget_rules(user_id,name,metric,threshold,harness,provider,model,enabled) VALUES($1,$2,$3,$4,$5,$6,$7,$8) RETURNING id`,
		identity.User.ID, strings.TrimSpace(input.Name), input.Metric, input.Threshold, strings.TrimSpace(input.Harness), strings.TrimSpace(input.Provider), strings.TrimSpace(input.Model), input.Enabled).Scan(&id)
	if err != nil {
		respondError(c, http.StatusInternalServerError, "database_error", "Unable to create budget rule")
		return
	}
	c.JSON(http.StatusCreated, gin.H{"id": id})
}

func (s *Server) updateBudget(c *gin.Context) {
	if !isValidUUID(c.Param("id")) {
		respondError(c, http.StatusNotFound, "not_found", "Budget rule not found")
		return
	}
	var input budgetRuleInput
	if err := decodeStrict(c, &input, 32<<10); err != nil {
		respondError(c, http.StatusBadRequest, "validation_error", "Invalid budget rule fields")
		return
	}
	cmd, err := s.store.Pool.Exec(c.Request.Context(), `UPDATE budget_rules SET name=$1,metric=$2,threshold=$3,harness=$4,provider=$5,model=$6,enabled=$7,updated_at=now() WHERE id=$8 AND user_id=$9`,
		strings.TrimSpace(input.Name), input.Metric, input.Threshold, strings.TrimSpace(input.Harness), strings.TrimSpace(input.Provider), strings.TrimSpace(input.Model), input.Enabled, c.Param("id"), currentIdentity(c).User.ID)
	if err != nil || cmd.RowsAffected() == 0 {
		respondError(c, http.StatusNotFound, "not_found", "Budget rule not found")
		return
	}
	c.JSON(http.StatusOK, gin.H{"updated": true})
}

func (s *Server) deleteBudget(c *gin.Context) {
	if !isValidUUID(c.Param("id")) {
		respondError(c, http.StatusNotFound, "not_found", "Budget rule not found")
		return
	}
	cmd, err := s.store.Pool.Exec(c.Request.Context(), `DELETE FROM budget_rules WHERE id=$1 AND user_id=$2`, c.Param("id"), currentIdentity(c).User.ID)
	if err != nil || cmd.RowsAffected() == 0 {
		respondError(c, http.StatusNotFound, "not_found", "Budget rule not found")
		return
	}
	c.Status(http.StatusNoContent)
}

func budgetPeriod(metric, tz string, now time.Time) (time.Time, time.Time) {
	loc, err := time.LoadLocation(userTimezone(tz))
	if err != nil {
		loc = time.UTC
	}
	localNow := now.In(loc)
	if strings.HasPrefix(metric, "monthly_") {
		start := time.Date(localNow.Year(), localNow.Month(), 1, 0, 0, 0, 0, loc)
		end := start.AddDate(0, 1, 0).Add(-time.Nanosecond)
		return start.UTC(), end.UTC()
	}
	start := time.Date(localNow.Year(), localNow.Month(), localNow.Day(), 0, 0, 0, 0, loc)
	end := start.AddDate(0, 0, 1).Add(-time.Nanosecond)
	return start.UTC(), end.UTC()
}

func (s *Server) evaluateBudgetRule(ctx context.Context, rule budgetRule, tz string) (int64, time.Time, time.Time, error) {
	from, to := budgetPeriod(rule.Metric, tz, time.Now().UTC())
	if rule.Metric == "daily_errors" {
		args := []any{rule.UserID, from, to}
		clauses := ""
		if rule.Harness != "" {
			args = append(args, rule.Harness)
			clauses += fmt.Sprintf(" AND harness=$%d", len(args))
		}
		if rule.Provider != "" {
			args = append(args, rule.Provider)
			clauses += fmt.Sprintf(" AND provider=$%d", len(args))
		}
		if rule.Model != "" {
			args = append(args, rule.Model)
			clauses += fmt.Sprintf(" AND model=$%d", len(args))
		}
		var count int64
		err := s.store.Pool.QueryRow(ctx, `SELECT count(*) FROM usage_events WHERE user_id=$1 AND observed_at BETWEEN $2 AND $3 AND error_category IS NOT NULL`+clauses, args...).Scan(&count)
		return count, from, to, err
	}

	args := []any{rule.UserID, from, to}
	clauses := ""
	if rule.Harness != "" {
		args = append(args, rule.Harness)
		clauses += fmt.Sprintf(" AND combined.harness=$%d", len(args))
	}
	if rule.Provider != "" {
		args = append(args, rule.Provider)
		clauses += fmt.Sprintf(" AND combined.provider=$%d", len(args))
	}
	if rule.Model != "" {
		args = append(args, rule.Model)
		clauses += fmt.Sprintf(" AND combined.model=$%d", len(args))
	}

	selectExpr := `COALESCE(sum(coalesce(combined.input_tokens,0)+coalesce(combined.output_tokens,0)+coalesce(combined.cache_read_tokens,0)+coalesce(combined.cache_write_tokens,0)),0)`
	if strings.HasSuffix(rule.Metric, "_cost_micros") {
		selectExpr = `COALESCE(sum(combined.harness_cost_micros),0)`
	}
	var current int64
	err := s.store.Pool.QueryRow(ctx, combinedUsageSQL(tz)+`SELECT `+selectExpr+` FROM combined WHERE 1=1`+clauses, args...).Scan(&current)
	return current, from, to, err
}

func (s *Server) evaluateBudgetAlerts(ctx context.Context) {
	rows, err := s.store.Pool.Query(ctx, `SELECT b.id,b.user_id,b.name,b.metric,b.threshold,b.harness,b.provider,b.model,b.enabled,b.created_at,u.timezone FROM budget_rules b JOIN users u ON u.id=b.user_id WHERE b.enabled AND u.active`)
	if err != nil {
		return
	}
	type ruleWithTZ struct {
		rule budgetRule
		tz   string
	}
	var list []ruleWithTZ
	for rows.Next() {
		var item ruleWithTZ
		if rows.Scan(&item.rule.ID, &item.rule.UserID, &item.rule.Name, &item.rule.Metric, &item.rule.Threshold, &item.rule.Harness, &item.rule.Provider, &item.rule.Model, &item.rule.Enabled, &item.rule.CreatedAt, &item.tz) == nil {
			list = append(list, item)
		}
	}
	rows.Close()

	for _, item := range list {
		current, periodStart, _, err := s.evaluateBudgetRule(ctx, item.rule, item.tz)
		if err != nil || item.rule.Threshold <= 0 {
			continue
		}
		pct := float64(current) / float64(item.rule.Threshold) * 100
		dayKey := periodStart.UTC().Format("2006-01-02")
		if current >= item.rule.Threshold {
			_ = s.notifier.Notify(ctx, item.rule.UserID, fmt.Sprintf("budget-exceeded:%s:%s", item.rule.ID, dayKey), "critical",
				fmt.Sprintf("Budget exceeded: %s", item.rule.Name),
				fmt.Sprintf("Observed %s reached %d (%.1f%% of threshold %d).", strings.ReplaceAll(item.rule.Metric, "_", " "), current, pct, item.rule.Threshold),
				6*time.Hour)
		} else if pct >= 80 {
			_ = s.notifier.Notify(ctx, item.rule.UserID, fmt.Sprintf("budget-warning:%s:%s", item.rule.ID, dayKey), "warning",
				fmt.Sprintf("Budget nearing threshold: %s", item.rule.Name),
				fmt.Sprintf("Observed %s reached %d (%.1f%% of threshold %d).", strings.ReplaceAll(item.rule.Metric, "_", " "), current, pct, item.rule.Threshold),
				6*time.Hour)
		}
	}
}
