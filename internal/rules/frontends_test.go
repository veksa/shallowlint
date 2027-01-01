package rules_test

import (
	"bytes"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/veksa/shallowlint/internal/clones"
	"github.com/veksa/shallowlint/internal/entries"
	"github.com/veksa/shallowlint/internal/frontend"
	"github.com/veksa/shallowlint/internal/model"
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
	// As shallowlint reads a repository with no TypeScript: the empty model, and the frontend's output merged into it.
	output, err := frontend.Decode(d, bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	m := model.Empty("0.0.0", "/demo", nil)
	frontend.Merge(d, m, output)
	var findings []rules.Finding
	for _, finding := range rules.Run(m, fixtureConfig(t, filepath.Join("..", "..", "test", "fixtures", d.Language, string(rule), side))) {
		if finding.Rule == rule {
			findings = append(findings, finding)
		}
	}
	return findings
}

func TestFrontendRulesFireAndStayQuiet(t *testing.T) {
	expected := snapshots(t)
	for _, d := range frontend.All {
		cases := []rules.RuleID{rules.FieldLeak, rules.ShallowModule, rules.ModuleCycle, rules.SharedMutableState, rules.Layers}
		if d.Language == "go" {
			cases = append(cases, rules.DeadMember)
		}
		for _, rule := range cases {
			t.Run(d.Language+" "+string(rule), func(t *testing.T) {
				findings := frontendFindings(t, d, rule, "fires")
				if len(findings) == 0 {
					t.Fatal("no findings")
				}
				matches(t, expected, d.Language+" "+string(rule)+" > fires where it should, with a stable message", formatted(findings))
				if clean := frontendFindings(t, d, rule, "clean"); len(clean) != 0 {
					t.Errorf("clean fixture has findings: %+v", clean)
				}
			})
		}
	}
}

// TestFrontendDeadExport checks dead-export on each language's golden model, with the entries shallowlint finds in
// the case's files: the entry, an implementation alive through its live interface, a test-only item and a dead file.
func TestFrontendDeadExport(t *testing.T) {
	expected := snapshots(t)
	for _, d := range frontend.All {
		t.Run(d.Language, func(t *testing.T) {
			findings := deadExportOf(t, d, "fires")
			if len(findings) == 0 {
				t.Fatal("no findings")
			}
			matches(t, expected, d.Language+" dead-export > fires where it should, with a stable message", formatted(findings))
			if clean := deadExportOf(t, d, "clean"); len(clean) != 0 {
				t.Errorf("clean fixture has findings: %+v", clean)
			}
		})
	}
}

// TestCSharpMembersTheEngineCallsAreAlive: in the C# dead-export case, Unity calls the scene's script's message and
// the button's handler, the editor its menu item, a build script its method: dead-member reports none of them.
func TestCSharpMembersTheEngineCallsAreAlive(t *testing.T) {
	if findings := caseFindings(t, frontend.CSharp, "dead-export", "clean", rules.DeadMember); len(findings) != 0 {
		t.Errorf("findings: %+v", findings)
	}
}

func deadExportOf(t *testing.T, d frontend.Descriptor, side string) []rules.Finding {
	t.Helper()
	return caseFindings(t, d, "dead-export", side, rules.DeadExport)
}

// caseFindings are a rule's findings on a side of a language's case, with the entries of its files.
func caseFindings(t *testing.T, d frontend.Descriptor, name, side string, rule rules.RuleID) []rules.Finding {
	t.Helper()
	dir := filepath.Join("..", "..", "test", "fixtures", d.Language, name)
	data, err := os.ReadFile(filepath.Join(dir, side+".golden.json"))
	if err != nil {
		t.Fatal(err)
	}
	output, err := frontend.Decode(d, bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	m := model.Empty("0.0.0", "/demo", nil)
	frontend.Merge(d, m, output)
	root := filepath.Join(dir, side)
	var files []string
	err = filepath.WalkDir(root, func(file string, entry fs.DirEntry, err error) error {
		if err == nil && !entry.IsDir() {
			relative, _ := filepath.Rel(root, file)
			files = append(files, filepath.ToSlash(relative))
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	m.Entries = entries.Scan(root, files, m.Projects)
	var findings []rules.Finding
	for _, finding := range rules.Run(m, fixtureConfig(t, root)) {
		if finding.Rule == rule {
			findings = append(findings, finding)
		}
	}
	return findings
}

// record writes an entry of testdata/rules.snap: it replaces the entry of that name, or appends a missing one.
func record(t *testing.T, name, text string) {
	t.Helper()
	file := filepath.Join("testdata", "rules.snap")
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	escaped := strings.NewReplacer("\\", "\\\\", "`", "\\`").Replace(text)
	entry := "exports[`" + name + " 1`] = `\n\"" + escaped + "\"\n`;\n"
	head := "exports[`" + name + " 1`] = `\n"
	content := string(data)
	if start := strings.Index(content, head); start >= 0 {
		end := strings.Index(content[start:], "\"\n`;\n")
		content = content[:start] + entry + content[start+end+len("\"\n`;\n"):]
	} else {
		content += "\n" + entry
	}
	if err := os.WriteFile(file, []byte(content), 0o666); err != nil {
		t.Fatal(err)
	}
}

// matches compares a finding text with its snapshot; SHALLOWLINT_UPDATE=1 records the text instead.
func matches(t *testing.T, expected map[string]string, name, got string) {
	t.Helper()
	want, ok := expected[name]
	if (!ok || got != want) && os.Getenv("SHALLOWLINT_UPDATE") != "" {
		record(t, name, got)
		expected[name] = got
		return
	}
	if !ok {
		t.Fatalf("no snapshot (record it with SHALLOWLINT_UPDATE=1); the text is:\n%s", got)
	}
	if got != want {
		t.Errorf("text differs from the snapshot (record it with SHALLOWLINT_UPDATE=1):\n%s\nwant:\n%s", got, want)
	}
}

// scannedRules read the source files with the clone scan, not what a frontend makes of them.
var scannedRules = []rules.RuleID{rules.DuplicateCode, rules.ClonedModule, rules.TwinConstant, rules.ScatteredEnv}

// TestFrontendScannedRules checks the rules of the clone scan on each language's case. The scan reads the files and
// not what a frontend makes of them, so the case needs no golden model: each folder is a module of its files.
func TestFrontendScannedRules(t *testing.T) {
	expected := snapshots(t)
	for _, rule := range scannedRules {
		for _, d := range frontend.All {
			t.Run(d.Language+" "+string(rule), func(t *testing.T) {
				findings := scannedOf(t, d.Language, rule, "fires")
				if len(findings) == 0 {
					t.Fatal("no findings")
				}
				matches(t, expected, d.Language+" "+string(rule)+" > fires where it should, with a stable message", formatted(findings))
				if clean := scannedOf(t, d.Language, rule, "clean"); len(clean) != 0 {
					t.Errorf("clean fixture has findings: %+v", clean)
				}
			})
		}
	}
}

func scannedOf(t *testing.T, language string, rule rules.RuleID, side string) []rules.Finding {
	t.Helper()
	root := filepath.Join("..", "..", "test", "fixtures", language, string(rule), side)
	var findings []rules.Finding
	for _, finding := range rules.Run(scannedModel(t, language, root), fixtureConfig(t, root)) {
		if finding.Rule == rule {
			findings = append(findings, finding)
		}
	}
	return findings
}

// TestTwinConstantAcrossLanguagesCanBeTurnedOff: the Rust case's TypeScript client writes the Rust constant's value;
// with crossLanguage off that is not reported.
func TestTwinConstantAcrossLanguagesCanBeTurnedOff(t *testing.T) {
	root := filepath.Join("..", "..", "test", "fixtures", "rust", "twin-constant", "fires")
	cfg := fixtureConfig(t, root)
	cfg.Rules.TwinConstant.CrossLanguage = false
	for _, finding := range rules.Run(scannedModel(t, "rust", root), cfg) {
		if finding.Rule == rules.TwinConstant {
			t.Errorf("finding %s: %s", finding.Key, finding.Message)
		}
	}
}

// TestTwinConstantKeepsAnOwnerPerLanguage: with crossLanguage off, a constant of another language that has the same
// value does not hide what two modules of one language write twice.
func TestTwinConstantKeepsAnOwnerPerLanguage(t *testing.T) {
	root := filepath.Join("..", "..", "test", "fixtures", "rust", "twin-constant", "fires")
	cfg := fixtureConfig(t, root)
	cfg.Rules.TwinConstant.CrossLanguage = false
	m := model.Empty("0.0.0", "/demo", nil)
	m.Strings = []model.StringUse{
		{Value: "app:ready", Module: "a", File: "a/Events.kt", Line: 1, Column: 1, Constant: "READY"},
		{Value: "app:ready", Module: "b", File: "b/events.ts", Line: 1, Column: 1, Constant: "READY_EVENT"},
		{Value: "app:ready", Module: "c", File: "c/bridge.ts", Line: 5, Column: 8},
	}
	var keys []string
	for _, finding := range rules.Run(m, cfg) {
		if finding.Rule == rules.TwinConstant {
			keys = append(keys, finding.Key)
		}
	}
	if want := []string{"twin-constant:b+c"}; !slices.Equal(keys, want) {
		t.Errorf("findings %v, want %v", keys, want)
	}
}

// TestTwinConstantAsksForOneHomeOnEachSide: a side is a language in the packages that can share code, and it needs a name
// once, whatever the others have.
func TestTwinConstantAsksForOneHomeOnEachSide(t *testing.T) {
	root := filepath.Join("..", "..", "test", "fixtures", "rust", "twin-constant", "fires")
	core := model.StringUse{Value: "app:ready", Module: "core", File: "core/events.rs", Line: 1, Column: 1, Constant: "READY"}
	place := func(module string, constant string) model.StringUse {
		return model.StringUse{Value: "app:ready", Module: module, File: module + ".ts", Line: 1, Column: 1, Constant: constant}
	}
	valued := func(value string, uses ...model.StringUse) []model.StringUse {
		for i := range uses {
			uses[i].Value = value
		}
		return uses
	}
	of := func(list string, use model.StringUse) model.StringUse {
		use.Type = list
		return use
	}
	second := func(use model.StringUse) model.StringUse {
		use.Value, use.Line = "app:closed", 2
		return use
	}
	typed := place("web/types", "")
	typed.Typed = true
	for name, c := range map[string]struct {
		strings []model.StringUse
		want    []string
	}{
		"a constant on each side":                  {[]model.StringUse{core, place("web/events", "READY_EVENT"), place("site/events", "READY_EVENT")}, nil},
		"a place on each side":                     {[]model.StringUse{core, place("web/a", ""), place("site/a", "")}, nil},
		"written again beside its own constant":    {[]model.StringUse{core, place("site/events", "READY_EVENT"), place("site/a", ""), place("web/a", "")}, []string{"twin-constant:site/a+site/events"}},
		"written twice with no constant here":      {[]model.StringUse{core, place("web/a", ""), place("web/b", ""), place("web/c", "")}, []string{"twin-constant:web/a+web/b", "twin-constant:web/a+web/c"}},
		"no constant anywhere":                     {[]model.StringUse{place("web/a", ""), place("web/b", "")}, nil},
		"a constant of a package that cannot help": {[]model.StringUse{place("site/events", "READY_EVENT"), place("web/a", ""), place("web/b", "")}, nil},
		"a union type lists it":                    {[]model.StringUse{core, typed, place("web/a", ""), place("web/b", "")}, nil},
		"a path of one word":                       {valued("/orders", core, place("web/a", ""), place("web/b", "")), nil},
		"a phrase with hyphens":                    {valued("sign-in", core, place("web/a", ""), place("web/b", "")), nil},
		"a phrase with a constant here":            {valued("sign-in", place("web/a", "SIGN_IN"), place("web/b", "")), []string{"twin-constant:web/a+web/b"}},
		"a code of several words":                  {valued("sign_in", core, place("web/a", ""), place("web/b", "")), []string{"twin-constant:web/a+web/b"}},
		"a phrase two constants use differently":   {valued("daily_digest", place("web/a", "CHANNEL_ID"), place("web/b", "Push.messageType")), nil},
		"a phrase under names with a common word":  {valued("daily_digest", place("web/a", "CHANNEL_ID"), place("web/b", "Push.channel")), []string{"twin-constant:web/a+web/b"}},
		"a phrase one constant is called after":    {valued("daily_digest", place("web/a", "CHANNEL_ID"), place("web/b", "Push.digest")), []string{"twin-constant:web/a+web/b"}},
		"a value two types list for themselves":    {[]model.StringUse{of("State", place("web/a", "State.Ready")), of("Kind", place("web/b", "Kind.Ready"))}, nil},
		"a type written twice":                     {[]model.StringUse{of("State", place("web/a", "State.Ready")), of("State", place("web/b", "State.Ready"))}, []string{"twin-constant:web/a+web/b"}},
		"two values two types share": {[]model.StringUse{
			of("State", place("web/a", "State.Ready")), of("Kind", place("web/b", "Kind.Ready")),
			second(of("State", place("web/a", "State.Closed"))), second(of("Kind", place("web/b", "Kind.Closed"))),
		}, []string{"twin-constant:web/a+web/b"}},
		"a member of a type written inline": {[]model.StringUse{of("State", place("web/a", "State.Ready")), place("web/b", "")}, []string{"twin-constant:web/a+web/b"}},
		"an id under two names":             {valued("com.example.app", place("web/a", "STORE_ID"), place("web/b", "Push.package")), []string{"twin-constant:web/a+web/b"}},
	} {
		t.Run(name, func(t *testing.T) {
			m := model.Empty("0.0.0", "/demo", nil)
			m.PackageRoots = []model.PackageRoot{{Dir: "web"}, {Dir: "site"}}
			m.Strings = c.strings
			var keys []string
			for _, finding := range rules.Run(m, fixtureConfig(t, root)) {
				if finding.Rule == rules.TwinConstant {
					keys = append(keys, finding.Key)
				}
			}
			if !slices.Equal(keys, c.want) {
				t.Errorf("findings %v, want %v", keys, c.want)
			}
		})
	}
}

// scannedModel is the model of a case of a scanned rule: each folder a module of its files, read by the clone scan.
func scannedModel(t *testing.T, language, root string) *model.Model {
	t.Helper()
	m := model.Empty("0.0.0", "/demo", nil)
	m.Projects = []model.ProjectSummary{{Config: language, Language: language}}
	folders := map[string]int{}
	err := filepath.WalkDir(root, func(file string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		relative, _ := filepath.Rel(root, file)
		relative = filepath.ToSlash(relative)
		folder := path.Dir(relative)
		index, ok := folders[folder]
		if !ok {
			index = len(m.Modules)
			folders[folder] = index
			m.Modules = append(m.Modules, model.Module{ID: folder, Files: nil, Project: language})
		}
		m.Modules[index].Files = append(m.Modules[index].Files, relative)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	m.Scanned = clones.Scan(root, m)
	return m
}
