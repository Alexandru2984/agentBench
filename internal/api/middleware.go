package api

import (
	"errors"
	"net/http"
	"net/url"
	"strings"

	"github.com/Alexandru2984/agentbench/internal/auth"
	"github.com/gin-gonic/gin"
)

type identityKey struct{}

func currentIdentity(c *gin.Context) auth.Identity {
	value, _ := c.Get(identityKey{})
	identity, _ := value.(auth.Identity)
	return identity
}

func (s *Server) requireAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		token, err := c.Cookie(auth.CookieName)
		if err != nil {
			respondError(c, http.StatusUnauthorized, "authentication_required", "Authentication required")
			c.Abort()
			return
		}
		identity, err := s.auth.Authenticate(c.Request.Context(), token)
		if err != nil && !errors.Is(err, auth.ErrInvalidCredentials) {
			respondError(c, http.StatusServiceUnavailable, "temporarily_unavailable", "Unable to verify the session right now; try again shortly")
			return
		}
		if err != nil {
			respondError(c, http.StatusUnauthorized, "authentication_required", "Authentication required")
			c.Abort()
			return
		}
		c.Set(identityKey{}, identity)
		c.Next()
	}
}

func (s *Server) requireSameOrigin() gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.Request.Method == http.MethodGet || c.Request.Method == http.MethodHead || c.Request.Method == http.MethodOptions {
			c.Next()
			return
		}
		if fetchSite := strings.ToLower(strings.TrimSpace(c.GetHeader("Sec-Fetch-Site"))); fetchSite != "" && fetchSite != "same-origin" && fetchSite != "none" {
			respondError(c, http.StatusForbidden, "origin_rejected", "Cross-site state-changing requests are not allowed")
			c.Abort()
			return
		}
		if origin := strings.TrimSpace(c.GetHeader("Origin")); origin != "" {
			if !s.isAllowedOrigin(c, origin) {
				respondError(c, http.StatusForbidden, "origin_rejected", "Cross-origin state-changing requests are not allowed")
				c.Abort()
				return
			}
		}
		c.Next()
	}
}

func (s *Server) isAllowedOrigin(c *gin.Context, origin string) bool {
	parsed, err := url.Parse(origin)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return false
	}
	if strings.EqualFold(parsed.Host, c.Request.Host) {
		return true
	}
	if s.cfg.PublicURL != "" {
		if pub, err := url.Parse(s.cfg.PublicURL); err == nil && pub.Host != "" && strings.EqualFold(parsed.Host, pub.Host) && strings.EqualFold(parsed.Scheme, pub.Scheme) {
			return true
		}
	}
	return false
}

func (s *Server) requireCSRF() gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.Request.Method == http.MethodGet || c.Request.Method == http.MethodHead || c.Request.Method == http.MethodOptions {
			c.Next()
			return
		}
		identity := currentIdentity(c)
		if !s.auth.ValidateCSRF(c.Request.Context(), identity.SessionID, c.GetHeader("X-CSRF-Token")) {
			respondError(c, http.StatusForbidden, "csrf_rejected", "Invalid or missing CSRF token")
			c.Abort()
			return
		}
		c.Next()
	}
}

func (s *Server) requireCollector() gin.HandlerFunc {
	return func(c *gin.Context) {
		header := c.GetHeader("Authorization")
		if !strings.HasPrefix(header, "Bearer ") {
			respondError(c, http.StatusUnauthorized, "collector_authentication_required", "A scoped collector credential is required")
			c.Abort()
			return
		}
		identity, err := s.auth.AuthenticateCollector(c.Request.Context(), strings.TrimSpace(strings.TrimPrefix(header, "Bearer ")))
		if err != nil && !errors.Is(err, auth.ErrInvalidCredentials) {
			// 503 keeps collectors retrying; a 401 would make them drop telemetry.
			respondError(c, http.StatusServiceUnavailable, "temporarily_unavailable", "Unable to verify the collector right now; retry with backoff")
			return
		}
		if err != nil {
			respondError(c, http.StatusUnauthorized, "collector_authentication_required", "A valid scoped collector credential is required")
			c.Abort()
			return
		}
		c.Set(identityKey{}, identity)
		c.Next()
	}
}

func (s *Server) requireAdmin() gin.HandlerFunc {
	return func(c *gin.Context) {
		role := currentIdentity(c).User.Role
		if role != "owner" && role != "admin" {
			respondError(c, http.StatusForbidden, "forbidden", "Administrator access required")
			c.Abort()
			return
		}
		c.Next()
	}
}

func respondError(c *gin.Context, status int, code, message string) {
	c.AbortWithStatusJSON(status, gin.H{"error": gin.H{"code": code, "message": message}, "request_id": c.GetString("requestID")})
}
