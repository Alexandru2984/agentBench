package api

import (
	"bufio"
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Alexandru2984/agentbench/internal/adapters"
	"github.com/Alexandru2984/agentbench/internal/auth"
	"github.com/Alexandru2984/agentbench/internal/telemetry"
	"github.com/gin-gonic/gin"
)

const maxUploadBytes = 4 << 20

// readUpload returns one bounded multipart file. The hard body cap applies before
// parsing; ParseMultipartForm alone only limits memory and spills to disk.
func readUpload(c *gin.Context, label string) ([]byte, bool) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxUploadBytes+64<<10)
	if err := c.Request.ParseMultipartForm(maxUploadBytes); err != nil {
		respondError(c, http.StatusBadRequest, "invalid_upload", label+" is malformed or exceeds the 4 MiB limit")
		return nil, false
	}
	defer func() { _ = c.Request.MultipartForm.RemoveAll() }()
	file, header, err := c.Request.FormFile("file")
	if err != nil || header.Size > maxUploadBytes {
		respondError(c, http.StatusBadRequest, "invalid_upload", "A file of up to 4 MiB is required")
		return nil, false
	}
	defer file.Close()
	body, err := io.ReadAll(io.LimitReader(file, maxUploadBytes+1))
	if err != nil || len(body) > maxUploadBytes {
		respondError(c, http.StatusBadRequest, "invalid_upload", "Unable to read a bounded upload")
		return nil, false
	}
	return body, true
}

func (s *Server) importFile(c *gin.Context) {
	body, ok := readUpload(c, "Upload")
	if !ok {
		return
	}
	source := c.PostForm("source")
	preview := c.PostForm("preview") == "true"
	identity := currentIdentity(c)
	hostID, err := s.ensureLocalHost(c.Request.Context(), identity.User.ID)
	if err != nil {
		respondError(c, http.StatusInternalServerError, "host_failed", "Unable to initialize import host")
		return
	}
	collectorIdentity := auth.Identity{User: identity.User, HostID: hostID}
	accepted, rejected, duplicates := 0, 0, 0
	switch source {
	case "opencode-stats":
		stats, err := adapters.ParseOpenCodeStats(bytes.NewReader(body))
		if err != nil {
			respondError(c, http.StatusBadRequest, "invalid_import", "Unsupported OpenCode stats JSON")
			return
		}
		accepted = len(stats.Models) + 1
		if !preview {
			err = s.persistOpenCodeStats(c.Request.Context(), collectorIdentity, stats)
			if err != nil {
				respondError(c, http.StatusBadRequest, "invalid_import", "Only valid daily OpenCode stats ranges are accepted")
				return
			}
		}
	case "codex-jsonl":
		observed := time.Now().UTC()
		if value := c.PostForm("observed_at"); value != "" {
			observed, err = time.Parse(time.RFC3339, value)
			if err != nil {
				respondError(c, http.StatusBadRequest, "validation_error", "Invalid observation timestamp")
				return
			}
		}
		events, err := adapters.ParseCodexJSONL(bytes.NewReader(body), observed)
		if err != nil {
			respondError(c, http.StatusBadRequest, "invalid_import", "Unsupported or unsafe Codex JSONL export")
			return
		}
		accepted = len(events)
		if !preview && len(events) > 0 {
			result := s.persistEvents(c.Request.Context(), collectorIdentity, events)
			if result.err != nil {
				respondError(c, http.StatusInternalServerError, "import_failed", "Unable to persist Codex events")
				return
			}
			accepted, duplicates = result.Accepted, result.Duplicates
		}
	case "events-json", "events-jsonl":
		var events []telemetry.Event
		if source == "events-json" {
			var batch struct {
				Events []telemetry.Event `json:"events"`
			}
			decoder := json.NewDecoder(bytes.NewReader(body))
			decoder.DisallowUnknownFields()
			decoder.UseNumber()
			if err := decoder.Decode(&batch); err != nil {
				respondError(c, http.StatusBadRequest, "invalid_import", "Expected a canonical events JSON object without unknown fields")
				return
			}
			events = batch.Events
			if len(events) > telemetry.MaxBatchSize {
				respondError(c, http.StatusBadRequest, "invalid_import", "Canonical JSON imports are limited to 100 events")
				return
			}
		} else {
			scanner := bufio.NewScanner(bytes.NewReader(body))
			scanner.Buffer(make([]byte, 4096), 128<<10)
			for scanner.Scan() {
				line := bytes.TrimSpace(scanner.Bytes())
				if len(line) == 0 {
					continue
				}
				if len(events) >= telemetry.MaxBatchSize {
					respondError(c, http.StatusBadRequest, "invalid_import", "Canonical JSONL imports are limited to 100 events")
					return
				}
				var event telemetry.Event
				dec := json.NewDecoder(bytes.NewReader(line))
				dec.DisallowUnknownFields()
				dec.UseNumber()
				if dec.Decode(&event) == nil {
					events = append(events, event)
				} else {
					rejected++
				}
			}
		}
		valid := make([]telemetry.Event, 0, len(events))
		for _, event := range events {
			if event.Normalize(time.Now()) != nil {
				rejected++
				continue
			}
			valid = append(valid, event)
		}
		accepted = len(valid)
		if !preview && len(valid) > 0 {
			result := s.persistEvents(c.Request.Context(), collectorIdentity, valid)
			if result.err != nil {
				respondError(c, http.StatusInternalServerError, "import_failed", "Unable to persist imported events")
				return
			}
			accepted, duplicates = result.Accepted, result.Duplicates
		}
	case "usage-csv":
		events, csvRejected, err := parseUsageCSV(bytes.NewReader(body))
		rejected += csvRejected
		if err != nil {
			respondError(c, http.StatusBadRequest, "invalid_import", err.Error())
			return
		}
		accepted = len(events)
		if !preview && len(events) > 0 {
			result := s.persistEvents(c.Request.Context(), collectorIdentity, events)
			if result.err != nil {
				respondError(c, http.StatusInternalServerError, "import_failed", "Unable to persist CSV events")
				return
			}
			accepted, duplicates = result.Accepted, result.Duplicates
		}
	default:
		respondError(c, http.StatusBadRequest, "unsupported_import", "Supported sources: opencode-stats, codex-jsonl, events-json, events-jsonl, usage-csv")
		return
	}
	status := "previewed"
	if !preview {
		status = "completed"
		if rejected > 0 {
			status = "completed_with_errors"
		}
		var importID string
		_ = s.store.Pool.QueryRow(c.Request.Context(), `INSERT INTO imports(user_id,source,status,rows_accepted,rows_rejected,completed_at) VALUES($1,$2,$3,$4,$5,now()) RETURNING id`, identity.User.ID, source, status, accepted, rejected).Scan(&importID)
		s.publishChange(c.Request.Context(), identity.User.ID)
	}
	c.JSON(http.StatusOK, gin.H{"status": status, "accepted": accepted, "rejected": rejected, "duplicates": duplicates, "preview": preview, "filename_persisted": false, "raw_file_persisted": false})
}

