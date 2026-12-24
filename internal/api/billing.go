package api

import (
	"math/big"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/Alexandru2984/agentbench/internal/telemetry"
	"github.com/gin-gonic/gin"
)

type subscriptionInput struct {
	Provider     string  `json:"provider" binding:"required,max=80"`
	PlanName     string  `json:"plan_name" binding:"required,max=120"`
	AccountAlias *string `json:"account_alias" binding:"omitempty,max=120"`
	PriceMinor   int64   `json:"price_minor" binding:"gte=0"`
	Currency     string  `json:"currency" binding:"required,len=3"`
	BillingCycle string  `json:"billing_cycle" binding:"required,oneof=monthly yearly"`
	StartsOn     string  `json:"starts_on" binding:"required"`
	RenewalOn    *string `json:"renewal_on"`
	Active       bool    `json:"active"`
	Notes        string  `json:"notes" binding:"max=1000"`
}

func (s *Server) createSubscription(c *gin.Context) {
	var input subscriptionInput
	if err := decodeStrict(c, &input, 64<<10); err != nil {
		respondError(c, http.StatusBadRequest, "validation_error", "Invalid subscription fields")
		return
	}
	starts, err := time.Parse("2006-01-02", input.StartsOn)
	if err != nil || !validCurrency(input.Currency) {
		respondError(c, http.StatusBadRequest, "validation_error", "Use a valid start date and ISO currency")
		return
	}
	var renewal any
	if input.RenewalOn != nil {
		parsed, err := time.Parse("2006-01-02", *input.RenewalOn)
		if err != nil {
			respondError(c, http.StatusBadRequest, "validation_error", "Invalid renewal date")
			return
		}
		renewal = parsed
	}
	input.Currency = strings.ToUpper(input.Currency)
	var id string
	err = s.store.Pool.QueryRow(c.Request.Context(), `INSERT INTO subscriptions(user_id,provider,plan_name,account_alias,price_minor,currency,billing_cycle,starts_on,renewal_on,active,notes) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11) RETURNING id`, currentIdentity(c).User.ID, input.Provider, input.PlanName, input.AccountAlias, input.PriceMinor, input.Currency, input.BillingCycle, starts, renewal, input.Active, input.Notes).Scan(&id)
	if err != nil {
		respondError(c, http.StatusInternalServerError, "database_error", "Unable to create subscription")
		return
	}
	c.JSON(http.StatusCreated, gin.H{"id": id})
}

func (s *Server) listSubscriptions(c *gin.Context) {
	rows, err := s.store.Pool.Query(c.Request.Context(), `SELECT id,provider,plan_name,account_alias,price_minor,currency,billing_cycle,starts_on,renewal_on,active,notes,created_at FROM subscriptions WHERE user_id=$1 ORDER BY active DESC,renewal_on NULLS LAST,provider`, currentIdentity(c).User.ID)
	if err != nil {
		respondError(c, http.StatusInternalServerError, "database_error", "Unable to load subscriptions")
		return
	}
	defer rows.Close()
	items := []gin.H{}
	for rows.Next() {
		var id, provider, plan, currency, cycle, notes string
		var alias *string
		var price int64
		var starts time.Time
		var renewal *time.Time
		var active bool
		var created time.Time
		if err := rows.Scan(&id, &provider, &plan, &alias, &price, &currency, &cycle, &starts, &renewal, &active, &notes, &created); err == nil {
			monthly := price
			if cycle == "yearly" {
				monthly = price / 12
			}
			items = append(items, gin.H{"id": id, "provider": provider, "plan_name": plan, "account_alias": alias, "price_minor": price, "currency": currency, "billing_cycle": cycle, "starts_on": starts.Format("2006-01-02"), "renewal_on": dateString(renewal), "active": active, "notes": notes, "created_at": created, "monthly_equivalent_minor": monthly, "annualized_minor": monthly * 12})
		}
	}
	if s.rowsFailed(c, rows) {
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "billing_note": "Fixed subscription charges are separate from provider-reported API charges and estimated API-equivalent costs."})
}

