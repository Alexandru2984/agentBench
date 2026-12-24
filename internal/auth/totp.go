package auth

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

var (
	ErrTwoFactorRequired    = errors.New("two-factor code required")
	ErrTwoFactorInvalid     = errors.New("two-factor code is invalid")
	ErrTwoFactorUnavailable = errors.New("two-factor authentication is unavailable")
	ErrTwoFactorState       = errors.New("two-factor authentication is not in the expected state")
)

const (
	totpPeriod        = 30
	totpSecretBytes   = 20
	recoveryCodeCount = 10
)

var base32Plain = base32.StdEncoding.WithPadding(base32.NoPadding)

type TwoFactorStatus struct {
	Available     bool       `json:"available"`
	Enabled       bool       `json:"enabled"`
	EnabledAt     *time.Time `json:"enabled_at"`
	RecoveryCodes int        `json:"recovery_codes_remaining"`
}

// totpAt implements RFC 6238 with the parameters every authenticator app
// supports: HMAC-SHA-1, 30-second steps and 6 digits.
func totpAt(secret []byte, step int64) string {
	var counter [8]byte
	binary.BigEndian.PutUint64(counter[:], uint64(step))
	mac := hmac.New(sha1.New, secret)
	mac.Write(counter[:])
	sum := mac.Sum(nil)
	offset := sum[len(sum)-1] & 0x0f
	value := binary.BigEndian.Uint32(sum[offset:offset+4]) & 0x7fffffff
	return fmt.Sprintf("%06d", value%1_000_000)
}

// matchTOTP accepts one step of clock drift in either direction and returns the
// matching step so that the caller can refuse to accept it twice.
func matchTOTP(secret []byte, code string, now time.Time) (int64, bool) {
	current := now.Unix() / totpPeriod
	for _, step := range []int64{current, current - 1, current + 1} {
		if subtle.ConstantTimeCompare([]byte(totpAt(secret, step)), []byte(code)) == 1 {
			return step, true
		}
	}
	return 0, false
}

func normalizeCode(code string) string {
	return strings.ToUpper(strings.NewReplacer(" ", "", "-", "").Replace(code))
}

func totpBinding(userID string) string { return "totp:" + userID }

func recoveryHash(userID, code string) []byte {
	sum := sha256.Sum256([]byte("recovery:" + userID + ":" + code))
	return sum[:]
}

func (s *Service) TwoFactorStatus(ctx context.Context, userID string) (TwoFactorStatus, error) {
	status := TwoFactorStatus{Available: s.secrets.Available()}
	err := s.db.QueryRow(ctx, `SELECT enabled_at FROM user_totp WHERE user_id=$1`, userID).Scan(&status.EnabledAt)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return status, err
	}
	status.Enabled = status.EnabledAt != nil
	err = s.db.QueryRow(ctx, `SELECT count(*) FROM user_recovery_codes WHERE user_id=$1 AND used_at IS NULL`, userID).Scan(&status.RecoveryCodes)
	return status, err
}

// BeginTwoFactor stores a new unconfirmed seed. Sign-in does not ask for codes
// until EnableTwoFactor proves that the authenticator works.
func (s *Service) BeginTwoFactor(ctx context.Context, userID, email string) (string, string, error) {
	if !s.secrets.Available() {
		return "", "", ErrTwoFactorUnavailable
	}
	secret := make([]byte, totpSecretBytes)
	if _, err := rand.Read(secret); err != nil {
		return "", "", err
	}
	encoded := base32Plain.EncodeToString(secret)
	sealed, err := s.secrets.Seal(encoded, totpBinding(userID))
	if err != nil {
		return "", "", err
	}
	result, err := s.db.Exec(ctx, `INSERT INTO user_totp(user_id,secret_ciphertext) VALUES($1,$2) ON CONFLICT(user_id) DO UPDATE SET secret_ciphertext=EXCLUDED.secret_ciphertext,last_step=0,created_at=now() WHERE user_totp.enabled_at IS NULL`, userID, sealed)
	if err != nil {
		return "", "", err
	}
	if result.RowsAffected() == 0 {
		return "", "", ErrTwoFactorState
	}
	query := url.Values{"secret": {encoded}, "issuer": {"AgentBench"}, "algorithm": {"SHA1"}, "digits": {"6"}, "period": {"30"}}
	uri := "otpauth://totp/" + url.PathEscape("AgentBench:"+email) + "?" + strings.ReplaceAll(query.Encode(), "+", "%20")
	return encoded, uri, nil
}

