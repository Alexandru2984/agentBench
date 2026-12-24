package api

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

func (s *Server) createBenchmark(c *gin.Context) {
	var input struct {
		Slug               string `json:"slug" binding:"required,alphanum,max=80"`
		Title              string `json:"title" binding:"required,max=160"`
		Category           string `json:"category" binding:"required,max=80"`
		Description        string `json:"description" binding:"max=4000"`
		FixtureReference   string `json:"fixture_reference" binding:"max=500"`
		InitialCommit      string `json:"initial_commit" binding:"omitempty,hexadecimal,max=64"`
		AcceptanceCriteria string `json:"acceptance_criteria" binding:"max=4000"`
		TimeBudgetMinutes  *int   `json:"time_budget_minutes" binding:"omitempty,gt=0,lte=10080"`
		TokenBudget        *int64 `json:"token_budget" binding:"omitempty,gt=0"`
		Version            int    `json:"version" binding:"required,gte=1,lte=10000"`
	}
	if err := decodeStrict(c, &input, 64<<10); err != nil {
		respondError(c, http.StatusBadRequest, "validation_error", "Invalid benchmark definition; slug may contain only ASCII letters and digits")
		return
	}
	var id string
	err := s.store.Pool.QueryRow(c.Request.Context(), `INSERT INTO benchmark_definitions(user_id,slug,title,category,description,fixture_reference,initial_commit,acceptance_criteria,time_budget_minutes,token_budget,version) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11) RETURNING id`, currentIdentity(c).User.ID, input.Slug, input.Title, input.Category, input.Description, input.FixtureReference, input.InitialCommit, input.AcceptanceCriteria, input.TimeBudgetMinutes, input.TokenBudget, input.Version).Scan(&id)
	if err != nil {
		respondError(c, http.StatusConflict, "benchmark_exists", "A benchmark with this slug and version already exists")
		return
	}
	c.JSON(http.StatusCreated, gin.H{"id": id, "execution": "manual_only"})
}

func (s *Server) listBenchmarks(c *gin.Context) {
	rows, err := s.store.Pool.Query(c.Request.Context(), `SELECT b.id,b.slug,b.title,b.category,b.description,b.fixture_reference,b.initial_commit,b.acceptance_criteria,b.time_budget_minutes,b.token_budget,b.version,b.created_at,count(r.id) FROM benchmark_definitions b LEFT JOIN benchmark_runs r ON r.benchmark_id=b.id WHERE b.user_id=$1 GROUP BY b.id ORDER BY b.created_at DESC`, currentIdentity(c).User.ID)
	if err != nil {
		respondError(c, http.StatusInternalServerError, "database_error", "Unable to load benchmarks")
		return
	}
	defer rows.Close()
	items := []gin.H{}
	for rows.Next() {
		var id, slug, title, category, description, fixture, commit, acceptance string
		var budgetMinutes *int
		var tokenBudget *int64
		var version, runs int
		var created time.Time
		if err := rows.Scan(&id, &slug, &title, &category, &description, &fixture, &commit, &acceptance, &budgetMinutes, &tokenBudget, &version, &created, &runs); err == nil {
			items = append(items, gin.H{"id": id, "slug": slug, "title": title, "category": category, "description": description, "fixture_reference": fixture, "initial_commit": commit, "acceptance_criteria": acceptance, "time_budget_minutes": budgetMinutes, "token_budget": tokenBudget, "version": version, "created_at": created, "runs": runs})
		}
	}
	if s.rowsFailed(c, rows) {
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "methodology": "Runs are manually initiated in isolated user-authorized fixtures. AgentBench never exposes arbitrary remote shell execution."})
}

