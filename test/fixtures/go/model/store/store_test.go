package store

import "testing"

func TestPut(t *testing.T) { New().Put("a", 1) }
