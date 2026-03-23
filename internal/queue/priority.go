// Package queue provides a priority-based job queue.
package queue

import "container/heap"

// item wraps a job entry with its position in the heap.
type item struct {
	entry *Entry
	index int
}

// priorityHeap is a min-heap ordered by (priority desc, created asc).
type priorityHeap []*item

func (h priorityHeap) Len() int { return len(h) }

func (h priorityHeap) Less(i, j int) bool {
	a, b := h[i].entry, h[j].entry
	// Higher priority value → processed first.
	if a.Priority != b.Priority {
		return a.Priority > b.Priority
	}
	// Among equal priorities, earlier creation time wins (FIFO).
	return a.EnqueuedAt.Before(b.EnqueuedAt)
}

func (h priorityHeap) Swap(i, j int) {
	h[i], h[j] = h[j], h[i]
	h[i].index = i
	h[j].index = j
}

func (h *priorityHeap) Push(x any) {
	n := len(*h)
	it := x.(*item)
	it.index = n
	*h = append(*h, it)
}

func (h *priorityHeap) Pop() any {
	old := *h
	n := len(old)
	it := old[n-1]
	old[n-1] = nil
	it.index = -1
	*h = old[:n-1]
	return it
}

// PriorityQueue provides heap-based priority ordering for queue entries.
type PriorityQueue struct {
	h *priorityHeap
}

// NewPriorityQueue creates a ready-to-use priority queue.
func NewPriorityQueue() *PriorityQueue {
	h := &priorityHeap{}
	heap.Init(h)
	return &PriorityQueue{h: h}
}

// Push adds an entry to the priority queue.
func (pq *PriorityQueue) Push(e *Entry) {
	heap.Push(pq.h, &item{entry: e})
}

// Pop removes and returns the highest-priority entry.
func (pq *PriorityQueue) Pop() *Entry {
	if pq.h.Len() == 0 {
		return nil
	}
	it := heap.Pop(pq.h).(*item)
	return it.entry
}

// Len returns the number of entries.
func (pq *PriorityQueue) Len() int {
	return pq.h.Len()
}
