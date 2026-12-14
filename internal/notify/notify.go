package notify

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Service struct {
	db     *pgxpool.Pool
	apiKey string
	from   string
	client *http.Client
}

func New(db *pgxpool.Pool, apiKey, from string) *Service {
	return &Service{db: db, apiKey: apiKey, from: from, client: &http.Client{Timeout: 10 * time.Second}}
}

func (s *Service) Notify(ctx context.Context, userID, dedupKey, severity, title, message string, cooldown time.Duration) error {
	var recentlySent bool
	if err := s.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM notifications WHERE user_id=$1 AND dedup_key=$2 AND created_at>now()-make_interval(secs => $3::double precision))`, userID, dedupKey, cooldown.Seconds()).Scan(&recentlySent); err != nil {
		return err
	}
	if recentlySent {
		return nil
	}
	var notificationID string
	if err := s.db.QueryRow(ctx, `INSERT INTO notifications(user_id,severity,title,message,dedup_key) VALUES($1,$2,$3,$4,$5) RETURNING id`, userID, severity, title, message, dedupKey).Scan(&notificationID); err != nil {
		return err
	}
	var email string
	var enabled bool
	if err := s.db.QueryRow(ctx, `SELECT u.email,COALESCE(s.email_enabled,false) FROM users u LEFT JOIN settings s ON s.user_id=u.id WHERE u.id=$1`, userID).Scan(&email, &enabled); err != nil {
		return err
	}
	if !enabled || s.apiKey == "" {
		return nil
	}
	return s.sendEmail(ctx, email, title, message)
}

func (s *Service) SendPasswordReset(ctx context.Context, recipient, resetURL string) error {
	if s.apiKey == "" {
		return fmt.Errorf("Resend is not configured")
	}
	return s.sendEmail(ctx, recipient, "AgentBench password reset", "A password reset was requested for your AgentBench account. Use this one-time link within 30 minutes:\n\n"+resetURL+"\n\nIf you did not request it, you can ignore this email.")
}

func (s *Service) sendEmail(ctx context.Context, recipient, subject, message string) error {
	payload, err := json.Marshal(map[string]any{"from": s.from, "to": []string{recipient}, "subject": subject, "text": message + "\n\nThis is an observed AgentBench notification, not a provider quota forecast."})
	if err != nil {
		return err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.resend.com/emails", bytes.NewReader(payload))
	if err != nil {
		return err
	}
	request.Header.Set("Authorization", "Bearer "+s.apiKey)
	request.Header.Set("Content-Type", "application/json")
	response, err := s.client.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 64<<10))
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return fmt.Errorf("Resend returned status %d", response.StatusCode)
	}
	return nil
}
