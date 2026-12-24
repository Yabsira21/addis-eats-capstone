package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"sync"
	"time"
)

const RefreshTokenTTL = 7 * 24 * time.Hour

// ErrInvalidRefresh is returned when a refresh token is unknown, reused, or expired.
var ErrInvalidRefresh = errors.New("auth: invalid or expired refresh token")

// RefreshToken stores the SHA-256 hash of an opaque refresh token.
type RefreshToken struct {
	Hash      string
	UserID    string
	ExpiresAt time.Time
}

// RefreshStore abstracts single-use refresh token persistence.
type RefreshStore interface {
	Save(ctx context.Context, rt RefreshToken) error
	Consume(ctx context.Context, hash string, now time.Time) (RefreshToken, error)
	PurgeExpired(ctx context.Context, now time.Time) int
}

// MemoryRefreshStore is a concurrency-safe in-memory RefreshStore.
type MemoryRefreshStore struct {
	mu     sync.Mutex
	tokens map[string]RefreshToken
}

// NewMemoryRefreshStore returns an initialized MemoryRefreshStore.
func NewMemoryRefreshStore() *MemoryRefreshStore {
	return &MemoryRefreshStore{tokens: make(map[string]RefreshToken)}
}

func (s *MemoryRefreshStore) Save(_ context.Context, rt RefreshToken) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.tokens[rt.Hash] = rt
	return nil
}

// Consume atomically deletes and returns the token if present and unexpired.
func (s *MemoryRefreshStore) Consume(_ context.Context, hash string, now time.Time) (RefreshToken, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rt, ok := s.tokens[hash]
	if !ok {
		return RefreshToken{}, ErrInvalidRefresh
	}
	delete(s.tokens, hash)
	if !rt.ExpiresAt.After(now) {
		return RefreshToken{}, ErrInvalidRefresh
	}
	return rt, nil
}

func (s *MemoryRefreshStore) PurgeExpired(_ context.Context, now time.Time) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	purged := 0
	for h, rt := range s.tokens {
		if !rt.ExpiresAt.After(now) {
			delete(s.tokens, h)
			purged++
		}
	}
	return purged
}

// NewRefreshToken generates an opaque token and its SHA-256 RefreshToken record.
func NewRefreshToken(userID string, now time.Time) (plain string, record RefreshToken, err error) {
	var raw [32]byte
	if _, err = rand.Read(raw[:]); err != nil {
		return "", RefreshToken{}, err
	}
	plain = "rt_" + hex.EncodeToString(raw[:])
	return plain, RefreshToken{
		Hash:      HashToken(plain),
		UserID:    userID,
		ExpiresAt: now.Add(RefreshTokenTTL),
	}, nil
}

// HashToken returns the hex-encoded SHA-256 digest of an opaque token.
func HashToken(plain string) string {
	sum := sha256.Sum256([]byte(plain))
	return hex.EncodeToString(sum[:])
}
