package api

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

func (s *Server) createProject(c *gin.Context) {
	var input struct {
		Alias          string  `json:"alias" binding:"required,max=100"`
		ExternalID     string  `json:"external_id" binding:"required,max=256"`
		RepositoryPath *string `json:"repository_path" binding:"omitempty,max=4096"`
		HostID         *string `json:"host_id" binding:"omitempty,uuid"`
	}
	if err := decodeStrict(c, &input, 64<<10); err != nil {
		respondError(c, http.StatusBadRequest, "validation_error", "Invalid project fields")
		return
	}
	identity := currentIdentity(c)
	var repositoryPath any
	if input.RepositoryPath != nil && *input.RepositoryPath != "" {
		if identity.User.Role != "owner" && identity.User.Role != "admin" {
			respondError(c, http.StatusForbidden, "forbidden", "Only administrators can register local server repository paths")
			return
		}
		path, err := registeredRepository(*input.RepositoryPath, s.cfg.AllowedRepoRoots)
		if err != nil {
			respondError(c, http.StatusBadRequest, "invalid_repository", "Repository path must be an allowed existing Git work tree explicitly registered by you")
			return
		}
		repositoryPath = path
	}
	if input.HostID != nil {
		var exists bool
		_ = s.store.Pool.QueryRow(c.Request.Context(), `SELECT EXISTS(SELECT 1 FROM hosts WHERE id=$1 AND user_id=$2)`, *input.HostID, identity.User.ID).Scan(&exists)
		if !exists {
			respondError(c, http.StatusNotFound, "host_not_found", "Host not found")
			return
		}
	}
	var id string
	err := s.store.Pool.QueryRow(c.Request.Context(), `INSERT INTO projects(user_id,host_id,external_id,alias,repository_path) VALUES($1,$2,$3,$4,$5) ON CONFLICT(user_id,external_id) DO UPDATE SET alias=EXCLUDED.alias,repository_path=COALESCE(EXCLUDED.repository_path,projects.repository_path),host_id=COALESCE(EXCLUDED.host_id,projects.host_id) RETURNING id`, identity.User.ID, input.HostID, input.ExternalID, input.Alias, repositoryPath).Scan(&id)
	if err != nil {
		respondError(c, http.StatusInternalServerError, "database_error", "Unable to register project")
		return
	}
	c.JSON(http.StatusCreated, gin.H{"id": id})
}

func registeredRepository(input string, allowedRoots []string) (string, error) {
	if !filepath.IsAbs(input) || strings.ContainsRune(input, '\x00') || strings.HasPrefix(input, "-") {
		return "", errors.New("absolute path required")
	}
	resolved, err := filepath.EvalSymlinks(filepath.Clean(input))
	if err != nil {
		return "", err
	}
	if strings.HasPrefix(resolved, "-") {
		return "", errors.New("invalid path")
	}
	if len(allowedRoots) > 0 && !pathWithinRoots(resolved, allowedRoots) {
		return "", errors.New("repository path is outside allowed roots")
	}
	info, err := os.Stat(resolved)
	if err != nil || !info.IsDir() {
		return "", errors.New("not a directory")
	}
	if _, err := os.Stat(filepath.Join(resolved, ".git")); err != nil {
		return "", errors.New("not a Git work tree")
	}
	return resolved, nil
}

func pathWithinRoots(target string, roots []string) bool {
	for _, root := range roots {
		if !filepath.IsAbs(root) {
			continue
		}
		resolvedRoot, err := filepath.EvalSymlinks(filepath.Clean(root))
		if err != nil {
			continue
		}
		rel, err := filepath.Rel(resolvedRoot, target)
		if err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return true
		}
	}
	return false
}

