package api

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

func (s *Server) listNotifications(c *gin.Context) {
	rows, err := s.store.Pool.Query(c.Request.Context(), `SELECT id,severity,title,message,read_at,created_at FROM notifications WHERE user_id=$1 ORDER BY created_at DESC LIMIT 200`, currentIdentity(c).User.ID)
	if err != nil {
		respondError(c, http.StatusInternalServerError, "database_error", "Unable to load notifications")
		return
	}
	defer rows.Close()
	items := []gin.H{}
	for rows.Next() {
		var id, severity, title, message string
		var read *time.Time
		var created time.Time
		if err := rows.Scan(&id, &severity, &title, &message, &read, &created); err == nil {
			items = append(items, gin.H{"id": id, "severity": severity, "title": title, "message": message, "read_at": read, "created_at": created})
		}
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (s *Server) markNotificationRead(c *gin.Context) {
	if !isValidUUID(c.Param("id")) {
		respondError(c, http.StatusNotFound, "not_found", "Notification not found")
		return
	}
	result, err := s.store.Pool.Exec(c.Request.Context(), `UPDATE notifications SET read_at=now() WHERE id=$1 AND user_id=$2`, c.Param("id"), currentIdentity(c).User.ID)
	if err != nil || result.RowsAffected() == 0 {
		respondError(c, http.StatusNotFound, "not_found", "Notification not found")
		return
	}
	c.JSON(http.StatusOK, gin.H{"read": true})
}

func (s *Server) markAllNotificationsRead(c *gin.Context) {
	cmd, err := s.store.Pool.Exec(c.Request.Context(), `UPDATE notifications SET read_at=now() WHERE user_id=$1 AND read_at IS NULL`, currentIdentity(c).User.ID)
	if err != nil {
		respondError(c, http.StatusInternalServerError, "database_error", "Unable to mark notifications read")
		return
	}
	c.JSON(http.StatusOK, gin.H{"updated": cmd.RowsAffected()})
}

func (s *Server) getSettings(c *gin.Context) {
	identity := currentIdentity(c)
	var resourceDays, eventDays, aggregateDays int
	var anonymize, emailEnabled bool
	err := s.store.Pool.QueryRow(c.Request.Context(), `INSERT INTO settings(user_id) VALUES($1) ON CONFLICT(user_id) DO NOTHING RETURNING retention_resource_days`, identity.User.ID).Scan(&resourceDays)
	// Query separately because INSERT ON CONFLICT DO NOTHING returns no row for existing settings.
	err = s.store.Pool.QueryRow(c.Request.Context(), `SELECT retention_resource_days,retention_event_days,retention_aggregate_days,anonymize_projects,email_enabled FROM settings WHERE user_id=$1`, identity.User.ID).Scan(&resourceDays, &eventDays, &aggregateDays, &anonymize, &emailEnabled)
	if err != nil {
		respondError(c, http.StatusInternalServerError, "database_error", "Unable to load settings")
		return
	}
	c.JSON(http.StatusOK, gin.H{"retention_resource_days": resourceDays, "retention_event_days": eventDays, "retention_aggregate_days": aggregateDays, "anonymize_projects": anonymize, "email_enabled": emailEnabled, "locale": identity.User.Locale, "timezone": identity.User.Timezone, "email_configured": s.cfg.ResendAPIKey != "", "registration_enabled": false})
}

func (s *Server) updateSettings(c *gin.Context) {
	var input struct {
		RetentionResourceDays  int    `json:"retention_resource_days" binding:"required,gte=1,lte=365"`
		RetentionEventDays     int    `json:"retention_event_days" binding:"required,gte=1,lte=3650"`
		RetentionAggregateDays int    `json:"retention_aggregate_days" binding:"required,gte=30,lte=3650"`
		AnonymizeProjects      bool   `json:"anonymize_projects"`
		EmailEnabled           bool   `json:"email_enabled"`
		Locale                 string `json:"locale" binding:"required,oneof=en ro"`
		Timezone               string `json:"timezone" binding:"required,oneof=UTC Europe/Bucharest"`
	}
	if err := decodeStrict(c, &input, 16<<10); err != nil {
		respondError(c, http.StatusBadRequest, "validation_error", "Invalid settings")
		return
	}
	identity := currentIdentity(c)
	tx, err := s.store.Pool.Begin(c.Request.Context())
	if err != nil {
		respondError(c, http.StatusInternalServerError, "database_error", "Unable to update settings")
		return
	}
	defer func() { _ = tx.Rollback(c.Request.Context()) }()
	if _, err := tx.Exec(c.Request.Context(), `INSERT INTO settings(user_id,retention_resource_days,retention_event_days,retention_aggregate_days,anonymize_projects,email_enabled) VALUES($1,$2,$3,$4,$5,$6) ON CONFLICT(user_id) DO UPDATE SET retention_resource_days=EXCLUDED.retention_resource_days,retention_event_days=EXCLUDED.retention_event_days,retention_aggregate_days=EXCLUDED.retention_aggregate_days,anonymize_projects=EXCLUDED.anonymize_projects,email_enabled=EXCLUDED.email_enabled,updated_at=now()`, identity.User.ID, input.RetentionResourceDays, input.RetentionEventDays, input.RetentionAggregateDays, input.AnonymizeProjects, input.EmailEnabled); err != nil {
		respondError(c, http.StatusInternalServerError, "database_error", "Unable to update settings")
		return
	}
	if _, err := tx.Exec(c.Request.Context(), `UPDATE users SET locale=$1,timezone=$2,updated_at=now() WHERE id=$3`, input.Locale, input.Timezone, identity.User.ID); err != nil {
		respondError(c, http.StatusInternalServerError, "database_error", "Unable to update settings")
		return
	}
	if err := tx.Commit(c.Request.Context()); err != nil {
		respondError(c, http.StatusInternalServerError, "database_error", "Unable to update settings")
		return
	}
	c.JSON(http.StatusOK, gin.H{"updated": true})
}

func (s *Server) runRetention(c *gin.Context) {
	result, err := s.applyRetention(c.Request.Context(), currentIdentity(c).User.ID)
	if err != nil {
		s.logger.Error("retention failed", "error", err)
		respondError(c, http.StatusInternalServerError, "retention_failed", "Retention did not complete")
		return
	}
	c.JSON(http.StatusOK, result)
}

func (s *Server) applyRetention(ctx context.Context, userID string) (map[string]any, error) {
	var resourceDays, eventDays, aggregateDays int
	var tz string
	if err := s.store.Pool.QueryRow(ctx, `SELECT s.retention_resource_days,s.retention_event_days,s.retention_aggregate_days,u.timezone FROM settings s JOIN users u ON u.id=s.user_id WHERE s.user_id=$1`, userID).Scan(&resourceDays, &eventDays, &aggregateDays, &tz); err != nil {
		return nil, err
	}
	zone := userTimezone(tz)
	result := map[string]any{"resource_deleted": 0, "events_deleted": 0, "aggregates_deleted": 0, "batch_limit": 5000}
	// Aggregate detailed events before expiring them. Unknown values remain NULL.
	_, err := s.store.Pool.Exec(ctx, `INSERT INTO daily_usage(user_id,day,host_id,project_id,harness,provider,model,source,input_tokens,output_tokens,cache_read_tokens,cache_write_tokens,reasoning_tokens,steps,harness_cost_micros,data_quality) SELECT user_id,(observed_at AT TIME ZONE '`+zone+`')::date,host_id,project_id,harness,coalesce(provider,''),coalesce(model,''),'event-rollup',sum(input_tokens),sum(output_tokens),sum(cache_read_tokens),sum(cache_write_tokens),sum(reasoning_tokens),sum(request_count),sum(harness_cost_micros),'calculated' FROM usage_events WHERE user_id=$1 AND observed_at<now()-make_interval(days => $2::int) AND source<>'opencode-api' GROUP BY user_id,(observed_at AT TIME ZONE '`+zone+`')::date,host_id,project_id,harness,provider,model ON CONFLICT(user_id,day,source,harness,provider,model,host_id,project_id) DO UPDATE SET input_tokens=EXCLUDED.input_tokens,output_tokens=EXCLUDED.output_tokens,cache_read_tokens=EXCLUDED.cache_read_tokens,cache_write_tokens=EXCLUDED.cache_write_tokens,reasoning_tokens=EXCLUDED.reasoning_tokens,steps=EXCLUDED.steps,harness_cost_micros=EXCLUDED.harness_cost_micros,updated_at=now()`, userID, eventDays)
	if err != nil {
		return result, err
	}
	for _, job := range []struct {
		name  string
		query string
		days  int
	}{
		{"resource_deleted", `DELETE FROM resource_samples WHERE id IN (SELECT id FROM resource_samples WHERE user_id=$1 AND observed_at<now()-make_interval(days => $2::int) LIMIT 5000)`, resourceDays},
		{"events_deleted", `DELETE FROM usage_events WHERE id IN (SELECT id FROM usage_events WHERE user_id=$1 AND observed_at<now()-make_interval(days => $2::int) AND source<>'opencode-api' LIMIT 5000)`, eventDays},
		{"aggregates_deleted", `DELETE FROM daily_usage WHERE id IN (SELECT id FROM daily_usage WHERE user_id=$1 AND day<current_date-make_interval(days => $2::int) LIMIT 5000)`, aggregateDays},
	} {
		deleted := 0
		for batch := 0; batch < 20; batch++ {
			command, err := s.store.Pool.Exec(ctx, job.query, userID, job.days)
			if err != nil {
				return result, err
			}
			deleted += int(command.RowsAffected())
			if command.RowsAffected() < 5000 {
				break
			}
		}
		result[job.name] = deleted
	}
	return result, nil
}

func (s *Server) deleteData(c *gin.Context) {
	var input struct {
		Scope        string `json:"scope" binding:"required,oneof=project host integration all"`
		ID           string `json:"id" binding:"max=256"`
		Confirmation string `json:"confirmation" binding:"required,eq=DELETE"`
	}
	if err := decodeStrict(c, &input, 16<<10); err != nil {
		respondError(c, http.StatusBadRequest, "confirmation_required", "Specify scope and confirmation=DELETE")
		return
	}
	identity := currentIdentity(c)
	if input.Scope != "all" && input.ID == "" {
		respondError(c, http.StatusBadRequest, "validation_error", "A project, host or integration identifier is required")
		return
	}
	var err error
	switch input.Scope {
	case "project", "host":
		if !isValidUUID(input.ID) {
			respondError(c, http.StatusBadRequest, "validation_error", "A valid UUID identifier is required for project or host deletion")
			return
		}
		table := "projects"
		column := "project_id"
		if input.Scope == "host" {
			table, column = "hosts", "host_id"
		}
		tx, beginErr := s.store.Pool.Begin(c.Request.Context())
		if beginErr != nil {
			err = beginErr
			break
		}
		defer func() { _ = tx.Rollback(c.Request.Context()) }()
		queries := []string{
			`DELETE FROM usage_events WHERE user_id=$1 AND ` + column + `=$2`,
			`DELETE FROM agent_sessions WHERE user_id=$1 AND ` + column + `=$2`,
			`DELETE FROM daily_usage WHERE user_id=$1 AND ` + column + `=$2`,
		}
		if input.Scope == "project" {
			queries = append(queries, `DELETE FROM git_snapshots WHERE user_id=$1 AND project_id=$2`, `DELETE FROM quality_reports WHERE user_id=$1 AND project_id=$2`)
		}
		queries = append(queries, `DELETE FROM `+table+` WHERE id=$2 AND user_id=$1`)
		var affected int64
		for _, query := range queries {
			command, execErr := tx.Exec(c.Request.Context(), query, identity.User.ID, input.ID)
			err = execErr
			if err != nil {
				break
			}
			affected = command.RowsAffected()
		}
		if err == nil && affected == 0 {
			respondError(c, http.StatusNotFound, "not_found", "No owned data matched the deletion scope")
			return
		}
		if err == nil {
			err = tx.Commit(c.Request.Context())
		}
	case "integration":
		var totalAffected int64
		for _, query := range []string{`DELETE FROM usage_events WHERE user_id=$1 AND source=$2`, `DELETE FROM daily_usage WHERE user_id=$1 AND source=$2`, `DELETE FROM agent_sessions WHERE user_id=$1 AND source=$2`} {
			command, execErr := s.store.Pool.Exec(c.Request.Context(), query, identity.User.ID, input.ID)
			if execErr != nil {
				err = execErr
				break
			}
			totalAffected += command.RowsAffected()
		}
		if err == nil && totalAffected == 0 {
			respondError(c, http.StatusNotFound, "not_found", "No owned data matched the integration source")
			return
		}
	case "all":
		_, err = s.store.Pool.Exec(c.Request.Context(), `DELETE FROM users WHERE id=$1`, identity.User.ID)
	default:
		err = fmt.Errorf("unsupported deletion scope")
	}
	if err != nil {
		respondError(c, http.StatusInternalServerError, "deletion_failed", "Unable to delete the selected data")
		return
	}
	if input.Scope == "all" {
		s.clearSessionCookie(c)
	}
	c.JSON(http.StatusOK, gin.H{"deleted": true, "scope": input.Scope, "backup_note": "Previously created backups may retain deleted telemetry until their own expiration."})
}

func (s *Server) listUsers(c *gin.Context) {
	rows, err := s.store.Pool.Query(c.Request.Context(), `SELECT id,email,role,active,locale,timezone,created_at FROM users ORDER BY created_at`)
	if err != nil {
		respondError(c, http.StatusInternalServerError, "database_error", "Unable to load users")
		return
	}
	defer rows.Close()
	items := []gin.H{}
	for rows.Next() {
		var id, email, role, locale, timezone string
		var active bool
		var created time.Time
		if err := rows.Scan(&id, &email, &role, &active, &locale, &timezone, &created); err == nil {
			items = append(items, gin.H{"id": id, "email": email, "role": role, "active": active, "locale": locale, "timezone": timezone, "created_at": created})
		}
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (s *Server) createUser(c *gin.Context) {
	identity := currentIdentity(c)
	if identity.User.Role != "owner" {
		respondError(c, http.StatusForbidden, "forbidden", "Only the owner can create new accounts")
		return
	}
	var input struct {
		Email    string `json:"email" binding:"required,email,max=320"`
		Password string `json:"password" binding:"required,min=12,max=1024"`
		Role     string `json:"role" binding:"required,oneof=admin member"`
	}
	if err := decodeStrict(c, &input, 16<<10); err != nil {
		respondError(c, http.StatusBadRequest, "validation_error", "Valid email, password (12+ chars) and role (admin or member) are required")
		return
	}
	user, err := s.auth.CreateUser(c.Request.Context(), input.Email, input.Password, input.Role)
	if err != nil {
		respondError(c, http.StatusConflict, "user_exists", "Unable to create user; email may already be registered")
		return
	}
	_, _ = s.store.Pool.Exec(c.Request.Context(), `INSERT INTO security_events(user_id,event_type,detail) VALUES($1,'admin_user_created',$2)`, identity.User.ID, fmt.Sprintf("target=%s role=%s", user.ID, user.Role))
	c.JSON(http.StatusCreated, gin.H{"user": user})
}

func (s *Server) updateUser(c *gin.Context) {
	targetID := c.Param("id")
	if !isValidUUID(targetID) {
		respondError(c, http.StatusNotFound, "not_found", "User not found")
		return
	}
	var input struct {
		Role   string `json:"role" binding:"required,oneof=owner admin member"`
		Active bool   `json:"active"`
	}
	if err := decodeStrict(c, &input, 16<<10); err != nil {
		respondError(c, http.StatusBadRequest, "validation_error", "Invalid user settings")
		return
	}
	identity := currentIdentity(c)
	var targetRole string
	if err := s.store.Pool.QueryRow(c.Request.Context(), `SELECT role FROM users WHERE id=$1`, targetID).Scan(&targetRole); err != nil {
		respondError(c, http.StatusNotFound, "not_found", "User not found")
		return
	}
	if targetRole == "owner" && (input.Role != "owner" || !input.Active) {
		respondError(c, http.StatusConflict, "owner_lockout_prevented", "The owner account cannot be demoted or disabled")
		return
	}
	if targetID == identity.User.ID && (!input.Active || input.Role != identity.User.Role) {
		respondError(c, http.StatusConflict, "self_lockout_prevented", "You cannot remove your own access or current role")
		return
	}
	if identity.User.Role != "owner" {
		if input.Role == "owner" || input.Role == "admin" || targetRole == "admin" || targetRole == "owner" {
			respondError(c, http.StatusForbidden, "forbidden", "Only the owner can assign or modify administrator roles")
			return
		}
	}
	result, err := s.store.Pool.Exec(c.Request.Context(), `UPDATE users SET role=$1,active=$2,updated_at=now() WHERE id=$3`, input.Role, input.Active, targetID)
	if err != nil || result.RowsAffected() == 0 {
		respondError(c, http.StatusNotFound, "not_found", "User not found")
		return
	}
	if !input.Active {
		_, _ = s.store.Pool.Exec(c.Request.Context(), `DELETE FROM auth_sessions WHERE user_id=$1`, targetID)
		s.sse.disconnectUser(targetID)
	}
	_, _ = s.store.Pool.Exec(c.Request.Context(), `INSERT INTO security_events(user_id,event_type,detail) VALUES($1,'admin_user_updated',$2)`, identity.User.ID, fmt.Sprintf("target=%s role=%s active=%t", targetID, input.Role, input.Active))
	c.JSON(http.StatusOK, gin.H{"updated": true})
}
