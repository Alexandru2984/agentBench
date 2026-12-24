package api

import (
	"context"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

func (s *Server) requestPasswordReset(c *gin.Context) {
	var input struct {
		Email string `json:"email" binding:"required,email,max=320"`
	}
	if err := decodeStrict(c, &input, 16<<10); err != nil {
		respondError(c, http.StatusBadRequest, "validation_error", "A valid email is required")
		return
	}
	if !s.limiter.allow("reset-account:"+normalizeEmail(input.Email), 3, 15*time.Minute) {
		c.JSON(http.StatusAccepted, gin.H{"accepted": true, "message": "If the account exists and recovery email is configured, reset instructions will be sent."})
		return
	}
	// Work happens after the response so timing does not reveal whether the
	// account exists or whether an email was sent.
	if s.cfg.ResendAPIKey != "" {
		s.background(func(ctx context.Context) { s.deliverPasswordReset(ctx, input.Email) })
	}
	c.JSON(http.StatusAccepted, gin.H{"accepted": true, "message": "If the account exists and recovery email is configured, reset instructions will be sent."})
}

func (s *Server) deliverPasswordReset(ctx context.Context, email string) {
	_, token, err := s.auth.CreatePasswordReset(ctx, email)
	if err != nil {
		s.logger.Error("password reset creation failed", "error", err)
		return
	}
	if token == "" {
		return
	}
	if err := s.notifier.SendPasswordReset(ctx, email, s.cfg.PublicURL+"/reset-password#token="+token); err != nil {
		s.logger.Error("password reset email failed", "error", err)
	}
}

func (s *Server) confirmPasswordReset(c *gin.Context) {
	var input struct {
		Token       string `json:"token" binding:"required,max=128"`
		NewPassword string `json:"new_password" binding:"required,min=12,max=1024"`
	}
	if err := decodeStrict(c, &input, 16<<10); err != nil {
		respondError(c, http.StatusBadRequest, "validation_error", "A token and a new password of at least 12 characters are required")
		return
	}
	userID, err := s.auth.ResetPasswordWithUser(c.Request.Context(), input.Token, input.NewPassword)
	if err != nil {
		respondError(c, http.StatusBadRequest, "invalid_or_expired_token", "The reset link is invalid or expired")
		return
	}
	s.sse.disconnectUser(userID)
	s.clearSessionCookie(c)
	c.JSON(http.StatusOK, gin.H{"reset": true})
}
