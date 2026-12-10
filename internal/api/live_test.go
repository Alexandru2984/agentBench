package api

import (
	"bufio"
	"net/http"
	"testing"
	"time"
)

func TestLiveStreamSurvivesLegacyWriteTimeout(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping long SSE verification in short mode")
	}
	_, httpServer := setupAPI(t)
	client := bootstrapClient(t, httpServer, "owner@example.test")
	client.client.Timeout = 60 * time.Second
	request, _ := http.NewRequest(http.MethodGet, httpServer.URL+"/api/v1/live", nil)
	response, err := client.client.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("SSE status = %d", response.StatusCode)
	}
	reader := bufio.NewReader(response.Body)
	deadline := time.Now().Add(50 * time.Second)
	heartbeats := 0
	for heartbeats < 2 && time.Now().Before(deadline) {
		line, err := reader.ReadString('\n')
		if err != nil {
			t.Fatalf("SSE closed before two heartbeats: %v", err)
		}
		if line == ": heartbeat\n" {
			heartbeats++
		}
	}
	if heartbeats != 2 {
		t.Fatal("SSE heartbeat sequence was not observed")
	}
}
