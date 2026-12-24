package auth

import (
	"context"
	"crypto/sha256"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"
)

func (s *Service) CreatePasswordReset(ctx context.Context, email string) (string, string, error) {
	var userID string
	err := s.db.QueryRow(ctx, `SELECT id FROM users WHERE lower(email)=lower($1) AND active`, strings.TrimSpace(email)).Scan(&userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", nil
	}
	if err != nil {
		return "", "", err
	}
	token, err := randomToken(32)
	if err != nil {
		return "", "", err
	}
	hash := sha256.Sum256([]byte(token))
	if _, err := s.db.Exec(ctx, `DELETE FROM password_resets WHERE user_id=$1 AND (used_at IS NOT NULL OR expires_at<now())`, userID); err != nil {
		return "", "", err
	}
	if _, err := s.db.Exec(ctx, `INSERT INTO password_resets(user_id,token_hash,expires_at) VALUES($1,$2,now()+interval '30 minutes')`, userID, hash[:]); err != nil {
		return "", "", err
	}
	_, _ = s.db.Exec(ctx, `INSERT INTO security_events(user_id,event_type) VALUES($1,'password_reset_requested')`, userID)
	return userID, token, nil
}

func (s *Service) ResetPassword(ctx context.Context, token, newPassword string) error {
	_, err := s.ResetPasswordWithUser(ctx, token, newPassword)
	return err
}

func (s *Service) ResetPasswordWithUser(ctx context.Context, token, newPassword string) (string, error) {
	if len(token) < 32 || len(token) > 128 {
		return "", ErrInvalidCredentials
	}
	newHash, err := hashPassword(ctx, newPassword)
	if err != nil {
		return "", err
	}
	tokenHash := sha256.Sum256([]byte(token))
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var userID string
	if err := tx.QueryRow(ctx, `SELECT user_id FROM password_resets WHERE token_hash=$1 AND used_at IS NULL AND expires_at>now() FOR UPDATE`, tokenHash[:]).Scan(&userID); err != nil {
		return "", ErrInvalidCredentials
	}
	if _, err := tx.Exec(ctx, `UPDATE users SET password_hash=$1,updated_at=now() WHERE id=$2`, newHash, userID); err != nil {
		return "", err
	}
	if _, err := tx.Exec(ctx, `UPDATE password_resets SET used_at=now() WHERE token_hash=$1`, tokenHash[:]); err != nil {
		return "", err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM auth_sessions WHERE user_id=$1`, userID); err != nil {
		return "", err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM password_resets WHERE user_id=$1`, userID); err != nil {
		return "", err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO security_events(user_id,event_type) VALUES($1,'password_reset_completed')`, userID); err != nil {
		return "", err
	}
	if err := tx.Commit(ctx); err != nil {
		return "", err
	}
	return userID, nil
}
