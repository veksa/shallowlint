package rules

import "testing"

// A known decorator written with its path is matched by the whole path, arguments or not.
func TestAPathDecoratorWithArgumentsStartsWhatItMarks(t *testing.T) {
	for _, decorator := range []string{"tokio::main", "tokio::main(flavor = \"current_thread\")", " @tokio::main ", "androidx.compose.ui.tooling.preview.Preview"} {
		if !startsIt(decorator, nil) {
			t.Errorf("%q starts what it marks", decorator)
		}
	}
	for _, decorator := range []string{"tokio", "other::thing(x)"} {
		if startsIt(decorator, nil) {
			t.Errorf("%q is no known decorator", decorator)
		}
	}
	if !startsIt("crate::Launch(x)", map[string]bool{"Launch": true}) {
		t.Error("a configured name matches by its last segment")
	}
}
