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

// The cases of the frontends are the golden models of test/fixtures/<language>/<rule>/{fires,clean}, which
// each frontend's own tests keep in step with its output (kotlin/src/test, swift/Tests, internal/frontend for Go and Python).
func frontendFindings(t *testing.T, d frontend.Descriptor, rule rules.RuleID, side string) []rules.Finding {
	t.Helper()
	file := filepath.Join("..", "..", "test", "fixtures", d.Language, string(rule), side+".golden.json")
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	m, err := frontend.ModelOf(d, "/demo", data)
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

func TestFrontendRulesFireAndStayQuiet(t *testing.T) {
	expected := snapshots(t)
	for _, d := range frontend.All {
		for _, rule := range []rules.RuleID{rules.FieldLeak, rules.ShallowModule, rules.ModuleCycle} {
			t.Run(d.Language+" "+string(rule), func(t *testing.T) {
				findings := frontendFindings(t, d, rule, "fires")
				if len(findings) == 0 {
					t.Fatal("no findings")
				}
				got := report.FormatFindings(findings)
				name := d.Language + " " + string(rule) + " > fires where it should, with a stable message"
				want, ok := expected[name]
				if !ok && os.Getenv("SHALLOWLINT_UPDATE") != "" {
					record(t, name, got)
					want, ok = got, true
				}
				if !ok {
					t.Fatalf("no snapshot (record it with SHALLOWLINT_UPDATE=1); the text is:\n%s", got)
				}
				if got != want {
					t.Errorf("text differs from the snapshot:\n%s\nwant:\n%s", got, want)
				}
				if clean := frontendFindings(t, d, rule, "clean"); len(clean) != 0 {
					t.Errorf("clean fixture has findings: %+v", clean)
				}
			})
		}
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
