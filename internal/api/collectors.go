package api

import (
	"errors"
	"net/http"
	"time"

	"github.com/Alexandru2984/agentbench/internal/auth"
	"github.com/gin-gonic/gin"
)

func (s *Server) createHost(c *gin.Context) {
	var input struct {
		Name string `json:"name" binding:"required,min=1,max=80"`
	}
	if err := decodeStrict(c, &input, 16<<10); err != nil {
		respondError(c, http.StatusBadRequest, "validation_error", "A host name of up to 80 characters is required")
		return
	}
	pseudonym := shortHash(input.Name + time.Now().String())
	var id string
	err := s.store.Pool.QueryRow(c.Request.Context(), `INSERT INTO hosts(user_id,name,pseudonym) VALUES($1,$2,$3) RETURNING id`, currentIdentity(c).User.ID, input.Name, pseudonym).Scan(&id)
	if err != nil {
		respondError(c, http.StatusInternalServerError, "database_error", "Unable to register host")
		return
	}
	c.JSON(http.StatusCreated, gin.H{"id": id, "name": input.Name, "pseudonym": pseudonym})
}

func (s *Server) listHosts(c *gin.Context) {
	rows, err := s.store.Pool.Query(c.Request.Context(), `SELECT id,name,pseudonym,created_at FROM hosts WHERE user_id=$1 ORDER BY name`, currentIdentity(c).User.ID)
	if err != nil {
		respondError(c, http.StatusInternalServerError, "database_error", "Unable to load hosts")
		return
	}
	defer rows.Close()
	items := []gin.H{}
	for rows.Next() {
		var id, name, pseudonym string
		var created time.Time
		if rows.Scan(&id, &name, &pseudonym, &created) == nil {
			items = append(items, gin.H{"id": id, "name": name, "pseudonym": pseudonym, "created_at": created})
		}
	}
	if s.rowsFailed(c, rows) {
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (s *Server) createCollector(c *gin.Context) {
	var input struct {
		HostID string `json:"host_id" binding:"required,uuid"`
		Name   string `json:"name" binding:"required,min=1,max=80"`
	}
	if err := decodeStrict(c, &input, 16<<10); err != nil {
		respondError(c, http.StatusBadRequest, "validation_error", "A valid host and collector name are required")
		return
	}
	identity := currentIdentity(c)
	var exists bool
	if err := s.store.Pool.QueryRow(c.Request.Context(), `SELECT EXISTS(SELECT 1 FROM hosts WHERE id=$1 AND user_id=$2)`, input.HostID, identity.User.ID).Scan(&exists); err != nil || !exists {
		respondError(c, http.StatusNotFound, "host_not_found", "Host not found")
		return
	}
	id, token, err := s.auth.EnrollCollector(c.Request.Context(), identity.User.ID, input.HostID, input.Name)
	if err != nil {
		respondError(c, http.StatusInternalServerError, "enrollment_failed", "Unable to enroll collector")
		return
	}
	_, _ = s.store.Pool.Exec(c.Request.Context(), `INSERT INTO security_events(user_id,event_type,detail) VALUES($1,'collector_enrolled',$2)`, identity.User.ID, id)
	c.JSON(http.StatusCreated, gin.H{"id": id, "name": input.Name, "host_id": input.HostID, "credential": token, "credential_notice": "This scoped ingestion credential is shown once. It cannot read dashboards or analytics.", "ingest_url": s.cfg.PublicURL + "/api/v1/ingest/events"})
}

func (s *Server) listCollectors(c *gin.Context) {
	rows, err := s.store.Pool.Query(c.Request.Context(), `SELECT c.id,c.name,c.host_id,h.name,c.token_prefix,c.version,c.enabled,c.last_heartbeat_at,c.last_error,c.created_at,c.revoked_at FROM collectors c JOIN hosts h ON h.id=c.host_id WHERE c.user_id=$1 ORDER BY c.created_at DESC`, currentIdentity(c).User.ID)
	if err != nil {
		respondError(c, http.StatusInternalServerError, "database_error", "Unable to load collectors")
		return
	}
	defer rows.Close()
	items := []gin.H{}
	for rows.Next() {
		var id, name, hostID, hostName, prefix, version, lastError string
		var enabled bool
		var heartbeat, revoked *time.Time
		var created time.Time
		if err := rows.Scan(&id, &name, &hostID, &hostName, &prefix, &version, &enabled, &heartbeat, &lastError, &created, &revoked); err == nil {
			status := "offline"
			if revoked != nil || !enabled {
				status = "revoked"
			} else if heartbeat != nil && time.Since(*heartbeat) < 3*time.Minute {
				status = "online"
			}
			items = append(items, gin.H{"id": id, "name": name, "host_id": hostID, "host_name": hostName, "token_prefix": prefix, "version": version, "enabled": enabled, "last_heartbeat_at": heartbeat, "last_error": lastError, "created_at": created, "revoked_at": revoked, "status": status})
		}
	}
	if s.rowsFailed(c, rows) {
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

// rotateCollector replaces a credential in place. History, host and name stay,
// and the previous token stops working immediately.
func (s *Server) rotateCollector(c *gin.Context) {
	identity := currentIdentity(c)
	if !isValidUUID(c.Param("id")) {
		respondError(c, http.StatusNotFound, "not_found", "Active collector not found")
		return
	}
	token, err := s.auth.RotateCollector(c.Request.Context(), identity.User.ID, c.Param("id"))
	if errors.Is(err, auth.ErrInvalidCredentials) {
		respondError(c, http.StatusNotFound, "not_found", "Active collector not found")
		return
	}
	if err != nil {
		respondError(c, http.StatusInternalServerError, "rotation_failed", "Unable to rotate the collector credential")
		return
	}
	c.JSON(http.StatusOK, gin.H{"id": c.Param("id"), "credential": token, "credential_notice": "The previous credential no longer works. This one is shown once.", "ingest_url": s.cfg.PublicURL + "/api/v1/ingest/events"})
}

func (s *Server) revokeCollector(c *gin.Context) {
	if !isValidUUID(c.Param("id")) {
		respondError(c, http.StatusNotFound, "not_found", "Active collector not found")
		return
	}
	result, err := s.store.Pool.Exec(c.Request.Context(), `UPDATE collectors SET enabled=false,revoked_at=now() WHERE id=$1 AND user_id=$2 AND revoked_at IS NULL`, c.Param("id"), currentIdentity(c).User.ID)
	if err != nil || result.RowsAffected() == 0 {
		respondError(c, http.StatusNotFound, "not_found", "Active collector not found")
		return
	}
	_, _ = s.store.Pool.Exec(c.Request.Context(), `INSERT INTO security_events(user_id,event_type,detail) VALUES($1,'collector_revoked',$2)`, currentIdentity(c).User.ID, c.Param("id"))
	c.Status(http.StatusNoContent)
}

func (s *Server) integrations(c *gin.Context) {
	items := []gin.H{
		{"id": "opencode", "name": "OpenCode", "harness": "OpenCode", "status": "implemented", "mechanism": "Official stats --json and read-only local HTTP API", "historical": true, "live": "Passive snapshots; event streaming requires no agent reconfiguration", "configuration_required": false, "metrics": []string{"tokens", "cache", "reasoning", "models", "providers", "sessions", "tools", "harness_cost"}, "unavailable": []string{"request-level timing from aggregate stats", "provider quota unless explicitly exported"}},
		{"id": "claude-code", "name": "Claude Code", "harness": "Claude Code", "status": "requires_user_configuration", "mechanism": "Official OpenTelemetry metrics/logs over OTLP HTTP JSON", "historical": false, "live": true, "configuration_required": true, "metrics": []string{"tokens", "cache", "sessions", "requests", "request timing", "tools", "errors"}, "unavailable": []string{"prompts and responses by design"}},
		{"id": "gemini-cli", "name": "Gemini CLI", "harness": "Gemini CLI", "status": "requires_user_configuration", "mechanism": "Official OpenTelemetry over OTLP HTTP JSON", "historical": false, "live": true, "configuration_required": true, "metrics": []string{"tokens", "sessions", "requests", "tools", "errors"}, "unavailable": []string{"private account quota dashboards"}},
		{"id": "codex-cli", "name": "Codex CLI", "harness": "Codex CLI", "status": "requires_user_configuration", "mechanism": "Official OpenTelemetry logs over OTLP HTTP JSON, or an imported codex exec --json file", "historical": true, "live": true, "configuration_required": true, "metrics": []string{"tokens", "cache", "reasoning", "sessions", "requests", "tools", "errors"}, "unavailable": []string{"full request duration", "subscription limits"}},
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "verified_at": "2026-12-25", "opencode_go_quota_configured": s.cfg.OpenCodeGoAPIKey != "", "privacy": "All integrations use allowlisted metadata. Prompt, response, reasoning text, source, command arguments and credentials are never persisted."})
}