func (s *Server) listProjects(c *gin.Context) {
	rows, err := s.store.Pool.Query(c.Request.Context(), `SELECT p.id,p.external_id,p.alias,p.host_id,h.name,p.collection_enabled,p.created_at,(SELECT count(*) FROM agent_sessions s WHERE s.project_id=p.id),(SELECT max(g.observed_at) FROM git_snapshots g WHERE g.project_id=p.id),p.repository_path IS NOT NULL FROM projects p LEFT JOIN hosts h ON h.id=p.host_id WHERE p.user_id=$1 ORDER BY p.alias`, currentIdentity(c).User.ID)
	if err != nil {
		respondError(c, http.StatusInternalServerError, "database_error", "Unable to load projects")
		return
	}
	defer rows.Close()
	items := []gin.H{}
	for rows.Next() {
		var id, external, alias string
		var hostID, hostName *string
		var enabled bool
		var created time.Time
		var sessions int
		var lastSnapshot *time.Time
		var repositoryRegistered bool
		if err := rows.Scan(&id, &external, &alias, &hostID, &hostName, &enabled, &created, &sessions, &lastSnapshot, &repositoryRegistered); err == nil {
			items = append(items, gin.H{"id": id, "external_id": external, "alias": alias, "host_id": hostID, "host_name": hostName, "collection_enabled": enabled, "created_at": created, "sessions": sessions, "last_git_snapshot_at": lastSnapshot, "repository_registered": repositoryRegistered})
		}
	}
	if s.rowsFailed(c, rows) {
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "attribution_note": "Repository activity observed during a session is not proof that an agent authored it. Commit messages and source diffs are not collected."})
}

func (s *Server) deleteProject(c *gin.Context) {
	if !isValidUUID(c.Param("id")) {
		respondError(c, http.StatusNotFound, "not_found", "Project not found")
		return
	}
	result, err := s.store.Pool.Exec(c.Request.Context(), `DELETE FROM projects WHERE id=$1 AND user_id=$2`, c.Param("id"), currentIdentity(c).User.ID)
	if err != nil || result.RowsAffected() == 0 {
		respondError(c, http.StatusNotFound, "not_found", "Project not found")
		return
	}
	c.Status(http.StatusNoContent)
}

type gitStats struct {
	Commits, Files           int
	LinesAdded, LinesRemoved int64
}

func collectGitStats(ctx context.Context, repository string, from, to time.Time) (gitStats, error) {
	var stats gitStats
	if strings.HasPrefix(repository, "-") || !filepath.IsAbs(repository) {
		return stats, errors.New("invalid repository path")
	}
	// Repository-local configuration is untrusted. Every setting that can start a
	// helper program (pager, diff drivers, signature checks, fsmonitor, transport)
	// is overridden on the command line, which has the highest precedence.
	command := exec.CommandContext(ctx, "git", "-c", "core.pager=cat", "-c", "diff.external=", "-c", "core.fsmonitor=false", "-c", "core.hooksPath=/dev/null", "-c", "safe.bareRepository=explicit", "-c", "log.showSignature=false", "-c", "gpg.program=/bin/false", "-c", "gpg.ssh.program=/bin/false", "-c", "gpg.x509.program=/bin/false", "-c", "core.sshCommand=/bin/false", "-C", repository, "log", "--no-show-signature", "--no-ext-diff", "--no-textconv", "--max-count=10000", "--since="+from.UTC().Format(time.RFC3339), "--until="+to.UTC().Format(time.RFC3339), "--format=@COMMIT@%H", "--numstat")
	command.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=/nonexistent", "LC_ALL=C", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1", "GIT_OPTIONAL_LOCKS=0", "GIT_TERMINAL_PROMPT=0", "GIT_NO_LAZY_FETCH=1", "GIT_ALLOW_PROTOCOL="}
	output := &cappedBuffer{limit: 8 << 20}
	command.Stdout = output
	if err := command.Run(); err != nil {
		if output.exceeded {
			return stats, errors.New("Git output exceeds safety limit")
		}
		return stats, errors.New("read-only Git log failed")
	}
	scanner := bufio.NewScanner(&output.Buffer)
	scanner.Buffer(make([]byte, 4096), 128<<10)
	for scanner.Scan() {
		line := scanner.Text()
		if strings.HasPrefix(line, "@COMMIT@") {
			stats.Commits++
			continue
		}
		parts := strings.SplitN(line, "\t", 3)
		if len(parts) != 3 {
			continue
		}
		added, err1 := strconv.ParseInt(parts[0], 10, 64)
		removed, err2 := strconv.ParseInt(parts[1], 10, 64)
		if err1 == nil && err2 == nil {
			stats.Files++
			stats.LinesAdded += added
			stats.LinesRemoved += removed
		}
	}
	return stats, scanner.Err()
}

