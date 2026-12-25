package api

import (
	"io"
	"net/http"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Alexandru2984/agentbench/internal/auth"
)

func TestFrontendHTTPBehavior(t *testing.T) {
	server, httpServer := setupAPI(t)
	server.assets = fstest.MapFS{
		"index.html":          {Data: []byte(`<!doctype html><html><head><link rel="stylesheet" href="/assets/app-hash.css"></head><body><div id="root"></div><script type="module" src="/assets/app-hash.js"></script></body></html>`)},
		"assets/app-hash.js":  {Data: []byte(`document.getElementById('root').textContent='AgentBench'`)},
		"assets/app-hash.css": {Data: []byte(`body{font-family:sans-serif}`)},
		"favicon.svg":         {Data: []byte(`<svg xmlns="http://www.w3.org/2000/svg"></svg>`)},
		"robots.txt":          {Data: []byte("User-agent: *\nAllow: /welcome\n")},
		"sitemap.xml":         {Data: []byte(`<?xml version="1.0"?><urlset></urlset>`)},
		"site.webmanifest":    {Data: []byte(`{"name":"AgentBench"}`)},
		"font.woff2":          {Data: []byte("wOF2")},
	}
	tests := []struct {
		name, method, path, wantType, wantCache string
		wantStatus                              int
		wantBody                                string
	}{
		{"root", http.MethodGet, "/", "text/html; charset=utf-8", "no-cache", http.StatusOK, `<div id="root"></div>`},
		{"index", http.MethodGet, "/index.html", "text/html; charset=utf-8", "no-cache", http.StatusOK, `<div id="root"></div>`},
		{"root head", http.MethodHead, "/", "text/html; charset=utf-8", "no-cache", http.StatusOK, ""},
		{"javascript", http.MethodGet, "/assets/app-hash.js", "text/javascript; charset=utf-8", "public, max-age=31536000, immutable", http.StatusOK, "AgentBench"},
		{"css", http.MethodGet, "/assets/app-hash.css", "text/css; charset=utf-8", "public, max-age=31536000, immutable", http.StatusOK, "sans-serif"},
		{"svg", http.MethodGet, "/favicon.svg", "image/svg+xml", "public, max-age=300", http.StatusOK, "<svg"},
		{"robots", http.MethodGet, "/robots.txt", "text/plain; charset=utf-8", "public, max-age=300", http.StatusOK, "User-agent"},
		{"sitemap", http.MethodGet, "/sitemap.xml", "application/xml; charset=utf-8", "public, max-age=300", http.StatusOK, "<urlset>"},
		{"manifest", http.MethodGet, "/site.webmanifest", "application/manifest+json", "public, max-age=300", http.StatusOK, "AgentBench"},
		{"font", http.MethodGet, "/font.woff2", "font/woff2", "public, max-age=300", http.StatusOK, "wOF2"},
		{"nested route", http.MethodGet, "/sessions/af4c9569-e0ba-4306-bb80-7a7b265480d1", "text/html; charset=utf-8", "no-cache", http.StatusOK, `<div id="root"></div>`},
		{"login route", http.MethodGet, "/login", "text/html; charset=utf-8", "no-cache", http.StatusOK, `<div id="root"></div>`},
		{"welcome route", http.MethodGet, "/welcome", "text/html; charset=utf-8", "no-cache", http.StatusOK, `<div id="root"></div>`},
		{"missing javascript", http.MethodGet, "/assets/missing.js", "application/json; charset=utf-8", "", http.StatusNotFound, `"code":"not_found"`},
		{"missing css", http.MethodGet, "/assets/missing.css", "application/json; charset=utf-8", "", http.StatusNotFound, `"code":"not_found"`},
		{"unknown api", http.MethodGet, "/api/v1/not-a-route", "application/json; charset=utf-8", "no-store", http.StatusNotFound, `"code":"not_found"`},
		{"unsupported method", http.MethodPost, "/", "application/json; charset=utf-8", "", http.StatusMethodNotAllowed, `"code":"method_not_allowed"`},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			request, _ := http.NewRequest(test.method, httpServer.URL+test.path, nil)
			response, err := http.DefaultClient.Do(request)
			if err != nil {
				t.Fatal(err)
			}
			body, _ := io.ReadAll(response.Body)
			response.Body.Close()
			if response.StatusCode != test.wantStatus {
				t.Fatalf("status = %d, want %d: %s", response.StatusCode, test.wantStatus, body)
			}
			if got := response.Header.Get("Content-Type"); got != test.wantType {
				t.Errorf("Content-Type = %q, want %q", got, test.wantType)
			}
			if test.wantCache != "" && response.Header.Get("Cache-Control") != test.wantCache {
				t.Errorf("Cache-Control = %q, want %q", response.Header.Get("Cache-Control"), test.wantCache)
			}
			if test.wantBody != "" && !strings.Contains(string(body), test.wantBody) {
				t.Errorf("body does not contain %q: %s", test.wantBody, body)
			}
			if response.Header.Get("X-Content-Type-Options") != "nosniff" || response.Header.Get("Content-Security-Policy") == "" {
				t.Error("security headers missing")
			}
			if test.method == http.MethodHead && len(body) != 0 {
				t.Errorf("HEAD returned a body")
			}
		})
	}
}

