// Package storage provides job and asset persistence.
package storage

import (
	"errors"
	"sync"
	"time"

	"github.com/factory/audiovise/pkg/sdk"
)

var (
	ErrJobNotFound = errors.New("job not found")
	ErrJobExists   = errors.New("job already exists")
)

// Store is an in-memory job store.
type Store struct {
	mu   sync.RWMutex
	jobs map[string]*sdk.Job
}

// New creates an empty in-memory store.
func New() *Store {
	return &Store{jobs: make(map[string]*sdk.Job)}
}

// Save persists a job (insert or update).
func (s *Store) Save(job *sdk.Job) error {
	job.UpdatedAt = time.Now().UTC()
	s.mu.Lock()
	s.jobs[job.ID] = job
	s.mu.Unlock()
	return nil
}

// Get retrieves a job by ID.
func (s *Store) Get(id string) (*sdk.Job, error) {
	s.mu.RLock()
	job, ok := s.jobs[id]
	s.mu.RUnlock()
	if !ok {
		return nil, ErrJobNotFound
	}
	// Return a copy so callers can't mutate internal state.
	cp := *job
	return &cp, nil
}

// ListByProject returns all jobs for a project, newest first, with pagination.
func (s *Store) ListByProject(projectID string, offset, limit int) ([]*sdk.Job, int, error) {
	s.mu.RLock()
	var all []*sdk.Job
	for _, j := range s.jobs {
		if j.ProjectID == projectID {
			cp := *j
			all = append(all, &cp)
		}
	}
	s.mu.RUnlock()

	// Sort: newest first.
	sortJobsByCreated(all)

	total := len(all)
	if offset >= total {
		return nil, total, nil
	}
	end := offset + limit
	if end > total {
		end = total
	}
	return all[offset:end], total, nil
}

// Delete removes a job.
func (s *Store) Delete(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.jobs[id]; !ok {
		return ErrJobNotFound
	}
	delete(s.jobs, id)
	return nil
}

// Count returns total number of stored jobs.
func (s *Store) Count() int {
	s.mu.RLock()
	n := len(s.jobs)
	s.mu.RUnlock()
	return n
}

// PruneOlderThan removes jobs older than the given age that are in a terminal state.
func (s *Store) PruneOlderThan(maxAge time.Duration) int {
	cutoff := time.Now().UTC().Add(-maxAge)
	s.mu.Lock()
	defer s.mu.Unlock()

	removed := 0
	for id, j := range s.jobs {
		if j.CreatedAt.Before(cutoff) &&
			(j.Status == sdk.StatusCompleted || j.Status == sdk.StatusFailed) {
			delete(s.jobs, id)
			removed++
		}
	}
	return removed
}

func sortJobsByCreated(jobs []*sdk.Job) {
	n := len(jobs)
	for i := 1; i < n; i++ {
		for j := i; j > 0 && jobs[j].CreatedAt.After(jobs[j-1].CreatedAt); j-- {
			jobs[j], jobs[j-1] = jobs[j-1], jobs[j]
		}
	}
}
