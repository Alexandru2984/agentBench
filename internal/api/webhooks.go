package api

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net/http"
	"time"

	"github.com/Alexandru2984/agentbench/internal/webhook"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
)

const (
	maxWebhooksPerUser      = 5
	maxDeliveryAttempts     = 6
	webhookFailuresToPause  = 12
	webhookDispatchInterval = 15 * time.Second
	webhookBatch            = 20
)

type webhookSender interface {
	Send(ctx context.Context, kind webhook.Kind, destination, secret string, message webhook.Message) (int, error)
}

func webhookBinding(userID, field string) string { return "webhook-" + field + ":" + userID }

func (s *Server) listWebhooks(c *gin.Context) {
	rows, err := s.store.Pool.Query(c.Request.Context(), `SELECT id,name,kind,url_hint,min_severity,enabled,consecutive_failures,last_error,last_success_at,created_at FROM webhooks WHERE user_id=$1 ORDER BY created_at`, currentIdentity(c).User.ID)
	if err != nil {
		respondError(c, http.StatusInternalServerError, "database_error", "Unable to load webhooks")
		return
	}
	defer rows.Close()
	items := []gin.H{}
	for rows.Next() {
		var id, name, kind, hint, severity, lastError string
		var enabled bool
		var failures int
		var lastSuccess *time.Time
		var created time.Time
		if rows.Scan(&id, &name, &kind, &hint, &severity, &enabled, &failures, &lastError, &lastSuccess, &created) == nil {
			items = append(items, gin.H{"id": id, "name": name, "kind": kind, "url_hint": hint, "min_severity": severity, "enabled": enabled, "consecutive_failures": failures, "last_error": lastError, "last_success_at": lastSuccess, "created_at": created})
		}
	}
	if s.rowsFailed(c, rows) {
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "available": s.secrets.Available(), "limit": maxWebhooksPerUser})
}

func (s *Server) createWebhook(c *gin.Context) {
	var input struct {
		Name        string `json:"name" binding:"required,min=1,max=80"`
		Kind        string `json:"kind" binding:"required,oneof=discord slack generic"`
		URL         string `json:"url" binding:"required,max=1024"`
		MinSeverity string `json:"min_severity" binding:"required,oneof=info warning critical"`
	}
	if err := decodeStrict(c, &input, 16<<10); err != nil {
		respondError(c, http.StatusBadRequest, "validation_error", "A name, kind, address and minimum severity are required")
		return
	}
	if !s.secrets.Available() {
		respondError(c, http.StatusServiceUnavailable, "encryption_unavailable", "Webhooks need AGENTBENCH_ENCRYPTION_KEY on the server")
		return
	}
	parsed, err := webhook.ValidateURL(webhook.Kind(input.Kind), input.URL)
	if err != nil {
		respondError(c, http.StatusBadRequest, "invalid_webhook_url", "Webhook address refused: "+err.Error())
		return
	}
	userID := currentIdentity(c).User.ID
	random := make([]byte, 32)
	if _, err := rand.Read(random); err != nil {
		respondError(c, http.StatusInternalServerError, "webhook_failed", "Unable to create the webhook")
		return
	}
	secret := "whsec_" + hex.EncodeToString(random)
	sealedURL, urlErr := s.secrets.Seal(parsed.String(), webhookBinding(userID, "url"))
	sealedSecret, secretErr := s.secrets.Seal(secret, webhookBinding(userID, "secret"))
	if urlErr != nil || secretErr != nil {
		respondError(c, http.StatusInternalServerError, "webhook_failed", "Unable to protect the webhook address")
		return
	}
	var id string
	// Locking the user row makes the per-user limit hold under concurrent requests.
	err = pgx.BeginFunc(c.Request.Context(), s.store.Pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(c.Request.Context(), `SELECT 1 FROM users WHERE id=$1 FOR UPDATE`, userID); err != nil {
			return err
		}
		return tx.QueryRow(c.Request.Context(), `INSERT INTO webhooks(user_id,name,kind,url_ciphertext,url_hint,secret_ciphertext,min_severity) SELECT $1,$2,$3,$4,$5,$6,$7 WHERE (SELECT count(*) FROM webhooks WHERE user_id=$1)<$8 RETURNING id`, userID, input.Name, input.Kind, sealedURL, webhook.Hint(parsed), sealedSecret, input.MinSeverity, maxWebhooksPerUser).Scan(&id)
	})
	if err == pgx.ErrNoRows {
		respondError(c, http.StatusConflict, "webhook_limit", fmt.Sprintf("Up to %d webhooks are allowed", maxWebhooksPerUser))
		return
	}
	if err != nil {
		respondError(c, http.StatusInternalServerError, "webhook_failed", "Unable to create the webhook")
		return
	}
	_, _ = s.store.Pool.Exec(c.Request.Context(), `INSERT INTO security_events(user_id,event_type,detail) VALUES($1,'webhook_created',$2)`, userID, webhook.Hint(parsed))
	response := gin.H{"id": id, "url_hint": webhook.Hint(parsed)}
	if input.Kind == string(webhook.Generic) {
		response["signing_secret"] = secret
	}
	c.JSON(http.StatusCreated, response)
}

