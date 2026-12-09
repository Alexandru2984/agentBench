package api

import (
	"net/http"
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
		if err != nil {
			respondError(c, http.StatusUnauthorized, "authentication_required", "Authentication required")
			c.Abort()
			return
		}
		c.Set(identityKey{}, identity)
		c.Next()
	}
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
