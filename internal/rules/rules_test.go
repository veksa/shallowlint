package rules_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/veksa/shallowlint/internal/config"
	"github.com/veksa/shallowlint/internal/model"
	"github.com/veksa/shallowlint/internal/ratchet"
	"github.com/veksa/shallowlint/internal/report"
	"github.com/veksa/shallowlint/internal/rules"
)

// The models in testdata are recorded models of test/fixtures/rules/*, with the root replaced: they keep the rules'
// tests apart from the build. TestRulesOnBuiltFixtures checks the rules on models the build makes from the fixtures.

func load(t *testing.T, name string) *model.Model {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name+".model.json"))
	if err != nil {
		t.Fatal(err)
	}
	var m model.Model
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatal(err)
	}
	return &m
}

func check(t *testing.T, name string) []rules.Finding {
	t.Helper()
	rule, side, _ := strings.Cut(name, "_")
	return rules.Run(load(t, name), fixtureConfig(t, filepath.Join("..", "..", "test", "fixtures", "rules", rule, side)))
}

// fixtureConfig is the config of a fixture: its shallowlint.config.json, or the defaults.
func fixtureConfig(t *testing.T, dir string) config.Config {
	t.Helper()
	loaded, err := config.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	return loaded.Config
}

// snapshots reads testdata/rules.snap: the text each rule's findings must print.
// formatted is the text report of findings without a baseline, as the snapshots hold it.
func formatted(findings []rules.Finding) string {
	return report.FormatText(ratchet.Result{Comparison: ratchet.Compare(findings, nil)}, false)
}

func snapshots(t *testing.T) map[string]string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "rules.snap"))
	if err != nil {
		t.Fatal(err)
	}
	entry := regexp.MustCompile("(?s)exports\\[`([^`]*) 1`\\] = `\n\"(.*?)\"\n`;")
	result := map[string]string{}
	for _, match := range entry.FindAllStringSubmatch(string(data), -1) {
		result[match[1]] = strings.NewReplacer("\\`", "`", "\\\\", "\\").Replace(match[2])
	}
	return result
}

func TestRulesFireAndStayQuiet(t *testing.T) {
	expected := snapshots(t)
	for _, rule := range rules.RULES {
		t.Run(string(rule), func(t *testing.T) {
			var findings []rules.Finding
			for _, finding := range check(t, string(rule)+"_fires") {
				if finding.Rule == rule {
					findings = append(findings, finding)
				}
			}
			if len(findings) == 0 {
				t.Fatal("no findings")
			}
			matches(t, expected, string(rule)+" > fires where it should, with a stable message", formatted(findings))
			if clean := check(t, string(rule)+"_clean"); len(clean) != 0 {
				t.Errorf("clean fixture has findings: %+v", clean)
			}
		})
	}
}

