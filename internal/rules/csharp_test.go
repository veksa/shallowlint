package rules_test

import (
	"testing"

	"github.com/veksa/shallowlint/internal/frontend"
	"github.com/veksa/shallowlint/internal/rules"
)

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
