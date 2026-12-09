package main

import "time"

type resourceSample struct {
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
