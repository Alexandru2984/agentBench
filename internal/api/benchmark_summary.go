package api

import (
	"net/http"
	"time"

	"github.com/Alexandru2984/agentbench/internal/stats"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
)

type spread struct {
	Median float64 `json:"median"`
	Q1     float64 `json:"q1"`
	Q3     float64 `json:"q3"`
	N      int     `json:"n"`
}

func spreadOf(values []float64) *spread {
	if len(values) == 0 {
		return nil
	}
	return &spread{Median: stats.Median(values), Q1: stats.Quantile(values, 0.25), Q3: stats.Quantile(values, 0.75), N: len(values)}
}

type benchmarkGroup struct {
	BenchmarkID   string  `json:"benchmark_id"`
	Benchmark     string  `json:"benchmark"`
	Version       int     `json:"benchmark_version"`
	Harness       string  `json:"harness"`
	Provider      string  `json:"provider"`
	Model         string  `json:"model"`
	Runs          int     `json:"runs"`
	Successes     int     `json:"successes"`
	SuccessRate   float64 `json:"success_rate"`
	SuccessLow    float64 `json:"success_low"`
	SuccessHigh   float64 `json:"success_high"`
	Duration      *spread `json:"duration_seconds"`
	Tokens        *spread `json:"tokens"`
	Cost          *spread `json:"cost_micros"`
	Interventions *spread `json:"interventions"`
	Pareto        bool    `json:"pareto"`
}

// dominates reports whether a is at least as good as b on success, time and cost
// and strictly better on one. Groups missing a measurement are not comparable.
func (a benchmarkGroup) dominates(b benchmarkGroup) bool {
	if a.Duration == nil || b.Duration == nil || a.Cost == nil || b.Cost == nil {
		return false
	}
	noWorse := a.SuccessRate >= b.SuccessRate && a.Duration.Median <= b.Duration.Median && a.Cost.Median <= b.Cost.Median
	better := a.SuccessRate > b.SuccessRate || a.Duration.Median < b.Duration.Median || a.Cost.Median < b.Cost.Median
	return noWorse && better
}

func markPareto(groups []benchmarkGroup) {
	for i := range groups {
		if groups[i].Duration == nil || groups[i].Cost == nil {
			continue
		}
		groups[i].Pareto = true
		for j := range groups {
			if i != j && groups[i].BenchmarkID == groups[j].BenchmarkID && groups[j].dominates(groups[i]) {
				groups[i].Pareto = false
				break
			}
		}
	}
}

// benchmarkSummary aggregates finished runs per benchmark, harness and model. A
// run succeeds when it completed and every recorded acceptance check passed.
func (s *Server) benchmarkSummary(c *gin.Context) {
	rows, err := s.store.Pool.Query(c.Request.Context(), `SELECT r.benchmark_id,b.title,b.version,r.harness,r.provider,r.model,r.status='completed' AND (r.acceptance_total IS NULL OR r.acceptance_passed>=r.acceptance_total),r.started_at,r.ended_at,r.human_interventions,u.total_tokens::float8,u.cost::float8
FROM benchmark_runs r JOIN benchmark_definitions b ON b.id=r.benchmark_id LEFT JOIN LATERAL (SELECT sum(total_tokens) total_tokens,sum(harness_cost_micros) cost FROM usage_events e WHERE e.session_id=r.session_id) u ON true
WHERE r.user_id=$1 AND r.status IN ('completed','failed') ORDER BY b.title,b.version,r.harness,r.provider,r.model LIMIT 20000`, currentIdentity(c).User.ID)
	if err != nil {
		respondError(c, http.StatusInternalServerError, "database_error", "Unable to summarize benchmark runs")
		return
	}
	type run struct {
		benchmarkGroup
		success        bool
		started, ended *time.Time
		interventions  int
		tokens, cost   *float64
	}
	runs, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (run, error) {
		var item run
		err := row.Scan(&item.BenchmarkID, &item.Benchmark, &item.Version, &item.Harness, &item.Provider, &item.Model, &item.success, &item.started, &item.ended, &item.interventions, &item.tokens, &item.cost)
		return item, err
	})
	if err != nil {
		s.logger.Error("benchmark summary failed", "error", err)
		respondError(c, http.StatusInternalServerError, "database_error", "Unable to summarize benchmark runs")
		return
	}
	groups := []benchmarkGroup{}
	for start := 0; start < len(runs); {
		end := start
		key := runs[start].benchmarkGroup
		group := key
		var durations, tokens, costs, interventions []float64
		for end < len(runs) && runs[end].benchmarkGroup == key {
			item := runs[end]
			if item.success {
				group.Successes++
			}
			if item.started != nil && item.ended != nil && !item.ended.Before(*item.started) {
				durations = append(durations, item.ended.Sub(*item.started).Seconds())
			}
			if item.tokens != nil {
				tokens = append(tokens, *item.tokens)
			}
			if item.cost != nil {
				costs = append(costs, *item.cost)
			}
			interventions = append(interventions, float64(item.interventions))
			end++
		}
		group.Runs = end - start
		group.SuccessRate = float64(group.Successes) / float64(group.Runs)
		group.SuccessLow, group.SuccessHigh = stats.Wilson(group.Successes, group.Runs)
		group.Duration, group.Tokens, group.Cost, group.Interventions = spreadOf(durations), spreadOf(tokens), spreadOf(costs), spreadOf(interventions)
		groups = append(groups, group)
		start = end
	}
	markPareto(groups)
	c.JSON(http.StatusOK, gin.H{"items": groups, "method": "Success is a completed run with every acceptance check passed. Intervals are 95% Wilson scores; spreads are medians with interquartile ranges. The efficient frontier compares success, median time and median cost within one benchmark."})
}
