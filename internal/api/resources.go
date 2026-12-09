package api

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

type resourceInput struct {
	ObservedAt         time.Time `json:"observed_at"`
	CPUPercent         *float64  `json:"cpu_percent"`
	MemoryUsedBytes    *int64    `json:"memory_used_bytes"`
	MemoryTotalBytes   *int64    `json:"memory_total_bytes"`
	Load1              *float64  `json:"load_1"`
	DiskAvailableBytes *int64    `json:"disk_available_bytes"`
	ProcessCount       *int      `json:"process_count"`
	AgentCPUPercent    *float64  `json:"agent_cpu_percent"`
	AgentRSSBytes      *int64    `json:"agent_rss_bytes"`
	Attribution        string    `json:"attribution"`
}

func (s *Server) ingestResources(c *gin.Context) {
	var input struct {
		Samples []resourceInput `json:"samples" binding:"required"`
	}
	if err := decodeStrict(c, &input, 1<<20); err != nil || len(input.Samples) == 0 || len(input.Samples) > 100 {
		respondError(c, http.StatusBadRequest, "invalid_samples", "A batch must contain 1–100 valid resource samples")
		return
	}
	identity := currentIdentity(c)
	tx, err := s.store.Pool.Begin(c.Request.Context())
	if err != nil {
		respondError(c, http.StatusInternalServerError, "ingestion_failed", "Unable to store resource samples")
		return
	}
	defer func() { _ = tx.Rollback(c.Request.Context()) }()
	accepted := 0
	for _, sample := range input.Samples {
		if sample.ObservedAt.After(time.Now().Add(5*time.Minute)) || sample.ObservedAt.Before(time.Now().AddDate(-1, 0, 0)) || sample.Attribution != "host" && sample.Attribution != "harness" && sample.Attribution != "session_estimated" {
			continue
		}
		if !validPercentage(sample.CPUPercent) || !validPercentage(sample.AgentCPUPercent) || !validNonnegative(sample.MemoryUsedBytes) || !validNonnegative(sample.MemoryTotalBytes) || !validNonnegative(sample.DiskAvailableBytes) || !validNonnegative(sample.AgentRSSBytes) {
			continue
		}
		command, err := tx.Exec(c.Request.Context(), `INSERT INTO resource_samples(user_id,host_id,collector_id,observed_at,cpu_percent,memory_used_bytes,memory_total_bytes,load_1,disk_available_bytes,process_count,agent_cpu_percent,agent_rss_bytes,attribution) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13) ON CONFLICT(host_id,observed_at) DO UPDATE SET cpu_percent=EXCLUDED.cpu_percent,memory_used_bytes=EXCLUDED.memory_used_bytes,memory_total_bytes=EXCLUDED.memory_total_bytes,load_1=EXCLUDED.load_1,disk_available_bytes=EXCLUDED.disk_available_bytes,process_count=EXCLUDED.process_count,agent_cpu_percent=EXCLUDED.agent_cpu_percent,agent_rss_bytes=EXCLUDED.agent_rss_bytes,attribution=EXCLUDED.attribution`, identity.User.ID, identity.HostID, identity.CollectorID, sample.ObservedAt, sample.CPUPercent, sample.MemoryUsedBytes, sample.MemoryTotalBytes, sample.Load1, sample.DiskAvailableBytes, sample.ProcessCount, sample.AgentCPUPercent, sample.AgentRSSBytes, sample.Attribution)
		if err != nil {
			respondError(c, http.StatusInternalServerError, "ingestion_failed", "Unable to store resource samples")
			return
		}
		accepted += int(command.RowsAffected())
	}
	if err := tx.Commit(c.Request.Context()); err != nil {
		respondError(c, http.StatusInternalServerError, "ingestion_failed", "Unable to commit resource samples")
		return
	}
	c.JSON(http.StatusAccepted, gin.H{"accepted": accepted, "rejected": len(input.Samples) - accepted})
}

func validPercentage(value *float64) bool { return value == nil || *value >= 0 && *value <= 100000 }
func validNonnegative(value *int64) bool  { return value == nil || *value >= 0 }

func (s *Server) resources(c *gin.Context) {
	rangeValue, ok := parseDateRange(c)
	if !ok {
		return
	}
	args := []any{currentIdentity(c).User.ID, rangeValue.From, rangeValue.To}
	hostFilter := ""
	if host := c.Query("host"); host != "" {
		args = append(args, host)
		hostFilter = " AND host_id=$4"
	}
	rows, err := s.store.Pool.Query(c.Request.Context(), `SELECT observed_at,host_id,cpu_percent,memory_used_bytes,memory_total_bytes,load_1,disk_available_bytes,process_count,agent_cpu_percent,agent_rss_bytes,attribution FROM resource_samples WHERE user_id=$1 AND observed_at BETWEEN $2 AND $3`+hostFilter+` ORDER BY observed_at DESC LIMIT 5000`, args...)
	if err != nil {
		respondError(c, http.StatusInternalServerError, "database_error", "Unable to load resource history")
		return
	}
	defer rows.Close()
	items := []gin.H{}
	for rows.Next() {
		var observed time.Time
		var hostID, attribution string
		var cpu, load, agentCPU *float64
		var memory, total, disk, agentRSS *int64
		var processes *int
		if err := rows.Scan(&observed, &hostID, &cpu, &memory, &total, &load, &disk, &processes, &agentCPU, &agentRSS, &attribution); err == nil {
			items = append(items, gin.H{"observed_at": observed, "host_id": hostID, "cpu_percent": cpu, "memory_used_bytes": memory, "memory_total_bytes": total, "load_1": load, "disk_available_bytes": disk, "process_count": processes, "agent_cpu_percent": agentCPU, "agent_rss_bytes": agentRSS, "attribution": attribution})
		}
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "attribution_note": "Host metrics are not session metrics. Shared agent process resources are reported only at harness level and never counted once per session."})
}
