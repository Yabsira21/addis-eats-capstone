// Package menu defines the Dish entity, catalogue filtering/sorting, and menu Store.
package menu

import (
	"context"
	"errors"
	"sort"
	"strings"
	"sync"
	"time"
)

// ErrNotFound is returned when a dish does not exist.
var ErrNotFound = errors.New("menu: dish not found")

// Dish represents a menu item owned by a restaurant.
type Dish struct {
	ID           string    `json:"id"`
	RestaurantID string    `json:"restaurant_id"`
	Name         string    `json:"name"`
	PriceSantim  int       `json:"price_santim"`
	IsFasting    bool      `json:"is_fasting"`
	IsAvailable  bool      `json:"is_available"`
	ImageKey     string    `json:"-"`
	ImageType    string    `json:"-"`
	ImageURL     string    `json:"image_url,omitempty"`
	CreatedAt    time.Time `json:"created_at"`
}

// Filter scopes and sorts dish catalogue queries.
type Filter struct {
	Query        string
	RestaurantID string
	Fasting      *bool
	IncludeAll   bool
	Sort         string
}

// Store abstracts dish persistence.
type Store interface {
	ByID(ctx context.Context, id string) (Dish, error)
	Page(ctx context.Context, f Filter, page, limit int) ([]Dish, int, error)
	Create(ctx context.Context, d Dish) error
	Update(ctx context.Context, d Dish) error
}

// MemoryStore is a concurrency-safe in-memory Dish store.
type MemoryStore struct {
	mu     sync.RWMutex
	dishes map[string]Dish
}

// NewMemoryStore returns an initialized MemoryStore.
func NewMemoryStore() *MemoryStore {
	return &MemoryStore{dishes: make(map[string]Dish)}
}

func (s *MemoryStore) ByID(_ context.Context, id string) (Dish, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	d, ok := s.dishes[id]
	if !ok {
		return Dish{}, ErrNotFound
	}
	return d, nil
}

func (s *MemoryStore) Page(_ context.Context, f Filter, page, limit int) ([]Dish, int, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	q := strings.ToLower(strings.TrimSpace(f.Query))
	matches := make([]Dish, 0, len(s.dishes))
	for _, d := range s.dishes {
		if !f.IncludeAll && !d.IsAvailable {
			continue
		}
		if f.RestaurantID != "" && d.RestaurantID != f.RestaurantID {
			continue
		}
		if f.Fasting != nil && d.IsFasting != *f.Fasting {
			continue
		}
		if q != "" && !strings.Contains(strings.ToLower(d.Name), q) {
			continue
		}
		matches = append(matches, d)
	}

	sort.Slice(matches, func(i, j int) bool {
		switch f.Sort {
		case "price_asc":
			if matches[i].PriceSantim != matches[j].PriceSantim {
				return matches[i].PriceSantim < matches[j].PriceSantim
			}
		case "price_desc":
			if matches[i].PriceSantim != matches[j].PriceSantim {
				return matches[i].PriceSantim > matches[j].PriceSantim
			}
		case "name":
			if matches[i].Name != matches[j].Name {
				return matches[i].Name < matches[j].Name
			}
		}
		return matches[i].ID < matches[j].ID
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
		return []Dish{}, total, nil
	}
	end := start + limit
	if end > total {
		end = total
	}
	out := make([]Dish, end-start)
	copy(out, matches[start:end])
	return out, total, nil
}

func (s *MemoryStore) Create(_ context.Context, d Dish) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.dishes[d.ID] = d
	return nil
}

func (s *MemoryStore) Update(_ context.Context, d Dish) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.dishes[d.ID]; !ok {
		return ErrNotFound
	}
	s.dishes[d.ID] = d
	return nil
}

// Seed populates 12 initial Ethiopian dishes for Kategna and Yod Abyssinia.
func Seed(ctx context.Context, s Store) error {
	now := time.Now().UTC()
	items := []Dish{
		{ID: "d-kategna-1", RestaurantID: "u-kategna", Name: "Doro Wat", PriceSantim: 32000, IsFasting: false, IsAvailable: true, CreatedAt: now},
		{ID: "d-kategna-2", RestaurantID: "u-kategna", Name: "Beyaynetu", PriceSantim: 22000, IsFasting: true, IsAvailable: true, CreatedAt: now},
		{ID: "d-kategna-3", RestaurantID: "u-kategna", Name: "Shiro Tegamino", PriceSantim: 18500, IsFasting: true, IsAvailable: true, CreatedAt: now},
		{ID: "d-kategna-4", RestaurantID: "u-kategna", Name: "Special Tibs", PriceSantim: 35000, IsFasting: false, IsAvailable: true, CreatedAt: now},
		{ID: "d-kategna-5", RestaurantID: "u-kategna", Name: "Kik Alicha", PriceSantim: 16500, IsFasting: true, IsAvailable: true, CreatedAt: now},
		{ID: "d-kategna-6", RestaurantID: "u-kategna", Name: "Firfir", PriceSantim: 19000, IsFasting: false, IsAvailable: true, CreatedAt: now},
		{ID: "d-yod-1", RestaurantID: "u-yod", Name: "Kitfo Special", PriceSantim: 38000, IsFasting: false, IsAvailable: true, CreatedAt: now},
		{ID: "d-yod-2", RestaurantID: "u-yod", Name: "Misir Wat", PriceSantim: 17500, IsFasting: true, IsAvailable: true, CreatedAt: now},
		{ID: "d-yod-3", RestaurantID: "u-yod", Name: "Gored Gored", PriceSantim: 41000, IsFasting: false, IsAvailable: true, CreatedAt: now},
		{ID: "d-yod-4", RestaurantID: "u-yod", Name: "Azifa Salad", PriceSantim: 15000, IsFasting: true, IsAvailable: true, CreatedAt: now},
		{ID: "d-yod-5", RestaurantID: "u-yod", Name: "Bozena Shiro", PriceSantim: 24500, IsFasting: false, IsAvailable: true, CreatedAt: now},
		{ID: "d-yod-6", RestaurantID: "u-yod", Name: "Gomen Besiga", PriceSantim: 29000, IsFasting: false, IsAvailable: true, CreatedAt: now},
	}
	for _, d := range items {
		if err := s.Create(ctx, d); err != nil {
			return err
		}
	}
	return nil
}
