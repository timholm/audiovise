// Package auth handles API key authentication.
package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"sync"
	"time"
)

var (
	ErrKeyNotFound  = errors.New("API key not found")
	ErrKeyInactive  = errors.New("API key is inactive")
	ErrUnauthorized = errors.New("unauthorized")
)

// Key is an API key with its associated metadata.
type Key struct {
	Hash      string    // SHA-256 hash of the raw key
	ProjectID string
	Label     string
	CreatedAt time.Time
	Active    bool
}

// Store manages API keys in memory.
type Store struct {
	mu   sync.RWMutex
	keys map[string]*Key // hash -> Key
}

// NewStore creates a new in-memory key store.
func NewStore() *Store {
	return &Store{
		keys: make(map[string]*Key),
	}
}

// GenerateKey creates a new API key for a project and returns the raw key value.
// The raw key is only returned once; only its hash is stored.
func (s *Store) GenerateKey(projectID, label string) (string, error) {
	raw, err := generateRandom(32)
	if err != nil {
		return "", fmt.Errorf("generating key: %w", err)
	}

	key := fmt.Sprintf("av_%s", raw)
	hash := hashKey(key)

	s.mu.Lock()
	s.keys[hash] = &Key{
		Hash:      hash,
		ProjectID: projectID,
		Label:     label,
		CreatedAt: time.Now().UTC(),
		Active:    true,
	}
	s.mu.Unlock()

	return key, nil
}

// Validate checks whether a raw API key is valid and returns the associated project ID.
func (s *Store) Validate(rawKey string) (string, error) {
	if rawKey == "" {
		return "", ErrUnauthorized
	}

	hash := hashKey(rawKey)

	s.mu.RLock()
	k, ok := s.keys[hash]
	s.mu.RUnlock()

	if !ok {
		return "", ErrKeyNotFound
	}
	if !k.Active {
		return "", ErrKeyInactive
	}

	return k.ProjectID, nil
}

// Revoke deactivates a key identified by its raw value.
func (s *Store) Revoke(rawKey string) error {
	hash := hashKey(rawKey)

	s.mu.Lock()
	defer s.mu.Unlock()

	k, ok := s.keys[hash]
	if !ok {
		return ErrKeyNotFound
	}
	k.Active = false
	return nil
}

// Add inserts an existing key directly (used for bootstrapping/seeding).
func (s *Store) Add(rawKey, projectID, label string) {
	hash := hashKey(rawKey)
	s.mu.Lock()
	s.keys[hash] = &Key{
		Hash:      hash,
		ProjectID: projectID,
		Label:     label,
		CreatedAt: time.Now().UTC(),
		Active:    true,
	}
	s.mu.Unlock()
}

func hashKey(raw string) string {
	h := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(h[:])
}

func generateRandom(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}
