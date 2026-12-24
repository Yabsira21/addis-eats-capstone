// Package complaint defines the Complaint entity, whitelisted categories, and Store.
package complaint

import (
	"context"
	"errors"
	"sync"
	"time"
)

// ErrNotFound is returned when a complaint is not found.
var ErrNotFound = errors.New("complaint: not found")

// Category is a bounded, whitelisted complaint classification.
type Category string

const (
	CategoryLateDelivery    Category = "late_delivery"
	CategoryWrongItem       Category = "wrong_item"
	CategoryMissingItem     Category = "missing_item"
	CategoryFoodQuality     Category = "food_quality"
	CategoryPaymentIssue    Category = "payment_issue"
	CategoryCourierBehavior Category = "courier_behavior"
	CategoryOther           Category = "other"
	CategoryUncategorised   Category = "uncategorised"
)

// ValidCategory reports whether c is in the allowed whitelist.
func ValidCategory(c Category) bool {
	switch c {
	case CategoryLateDelivery, CategoryWrongItem, CategoryMissingItem,
		CategoryFoodQuality, CategoryPaymentIssue, CategoryCourierBehavior,
		CategoryOther, CategoryUncategorised:
		return true
	}
	return false
}

// Complaint represents customer feedback tied to a specific order.
type Complaint struct {
	ID        string    `json:"id"`
	OrderID   string    `json:"order_id"`
	UserID    string    `json:"user_id"`
	Text      string    `json:"text"`
	Category  Category  `json:"category"`
	CreatedAt time.Time `json:"created_at"`
}

// Store abstracts complaint persistence.
type Store interface {
	Create(ctx context.Context, c Complaint) error
	ByID(ctx context.Context, id string) (Complaint, error)
}

// MemoryStore is a concurrency-safe in-memory Complaint store.
type MemoryStore struct {
	mu         sync.RWMutex
	complaints map[string]Complaint
}

// NewMemoryStore returns an initialized MemoryStore.
func NewMemoryStore() *MemoryStore {
	return &MemoryStore{complaints: make(map[string]Complaint)}
}

func (s *MemoryStore) Create(_ context.Context, c Complaint) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.complaints[c.ID] = c
	return nil
}

func (s *MemoryStore) ByID(_ context.Context, id string) (Complaint, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	c, ok := s.complaints[id]
	if !ok {
		return Complaint{}, ErrNotFound
	}
	return c, nil
}
