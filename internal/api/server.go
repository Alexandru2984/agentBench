package api

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"html"
	"io/fs"
	"log/slog"
	"mime"
	"net/http"
	"net/netip"
	"net/url"
	pathpkg "path"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/Alexandru2984/agentbench/internal/auth"
	"github.com/Alexandru2984/agentbench/internal/config"
	"github.com/Alexandru2984/agentbench/internal/notify"
	"github.com/Alexandru2984/agentbench/internal/secretbox"
	"github.com/Alexandru2984/agentbench/internal/store"
	"github.com/Alexandru2984/agentbench/internal/webhook"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
)

var (
	requestIDPattern = regexp.MustCompile(`^[A-Za-z0-9._-]{8,64}$`)
	uuidPattern      = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)
)

func isValidUUID(value string) bool {
	return uuidPattern.MatchString(value)
}

type Server struct {
	cfg       config.Config
	store     *store.Store
	auth      *auth.Service
	logger    *slog.Logger
	assets    fs.FS
	limiter   *rateLimiter
	ingest    chan ingestJob
	sse       *liveBroker
	notifier  *notify.Service
	workerCtx context.Context
	shutdown  context.CancelFunc
	closeOnce sync.Once
	secrets   *secretbox.Box
	webhooks  webhookSender
	shares    shareCache
	jobs      sync.WaitGroup
	jobSlots  chan struct{}
	handler   http.Handler
}

func New(cfg config.Config, database *store.Store, logger *slog.Logger, assets fs.FS) *Server {
	gin.SetMode(gin.ReleaseMode)
	router := gin.New()
	workerCtx, cancel := context.WithCancel(context.Background())
	// Config validation already rejected malformed keys; a nil box disables features.
	secrets, err := secretbox.New(cfg.EncryptionKey)
	if err != nil {
		logger.Error("encryption key rejected; encrypted features are disabled", "error", err)
	}
	s := &Server{cfg: cfg, secrets: secrets, webhooks: webhook.NewClient(), shares: shareCache{entries: make(map[string]shareCacheEntry)}, store: database, auth: auth.New(database.Pool, auth.RetentionDefaults{ResourceDays: cfg.RetentionResourceDays, EventDays: cfg.RetentionEventDays, AggregateDays: cfg.RetentionAggregateDays}, secrets), logger: logger, assets: assets, limiter: newRateLimiter(), ingest: make(chan ingestJob, 256), sse: newLiveBroker(), notifier: notify.New(database.Pool, cfg.ResendAPIKey, cfg.EmailFrom), workerCtx: workerCtx, shutdown: cancel, jobSlots: make(chan struct{}, 16)}
	router.Use(s.requestMiddleware(), s.recoverPanics(), rejectMalformedQuery())
	if err := router.SetTrustedProxies(cfg.TrustedProxies); err != nil {
		// Trusting nobody is the safe fallback for client address resolution.
		logger.Error("invalid trusted proxy configuration; ignoring forwarded headers", "error", err)
		_ = router.SetTrustedProxies(nil)
	}
	router.GET("/healthz", s.health)
	router.GET("/readyz", s.ready)
	s.routes(router)
	router.NoRoute(s.spa)
	s.handler = router
	s.startWorkers(workerCtx)
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) { s.handler.ServeHTTP(w, r) }

func (s *Server) Close(ctx context.Context) {
	s.closeOnce.Do(func() {
		if s.shutdown != nil {
			s.shutdown()
		}
		s.sse.closeAll()
		finished := make(chan struct{})
		go func() { s.jobs.Wait(); close(finished) }()
		select {
		case <-finished:
		case <-ctx.Done():
		case <-time.After(5 * time.Second):
		}
	})
}

// background runs bounded work that must outlive the request that started it.
// Work is dropped when all slots are busy so a flood cannot pile up goroutines.
func (s *Server) background(work func(context.Context)) {
	select {
	case s.jobSlots <- struct{}{}:
	default:
		s.logger.Warn("background job dropped; all slots are busy")
		return
	}
	s.jobs.Add(1)
	go func() {
		defer s.jobs.Done()
		defer func() { <-s.jobSlots }()
		ctx, cancel := context.WithTimeout(s.workerCtx, 30*time.Second)
		defer cancel()
		work(ctx)
	}()
}

func (s *Server) BootstrapOwner(ctx context.Context, email, password string) (auth.User, bool, error) {
	return s.auth.Bootstrap(ctx, email, password)
}

