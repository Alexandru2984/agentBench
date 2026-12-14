package api

import (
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
	_, token, err := s.auth.CreatePasswordReset(c.Request.Context(), input.Email)
	if err != nil {
		respondError(c, http.StatusInternalServerError, "recovery_failed", "Unable to process the request")
		return
	}
	if token != "" && s.cfg.ResendAPIKey != "" {
		if err := s.notifier.SendPasswordReset(c.Request.Context(), input.Email, s.cfg.PublicURL+"/reset-password?token="+token); err != nil {
			s.logger.Error("password reset email failed", "error", err)
		}
	}
	c.JSON(http.StatusAccepted, gin.H{"accepted": true, "message": "If the account exists and recovery email is configured, reset instructions will be sent."})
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
