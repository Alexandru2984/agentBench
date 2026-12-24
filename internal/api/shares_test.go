package api

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"
)

func seedDailyUsage(t *testing.T, server *Server, userID, tz string, tokensByAge map[int]int64) {
	t.Helper()
	hostID, err := server.ensureLocalHost(context.Background(), userID)
	if err != nil {
		t.Fatal(err)
	}
	location, _ := time.LoadLocation(userTimezone(tz))
	today := midnight(time.Now(), location)
	for age, tokens := range tokensByAge {
		if _, err := server.store.Pool.Exec(context.Background(), `INSERT INTO daily_usage(user_id,day,host_id,harness,provider,model,source,input_tokens,harness_cost_micros,data_quality) VALUES($1,$2::date,$3,'h','p','private-model','synthetic',$4,1000000,'measured')`, userID, today.AddDate(0, 0, -age).Format("2006-01-02"), hostID, tokens); err != nil {
			t.Fatal(err)
		}
	}
}

func TestShareLinksExposeOnlyChosenFields(t *testing.T) {
	server, httpServer := setupAPI(t)
	owner := bootstrapClient(t, httpServer, "owner@example.test")
	identity := ownerIdentity(t, server)
	seedDailyUsage(t, server, identity.User.ID, identity.User.Timezone, map[int]int64{0: 500, 1: 1500, 2: 1000, 5: 200, 40: 9000})
	anonymous := &testClient{t: t, client: &http.Client{}}
	get := func(path string, want int) (string, http.Header) {
		t.Helper()
		response := anonymous.do(httpServer.URL, http.MethodGet, path, nil, false)
		return expectStatus(t, response, want), response.Header
	}
	create := func(body map[string]any) (string, string) {
		t.Helper()
		var created struct {
			ID    string `json:"id"`
			URL   string `json:"url"`
			Badge string `json:"badge_url"`
		}
		if err := json.Unmarshal([]byte(expectStatus(t, owner.do(httpServer.URL, http.MethodPost, "/api/v1/shares", body, true), http.StatusCreated)), &created); err != nil {
			t.Fatal(err)
		}
		return created.ID, created.URL[strings.LastIndex(created.URL, "/")+1:]
	}
	expectStatus(t, anonymous.do(httpServer.URL, http.MethodPost, "/api/v1/shares", map[string]any{"title": "x", "range_days": 30}, false), http.StatusUnauthorized)
	id, token := create(map[string]any{"title": "<b>Mine</b>", "range_days": 30})
	body, headers := get("/api/v1/public/shares/"+token, http.StatusOK)
	for _, private := range []string{"private-model", "owner@", identity.User.ID, "1000000", "host"} {
		if strings.Contains(body, private) {
			t.Fatalf("the public summary contains %q: %s", private, body)
		}
	}
	if !strings.Contains(body, `"total":3200`) || !strings.Contains(body, `"longest_streak":3`) || !strings.Contains(body, `"active_days":4`) || headers.Get("X-Robots-Tag") == "" {
		t.Fatalf("unexpected summary %s", body)
	}
	badge, headers := get("/badge/"+token+".svg", http.StatusOK)
	if !strings.Contains(badge, "3.2K / 30d") || headers.Get("Cross-Origin-Resource-Policy") != "cross-origin" || !strings.HasPrefix(headers.Get("Content-Type"), "image/svg+xml") {
		t.Fatalf("unexpected badge %s %v", badge, headers)
	}
	_, detailed := create(map[string]any{"title": "Detailed", "range_days": 90, "show_models": true, "show_cost": true, "expires_in_days": 1})
	if body, _ := get("/api/v1/public/shares/"+detailed, http.StatusOK); !strings.Contains(body, "private-model") || !strings.Contains(body, "5000000") {
		t.Fatalf("chosen fields are missing: %s", body)
	}
	if _, err := server.store.Pool.Exec(context.Background(), `UPDATE share_links SET expires_at=now()-interval '1 second' WHERE title='Detailed'`); err != nil {
		t.Fatal(err)
	}
	get("/api/v1/public/shares/"+detailed, http.StatusNotFound)
	member, _ := createTestUser(t, server, httpServer.URL, "member@example.test", "member-password-123", "member")
	expectStatus(t, member.do(httpServer.URL, http.MethodDelete, "/api/v1/shares/"+id, nil, true), http.StatusNotFound)
	expectStatus(t, owner.do(httpServer.URL, http.MethodDelete, "/api/v1/shares/"+id, nil, true), http.StatusNoContent)
	get("/api/v1/public/shares/"+token, http.StatusNotFound)
	get("/badge/"+token+".svg", http.StatusNotFound)
	get("/badge/short.svg", http.StatusNotFound)
}

func TestYearInReviewAndSystemStatus(t *testing.T) {
	server, httpServer := setupAPI(t)
	owner := bootstrapClient(t, httpServer, "owner@example.test")
	identity := ownerIdentity(t, server)
	seedDailyUsage(t, server, identity.User.ID, identity.User.Timezone, map[int]int64{0: 100})
	year := expectStatus(t, owner.do(httpServer.URL, http.MethodGet, "/api/v1/analytics/year", nil, false), http.StatusOK)
	if !strings.Contains(year, `"total":100`) || !strings.Contains(year, `"complete":false`) || !strings.Contains(year, `"current_streak":1`) {
		t.Fatalf("unexpected year in review %s", year)
	}
	for _, query := range []string{"year=1999", "year=9999", "year=x"} {
		expectStatus(t, owner.do(httpServer.URL, http.MethodGet, "/api/v1/analytics/year?"+query, nil, false), http.StatusBadRequest)
	}
	status := expectStatus(t, owner.do(httpServer.URL, http.MethodGet, "/api/v1/admin/system", nil, false), http.StatusOK)
	if !strings.Contains(status, `"schema_version":"010`) || strings.Contains(status, "synthetic-local") || strings.Contains(status, "MDEyMzQ1") {
		t.Fatalf("unexpected system status %s", status)
	}
	member, _ := createTestUser(t, server, httpServer.URL, "member@example.test", "member-password-123", "member")
	expectStatus(t, member.do(httpServer.URL, http.MethodGet, "/api/v1/admin/system", nil, false), http.StatusForbidden)
}

func TestBadgeEscapesAndFormats(t *testing.T) {
	if svg := badgeSVG("a", `<script>"&`); strings.Contains(svg, "<script>") {
		t.Fatalf("badge text is not escaped: %s", svg)
	}
	for value, want := range map[int64]string{0: "0", 999: "999", 1000: "1K", 1250000: "1.2M", 3000000000: "3B"} {
		if got := compactNumber(value); got != want {
			t.Errorf("%d formatted as %s, want %s", value, got, want)
		}
	}
}
