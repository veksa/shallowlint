// Package sink is called through interfaces that no package declares.
package sink

import "net/http"

// Sink is drained through an interface a function declares for itself.
type Sink struct{ items []string }

func (s *Sink) Drain() int {
	n := len(s.items)
	s.items = nil
	return n
}

func Empty(from any) int {
	type drainer interface{ Drain() int }
	if d, ok := from.(drainer); ok {
		return d.Drain()
	}
	return 0
}

// Writer is flushed by net/http, through an interface written inside one of its functions.
type Writer struct{ http.ResponseWriter }

func (w Writer) FlushError() error { return nil }

func Flush(w http.ResponseWriter) error { return http.NewResponseController(Writer{w}).Flush() }
