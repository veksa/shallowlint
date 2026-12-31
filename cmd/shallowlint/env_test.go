package main

import (
	"os"
	"testing"

	"github.com/veksa/shallowlint/internal/ratchet"
)

// The tests may be part of what a hook runs before a push, with the pushed revision in the variable: it is not about the
// repositories they make.
func TestMain(m *testing.M) {
	os.Unsetenv(ratchet.AtVariable)
	os.Exit(m.Run())
}