func (s *Server) updateSubscription(c *gin.Context) {
	if !isValidUUID(c.Param("id")) {
		respondError(c, http.StatusNotFound, "not_found", "Subscription not found")
		return
	}
	var input subscriptionInput
	if err := decodeStrict(c, &input, 64<<10); err != nil || !validCurrency(input.Currency) {
		respondError(c, http.StatusBadRequest, "validation_error", "Invalid subscription fields")
		return
	}
	starts, err := time.Parse("2006-01-02", input.StartsOn)
	if err != nil {
		respondError(c, http.StatusBadRequest, "validation_error", "Invalid start date")
		return
	}
	var renewal any
	if input.RenewalOn != nil && *input.RenewalOn != "" {
		parsed, err := time.Parse("2006-01-02", *input.RenewalOn)
		if err != nil {
			respondError(c, http.StatusBadRequest, "validation_error", "Invalid renewal date")
			return
		}
		renewal = parsed
	}
	result, err := s.store.Pool.Exec(c.Request.Context(), `UPDATE subscriptions SET provider=$1,plan_name=$2,account_alias=$3,price_minor=$4,currency=$5,billing_cycle=$6,starts_on=$7,renewal_on=$8,active=$9,notes=$10,updated_at=now() WHERE id=$11 AND user_id=$12`, input.Provider, input.PlanName, input.AccountAlias, input.PriceMinor, strings.ToUpper(input.Currency), input.BillingCycle, starts, renewal, input.Active, input.Notes, c.Param("id"), currentIdentity(c).User.ID)
	if err != nil || result.RowsAffected() == 0 {
		respondError(c, http.StatusNotFound, "not_found", "Subscription not found")
		return
	}
	c.JSON(http.StatusOK, gin.H{"updated": true})
}

func (s *Server) deleteSubscription(c *gin.Context) {
	if !isValidUUID(c.Param("id")) {
		respondError(c, http.StatusNotFound, "not_found", "Subscription not found")
		return
	}
	result, err := s.store.Pool.Exec(c.Request.Context(), `DELETE FROM subscriptions WHERE id=$1 AND user_id=$2`, c.Param("id"), currentIdentity(c).User.ID)
	if err != nil || result.RowsAffected() == 0 {
		respondError(c, http.StatusNotFound, "not_found", "Subscription not found")
		return
	}
	c.Status(http.StatusNoContent)
}

type pricingInput struct {
	Provider         string `json:"provider" binding:"required,max=80"`
	Model            string `json:"model" binding:"required,max=160"`
	EffectiveFrom    string `json:"effective_from" binding:"required"`
	InputMicros      *int64 `json:"input_micros_per_million" binding:"omitempty,gte=0"`
	OutputMicros     *int64 `json:"output_micros_per_million" binding:"omitempty,gte=0"`
	CacheReadMicros  *int64 `json:"cache_read_micros_per_million" binding:"omitempty,gte=0"`
	CacheWriteMicros *int64 `json:"cache_write_micros_per_million" binding:"omitempty,gte=0"`
	ReasoningMicros  *int64 `json:"reasoning_micros_per_million" binding:"omitempty,gte=0"`
	Currency         string `json:"currency" binding:"required,len=3"`
	SourceURL        string `json:"source_url" binding:"omitempty,url,max=500"`
}

func (s *Server) createPricing(c *gin.Context) {
	var input pricingInput
	if err := decodeStrict(c, &input, 64<<10); err != nil || !validCurrency(input.Currency) || !strings.EqualFold(input.Currency, "USD") || !validHTTPURL(input.SourceURL) {
		respondError(c, http.StatusBadRequest, "validation_error", "Invalid pricing fields; API-equivalent rates currently require USD and HTTP(S) source URLs")
		return
	}
	effective, err := time.Parse("2006-01-02", input.EffectiveFrom)
	if err != nil {
		respondError(c, http.StatusBadRequest, "validation_error", "Invalid effective date")
		return
	}
	var id string
	err = s.store.Pool.QueryRow(c.Request.Context(), `INSERT INTO pricing_rates(user_id,provider,model,effective_from,input_micros_per_million,output_micros_per_million,cache_read_micros_per_million,cache_write_micros_per_million,reasoning_micros_per_million,currency,source_url) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11) ON CONFLICT(user_id,provider,model,effective_from) DO UPDATE SET input_micros_per_million=EXCLUDED.input_micros_per_million,output_micros_per_million=EXCLUDED.output_micros_per_million,cache_read_micros_per_million=EXCLUDED.cache_read_micros_per_million,cache_write_micros_per_million=EXCLUDED.cache_write_micros_per_million,reasoning_micros_per_million=EXCLUDED.reasoning_micros_per_million,currency=EXCLUDED.currency,source_url=EXCLUDED.source_url RETURNING id`, currentIdentity(c).User.ID, input.Provider, input.Model, effective, input.InputMicros, input.OutputMicros, input.CacheReadMicros, input.CacheWriteMicros, input.ReasoningMicros, strings.ToUpper(input.Currency), input.SourceURL).Scan(&id)
	if err != nil {
		respondError(c, http.StatusInternalServerError, "database_error", "Unable to save pricing rate")
		return
	}
	c.JSON(http.StatusCreated, gin.H{"id": id})
}

