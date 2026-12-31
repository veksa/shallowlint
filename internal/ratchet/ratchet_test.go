package ratchet

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/veksa/shallowlint/internal/model"
	"github.com/veksa/shallowlint/internal/rules"
)

func finding(key string, metric int) rules.Finding {
	return rules.Finding{Rule: rules.FieldLeak, Key: key, Severity: "error", Message: key, File: "a.ts", Line: 1, Column: 1,
		Notes: []rules.Note{}, Metric: metric}
}

func baselineOf(pairs ...any) *Baseline {
	baseline := NewBaseline()
	for i := 0; i < len(pairs); i += 2 {
		baseline.Set(pairs[i].(string), float64(pairs[i+1].(int)))
	}
	return baseline
}

func current() []rules.Finding {
	return []rules.Finding{finding("known", 2), finding("worse", 3), finding("better", 4), finding("fresh", 1)}
}

func TestCompareTellsNewWorseKnownBetterAndStaleApart(t *testing.T) {
	comparison := Compare(current(), baselineOf("known", 2, "worse", 2, "better", 5, "gone", 1))
	var got []string
	for _, judged := range comparison.Findings {
		was := "null"
		if judged.Was != nil {
			was = strconv.Itoa(int(*judged.Was))
		}
		got = append(got, judged.Key+" "+string(judged.Status)+" "+was)
	}
	want := []string{"known known 2", "worse worse 2", "better better 5", "fresh new null"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v", got)
	}
	if !reflect.DeepEqual(comparison.Stale, []Stale{{"gone", 1}}) {
		t.Errorf("stale %v", comparison.Stale)
	}
}

func TestAWarningFailsOnlyAgainstWhatItIsComparedWith(t *testing.T) {
	warn := func(finding rules.Finding) rules.Finding { finding.Severity = "warning"; return finding }
	findings := []rules.Finding{finding("known", 2), finding("worse", 3), warn(finding("known warning", 1)), warn(finding("fresh warning", 1))}
	fails := func(baseline *Baseline) []bool {
		result := Result{Comparison: Compare(findings, baseline), Baselined: baseline != nil}
		var fails []bool
		for _, finding := range result.Comparison.Findings {
			fails = append(fails, result.Fails(finding))
		}
		return fails
	}
	if got := fails(baselineOf("known", 2, "worse", 2, "known warning", 1)); !reflect.DeepEqual(got, []bool{false, true, false, true}) {
		t.Errorf("with a baseline: %v", got)
	}
	if got := fails(nil); !reflect.DeepEqual(got, []bool{true, true, false, false}) {
		t.Errorf("with nothing to compare with: %v", got)
	}
}

func TestCompareWithoutABaselineMakesEverythingNew(t *testing.T) {
	comparison := Compare(current()[:1], nil)
	if comparison.Findings[0].Status != New || comparison.Findings[0].Was != nil || comparison.Stale == nil {
		t.Errorf("%+v", comparison)
	}
}

func TestShrinkNeverAddsOrRaisesAKey(t *testing.T) {
	shrunk := Shrink(baselineOf("known", 2, "worse", 2, "better", 5, "gone", 1), current())
	if !reflect.DeepEqual(shrunk.Keys(), []string{"known", "worse", "better"}) {
		t.Errorf("keys %v", shrunk.Keys())
	}
	if better, _ := shrunk.Get("better"); better != 4 {
		t.Errorf("better %v", better)
	}
	if worse, _ := shrunk.Get("worse"); worse != 2 {
		t.Errorf("worse %v", worse)
	}
}

