package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
)

type liveBroker struct {
	mu      sync.Mutex
	clients map[chan []byte]struct{}
}

func newLiveBroker() *liveBroker { return &liveBroker{clients: make(map[chan []byte]struct{})} }

func (b *liveBroker) publish(payload any) {
	data, err := json.Marshal(payload)
	if err != nil {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	for client := range b.clients {
		select {
		case client <- data:
		default:
			// Slow clients skip intermediate updates rather than blocking ingestion.
		}
	}
}

func (b *liveBroker) subscribe() chan []byte {
	client := make(chan []byte, 4)
	b.mu.Lock()
	b.clients[client] = struct{}{}
	b.mu.Unlock()
	return client
}

func (b *liveBroker) unsubscribe(client chan []byte) {
	b.mu.Lock()
	delete(b.clients, client)
	close(client)
	b.mu.Unlock()
}

func (s *Server) live(c *gin.Context) {
	c.Header("Content-Type", "text/event-stream")
	c.Header("Cache-Control", "no-cache")
	c.Header("X-Accel-Buffering", "no")
	client := s.sse.subscribe()
	defer s.sse.unsubscribe(client)
	flusher, ok := c.Writer.(http.Flusher)
	if !ok {
		respondError(c, http.StatusInternalServerError, "stream_unavailable", "Streaming is unavailable")
		return
	}
	fmt.Fprint(c.Writer, ": connected\n\n")
	flusher.Flush()
	heartbeat := time.NewTicker(20 * time.Second)
	defer heartbeat.Stop()
	for {
		select {
		case <-c.Request.Context().Done():
			return
		case <-heartbeat.C:
			fmt.Fprint(c.Writer, ": heartbeat\n\n")
			flusher.Flush()
		case payload, ok := <-client:
			if !ok {
				return
			}
			fmt.Fprintf(c.Writer, "event: update\ndata: %s\n\n", payload)
			flusher.Flush()
		}
	}
}

func (s *Server) publishChange(ctx context.Context, userID string) {
	s.sse.publish(map[string]any{"type": "telemetry_changed", "user_id": userID, "observed_at": time.Now().UTC()})
}
