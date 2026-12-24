package api

import (
	"errors"
	"net/http"
	"net/netip"
	"strings"
	"time"

	"github.com/Alexandru2984/agentbench/internal/auth"
	"github.com/gin-gonic/gin"
)

type credentialsInput struct {
	Email    string `json:"email" binding:"required,email,max=320"`
	Password string `json:"password" binding:"required,max=1024"`
	Code     string `json:"code" binding:"max=64"`
}

func (s *Server) authStatus(c *gin.Context) {
	var count int
	if err := s.store.Pool.QueryRow(c.Request.Context(), `SELECT count(*) FROM users`).Scan(&count); err != nil {
		respondError(c, http.StatusInternalServerError, "database_error", "Unable to check account status")
		return
	}
	c.JSON(http.StatusOK, gin.H{"bootstrap_required": count == 0 && s.webBootstrapAllowed(), "registration_enabled": false})
}

// webBootstrapAllowed keeps the first-owner form off the public internet. In
// production the first owner is created from the protected server environment.
func (s *Server) webBootstrapAllowed() bool { return s.cfg.Environment != "production" }

func (s *Server) bootstrap(c *gin.Context) {
	if !s.webBootstrapAllowed() {
		respondError(c, http.StatusForbidden, "bootstrap_disabled", "Create the first owner with AGENTBENCH_BOOTSTRAP_EMAIL and AGENTBENCH_BOOTSTRAP_PASSWORD in the server environment")
		return
	}
	var input credentialsInput
	if err := decodeStrict(c, &input, 16<<10); err != nil || len(input.Password) < 12 {
		respondError(c, http.StatusBadRequest, "validation_error", "A valid email and a password of at least 12 characters are required")
		return
	}
	user, created, err := s.auth.Bootstrap(c.Request.Context(), input.Email, input.Password)
	if err != nil {
		respondError(c, http.StatusBadRequest, "bootstrap_failed", "Unable to create the initial account")
		return
	}
	if !created {
		respondError(c, http.StatusConflict, "bootstrap_closed", "Initial account creation is closed")
		return
	}
	identity, token, err := s.auth.LoginWithMeta(c.Request.Context(), user.Email, input.Password, "", sanitizeUserAgent(c.GetHeader("User-Agent")), anonymizeIP(c.ClientIP()))
	if err != nil {
		respondError(c, http.StatusInternalServerError, "session_failed", "Account created; please sign in")
		return
	}
	s.setSessionCookie(c, token, identity.ExpiresAt)
	c.JSON(http.StatusCreated, sessionResponse(identity))
}

func (s *Server) login(c *gin.Context) {
	var input credentialsInput
	if err := decodeStrict(c, &input, 16<<10); err != nil {
		respondError(c, http.StatusBadRequest, "validation_error", "A valid email and password are required")
		return
	}
	// The tight limit is scoped to account and network so that one attacker cannot
	// lock the owner out; the wide limit still bounds distributed guessing.
	account := normalizeEmail(input.Email)
	if !s.limiter.allow("login-account:"+account+"|"+clientNetwork(c.ClientIP()), 10, 10*time.Minute) || !s.limiter.allow("login-account:"+account, 60, 10*time.Minute) {
		respondError(c, http.StatusTooManyRequests, "rate_limited", "Too many sign-in attempts for this account; try again later")
		return
	}
	identity, token, err := s.auth.LoginWithMeta(c.Request.Context(), input.Email, input.Password, input.Code, sanitizeUserAgent(c.GetHeader("User-Agent")), anonymizeIP(c.ClientIP()))
	if err != nil {
		if errors.Is(err, auth.ErrInvalidCredentials) {
			respondError(c, http.StatusUnauthorized, "invalid_credentials", "Email or password is incorrect")
			return
		}
		if errors.Is(err, auth.ErrTwoFactorRequired) {
			respondError(c, http.StatusUnauthorized, "two_factor_required", "Enter the code from your authenticator app")
			return
		}
		if errors.Is(err, auth.ErrTwoFactorInvalid) {
			respondError(c, http.StatusUnauthorized, "two_factor_invalid", "The code is incorrect, expired or already used")
			return
		}
		if errors.Is(err, auth.ErrTwoFactorUnavailable) {
			respondError(c, http.StatusServiceUnavailable, "two_factor_unavailable", "The server cannot verify codes right now; use a recovery code")
			return
		}
		respondError(c, http.StatusInternalServerError, "login_failed", "Unable to sign in")
		return
	}
	s.setSessionCookie(c, token, identity.ExpiresAt)
	c.JSON(http.StatusOK, sessionResponse(identity))
}

func sessionResponse(identity auth.Identity) gin.H {
	return gin.H{"user": identity.User, "csrf_token": identity.CSRFToken, "expires_at": identity.ExpiresAt}
}

func (s *Server) setSessionCookie(c *gin.Context, token string, expires time.Time) {
	c.SetSameSite(http.SameSiteStrictMode)
	c.SetCookie(auth.CookieName, token, int(time.Until(expires).Seconds()), "/", "", s.cfg.CookieSecure, true)
}

func (s *Server) clearSessionCookie(c *gin.Context) {
	c.SetSameSite(http.SameSiteStrictMode)
	c.SetCookie(auth.CookieName, "", -1, "/", "", s.cfg.CookieSecure, true)
}

