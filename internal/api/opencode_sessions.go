package api

import (
	"net/http"

	"github.com/Alexandru2984/agentbench/internal/adapters"
	"github.com/gin-gonic/gin"
)

func (s *Server) ingestOpenCodeSessions(c *gin.Context) {
	var input struct {
		Sessions []adapters.OpenCodeSession `json:"sessions"`
	}
	if err := decodeStrict(c, &input, 4<<20); err != nil || len(input.Sessions) > 100 {
		respondError(c, http.StatusBadRequest, "invalid_opencode_sessions", "A sanitized batch of at most 100 OpenCode session snapshots is required")
		return
	}
	accepted, err := s.persistOpenCodeSessions(c.Request.Context(), currentIdentity(c), input.Sessions)
	if err != nil {
		respondError(c, http.StatusInternalServerError, "session_import_failed", "Unable to persist OpenCode session snapshots")
		return
	}
	if accepted > 0 {
		s.publishChange(c.Request.Context(), currentIdentity(c).User.ID)
	}
	c.JSON(http.StatusAccepted, gin.H{"accepted": accepted, "rejected": len(input.Sessions) - accepted})
}
