package api

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Alexandru2984/agentbench/internal/auth"
	"github.com/gin-gonic/gin"
	"rsc.io/qr"
)

type twoFactorInput struct {
	Password string `json:"password" binding:"max=1024"`
	Code     string `json:"code" binding:"max=64"`
}

func (s *Server) respondTwoFactorError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, auth.ErrInvalidCredentials):
		respondError(c, http.StatusForbidden, "password_required", "Your current password is incorrect")
	case errors.Is(err, auth.ErrTwoFactorRequired):
		respondError(c, http.StatusForbidden, "two_factor_required", "Enter a code from your authenticator app or a recovery code")
	case errors.Is(err, auth.ErrTwoFactorInvalid):
		respondError(c, http.StatusForbidden, "two_factor_invalid", "The code is incorrect, expired or already used")
	case errors.Is(err, auth.ErrTwoFactorState):
		respondError(c, http.StatusConflict, "two_factor_state", "Two-factor authentication is not in the expected state; reload the page")
	case errors.Is(err, auth.ErrTwoFactorUnavailable):
		respondError(c, http.StatusServiceUnavailable, "two_factor_unavailable", "Two-factor authentication needs AGENTBENCH_ENCRYPTION_KEY on the server")
	default:
		s.logger.Error("two-factor operation failed", "request_id", c.GetString("requestID"), "error", err)
		respondError(c, http.StatusInternalServerError, "two_factor_failed", "Unable to update two-factor authentication")
	}
}

// twoFactorAttempt decodes the request and bounds guessing before any secret is
// compared.
func (s *Server) twoFactorAttempt(c *gin.Context) (twoFactorInput, bool) {
	var input twoFactorInput
	if err := decodeStrict(c, &input, 16<<10); err != nil {
		respondError(c, http.StatusBadRequest, "validation_error", "Invalid two-factor request")
		return input, false
	}
	if !s.limiter.allow("reauth:"+currentIdentity(c).User.ID, 10, 10*time.Minute) {
		respondError(c, http.StatusTooManyRequests, "rate_limited", "Too many confirmation attempts; try again later")
		return input, false
	}
	return input, true
}

func (s *Server) twoFactorStatus(c *gin.Context) {
	status, err := s.auth.TwoFactorStatus(c.Request.Context(), currentIdentity(c).User.ID)
	if err != nil {
		respondError(c, http.StatusInternalServerError, "database_error", "Unable to load two-factor status")
		return
	}
	c.JSON(http.StatusOK, status)
}

func (s *Server) setupTwoFactor(c *gin.Context) {
	input, ok := s.twoFactorAttempt(c)
	if !ok {
		return
	}
	user := currentIdentity(c).User
	if err := s.auth.ConfirmPassword(c.Request.Context(), user.ID, input.Password); err != nil {
		s.respondTwoFactorError(c, err)
		return
	}
	secret, uri, err := s.auth.BeginTwoFactor(c.Request.Context(), user.ID, user.Email)
	if err != nil {
		s.respondTwoFactorError(c, err)
		return
	}
	size, path, err := qrPath(uri)
	if err != nil {
		s.respondTwoFactorError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"secret": secret, "otpauth_uri": uri, "qr": gin.H{"size": size, "path": path}})
}

func (s *Server) enableTwoFactor(c *gin.Context) {
	input, ok := s.twoFactorAttempt(c)
	if !ok {
		return
	}
	identity := currentIdentity(c)
	codes, err := s.auth.EnableTwoFactor(c.Request.Context(), identity.User.ID, identity.SessionID, input.Code)
	if err != nil {
		s.respondTwoFactorError(c, err)
		return
	}
	s.sse.disconnectOtherSessions(identity.User.ID, identity.SessionID)
	c.JSON(http.StatusOK, gin.H{"enabled": true, "recovery_codes": codes})
}

// confirmBothFactors protects changes that would weaken the account.
func (s *Server) confirmBothFactors(c *gin.Context) bool {
	input, ok := s.twoFactorAttempt(c)
	if !ok {
		return false
	}
	userID := currentIdentity(c).User.ID
	err := s.auth.ConfirmPassword(c.Request.Context(), userID, input.Password)
	if err == nil {
		err = s.auth.VerifySecondFactor(c.Request.Context(), userID, input.Code)
	}
	if err != nil {
		s.respondTwoFactorError(c, err)
		return false
	}
	return true
}

func (s *Server) disableTwoFactor(c *gin.Context) {
	if !s.confirmBothFactors(c) {
		return
	}
	if _, err := s.auth.DisableTwoFactor(c.Request.Context(), currentIdentity(c).User.ID, "two_factor_disabled"); err != nil {
		s.respondTwoFactorError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"enabled": false})
}

func (s *Server) regenerateRecoveryCodes(c *gin.Context) {
	status, err := s.auth.TwoFactorStatus(c.Request.Context(), currentIdentity(c).User.ID)
	if err == nil && !status.Enabled {
		err = auth.ErrTwoFactorState
	}
	if err != nil {
		s.respondTwoFactorError(c, err)
		return
	}
	if !s.confirmBothFactors(c) {
		return
	}
	codes, err := s.auth.RegenerateRecoveryCodes(c.Request.Context(), currentIdentity(c).User.ID)
	if err != nil {
		s.respondTwoFactorError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"recovery_codes": codes})
}

// resetUserTwoFactor lets the owner help a member who lost their device.
func (s *Server) resetUserTwoFactor(c *gin.Context) {
	identity := currentIdentity(c)
	target := c.Param("id")
	if identity.User.Role != "owner" || !isValidUUID(target) || target == identity.User.ID {
		respondError(c, http.StatusForbidden, "forbidden", "Only the owner can reset another account")
		return
	}
	removed, err := s.auth.DisableTwoFactor(c.Request.Context(), target, "two_factor_reset_by_owner")
	if err != nil {
		s.respondTwoFactorError(c, err)
		return
	}
	if !removed {
		respondError(c, http.StatusNotFound, "not_found", "This account has no second factor")
		return
	}
	c.Status(http.StatusNoContent)
}

// qrPath renders a QR code as one SVG path, so the page needs no image source
// beyond what the content security policy already allows.
func qrPath(text string) (int, string, error) {
	code, err := qr.Encode(text, qr.M)
	if err != nil {
		return 0, "", err
	}
	var path strings.Builder
	for y := range code.Size {
		for x := 0; x < code.Size; x++ {
			start := x
			for x < code.Size && code.Black(x, y) {
				x++
			}
			if x > start {
				path.WriteString("M" + strconv.Itoa(start) + " " + strconv.Itoa(y) + "h" + strconv.Itoa(x-start) + "v1h-" + strconv.Itoa(x-start) + "z")
			}
		}
	}
	return code.Size, path.String(), nil
}
