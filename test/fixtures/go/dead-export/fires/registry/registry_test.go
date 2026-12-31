package registry

import (
	"testing"

	"demo/greet/mock"
)

func TestRun(t *testing.T) {
	Register("greet", func() error { return nil })
	if Run("greet") != nil || (mock.Greeter{}).Greet("") == "" {
		t.Fatal("not run")
	}
}