func (s *Server) routes(router *gin.Engine) {
	v1 := router.Group("/api/v1")
	v1.Use(s.apiHeaders())
	v1.GET("/auth/status", s.authStatus)
	v1.POST("/auth/bootstrap", s.loginRateLimit(), s.bootstrap)
	v1.POST("/auth/login", s.loginRateLimit(), s.login)
	v1.POST("/auth/password-reset/request", s.loginRateLimit(), s.requestPasswordReset)
	v1.POST("/auth/password-reset/confirm", s.loginRateLimit(), s.confirmPasswordReset)
	v1.POST("/auth/logout", s.requireAuth(), s.requireSameOrigin(), s.logout)
	v1.GET("/auth/session", s.requireAuth(), s.session)
	v1.GET("/auth/sessions", s.requireAuth(), s.listAuthSessions)
	v1.DELETE("/auth/sessions/:id", s.requireAuth(), s.requireSameOrigin(), s.requireCSRF(), s.revokeAuthSession)
	v1.POST("/auth/sessions/revoke-others", s.requireAuth(), s.requireSameOrigin(), s.requireCSRF(), s.revokeOtherAuthSessions)
	v1.POST("/auth/csrf", s.requireAuth(), s.requireSameOrigin(), s.rotateCSRF)
	v1.POST("/auth/password", s.requireAuth(), s.requireSameOrigin(), s.requireCSRF(), s.changePassword)
	twoFactor := v1.Group("/auth/2fa")
	twoFactor.Use(s.requireAuth(), s.requireSameOrigin(), s.requireCSRF())
	twoFactor.GET("", s.twoFactorStatus)
	twoFactor.POST("/setup", s.setupTwoFactor)
	twoFactor.POST("/enable", s.enableTwoFactor)
	twoFactor.POST("/disable", s.disableTwoFactor)
	twoFactor.POST("/recovery-codes", s.regenerateRecoveryCodes)
	v1.GET("/auth/security-events", s.requireAuth(), s.securityEvents)

	v1.GET("/public/shares/:token", s.publicShare)
	router.GET("/badge/:file", s.shareBadge)
	router.HEAD("/badge/:file", s.shareBadge)

	private := v1.Group("")
	private.Use(s.requireAuth(), s.requireSameOrigin(), s.requireCSRF())
	private.GET("/overview", s.overview)
	private.GET("/analytics/tokens", s.tokenAnalytics)
	private.GET("/analytics/dimensions", s.dimensionAnalytics)
	private.GET("/analytics/subscriptions", s.subscriptionAnalytics)
	private.GET("/analytics/insights", s.analyticsInsights)
	private.GET("/analytics/forecast", s.forecast)
	private.GET("/analytics/year", s.yearInReview)
	private.GET("/shares", s.listShares)
	private.POST("/shares", s.createShare)
	private.DELETE("/shares/:id", s.deleteShare)
	private.GET("/sessions", s.listSessions)
	private.GET("/sessions/:id", s.sessionDetail)
	private.GET("/sessions/:id/timeline", s.sessionTimeline)
	private.PATCH("/sessions/:id/annotation", s.updateSessionAnnotation)
	private.GET("/live", s.live)
	private.GET("/resources", s.resources)
	private.GET("/integrations", s.integrations)
	private.POST("/integrations/opencode/collect", s.requireAdmin(), s.collectOpenCode)
	private.POST("/integrations/opencode-go/refresh", s.requireAdmin(), s.refreshOpenCodeGoQuota)
	private.POST("/imports", s.importFile)
	private.GET("/imports", s.listImports)
	private.GET("/export/usage.csv", s.exportUsageCSV)
	private.GET("/export/report.json", s.exportReportJSON)
	private.GET("/budgets", s.listBudgets)
	private.POST("/budgets", s.createBudget)
	private.PATCH("/budgets/:id", s.updateBudget)
	private.DELETE("/budgets/:id", s.deleteBudget)
	private.GET("/webhooks", s.listWebhooks)
	private.POST("/webhooks", s.createWebhook)
	private.PATCH("/webhooks/:id", s.updateWebhook)
	private.DELETE("/webhooks/:id", s.deleteWebhook)
	private.POST("/webhooks/:id/test", s.testWebhook)
	private.GET("/saved-views", s.listSavedViews)
	private.POST("/saved-views", s.createSavedView)
	private.DELETE("/saved-views/:id", s.deleteSavedView)
	private.GET("/collectors", s.listCollectors)
	private.POST("/collectors", s.createCollector)
	private.POST("/collectors/:id/rotate", s.rotateCollector)
	private.DELETE("/collectors/:id", s.revokeCollector)
	private.GET("/hosts", s.listHosts)
	private.POST("/hosts", s.createHost)
	private.GET("/projects", s.listProjects)
	private.POST("/projects", s.createProject)
	private.DELETE("/projects/:id", s.deleteProject)
	private.POST("/projects/:id/git-snapshot", s.requireAdmin(), s.gitSnapshot)
	private.GET("/git-snapshots", s.listGitSnapshots)
	private.GET("/subscriptions", s.listSubscriptions)
	private.POST("/subscriptions", s.createSubscription)
	private.PATCH("/subscriptions/:id", s.updateSubscription)
	private.DELETE("/subscriptions/:id", s.deleteSubscription)
	private.GET("/pricing", s.listPricing)
	private.POST("/pricing", s.createPricing)
	private.DELETE("/pricing/:id", s.deletePricing)
	private.GET("/quotas", s.listQuotas)
	private.POST("/quotas", s.createQuota)
	private.GET("/benchmarks", s.listBenchmarks)
	private.GET("/benchmarks/summary", s.benchmarkSummary)
	private.POST("/benchmarks", s.createBenchmark)
	private.DELETE("/benchmarks/:id", s.deleteBenchmark)
	private.GET("/benchmark-runs", s.listBenchmarkRuns)
	private.POST("/benchmark-runs", s.createBenchmarkRun)
	private.PATCH("/benchmark-runs/:id", s.updateBenchmarkRun)
	private.DELETE("/benchmark-runs/:id", s.deleteBenchmarkRun)
	private.GET("/quality-reports", s.listQualityReports)
	private.POST("/quality-reports", s.importQualityReport)
	private.DELETE("/quality-reports/:id", s.deleteQualityReport)
	private.GET("/notifications", s.listNotifications)
	private.POST("/notifications/read-all", s.markAllNotificationsRead)
	private.POST("/notifications/:id/read", s.markNotificationRead)
	private.GET("/settings", s.getSettings)
	private.PATCH("/settings", s.updateSettings)
	private.POST("/retention/run", s.runRetention)
	private.DELETE("/data", s.deleteData)
	private.GET("/admin/system", s.requireAdmin(), s.systemStatus)
	private.GET("/admin/users", s.requireAdmin(), s.listUsers)
	private.POST("/admin/users", s.requireAdmin(), s.createUser)
	private.PATCH("/admin/users/:id", s.requireAdmin(), s.updateUser)
	private.POST("/admin/users/:id/reset-2fa", s.requireAdmin(), s.resetUserTwoFactor)

	ingest := v1.Group("/ingest")
	ingest.Use(s.requireCollector(), s.ingestRateLimit())
	ingest.POST("/events", s.ingestEvents)
	ingest.POST("/opencode/stats", s.ingestOpenCodeStats)
	ingest.POST("/opencode/sessions", s.ingestOpenCodeSessions)
	ingest.POST("/resources", s.ingestResources)
	ingest.POST("/heartbeat", s.heartbeat)

	otlp := v1.Group("/otlp")
	otlp.Use(s.requireCollector(), s.ingestRateLimit())
	otlp.POST("/v1/metrics", s.otlpMetrics)
	otlp.POST("/v1/logs", s.otlpLogs)
}

