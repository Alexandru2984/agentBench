package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Alexandru2984/agentbench/internal/secretbox"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/argon2"
)

const (
	SessionDuration = 7 * 24 * time.Hour
	CookieName      = "agentbench_session"
)

var ErrInvalidCredentials = errors.New("invalid credentials")

// Every Argon2id evaluation reserves 64 MiB. Bounding concurrency keeps a burst
// of sign-in attempts from exhausting the service memory limit.
const maxConcurrentHashes = 3

var hashSlots = make(chan struct{}, maxConcurrentHashes)

func withHashSlot(ctx context.Context, work func()) error {
	select {
	case hashSlots <- struct{}{}:
	case <-ctx.Done():
		return ctx.Err()
	}
	defer func() { <-hashSlots }()
	work()
	return nil
}

func hashPassword(ctx context.Context, password string) (string, error) {
	var hash string
	var hashErr error
	if err := withHashSlot(ctx, func() { hash, hashErr = HashPassword(password) }); err != nil {
		return "", err
	}
	return hash, hashErr
}

func verifyPassword(ctx context.Context, encoded, password string) (bool, error) {
	valid := false
	err := withHashSlot(ctx, func() { valid = VerifyPassword(encoded, password) })
	return valid, err
}

type User struct {
	ID       string `json:"id"`
	Email    string `json:"email"`
	Role     string `json:"role"`
	Locale   string `json:"locale"`
	Timezone string `json:"timezone"`
}

type Identity struct {
	User        User
	SessionID   string
	CSRFToken   string
	ExpiresAt   time.Time
	CollectorID string
	HostID      string
}

// RetentionDefaults seeds the settings row of every newly created account.
type RetentionDefaults struct {
	ResourceDays  int
	EventDays     int
	AggregateDays int
}

type Service struct {
	db        *pgxpool.Pool
	retention RetentionDefaults
	secrets   *secretbox.Box
}

// querier is satisfied by both the pool and a transaction.
type querier interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

func New(db *pgxpool.Pool, retention RetentionDefaults, secrets *secretbox.Box) *Service {
	if retention.ResourceDays <= 0 {
		retention.ResourceDays = 7
	}
	if retention.EventDays <= 0 {
		retention.EventDays = 90
	}
	if retention.AggregateDays <= 0 {
		retention.AggregateDays = 400
	}
	return &Service{db: db, retention: retention, secrets: secrets}
}

func (s *Service) createSettings(ctx context.Context, tx pgx.Tx, userID string) error {
	_, err := tx.Exec(ctx, `INSERT INTO settings(user_id,retention_resource_days,retention_event_days,retention_aggregate_days) VALUES($1,$2,$3,$4)`, userID, s.retention.ResourceDays, s.retention.EventDays, s.retention.AggregateDays)
	return err
}

func HashPassword(password string) (string, error) {
	if len(password) < 12 || len(password) > 1024 {
		return "", errors.New("password must contain between 12 and 1024 characters")
	}
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	key := argon2.IDKey([]byte(password), salt, 3, 64*1024, 2, 32)
	return fmt.Sprintf("$argon2id$v=19$m=65536,t=3,p=2$%s$%s", base64.RawStdEncoding.EncodeToString(salt), base64.RawStdEncoding.EncodeToString(key)), nil
}

func VerifyPassword(encoded, password string) bool {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[1] != "argon2id" || parts[2] != "v=19" || parts[3] != "m=65536,t=3,p=2" {
		return false
	}
	saltBytes, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil || len(saltBytes) != 16 {
		return false
	}
	expected, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil || len(expected) != 32 {
		return false
	}
	actual := argon2.IDKey([]byte(password), saltBytes, 3, 64*1024, 2, 32)
	return subtle.ConstantTimeCompare(actual, expected) == 1
}