// EnableTwoFactor confirms the seed, ends every other session (they were opened
// with a password alone) and returns recovery codes that are shown only once.
func (s *Service) EnableTwoFactor(ctx context.Context, userID, sessionID, code string) ([]string, error) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := s.consumeTOTP(ctx, tx, userID, code, false); err != nil {
		return nil, err
	}
	codes, err := replaceRecoveryCodes(ctx, tx, userID)
	if err != nil {
		return nil, err
	}
	for _, statement := range []struct {
		query string
		args  []any
	}{
		{`UPDATE user_totp SET enabled_at=now() WHERE user_id=$1`, []any{userID}},
		{`DELETE FROM auth_sessions WHERE user_id=$1 AND id<>$2`, []any{userID, sessionID}},
		{`INSERT INTO security_events(user_id,event_type) VALUES($1,'two_factor_enabled')`, []any{userID}},
	} {
		if _, err := tx.Exec(ctx, statement.query, statement.args...); err != nil {
			return nil, err
		}
	}
	return codes, tx.Commit(ctx)
}

// VerifySecondFactor accepts a current TOTP code or an unused recovery code.
// It returns nil when the account has no second factor.
func (s *Service) VerifySecondFactor(ctx context.Context, userID, code string) error {
	var enabled bool
	if err := s.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM user_totp WHERE user_id=$1 AND enabled_at IS NOT NULL)`, userID).Scan(&enabled); err != nil {
		return err
	}
	if !enabled {
		return nil
	}
	code = normalizeCode(code)
	if code == "" {
		return ErrTwoFactorRequired
	}
	if len(code) == 6 {
		return s.consumeTOTP(ctx, s.db, userID, code, true)
	}
	result, err := s.db.Exec(ctx, `UPDATE user_recovery_codes SET used_at=now() WHERE user_id=$1 AND code_hash=$2 AND used_at IS NULL`, userID, recoveryHash(userID, code))
	if err != nil {
		return err
	}
	if result.RowsAffected() == 0 {
		return ErrTwoFactorInvalid
	}
	_, _ = s.db.Exec(ctx, `INSERT INTO security_events(user_id,event_type) VALUES($1,'recovery_code_used')`, userID)
	return nil
}

func (s *Service) consumeTOTP(ctx context.Context, db querier, userID, code string, enabled bool) error {
	var sealed []byte
	err := db.QueryRow(ctx, `SELECT secret_ciphertext FROM user_totp WHERE user_id=$1 AND (enabled_at IS NOT NULL)=$2`, userID, enabled).Scan(&sealed)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrTwoFactorState
	}
	if err != nil {
		return err
	}
	encoded, err := s.secrets.Open(sealed, totpBinding(userID))
	if err != nil {
		// Never fall back to password-only access when the key is missing or wrong.
		return ErrTwoFactorUnavailable
	}
	secret, err := base32Plain.DecodeString(encoded)
	if err != nil {
		return ErrTwoFactorUnavailable
	}
	step, ok := matchTOTP(secret, normalizeCode(code), time.Now())
	if !ok {
		return ErrTwoFactorInvalid
	}
	// The conditional update makes each code single-use, even under concurrency.
	result, err := db.Exec(ctx, `UPDATE user_totp SET last_step=$2 WHERE user_id=$1 AND last_step<$2`, userID, step)
	if err != nil {
		return err
	}
	if result.RowsAffected() == 0 {
		return ErrTwoFactorInvalid
	}
	return nil
}

// DisableTwoFactor removes the second factor. The caller verifies the user (or
// the owner performing an audited reset) first.
func (s *Service) DisableTwoFactor(ctx context.Context, userID, eventType string) (bool, error) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	result, err := tx.Exec(ctx, `DELETE FROM user_totp WHERE user_id=$1`, userID)
	if err != nil {
		return false, err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM user_recovery_codes WHERE user_id=$1`, userID); err != nil {
		return false, err
	}
	if result.RowsAffected() > 0 {
		if _, err := tx.Exec(ctx, `INSERT INTO security_events(user_id,event_type) VALUES($1,$2)`, userID, eventType); err != nil {
			return false, err
		}
	}
	return result.RowsAffected() > 0, tx.Commit(ctx)
}

func (s *Service) RegenerateRecoveryCodes(ctx context.Context, userID string) ([]string, error) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	codes, err := replaceRecoveryCodes(ctx, tx, userID)
	if err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO security_events(user_id,event_type) VALUES($1,'recovery_codes_regenerated')`, userID); err != nil {
		return nil, err
	}
	return codes, tx.Commit(ctx)
}

func replaceRecoveryCodes(ctx context.Context, tx pgx.Tx, userID string) ([]string, error) {
	if _, err := tx.Exec(ctx, `DELETE FROM user_recovery_codes WHERE user_id=$1`, userID); err != nil {
		return nil, err
	}
	codes := make([]string, 0, recoveryCodeCount)
	for range recoveryCodeCount {
		// 80 random bits: a leaked hash cannot be reversed by guessing.
		raw := make([]byte, 10)
		if _, err := rand.Read(raw); err != nil {
			return nil, err
		}
		code := base32Plain.EncodeToString(raw)
		if _, err := tx.Exec(ctx, `INSERT INTO user_recovery_codes(user_id,code_hash) VALUES($1,$2)`, userID, recoveryHash(userID, code)); err != nil {
			return nil, err
		}
		codes = append(codes, code[:4]+"-"+code[4:8]+"-"+code[8:12]+"-"+code[12:])
	}
	return codes, nil
}
