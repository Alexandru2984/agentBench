package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
	"time"
)

func flatDays(today time.Time, count int, value int64) []dailyTotal {
	days := []dailyTotal{}
	for i := count; i >= 0; i-- {
		days = append(days, dailyTotal{Date: today.AddDate(0, 0, -i), Tokens: value})
	}
	return days
}

func TestProjectMonth(t *testing.T) {
	tokens := func(day dailyTotal) int64 { return day.Tokens }
	today := time.Date(2026, 9, 10, 0, 0, 0, 0, time.UTC)
	days := flatDays(today, 40, 100)
	days[len(days)-1].Tokens = 20 // Today is still in progress.
	forecast, toDate, ready := projectMonth(days, today, tokens)
	if !ready || toDate != 920 || forecast.Projected != 3000 || forecast.Low != 3000 || forecast.High != 3000 {
		t.Fatalf("flat usage projected %+v from %d", forecast, toDate)
	}
	if _, _, ready := projectMonth(days[len(days)-5:], today, tokens); ready {
		t.Fatal("a forecast was made from four days of history")
	}
	// Weekdays 100, weekends 0: September 2026 has 22 weekdays.
	for i := range days {
		days[i].Tokens = 100
		if weekday := days[i].Date.Weekday(); weekday == time.Saturday || weekday == time.Sunday {
			days[i].Tokens = 0
		}
	}
	if forecast, _, _ := projectMonth(days, today, tokens); forecast.Projected != 2200 {
		t.Fatalf("weekly pattern projected %+v", forecast)
	}
}

func TestUsageAnomalies(t *testing.T) {
	today := time.Date(2026, 9, 30, 0, 0, 0, 0, time.UTC)
	days := flatDays(today, 30, 1000)
	for i := range days {
		days[i].Tokens += int64(i%5) * 50
	}
	days[25].Tokens = 9000
	days[27].Tokens = 0
	found := usageAnomalies(days, today, today.AddDate(0, 0, -30))
	if len(found) != 1 || found[0].Date != days[25].Date.Format("2006-01-02") || found[0].Ratio < 8 {
		t.Fatalf("unexpected anomalies %+v", found)
	}
}

func TestForecastEndpointAndSpikeAlert(t *testing.T) {
	server, httpServer := setupAPI(t)
	owner := bootstrapClient(t, httpServer, "owner@example.test")
	identity := ownerIdentity(t, server)
	ctx := context.Background()
	hostID, err := server.ensureLocalHost(ctx, identity.User.ID)
	if err != nil {
		t.Fatal(err)
	}
	location, _ := time.LoadLocation(userTimezone(identity.User.Timezone))
	today := midnight(time.Now(), location)
	for i := 1; i <= 30; i++ {
		tokens := 1000 + i%3*20
		if i == 1 {
			tokens = 20000
		}
		if _, err := server.store.Pool.Exec(ctx, `INSERT INTO daily_usage(user_id,day,host_id,harness,provider,model,source,input_tokens,data_quality) VALUES($1,$2::date,$3,'h','p','m','synthetic',$4,'measured')`, identity.User.ID, today.AddDate(0, 0, -i).Format("2006-01-02"), hostID, tokens); err != nil {
			t.Fatal(err)
		}
	}
	var result struct {
		Tokens    *usageForecast `json:"tokens"`
		Anomalies []usageAnomaly `json:"anomalies"`
	}
	if err := json.Unmarshal([]byte(expectStatus(t, owner.do(httpServer.URL, http.MethodGet, "/api/v1/analytics/forecast", nil, false), http.StatusOK)), &result); err != nil {
		t.Fatal(err)
	}
	if result.Tokens == nil || result.Tokens.Low > result.Tokens.Projected || result.Tokens.High < result.Tokens.Projected || len(result.Anomalies) != 1 {
		t.Fatalf("unexpected forecast %+v", result)
	}
	for range 2 {
		if err := server.notifySpike(ctx, identity.User.ID, identity.User.Timezone); err != nil {
			t.Fatal(err)
		}
	}
	var alerts int
	if err := server.store.Pool.QueryRow(ctx, `SELECT count(*) FROM notifications WHERE title='Unusual token usage'`).Scan(&alerts); err != nil || alerts != 1 {
		t.Fatalf("%d spike alerts, want 1 (%v)", alerts, err)
	}
}

