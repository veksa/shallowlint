package rules_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/veksa/shallowlint/internal/config"
	"github.com/veksa/shallowlint/internal/frontend"
	"github.com/veksa/shallowlint/internal/report"
	"github.com/veksa/shallowlint/internal/rules"
)

// The Kotlin cases are the golden models of test/fixtures/kotlin/<rule>/{fires,clean}, which the Kotlin frontend's
// own tests keep in step with its output (kotlin/src/test).
func kotlinFindings(t *testing.T, rule rules.RuleID, side string) []rules.Finding {
	t.Helper()
	file := filepath.Join("..", "..", "test", "fixtures", "kotlin", string(rule), side+".golden.json")
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	m, err := frontend.ModelOf(frontend.Kotlin, "/demo", data)
	if err != nil {
		t.Fatal(err)
	}
	var findings []rules.Finding
	for _, finding := range rules.Run(m, config.Default()) {
		if finding.Rule == rule {
			findings = append(findings, finding)
		}
	}
	return findings
}

func TestKotlinRulesFireAndStayQuiet(t *testing.T) {
	expected := snapshots(t)
	for _, rule := range []rules.RuleID{rules.FieldLeak, rules.ShallowModule, rules.ModuleCycle} {
		t.Run(string(rule), func(t *testing.T) {
			findings := kotlinFindings(t, rule, "fires")
			if len(findings) == 0 {
				t.Fatal("no findings")
			}
			got := report.FormatFindings(findings)
			want, ok := expected["kotlin "+string(rule)+" > fires where it should, with a stable message"]
			if !ok && os.Getenv("SHALLOWLINT_UPDATE") != "" {
				record(t, "kotlin "+string(rule)+" > fires where it should, with a stable message", got)
				want, ok = got, true
			}
			if !ok {
				t.Fatalf("no snapshot (record it with SHALLOWLINT_UPDATE=1); the text is:\n%s", got)
			}
			if got != want {
				t.Errorf("text differs from the snapshot:\n%s\nwant:\n%s", got, want)
			}
			if clean := kotlinFindings(t, rule, "clean"); len(clean) != 0 {
				t.Errorf("clean fixture has findings: %+v", clean)
			}
		})
	}
}

// record appends a missing entry to testdata/rules.snap.
func record(t *testing.T, name, text string) {
	t.Helper()
	file := filepath.Join("testdata", "rules.snap")
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	escaped := strings.NewReplacer("\\", "\\\\", "`", "\\`").Replace(text)
	entry := "\nexports[`" + name + " 1`] = `\n\"" + escaped + "\"\n`;\n"
	if err := os.WriteFile(file, append(data, entry...), 0o666); err != nil {
		t.Fatal(err)
	}
}
