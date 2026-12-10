package api

import (
	"context"
	"net/http"
	"time"

	"github.com/Alexandru2984/agentbench/internal/adapters"
	"github.com/gin-gonic/gin"
)

func (s *Server) refreshOpenCodeGoQuota(c *gin.Context) {
	if s.cfg.OpenCodeGoAPIKey == "" {
		respondError(c, http.StatusServiceUnavailable, "configuration_required", "Set AGENTBENCH_OPENCODE_GO_API_KEY to an explicitly created OpenCode Go key with Usage:Read permission; existing OpenCode session credentials are never reused")
		return
	}
	var input struct {
		SubscriptionID string `json:"subscription_id" binding:"required,uuid"`
	}
	if err := decodeStrict(c, &input, 16<<10); err != nil {
		respondError(c, http.StatusBadRequest, "validation_error", "A subscription is required")
		return
	}
	identity := currentIdentity(c)
	var provider, plan string
	if err := s.store.Pool.QueryRow(c.Request.Context(), `SELECT provider,plan_name FROM subscriptions WHERE id=$1 AND user_id=$2`, input.SubscriptionID, identity.User.ID).Scan(&provider, &plan); err != nil {
		respondError(c, http.StatusNotFound, "not_found", "Subscription not found")
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
	defer cancel()
	client := &http.Client{Timeout: 10 * time.Second}
	usage, err := adapters.FetchOpenCodeGoUsage(ctx, client, s.cfg.OpenCodeGoAPIKey)
	if err != nil {
		s.logger.Warn("OpenCode Go quota refresh failed", "error", err)
		respondError(c, http.StatusBadGateway, "provider_unavailable", "The official OpenCode Go usage endpoint could not be read")
		return
	}
	observed := time.Now().UTC()
	tx, err := s.store.Pool.Begin(c.Request.Context())
	if err != nil {
		respondError(c, http.StatusInternalServerError, "database_error", "Unable to save official quota snapshots")
		return
	}
	defer func() { _ = tx.Rollback(c.Request.Context()) }()
	for _, snapshot := range []struct {
		window string
		meter  adapters.OpenCodeGoMeter
	}{{"five_hour", usage.Usage.Rolling}, {"weekly", usage.Usage.Weekly}, {"monthly", usage.Usage.Monthly}} {
		if _, err := tx.Exec(c.Request.Context(), `INSERT INTO quota_snapshots(user_id,subscription_id,window_type,percent_used,reset_at,observed_at,data_quality) VALUES($1,$2,$3,$4,$5,$6,'provider_reported')`, identity.User.ID, input.SubscriptionID, snapshot.window, snapshot.meter.Percent, snapshot.meter.ResetsAt, observed); err != nil {
			respondError(c, http.StatusInternalServerError, "database_error", "Unable to save official quota snapshots")
			return
		}
	}
	if err := tx.Commit(c.Request.Context()); err != nil {
		respondError(c, http.StatusInternalServerError, "database_error", "Unable to commit official quota snapshots")
		return
	}
	c.JSON(http.StatusOK, gin.H{"imported": 3, "observed_at": observed, "provider": provider, "plan_name": plan, "data_quality": "provider_reported", "source": "official OpenCode Go usage endpoint"})
}
