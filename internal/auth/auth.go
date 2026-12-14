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

type Service struct {
	db *pgxpool.Pool
}

func New(db *pgxpool.Pool) *Service { return &Service{db: db} }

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

func (s *Service) Bootstrap(ctx context.Context, email, password string) (User, bool, error) {
	var count int
	if err := s.db.QueryRow(ctx, `SELECT count(*) FROM users`).Scan(&count); err != nil {
		return User{}, false, err
	}
	if count > 0 {
		return User{}, false, nil
	}
	hash, err := HashPassword(password)
	if err != nil {
		return User{}, false, err
	}
	var user User
	err = s.db.QueryRow(ctx, `INSERT INTO users(email,password_hash) VALUES($1,$2) RETURNING id,email,role,locale,timezone`, strings.ToLower(strings.TrimSpace(email)), hash).Scan(&user.ID, &user.Email, &user.Role, &user.Locale, &user.Timezone)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return User{}, false, nil
		}
		return User{}, false, err
	}
	_, _ = s.db.Exec(ctx, `INSERT INTO settings(user_id) VALUES($1)`, user.ID)
	return user, true, nil
}

func (s *Service) Login(ctx context.Context, email, password string) (Identity, string, error) {
	return s.LoginWithMeta(ctx, email, password, "", "")
}

func (s *Service) LoginWithMeta(ctx context.Context, email, password, userAgent, ipPrefix string) (Identity, string, error) {
	var user User
	var hash string
	var active bool
	err := s.db.QueryRow(ctx, `SELECT id,email,password_hash,role,locale,timezone,active FROM users WHERE lower(email)=lower($1)`, strings.TrimSpace(email)).Scan(&user.ID, &user.Email, &hash, &user.Role, &user.Locale, &user.Timezone, &active)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			// A real Argon2 invocation keeps unknown-account timing comparable.
			_ = VerifyPassword("$argon2id$v=19$m=65536,t=3,p=2$MDEyMzQ1Njc4OWFiY2RlZg$AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA", password)
			return Identity{}, "", ErrInvalidCredentials
		}
		return Identity{}, "", err
	}
	if !active || !VerifyPassword(hash, password) {
		_, _ = s.db.Exec(ctx, `INSERT INTO security_events(user_id,event_type) VALUES($1,'login_failed')`, user.ID)
		return Identity{}, "", ErrInvalidCredentials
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
	if len(userAgent) > 240 {
		userAgent = userAgent[:240]
	}
	if len(ipPrefix) > 64 {
		ipPrefix = ipPrefix[:64]
	}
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
	hash, err := HashPassword(password)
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
	if _, err := tx.Exec(ctx, `INSERT INTO settings(user_id) VALUES($1)`, user.ID); err != nil {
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
	if !VerifyPassword(hash, currentPassword) {
		return ErrInvalidCredentials
	}
	newHash, err := HashPassword(newPassword)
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
	if err != nil {
		return Identity{}, ErrInvalidCredentials
	}
	return identity, nil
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
	_, err := s.db.Exec(ctx, `DELETE FROM auth_sessions WHERE expires_at<now()`)
	return err
}

func randomToken(size int) (string, error) {
	value := make([]byte, size)
	if _, err := rand.Read(value); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(value), nil
}