func TestBaselineFileIsWrittenCheckedAndShrunk(t *testing.T) {
	folder := t.TempDir()
	file := filepath.Join(folder, BaselineFile)
	two := []rules.Finding{finding("field-leak:b", 3), finding("field-leak:a", 1)}

	baseline, notice, err := UseBaseline(file, Check, Found{Findings: two})
	if err != nil || baseline != nil || notice != "" {
		t.Fatalf("no file: %v %q %v", baseline, notice, err)
	}
	_, _, err = UseBaseline(file, ShrinkAction, Found{Findings: two})
	if err == nil || !strings.HasPrefix(err.Error(), "no baseline to shrink at ") ||
		!strings.HasSuffix(err.Error(), BaselineFile+": record one with --update-baseline") {
		t.Fatalf("shrink without a file: %v", err)
	}
	_, notice, err = UseBaseline(file, Update, Found{Findings: two})
	if err != nil || !strings.HasPrefix(notice, "recorded 2 keys in ") {
		t.Fatalf("update: %q %v", notice, err)
	}
	data, _ := os.ReadFile(file)
	want := "{\n  \"shallowlint\": 1,\n  \"findings\": {\n    \"field-leak:a\": 1,\n    \"field-leak:b\": 3\n  }\n}\n"
	if string(data) != want {
		t.Errorf("file:\n%s", data)
	}
	baseline, notice, err = UseBaseline(file, Check, Found{Findings: two})
	if err != nil || notice != "" || baseline.Len() != 2 {
		t.Fatalf("check: %v %q %v", baseline, notice, err)
	}
	_, notice, err = UseBaseline(file, ShrinkAction, Found{Findings: []rules.Finding{finding("field-leak:b", 2)}})
	if err != nil || notice != "baseline shrunk: 1 stale key dropped, 1 lowered" {
		t.Fatalf("shrink: %q %v", notice, err)
	}
	data, _ = os.ReadFile(file)
	if string(data) != "{\n  \"shallowlint\": 1,\n  \"findings\": {\n    \"field-leak:b\": 2\n  }\n}\n" {
		t.Errorf("shrunk file:\n%s", data)
	}
}