func (s *Server) updateWebhook(c *gin.Context) {
	var input struct {
		MinSeverity string `json:"min_severity" binding:"required,oneof=info warning critical"`
		Enabled     bool   `json:"enabled"`
	}
	if err := decodeStrict(c, &input, 16<<10); err != nil || !isValidUUID(c.Param("id")) {
		respondError(c, http.StatusBadRequest, "validation_error", "A valid webhook and minimum severity are required")
		return
	}
	result, err := s.store.Pool.Exec(c.Request.Context(), `UPDATE webhooks SET min_severity=$3,enabled=$4,active_since=CASE WHEN $4 AND NOT enabled THEN now() ELSE active_since END,consecutive_failures=CASE WHEN $4 AND NOT enabled THEN 0 ELSE consecutive_failures END WHERE id=$1 AND user_id=$2`, c.Param("id"), currentIdentity(c).User.ID, input.MinSeverity, input.Enabled)
	if err != nil {
		respondError(c, http.StatusInternalServerError, "database_error", "Unable to update the webhook")
		return
	}
	if result.RowsAffected() == 0 {
		respondError(c, http.StatusNotFound, "not_found", "Webhook not found")
		return
	}
	c.Status(http.StatusNoContent)
}

func (s *Server) deleteWebhook(c *gin.Context) {
	if !isValidUUID(c.Param("id")) {
		respondError(c, http.StatusNotFound, "not_found", "Webhook not found")
		return
	}
	result, err := s.store.Pool.Exec(c.Request.Context(), `DELETE FROM webhooks WHERE id=$1 AND user_id=$2`, c.Param("id"), currentIdentity(c).User.ID)
	if err != nil || result.RowsAffected() == 0 {
		respondError(c, http.StatusNotFound, "not_found", "Webhook not found")
		return
	}
	c.Status(http.StatusNoContent)
}

func (s *Server) testWebhook(c *gin.Context) {
	userID := currentIdentity(c).User.ID
	if !isValidUUID(c.Param("id")) {
		respondError(c, http.StatusNotFound, "not_found", "Webhook not found")
		return
	}
	if !s.limiter.allow("webhook-test:"+userID, 6, 10*time.Minute) {
		respondError(c, http.StatusTooManyRequests, "rate_limited", "Too many test messages; try again later")
		return
	}
	var kind string
	var sealedURL, sealedSecret []byte
	if err := s.store.Pool.QueryRow(c.Request.Context(), `SELECT kind,url_ciphertext,secret_ciphertext FROM webhooks WHERE id=$1 AND user_id=$2`, c.Param("id"), userID).Scan(&kind, &sealedURL, &sealedSecret); err != nil {
		respondError(c, http.StatusNotFound, "not_found", "Webhook not found")
		return
	}
	err := s.sendWebhook(c.Request.Context(), userID, kind, sealedURL, sealedSecret, webhook.Message{ID: "test-" + shortHash(time.Now().String()), Type: "test", Severity: "info", Title: "AgentBench test message", Text: "This webhook works. Alerts at or above your chosen severity will arrive here.", CreatedAt: time.Now()})
	if err != nil {
		respondError(c, http.StatusBadGateway, "webhook_test_failed", "Test not delivered: "+err.Error())
		return
	}
	c.JSON(http.StatusOK, gin.H{"delivered": true})
}

func (s *Server) sendWebhook(ctx context.Context, userID, kind string, sealedURL, sealedSecret []byte, message webhook.Message) error {
	destination, err := s.secrets.Open(sealedURL, webhookBinding(userID, "url"))
	if err != nil {
		return err
	}
	secret, err := s.secrets.Open(sealedSecret, webhookBinding(userID, "secret"))
	if err != nil {
		return err
	}
	_, err = s.webhooks.Send(ctx, webhook.Kind(kind), destination, secret, message)
	return err
}

