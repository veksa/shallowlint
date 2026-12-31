package main

import (
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/veksa/shallowlint/internal/rules"
)

// copyLeaks copies the fixture with five field leaks, one per type and module that reaches in: `MailChannel.name`
// read by src/jobs/digest and src/mail/label, `RunQueue.items` read by src/report (1 place) and src/sched/policy
// (2), `State.count` written by src/ui/view.
func copyLeaks(t *testing.T) string { return copyFixture(t, "rules/field-leak/fires") }

func check(argv ...string) outcome { return runCLI(append(argv, "--no-cache")...) }

// worseReport is src/report.ts with one more read of RunQueue.items: the src/report leak goes from 1 place to 2.
const worseReport = "import type { RunQueue } from './queue/ring';\n\nexport function show(queue: RunQueue): string {\n  return queue.items.join(', ');\n}\n\nexport const size = (queue: RunQueue): number => queue.items.length;\n"

const plainReport = "import type { RunQueue } from './queue/ring';\n\nexport function show(queue: RunQueue): string {\n  return queue.items.join(', ');\n}\n"

func TestBaselineRecordsThenFailsOnlyOnNewAndWorse(t *testing.T) {
	folder := copyLeaks(t)
	equal(t, "first check", check(folder).code, 1)

	equal(t, "update", check(folder, "--update-baseline").code, 0)
	file := filepath.Join(folder, ".shallowlint-baseline.json")
	equal(t, "baseline", decode(t, readFile(t, file)), map[string]any{
		"shallowlint": float64(1),
		"findings": map[string]any{
			"field-leak:src/mail/channel.ts#MailChannel<-src/jobs/digest": float64(1),
			"field-leak:src/mail/channel.ts#MailChannel<-src/mail/label":  float64(1),
			"field-leak:src/queue/ring.ts#RunQueue<-src/report":           float64(1),
			"field-leak:src/queue/ring.ts#RunQueue<-src/sched/policy":     float64(2),
			"field-leak:src/state/types.ts#State<-src/ui/view":            float64(1),
		},
	})

	known := check(folder)
	equal(t, "known code", known.code, 0)
	equal(t, "known out", known.out, "5 findings no worse than the baseline (--all lists them)\n\nshallowlint: 5 errors (0 new), 0 warnings\n")
	if out := check(folder, "--all").out; !strings.HasPrefix(out, "error[field-leak]: MailChannel.name") {
		t.Errorf("--all:\n%s", out)
	}

	writeFile(t, filepath.Join(folder, "src/report.ts"), worseReport)
	worse := check(folder)
	equal(t, "worse code", worse.code, 1)
	if !strings.Contains(worse.out, "= note: worse than the baseline: 1 → 2") ||
		!strings.Contains(worse.out, "shallowlint: 5 errors (0 new, 1 worse), 0 warnings") {
		t.Errorf("worse:\n%s", worse.out)
	}
	writeFile(t, filepath.Join(folder, "src/report.ts"), plainReport)

	writeFile(t, filepath.Join(folder, "src/ui/view.ts"),
		"import type { State } from '../state/types';\n\nexport const read = (state: State): number => state.count;\n")
	stale := check(folder)
	equal(t, "stale code", stale.code, 0)
	if !strings.Contains(stale.out, "1 baseline key no longer fires:\n  field-leak:src/state/types.ts#State<-src/ui/view") {
		t.Errorf("stale:\n%s", stale.out)
	}

	shrunk := check(folder, "--shrink")
	equal(t, "shrink code", shrunk.code, 0)
	equal(t, "shrink err", shrunk.err, "shallowlint: baseline shrunk: 1 stale key dropped, 0 lowered\n")
	findings, _ := field(decode(t, readFile(t, file)), "findings").(map[string]any)
	var keys []string
	for key := range findings {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	equal(t, "shrunk keys", keys, []string{
		"field-leak:src/mail/channel.ts#MailChannel<-src/jobs/digest",
		"field-leak:src/mail/channel.ts#MailChannel<-src/mail/label",
		"field-leak:src/queue/ring.ts#RunQueue<-src/report",
		"field-leak:src/queue/ring.ts#RunQueue<-src/sched/policy",
	})
}

func TestBrokenBaselineAndClashingOptionsAreRefused(t *testing.T) {
	folder := copyLeaks(t)
	writeFile(t, filepath.Join(folder, ".shallowlint-baseline.json"), `{"findings": {}}`)
	equal(t, "broken baseline", check(folder).code, 2)
	equal(t, "update and shrink", check(folder, "--update-baseline", "--shrink").code, 2)
	equal(t, "base and shrink", check(folder, "--base", "HEAD", "--shrink").code, 2)
	equal(t, "unknown format", check(folder, "--format", "xml").code, 2)
}

func TestBaseComparesWithARevisionAndLeavesNoWorktree(t *testing.T) {
	folder := copyLeaks(t)
	git(t, folder, "init", "--quiet")
	git(t, folder, "add", ".")
	git(t, folder, "commit", "--quiet", "-m", "start")

	equal(t, "unchanged", check(folder, "--base", "HEAD").code, 0)

	writeFile(t, filepath.Join(folder, "src/report.ts"), worseReport)
	worse := check(folder, "--base", "HEAD")
	equal(t, "worse code", worse.code, 1)
	if !strings.Contains(worse.out, "worse than HEAD: 1 → 2") {
		t.Errorf("worse:\n%s", worse.out)
	}

	if lines := strings.Split(strings.TrimSpace(git(t, folder, "worktree", "list")), "\n"); len(lines) != 1 {
		t.Errorf("worktrees %v", lines)
	}
	equal(t, "missing revision", check(folder, "--base", "no-such-rev").err, "no such revision: no-such-rev\n")
}

// Before a push the files may hold what somebody else is in the middle of: the check is of what is pushed, with the
// config and the baseline it brings.
func TestAtChecksARevisionWhateverTheFilesHold(t *testing.T) {
	folder := copyLeaks(t)
	git(t, folder, "init", "--quiet")
	equal(t, "baseline", check(folder, "--update-baseline").code, 0)
	git(t, folder, "add", ".")
	git(t, folder, "commit", "--quiet", "-m", "start")
	clean := check(folder)
	equal(t, "the files as committed", check(folder, "--at", "HEAD"), clean)

	report, baseline := filepath.Join(folder, "src/report.ts"), filepath.Join(folder, ".shallowlint-baseline.json")
	writeFile(t, report, worseReport)
	equal(t, "edited", check(folder).code, 1)
	equal(t, "at HEAD", check(folder, "--at", "HEAD"), clean)
	equal(t, "at HEAD, against HEAD", check(folder, "--at", "HEAD", "--base", "HEAD").code, 0)
	git(t, folder, "commit", "--quiet", "-am", "worse")
	writeFile(t, report, plainReport)
	writeFile(t, baseline, "{")
	equal(t, "mended in the files only", check(folder, "--at", "HEAD").code, 1)

	t.Setenv("SHALLOWLINT_AT", "HEAD~1")
	equal(t, "the variable", check(folder), clean)
	equal(t, "the option goes first", check(folder, "--at", "HEAD").code, 1)
	equal(t, "a baseline is of the files", check(folder, "--shrink").code, 2)
	t.Setenv("SHALLOWLINT_AT", "0123456789012345678901234567890123456789")
	equal(t, "a revision of another repository", check(folder).code, 2)
	equal(t, "no such revision", check(folder, "--at", "no-such-rev"), outcome{2, "", "no such revision: no-such-rev\n"})
	equal(t, "at and shrink", check(folder, "--at", "HEAD", "--shrink").code, 2)
	if lines := strings.Split(strings.TrimSpace(git(t, folder, "worktree", "list")), "\n"); len(lines) != 1 {
		t.Errorf("worktrees %v", lines)
	}
}

// A generated client that git ignores is missing in a checkout. Without its types any member might be called through it, so
// a class with a method of the same name would have one more dead member in the files than in the commit they are of.
func TestARevisionIsCheckedWithTheClientAGeneratorMade(t *testing.T) {
	folder := t.TempDir()
	for name, text := range map[string]string{
		".gitignore":            "node_modules\nclient/\n",
		"package.json":          `{"name": "app", "private": true}`,
		"tsconfig.json":         `{"compilerOptions": {"strict": true, "module": "esnext", "moduleResolution": "bundler"}, "include": ["src"], "exclude": ["src/client"]}`,
		"src/main.ts":           "import { open } from './client';\nimport { Cache } from './cache';\n\nnew Cache().read();\nopen().rows.create();\n",
		"src/cache.ts":          "export class Cache {\n  read() {}\n  create() {}\n  drop() {}\n}\n",
		"src/client/index.d.ts": "import type { Rows } from './rows';\n\nexport declare function open(): { rows: Rows };\n",
		"src/client/rows.d.ts":  "export interface Rows {\n  create(): void;\n}\n",
	} {
		writeFile(t, filepath.Join(folder, name), text)
	}
	if err := os.Mkdir(filepath.Join(folder, "node_modules"), 0o755); err != nil {
		t.Fatal(err)
	}
	git(t, folder, "init", "--quiet")
	git(t, folder, "add", ".")
	git(t, folder, "commit", "--quiet", "-m", "start")

	based := check(folder, "--base", "HEAD", "--all")
	if based.code != 0 || !strings.Contains(based.out, "2 members of Cache are never called: create, drop") || strings.Contains(based.out, "worse") {
		t.Errorf("nothing changed, but\n%s", based.out)
	}
	equal(t, "baseline", check(folder, "--update-baseline").code, 0)
	git(t, folder, "add", ".")
	git(t, folder, "commit", "--quiet", "-m", "baseline")
	clean := check(folder)
	writeFile(t, filepath.Join(folder, "src/main.ts"), "export const other = 1;\n")
	equal(t, "the commit, whatever the files hold", check(folder, "--at", "HEAD"), clean)
}

func TestARevisionIsCheckedThoughTheConfigLeadsOutOfTheRepository(t *testing.T) {
	folder := filepath.Join(t.TempDir(), "app")
	for name, text := range map[string]string{
		"tsconfig.json":       `{"compilerOptions": {"strict": true}, "include": ["src", "../kit"]}`,
		"src/main.ts":         "import type { Shape } from '../../kit';\n\nconst area = (shape: Shape) => shape.size;\narea({ size: 1 });\n",
		"../kit/index.d.ts":   "export interface Shape {\n  size: number;\n}\n",
		"../kit/globals.d.ts": "declare const stage: string;\n",
		"node_modules/.keep":  "",
		".gitignore":          "node_modules\n",
	} {
		writeFile(t, filepath.Join(folder, name), text)
	}
	git(t, folder, "init", "--quiet")
	git(t, folder, "add", ".")
	git(t, folder, "commit", "--quiet", "-m", "start")
	clean := outcome{0, "shallowlint: clean\n", ""}
	equal(t, "as it is", check(folder), clean)
	equal(t, "against HEAD", check(folder, "--base", "HEAD"), clean)
	writeFile(t, filepath.Join(folder, "src/main.ts"), "export const other = 1;\n")
	equal(t, "at HEAD", check(folder, "--at", "HEAD"), clean)
}

func TestSarifBaselineStatesAndGithubAnnotationsForNewFindingsOnly(t *testing.T) {
	folder := copyLeaks(t)
	check(folder, "--update-baseline")
	writeFile(t, filepath.Join(folder, "src/report.ts"), worseReport)

	results, _ := field(decode(t, check(folder, "--format", "sarif").out), "runs", 0, "results").([]any)
	var states [][2]any
	for _, result := range results {
		states = append(states, [2]any{field(result, "partialFingerprints", "shallowlintKey"), field(result, "baselineState")})
	}
	equal(t, "sarif", states, [][2]any{
		{"field-leak:src/mail/channel.ts#MailChannel<-src/jobs/digest", "unchanged"},
		{"field-leak:src/mail/channel.ts#MailChannel<-src/mail/label", "unchanged"},
		{"field-leak:src/queue/ring.ts#RunQueue<-src/report", "updated"},
		{"field-leak:src/queue/ring.ts#RunQueue<-src/sched/policy", "unchanged"},
		{"field-leak:src/state/types.ts#State<-src/ui/view", "unchanged"},
	})

	github := strings.Split(check(folder, "--format", "github").out, "\n")
	annotation := regexp.MustCompile(`^::error file=src/queue/ring\.ts,line=\d+,col=\d+,title=shallowlint field-leak::RunQueue\.items`)
	if len(github) < 2 || !annotation.MatchString(github[0]) {
		t.Fatalf("github:\n%s", strings.Join(github, "\n"))
	}
	equal(t, "github summary", github[1], "shallowlint: 5 errors (0 new, 1 worse), 0 warnings")

	json := decode(t, check(folder, "--json").out)
	equal(t, "json baseline", field(json, "baseline"), ".shallowlint-baseline.json")
	var statuses []any
	for _, judged := range field(json, "findings").([]any) {
		statuses = append(statuses, field(judged, "status"))
	}
	equal(t, "json statuses", statuses, []any{"known", "known", "worse", "known", "known"})
}

func TestConfigOptionReadsTheConfigFromAnotherFile(t *testing.T) {
	root := fixture(t, filepath.Join("rules", "layers", "fires"))
	other := filepath.Join(t.TempDir(), "layers.json")
	if err := os.WriteFile(other, []byte(`{"rules": {"layers": {"order": [{"name": "ui", "paths": ["**/ui/"]}]}}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if own := check(root); !strings.Contains(own.out+own.err, "[layers]") {
		t.Fatalf("the fixture's own config: %+v", own)
	}
	// One layer: nothing sits below another, so the fixture's own upward uses are gone.
	result := check(root, "--config", other)
	if strings.Contains(result.err, "[layers]") || strings.Contains(result.out, "[layers]") {
		t.Errorf("layers from the root's config: %+v", result)
	}
	if missing := check(root, "--config", filepath.Join(t.TempDir(), "none.json")); missing.code != 2 || !strings.Contains(missing.err, "config error: none.json: no such file") {
		t.Errorf("missing: %+v", missing)
	}
}

func TestFilesTheConfigNamesAsTestsAreNoCallers(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "pyproject.toml"), "[project]\nname = \"demo\"\n")
	writeFile(t, filepath.Join(root, "demo", "__init__.py"), "")
	writeFile(t, filepath.Join(root, "demo", "pool.py"), "LIMIT = 1\nlimit = 1\n\n\ndef main():\n    return limit\n")
	writeFile(t, filepath.Join(root, "demo", "pool_self_check.py"), "from demo import pool\n\n\ndef check():\n    pool.limit = 2\n    pool.main()\n")
	const rule = "[shared-mutable-state]"
	if got := check(root); got.code != 1 || !strings.Contains(got.out+got.err, rule) {
		t.Fatalf("with no config: %+v", got)
	}
	writeFile(t, filepath.Join(root, "shallowlint.config.json"), `{"tests": ["demo/*_self_check.py", "gone/**"]}`)
	got := check(root)
	if strings.Contains(got.out+got.err, rule) {
		t.Errorf("a test changes state as it likes: %+v", got)
	}
	if !strings.Contains(got.err, `config warning: tests "gone/**" matches no file`) {
		t.Errorf("no warning for a glob that matches nothing: %+v", got)
	}
}

func TestALanguageThatCannotBeReadStopsTheCheckAndKeepsTheBaseline(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the fake frontend is a shell script")
	}
	folder := copyLeaks(t)
	equal(t, "update", check(folder, "--update-baseline").code, 0)
	file := filepath.Join(folder, ".shallowlint-baseline.json")
	before := readFile(t, file)

	writeFile(t, filepath.Join(folder, "Cargo.toml"), "[package]\n")
	writeFile(t, filepath.Join(folder, "lib.rs"), "fn a() {}\n")
	frontend := filepath.Join(t.TempDir(), "frontend")
	writeFile(t, frontend, "#!/bin/sh\necho broken >&2\nexit 3\n")
	if err := os.Chmod(frontend, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SHALLOWLINT_RUST", frontend)
	for _, action := range [][]string{nil, {"--shrink"}, {"--update-baseline"}} {
		result := check(append([]string{folder}, action...)...)
		equal(t, "code", result.code, 2)
		if !strings.Contains(result.err, "error: rust: could not read 1 Cargo package: the frontend failed (exit status 3): broken") {
			t.Errorf("%v: %s", action, result.err)
		}
	}
	equal(t, "baseline", readFile(t, file), before)
}

// A baseline names the code and the documents that have findings, and that is no use of them: a finding would go once it
// is recorded, and be new again once it is dropped.
func TestRecordingWhatIsFoundChangesNothingOfIt(t *testing.T) {
	for _, rule := range rules.RULES {
		t.Run(string(rule), func(t *testing.T) {
			folder := copyFixture(t, "rules/"+string(rule)+"/fires")
			git(t, folder, "init", "--quiet")
			equal(t, "update", check(folder, "--update-baseline").code, 0)
			result := check(folder)
			equal(t, "code", result.code, 0)
			if !strings.Contains(result.out, "no worse than the baseline") || strings.Contains(result.out, "no longer fire") {
				t.Error(result.out)
			}
		})
	}
}

// A baseline is written where every frontend is installed, and CI may lack one: Swift's runs on a Mac only.
func TestABaselineHoldsWhereAFrontendIsMissing(t *testing.T) {
	folder := copyLeaks(t)
	equal(t, "update", check(folder, "--update-baseline").code, 0)
	file := filepath.Join(folder, ".shallowlint-baseline.json")
	recorded := strings.Replace(readFile(t, file), "{\n    \"", "{\n    \"duplicate-code:core/src/lib.rs+core/src/wire.rs\": 90,\n    \"", 1)
	writeFile(t, file, recorded)

	t.Setenv("SHALLOWLINT_RUST", "")
	t.Setenv("PATH", "")
	writeFile(t, filepath.Join(folder, "core/Cargo.toml"), "[package]\n")
	total := "fn total(items: &[Item]) -> i64 {\n    let mut sum = 0;\n" + strings.Repeat("    sum += item.price * item.count - discount(item, sum);\n", 5) + "    sum\n}\n"
	for _, name := range []string{"lib", "wire", "other"} {
		writeFile(t, filepath.Join(folder, "core/src", name+".rs"), total)
	}
	result := check(folder)
	equal(t, "code", result.code, 0)
	equal(t, "out", result.out, "5 findings no worse than the baseline (--all lists them)\n\nshallowlint: 5 errors (0 new), 0 warnings\n")
	if !strings.Contains(result.err, "warning: rust: skipped 1 Cargo package: install @veksa/shallowlint-rust") {
		t.Errorf("err: %s", result.err)
	}
	for _, action := range []string{"--shrink", "--update-baseline"} {
		equal(t, action, check(folder, action).code, 0)
		equal(t, "baseline after "+action, readFile(t, file), recorded)
	}
}

// Without the types of a package a call on what it returns may be of any member of the name. The baseline of a checkout
// where the packages are installed is not cut down in one where they are not.
func TestABaselineHoldsWherePackagesAreNotInstalled(t *testing.T) {
	folder := t.TempDir()
	for name, text := range map[string]string{
		"package.json":                   `{"private": true, "dependencies": {"rows": "1.0.0"}}`,
		"tsconfig.json":                  `{"compilerOptions": {"strict": true, "module": "esnext", "moduleResolution": "bundler"}, "include": ["src"]}`,
		"src/main.ts":                    "import { open } from 'rows';\nimport { Cache } from './cache';\n\nnew Cache().read();\nopen().create();\n",
		"src/cache.ts":                   "export class Cache {\n  read() {}\n  create() {}\n  drop() {}\n}\n",
		"node_modules/rows/package.json": `{"name": "rows", "types": "index.d.ts"}`,
		"node_modules/rows/index.d.ts":   "export declare function open(): { create(): void };\n",
	} {
		writeFile(t, filepath.Join(folder, name), text)
	}
	recorded := check(folder, "--update-baseline", "--all")
	if recorded.code != 0 || strings.Contains(recorded.err, "warning") || !strings.Contains(recorded.out, "2 members of Cache are never called: create, drop") {
		t.Fatalf("installed: %+v", recorded)
	}
	file := filepath.Join(folder, ".shallowlint-baseline.json")
	baseline := readFile(t, file)
	if err := os.RemoveAll(filepath.Join(folder, "node_modules")); err != nil {
		t.Fatal(err)
	}
	for _, action := range []string{"--all", "--shrink", "--update-baseline"} {
		got := check(folder, action)
		if !strings.HasPrefix(got.err, "warning: typescript: packages the code imports are not installed (rows in the root): install them") {
			t.Errorf("%s told %q", action, got.err)
		}
		equal(t, action+" code", got.code, 0)
		equal(t, "baseline after "+action, readFile(t, file), baseline)
	}
}

// The same for a Go module that is not downloaded: any exported method of a value it is given may be called.
func TestABaselineHoldsWhereGoModulesAreNotDownloaded(t *testing.T) {
	root := t.TempDir()
	folder, lib := filepath.Join(root, "app"), filepath.Join(root, "lib")
	for name, text := range map[string]string{
		"go.mod":        "module example.com/app\n\ngo 1.22\n\nrequire example.com/lib v1.0.0\n\nreplace example.com/lib => ../lib\n",
		"main.go":       "package main\n\nimport \"example.com/lib\"\n\ntype row struct{}\n\nfunc (row) Encode() {}\nfunc (row) Drop()   {}\n\nfunc main() { lib.Serve(row{}) }\n",
		"../lib/go.mod": "module example.com/lib\n\ngo 1.22\n",
		"../lib/lib.go": "package lib\n\ntype Encoder interface{ Encode() }\n\nfunc Serve(Encoder) {}\n",
	} {
		writeFile(t, filepath.Join(folder, name), text)
	}
	recorded := check(folder, "--update-baseline", "--all")
	if recorded.code != 0 || strings.Contains(recorded.err, "warning") || !strings.Contains(recorded.out, "row.Drop is never called") {
		t.Fatalf("downloaded: %+v", recorded)
	}
	file := filepath.Join(folder, ".shallowlint-baseline.json")
	baseline := readFile(t, file)
	if err := os.RemoveAll(lib); err != nil {
		t.Fatal(err)
	}
	got := check(folder, "--shrink")
	equal(t, "code", got.code, 0)
	if !strings.HasPrefix(got.err, "warning: go: packages the code imports are not on disk (example.com/lib in the root): run go mod download") {
		t.Errorf("told %q", got.err)
	}
	equal(t, "baseline", readFile(t, file), baseline)
	equal(t, "nothing to fix", strings.Contains(got.out, "no longer"), false)
}

// git gives its hooks the index of the commit being made: checking the revision out must not write over it.
func TestBaseInAPreCommitHookLeavesTheCommitAlone(t *testing.T) {
	folder := copyFixture(t, "rules/field-leak/fires")
	git(t, folder, "init", "--quiet")
	git(t, folder, "add", ".")
	git(t, folder, "commit", "--quiet", "-m", "start")
	for _, step := range []struct {
		name, index string
	}{{"commit", ".git/index"}, {"commit -a", filepath.Join(folder, ".git", "index.lock")}} {
		writeFile(t, filepath.Join(folder, "src/added.ts"), "export const added = '"+step.name+"';\n")
		git(t, folder, "add", ".")
		staged := git(t, folder, "write-tree")
		if step.index != ".git/index" {
			writeFile(t, step.index, readFile(t, filepath.Join(folder, ".git", "index")))
		}
		t.Setenv("GIT_INDEX_FILE", step.index)
		result := runCLI("check", "--no-cache", "--base", "HEAD", folder)
		if result.code != 0 || !strings.Contains(result.out, "(0 new)") {
			t.Errorf("%s: code %d, %q, %q", step.name, result.code, result.out, result.err)
		}
		equal(t, step.name+": what the commit takes", git(t, folder, "write-tree"), staged)
		os.Unsetenv("GIT_INDEX_FILE")
	}
}

func TestAWarningFailsTheCheckOnceThereIsSomethingToCompareWith(t *testing.T) {
	folder := copyFixture(t, "rules/unused-option/fires")
	git(t, folder, "init", "--quiet")
	git(t, folder, "add", ".")
	git(t, folder, "commit", "--quiet", "-m", "start")
	if first := check(folder); first.code != 0 || !strings.Contains(first.out, "shallowlint: 0 errors, ") {
		t.Fatalf("with no baseline: code %d, %q", first.code, first.out)
	}
	equal(t, "record", check(folder, "--update-baseline").code, 0)
	equal(t, "recorded", check(folder).code, 0)

	main := filepath.Join(folder, "src/main.ts")
	writeFile(t, main, readFile(t, main)+"import { greet } from './greet';\nconsole.log(greet('a'));\n")
	writeFile(t, filepath.Join(folder, "src/greet.ts"),
		"export function greet(name: string, loud = false): string {\n  return loud ? name.toUpperCase() : name;\n}\n")
	for _, against := range [][]string{nil, {"--base", "HEAD"}} {
		result := check(append([]string{folder}, against...)...)
		if result.code != 1 || !strings.Contains(result.out, "warning[unused-option]") || !strings.Contains(result.out, "(1 new)") {
			t.Errorf("%v: code %d, %q", against, result.code, result.out)
		}
	}
}

// Each language has a file cut off in the middle of an edit, TypeScript also one whose rest is a single string to the
// parser. What only they use is in use, what nothing uses is still reported, and nothing in them is.
func TestAFileThatDoesNotParseIsNamedAndWhatItUsesIsInUse(t *testing.T) {
	folder := copyFixture(t, "unparsed")
	result := check(folder, "--format", "json")
	equal(t, "code", result.code, 0)
	equal(t, "stderr", strings.Split(strings.TrimSpace(result.err), "\n"), []string{
		"warning: web/src/panel.ts:16:1 does not parse, so nothing in it is checked: Unterminated template literal.",
		"warning: web/src/routes.ts:11:5 does not parse, so nothing in it is checked: ',' expected.",
		"warning: server/routes.go:7:27 does not parse, so nothing in it is checked: missing ',' in parameter list",
		"warning: jobs/main.py:9:21 does not parse, so nothing in it is checked: expected \")\"",
	})
	findings, _ := field(decode(t, result.out), "findings").([]any)
	var keys []string
	for _, finding := range findings {
		keys = append(keys, field(finding, "key").(string))
	}
	slices.Sort(keys)
	equal(t, "keys", keys, []string{
		"dead-export:jobs/names.py#nobody",
		"dead-export:server/internal/store/store.go#Nobody",
		"dead-export:web/src/names.ts#nobody",
		"dead-handler:web/src/actions.ts#opened",
		"dead-member:server/internal/store/store.go#Store",
		"dead-member:web/src/store.ts#Store",
		"unused-option:web/src/text.ts#trim",
		"write-only-state:web/src/store.ts#Store",
	})
	for _, name := range []string{"Store.Forget is never called", "Store.forget is never called", "Store.misses is written"} {
		if !strings.Contains(result.out, name) {
			t.Errorf("no %q in\n%s", name, result.out)
		}
	}
}

// The import being typed may be the one that uses a package the package.json already names.
func TestWhatAPackageWithAFileThatDoesNotParseInstallsIsNotCalledUnused(t *testing.T) {
	folder := copyFixture(t, "rules/unused-dependency/fires")
	reported := func() []string {
		var keys []string
		for _, line := range strings.Split(check(folder).out, "\n") {
			if _, key, ok := strings.Cut(line, "= key: unused-dependency:"); ok {
				keys = append(keys, key)
			}
		}
		return keys
	}
	equal(t, "whole", reported(), []string{"packages/log", "packages/queue"})
	file := filepath.Join(folder, "packages/queue/src/index.ts")
	writeFile(t, file, "import {log} from\n"+readFile(t, file))
	equal(t, "half-typed", reported(), []string{"packages/log"})
}

func TestABaselineIsNotWrittenWhileAFileDoesNotParse(t *testing.T) {
	folder := copyLeaks(t)
	equal(t, "update", check(folder, "--update-baseline").code, 0)
	file := filepath.Join(folder, ".shallowlint-baseline.json")
	before := readFile(t, file)
	ring := filepath.Join(folder, "src/queue/ring.ts")
	writeFile(t, ring, readFile(t, ring)+"export function half( {\n")
	equal(t, "check", check(folder).code, 0)
	for _, action := range []string{"--shrink", "--update-baseline"} {
		result := check(folder, action)
		equal(t, action, result.code, 2)
		if !strings.Contains(result.err, "warning: src/queue/ring.ts:") || !strings.Contains(result.err, "error: the baseline stays as it is") {
			t.Errorf("%s: %s", action, result.err)
		}
	}
	equal(t, "baseline", readFile(t, file), before)
}
