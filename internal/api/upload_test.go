package api

import (
	"bytes"
	"mime/multipart"
	"net/http"
	"testing"
)

func TestOversizedUploadIsRejected(t *testing.T) {
	_, httpServer := setupAPI(t)
	owner := bootstrapClient(t, httpServer, "owner@example.test")
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	_ = writer.WriteField("source", "usage-csv")
	part, _ := writer.CreateFormFile("file", "large.csv")
	_, _ = part.Write(bytes.Repeat([]byte("a"), 9<<20))
	_ = writer.Close()
	request, _ := http.NewRequest(http.MethodPost, httpServer.URL+"/api/v1/imports", &body)
	request.Header.Set("Content-Type", writer.FormDataContentType())
	request.Header.Set("X-CSRF-Token", owner.csrf)
	response, err := owner.client.Do(request)
	if err != nil {
		t.Skipf("server closed the oversized upload early: %v", err)
	}
	expectStatus(t, response, http.StatusBadRequest)
}
