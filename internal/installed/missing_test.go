package installed

import "testing"

func TestWhatIsMissingIsToldInAFewWords(t *testing.T) {
	missing := map[string][]string{"": {"kit", "ink", "kit"}, "site": {"one", "two", "three", "four"}}
	if got, want := List(missing), "ink, kit in the root; 4 in site"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	for _, in := range []string{"a", "b", "c", "d", "e", "f", "g", "h"} {
		missing[in] = []string{"kit"}
	}
	want := "ink, kit in the root; kit in a; kit in b; kit in c; kit in d; kit in e; kit in f; kit in g; … 2 more folders"
	if got := List(missing); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