func (s *Server) webhookLoop(ctx context.Context) {
	if !s.secrets.Available() {
		return
	}
	ticker := time.NewTicker(webhookDispatchInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := s.dispatchWebhooks(ctx); err != nil && ctx.Err() == nil {
				s.logger.Error("webhook dispatch failed", "error", err)
			}
		}
	}
}

// dispatchWebhooks turns new notifications into deliveries and sends the ones
// that are due. The delivery row is leased before sending, so a crash causes a
// later retry rather than a lost message.
func (s *Server) dispatchWebhooks(ctx context.Context) error {
	if _, err := s.store.Pool.Exec(ctx, `INSERT INTO webhook_deliveries(webhook_id,notification_id)
SELECT w.id,n.id FROM webhooks w JOIN users u ON u.id=w.user_id AND u.active JOIN notifications n ON n.user_id=w.user_id AND n.created_at>=w.active_since AND n.created_at>now()-interval '1 day'
WHERE w.enabled AND array_position(ARRAY['info','warning','critical'],n.severity)>=array_position(ARRAY['info','warning','critical'],w.min_severity)
ON CONFLICT DO NOTHING`); err != nil {
		return err
	}
	rows, err := s.store.Pool.Query(ctx, `WITH due AS (
	SELECT d.webhook_id,d.notification_id FROM webhook_deliveries d JOIN webhooks w ON w.id=d.webhook_id WHERE d.status='pending' AND d.next_attempt_at<=now() AND w.enabled ORDER BY d.next_attempt_at LIMIT $1 FOR UPDATE OF d SKIP LOCKED
), leased AS (
	UPDATE webhook_deliveries d SET attempts=d.attempts+1,next_attempt_at=now()+interval '2 minutes' FROM due WHERE d.webhook_id=due.webhook_id AND d.notification_id=due.notification_id RETURNING d.webhook_id,d.notification_id,d.attempts
) SELECT l.webhook_id,l.attempts,w.user_id,w.name,w.kind,w.url_ciphertext,w.secret_ciphertext,n.id,n.severity,n.title,n.message,n.created_at FROM leased l JOIN webhooks w ON w.id=l.webhook_id JOIN notifications n ON n.id=l.notification_id ORDER BY n.created_at`, webhookBatch)
	if err != nil {
		return err
	}
	type delivery struct {
		webhookID, userID, name, kind string
		attempts                      int
		url, secret                   []byte
		message                       webhook.Message
	}
	deliveries, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (delivery, error) {
		item := delivery{message: webhook.Message{Type: "notification"}}
		err := row.Scan(&item.webhookID, &item.attempts, &item.userID, &item.name, &item.kind, &item.url, &item.secret, &item.message.ID, &item.message.Severity, &item.message.Title, &item.message.Text, &item.message.CreatedAt)
		return item, err
	})
	if err != nil {
		return err
	}
	for _, item := range deliveries {
		sendErr := s.sendWebhook(ctx, item.userID, item.kind, item.url, item.secret, item.message)
		if ctx.Err() != nil {
			return nil // The lease expires and the next process retries.
		}
		if sendErr == nil {
			_, err = s.store.Pool.Exec(ctx, `WITH done AS (UPDATE webhook_deliveries SET status='delivered' WHERE webhook_id=$1 AND notification_id=$2) UPDATE webhooks SET consecutive_failures=0,last_error='',last_success_at=now() WHERE id=$1`, item.webhookID, item.message.ID)
			if err != nil {
				return err
			}
			continue
		}
		status := "pending"
		if item.attempts >= maxDeliveryAttempts {
			status = "failed"
		}
		backoff := time.Duration(30<<(2*min(item.attempts-1, 4))) * time.Second
		var paused bool
		err = s.store.Pool.QueryRow(ctx, `WITH retry AS (UPDATE webhook_deliveries SET status=$3,next_attempt_at=now()+make_interval(secs => $4::double precision) WHERE webhook_id=$1 AND notification_id=$2) UPDATE webhooks SET consecutive_failures=consecutive_failures+1,last_error=$5,enabled=consecutive_failures+1<$6 WHERE id=$1 RETURNING NOT enabled`, item.webhookID, item.message.ID, status, backoff.Seconds(), sendErr.Error(), webhookFailuresToPause).Scan(&paused)
		if err != nil {
			return err
		}
		if paused {
			_ = s.notifier.Notify(ctx, item.userID, "webhook-paused:"+item.webhookID, "warning", "Webhook paused", fmt.Sprintf("%s failed %d times in a row and was paused. Fix the destination, then turn it on again in Settings.", item.name, webhookFailuresToPause), time.Hour)
		}
	}
	return nil
}
