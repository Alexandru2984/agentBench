package api

import (
	"net/http"
	"runtime"
	"runtime/debug"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
)

var startedAt = time.Now()

// buildRevision identifies the running code, which is the first thing to check
// when a deployed instance does not behave like the repository.
func buildRevision() (string, string) {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return "unknown", ""
	}
	revision, built := "unknown", ""
	for _, setting := range info.Settings {
		switch setting.Key {
		case "vcs.revision":
			revision = setting.Value
		case "vcs.time":
			built = setting.Value
		}
	}
	return revision, built
}

func (s *Server) systemStatus(c *gin.Context) {
	ctx := c.Request.Context()
	var databaseBytes int64
	var migration, postgres string
	if err := s.store.Pool.QueryRow(ctx, `SELECT pg_database_size(current_database()),(SELECT max(version)::text FROM schema_migrations),current_setting('server_version')`).Scan(&databaseBytes, &migration, &postgres); err != nil {
		s.logger.Error("system status failed", "error", err)
		respondError(c, http.StatusInternalServerError, "database_error", "Unable to load system status")
		return
	}
	type table struct {
		Name  string `json:"name"`
		Bytes int64  `json:"bytes"`
		Rows  int64  `json:"rows_estimate"`
	}
	rows, err := s.store.Pool.Query(ctx, `SELECT c.relname::text,pg_total_relation_size(c.oid),greatest(c.reltuples,0)::bigint FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace WHERE n.nspname=current_schema() AND c.relkind='r' ORDER BY 2 DESC LIMIT 8`)
	var tables []table
	if err == nil {
		tables, err = pgx.CollectRows(rows, pgx.RowToStructByPos[table])
	}
	if err != nil {
		respondError(c, http.StatusInternalServerError, "database_error", "Unable to load storage details")
		return
	}
	var memory runtime.MemStats
	runtime.ReadMemStats(&memory)
	revision, built := buildRevision()
	pool := s.store.Pool.Stat()
	c.JSON(http.StatusOK, gin.H{
		"revision": revision, "revision_time": built, "go_version": runtime.Version(), "postgres_version": postgres, "schema_version": migration,
		"uptime_seconds": int64(time.Since(startedAt).Seconds()), "memory_bytes": memory.Sys, "goroutines": runtime.NumGoroutine(),
		"queue_depth": len(s.ingest), "queue_capacity": cap(s.ingest), "db_connections": pool.TotalConns(), "db_connections_max": pool.MaxConns(),
		"database_bytes": databaseBytes, "tables": tables,
		"features": gin.H{"email": s.cfg.ResendAPIKey != "", "encryption": s.secrets.Available(), "opencode_go_quota": s.cfg.OpenCodeGoAPIKey != ""},
	})
}