func (s *Server) listPricing(c *gin.Context) {
	rows, err := s.store.Pool.Query(c.Request.Context(), `SELECT id,provider,model,effective_from,input_micros_per_million,output_micros_per_million,cache_read_micros_per_million,cache_write_micros_per_million,reasoning_micros_per_million,currency,source_url FROM pricing_rates WHERE user_id=$1 ORDER BY provider,model,effective_from DESC`, currentIdentity(c).User.ID)
	if err != nil {
		respondError(c, http.StatusInternalServerError, "database_error", "Unable to load pricing")
		return
	}
	defer rows.Close()
	items := []gin.H{}
	for rows.Next() {
		var id, provider, model, currency, source string
		var effective time.Time
		var input, output, read, write, reasoning *int64
		if err := rows.Scan(&id, &provider, &model, &effective, &input, &output, &read, &write, &reasoning, &currency, &source); err == nil {
			items = append(items, gin.H{"id": id, "provider": provider, "model": model, "effective_from": effective.Format("2006-01-02"), "input_micros_per_million": input, "output_micros_per_million": output, "cache_read_micros_per_million": read, "cache_write_micros_per_million": write, "reasoning_micros_per_million": reasoning, "currency": currency, "source_url": source})
		}
	}
	if s.rowsFailed(c, rows) {
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "unit": "micro-USD per one million tokens", "missing_price_behavior": "Unavailable, never zero"})
}

func (s *Server) deletePricing(c *gin.Context) {
	if !isValidUUID(c.Param("id")) {
		respondError(c, http.StatusNotFound, "not_found", "Pricing rate not found")
		return
	}
	result, err := s.store.Pool.Exec(c.Request.Context(), `DELETE FROM pricing_rates WHERE id=$1 AND user_id=$2`, c.Param("id"), currentIdentity(c).User.ID)
	if err != nil || result.RowsAffected() == 0 {
		respondError(c, http.StatusNotFound, "not_found", "Pricing rate not found")
		return
	}
	c.Status(http.StatusNoContent)
}

func (s *Server) createQuota(c *gin.Context) {
	var input struct {
		SubscriptionID string     `json:"subscription_id" binding:"required,uuid"`
		WindowType     string     `json:"window_type" binding:"required,max=60"`
		PercentUsed    *float64   `json:"percent_used"`
		ResetAt        *time.Time `json:"reset_at"`
		ObservedAt     time.Time  `json:"observed_at" binding:"required"`
		Notes          string     `json:"notes" binding:"max=500"`
	}
	if err := decodeStrict(c, &input, 64<<10); err != nil || input.PercentUsed == nil || *input.PercentUsed < 0 || *input.PercentUsed > 100 || input.ObservedAt.After(time.Now().Add(5*time.Minute)) {
		respondError(c, http.StatusBadRequest, "validation_error", "A subscription, observation time and percentage between 0 and 100 are required")
		return
	}
	result, err := s.store.Pool.Exec(c.Request.Context(), `INSERT INTO quota_snapshots(user_id,subscription_id,window_type,percent_used,reset_at,observed_at,notes) SELECT $1,id,$2,$3,$4,$5,$6 FROM subscriptions WHERE id=$7 AND user_id=$1`, currentIdentity(c).User.ID, input.WindowType, input.PercentUsed, input.ResetAt, input.ObservedAt, input.Notes, input.SubscriptionID)
	if err != nil || result.RowsAffected() == 0 {
		respondError(c, http.StatusNotFound, "not_found", "Subscription not found")
		return
	}
	c.JSON(http.StatusCreated, gin.H{"created": true, "data_quality": "manual"})
}