func (s *Server) health(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"status": "ok"}) }

func (s *Server) ready(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
	defer cancel()
	if err := s.store.Pool.Ping(ctx); err != nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"status": "unavailable"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "ready"})
}

func (s *Server) requestMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		if c.Request.URL.Path != "/api/v1/live" {
			ctx, cancel := context.WithTimeout(c.Request.Context(), 30*time.Second)
			defer cancel()
			c.Request = c.Request.WithContext(ctx)
		}
		requestID := c.GetHeader("X-Request-ID")
		if !requestIDPattern.MatchString(requestID) {
			requestID = randomID()
		}
		c.Set("requestID", requestID)
		c.Header("X-Request-ID", requestID)
		c.Header("X-Content-Type-Options", "nosniff")
		c.Header("X-Frame-Options", "DENY")
		c.Header("Referrer-Policy", "no-referrer")
		c.Header("Permissions-Policy", "camera=(), microphone=(), geolocation=(), payment=()")
		c.Header("Cross-Origin-Opener-Policy", "same-origin")
		c.Header("Cross-Origin-Resource-Policy", "same-origin")
		if s.cfg.CookieSecure {
			c.Header("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
		}
		c.Header("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; connect-src 'self'; font-src 'self'; object-src 'none'; base-uri 'self'; frame-ancestors 'none'; form-action 'self'")
		c.Next()
		s.logger.Info("http request", "request_id", requestID, "method", c.Request.Method, "path", loggedPath(c), "status", c.Writer.Status(), "duration_ms", time.Since(start).Milliseconds(), "client", c.ClientIP())
	}
}

