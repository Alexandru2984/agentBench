package api

import (
	"context"
	"fmt"
	"time"
)

func (s *Server) runAlerts(ctx context.Context) {
	rows, err := s.store.Pool.Query(ctx, `SELECT id,user_id,name,COALESCE(last_heartbeat_at,created_at) FROM collectors WHERE enabled AND revoked_at IS NULL AND COALESCE(last_heartbeat_at,created_at)<now()-interval '5 minutes'`)
	if err == nil {
		for rows.Next() {
			var id, userID, name string
			var lastSeen time.Time
			if rows.Scan(&id, &userID, &name, &lastSeen) == nil {
				// Keyed by the last heartbeat: one alert per outage, not one per hour.
				_ = s.notifier.Notify(ctx, userID, fmt.Sprintf("collector-offline:%s:%d", id, lastSeen.Unix()), "warning", "Collector offline", fmt.Sprintf("Collector %s has not sent a heartbeat for more than five minutes.", name), 365*24*time.Hour)
			}
		}
		rows.Close()
	}
	rows, err = s.store.Pool.Query(ctx, `SELECT id,user_id,provider,plan_name,renewal_on FROM subscriptions WHERE active AND renewal_on BETWEEN current_date AND current_date+7`)
	if err == nil {
		for rows.Next() {
			var id, userID, provider, plan string
			var renewal time.Time
			if rows.Scan(&id, &userID, &provider, &plan, &renewal) == nil {
				_ = s.notifier.Notify(ctx, userID, "subscription-renewal:"+id+":"+renewal.Format("2006-01-02"), "info", "Subscription renewal approaching", fmt.Sprintf("%s %s renews on %s.", provider, plan, renewal.Format("2006-01-02")), 24*time.Hour)
			}
		}
		rows.Close()
	}
	s.evaluateBudgetAlerts(ctx)
}
