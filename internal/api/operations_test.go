package api

import (
	"io"
	"net/http"
	"testing"
)

func TestRetentionEndpoint(t *testing.T) {
	_, httpServer := setupAPI(t)
	owner := bootstrapClient(t, httpServer, "owner@example.test")
	response := owner.do(httpServer.URL, http.MethodPost, "/api/v1/retention/run", map[string]any{}, true)
	if response.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(response.Body)
		t.Fatalf("retention status %d: %s", response.StatusCode, body)
	}
	response.Body.Close()
}
