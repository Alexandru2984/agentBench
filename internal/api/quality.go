package api

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"encoding/xml"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

func (s *Server) importQualityReport(c *gin.Context) {
	if err := c.Request.ParseMultipartForm(4 << 20); err != nil {
		respondError(c, http.StatusBadRequest, "invalid_upload", "Quality report exceeds the 4 MiB limit")
		return
	}
	file, header, err := c.Request.FormFile("file")
	if err != nil || header.Size > 4<<20 {
		respondError(c, http.StatusBadRequest, "invalid_upload", "A report of up to 4 MiB is required")
		return
	}
	defer file.Close()
	body, err := io.ReadAll(io.LimitReader(file, 4<<20+1))
	if err != nil || len(body) > 4<<20 {
		respondError(c, http.StatusBadRequest, "invalid_upload", "Unable to read report")
		return
	}
	reportType := c.PostForm("report_type")
	var total, passed, failed, skipped, coverage, findings *int
	switch reportType {
	case "junit":
		total, passed, failed, skipped, err = parseJUnit(body)
	case "lcov":
		total, passed, coverage, err = parseLCOV(body)
	case "sarif":
		findings, err = parseSARIF(body)
	default:
		respondError(c, http.StatusBadRequest, "unsupported_report", "Supported report types: junit, lcov, sarif")
		return
	}
	if err != nil {
		respondError(c, http.StatusBadRequest, "invalid_report", "Report is malformed or exceeds safety limits")
		return
	}
	observed := time.Now().UTC()
	if value := c.PostForm("observed_at"); value != "" {
		observed, err = time.Parse(time.RFC3339, value)
		if err != nil {
			respondError(c, http.StatusBadRequest, "validation_error", "Invalid observation time")
			return
		}
	}
	fingerprint := sha256.Sum256(body)
	identity := currentIdentity(c)
	projectID, ok1 := parseOptionalUUID(c.PostForm("project_id"))
	runID, ok2 := parseOptionalUUID(c.PostForm("benchmark_run_id"))
	sessionID, ok3 := parseOptionalUUID(c.PostForm("session_id"))
	if !ok1 || !ok2 || !ok3 {
		respondError(c, http.StatusBadRequest, "validation_error", "Association identifiers must be valid UUIDs")
		return
	}
	result, err := s.store.Pool.Exec(c.Request.Context(), `INSERT INTO quality_reports(user_id,project_id,benchmark_run_id,session_id,report_type,observed_at,tests_total,tests_passed,tests_failed,tests_skipped,coverage_basis_points,findings,source,fingerprint) SELECT $1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14 WHERE ($2::uuid IS NULL OR EXISTS(SELECT 1 FROM projects WHERE id=$2 AND user_id=$1)) AND ($3::uuid IS NULL OR EXISTS(SELECT 1 FROM benchmark_runs WHERE id=$3 AND user_id=$1)) AND ($4::uuid IS NULL OR EXISTS(SELECT 1 FROM agent_sessions WHERE id=$4 AND user_id=$1)) ON CONFLICT DO NOTHING`, identity.User.ID, projectID, runID, sessionID, reportType, observed, total, passed, failed, skipped, coverage, findings, reportType+"_import", fingerprint[:])
	if err != nil {
		s.logger.Error("quality report insert failed", "error", err)
		respondError(c, http.StatusInternalServerError, "import_failed", "Unable to save quality summary")
		return
	}
	if result.RowsAffected() == 0 {
		respondError(c, http.StatusConflict, "duplicate_or_invalid_association", "Report is a duplicate or an association was not found")
		return
	}
	c.JSON(http.StatusCreated, gin.H{"imported": true, "report_type": reportType, "tests_total": total, "tests_passed": passed, "tests_failed": failed, "tests_skipped": skipped, "coverage_basis_points": coverage, "findings": findings, "raw_report_persisted": false, "source_snippets_persisted": false})
}

func parseJUnit(body []byte) (*int, *int, *int, *int, error) {
	type suite struct {
		Tests    int `xml:"tests,attr"`
		Failures int `xml:"failures,attr"`
		Errors   int `xml:"errors,attr"`
		Skipped  int `xml:"skipped,attr"`
	}
	type document struct {
		Tests    int     `xml:"tests,attr"`
		Failures int     `xml:"failures,attr"`
		Errors   int     `xml:"errors,attr"`
		Skipped  int     `xml:"skipped,attr"`
		Suites   []suite `xml:"testsuite"`
	}
	var doc document
	decoder := xml.NewDecoder(bytes.NewReader(body))
	decoder.Strict = true
	if err := decoder.Decode(&doc); err != nil {
		return nil, nil, nil, nil, err
	}
	if len(doc.Suites) > 10000 {
		return nil, nil, nil, nil, io.ErrUnexpectedEOF
	}
	if doc.Tests == 0 && len(doc.Suites) > 0 {
		for _, suite := range doc.Suites {
			doc.Tests += suite.Tests
			doc.Failures += suite.Failures
			doc.Errors += suite.Errors
			doc.Skipped += suite.Skipped
		}
	}
	if doc.Tests < 0 || doc.Failures < 0 || doc.Errors < 0 || doc.Skipped < 0 || doc.Tests > 10000000 || doc.Failures+doc.Errors+doc.Skipped > doc.Tests {
		return nil, nil, nil, nil, strconv.ErrSyntax
	}
	passed := doc.Tests - doc.Failures - doc.Errors - doc.Skipped
	return &doc.Tests, &passed, pointerInt(doc.Failures + doc.Errors), &doc.Skipped, nil
}