type cappedBuffer struct {
	bytes.Buffer
	limit    int
	exceeded bool
}

func (b *cappedBuffer) Write(p []byte) (int, error) {
	if b.Len()+len(p) > b.limit {
		b.exceeded = true
		return 0, errors.New("output limit exceeded")
	}
	return b.Buffer.Write(p)
}

func (s *Server) gitSnapshot(c *gin.Context) {
	if !isValidUUID(c.Param("id")) {
		respondError(c, http.StatusNotFound, "not_found", "Registered repository not found")
		return
	}
	var input struct {
		From time.Time `json:"from" binding:"required"`
		To   time.Time `json:"to" binding:"required"`
	}
	if err := decodeStrict(c, &input, 16<<10); err != nil || input.From.After(input.To) || input.To.Sub(input.From) > 366*24*time.Hour {
		respondError(c, http.StatusBadRequest, "invalid_date_range", "A chronological range of up to 366 days is required")
		return
	}
	identity := currentIdentity(c)
	var repository string
	if err := s.store.Pool.QueryRow(c.Request.Context(), `SELECT repository_path FROM projects WHERE id=$1 AND user_id=$2 AND collection_enabled AND repository_path IS NOT NULL`, c.Param("id"), identity.User.ID).Scan(&repository); err != nil {
		respondError(c, http.StatusNotFound, "not_found", "Registered repository not found")
		return
	}
	// Re-resolve on every run: the allowlist or a symlink may have changed since
	// the repository was registered.
	resolved, err := registeredRepository(repository, s.cfg.AllowedRepoRoots)
	if err != nil {
		respondError(c, http.StatusConflict, "invalid_repository", "The registered repository is no longer an allowed Git work tree")
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 20*time.Second)
	defer cancel()
	stats, err := collectGitStats(ctx, resolved, input.From, input.To)
	if err != nil {
		respondError(c, http.StatusBadGateway, "git_failed", "Unable to read repository statistics within the safety limits")
		return
	}
	var id int64
	err = s.store.Pool.QueryRow(c.Request.Context(), `INSERT INTO git_snapshots(project_id,user_id,from_at,to_at,commits,files_changed,lines_added,lines_removed) VALUES($1,$2,$3,$4,$5,$6,$7,$8) RETURNING id`, c.Param("id"), identity.User.ID, input.From, input.To, stats.Commits, stats.Files, stats.LinesAdded, stats.LinesRemoved).Scan(&id)
	if err != nil {
		respondError(c, http.StatusInternalServerError, "database_error", "Unable to save Git snapshot")
		return
	}
	c.JSON(http.StatusCreated, gin.H{"id": id, "from": input.From, "to": input.To, "commits": stats.Commits, "files_changed": stats.Files, "lines_added": stats.LinesAdded, "lines_removed": stats.LinesRemoved, "attribution": "observed_repository_activity"})
}

func (s *Server) listGitSnapshots(c *gin.Context) {
	rows, err := s.store.Pool.Query(c.Request.Context(), `SELECT g.id,g.project_id,p.alias,g.observed_at,g.from_at,g.to_at,g.commits,g.files_changed,g.lines_added,g.lines_removed,g.attribution FROM git_snapshots g JOIN projects p ON p.id=g.project_id WHERE g.user_id=$1 ORDER BY g.observed_at DESC LIMIT 500`, currentIdentity(c).User.ID)
	if err != nil {
		respondError(c, http.StatusInternalServerError, "database_error", "Unable to load Git history")
		return
	}
	defer rows.Close()
	items := []gin.H{}
	for rows.Next() {
		var id int64
		var projectID, alias, attribution string
		var observed, from, to time.Time
		var commits, files int
		var added, removed int64
		if err := rows.Scan(&id, &projectID, &alias, &observed, &from, &to, &commits, &files, &added, &removed, &attribution); err == nil {
			items = append(items, gin.H{"id": id, "project_id": projectID, "project": alias, "observed_at": observed, "from": from, "to": to, "commits": commits, "files_changed": files, "lines_added": added, "lines_removed": removed, "attribution": attribution})
		}
	}
	if s.rowsFailed(c, rows) {
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "quality_note": "Lines, files and commits describe activity, not productivity or correctness."})
}