func (s *Server) createBenchmarkRun(c *gin.Context) {
	var input struct {
		BenchmarkID    string     `json:"benchmark_id" binding:"required,uuid"`
		SessionID      *string    `json:"session_id" binding:"omitempty,uuid"`
		Harness        string     `json:"harness" binding:"required,max=100"`
		Provider       string     `json:"provider" binding:"max=100"`
		Model          string     `json:"model" binding:"required,max=160"`
		HarnessVersion string     `json:"harness_version" binding:"max=100"`
		OS             string     `json:"os" binding:"max=160"`
		Toolchain      string     `json:"toolchain" binding:"max=300"`
		Hardware       string     `json:"hardware" binding:"max=300"`
		Network        string     `json:"network" binding:"max=300"`
		Reasoning      string     `json:"reasoning_configuration" binding:"max=160"`
		StartedAt      *time.Time `json:"started_at"`
	}
	if err := decodeStrict(c, &input, 64<<10); err != nil {
		respondError(c, http.StatusBadRequest, "validation_error", "Invalid benchmark run")
		return
	}
	identity := currentIdentity(c)
	var benchmarkExists bool
	_ = s.store.Pool.QueryRow(c.Request.Context(), `SELECT EXISTS(SELECT 1 FROM benchmark_definitions WHERE id=$1 AND user_id=$2)`, input.BenchmarkID, identity.User.ID).Scan(&benchmarkExists)
	if !benchmarkExists {
		respondError(c, http.StatusNotFound, "not_found", "Benchmark definition not found")
		return
	}
	if input.SessionID != nil {
		var sessionExists bool
		_ = s.store.Pool.QueryRow(c.Request.Context(), `SELECT EXISTS(SELECT 1 FROM agent_sessions WHERE id=$1 AND user_id=$2)`, *input.SessionID, identity.User.ID).Scan(&sessionExists)
		if !sessionExists {
			respondError(c, http.StatusNotFound, "not_found", "Session not found")
			return
		}
	}
	environment := map[string]string{"os": input.OS, "toolchain": input.Toolchain, "hardware": input.Hardware, "network": input.Network, "reasoning_configuration": input.Reasoning}
	var id string
	err := s.store.Pool.QueryRow(c.Request.Context(), `INSERT INTO benchmark_runs(benchmark_id,user_id,session_id,harness,provider,model,harness_version,environment,status,started_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,'registered',$9) RETURNING id`, input.BenchmarkID, identity.User.ID, input.SessionID, input.Harness, input.Provider, input.Model, input.HarnessVersion, environment, input.StartedAt).Scan(&id)
	if err != nil {
		respondError(c, http.StatusInternalServerError, "database_error", "Unable to register benchmark run")
		return
	}
	c.JSON(http.StatusCreated, gin.H{"id": id, "status": "registered", "next_step": "Run the agent manually in the isolated fixture, then record outcomes and import quality reports."})
}

func (s *Server) updateBenchmarkRun(c *gin.Context) {
	if !isValidUUID(c.Param("id")) {
		respondError(c, http.StatusNotFound, "not_found", "Benchmark run not found")
		return
	}
	var input struct {
		Status             string     `json:"status" binding:"required,oneof=registered running completed failed cancelled"`
		StartedAt          *time.Time `json:"started_at"`
		EndedAt            *time.Time `json:"ended_at"`
		AcceptanceTotal    *int       `json:"acceptance_total" binding:"omitempty,gte=0,lte=100000"`
		AcceptancePassed   *int       `json:"acceptance_passed" binding:"omitempty,gte=0,lte=100000"`
		HumanInterventions int        `json:"human_interventions" binding:"gte=0,lte=100000"`
		Notes              string     `json:"notes" binding:"max=2000"`
	}
	if err := decodeStrict(c, &input, 64<<10); err != nil || input.AcceptancePassed != nil && input.AcceptanceTotal != nil && *input.AcceptancePassed > *input.AcceptanceTotal || input.StartedAt != nil && input.EndedAt != nil && input.EndedAt.Before(*input.StartedAt) {
		respondError(c, http.StatusBadRequest, "validation_error", "Invalid benchmark outcome")
		return
	}
	result, err := s.store.Pool.Exec(c.Request.Context(), `UPDATE benchmark_runs SET status=$1,started_at=$2,ended_at=$3,acceptance_total=$4,acceptance_passed=$5,human_interventions=$6,notes=$7 WHERE id=$8 AND user_id=$9`, input.Status, input.StartedAt, input.EndedAt, input.AcceptanceTotal, input.AcceptancePassed, input.HumanInterventions, input.Notes, c.Param("id"), currentIdentity(c).User.ID)
	if err != nil || result.RowsAffected() == 0 {
		respondError(c, http.StatusNotFound, "not_found", "Benchmark run not found")
		return
	}
	c.JSON(http.StatusOK, gin.H{"updated": true})
}

