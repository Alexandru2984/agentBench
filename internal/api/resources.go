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
	AgentIOReadBytes   *int64    `json:"agent_io_read_bytes"`
	AgentIOWriteBytes  *int64    `json:"agent_io_write_bytes"`
	AgentIOReadOps     *int64    `json:"agent_io_read_ops"`
	AgentIOWriteOps    *int64    `json:"agent_io_write_ops"`
	HostIOReadBytes    *int64    `json:"host_io_read_bytes"`
	HostIOWriteBytes   *int64    `json:"host_io_write_bytes"`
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
		if !validPercentage(sample.CPUPercent) || !validPercentage(sample.AgentCPUPercent) {
			continue
		}
		validCounters := true
		for _, value := range []*int64{sample.MemoryUsedBytes, sample.MemoryTotalBytes, sample.DiskAvailableBytes, sample.AgentRSSBytes, sample.AgentIOReadBytes, sample.AgentIOWriteBytes, sample.AgentIOReadOps, sample.AgentIOWriteOps, sample.HostIOReadBytes, sample.HostIOWriteBytes} {
			if !validNonnegative(value) {
				validCounters = false
				break
			}
		}
		if !validCounters {
			continue
		}
		command, err := tx.Exec(c.Request.Context(), `INSERT INTO resource_samples(user_id,host_id,collector_id,observed_at,cpu_percent,memory_used_bytes,memory_total_bytes,load_1,disk_available_bytes,process_count,agent_cpu_percent,agent_rss_bytes,agent_io_read_bytes,agent_io_write_bytes,agent_io_read_ops,agent_io_write_ops,host_io_read_bytes,host_io_write_bytes,attribution) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19) ON CONFLICT(host_id,observed_at) DO UPDATE SET cpu_percent=EXCLUDED.cpu_percent,memory_used_bytes=EXCLUDED.memory_used_bytes,memory_total_bytes=EXCLUDED.memory_total_bytes,load_1=EXCLUDED.load_1,disk_available_bytes=EXCLUDED.disk_available_bytes,process_count=EXCLUDED.process_count,agent_cpu_percent=EXCLUDED.agent_cpu_percent,agent_rss_bytes=EXCLUDED.agent_rss_bytes,agent_io_read_bytes=EXCLUDED.agent_io_read_bytes,agent_io_write_bytes=EXCLUDED.agent_io_write_bytes,agent_io_read_ops=EXCLUDED.agent_io_read_ops,agent_io_write_ops=EXCLUDED.agent_io_write_ops,host_io_read_bytes=EXCLUDED.host_io_read_bytes,host_io_write_bytes=EXCLUDED.host_io_write_bytes,attribution=EXCLUDED.attribution`, identity.User.ID, identity.HostID, identity.CollectorID, sample.ObservedAt, sample.CPUPercent, sample.MemoryUsedBytes, sample.MemoryTotalBytes, sample.Load1, sample.DiskAvailableBytes, sample.ProcessCount, sample.AgentCPUPercent, sample.AgentRSSBytes, sample.AgentIOReadBytes, sample.AgentIOWriteBytes, sample.AgentIOReadOps, sample.AgentIOWriteOps, sample.HostIOReadBytes, sample.HostIOWriteBytes, sample.Attribution)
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
		if !isValidUUID(host) {
			respondError(c, http.StatusBadRequest, "validation_error", "Invalid host identifier")
			return
		}
		args = append(args, host)
		hostFilter = " AND host_id=$4"
	}
	query := `WITH selected AS (SELECT * FROM resource_samples WHERE user_id=$1 AND observed_at BETWEEN $2 AND $3` + hostFilter + `), lagged AS (SELECT s.*,lag(agent_io_read_bytes) OVER(PARTITION BY host_id ORDER BY observed_at) previous_agent_read,lag(agent_io_write_bytes) OVER(PARTITION BY host_id ORDER BY observed_at) previous_agent_write,lag(host_io_read_bytes) OVER(PARTITION BY host_id ORDER BY observed_at) previous_host_read,lag(host_io_write_bytes) OVER(PARTITION BY host_id ORDER BY observed_at) previous_host_write FROM selected s) SELECT observed_at,host_id,cpu_percent,memory_used_bytes,memory_total_bytes,load_1,disk_available_bytes,process_count,agent_cpu_percent,agent_rss_bytes,attribution,agent_io_read_bytes,agent_io_write_bytes,agent_io_read_ops,agent_io_write_ops,host_io_read_bytes,host_io_write_bytes,CASE WHEN previous_agent_read IS NULL THEN NULL WHEN agent_io_read_bytes>=previous_agent_read THEN agent_io_read_bytes-previous_agent_read ELSE agent_io_read_bytes END,CASE WHEN previous_agent_write IS NULL THEN NULL WHEN agent_io_write_bytes>=previous_agent_write THEN agent_io_write_bytes-previous_agent_write ELSE agent_io_write_bytes END,CASE WHEN previous_host_read IS NULL THEN NULL WHEN host_io_read_bytes>=previous_host_read THEN host_io_read_bytes-previous_host_read ELSE host_io_read_bytes END,CASE WHEN previous_host_write IS NULL THEN NULL WHEN host_io_write_bytes>=previous_host_write THEN host_io_write_bytes-previous_host_write ELSE host_io_write_bytes END FROM lagged ORDER BY observed_at DESC LIMIT 5000`
	rows, err := s.store.Pool.Query(c.Request.Context(), query, args...)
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
		var memory, total, disk, agentRSS, agentRead, agentWrite, agentReadOps, agentWriteOps, hostRead, hostWrite, agentReadDelta, agentWriteDelta, hostReadDelta, hostWriteDelta *int64
		var processes *int
		if err := rows.Scan(&observed, &hostID, &cpu, &memory, &total, &load, &disk, &processes, &agentCPU, &agentRSS, &attribution, &agentRead, &agentWrite, &agentReadOps, &agentWriteOps, &hostRead, &hostWrite, &agentReadDelta, &agentWriteDelta, &hostReadDelta, &hostWriteDelta); err == nil {
			items = append(items, gin.H{"observed_at": observed, "host_id": hostID, "cpu_percent": cpu, "memory_used_bytes": memory, "memory_total_bytes": total, "load_1": load, "disk_available_bytes": disk, "process_count": processes, "agent_cpu_percent": agentCPU, "agent_rss_bytes": agentRSS, "attribution": attribution, "agent_io_read_bytes": agentRead, "agent_io_write_bytes": agentWrite, "agent_io_read_ops": agentReadOps, "agent_io_write_ops": agentWriteOps, "host_io_read_bytes": hostRead, "host_io_write_bytes": hostWrite, "agent_io_read_delta_bytes": agentReadDelta, "agent_io_write_delta_bytes": agentWriteDelta, "host_io_read_delta_bytes": hostReadDelta, "host_io_write_delta_bytes": hostWriteDelta})
		}
	}
	if s.rowsFailed(c, rows) {
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "attribution_note": "Host metrics are not session metrics. Shared agent process resources are reported only at harness level and never counted once per session.", "io_note": "Agent counters are logical process I/O from procfs; host counters are OS block-layer bytes from base devices in /proc/diskstats. Deltas are per-sample, not daily totals. Counter resets fall back to the new cumulative value. These are not physical NAND writes or SSD wear measurements."})
}