func parseUsageCSV(reader io.Reader) ([]telemetry.Event, int, error) {
	records, err := csv.NewReader(io.LimitReader(reader, 4<<20)).ReadAll()
	if err != nil || len(records) < 2 || len(records) > 10001 {
		return nil, 0, fmt.Errorf("CSV must contain a header and 1–10000 rows")
	}
	required := []string{"observed_at", "source", "external_event_id", "harness"}
	indices := map[string]int{}
	for i, name := range records[0] {
		indices[name] = i
	}
	for _, name := range required {
		if _, ok := indices[name]; !ok {
			return nil, 0, fmt.Errorf("missing required CSV column %s", name)
		}
	}
	events := []telemetry.Event{}
	rejected := 0
	for _, record := range records[1:] {
		get := func(name string) string {
			index, ok := indices[name]
			if !ok || index >= len(record) {
				return ""
			}
			return record[index]
		}
		observed, err := time.Parse(time.RFC3339, get("observed_at"))
		if err != nil {
			rejected++
			continue
		}
		event := telemetry.Event{ObservedAt: observed, Source: get("source"), SourceVersion: get("source_version"), CollectionMethod: "csv_import", ExternalEventID: get("external_event_id"), ExternalSessionID: get("external_session_id"), ProjectExternalID: get("project_external_id"), Harness: get("harness"), Provider: get("provider"), Model: get("model"), ToolCategory: get("tool_category"), DataQuality: telemetry.Manual}
		rowInvalid := false
		for name, target := range map[string]**int64{"input_tokens": &event.InputTokens, "output_tokens": &event.OutputTokens, "cache_read_tokens": &event.CacheReadTokens, "cache_write_tokens": &event.CacheWriteTokens, "reasoning_tokens": &event.ReasoningTokens, "request_count": &event.RequestCount, "duration_ms": &event.DurationMS} {
			if value := strings.TrimSpace(get(name)); value != "" {
				number, err := strconv.ParseInt(value, 10, 64)
				if err != nil || number < 0 {
					rowInvalid = true
					break
				}
				*target = &number
			}
		}
		if rowInvalid {
			rejected++
			continue
		}
		if event.Normalize(time.Now()) != nil {
			rejected++
			continue
		}
		events = append(events, event)
	}
	return events, rejected, nil
}

func (s *Server) listImports(c *gin.Context) {
	rows, err := s.store.Pool.Query(c.Request.Context(), `SELECT id,source,status,rows_accepted,rows_rejected,error_summary,created_at,completed_at FROM imports WHERE user_id=$1 ORDER BY created_at DESC LIMIT 100`, currentIdentity(c).User.ID)
	if err != nil {
		respondError(c, http.StatusInternalServerError, "database_error", "Unable to load import history")
		return
	}
	defer rows.Close()
	items := []gin.H{}
	for rows.Next() {
		var id, source, status, errors string
		var accepted, rejected int
		var created time.Time
		var completed *time.Time
		if err := rows.Scan(&id, &source, &status, &accepted, &rejected, &errors, &created, &completed); err == nil {
			items = append(items, gin.H{"id": id, "source": source, "status": status, "rows_accepted": accepted, "rows_rejected": rejected, "error_summary": errors, "created_at": created, "completed_at": completed})
		}
	}
	if s.rowsFailed(c, rows) {
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

// sanitizeCSVCell neutralizes spreadsheet formula injection on export.
func sanitizeCSVCell(value string) string {
	if value != "" && strings.ContainsRune("=+-@\t\r\n", rune(value[0])) {
		return "'" + value
	}
	return value
}