func parseLCOV(body []byte) (*int, *int, *int, error) {
	lines, hit := 0, 0
	for _, rawLine := range strings.Split(string(body), "\n") {
		line := strings.TrimSpace(rawLine)
		if strings.HasPrefix(line, "LF:") {
			value, err := strconv.Atoi(strings.TrimSpace(strings.TrimPrefix(line, "LF:")))
			if err != nil || value < 0 {
				return nil, nil, nil, err
			}
			lines += value
		} else if strings.HasPrefix(line, "LH:") {
			value, err := strconv.Atoi(strings.TrimSpace(strings.TrimPrefix(line, "LH:")))
			if err != nil || value < 0 {
				return nil, nil, nil, err
			}
			hit += value
		}
	}
	if lines == 0 || hit > lines {
		return nil, nil, nil, strconv.ErrSyntax
	}
	basisPoints := hit * 10000 / lines
	return &lines, &hit, &basisPoints, nil
}

func parseSARIF(body []byte) (*int, error) {
	var report struct {
		Runs []struct {
			Results []json.RawMessage `json:"results"`
		} `json:"runs"`
	}
	if err := json.Unmarshal(body, &report); err != nil || len(report.Runs) > 100 {
		return nil, err
	}
	count := 0
	for _, run := range report.Runs {
		count += len(run.Results)
		if count > 1000000 {
			return nil, io.ErrUnexpectedEOF
		}
	}
	return &count, nil
}

func (s *Server) listQualityReports(c *gin.Context) {
	rows, err := s.store.Pool.Query(c.Request.Context(), `SELECT q.id,q.project_id,p.alias,q.benchmark_run_id,q.session_id,q.report_type,q.observed_at,q.tests_total,q.tests_passed,q.tests_failed,q.tests_skipped,q.coverage_basis_points,q.findings,q.source,q.created_at FROM quality_reports q LEFT JOIN projects p ON p.id=q.project_id WHERE q.user_id=$1 ORDER BY q.observed_at DESC LIMIT 200`, currentIdentity(c).User.ID)
	if err != nil {
		respondError(c, http.StatusInternalServerError, "database_error", "Unable to load quality reports")
		return
	}
	defer rows.Close()
	items := []gin.H{}
	for rows.Next() {
		var id, reportType, source string
		var projectID, projectAlias, runID, sessionID *string
		var total, passed, failed, skipped, coverage, findings *int
		var observed, created time.Time
		if err := rows.Scan(&id, &projectID, &projectAlias, &runID, &sessionID, &reportType, &observed, &total, &passed, &failed, &skipped, &coverage, &findings, &source, &created); err == nil {
			var passRate *float64
			if total != nil && passed != nil && *total > 0 {
				v := float64(*passed) / float64(*total)
				passRate = &v
			}
			items = append(items, gin.H{"id": id, "project_id": projectID, "project": projectAlias, "benchmark_run_id": runID, "session_id": sessionID, "report_type": reportType, "observed_at": observed, "tests_total": total, "tests_passed": passed, "tests_failed": failed, "tests_skipped": skipped, "pass_rate": passRate, "coverage_basis_points": coverage, "findings": findings, "source": source, "created_at": created})
		}
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (s *Server) deleteQualityReport(c *gin.Context) {
	if !isValidUUID(c.Param("id")) {
		respondError(c, http.StatusNotFound, "not_found", "Quality report not found")
		return
	}
	result, err := s.store.Pool.Exec(c.Request.Context(), `DELETE FROM quality_reports WHERE id=$1 AND user_id=$2`, c.Param("id"), currentIdentity(c).User.ID)
	if err != nil || result.RowsAffected() == 0 {
		respondError(c, http.StatusNotFound, "not_found", "Quality report not found")
		return
	}
	c.Status(http.StatusNoContent)
}

func pointerInt(value int) *int { return &value }
func parseOptionalUUID(value string) (any, bool) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return nil, true
	}
	if isValidUUID(trimmed) {
		return trimmed, true
	}
	return nil, false
}