func TestTrailingSlashRedirect(t *testing.T) {
	server, httpServer := setupAPI(t)
	server.assets = fstest.MapFS{"index.html": {Data: []byte("shell")}}
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	tests := []struct {
		method, path string
		wantStatus   int
		wantLocation string
	}{
		{http.MethodGet, "/demo/", http.StatusMovedPermanently, "/demo"},
		{http.MethodHead, "/demo/", http.StatusMovedPermanently, "/demo"},
		{http.MethodGet, "/demo/sessions/?days=7&q=a%20b", http.StatusMovedPermanently, "/demo/sessions?days=7&q=a%20b"},
		{http.MethodGet, "/a%3Fb%0D%0Ac/", http.StatusMovedPermanently, "/a%3Fb%0D%0Ac"},
		{http.MethodGet, "/", http.StatusOK, ""},
		{http.MethodGet, "/demo", http.StatusOK, ""},
		{http.MethodGet, "//example.com/", http.StatusNotFound, ""},
		{http.MethodGet, "/%2Fexample.com/", http.StatusNotFound, ""},
		{http.MethodGet, "/%5Cexample.com/", http.StatusNotFound, ""},
		{http.MethodGet, "//", http.StatusMovedPermanently, "/"},
		{http.MethodGet, "/demo//", http.StatusNotFound, ""},
		{http.MethodGet, "/demo/../", http.StatusNotFound, ""},
		{http.MethodGet, "/api/v1/not-a-route/", http.StatusNotFound, ""},
		{http.MethodPost, "/demo/", http.StatusMethodNotAllowed, ""},
	}
	for _, test := range tests {
		t.Run(test.method+" "+test.path, func(t *testing.T) {
			request, err := http.NewRequest(test.method, httpServer.URL+test.path, nil)
			if err != nil {
				t.Fatal(err)
			}
			response, err := client.Do(request)
			if err != nil {
				t.Fatal(err)
			}
			response.Body.Close()
			if location := response.Header.Get("Location"); response.StatusCode != test.wantStatus || location != test.wantLocation {
				t.Errorf("got %d %q, want %d %q", response.StatusCode, location, test.wantStatus, test.wantLocation)
			}
		})
	}
}

func TestLandingDocument(t *testing.T) {
	server, httpServer := setupAPI(t)
	server.cfg.PublicURL = "https://agentbench.example/"
	server.assets = fstest.MapFS{
		"index.html":   {Data: []byte("application shell")},
		"welcome.html": {Data: []byte(`landing <link rel="canonical" href="__PUBLIC_URL__/">`)},
		"robots.txt":   {Data: []byte("Sitemap: __PUBLIC_URL__/sitemap.xml")},
	}
	get := func(path string, cookie bool) (string, http.Header) {
		request, _ := http.NewRequest(http.MethodGet, httpServer.URL+path, nil)
		if cookie {
			request.AddCookie(&http.Cookie{Name: auth.CookieName, Value: "anything"})
		}
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		body, _ := io.ReadAll(response.Body)
		return string(body), response.Header
	}
	const landing = `landing <link rel="canonical" href="https://agentbench.example/">`
	body, header := get("/", false)
	if body != landing || header.Get("Vary") != "Cookie" || header.Get("Cache-Control") != "no-cache" {
		t.Fatalf("anonymous root = %q, %v", body, header)
	}
	if body, header = get("/", true); body != "application shell" || header.Get("Vary") != "Cookie" {
		t.Fatalf("signed-in root = %q, %v", body, header)
	}
	if body, _ = get("/welcome", true); body != landing {
		t.Fatalf("welcome = %q", body)
	}
	if body, _ = get("/sessions", false); body != "application shell" {
		t.Fatalf("application route = %q", body)
	}
	if body, _ = get("/robots.txt", false); body != "Sitemap: https://agentbench.example/sitemap.xml" {
		t.Fatalf("robots = %q", body)
	}
}

func TestMimeTypesForSupportedAssets(t *testing.T) {
	tests := map[string]string{
		"image.png": "image/png", "image.jpg": "image/jpeg", "image.webp": "image/webp", "image.avif": "image/avif",
		"data.json": "application/json; charset=utf-8", "font.woff": "font/woff", "icon.ico": "image/x-icon",
		"unknown.bin": "application/octet-stream",
	}
	for path, expected := range tests {
		if actual := mimeType(path); actual != expected {
			t.Errorf("mimeType(%q) = %q, want %q", path, actual, expected)
		}
	}
}

func TestSafeAssetPath(t *testing.T) {
	for _, value := range []string{"/../secret", "/assets/../secret", "/assets\\secret", "/assets//app.js"} {
		if _, ok := safeAssetPath(value); ok {
			t.Errorf("unsafe path accepted: %q", value)
		}
	}
	for _, value := range []string{"/", "/index.html", "/assets/app.js", "/sessions/abc"} {
		if _, ok := safeAssetPath(value); !ok {
			t.Errorf("valid path rejected: %q", value)
		}
	}
}
