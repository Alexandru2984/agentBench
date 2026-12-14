package api

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io/fs"
	"log/slog"
	"mime"
	"net/http"
	pathpkg "path"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/Alexandru2984/agentbench/internal/auth"
	"github.com/Alexandru2984/agentbench/internal/config"
	"github.com/Alexandru2984/agentbench/internal/notify"
	"github.com/Alexandru2984/agentbench/internal/store"
	"github.com/gin-gonic/gin"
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
	handler   http.Handler
}

func New(cfg config.Config, database *store.Store, logger *slog.Logger, assets fs.FS) *Server {
	gin.SetMode(gin.ReleaseMode)
	router := gin.New()
	workerCtx, cancel := context.WithCancel(context.Background())
	s := &Server{cfg: cfg, store: database, auth: auth.New(database.Pool), logger: logger, assets: assets, limiter: newRateLimiter(), ingest: make(chan ingestJob, 256), sse: newLiveBroker(), notifier: notify.New(database.Pool, cfg.ResendAPIKey, cfg.EmailFrom), workerCtx: workerCtx, shutdown: cancel}
	router.Use(s.requestMiddleware())
	router.SetTrustedProxies(cfg.TrustedProxies)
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
	})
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
	v1.GET("/auth/security-events", s.requireAuth(), s.securityEvents)

	private := v1.Group("")
	private.Use(s.requireAuth(), s.requireSameOrigin(), s.requireCSRF())
	private.GET("/overview", s.overview)
	private.GET("/analytics/tokens", s.tokenAnalytics)
	private.GET("/analytics/dimensions", s.dimensionAnalytics)
	private.GET("/analytics/subscriptions", s.subscriptionAnalytics)
	private.GET("/analytics/insights", s.analyticsInsights)
	private.GET("/sessions", s.listSessions)
	private.GET("/sessions/:id", s.sessionDetail)
	private.GET("/sessions/:id/timeline", s.sessionTimeline)
	private.PATCH("/sessions/:id/annotation", s.updateSessionAnnotation)
	private.GET("/live", s.live)
	private.GET("/resources", s.resources)
	private.GET("/integrations", s.integrations)
	private.POST("/integrations/opencode/collect", s.collectOpenCode)
	private.POST("/integrations/opencode-go/refresh", s.refreshOpenCodeGoQuota)
	private.POST("/imports", s.importFile)
	private.GET("/imports", s.listImports)
	private.GET("/export/usage.csv", s.exportUsageCSV)
	private.GET("/export/report.json", s.exportReportJSON)
	private.GET("/budgets", s.listBudgets)
	private.POST("/budgets", s.createBudget)
	private.PATCH("/budgets/:id", s.updateBudget)
	private.DELETE("/budgets/:id", s.deleteBudget)
	private.GET("/saved-views", s.listSavedViews)
	private.POST("/saved-views", s.createSavedView)
	private.DELETE("/saved-views/:id", s.deleteSavedView)
	private.GET("/collectors", s.listCollectors)
	private.POST("/collectors", s.createCollector)
	private.DELETE("/collectors/:id", s.revokeCollector)
	private.GET("/hosts", s.listHosts)
	private.POST("/hosts", s.createHost)
	private.GET("/projects", s.listProjects)
	private.POST("/projects", s.createProject)
	private.DELETE("/projects/:id", s.deleteProject)
	private.POST("/projects/:id/git-snapshot", s.gitSnapshot)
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
	private.GET("/admin/users", s.requireAdmin(), s.listUsers)
	private.POST("/admin/users", s.requireAdmin(), s.createUser)
	private.PATCH("/admin/users/:id", s.requireAdmin(), s.updateUser)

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
	c.JSON(http.StatusOK, gin.H{"status": "ready", "queue_depth": len(s.ingest), "queue_capacity": cap(s.ingest)})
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
		s.logger.Info("http request", "request_id", requestID, "method", c.Request.Method, "path", c.Request.URL.Path, "status", c.Writer.Status(), "duration_ms", time.Since(start).Milliseconds(), "client", c.ClientIP())
	}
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
		respondError(c, http.StatusNotFound, "not_found", "Frontend asset not found")
		return
	}
	if data, err := fs.ReadFile(s.assets, assetPath); err == nil {
		if strings.HasPrefix(assetPath, "assets/") {
			c.Header("Cache-Control", "public, max-age=31536000, immutable")
		} else if assetPath == "index.html" {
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

type rateEntry struct {
	window time.Time
	count  int
}

type rateLimiter struct {
	mu      sync.Mutex
	entries map[string]rateEntry
}

func newRateLimiter() *rateLimiter { return &rateLimiter{entries: make(map[string]rateEntry)} }

func (l *rateLimiter) allow(key string, limit int, window time.Duration) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	if len(l.entries) > 10000 {
		for k, entry := range l.entries {
			if now.Sub(entry.window) > 2*window {
				delete(l.entries, k)
			}
		}
	}
	entry := l.entries[key]
	if now.Sub(entry.window) >= window {
		entry = rateEntry{window: now}
	}
	entry.count++
	l.entries[key] = entry
	return entry.count <= limit
}

func (s *Server) loginRateLimit() gin.HandlerFunc {
	return func(c *gin.Context) {
		if !s.limiter.allow("login:"+c.ClientIP(), 10, time.Minute) {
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