func (s *Server) logout(c *gin.Context) {
	identity := currentIdentity(c)
	if err := s.auth.Logout(c.Request.Context(), identity.SessionID); err != nil {
		respondError(c, http.StatusServiceUnavailable, "logout_failed", "Unable to end the session; try again")
		return
	}
	s.sse.disconnectSession(identity.User.ID, identity.SessionID)
	s.clearSessionCookie(c)
	c.Status(http.StatusNoContent)
}

func (s *Server) session(c *gin.Context) {
	identity := currentIdentity(c)
	c.JSON(http.StatusOK, gin.H{"user": identity.User, "expires_at": identity.ExpiresAt})
}

func (s *Server) rotateCSRF(c *gin.Context) {
	token, err := s.auth.RotateCSRF(c.Request.Context(), currentIdentity(c).SessionID)
	if err != nil {
		respondError(c, http.StatusInternalServerError, "csrf_failed", "Unable to rotate CSRF token")
		return
	}
	c.JSON(http.StatusOK, gin.H{"csrf_token": token})
}

func (s *Server) changePassword(c *gin.Context) {
	var input struct {
		CurrentPassword string `json:"current_password" binding:"required,max=1024"`
		NewPassword     string `json:"new_password" binding:"required,min=12,max=1024"`
	}
	if err := decodeStrict(c, &input, 16<<10); err != nil {
		respondError(c, http.StatusBadRequest, "validation_error", "Current password and a new password of at least 12 characters are required")
		return
	}
	if err := s.auth.ChangePassword(c.Request.Context(), currentIdentity(c).User.ID, input.CurrentPassword, input.NewPassword); err != nil {
		if errors.Is(err, auth.ErrInvalidCredentials) {
			respondError(c, http.StatusForbidden, "invalid_credentials", "Current password is incorrect")
			return
		}
		respondError(c, http.StatusBadRequest, "password_change_failed", "Unable to change password")
		return
	}
	s.sse.disconnectUser(currentIdentity(c).User.ID)
	s.clearSessionCookie(c)
	c.JSON(http.StatusOK, gin.H{"changed": true})
}

func (s *Server) securityEvents(c *gin.Context) {
	rows, err := s.store.Pool.Query(c.Request.Context(), `SELECT event_type,detail,created_at FROM security_events WHERE user_id=$1 ORDER BY created_at DESC LIMIT 100`, currentIdentity(c).User.ID)
	if err != nil {
		respondError(c, http.StatusInternalServerError, "database_error", "Unable to load security events")
		return
	}
	defer rows.Close()
	items := []gin.H{}
	for rows.Next() {
		var eventType, detail string
		var created time.Time
		if err := rows.Scan(&eventType, &detail, &created); err == nil {
			items = append(items, gin.H{"event_type": eventType, "detail": detail, "created_at": created})
		}
	}
	if s.rowsFailed(c, rows) {
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (s *Server) listAuthSessions(c *gin.Context) {
	identity := currentIdentity(c)
	items, err := s.auth.ListSessions(c.Request.Context(), identity.User.ID, identity.SessionID)
	if err != nil {
		respondError(c, http.StatusInternalServerError, "database_error", "Unable to load active sessions")
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "privacy_note": "IP addresses are stored truncated to /24 (IPv4) or /48 (IPv6) prefixes."})
}

func (s *Server) revokeAuthSession(c *gin.Context) {
	sessionID := c.Param("id")
	if !isValidUUID(sessionID) {
		respondError(c, http.StatusNotFound, "not_found", "Session not found")
		return
	}
	identity := currentIdentity(c)
	revoked, err := s.auth.RevokeSession(c.Request.Context(), identity.User.ID, sessionID)
	if err != nil {
		respondError(c, http.StatusInternalServerError, "database_error", "Unable to revoke session")
		return
	}
	if !revoked {
		respondError(c, http.StatusNotFound, "not_found", "Session not found")
		return
	}
	s.sse.disconnectSession(identity.User.ID, sessionID)
	if sessionID == identity.SessionID {
		s.clearSessionCookie(c)
	}
	c.Status(http.StatusNoContent)
}

func (s *Server) revokeOtherAuthSessions(c *gin.Context) {
	identity := currentIdentity(c)
	revoked, err := s.auth.RevokeOtherSessions(c.Request.Context(), identity.User.ID, identity.SessionID)
	if err != nil {
		respondError(c, http.StatusInternalServerError, "database_error", "Unable to revoke other sessions")
		return
	}
	s.sse.disconnectOtherSessions(identity.User.ID, identity.SessionID)
	c.JSON(http.StatusOK, gin.H{"revoked": revoked})
}

func anonymizeIP(raw string) string {
	addr, err := netip.ParseAddr(strings.TrimSpace(raw))
	if err != nil {
		return ""
	}
	addr = addr.Unmap()
	if addr.Is4() {
		prefix, err := addr.Prefix(24)
		if err == nil {
			return prefix.Masked().String()
		}
	} else {
		prefix, err := addr.Prefix(48)
		if err == nil {
			return prefix.Masked().String()
		}
	}
	return ""
}

func sanitizeUserAgent(raw string) string {
	cleaned := strings.Map(func(r rune) rune {
		if r < 32 || r == 127 {
			return -1
		}
		return r
	}, strings.TrimSpace(raw))
	if len(cleaned) > 200 {
		// Cutting inside a multi-byte rune would make PostgreSQL reject the row.
		cleaned = strings.ToValidUTF8(cleaned[:200], "")
	}
	return cleaned
}

func normalizeEmail(value string) string { return strings.ToLower(strings.TrimSpace(value)) }
