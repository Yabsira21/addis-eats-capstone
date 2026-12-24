// Package stream manages short-lived WebSocket stream tickets and live order status broadcasting.
package stream

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"sync"
	"time"

	"github.com/addis-eats/addis-eats-capstone/internal/user"
	"github.com/coder/websocket"
)

const TicketTTL = 30 * time.Second

// ErrInvalidTicket is returned when a stream ticket is missing, reused, or expired.
var ErrInvalidTicket = errors.New("stream: invalid or expired ticket")

// StreamTicket stores a single-use hashed ticket for WebSocket upgrade.
type StreamTicket struct {
	Hash      string
	UserID    string
	Role      user.Role
	ExpiresAt time.Time
}

// TicketStore abstracts single-use stream ticket persistence.
type TicketStore interface {
	Issue(ctx context.Context, userID string, role user.Role, now time.Time) (string, error)
	Consume(ctx context.Context, plain string, now time.Time) (StreamTicket, error)
	PurgeExpired(ctx context.Context, now time.Time) int
}

// MemoryTicketStore is a concurrency-safe in-memory TicketStore.
type MemoryTicketStore struct {
	mu      sync.Mutex
	tickets map[string]StreamTicket
}

func NewMemoryTicketStore() *MemoryTicketStore {
	return &MemoryTicketStore{tickets: make(map[string]StreamTicket)}
}

func hashTicket(plain string) string {
	sum := sha256.Sum256([]byte(plain))
	return hex.EncodeToString(sum[:])
}

func (s *MemoryTicketStore) Issue(_ context.Context, userID string, role user.Role, now time.Time) (string, error) {
	var raw [24]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", err
	}
	plain := "st_" + hex.EncodeToString(raw[:])
	rec := StreamTicket{
		Hash:      hashTicket(plain),
		UserID:    userID,
		Role:      role,
		ExpiresAt: now.Add(TicketTTL),
	}
	s.mu.Lock()
	s.tickets[rec.Hash] = rec
	s.mu.Unlock()
	return plain, nil
}

func (s *MemoryTicketStore) Consume(_ context.Context, plain string, now time.Time) (StreamTicket, error) {
	h := hashTicket(plain)
	s.mu.Lock()
	defer s.mu.Unlock()
	rec, ok := s.tickets[h]
	if !ok {
		return StreamTicket{}, ErrInvalidTicket
	}
	delete(s.tickets, h)
	if !rec.ExpiresAt.After(now) {
		return StreamTicket{}, ErrInvalidTicket
	}
	return rec, nil
}

func (s *MemoryTicketStore) PurgeExpired(_ context.Context, now time.Time) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	purged := 0
	for h, rec := range s.tickets {
		if !rec.ExpiresAt.After(now) {
			delete(s.tickets, h)
			purged++
		}
	}
	return purged
}

// Event is pushed to subscribed WebSocket clients on order status changes.
type Event struct {
	Type    string `json:"type"`
	OrderID string `json:"order_id"`
	Status  string `json:"status"`
}

type subscriber struct {
	userID string
	send   chan []byte
}

// Hub is a per-process WebSocket broadcast hub keyed by order ID.
type Hub struct {
	mu   sync.RWMutex
	subs map[string]map[*subscriber]struct{}
}

func NewHub() *Hub {
	return &Hub{subs: make(map[string]map[*subscriber]struct{})}
}

// ServeConn registers a WebSocket connection for orderID and pumps outbound events until closed.
func (h *Hub) ServeConn(ctx context.Context, orderID, userID string, conn *websocket.Conn) {
	sub := &subscriber{
		userID: userID,
		send:   make(chan []byte, 16),
	}
	h.add(orderID, sub)
	defer h.remove(orderID, sub)

	readCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	// Drain client frames to detect close.
	go func() {
		defer cancel()
		for {
			if _, _, err := conn.Read(readCtx); err != nil {
				return
			}
		}
	}()

	heartbeat := time.NewTicker(25 * time.Second)
	defer heartbeat.Stop()

	for {
		select {
		case <-readCtx.Done():
			_ = conn.Close(websocket.StatusNormalClosure, "closed")
			return
		case msg, ok := <-sub.send:
			if !ok {
				_ = conn.Close(websocket.StatusGoingAway, "slow client")
				return
			}
			wctx, wcancel := context.WithTimeout(readCtx, 5*time.Second)
			err := conn.Write(wctx, websocket.MessageText, msg)
			wcancel()
			if err != nil {
				return
			}
		case <-heartbeat.C:
			pctx, pcancel := context.WithTimeout(readCtx, 5*time.Second)
			err := conn.Ping(pctx)
			pcancel()
			if err != nil {
				return
			}
		}
	}
}

// BroadcastOrderStatus sends a non-blocking status event to subscribers of orderID.
func (h *Hub) BroadcastOrderStatus(orderID, status string) {
	payload, err := json.Marshal(Event{
		Type:    "order.status",
		OrderID: orderID,
		Status:  status,
	})
	if err != nil {
		return
	}

	h.mu.RLock()
	set := h.subs[orderID]
	targets := make([]*subscriber, 0, len(set))
	for s := range set {
		targets = append(targets, s)
	}
	h.mu.RUnlock()

	for _, s := range targets {
		select {
		case s.send <- payload:
		default:
			// Drop slow client rather than blocking the request path.
			h.remove(orderID, s)
		}
	}
}

func (h *Hub) add(orderID string, s *subscriber) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.subs[orderID] == nil {
		h.subs[orderID] = make(map[*subscriber]struct{})
	}
	h.subs[orderID][s] = struct{}{}
}

func (h *Hub) remove(orderID string, s *subscriber) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if set, ok := h.subs[orderID]; ok {
		if _, exists := set[s]; exists {
			delete(set, s)
			close(s.send)
		}
		if len(set) == 0 {
			delete(h.subs, orderID)
		}
	}
}