func (s *Server) listBenchmarkRuns(c *gin.Context) {
	args := []any{currentIdentity(c).User.ID}
	filter := ""
	if id := c.Query("benchmark_id"); id != "" {
		if !isValidUUID(id) {
			respondError(c, http.StatusBadRequest, "validation_error", "Invalid benchmark identifier")
			return
		}
		args = append(args, id)
		filter = " AND r.benchmark_id=$2"
	}
	rows, err := s.store.Pool.Query(c.Request.Context(), `SELECT r.id,r.benchmark_id,b.title,b.version,r.session_id,r.harness,r.provider,r.model,r.harness_version,r.environment,r.status,r.started_at,r.ended_at,r.acceptance_total,r.acceptance_passed,r.human_interventions,r.notes,r.created_at,u.total_tokens,u.requests,u.harness_cost_micros FROM benchmark_runs r JOIN benchmark_definitions b ON b.id=r.benchmark_id LEFT JOIN LATERAL (SELECT sum(total_tokens) total_tokens,sum(request_count) requests,sum(harness_cost_micros) harness_cost_micros FROM usage_events e WHERE e.session_id=r.session_id) u ON true WHERE r.user_id=$1`+filter+` ORDER BY r.created_at DESC LIMIT 1000`, args...)
	if err != nil {
		respondError(c, http.StatusInternalServerError, "database_error", "Unable to load benchmark runs")
		return
	}
	defer rows.Close()
	items := []gin.H{}
	for rows.Next() {
		var id, benchmarkID, title, harness, provider, model, version, status, notes string
		var sessionID *string
		var environment map[string]string
		var acceptanceTotal, acceptancePassed *int
		var interventions, definitionVersion int
		var started, ended *time.Time
		var created time.Time
		var tokens, requests, cost *int64
		if err := rows.Scan(&id, &benchmarkID, &title, &definitionVersion, &sessionID, &harness, &provider, &model, &version, &environment, &status, &started, &ended, &acceptanceTotal, &acceptancePassed, &interventions, &notes, &created, &tokens, &requests, &cost); err == nil {
			var duration *int64
			if started != nil && ended != nil {
				value := int64(ended.Sub(*started).Seconds())
				duration = &value
			}
			var acceptanceRate *float64
			if acceptanceTotal != nil && acceptancePassed != nil && *acceptanceTotal > 0 {
				value := float64(*acceptancePassed) / float64(*acceptanceTotal)
				acceptanceRate = &value
			}
			items = append(items, gin.H{"id": id, "benchmark_id": benchmarkID, "benchmark": title, "benchmark_version": definitionVersion, "session_id": sessionID, "harness": harness, "provider": provider, "model": model, "harness_version": version, "environment": environment, "status": status, "started_at": started, "ended_at": ended, "duration_seconds": duration, "acceptance_total": acceptanceTotal, "acceptance_passed": acceptancePassed, "acceptance_rate": acceptanceRate, "human_interventions": interventions, "notes": notes, "created_at": created, "observed_tokens": tokens, "observed_requests": requests, "harness_cost_micros": cost})
		}
	}
	if s.rowsFailed(c, rows) {
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "comparison_note": "A single run does not establish a universal winner. Compare acceptance, time and observed cost together; check sample sizes and environment differences."})
}

func (s *Server) deleteBenchmark(c *gin.Context) {
	if !isValidUUID(c.Param("id")) {
		respondError(c, http.StatusNotFound, "not_found", "Benchmark definition not found")
		return
	}
	cmd, err := s.store.Pool.Exec(c.Request.Context(), `DELETE FROM benchmark_definitions WHERE id=$1 AND user_id=$2`, c.Param("id"), currentIdentity(c).User.ID)
	if err != nil || cmd.RowsAffected() == 0 {
		respondError(c, http.StatusNotFound, "not_found", "Benchmark definition not found")
		return
	}
	c.Status(http.StatusNoContent)
}

func (s *Server) deleteBenchmarkRun(c *gin.Context) {
	if !isValidUUID(c.Param("id")) {
		respondError(c, http.StatusNotFound, "not_found", "Benchmark run not found")
		return
	}
	cmd, err := s.store.Pool.Exec(c.Request.Context(), `DELETE FROM benchmark_runs WHERE id=$1 AND user_id=$2`, c.Param("id"), currentIdentity(c).User.ID)
	if err != nil || cmd.RowsAffected() == 0 {
		respondError(c, http.StatusNotFound, "not_found", "Benchmark run not found")
		return
	}
	c.Status(http.StatusNoContent)
}