// Bootstrap creates the first owner. The transaction-scoped advisory lock makes
// the "no users yet" check and the insert atomic across concurrent requests.
func (s *Service) Bootstrap(ctx context.Context, email, password string) (User, bool, error) {
	var exists bool
	if err := s.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM users)`).Scan(&exists); err != nil {
		return User{}, false, err
	}
	if exists {
		return User{}, false, nil
	}
	hash, err := hashPassword(ctx, password)
	if err != nil {
		return User{}, false, err
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return User{}, false, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('agentbench.bootstrap'))`); err != nil {
		return User{}, false, err
	}
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM users)`).Scan(&exists); err != nil {
		return User{}, false, err
	}
	if exists {
		return User{}, false, nil
	}
	var user User
	err = tx.QueryRow(ctx, `INSERT INTO users(email,password_hash,role) VALUES($1,$2,'owner') RETURNING id,email,role,locale,timezone`, strings.ToLower(strings.TrimSpace(email)), hash).Scan(&user.ID, &user.Email, &user.Role, &user.Locale, &user.Timezone)
	if err != nil {
		return User{}, false, err
	}
	if err := s.createSettings(ctx, tx, user.ID); err != nil {
		return User{}, false, err
	}
	return user, true, tx.Commit(ctx)
}

func (s *Service) Login(ctx context.Context, email, password string) (Identity, string, error) {
	return s.LoginWithMeta(ctx, email, password, "", "", "")
}

func (s *Service) LoginWithMeta(ctx context.Context, email, password, code, userAgent, ipPrefix string) (Identity, string, error) {
	var user User
	var hash string
	var active bool
	err := s.db.QueryRow(ctx, `SELECT id,email,password_hash,role,locale,timezone,active FROM users WHERE lower(email)=lower($1)`, strings.TrimSpace(email)).Scan(&user.ID, &user.Email, &hash, &user.Role, &user.Locale, &user.Timezone, &active)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			// A real Argon2 invocation keeps unknown-account timing comparable.
			if _, err := verifyPassword(ctx, "$argon2id$v=19$m=65536,t=3,p=2$MDEyMzQ1Njc4OWFiY2RlZg$AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA", password); err != nil {
				return Identity{}, "", err
			}
			return Identity{}, "", ErrInvalidCredentials
		}
		return Identity{}, "", err
	}
	// Always verify first so a disabled account is not distinguishable by timing.
	valid, err := verifyPassword(ctx, hash, password)
	if err != nil {
		return Identity{}, "", err
	}
	if !valid || !active {
		_, _ = s.db.Exec(ctx, `INSERT INTO security_events(user_id,event_type) VALUES($1,'login_failed')`, user.ID)
		return Identity{}, "", ErrInvalidCredentials
	}
	if err := s.VerifySecondFactor(ctx, user.ID, code); err != nil {
		if errors.Is(err, ErrTwoFactorInvalid) {
			_, _ = s.db.Exec(ctx, `INSERT INTO security_events(user_id,event_type) VALUES($1,'two_factor_failed')`, user.ID)
		}
		return Identity{}, "", err
	}
	return s.createSession(ctx, user, userAgent, ipPrefix)
}

func (s *Service) createSession(ctx context.Context, user User, userAgent, ipPrefix string) (Identity, string, error) {
	token, err := randomToken(32)
	if err != nil {
		return Identity{}, "", err
	}
	csrf, err := randomToken(32)
	if err != nil {
		return Identity{}, "", err
	}
	userAgent, ipPrefix = truncateUTF8(userAgent, 240), truncateUTF8(ipPrefix, 64)
	identity := Identity{User: user, CSRFToken: csrf, ExpiresAt: time.Now().Add(SessionDuration)}
	tokenHash := sha256.Sum256([]byte(token))
	csrfHash := sha256.Sum256([]byte(csrf))
	err = s.db.QueryRow(ctx, `INSERT INTO auth_sessions(user_id,token_hash,csrf_hash,expires_at,user_agent,ip_prefix) VALUES($1,$2,$3,$4,$5,$6) RETURNING id`, user.ID, tokenHash[:], csrfHash[:], identity.ExpiresAt, userAgent, ipPrefix).Scan(&identity.SessionID)
	if err != nil {
		return Identity{}, "", err
	}
	_, _ = s.db.Exec(ctx, `INSERT INTO security_events(user_id,event_type,detail) VALUES($1,'login_succeeded',$2)`, user.ID, ipPrefix)
	return identity, token, nil
}

type SessionInfo struct {
	ID         string    `json:"id"`
	UserAgent  string    `json:"user_agent"`
	IPPrefix   string    `json:"ip_prefix"`
	CreatedAt  time.Time `json:"created_at"`
	LastSeenAt time.Time `json:"last_seen_at"`
	ExpiresAt  time.Time `json:"expires_at"`
	Current    bool      `json:"current"`
}

func (s *Service) ListSessions(ctx context.Context, userID, currentSessionID string) ([]SessionInfo, error) {
	rows, err := s.db.Query(ctx, `SELECT id,user_agent,ip_prefix,created_at,last_seen_at,expires_at FROM auth_sessions WHERE user_id=$1 AND expires_at>now() ORDER BY last_seen_at DESC LIMIT 50`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []SessionInfo{}
	for rows.Next() {
		var item SessionInfo
		if err := rows.Scan(&item.ID, &item.UserAgent, &item.IPPrefix, &item.CreatedAt, &item.LastSeenAt, &item.ExpiresAt); err == nil {
			item.Current = item.ID == currentSessionID
			items = append(items, item)
		}
	}
	return items, rows.Err()
}

func (s *Service) RevokeSession(ctx context.Context, userID, sessionID string) (bool, error) {
	cmd, err := s.db.Exec(ctx, `DELETE FROM auth_sessions WHERE id=$1 AND user_id=$2`, sessionID, userID)
	if err != nil {
		return false, err
	}
	if cmd.RowsAffected() > 0 {
		_, _ = s.db.Exec(ctx, `INSERT INTO security_events(user_id,event_type,detail) VALUES($1,'session_revoked',$2)`, userID, sessionID)
		return true, nil
	}
	return false, nil
}

func (s *Service) RevokeOtherSessions(ctx context.Context, userID, currentSessionID string) (int64, error) {
	cmd, err := s.db.Exec(ctx, `DELETE FROM auth_sessions WHERE user_id=$1 AND id<>$2`, userID, currentSessionID)
	if err != nil {
		return 0, err
	}
	if cmd.RowsAffected() > 0 {
		_, _ = s.db.Exec(ctx, `INSERT INTO security_events(user_id,event_type,detail) VALUES($1,'other_sessions_revoked',$2)`, userID, fmt.Sprintf("count=%d", cmd.RowsAffected()))
	}
	return cmd.RowsAffected(), nil
}

func (s *Service) CreateUser(ctx context.Context, email, password, role string) (User, error) {
	hash, err := hashPassword(ctx, password)
	if err != nil {
		return User{}, err
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return User{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var user User
	err = tx.QueryRow(ctx, `INSERT INTO users(email,password_hash,role) VALUES($1,$2,$3) RETURNING id,email,role,locale,timezone`, strings.ToLower(strings.TrimSpace(email)), hash, role).Scan(&user.ID, &user.Email, &user.Role, &user.Locale, &user.Timezone)
	if err != nil {
		return User{}, err
	}
	if err := s.createSettings(ctx, tx, user.ID); err != nil {
		return User{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return User{}, err
	}
	return user, nil
}

func (s *Service) Authenticate(ctx context.Context, token string) (Identity, error) {
	if len(token) < 32 || len(token) > 128 {
		return Identity{}, ErrInvalidCredentials
	}
	hash := sha256.Sum256([]byte(token))
	var identity Identity
	var active bool
	var csrfHash []byte
	err := s.db.QueryRow(ctx, `SELECT s.id,s.csrf_hash,s.expires_at,u.id,u.email,u.role,u.locale,u.timezone,u.active FROM auth_sessions s JOIN users u ON u.id=s.user_id WHERE s.token_hash=$1 AND s.expires_at>now()`, hash[:]).Scan(&identity.SessionID, &csrfHash, &identity.ExpiresAt, &identity.User.ID, &identity.User.Email, &identity.User.Role, &identity.User.Locale, &identity.User.Timezone, &active)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		// A database outage must not look like an expired session.
		return Identity{}, err
	}
	if err != nil || !active {
		return Identity{}, ErrInvalidCredentials
	}
	// The raw CSRF token is returned only at login. Authentication stores its hash in context.
	identity.CSRFToken = base64.RawURLEncoding.EncodeToString(csrfHash)
	if _, err := s.db.Exec(ctx, `UPDATE auth_sessions SET last_seen_at=now() WHERE id=$1 AND last_seen_at<now()-interval '5 minutes'`, identity.SessionID); err != nil {
		return Identity{}, err
	}
	return identity, nil
}

func (s *Service) RotateCSRF(ctx context.Context, sessionID string) (string, error) {
	token, err := randomToken(32)
	if err != nil {
		return "", err
	}
	hash := sha256.Sum256([]byte(token))
	_, err = s.db.Exec(ctx, `UPDATE auth_sessions SET csrf_hash=$1 WHERE id=$2`, hash[:], sessionID)
	return token, err
}

func (s *Service) ValidateCSRF(ctx context.Context, sessionID, token string) bool {
	if token == "" {
		return false
	}
	hash := sha256.Sum256([]byte(token))
	var stored []byte
	if err := s.db.QueryRow(ctx, `SELECT csrf_hash FROM auth_sessions WHERE id=$1`, sessionID).Scan(&stored); err != nil {
		return false
	}
	return subtle.ConstantTimeCompare(hash[:], stored) == 1
}

func (s *Service) Logout(ctx context.Context, sessionID string) error {
	_, err := s.db.Exec(ctx, `DELETE FROM auth_sessions WHERE id=$1`, sessionID)
	return err
}

func (s *Service) ChangePassword(ctx context.Context, userID, currentPassword, newPassword string) error {
	var hash string
	if err := s.db.QueryRow(ctx, `SELECT password_hash FROM users WHERE id=$1`, userID).Scan(&hash); err != nil {
		return err
	}
	valid, err := verifyPassword(ctx, hash, currentPassword)
	if err != nil {
		return err
	}
	if !valid {
		return ErrInvalidCredentials
	}
	newHash, err := hashPassword(ctx, newPassword)
	if err != nil {
		return err
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `UPDATE users SET password_hash=$1,updated_at=now() WHERE id=$2`, newHash, userID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM auth_sessions WHERE user_id=$1`, userID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO security_events(user_id,event_type) VALUES($1,'password_changed')`, userID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *Service) AuthenticateCollector(ctx context.Context, token string) (Identity, error) {
	if len(token) < 32 || len(token) > 128 {
		return Identity{}, ErrInvalidCredentials
	}
	hash := sha256.Sum256([]byte(token))
	var identity Identity
	err := s.db.QueryRow(ctx, `SELECT c.id,c.user_id,c.host_id FROM collectors c JOIN users u ON u.id=c.user_id WHERE c.token_hash=$1 AND c.enabled AND c.revoked_at IS NULL AND u.active`, hash[:]).Scan(&identity.CollectorID, &identity.User.ID, &identity.HostID)
	if errors.Is(err, pgx.ErrNoRows) {
		return Identity{}, ErrInvalidCredentials
	}
	if err != nil {
		return Identity{}, err
	}
	return identity, nil
}

// RotateCollector issues a new token for an active collector and invalidates the
// old one in the same statement.
func (s *Service) RotateCollector(ctx context.Context, userID, collectorID string) (string, error) {
	token, err := randomToken(32)
	if err != nil {
		return "", err
	}
	hash := sha256.Sum256([]byte(token))
	result, err := s.db.Exec(ctx, `WITH rotated AS (UPDATE collectors SET token_hash=$3,token_prefix=$4 WHERE id=$1 AND user_id=$2 AND enabled AND revoked_at IS NULL RETURNING id,user_id) INSERT INTO security_events(user_id,event_type,detail) SELECT user_id,'collector_rotated',id::text FROM rotated`, collectorID, userID, hash[:], token[:8])
	if err != nil {
		return "", err
	}
	if result.RowsAffected() == 0 {
		return "", ErrInvalidCredentials
	}
	return token, nil
}

func (s *Service) EnrollCollector(ctx context.Context, userID, hostID, name string) (string, string, error) {
	token, err := randomToken(32)
	if err != nil {
		return "", "", err
	}
	hash := sha256.Sum256([]byte(token))
	var id string
	err = s.db.QueryRow(ctx, `INSERT INTO collectors(user_id,host_id,name,token_prefix,token_hash) VALUES($1,$2,$3,$4,$5) RETURNING id`, userID, hostID, name, token[:8], hash[:]).Scan(&id)
	return id, token, err
}

func (s *Service) CleanExpired(ctx context.Context) error {
	if _, err := s.db.Exec(ctx, `DELETE FROM auth_sessions WHERE expires_at<now()`); err != nil {
		return err
	}
	_, err := s.db.Exec(ctx, `DELETE FROM password_resets WHERE expires_at<now()`)
	return err
}

// SessionActive reports whether a session may still hold a long-lived stream.
func (s *Service) SessionActive(ctx context.Context, sessionID string) (bool, error) {
	var active bool
	err := s.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM auth_sessions a JOIN users u ON u.id=a.user_id WHERE a.id=$1 AND a.expires_at>now() AND u.active)`, sessionID).Scan(&active)
	return active, err
}

// ConfirmPassword re-authenticates a signed-in user before a sensitive action.
func (s *Service) ConfirmPassword(ctx context.Context, userID, password string) error {
	var hash string
	if err := s.db.QueryRow(ctx, `SELECT password_hash FROM users WHERE id=$1 AND active`, userID).Scan(&hash); err != nil {
		return err
	}
	valid, err := verifyPassword(ctx, hash, password)
	if err != nil {
		return err
	}
	if !valid {
		return ErrInvalidCredentials
	}
	return nil
}

func truncateUTF8(value string, maximum int) string {
	value = strings.ToValidUTF8(value, "")
	if len(value) <= maximum {
		return value
	}
	return strings.ToValidUTF8(value[:maximum], "")
}

func randomToken(size int) (string, error) {
	value := make([]byte, size)
	if _, err := rand.Read(value); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(value), nil
}