func (s *Server) listQuotas(c *gin.Context) {
	rows, err := s.store.Pool.Query(c.Request.Context(), `SELECT q.id,q.subscription_id,s.provider,s.plan_name,q.window_type,q.percent_used,q.reset_at,q.observed_at,q.notes,q.data_quality FROM quota_snapshots q JOIN subscriptions s ON s.id=q.subscription_id WHERE q.user_id=$1 ORDER BY q.observed_at DESC LIMIT 1000`, currentIdentity(c).User.ID)
	if err != nil {
		respondError(c, http.StatusInternalServerError, "database_error", "Unable to load quota snapshots")
		return
	}
	defer rows.Close()
	items := []gin.H{}
	for rows.Next() {
		var id, subscriptionID, provider, plan, window, notes, quality string
		var percent float64
		var reset *time.Time
		var observed time.Time
		if err := rows.Scan(&id, &subscriptionID, &provider, &plan, &window, &percent, &reset, &observed, &notes, &quality); err == nil {
			items = append(items, gin.H{"id": id, "subscription_id": subscriptionID, "provider": provider, "plan_name": plan, "window_type": window, "percent_used": percent, "percent_remaining": 100 - percent, "reset_at": reset, "observed_at": observed, "notes": notes, "data_quality": quality})
		}
	}
	if s.rowsFailed(c, rows) {
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "projection_note": "Manual rounded percentages cannot reveal hidden token allowances. Projections, when shown, are conditional extrapolations rather than official forecasts."})
}

func (s *Server) subscriptionAnalytics(c *gin.Context) {
	rangeValue, ok := parseDateRange(c)
	if !ok {
		return
	}
	identity := currentIdentity(c)
	tz := userTimezone(identity.User.Timezone)
	cte := combinedUsageSQL(tz)
	filters, args := analyticsFilters(c, identity.User.ID, rangeValue)
	apiCost, priced, unpriced, err := s.calculateAPICost(c, tz, filters, args)
	if err != nil {
		respondError(c, http.StatusInternalServerError, "cost_failed", "Unable to calculate API-equivalent cost")
		return
	}
	var tokens, dailySessions *int64
	if err := s.store.Pool.QueryRow(c.Request.Context(), cte+`SELECT sum(CASE WHEN input_tokens IS NOT NULL OR output_tokens IS NOT NULL OR cache_read_tokens IS NOT NULL OR cache_write_tokens IS NOT NULL THEN coalesce(input_tokens,0)+coalesce(output_tokens,0)+coalesce(cache_read_tokens,0)+coalesce(cache_write_tokens,0) END),sum(sessions) FROM combined WHERE 1=1`+filters, args...).Scan(&tokens, &dailySessions); err != nil {
		respondError(c, http.StatusInternalServerError, "analytics_failed", "Unable to calculate subscription efficiency")
		return
	}
	var observedSessionsCount int64
	_ = s.store.Pool.QueryRow(c.Request.Context(), `SELECT count(DISTINCT source||':'||external_id) FROM agent_sessions WHERE user_id=$1 AND (started_at BETWEEN $2 AND $3 OR last_event_at BETWEEN $2 AND $3)`, identity.User.ID, rangeValue.From, rangeValue.To).Scan(&observedSessionsCount)
	var sessions *int64
	if observedSessionsCount > 0 {
		sessions = &observedSessionsCount
	} else if dailySessions != nil && *dailySessions > 0 {
		sessions = dailySessions
	}
	rows, err := s.store.Pool.Query(c.Request.Context(), `SELECT id,provider,plan_name,price_minor,currency,billing_cycle FROM subscriptions WHERE user_id=$1 AND active ORDER BY provider`, identity.User.ID)
	if err != nil {
		respondError(c, http.StatusInternalServerError, "database_error", "Unable to calculate subscriptions")
		return
	}
	defer rows.Close()
	items := []gin.H{}
	for rows.Next() {
		var id, provider, plan, currency, cycle string
		var price int64
		if err := rows.Scan(&id, &provider, &plan, &price, &currency, &cycle); err == nil {
			monthly := price
			if cycle == "yearly" {
				monthly /= 12
			}
			var costPerSession, costPerMillion *int64
			if sessions != nil && *sessions > 0 {
				value := monthly / *sessions
				costPerSession = &value
			}
			if tokens != nil && *tokens > 0 {
				num := new(big.Int).Mul(big.NewInt(monthly), big.NewInt(1_000_000))
				quot := new(big.Int).Quo(num, big.NewInt(*tokens))
				if quot.IsInt64() {
					value := quot.Int64()
					costPerMillion = &value
				}
			}
			items = append(items, gin.H{"id": id, "provider": provider, "plan_name": plan, "monthly_minor": monthly, "annualized_minor": monthly * 12, "currency": currency, "cost_per_observed_session_minor": costPerSession, "cost_per_million_observed_tokens_minor": costPerMillion, "coverage": "Observed usage across all providers; provider allocation requires matching provider identifiers and is not implied here"})
		}
	}
	if s.rowsFailed(c, rows) {
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "api_equivalent_cost_micros": apiCost, "priced_observations": priced, "unpriced_observations": unpriced, "observed_tokens": tokens, "observed_sessions": sessions, "methodology": gin.H{"api_equivalent": "Effective-dated public or manually entered API prices applied to observed token categories using integer micro-USD", "not_actual_spend": true, "not_savings": true, "shared_plan_note": "Per-model subscription billing is not inferred for shared plans"}})
}

