package state

import "testing"

// A test may reset what it likes.
func TestBump(t *testing.T) {
	Names = nil
	counter = 0
	Bump()
}
