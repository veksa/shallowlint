// Package queue has a generic heap: container/heap calls its methods through an interface with no type parameter.
package queue

import "container/heap"

type Queue[T any] struct {
	items  []T
	before func(a, b T) bool
}

func New[T any](before func(a, b T) bool, items ...T) *Queue[T] {
	q := &Queue[T]{items: items, before: before}
	heap.Init(q)
	return q
}

func (q *Queue[T]) Len() int { return len(q.items) }

func (q *Queue[T]) Less(i, j int) bool { return q.before(q.items[i], q.items[j]) }

func (q *Queue[T]) Swap(i, j int) { q.items[i], q.items[j] = q.items[j], q.items[i] }

func (q *Queue[T]) Push(item any) { q.items = append(q.items, item.(T)) }

func (q *Queue[T]) Pop() any {
	last := q.items[len(q.items)-1]
	q.items = q.items[:len(q.items)-1]
	return last
}

// Peek is no method of an interface.
func (q *Queue[T]) Peek() T { return q.items[0] }

// Close has the name of one, and gives back nothing where it gives an error.
func (q *Queue[T]) Close() { q.items = nil }