func TestModuleCycleKeysAndHiddenCycles(t *testing.T) {
	var got [][3]any
	for _, finding := range check(t, "module-cycle_fires") {
		got = append(got, [3]any{finding.Key, finding.Severity, finding.Metric})
	}
	want := [][3]any{
		{"module-cycle:src/kinds+src/socket", "error", 2},
		{"module-cycle:src/log+src/report", "warning", 2},
		{"module-cycle:src/queue+src/queue/ring", "error", 2},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestForwarderCountsAsItsTarget(t *testing.T) {
	findings := check(t, "shallow-module_fires")
	if len(findings) == 0 {
		t.Fatal("no findings")
	}
	if findings[0].Key != "shallow-module:src/store<-src/app" {
		t.Errorf("key %q", findings[0].Key)
	}
	if findings[0].Message != "src/app uses 9 exports of src/store, which hides 2" {
		t.Errorf("message %q", findings[0].Message)
	}
}

func TestPlatformVariantsCountOnce(t *testing.T) {
	findings := check(t, "shallow-module_platforms")
	if len(findings) != 1 || findings[0].Message != "src/screen uses 8 exports of src/files, which hides 0" {
		t.Fatalf("findings %+v", findings)
	}
	if text := findings[0].Notes[0].Text; text != "uses: drop, keep, open, pick, read, save, share, write" {
		t.Errorf("note %q", text)
	}
}

// A name the frontend could not follow may be a member of that name in the same language. A Kotlin `rows.count { … }` on a
// library's list is no read of a TypeScript field: what is found in one language does not hang on the frontend of another.
func TestAnUnresolvedNameHidesOnlyItsOwnLanguage(t *testing.T) {
	for _, rule := range []rules.RuleID{rules.DeadMember, rules.UnusedOption, rules.WriteOnlyState} {
		m := load(t, string(rule)+"_fires")
		source := m.Modules[slices.IndexFunc(m.Modules, func(module model.Module) bool { return len(module.Files) > 0 })].Files[0]
		m.Projects = append(m.Projects, model.ProjectSummary{Config: "app/build.gradle.kts", Language: "kotlin"})
		m.Modules = append(m.Modules, model.Module{ID: "app/List", Project: "app/build.gradle.kts", Files: []string{"app/List.kt"}})
		foundWithEveryNameOf := func(file string) int {
			m.UnresolvedNames = nil
			for _, item := range m.Items {
				m.UnresolvedNames = append(m.UnresolvedNames, file+": "+item.Name)
			}
			findings := rules.Run(m, config.Default())
			return len(slices.DeleteFunc(findings, func(finding rules.Finding) bool { return finding.Rule != rule }))
		}
		kotlin, typescript := foundWithEveryNameOf("app/List.kt"), foundWithEveryNameOf(source)
		if kotlin == 0 || typescript >= kotlin {
			t.Errorf("%s: %d findings with every name unresolved in Kotlin, %d in TypeScript", rule, kotlin, typescript)
		}
	}
}

func TestFindingJSONFieldOrder(t *testing.T) {
	data, err := json.Marshal(rules.Finding{Rule: rules.Tangle, Notes: []rules.Note{{Kind: "note", Text: "x"}}})
	if err != nil {
		t.Fatal(err)
	}
	want := `{"rule":"tangle","key":"","severity":"","message":"","file":"","line":0,"column":0,"notes":[{"kind":"note","text":"x"}],"metric":0}`
	if string(data) != want {
		t.Errorf("got %s", data)
	}
}

func TestEmptyModelHasNoFindings(t *testing.T) {
	findings := rules.Run(&model.Model{}, config.Default())
	if findings == nil || len(findings) != 0 {
		t.Errorf("findings %#v", findings)
	}
}

// A hand-built model: a class with behaviour whose public field is read from two other modules and written from one.
func TestFieldLeakOnAHandBuiltModel(t *testing.T) {
	text := func(s string) *string { return &s }
	item := func(key, name, kind, module, file string, parent *string) model.Item {
		return model.Item{Key: key, Name: name, Kind: kind, Module: module, File: file, Line: 1, Column: 1, Parent: parent,
			Visibility: "public", Decorators: []string{}}
	}
	ref := func(target, from, module, access string, line int) model.Reference {
		return model.Reference{Target: target, From: text(from), Module: module, File: module + ".ts", Line: line, Column: 5,
			Access: access, Platforms: []model.Platform{""}}
	}
	m := &model.Model{
		Modules: []model.Module{
			{ID: "src", Parent: nil}, {ID: "src/store", Parent: text("src")},
			{ID: "src/a", Parent: text("src")}, {ID: "src/b", Parent: text("src")},
		},
		Items: []model.Item{
			item("src/store.ts:10", "Store", "class", "src/store", "src/store.ts", nil),
			item("src/store.ts:30", "items", "field", "src/store", "src/store.ts", text("src/store.ts:10")),
			item("src/store.ts:50", "add", "method", "src/store", "src/store.ts", text("src/store.ts:10")),
			item("src/a.ts:10", "show", "function", "src/a", "src/a.ts", nil),
			item("src/b.ts:10", "clear", "function", "src/b", "src/b.ts", nil),
		},
		References: []model.Reference{
			ref("src/store.ts:30", "src/a.ts:10", "src/a", "read", 3),
			ref("src/store.ts:30", "src/b.ts:10", "src/b", "read", 4),
			ref("src/store.ts:30", "src/b.ts:10", "src/b", "write", 5),
		},
	}
	findings := rules.Run(m, config.Default())
	if len(findings) != 2 {
		t.Fatalf("findings %+v", findings)
	}
	// One finding per module that reaches in: src/a reads, src/b changes and reads.
	want := `error[field-leak]: Store.items is read by src/a, outside src/store: 1 place
  --> src/store.ts:1:1
   = note: show reads it at src/a.ts:3:5
   = note: also read by src/b
   = help: ask Store for what src/a needs instead of handing out items
   = key: field-leak:src/store.ts#Store<-src/a

error[field-leak]: Store.items is changed and read by src/b, outside src/store: 2 places
  --> src/store.ts:1:1
   = note: clear reads it at src/b.ts:4:5
   = note: clear writes it at src/b.ts:5:5
   = note: also read by src/a
   = help: give src/store an operation that makes the change, and keep items inside
   = key: field-leak:src/store.ts#Store<-src/b

shallowlint: 2 errors, 0 warnings
`
	if got := formatted(findings); got != want {
		t.Errorf("got:\n%s", got)
	}

	// With reads off only the write is a leak.
	cfg := config.Default()
	cfg.Rules.FieldLeak.Reads = false
	findings = rules.Run(m, cfg)
	if len(findings) != 1 || findings[0].Message != "Store.items is changed by src/b, outside src/store: 1 place" {
		t.Errorf("findings %+v", findings)
	}
}

func TestShow(t *testing.T) {
	if rules.Show("") != "." || rules.Show("src") != "src" {
		t.Error("show")
	}
}

func TestAdviceCoversEveryRule(t *testing.T) {
	for _, rule := range rules.RULES {
		line := rules.Advice(func(asked rules.RuleID) bool { return asked == rule })
		if !strings.Contains(line, "`"+string(rule)+"`") || strings.Count(line, "  - ") != 1 {
			t.Errorf("%s: %q", rule, line)
		}
	}
}
