package queue

import (
	"context"
	"sync"
	"time"
)

// Entry represents a queued job.
type Entry struct {
	JobID      string
	ProjectID  string
	VideoURL   string
	Priority   int
	EnqueuedAt time.Time
}

// JobQueue is a thread-safe, priority-ordered job queue.
type JobQueue struct {
	mu      sync.Mutex
	pq      *PriorityQueue
	notify  chan struct{}
	closed  bool
}

// New creates a new job queue.
func New() *JobQueue {
	return &JobQueue{
		pq:     NewPriorityQueue(),
		notify: make(chan struct{}, 1),
	}
}

// Enqueue adds a job to the queue.
func (q *JobQueue) Enqueue(e *Entry) {
	if e.EnqueuedAt.IsZero() {
		e.EnqueuedAt = time.Now().UTC()
	}

	q.mu.Lock()
	q.pq.Push(e)
	q.mu.Unlock()

	select {
	case q.notify <- struct{}{}:
	default:
	}
}

// Dequeue blocks until a job is available or the context is cancelled.
func (q *JobQueue) Dequeue(ctx context.Context) (*Entry, error) {
	for {
		q.mu.Lock()
		if e := q.pq.Pop(); e != nil {
			q.mu.Unlock()
			return e, nil
		}
		q.mu.Unlock()

		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-q.notify:
		}
	}
}

// TryDequeue returns a job immediately or nil if the queue is empty.
func (q *JobQueue) TryDequeue() *Entry {
	q.mu.Lock()
	defer q.mu.Unlock()
	return q.pq.Pop()
}

// Len returns the current queue depth.
func (q *JobQueue) Len() int {
	q.mu.Lock()
	defer q.mu.Unlock()
	return q.pq.Len()
}

// Close signals that no more items will be enqueued.
func (q *JobQueue) Close() {
	q.mu.Lock()
	q.closed = true
	q.mu.Unlock()
	close(q.notify)
}
