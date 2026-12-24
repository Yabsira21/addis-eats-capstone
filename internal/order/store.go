package order

import (
	"context"
	"errors"
	"sort"
	"sync"
)

// ErrNotFound is returned when an order does not exist.
var ErrNotFound = errors.New("order: not found")

// Filter scopes order listings strictly by auth-derived IDs and optional status.
type Filter struct {
	UserID       string
	CourierID    string
	RestaurantID string
	Status       *Status
}

// Store abstracts order persistence (Module 5 PostgreSQL swap point).
type Store interface {
	ByID(ctx context.Context, id string) (Order, error)
	Page(ctx context.Context, f Filter, page, limit int) ([]Order, int, error)
	Create(ctx context.Context, o Order) error
	SetStatus(ctx context.Context, id string, s Status) (Order, error)
}

// MemoryStore is a concurrency-safe in-memory Order store returning deep copies.
type MemoryStore struct {
	mu     sync.RWMutex
	orders map[string]Order
}

// NewMemoryStore returns an initialized MemoryStore.
func NewMemoryStore() *MemoryStore {
	return &MemoryStore{orders: make(map[string]Order)}
}

func cloneOrder(o Order) Order {
	if o.CourierID != nil {
		cid := *o.CourierID
		o.CourierID = &cid
	}
	if o.Items != nil {
		items := make([]OrderItem, len(o.Items))
		copy(items, o.Items)
		o.Items = items
	}
	return o
}

func (s *MemoryStore) ByID(_ context.Context, id string) (Order, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	o, ok := s.orders[id]
	if !ok {
		return Order{}, ErrNotFound
	}
	return cloneOrder(o), nil
}

func (s *MemoryStore) Page(_ context.Context, f Filter, page, limit int) ([]Order, int, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	matches := make([]Order, 0, len(s.orders))
	for _, o := range s.orders {
		if f.UserID != "" && o.UserID != f.UserID {
			continue
		}
		if f.CourierID != "" && (o.CourierID == nil || *o.CourierID != f.CourierID) {
			continue
		}
		if f.RestaurantID != "" && o.RestaurantID != f.RestaurantID {
			continue
		}
		if f.Status != nil && o.Status != *f.Status {
			continue
		}
		matches = append(matches, cloneOrder(o))
	}

	sort.Slice(matches, func(i, j int) bool {
		if matches[i].CreatedAt.Equal(matches[j].CreatedAt) {
			return matches[i].ID < matches[j].ID
		}
		return matches[i].CreatedAt.After(matches[j].CreatedAt)
	})

	total := len(matches)
	if page < 1 {
		page = 1
	}
	if limit < 1 {
		limit = 20
	}
	start := (page - 1) * limit
	if start >= total {
		return []Order{}, total, nil
	}
	end := start + limit
	if end > total {
		end = total
	}
	out := make([]Order, end-start)
	copy(out, matches[start:end])
	return out, total, nil
}

func (s *MemoryStore) Create(_ context.Context, o Order) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.orders[o.ID] = cloneOrder(o)
	return nil
}

func (s *MemoryStore) SetStatus(_ context.Context, id string, next Status) (Order, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	o, ok := s.orders[id]
	if !ok {
		return Order{}, ErrNotFound
	}
	o.Status = next
	s.orders[id] = o
	return cloneOrder(o), nil
}
