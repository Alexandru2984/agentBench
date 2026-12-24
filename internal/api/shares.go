package api

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"html"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
)

const (
	maxSharesPerUser = 10
	shareCacheTTL    = 5 * time.Minute
)

var shareTokenPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{32}$`)

type shareLink struct {
	ID         string
	UserID     string
	Timezone   string
	Title      string
	RangeDays  int
	ShowModels bool
	ShowCost   bool
}

// shareCache bounds the database work that anonymous visitors can cause: one
// computation at a time and one result per link every five minutes. Revocation
// is unaffected because the token itself is checked on every request.
type shareCache struct {
	mu      sync.Mutex
	entries map[string]shareCacheEntry
}

type shareCacheEntry struct {
	recap   recap
	expires time.Time
}

func (s *Server) listShares(c *gin.Context) {
	rows, err := s.store.Pool.Query(c.Request.Context(), `SELECT id,title,token_prefix,range_days,show_models,show_cost,expires_at,created_at FROM share_links WHERE user_id=$1 ORDER BY created_at DESC`, currentIdentity(c).User.ID)
	if err != nil {
		respondError(c, http.StatusInternalServerError, "database_error", "Unable to load share links")
		return
	}
	defer rows.Close()
	items := []gin.H{}
	for rows.Next() {
		var id, title, prefix string
		var days int
		var models, cost bool
		var expires *time.Time
		var created time.Time
		if rows.Scan(&id, &title, &prefix, &days, &models, &cost, &expires, &created) == nil {
			items = append(items, gin.H{"id": id, "title": title, "token_prefix": prefix, "range_days": days, "show_models": models, "show_cost": cost, "expires_at": expires, "created_at": created, "expired": expires != nil && expires.Before(time.Now())})
		}
	}
	if s.rowsFailed(c, rows) {
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "limit": maxSharesPerUser})
}

func (s *Server) createShare(c *gin.Context) {
	var input struct {
		Title         string `json:"title" binding:"required,min=1,max=60"`
		RangeDays     int    `json:"range_days" binding:"required,oneof=7 30 90 365"`
		ShowModels    bool   `json:"show_models"`
		ShowCost      bool   `json:"show_cost"`
		ExpiresInDays int    `json:"expires_in_days" binding:"min=0,max=365"`
	}
	if err := decodeStrict(c, &input, 16<<10); err != nil || strings.TrimSpace(input.Title) == "" {
		respondError(c, http.StatusBadRequest, "validation_error", "A public title and a range of 7, 30, 90 or 365 days are required")
		return
	}
	random := make([]byte, 24)
	if _, err := rand.Read(random); err != nil {
		respondError(c, http.StatusInternalServerError, "share_failed", "Unable to create the link")
		return
	}
	token := base64.RawURLEncoding.EncodeToString(random)
	hash := sha256.Sum256([]byte(token))
	var expires *time.Time
	if input.ExpiresInDays > 0 {
		value := time.Now().AddDate(0, 0, input.ExpiresInDays)
		expires = &value
	}
	userID := currentIdentity(c).User.ID
	var id string
	err := pgx.BeginFunc(c.Request.Context(), s.store.Pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(c.Request.Context(), `SELECT 1 FROM users WHERE id=$1 FOR UPDATE`, userID); err != nil {
			return err
		}
		return tx.QueryRow(c.Request.Context(), `INSERT INTO share_links(user_id,title,token_hash,token_prefix,range_days,show_models,show_cost,expires_at) SELECT $1,$2,$3,$4,$5,$6,$7,$8 WHERE (SELECT count(*) FROM share_links WHERE user_id=$1)<$9 RETURNING id`, userID, strings.TrimSpace(input.Title), hash[:], token[:6], input.RangeDays, input.ShowModels, input.ShowCost, expires, maxSharesPerUser).Scan(&id)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		respondError(c, http.StatusConflict, "share_limit", fmt.Sprintf("Up to %d share links are allowed", maxSharesPerUser))
		return
	}
	if err != nil {
		respondError(c, http.StatusInternalServerError, "share_failed", "Unable to create the link")
		return
	}
	_, _ = s.store.Pool.Exec(c.Request.Context(), `INSERT INTO security_events(user_id,event_type,detail) VALUES($1,'share_link_created',$2)`, userID, id)
	base := strings.TrimRight(s.cfg.PublicURL, "/")
	c.JSON(http.StatusCreated, gin.H{"id": id, "url": base + "/s/" + token, "badge_url": base + "/badge/" + token + ".svg"})
}

func (s *Server) deleteShare(c *gin.Context) {
	if !isValidUUID(c.Param("id")) {
		respondError(c, http.StatusNotFound, "not_found", "Share link not found")
		return
	}
	result, err := s.store.Pool.Exec(c.Request.Context(), `DELETE FROM share_links WHERE id=$1 AND user_id=$2`, c.Param("id"), currentIdentity(c).User.ID)
	if err != nil {
		respondError(c, http.StatusInternalServerError, "database_error", "Unable to revoke the link")
		return
	}
	if result.RowsAffected() == 0 {
		respondError(c, http.StatusNotFound, "not_found", "Share link not found")
		return
	}
	s.shares.mu.Lock()
	delete(s.shares.entries, c.Param("id"))
	s.shares.mu.Unlock()
	_, _ = s.store.Pool.Exec(c.Request.Context(), `INSERT INTO security_events(user_id,event_type,detail) VALUES($1,'share_link_revoked',$2)`, currentIdentity(c).User.ID, c.Param("id"))
	c.Status(http.StatusNoContent)
}

func (s *Server) resolveShare(ctx context.Context, token string) (shareLink, error) {
	var link shareLink
	if !shareTokenPattern.MatchString(token) {
		return link, pgx.ErrNoRows
	}
	hash := sha256.Sum256([]byte(token))
	err := s.store.Pool.QueryRow(ctx, `SELECT l.id,l.user_id,u.timezone,l.title,l.range_days,l.show_models,l.show_cost FROM share_links l JOIN users u ON u.id=l.user_id WHERE l.token_hash=$1 AND u.active AND (l.expires_at IS NULL OR l.expires_at>now())`, hash[:]).Scan(&link.ID, &link.UserID, &link.Timezone, &link.Title, &link.RangeDays, &link.ShowModels, &link.ShowCost)
	return link, err
}

func (s *Server) shareRecap(ctx context.Context, link shareLink) (recap, error) {
	s.shares.mu.Lock()
	defer s.shares.mu.Unlock()
	now := time.Now()
	if entry, ok := s.shares.entries[link.ID]; ok && now.Before(entry.expires) {
		return entry.recap, nil
	}
	location, err := time.LoadLocation(userTimezone(link.Timezone))
	if err != nil {
		return recap{}, err
	}
	from := midnight(now, location).AddDate(0, 0, -link.RangeDays+1)
	result, err := s.buildRecap(ctx, link.UserID, link.Timezone, from, now)
	if err != nil {
		return result, err
	}
	// Remove private fields here so that no caller can forget to.
	if !link.ShowModels {
		result.Models = nil
	}
	if !link.ShowCost {
		result.Tokens.HarnessCost = nil
	}
	for id, entry := range s.shares.entries {
		if now.After(entry.expires) {
			delete(s.shares.entries, id)
		}
	}
	s.shares.entries[link.ID] = shareCacheEntry{recap: result, expires: now.Add(shareCacheTTL)}
	return result, nil
}

func (s *Server) publicShareAllowed(c *gin.Context) bool {
	c.Header("X-Robots-Tag", "noindex, nofollow")
	return s.limiter.allow("share:"+clientNetwork(c.ClientIP()), 120, time.Minute)
}

func (s *Server) publicShare(c *gin.Context) {
	if !s.publicShareAllowed(c) {
		respondError(c, http.StatusTooManyRequests, "rate_limited", "Too many requests; try again later")
		return
	}
	link, err := s.resolveShare(c.Request.Context(), c.Param("token"))
	if errors.Is(err, pgx.ErrNoRows) {
		respondError(c, http.StatusNotFound, "not_found", "This link does not exist, expired or was revoked")
		return
	}
	var summary recap
	if err == nil {
		summary, err = s.shareRecap(c.Request.Context(), link)
	}
	if err != nil {
		s.logger.Error("public share failed", "request_id", c.GetString("requestID"), "error", err)
		respondError(c, http.StatusInternalServerError, "share_failed", "Unable to load this summary")
		return
	}
	c.JSON(http.StatusOK, gin.H{"title": link.Title, "range_days": link.RangeDays, "recap": summary})
}

func (s *Server) shareBadge(c *gin.Context) {
	token, isSVG := strings.CutSuffix(c.Param("file"), ".svg")
	status, value, maxAge := http.StatusOK, "", 300
	switch {
	case !s.publicShareAllowed(c):
		status, value, maxAge = http.StatusTooManyRequests, "try later", 30
	case !isSVG:
		status, value = http.StatusNotFound, "not found"
	default:
		link, err := s.resolveShare(c.Request.Context(), token)
		var summary recap
		if err == nil {
			summary, err = s.shareRecap(c.Request.Context(), link)
		}
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			status, value = http.StatusNotFound, "unavailable"
		case err != nil:
			status, value, maxAge = http.StatusInternalServerError, "error", 30
		default:
			value = fmt.Sprintf("%s / %dd", compactNumber(summary.Tokens.Total), link.RangeDays)
		}
	}
	// Badges exist to be embedded in other sites; nothing else is.
	c.Header("Cross-Origin-Resource-Policy", "cross-origin")
	c.Header("Content-Security-Policy", "default-src 'none'")
	c.Header("Cache-Control", fmt.Sprintf("public, max-age=%d", maxAge))
	c.Data(status, "image/svg+xml; charset=utf-8", []byte(badgeSVG("AI tokens", value)))
}

func compactNumber(value int64) string {
	for _, unit := range []struct {
		size   int64
		suffix string
	}{{1e12, "T"}, {1e9, "B"}, {1e6, "M"}, {1e3, "K"}} {
		if value >= unit.size {
			text := fmt.Sprintf("%.1f", float64(value)/float64(unit.size))
			return strings.TrimSuffix(text, ".0") + unit.suffix
		}
	}
	return fmt.Sprint(value)
}

func badgeSVG(label, value string) string {
	width := func(text string) int { return utf8.RuneCountInString(text)*7 + 14 }
	left, right := width(label), width(value)
	label, value = html.EscapeString(label), html.EscapeString(value)
	return fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" width="%[1]d" height="20" role="img" aria-label="%[4]s: %[5]s"><title>%[4]s: %[5]s</title><rect width="%[1]d" height="20" rx="4" fill="#1b2430"/><path d="M%[2]d 0h%[3]dq4 0 4 4v12q0 4 -4 4h-%[3]dz" fill="#0b7a63"/><g fill="#fff" font-family="Verdana,DejaVu Sans,sans-serif" font-size="11" text-anchor="middle"><text x="%[6]d" y="14">%[4]s</text><text x="%[7]d" y="14">%[5]s</text></g></svg>`, left+right, left, right-4, label, value, left/2, left+right/2)
}
