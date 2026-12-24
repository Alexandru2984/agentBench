package api

import (
	"encoding/json"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

var (
	tagPattern         = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,31}$`)
	allowedSavedRoutes = map[string]bool{"/": true, "/live": true, "/sessions": true, "/analytics/tokens": true, "/analytics/models": true, "/projects": true, "/resources": true, "/subscriptions": true, "/budgets": true}
)

func (s *Server) updateSessionAnnotation(c *gin.Context) {
	sessionID := c.Param("id")
	if !isValidUUID(sessionID) {
		respondError(c, http.StatusNotFound, "not_found", "Session not found")
		return
	}
	var input struct {
		Starred bool     `json:"starred"`
		Tags    []string `json:"tags"`
		Note    string   `json:"note" binding:"max=500"`
	}
	if err := decodeStrict(c, &input, 16<<10); err != nil {
		respondError(c, http.StatusBadRequest, "validation_error", "Invalid session annotation")
		return
	}
	if len(input.Tags) > 10 {
		respondError(c, http.StatusBadRequest, "validation_error", "A session may have at most 10 tags")
		return
	}
	cleanTags := make([]string, 0, len(input.Tags))
	seen := map[string]bool{}
	for _, rawTag := range input.Tags {
		tag := strings.ToLower(strings.TrimSpace(rawTag))
		if tag == "" {
			continue
		}
		if !tagPattern.MatchString(tag) {
			respondError(c, http.StatusBadRequest, "validation_error", "Tags must be 1–32 ASCII letters, digits, dashes or underscores")
			return
		}
		if !seen[tag] {
			seen[tag] = true
			cleanTags = append(cleanTags, tag)
		}
	}
	cleanNote := strings.TrimSpace(input.Note)
	identity := currentIdentity(c)
	var owns bool
	if err := s.store.Pool.QueryRow(c.Request.Context(), `SELECT EXISTS(SELECT 1 FROM agent_sessions WHERE id=$1 AND user_id=$2)`, sessionID, identity.User.ID).Scan(&owns); err != nil || !owns {
		respondError(c, http.StatusNotFound, "not_found", "Session not found")
		return
	}
	_, err := s.store.Pool.Exec(c.Request.Context(), `INSERT INTO session_annotations(session_id,user_id,starred,tags,note,updated_at) VALUES($1,$2,$3,$4,$5,now()) ON CONFLICT(session_id) DO UPDATE SET starred=EXCLUDED.starred,tags=EXCLUDED.tags,note=EXCLUDED.note,updated_at=now()`, sessionID, identity.User.ID, input.Starred, cleanTags, cleanNote)
	if err != nil {
		respondError(c, http.StatusInternalServerError, "database_error", "Unable to save session annotation")
		return
	}
	c.JSON(http.StatusOK, gin.H{"session_id": sessionID, "starred": input.Starred, "tags": cleanTags, "note": cleanNote})
}

func (s *Server) listSavedViews(c *gin.Context) {
	rows, err := s.store.Pool.Query(c.Request.Context(), `SELECT id,name,route,filters,created_at FROM saved_views WHERE user_id=$1 ORDER BY name`, currentIdentity(c).User.ID)
	if err != nil {
		respondError(c, http.StatusInternalServerError, "database_error", "Unable to load saved views")
		return
	}
	defer rows.Close()
	items := []gin.H{}
	for rows.Next() {
		var id, name, route string
		var filters json.RawMessage
		var created time.Time
		if rows.Scan(&id, &name, &route, &filters, &created) == nil {
			items = append(items, gin.H{"id": id, "name": name, "route": route, "filters": filters, "created_at": created})
		}
	}
	if s.rowsFailed(c, rows) {
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (s *Server) createSavedView(c *gin.Context) {
	var input struct {
		Name    string            `json:"name" binding:"required,min=1,max=80"`
		Route   string            `json:"route" binding:"required,max=80"`
		Filters map[string]string `json:"filters"`
	}
	if err := decodeStrict(c, &input, 16<<10); err != nil || !allowedSavedRoutes[input.Route] {
		respondError(c, http.StatusBadRequest, "validation_error", "Valid view name and supported route are required")
		return
	}
	allowedKeys := map[string]bool{"from": true, "to": true, "provider": true, "model": true, "harness": true, "project": true, "host": true}
	cleanFilters := map[string]string{}
	for k, v := range input.Filters {
		if allowedKeys[k] && len(v) <= 256 {
			cleanFilters[k] = strings.TrimSpace(v)
		}
	}
	identity := currentIdentity(c)
	var count int
	if err := s.store.Pool.QueryRow(c.Request.Context(), `SELECT count(*) FROM saved_views WHERE user_id=$1`, identity.User.ID).Scan(&count); err == nil && count >= 25 {
		respondError(c, http.StatusConflict, "limit_reached", "Maximum of 25 saved views reached")
		return
	}
	encoded, _ := json.Marshal(cleanFilters)
	var id string
	err := s.store.Pool.QueryRow(c.Request.Context(), `INSERT INTO saved_views(user_id,name,route,filters) VALUES($1,$2,$3,$4) ON CONFLICT(user_id,name) DO UPDATE SET route=EXCLUDED.route,filters=EXCLUDED.filters RETURNING id`, identity.User.ID, strings.TrimSpace(input.Name), input.Route, encoded).Scan(&id)
	if err != nil {
		respondError(c, http.StatusInternalServerError, "database_error", "Unable to save view")
		return
	}
	c.JSON(http.StatusCreated, gin.H{"id": id, "name": strings.TrimSpace(input.Name), "route": input.Route, "filters": cleanFilters})
}

func (s *Server) deleteSavedView(c *gin.Context) {
	if !isValidUUID(c.Param("id")) {
		respondError(c, http.StatusNotFound, "not_found", "Saved view not found")
		return
	}
	cmd, err := s.store.Pool.Exec(c.Request.Context(), `DELETE FROM saved_views WHERE id=$1 AND user_id=$2`, c.Param("id"), currentIdentity(c).User.ID)
	if err != nil || cmd.RowsAffected() == 0 {
		respondError(c, http.StatusNotFound, "not_found", "Saved view not found")
		return
	}
	c.Status(http.StatusNoContent)
}
