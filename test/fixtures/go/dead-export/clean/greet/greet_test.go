package greet

import "testing"

func TestPolite(t *testing.T) {
	if Polite().Greet("Ann") != "Good day, Ann" {
		t.Fatal("not polite")
	}
}