// A formatter that checks the JSON of the repository has nothing to change in the file.
func TestANewBaselineIsIndentedAsThePackageIs(t *testing.T) {
	folder := t.TempDir()
	file := filepath.Join(folder, BaselineFile)
	want := "{\n\t\"shallowlint\": 1,\n\t\"findings\": {\n\t\t\"field-leak:a\": 1\n\t}\n}\n"
	for _, indent := range []string{"\t", "    "} {
		if err := os.WriteFile(filepath.Join(folder, "package.json"), []byte("{\n"+indent+"\"name\": \"app\"\n}\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		// The second time the file is there, and keeps what it has.
		if _, _, err := UseBaseline(file, Update, Found{Findings: []rules.Finding{finding("field-leak:a", 1)}}); err != nil {
			t.Fatal(err)
		}
		if data, _ := os.ReadFile(file); string(data) != want {
			t.Errorf("with a package indented by %q:\n%s", indent, data)
		}
	}
}

// The findings of a language whose frontend is not installed, and of code whose packages are not, are neither there nor
// gone.
func TestWhatASkippedLanguageHasOnRecordStays(t *testing.T) {
	file := filepath.Join(t.TempDir(), BaselineFile)
	skipped := []string{"cloned-module:core/src+net/src/wire", "dead-member:ui/Panel.cs#Panel", "duplicate-code:ui/String+Trim.swift+ui/Text.swift",
		"field-leak:ui/Store.cs#Store<-ui/Page", "twin-constant:src/a+src/keys", "twin-constant:src/keys+ui/Names"}
	baseline := baselineOf("field-leak:src/a.ts#A<-src/b", 3, "field-leak:src/gone.ts#Gone<-src/b", 1)
	for _, key := range skipped {
		baseline.Set(key, 2)
	}
	// One value fewer than on record is what the constants of the skipped language leave to compare.
	found := Found{Findings: []rules.Finding{finding("field-leak:src/a.ts#A<-src/b", 2), finding("field-leak:src/c.ts#C<-src/b", 1),
		finding("twin-constant:src/a+src/keys", 1)},
		Unread: []string{"core/src/lib.rs", "ui/Names.cs", "ui/Page.cs", "ui/Panel.cs", "ui/String+Trim.swift"}}
	keysAfter := func(action Action) (string, []string) {
		if err := writeBaseline(file, baseline); err != nil {
			t.Fatal(err)
		}
		_, notice, err := UseBaseline(file, action, found)
		if err != nil {
			t.Fatal(err)
		}
		written, _ := ReadBaseline(file)
		if metric, _ := written.Get("twin-constant:src/a+src/keys"); metric != 2 {
			t.Errorf("%s: a finding that joins languages has the metric %v", action, metric)
		}
		return notice, written.Keys()
	}

	want := append(slices.Clone(skipped), "field-leak:src/a.ts#A<-src/b")
	notice, keys := keysAfter(ShrinkAction)
	if slices.Sort(want); notice != "baseline shrunk: 1 stale key dropped, 1 lowered" || !slices.Equal(slices.Sorted(slices.Values(keys)), want) {
		t.Errorf("shrink: %q, %q", notice, keys)
	}
	want = append(want, "field-leak:src/c.ts#C<-src/b")
	notice, keys = keysAfter(Update)
	if slices.Sort(want); !strings.HasSuffix(notice, ", 5 of them as they were: what their code needs is not installed") || !slices.Equal(slices.Sorted(slices.Values(keys)), want) {
		t.Errorf("update: %q, %q", notice, keys)
	}

	keysAfter(Check)
	result, err := Run(found, Options{Root: filepath.Dir(file), WorkspaceRoot: filepath.Dir(file), Action: Check})
	if err != nil || !reflect.DeepEqual(result.Comparison.Stale, []Stale{{"field-leak:src/gone.ts#Gone<-src/b", 1}}) {
		t.Errorf("stale: %v, %v", result.Comparison.Stale, err)
	}
}

func TestBrokenBaselinesAreRefused(t *testing.T) {
	folder := t.TempDir()
	file := filepath.Join(folder, BaselineFile)
	cases := map[string]string{
		`{"findings": {}}`:   `: not a shallowlint baseline (expected "shallowlint": 1)`,
		`[]`:                 `: not a shallowlint baseline (expected "shallowlint": 1)`,
		`{"shallowlint": 1}`: `: "findings" must be an object of key → metric`,
		`{"shallowlint": 1, "findings": {"a": "1"}}`: `: "a" needs a number`,
		`{"shallowlint": 1,}`:                        `: Expected double-quoted property name in JSON at position 18 (line 1 column 19)`,
	}
	for text, suffix := range cases {
		if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		_, _, err := UseBaseline(file, Check, Found{})
		var ratchetError *RatchetError
		if !errors.As(err, &ratchetError) || ratchetError.Message != file+suffix {
			t.Errorf("%s: got %v", text, err)
		}
	}
}

func found(findings ...rules.Finding) Found { return Found{Findings: findings} }

func TestBaseRefusesABaselineFile(t *testing.T) {
	base, file := "HEAD", "x.json"
	for _, options := range []Options{{Base: &base, Action: ShrinkAction}, {Base: &base, File: &file}} {
		_, err := Run(Found{}, options)
		if err == nil || err.Error() != "--base compares with a revision: it does not read or write a baseline file" {
			t.Errorf("got %v", err)
		}
	}
}

func gitIn(t *testing.T, folder string, args ...string) string {
	t.Helper()
	command := exec.Command("git", append([]string{"-c", "user.name=test", "-c", "user.email=test@example.com",
		"-c", "commit.gpgsign=false"}, args...)...)
	command.Dir = folder
	out, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return string(out)
}

func TestBaseComparesWithARevisionAndLeavesNoWorktree(t *testing.T) {
	repo := t.TempDir()
	package_ := filepath.Join(repo, "pkg")
	if err := os.MkdirAll(filepath.Join(package_, "src"), 0o755); err != nil {
		t.Fatal(err)
	}
	write := func(name, text string) {
		if err := os.WriteFile(filepath.Join(package_, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("src/a.ts", "3")
	gitIn(t, repo, "init", "--quiet")
	gitIn(t, repo, "add", ".")
	gitIn(t, repo, "commit", "--quiet", "-m", "start")
	write("src/a.ts", "4")

	// The fake analysis reads the metric from the checked-out file, so the revision's state is visible.
	var folders []string
	analyse := func(folder string) (Found, error) {
		folders = append(folders, folder)
		data, err := os.ReadFile(filepath.Join(folder, "src", "a.ts"))
		if err != nil {
			return Found{}, err
		}
		return found(finding("field-leak:a", int(data[0]-'0'))), nil
	}
	base := "HEAD"
	options := Options{Root: package_, WorkspaceRoot: package_, Base: &base, Action: Check, Settings: map[string]int{"x": 1},
		Version: "0.0.0", AnalyseAt: analyse}
	result, err := Run(found(finding("field-leak:a", 4)), options)
	if err != nil {
		t.Fatal(err)
	}
	if !result.Failed || !result.Baselined || *result.Against != "rev:HEAD" || result.Comparison.Findings[0].Status != Worse ||
		*result.Comparison.Findings[0].Was != 3 {
		t.Errorf("result %+v", result)
	}
	if len(folders) != 1 || filepath.Base(folders[0]) != "pkg" || !strings.Contains(folders[0], string(filepath.Separator)+"tree-") {
		t.Errorf("analysed %v", folders)
	}
	if lines := strings.Split(strings.TrimSpace(gitIn(t, repo, "worktree", "list")), "\n"); len(lines) != 1 {
		t.Errorf("worktrees %v", lines)
	}

	// The second run remembers the first, and so does one on another commit of the same files.
	if _, err := Run(found(finding("field-leak:a", 3)), options); err != nil || len(folders) != 1 {
		t.Errorf("remembered: %v, %d runs", err, len(folders))
	}
	gitIn(t, repo, "commit", "--quiet", "--allow-empty", "-m", "again")
	if _, err := Run(Found{}, options); err != nil || len(folders) != 1 {
		t.Errorf("the same files: %v, %d runs", err, len(folders))
	}
	// Types come from the installed packages: findings of a run without them say nothing about one with them.
	write("package.json", "{}")
	if err := os.MkdirAll(filepath.Join(package_, "node_modules", "@vendor", "tool"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := Run(Found{}, options); err != nil || len(folders) != 2 {
		t.Errorf("a package installed: %v, %d runs", err, len(folders))
	}
	write("node_modules/.package-lock.json", "{}")
	if _, err := Run(Found{}, options); err != nil || len(folders) != 3 {
		t.Errorf("another version installed: %v, %d runs", err, len(folders))
	}
	t.Setenv("SHALLOWLINT_RUST", "/opt/frontend")
	for range 2 {
		if _, err := Run(Found{}, options); err != nil || len(folders) != 4 {
			t.Errorf("a frontend installed: %v, %d runs", err, len(folders))
		}
	}

	missing := "no-such-rev"
	options.Base = &missing
	if _, err := Run(Found{}, options); err == nil || err.Error() != "no such revision: no-such-rev" {
		t.Errorf("got %v", err)
	}
}

// The worktree of a revision gets the checkout's installed packages; the ones that are links to packages of the
// repository itself lead to their code at that revision, not back into the checkout.
func TestBaseLinksThePackagesOfTheRepositoryToTheirCodeAtThatRevision(t *testing.T) {
	repo, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	write := func(name, text string) {
		t.Helper()
		file := filepath.Join(repo, name)
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	link := func(target, name string) {
		t.Helper()
		file := filepath.Join(repo, name)
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(filepath.FromSlash(target), file); err != nil {
			t.Fatal(err)
		}
	}
	write(".gitignore", "node_modules\n")
	write("web/package.json", "{}")
	write("web/packages/core/index.ts", "old")
	write("web/packages/plain/index.ts", "old")
	gitIn(t, repo, "init", "--quiet")
	gitIn(t, repo, "add", ".")
	gitIn(t, repo, "commit", "--quiet", "-m", "start")
	write("web/packages/core/index.ts", "new")
	write("web/packages/added/index.ts", "new")
	write("web/node_modules/installed/index.js", "installed")
	write("web/node_modules/@vendor/tool/index.js", "installed")
	write("web/node_modules/.cache/state", "cache")
	write("web/node_modules/.store/deep/node_modules/deep/index.js", "installed")
	link("../../packages/core", "web/node_modules/@scope/core")
	link("../../packages/added", "web/node_modules/@scope/added")
	link("../packages/plain", "web/node_modules/plain")
	link(".store/deep/node_modules/deep", "web/node_modules/deep")
	link("../nowhere", "web/node_modules/dangling")

	read := map[string]string{}
	base := "HEAD"
	_, err = Run(Found{}, Options{Root: repo, WorkspaceRoot: repo, Base: &base, Action: Check, Version: "0.0.0",
		AnalyseAt: func(folder string) (Found, error) {
			for _, name := range []string{"installed/index.js", "@vendor/tool/index.js", "@scope/core/index.ts",
				"@scope/added", "plain/index.ts", "deep/index.js", "dangling", ".cache"} {
				file := filepath.Join(folder, "web", "node_modules", filepath.FromSlash(name))
				if real, err := filepath.EvalSymlinks(file); err != nil {
					read[name] = "missing"
				} else if data, err := os.ReadFile(file); err != nil {
					read[name] = "a folder"
				} else if strings.HasPrefix(real, folder) {
					read[name] = string(data) + ", in the worktree"
				} else {
					read[name] = string(data)
				}
			}
			return Found{}, nil
		}})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"installed/index.js": "installed", "@vendor/tool/index.js": "installed",
		"@scope/core/index.ts": "old, in the worktree", "@scope/added": "missing", "plain/index.ts": "old, in the worktree",
		"deep/index.js": "installed", "dangling": "missing", ".cache": "missing"}
	if !reflect.DeepEqual(read, want) {
		t.Errorf("read %v", read)
	}
	if lines := strings.Split(strings.TrimSpace(gitIn(t, repo, "worktree", "list")), "\n"); len(lines) != 1 {
		t.Errorf("worktrees %v", lines)
	}
	for _, name := range []string{"web/node_modules/installed/index.js", "web/packages/core/index.ts", "web/node_modules/@scope/core/index.ts"} {
		if _, err := os.Stat(filepath.Join(repo, name)); err != nil {
			t.Errorf("the checkout lost %s", name)
		}
	}
}

func TestAStoreForgetsWhatWasNotAskedForLongest(t *testing.T) {
	store := t.TempDir()
	name := func(i int) string { return fmt.Sprintf("%040x-%016x.json", i, i) }
	old := time.Now().Add(-time.Hour)
	for i := range maxRemembered {
		file := filepath.Join(store, name(i))
		if err := os.WriteFile(file, []byte(`{"findings":[]}`), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(file, old, old.Add(time.Duration(i)*time.Second)); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(store, "other.json"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	// The oldest was asked for again: the next oldest goes.
	if _, ok := (memory{filepath.Join(store, name(0))}).recall(); !ok {
		t.Fatal("not remembered")
	}
	if err := (memory{filepath.Join(store, name(maxRemembered))}).keep(found(finding("a", 1))); err != nil {
		t.Fatal(err)
	}
	for file, want := range map[string]bool{name(0): true, name(1): false, name(2): true, name(maxRemembered): true, "other.json": true} {
		if got := exists(filepath.Join(store, file)); got != want {
			t.Errorf("%s: kept %v", file, got)
		}
	}
}

func TestASetThatGotSmallerIsBetterNotNew(t *testing.T) {
	baseline := baselineOf("module-cycle:a+b+c+d", 4, "duplicate-code:x.ts+y.ts+z.ts", 90, "duplicate-code:p.ts+q.ts+r.ts", 50,
		"module-cycle:src/routes/+page.ts+src/routes/shop/+page.ts+src/shop", 3)
	tests := []struct {
		finding rules.Finding
		status  Status
	}{
		{finding("module-cycle:a+c", 2), Better}, // cut in two
		{finding("module-cycle:b+d", 2), Better},
		{finding("duplicate-code:x.ts+z.ts", 60), Better},
		{finding("duplicate-code:x.ts+y.ts", 31), New}, // more than the rest of it
		{finding("duplicate-code:p.ts+q.ts+r.ts", 30), Better},
		{finding("duplicate-code:p.ts+q.ts", 20), Better}, // one of the copies is gone from r.ts
		{finding("duplicate-code:q.ts+r.ts", 1), New},
		{finding("module-cycle:src/routes/+page.ts+src/shop", 2), Better},
		{finding("module-cycle:a+e", 2), New},
		{finding("dead-export:a+c", 1), New},
	}
	var findings []rules.Finding
	for _, test := range tests {
		findings = append(findings, test.finding)
	}
	for i, judged := range Compare(findings, baseline).Findings {
		if judged.Status != tests[i].status {
			t.Errorf("%s is %s, want %s", judged.Finding.Key, judged.Status, tests[i].status)
		}
	}

	shrunk := Shrink(baseline, findings)
	wanted := []string{"duplicate-code:p.ts+q.ts+r.ts", "module-cycle:a+c", "module-cycle:b+d", "duplicate-code:x.ts+z.ts",
		"duplicate-code:p.ts+q.ts", "module-cycle:src/routes/+page.ts+src/shop"}
	if !reflect.DeepEqual(shrunk.Keys(), wanted) {
		t.Errorf("shrunk to %v", shrunk.Keys())
	}
	if beyond := shrunk.Beyond(baseline); beyond.Len() != 0 {
		t.Errorf("shrinking lets in %v", beyond.Keys())
	}
	let := baselineOf("module-cycle:a+b+c+d", 4, "module-cycle:a+b", 2, "duplicate-code:x.ts+y.ts", 91, "duplicate-code:p.ts+q.ts+r.ts", 50)
	if beyond := let.Beyond(baseline); !reflect.DeepEqual(beyond.Keys(), []string{"module-cycle:a+b", "duplicate-code:x.ts+y.ts"}) {
		t.Errorf("let in %v", beyond.Keys())
	}
}

// A file that did not parse at the revision had its findings hidden: what it shows once it is mended is not new. One
// that parsed then and does not now hides its own, so it is named.
func TestBaseTellsAMendedFileFromABrokenOne(t *testing.T) {
	t.Parallel()
	repo, write := repository(t)
	write("a.ts", "")
	gitIn(t, repo, "add", ".")
	gitIn(t, repo, "commit", "--quiet", "-m", "start")
	in := func(file, key string) rules.Finding {
		f := finding(key, 1)
		f.File = file
		return f
	}
	broken := func(files ...string) []model.Unparsed {
		var all []model.Unparsed
		for _, file := range files {
			all = append(all, model.Unparsed{File: file, Line: 1, Column: 1, Message: "';' expected."})
		}
		return all
	}
	base := "HEAD"
	runs := 0
	options := Options{Root: repo, WorkspaceRoot: repo, Base: &base, Action: Check, Version: "0.0.0", AnalyseAt: func(string) (Found, error) {
		runs++
		return Found{Findings: []rules.Finding{in("c.ts", "c")}, Unparsed: broken("mended.ts", "never.ts")}, nil
	}}
	for range 2 {
		result, err := Run(Found{Findings: []rules.Finding{in("mended.ts", "a"), in("other.ts", "b")}, Unparsed: broken("c.ts", "never.ts")}, options)
		if err != nil {
			t.Fatal(err)
		}
		var statuses []Status
		for _, finding := range result.Comparison.Findings {
			statuses = append(statuses, finding.Status)
		}
		if !reflect.DeepEqual(statuses, []Status{Known, New}) || !reflect.DeepEqual(result.Broken, broken("c.ts")) || runs != 1 {
			t.Errorf("%v, broken %v after %d runs", statuses, result.Broken, runs)
		}
	}
}

// A run that is killed leaves its worktree: the next one takes it away once nobody can be working in it.
func TestTheWorktreeOfAKilledRunIsRemovedByALaterOne(t *testing.T) {
	t.Parallel()
	repo, write := repository(t)
	write("a.ts", "1")
	gitIn(t, repo, "add", ".")
	gitIn(t, repo, "commit", "--quiet", "-m", "start")
	store := filepath.Join(repo, ".git", "shallowlint")
	old, young := filepath.Join(store, "tree-0123456789ab-1"), filepath.Join(store, "tree-0123456789ab-2")
	for _, tree := range []string{old, young} {
		gitIn(t, repo, "worktree", "add", "--quiet", "--detach", tree, "HEAD")
	}
	before := time.Now().Add(-2 * time.Hour)
	if err := os.Chtimes(old, before, before); err != nil {
		t.Fatal(err)
	}
	write("a.ts", "2")
	ran := ""
	if err := At(repo, "HEAD", nil, func(folder string) error {
		data, err := os.ReadFile(filepath.Join(folder, "a.ts"))
		ran = string(data)
		return err
	}); err != nil || ran != "1" {
		t.Errorf("read %q, %v", ran, err)
	}
	list := gitIn(t, repo, "worktree", "list")
	if exists(old) || !exists(young) || strings.Count(list, "\n") != 2 {
		t.Errorf("worktrees:\n%s", list)
	}
}

func TestAtNeedsTheFolderToBeThere(t *testing.T) {
	t.Parallel()
	repo, write := repository(t)
	write("a.ts", "1")
	gitIn(t, repo, "add", ".")
	gitIn(t, repo, "commit", "--quiet", "-m", "start")
	write("app/b.ts", "1")
	err := At(filepath.Join(repo, "app"), "HEAD", nil, func(string) error { t.Error("checked a folder that is not there"); return nil })
	if err == nil || err.Error() != "no app at HEAD" {
		t.Errorf("got %v", err)
	}
}