func (s *Server) calculateAPICost(c *gin.Context, tz, filters string, args []any) (*int64, int, int, error) {
	day := `(combined.observed_at AT TIME ZONE '` + userTimezone(tz) + `')::date`
	query := combinedUsageSQL(tz) + `SELECT ` + day + `,coalesce(provider,''),coalesce(model,''),sum(input_tokens),sum(output_tokens),sum(cache_read_tokens),sum(cache_write_tokens),sum(reasoning_tokens),r.input_micros_per_million,r.output_micros_per_million,r.cache_read_micros_per_million,r.cache_write_micros_per_million,r.reasoning_micros_per_million FROM combined LEFT JOIN LATERAL (SELECT input_micros_per_million,output_micros_per_million,cache_read_micros_per_million,cache_write_micros_per_million,reasoning_micros_per_million FROM pricing_rates p WHERE p.user_id=$1 AND p.provider=combined.provider AND p.model=combined.model AND p.effective_from<=` + day + ` ORDER BY p.effective_from DESC LIMIT 1) r ON true WHERE 1=1` + filters + ` GROUP BY 1,provider,model,r.input_micros_per_million,r.output_micros_per_million,r.cache_read_micros_per_million,r.cache_write_micros_per_million,r.reasoning_micros_per_million`
	rows, err := s.store.Pool.Query(c.Request.Context(), query, args...)
	if err != nil {
		return nil, 0, 0, err
	}
	defer rows.Close()
	var total int64
	known := false
	priced, unpriced := 0, 0
	for rows.Next() {
		var day time.Time
		var provider, model string
		var input, output, read, write, reasoning, inputRate, outputRate, readRate, writeRate, reasoningRate *int64
		if err := rows.Scan(&day, &provider, &model, &input, &output, &read, &write, &reasoning, &inputRate, &outputRate, &readRate, &writeRate, &reasoningRate); err != nil {
			return nil, priced, unpriced, err
		}
		event := telemetry.Event{InputTokens: input, OutputTokens: output, CacheReadTokens: read, CacheWriteTokens: write, ReasoningTokens: reasoning}
		cost, err := telemetry.CostMicros(event, telemetry.Rate{InputPerMillion: inputRate, OutputPerMillion: outputRate, CacheReadPerMillion: readRate, CacheWritePerMillion: writeRate, ReasoningPerMillion: reasoningRate})
		if err != nil {
			unpriced++
			continue
		}
		if cost == nil {
			continue
		}
		total += *cost
		known = true
		priced++
	}
	if !known {
		return nil, priced, unpriced, rows.Err()
	}
	return &total, priced, unpriced, rows.Err()
}

func validHTTPURL(raw string) bool {
	if raw == "" {
		return true
	}
	if strings.ContainsAny(raw, "\r\n\x00") {
		return false
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		return false
	}
	return (parsed.Scheme == "http" || parsed.Scheme == "https") && parsed.Host != ""
}

func validCurrency(value string) bool {
	if len(value) != 3 {
		return false
	}
	for _, char := range value {
		if (char < 'A' || char > 'Z') && (char < 'a' || char > 'z') {
			return false
		}
	}
	return true
}

func dateString(value *time.Time) any {
	if value == nil {
		return nil
	}
	return value.Format("2006-01-02")
}