// rowsFailed reports a result set that ended early. Without this check a broken
// connection or an unreadable row would look like a short but complete list.
func (s *Server) rowsFailed(c *gin.Context, rows pgx.Rows) bool {
	err := rows.Err()
	if err == nil {
		return false
	}
	s.logger.Error("reading query results failed", "request_id", c.GetString("requestID"), "path", loggedPath(c), "error", err)
	respondError(c, http.StatusInternalServerError, "database_error", "Unable to read the complete result")
	return true
}

func (s *Server) recoverPanics() gin.HandlerFunc {
	return func(c *gin.Context) {
		defer func() {
			if value := recover(); value != nil {
				if err, ok := value.(error); ok && errors.Is(err, http.ErrAbortHandler) {
					panic(value)
				}
				s.logger.Error("request panicked", "request_id", c.GetString("requestID"), "path", loggedPath(c), "panic", fmt.Sprint(value))
				if !c.Writer.Written() {
					respondError(c, http.StatusInternalServerError, "internal_error", "Unexpected server error")
				}
				c.Abort()
			}
		}()
		c.Next()
	}
}

// rejectMalformedQuery stops NUL bytes and invalid UTF-8 before they reach
// PostgreSQL, where they would surface as internal errors.
func rejectMalformedQuery() gin.HandlerFunc {
	return func(c *gin.Context) {
		for key, values := range c.Request.URL.Query() {
			for _, value := range append(values, key) {
				if strings.ContainsRune(value, '\x00') || !utf8.ValidString(value) {
					respondError(c, http.StatusBadRequest, "invalid_query", "Query parameters must be valid UTF-8 text")
					return
				}
			}
		}
		c.Next()
	}
}

// loggedPath prefers the route template: identifiers and share tokens in URLs do
// not belong in log files.
func loggedPath(c *gin.Context) string {
	if route := c.FullPath(); route != "" {
		return route
	}
	if strings.HasPrefix(c.Request.URL.Path, "/s/") {
		return "/s/:token"
	}
	return c.Request.URL.Path
}

func (s *Server) apiHeaders() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		c.Header("Vary", "Cookie, Authorization")
		c.Next()
	}
}

func (s *Server) spa(c *gin.Context) {
	if strings.HasPrefix(c.Request.URL.Path, "/api/") {
		c.Header("Cache-Control", "no-store")
		c.Header("Vary", "Cookie, Authorization")
		respondError(c, http.StatusNotFound, "not_found", "Resource not found")
		return
	}
	if c.Request.Method != http.MethodGet && c.Request.Method != http.MethodHead {
		respondError(c, http.StatusMethodNotAllowed, "method_not_allowed", "Only GET and HEAD are supported for frontend resources")
		return
	}
	if s.assets == nil {
		c.Data(http.StatusOK, "text/plain; charset=utf-8", []byte("AgentBench API is running. Build the frontend to enable the dashboard."))
		return
	}
	assetPath, ok := safeAssetPath(c.Request.URL.Path)
	if !ok {
		// "/demo/" is "/demo" typed by hand. A path that is still not clean without
		// the slash, such as "//host/", must not become a redirect to another site.
		if trimmed, found := strings.CutSuffix(c.Request.URL.Path, "/"); found {
			if _, ok := safeAssetPath(trimmed); ok {
				target := url.URL{Path: trimmed, RawQuery: c.Request.URL.RawQuery}
				c.Redirect(http.StatusMovedPermanently, target.String())
				return
			}
		}
		respondError(c, http.StatusNotFound, "not_found", "Frontend asset not found")
		return
	}
	// Visitors without a session get the landing page as complete HTML; everyone
	// else gets the application shell. Older builds have only the shell.
	landing := assetPath == "welcome"
	if c.Request.URL.Path == "/" {
		c.Header("Vary", "Cookie")
		_, err := c.Cookie(auth.CookieName)
		landing = err != nil
	}
	if landing {
		if _, err := fs.Stat(s.assets, "welcome.html"); err == nil {
			assetPath = "welcome.html"
		}
	}
	if data, err := fs.ReadFile(s.assets, assetPath); err == nil {
		switch assetPath {
		case "index.html", "welcome.html", "robots.txt", "sitemap.xml":
			data = bytes.ReplaceAll(data, []byte("__PUBLIC_URL__"), []byte(html.EscapeString(strings.TrimRight(s.cfg.PublicURL, "/"))))
		}
		if strings.HasPrefix(assetPath, "assets/") {
			c.Header("Cache-Control", "public, max-age=31536000, immutable")
		} else if strings.HasSuffix(assetPath, ".html") {
			c.Header("Cache-Control", "no-cache")
		} else {
			c.Header("Cache-Control", "public, max-age=300")
		}
		c.Data(http.StatusOK, mimeType(assetPath), data)
		return
	}
	// A missing file with an extension is a missing asset, not an SPA route.
	if pathpkg.Ext(assetPath) != "" {
		respondError(c, http.StatusNotFound, "not_found", "Frontend asset not found")
		return
	}
	data, err := fs.ReadFile(s.assets, "index.html")
	if err != nil {
		respondError(c, http.StatusNotFound, "not_found", "Frontend asset not found")
		return
	}
	c.Header("Cache-Control", "no-cache")
	c.Data(http.StatusOK, "text/html; charset=utf-8", data)
}

