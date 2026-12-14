package api

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/Alexandru2984/agentbench/internal/auth"
	"github.com/gin-gonic/gin"
)

type credentialsInput struct {
	Email    string `json:"email" binding:"required,email,max=320"`
	Password string `json:"password" binding:"required,max=1024"`
}

func (s *Server) authStatus(c *gin.Context) {
	var count int
	if err := s.store.Pool.QueryRow(c.Request.Context(), `SELECT count(*) FROM users`).Scan(&count); err != nil {
		respondError(c, http.StatusInternalServerError, "database_error", "Unable to check account status")
		return
	}
	c.JSON(http.StatusOK, gin.H{"bootstrap_required": count == 0, "registration_enabled": false})
}

func (s *Server) bootstrap(c *gin.Context) {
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
	identity, token, err := s.auth.Login(c.Request.Context(), user.Email, input.Password)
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
	if !s.limiter.allow("login-account:"+normalizeEmail(input.Email), 10, 10*time.Minute) {
		respondError(c, http.StatusTooManyRequests, "rate_limited", "Too many sign-in attempts for this account; try again later")
		return
	}
	identity, token, err := s.auth.Login(c.Request.Context(), input.Email, input.Password)
	if err != nil {
		if errors.Is(err, auth.ErrInvalidCredentials) {
			respondError(c, http.StatusUnauthorized, "invalid_credentials", "Email or password is incorrect")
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
	_ = s.auth.Logout(c.Request.Context(), identity.SessionID)
	s.sse.disconnectUser(identity.User.ID)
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
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func normalizeEmail(value string) string { return strings.ToLower(strings.TrimSpace(value)) }
