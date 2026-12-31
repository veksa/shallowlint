package rules_test

import (
	"slices"
	"testing"

	"github.com/veksa/shallowlint/internal/frontend"
	"github.com/veksa/shallowlint/internal/rules"
)

// TestCSharpMethodsUnityCallsByNameAreAlive: a config, a comment and a shell variable name the methods a build starts,
// and the editor asks an importer for its dependencies; the one method beside them that nothing calls is reported.
func TestCSharpMethodsUnityCallsByNameAreAlive(t *testing.T) {
	var got []string
	for _, finding := range caseFindings(t, frontend.CSharp, "dead-export", "fires", rules.DeadMember) {
		got = append(got, finding.Message)
	}
	if want := []string{"DemoImporter.GatherNames is never called", "Shipping.Nobody is never called"}; !slices.Equal(got, want) {
		t.Errorf("findings %q, want %q", got, want)
	}
}

// TestCSharpDeadMember: a package calls the members that implement its interface explicitly, though nothing in the
// repository tells what the interface has; the private members of the same class are of no interface.
func TestCSharpDeadMember(t *testing.T) {
	findings := caseFindings(t, frontend.CSharp, "dead-member", "fires", rules.DeadMember)
	if len(findings) == 0 {
		t.Fatal("no findings")
	}
	matches(t, snapshots(t), "csharp dead-member > fires where it should, with a stable message", formatted(findings))
	if clean := caseFindings(t, frontend.CSharp, "dead-member", "clean", rules.DeadMember); len(clean) != 0 {
		t.Errorf("clean fixture has findings: %+v", clean)
	}
}
