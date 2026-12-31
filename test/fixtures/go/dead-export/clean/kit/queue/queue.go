// Package queue is for the modules that import this one: no command here uses it.
package queue

import "demo/kit/internal/ring"

type Queue struct{ items ring.Ring }

func New() *Queue { return &Queue{} }

func (q *Queue) Push(item int) { q.items.Add(item) }