func safeAssetPath(requestPath string) (string, bool) {
	value := strings.TrimPrefix(requestPath, "/")
	if value == "" {
		return "index.html", true
	}
	if strings.ContainsRune(value, '\x00') || strings.Contains(value, "\\") {
		return "", false
	}
	cleaned := pathpkg.Clean(value)
	if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, "../") || strings.HasPrefix(cleaned, "/") || cleaned != value {
		return "", false
	}
	return cleaned, true
}

func mimeType(path string) string {
	overrides := map[string]string{
		".html":        "text/html; charset=utf-8",
		".js":          "text/javascript; charset=utf-8",
		".css":         "text/css; charset=utf-8",
		".svg":         "image/svg+xml",
		".json":        "application/json; charset=utf-8",
		".xml":         "application/xml; charset=utf-8",
		".txt":         "text/plain; charset=utf-8",
		".webmanifest": "application/manifest+json",
		".woff":        "font/woff",
		".woff2":       "font/woff2",
		".ico":         "image/x-icon",
	}
	if value, ok := overrides[strings.ToLower(pathpkg.Ext(path))]; ok {
		return value
	}
	if value := mime.TypeByExtension(strings.ToLower(pathpkg.Ext(path))); value != "" {
		return value
	}
	return "application/octet-stream"
}

func randomID() string {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return fmt.Sprintf("%x", time.Now().UTC().UnixNano())
	}
	return hex.EncodeToString(buf)
}

const maxRateEntries = 20000

type rateEntry struct {
	expires time.Time
	count   int
}

type rateLimiter struct {
	mu        sync.Mutex
	entries   map[string]rateEntry
	nextSweep time.Time
}

func newRateLimiter() *rateLimiter { return &rateLimiter{entries: make(map[string]rateEntry)} }

func (l *rateLimiter) allow(key string, limit int, window time.Duration) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	if now.After(l.nextSweep) || len(l.entries) >= maxRateEntries && now.After(l.nextSweep.Add(-55*time.Second)) {
		for k, entry := range l.entries {
			if !now.Before(entry.expires) {
				delete(l.entries, k)
			}
		}
		l.nextSweep = now.Add(time.Minute)
	}
	entry, exists := l.entries[key]
	if !exists && len(l.entries) >= maxRateEntries {
		// Keep memory bounded under a key flood by dropping an arbitrary entry.
		for k := range l.entries {
			delete(l.entries, k)
			break
		}
	}
	if !now.Before(entry.expires) {
		entry = rateEntry{expires: now.Add(window)}
	}
	entry.count++
	l.entries[key] = entry
	return entry.count <= limit
}

// clientNetwork groups addresses one client can rotate through: a single IPv4
// address, or the /64 that is normally delegated to one IPv6 subscriber.
func clientNetwork(raw string) string {
	addr, err := netip.ParseAddr(raw)
	if err != nil {
		return raw
	}
	addr = addr.Unmap()
	if addr.Is4() {
		return addr.String()
	}
	prefix, err := addr.Prefix(64)
	if err != nil {
		return addr.String()
	}
	return prefix.String()
}

func (s *Server) loginRateLimit() gin.HandlerFunc {
	return func(c *gin.Context) {
		if !s.limiter.allow("login:"+clientNetwork(c.ClientIP()), 10, time.Minute) {
			respondError(c, http.StatusTooManyRequests, "rate_limited", "Too many attempts; try again later")
			c.Abort()
			return
		}
		c.Next()
	}
}

func (s *Server) ingestRateLimit() gin.HandlerFunc {
	return func(c *gin.Context) {
		identity := currentIdentity(c)
		if !s.limiter.allow("ingest:"+identity.CollectorID, 120, time.Minute) {
			respondError(c, http.StatusTooManyRequests, "rate_limited", "Ingestion rate limit exceeded")
			c.Abort()
			return
		}
		c.Next()
	}
}