func TestBenchmarkSummary(t *testing.T) {
	server, httpServer := setupAPI(t)
	owner := bootstrapClient(t, httpServer, "owner@example.test")
	identity := ownerIdentity(t, server)
	ctx := context.Background()
	hostID, err := server.ensureLocalHost(ctx, identity.User.ID)
	if err != nil {
		t.Fatal(err)
	}
	var benchmarkID string
	if err := server.store.Pool.QueryRow(ctx, `INSERT INTO benchmark_definitions(user_id,slug,title,category,description,acceptance_criteria) VALUES($1,'b1','Bug','backend','d','a') RETURNING id`, identity.User.ID).Scan(&benchmarkID); err != nil {
		t.Fatal(err)
	}
	add := func(model string, index, minutes, passed int, cost int64) {
		t.Helper()
		var sessionID string
		key := fmt.Sprintf("%s-%d", model, index)
		if err := server.store.Pool.QueryRow(ctx, `INSERT INTO agent_sessions(user_id,external_id,harness,source) VALUES($1,$2,'h','synthetic') RETURNING id`, identity.User.ID, key).Scan(&sessionID); err != nil {
			t.Fatal(err)
		}
		if _, err := server.store.Pool.Exec(ctx, `INSERT INTO usage_events(user_id,session_id,host_id,observed_at,source,collection_method,external_event_id,fingerprint,harness,total_tokens,harness_cost_micros,data_quality) VALUES($1,$2,$3,now(),'synthetic','test',$4,$5,'h',100,$6,'measured')`, identity.User.ID, sessionID, hostID, key, []byte(key), cost); err != nil {
			t.Fatal(err)
		}
		start := time.Now().Add(-24 * time.Hour)
		if _, err := server.store.Pool.Exec(ctx, `INSERT INTO benchmark_runs(benchmark_id,user_id,session_id,harness,model,status,started_at,ended_at,acceptance_total,acceptance_passed) VALUES($1,$2,$3,'h',$4,'completed',$5,$6,2,$7)`, benchmarkID, identity.User.ID, sessionID, model, start, start.Add(time.Duration(minutes)*time.Minute), passed); err != nil {
			t.Fatal(err)
		}
	}
	for i, minutes := range []int{10, 12, 60} {
		add("fast", i, minutes, 2, 500)
	}
	add("cheap", 0, 20, 1, 100)
	add("cheap", 1, 20, 2, 100)
	add("worse", 0, 90, 1, 900)
	var result struct {
		Items []benchmarkGroup `json:"items"`
	}
	if err := json.Unmarshal([]byte(expectStatus(t, owner.do(httpServer.URL, http.MethodGet, "/api/v1/benchmarks/summary", nil, false), http.StatusOK)), &result); err != nil || len(result.Items) != 3 {
		t.Fatalf("unexpected summary %+v %v", result, err)
	}
	groups := map[string]benchmarkGroup{}
	for _, group := range result.Items {
		groups[group.Model] = group
	}
	if fast := groups["fast"]; fast.Runs != 3 || fast.Successes != 3 || fast.Duration.Median != 720 || fast.SuccessLow < 0.43 || fast.SuccessLow > 0.44 || !fast.Pareto {
		t.Fatalf("unexpected group %+v", fast)
	}
	if groups["cheap"].SuccessRate != 0.5 || !groups["cheap"].Pareto || groups["worse"].Pareto {
		t.Fatalf("wrong frontier: %+v / %+v", groups["cheap"], groups["worse"])
	}
	member, _ := createTestUser(t, server, httpServer.URL, "member@example.test", "member-password-123", "member")
	if other := expectStatus(t, member.do(httpServer.URL, http.MethodGet, "/api/v1/benchmarks/summary", nil, false), http.StatusOK); len(other) > 400 {
		t.Fatalf("another user sees runs: %s", other)
	}
}
