package api

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/Alexandru2984/agentbench/internal/auth"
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
	if s.rowsFailed(c, rows) {
		return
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
		Timezone               string `json:"timezone" binding:"required,max=64"`
	}
	if err := decodeStrict(c, &input, 16<<10); err != nil || userTimezone(input.Timezone) != input.Timezone {
		respondError(c, http.StatusBadRequest, "validation_error", "Invalid settings; the timezone must be an IANA name such as Europe/Bucharest")
		return
	}
	identity := currentIdentity(c)
	var knownZone bool
	if err := s.store.Pool.QueryRow(c.Request.Context(), `SELECT EXISTS(SELECT 1 FROM pg_timezone_names WHERE name=$1)`, input.Timezone).Scan(&knownZone); err != nil || !knownZone {
		respondError(c, http.StatusBadRequest, "validation_error", "The database does not support this timezone")
		return
	}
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

func (s *Server) deleteData(c *gin.Context) {
	var input struct {
		Scope        string `json:"scope" binding:"required,oneof=project host integration all"`
		ID           string `json:"id" binding:"max=256"`
		Confirmation string `json:"confirmation" binding:"required,eq=DELETE"`
		Password     string `json:"password" binding:"max=1024"`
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
	if input.Scope == "all" {
		s.deleteEverything(c, identity, input.Password)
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
		tx, beginErr := s.store.Pool.Begin(c.Request.Context())
		if beginErr != nil {
			err = beginErr
			break
		}
		defer func() { _ = tx.Rollback(c.Request.Context()) }()
		for _, query := range []string{`DELETE FROM usage_events WHERE user_id=$1 AND source=$2`, `DELETE FROM daily_usage WHERE user_id=$1 AND source=$2`, `DELETE FROM agent_sessions WHERE user_id=$1 AND source=$2`} {
			sourceID := input.ID
			if strings.HasPrefix(query, `DELETE FROM agent_sessions`) {
				sourceID = sessionSource(input.ID)
			}
			command, execErr := tx.Exec(c.Request.Context(), query, identity.User.ID, sourceID)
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
		if err == nil {
			err = tx.Commit(c.Request.Context())
		}
	default:
		err = fmt.Errorf("unsupported deletion scope")
	}
	if err != nil {
		respondError(c, http.StatusInternalServerError, "deletion_failed", "Unable to delete the selected data")
		return
	}
	c.JSON(http.StatusOK, gin.H{"deleted": true, "scope": input.Scope, "backup_note": "Previously created backups may retain deleted telemetry until their own expiration."})
}

// ownedTables lists every table a workspace purge clears. Children cascade.
var ownedTables = []string{"usage_events", "agent_sessions", "daily_usage", "resource_samples", "git_snapshots", "quality_reports", "benchmark_runs", "benchmark_definitions", "quota_snapshots", "subscriptions", "pricing_rates", "budget_rules", "webhooks", "share_links", "saved_views", "imports", "notifications", "projects", "collectors", "hosts"}

// deleteEverything removes a member account, or purges the workspace of the
// owner. The owner row always survives: removing it would leave the instance
// without an owner and reopen first-owner creation to whoever arrives next.
func (s *Server) deleteEverything(c *gin.Context, identity auth.Identity, password string) {
	ctx := c.Request.Context()
	if !s.limiter.allow("reauth:"+identity.User.ID, 5, 10*time.Minute) {
		respondError(c, http.StatusTooManyRequests, "rate_limited", "Too many confirmation attempts; try again later")
		return
	}
	if err := s.auth.ConfirmPassword(ctx, identity.User.ID, password); err != nil {
		if errors.Is(err, auth.ErrInvalidCredentials) {
			respondError(c, http.StatusForbidden, "password_required", "Your current password is required to delete everything")
			return
		}
		respondError(c, http.StatusServiceUnavailable, "deletion_failed", "Unable to confirm your password right now")
		return
	}
	accountDeleted := identity.User.Role != "owner"
	tx, err := s.store.Pool.Begin(ctx)
	if err != nil {
		respondError(c, http.StatusInternalServerError, "deletion_failed", "Unable to delete the selected data")
		return
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if accountDeleted {
		_, err = tx.Exec(ctx, `DELETE FROM users WHERE id=$1 AND role<>'owner'`, identity.User.ID)
	} else {
		for _, table := range ownedTables {
			if _, err = tx.Exec(ctx, `DELETE FROM `+table+` WHERE user_id=$1`, identity.User.ID); err != nil {
				break
			}
		}
		if err == nil {
			_, err = tx.Exec(ctx, `INSERT INTO security_events(user_id,event_type) VALUES($1,'workspace_purged')`, identity.User.ID)
		}
	}
	if err == nil {
		err = tx.Commit(ctx)
	}
	if err != nil {
		s.logger.Error("workspace deletion failed", "error", err)
		respondError(c, http.StatusInternalServerError, "deletion_failed", "Unable to delete the selected data")
		return
	}
	if accountDeleted {
		s.sse.disconnectUser(identity.User.ID)
		s.clearSessionCookie(c)
	}
	c.JSON(http.StatusOK, gin.H{"deleted": true, "scope": "all", "account_deleted": accountDeleted, "backup_note": "Previously created backups may retain deleted telemetry until their own expiration."})
}

func (s *Server) listUsers(c *gin.Context) {
	rows, err := s.store.Pool.Query(c.Request.Context(), `SELECT u.id,u.email,u.role,u.active,u.locale,u.timezone,u.created_at,t.enabled_at IS NOT NULL FROM users u LEFT JOIN user_totp t ON t.user_id=u.id ORDER BY u.created_at`)
	if err != nil {
		respondError(c, http.StatusInternalServerError, "database_error", "Unable to load users")
		return
	}
	defer rows.Close()
	items := []gin.H{}
	for rows.Next() {
		var id, email, role, locale, timezone string
		var active, twoFactor bool
		var created time.Time
		if err := rows.Scan(&id, &email, &role, &active, &locale, &timezone, &created, &twoFactor); err == nil {
			items = append(items, gin.H{"id": id, "email": email, "role": role, "active": active, "locale": locale, "timezone": timezone, "created_at": created, "two_factor": twoFactor})
		}
	}
	if s.rowsFailed(c, rows) {
		return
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
