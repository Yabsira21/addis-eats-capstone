// Package user defines User accounts, roles, password hashing, and the user Store.
package user

import (
	"context"
	"errors"
	"sync"

	"golang.org/x/crypto/bcrypt"
)

// Role identifies an authorization role.
type Role string

const (
	RoleCustomer   Role = "customer"
	RoleCourier    Role = "courier"
	RoleRestaurant Role = "restaurant"
	RoleOperator   Role = "operator"
)

// ErrNotFound is returned when a user cannot be found.
var ErrNotFound = errors.New("user: not found")

// User represents an authenticated account. PasswordHash is never serialized.
type User struct {
	ID           string `json:"id"`
	Phone        string `json:"phone,omitempty"`
	Role         Role   `json:"role"`
	PasswordHash string `json:"-"`
}

// Store abstracts user persistence.
type Store interface {
	ByID(ctx context.Context, id string) (User, error)
	ByPhone(ctx context.Context, phone string) (User, error)
	Create(ctx context.Context, u User) error
}

// MemoryStore is a concurrency-safe in-memory User store.
type MemoryStore struct {
	mu      sync.RWMutex
	byID    map[string]User
	byPhone map[string]string
}

// NewMemoryStore returns an initialized MemoryStore.
func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		byID:    make(map[string]User),
		byPhone: make(map[string]string),
	}
}

func (s *MemoryStore) ByID(_ context.Context, id string) (User, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	u, ok := s.byID[id]
	if !ok {
		return User{}, ErrNotFound
	}
	return u, nil
}

func (s *MemoryStore) ByPhone(_ context.Context, phone string) (User, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	id, ok := s.byPhone[phone]
	if !ok {
		return User{}, ErrNotFound
	}
	u, ok := s.byID[id]
	if !ok {
		return User{}, ErrNotFound
	}
	return u, nil
}

func (s *MemoryStore) Create(_ context.Context, u User) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.byID[u.ID] = u
	s.byPhone[u.Phone] = u.ID
	return nil
}

// HashPassword hashes a plaintext password with bcrypt cost 10.
func HashPassword(plain string) (string, error) {
	b, err := bcrypt.GenerateFromPassword([]byte(plain), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

// dummyHash is compared on unknown phones to equalize login response timing.
var dummyHash, _ = bcrypt.GenerateFromPassword([]byte("dummy-timing-equalizer-pass"), bcrypt.DefaultCost)

// CheckPassword verifies plain against hash, running a dummy comparison if hash is empty.
func CheckPassword(hash, plain string) bool {
	if hash == "" {
		_ = bcrypt.CompareHashAndPassword(dummyHash, []byte(plain))
		return false
	}
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(plain)) == nil
}

// Seed populates development demo accounts when password is non-empty.
func Seed(ctx context.Context, s Store, password string) error {
	if password == "" {
		return nil
	}
	hash, err := HashPassword(password)
	if err != nil {
		return err
	}
	demos := []User{
		{ID: "u-almaz", Phone: "0911223344", Role: RoleCustomer, PasswordHash: hash},
		{ID: "u-abebe", Phone: "0922334455", Role: RoleCustomer, PasswordHash: hash},
		{ID: "u-dawit", Phone: "0933445566", Role: RoleCourier, PasswordHash: hash},
		{ID: "u-kategna", Phone: "0944556677", Role: RoleRestaurant, PasswordHash: hash},
		{ID: "u-yod", Phone: "0955667788", Role: RoleRestaurant, PasswordHash: hash},
		{ID: "u-operator", Phone: "0966778899", Role: RoleOperator, PasswordHash: hash},
	}
	for _, u := range demos {
		if err := s.Create(ctx, u); err != nil {
			return err
		}
	}
	return nil
}
