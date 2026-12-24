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

const (
	maxSSEClientsPerUser = 8
	maxSSEClientsTotal   = 256
)

type liveBroker struct {
	mu      sync.Mutex
	clients map[string]map[chan []byte]string // user -> stream -> auth session
	total   int
}

func newLiveBroker() *liveBroker {
	return &liveBroker{clients: make(map[string]map[chan []byte]string)}
}

func (b *liveBroker) publish(userID string, payload any) {
	if userID == "" {
		return
	}
	data, err := json.Marshal(payload)
	if err != nil {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	for client := range b.clients[userID] {
		select {
		case client <- data:
		default:
			// Slow clients skip intermediate updates rather than blocking ingestion.
		}
	}
}

func (b *liveBroker) subscribe(userID, sessionID string) (chan []byte, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.total >= maxSSEClientsTotal || len(b.clients[userID]) >= maxSSEClientsPerUser {
		return nil, false
	}
	client := make(chan []byte, 4)
	if b.clients[userID] == nil {
		b.clients[userID] = make(map[chan []byte]string)
	}
	b.clients[userID][client] = sessionID
	b.total++
	return client, true
}

func (b *liveBroker) unsubscribe(userID string, client chan []byte) {
	b.mu.Lock()
	defer b.mu.Unlock()
	userClients := b.clients[userID]
	if _, exists := userClients[client]; !exists {
		return
	}
	delete(userClients, client)
	b.total--
	if len(userClients) == 0 {
		delete(b.clients, userID)
	}
	close(client)
}

func (b *liveBroker) disconnectUser(userID string) {
	b.disconnectWhere(userID, func(string) bool { return true })
}

func (b *liveBroker) disconnectSession(userID, sessionID string) {
	b.disconnectWhere(userID, func(owner string) bool { return owner == sessionID })
}

func (b *liveBroker) disconnectOtherSessions(userID, keepSessionID string) {
	b.disconnectWhere(userID, func(owner string) bool { return owner != keepSessionID })
}

func (b *liveBroker) disconnectWhere(userID string, match func(sessionID string) bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	userClients := b.clients[userID]
	for client, sessionID := range userClients {
		if match(sessionID) {
			close(client)
			delete(userClients, client)
			b.total--
		}
	}
	if len(userClients) == 0 {
		delete(b.clients, userID)
	}
}

func (b *liveBroker) closeAll() {
	b.mu.Lock()
	defer b.mu.Unlock()
	for userID, userClients := range b.clients {
		for client := range userClients {
			close(client)
		}
		delete(b.clients, userID)
	}
	b.total = 0
}

func (s *Server) live(c *gin.Context) {
	flusher, ok := c.Writer.(http.Flusher)
	if !ok {
		respondError(c, http.StatusInternalServerError, "stream_unavailable", "Streaming is unavailable")
		return
	}
	identity := currentIdentity(c)
	userID := identity.User.ID
	client, allowed := s.sse.subscribe(userID, identity.SessionID)
	if !allowed {
		respondError(c, http.StatusTooManyRequests, "too_many_streams", "Too many concurrent live streams; close unused tabs or rely on polling fallback")
		return
	}
	defer s.sse.unsubscribe(userID, client)

	c.Header("Content-Type", "text/event-stream")
	c.Header("Cache-Control", "no-cache")
	c.Header("X-Accel-Buffering", "no")
	fmt.Fprint(c.Writer, ": connected\n\n")
	flusher.Flush()
	heartbeat := time.NewTicker(20 * time.Second)
	defer heartbeat.Stop()
	for {
		select {
		case <-c.Request.Context().Done():
			return
		case <-heartbeat.C:
			// The cookie is only checked when the stream opens. Re-check so an
			// expired or revoked session cannot keep receiving updates.
			if active, err := s.auth.SessionActive(c.Request.Context(), identity.SessionID); err == nil && !active {
				return
			}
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
	s.sse.publish(userID, map[string]any{"type": "telemetry_changed", "observed_at": time.Now().UTC()})
}
