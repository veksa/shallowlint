package build_test

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/veksa/shallowlint/internal/build"
	"github.com/veksa/shallowlint/internal/model"
)

// copyFixture copies a fixture into a temporary folder with a node_modules, where the cache lives.
func copyFixture(t *testing.T, name string) string {
	t.Helper()
	root := filepath.Join(t.TempDir(), name)
	if err := os.CopyFS(root, os.DirFS(fixture(t, name))); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "node_modules"), 0o755); err != nil {
		t.Fatal(err)
	}
	return root
}

// canon is the model with the rows of every list sorted: their order is not part of the model's meaning.
func canon(t *testing.T, m *model.Model) map[string]any {
	t.Helper()
	data, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		t.Fatal(err)
	}
	result := map[string]any{}
	for key, raw := range fields {
		var rows []json.RawMessage
		if json.Unmarshal(raw, &rows) != nil {
			result[key] = string(raw)
			continue
		}
		texts := []string{}
		for _, row := range rows {
			texts = append(texts, string(row))
		}
		slices.Sort(texts)
		result[key] = texts
	}
	return result
}

func appendTo(t *testing.T, file, text string) {
	t.Helper()
	handle, err := os.OpenFile(file, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer handle.Close()
	if _, err := handle.WriteString(text); err != nil {
		t.Fatal(err)
	}
}

func writeFile(t *testing.T, file, text string) {
	t.Helper()
	if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestCacheServesAnUnchangedRepositoryAndRebuildsAfterAnEdit(t *testing.T) {
	root := copyFixture(t, "basic")
	load := func() build.Cached { return build.Load(discoverAt(t, root), version, "", true) }

	first := load()
	if first.FromCache {
		t.Error("the first load came from the cache")
	}
	second := load()
	if !second.FromCache {
		t.Error("the second load did not come from the cache")
	}
	if !reflect.DeepEqual(second.Model, first.Model) {
		t.Error("the cached model differs from the built one")
	}

	appendTo(t, filepath.Join(root, "src/report.ts"), "\nexport const extra = 1;\n")
	third := load()
	if third.FromCache {
		t.Error("the load after an edit came from the cache")
	}
	if !slices.ContainsFunc(third.Model.Items, func(item model.Item) bool { return item.Name == "extra" }) {
		t.Error("the new export is missing")
	}

	if build.Load(discoverAt(t, root), version, "", false).FromCache {
		t.Error("a load with the cache off came from the cache")
	}
}

// What a build writes down is read back as it was, whatever the code: the fixtures of the rules have some of everything.
func TestTheCacheKeepsAllThatABuildFinds(t *testing.T) {
	folders, err := filepath.Glob(filepath.Join(fixture(t, "rules"), "*", "*"))
	if err != nil || len(folders) < 50 {
		t.Fatalf("%d fixtures, %v", len(folders), err)
	}
	for _, folder := range folders {
		name, err := filepath.Rel(fixture(t, ""), folder)
		if err != nil {
			t.Fatal(err)
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			root := copyFixture(t, name)
			if len(discoverAt(t, root).Projects) == 0 {
				t.Skip("no TypeScript")
			}
			built, cached := build.Load(discoverAt(t, root), version, "", true), build.Load(discoverAt(t, root), version, "", true)
			if !cached.FromCache {
				t.Error("the second load did not come from the cache")
			}
			if got, want := canon(t, cached.Model), canon(t, built.Model); !reflect.DeepEqual(got, want) {
				t.Errorf("the cached model differs from the built one:\n got %v\nwant %v", got, want)
			}
		})
	}
}

func TestCacheAsksOnlyAboutWhatAnEditCanReachAndBuildsWhatAFreshBuildWould(t *testing.T) {
	root := copyFixture(t, "basic")
	file := func(relative string) string { return filepath.Join(root, relative) }
	step := func(edit func()) int {
		t.Helper()
		edit()
		cached := build.Load(discoverAt(t, root), version, "", true)
		fresh := build.Build(discoverAt(t, root), version, nil).Model
		if got, want := canon(t, cached.Model), canon(t, fresh); !reflect.DeepEqual(got, want) {
			t.Errorf("the cached model differs from a fresh build:\n got %v\nwant %v", got, want)
		}
		return cached.Resolved
	}

	step(func() {})
	if resolved := step(func() {}); resolved != 0 {
		t.Errorf("no edit: %d resolved", resolved)
	}
	// `banner` is read by `report`, and `report` by `policy`; the queue does not see it.
	if resolved := step(func() { appendTo(t, file("src/proto/banner.ts"), "export const prompt = '$';\n") }); resolved != 3 {
		t.Errorf("banner edit: %d resolved, want 3", resolved)
	}

	policy, err := os.ReadFile(file("src/sched/policy.ts"))
	if err != nil {
		t.Fatal(err)
	}
	step(func() {
		writeFile(t, file("src/sched/policy.ts"), "import { rank } from './rank';\n"+string(policy)+"\nexport const first = rank;\n")
	})
	// A new file that an unresolved import was waiting for: that import now resolves.
	if added := step(func() { writeFile(t, file("src/sched/rank.ts"), "export const rank = 1;\n") }); added >= 5 {
		t.Errorf("added file: %d resolved, want fewer than 5", added)
	}
	if removed := step(func() {
		if err := os.Remove(file("src/sched/rank.ts")); err != nil {
			t.Fatal(err)
		}
	}); removed >= 5 {
		t.Errorf("removed file: %d resolved, want fewer than 5", removed)
	}

	// A script declares global names: every program has it, so all seven owned files are asked again.
	step(func() { writeFile(t, file("src/env.ts"), "declare const stage: string;\n") })
	if resolved := step(func() { writeFile(t, file("src/env.ts"), "declare const stage: number;\n") }); resolved != 7 {
		t.Errorf("global script edit: %d resolved, want 7", resolved)
	}
}

// What git ignores is not among the files of a build, yet names mean something through it: what a generator made, and
// the packages installed.
func TestCacheNoticesWhatAppearsAndChangesOutsideGit(t *testing.T) {
	root := filepath.Join(t.TempDir(), "app")
	write := func(name, text string) func() {
		return func() {
			t.Helper()
			if err := os.MkdirAll(filepath.Dir(filepath.Join(root, name)), 0o755); err != nil {
				t.Fatal(err)
			}
			writeFile(t, filepath.Join(root, name), text)
		}
	}
	for name, text := range map[string]string{
		".gitignore":         "node_modules/\nclient/\n",
		"package.json":       `{"name": "app", "private": true, "workspaces": ["site"]}`,
		"site/package.json":  `{"name": "site", "private": true}`,
		"site/tsconfig.json": `{"compilerOptions": {"strict": true, "module": "esnext", "moduleResolution": "bundler", "paths": {"@db/*": ["./gen/client/*"]}}, "include": ["src"], "exclude": ["src/client"]}`,
		"site/src/main.ts":   "import { Cache } from './cache';\nimport { open } from './client';\nimport { close } from '@db/close';\nimport { mark } from 'marks';\n\nnew Cache().read();\nopen().rows.create();\nclose().drop();\nmark().check();\n",
		"site/src/cache.ts":  "export class Cache {\n  read() {}\n  create() {}\n  drop() {}\n  check() {}\n}\n",
		"site/src/other.ts":  "export const other = 1;\n",
		"node_modules/.keep": "",
	} {
		write(name, text)()
	}
	if output, err := exec.Command("git", "-C", root, "init", "--quiet").CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, output)
	}
	load := func() build.Cached { return build.Load(discoverAt(t, root), version, "", true) }
	load()
	for _, step := range []struct {
		name     string
		edit     func()
		resolved int
	}{
		{"nothing", func() {}, 0},
		{"the client is made", write("site/src/client/index.d.ts", "export { open } from './rows';\n"), 1},
		{"with the file it imports", write("site/src/client/rows.d.ts", "export declare function open(): { rows: { create(): void } };\n"), 1},
		{"nothing more", func() {}, 0},
		{"that file changes", write("site/src/client/rows.d.ts", "import type { Cache } from '../cache';\n\nexport declare function open(): { rows: Cache };\n"), 1},
		{"a file nobody imports", write("site/src/client/own.d.ts", "export declare function open(): { rows: { create(): void } };\n"), 0},
		{"a manifest leads to it", write("site/src/client/package.json", `{"types": "./own.d.ts"}`), 1},
		{"one under an alias is made", write("site/gen/client/close.d.ts", "export declare function close(): { drop(): void };\n"), 1},
		{"a package is installed", write("site/node_modules/marks/index.d.ts", "export declare function mark(): { check(): void };\n"), 3},
		{"another version of it", func() {
			write("site/node_modules/marks/index.d.ts", "export declare function mark(): any;\n")()
			write("site/node_modules/.package-lock.json", `{"packages": {"node_modules/marks": {"version": "2.0.0"}}}`)()
		}, 3},
		{"the client is gone", func() {
			if err := os.RemoveAll(filepath.Join(root, "site/src/client")); err != nil {
				t.Fatal(err)
			}
		}, 1},
	} {
		step.edit()
		cached := load()
		fresh := build.Build(discoverAt(t, root), version, nil).Model
		if got, want := canon(t, cached.Model), canon(t, fresh); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: the cached model differs from a fresh build:\n got %v\nwant %v", step.name, got, want)
		}
		if cached.Resolved != step.resolved {
			t.Errorf("%s: %d resolved, want %d", step.name, cached.Resolved, step.resolved)
		}
	}
}

func TestCacheFindsAReadOffAnyOfANameAMemberGetsLater(t *testing.T) {
	root := copyFixture(t, "basic")
	writeFile(t, filepath.Join(root, "src/catcher.ts"),
		"export function report(error: unknown): string {\n  return (error as any).toError();\n}\n")
	if first := build.Load(discoverAt(t, root), version, "", true); len(first.Model.UnresolvedNames) != 0 {
		t.Fatalf("no member is named toError yet, but the model has %v", first.Model.UnresolvedNames)
	}
	// A member of that name added in another file, which catcher.ts does not import: catcher.ts itself is unchanged.
	writeFile(t, filepath.Join(root, "src/failure.ts"),
		"export class Failure {\n  toError(): string {\n    return 'failure';\n  }\n}\n")
	cached := build.Load(discoverAt(t, root), version, "", true)
	fresh := build.Build(discoverAt(t, root), version, nil).Model
	if want := []string{"src/catcher.ts: toError"}; !slices.Equal(fresh.UnresolvedNames, want) {
		t.Fatalf("a fresh build has %v, want %v", fresh.UnresolvedNames, want)
	}
	if !slices.Equal(cached.Model.UnresolvedNames, fresh.UnresolvedNames) {
		t.Errorf("the cached build has %v, a fresh one %v", cached.Model.UnresolvedNames, fresh.UnresolvedNames)
	}
}

// A TypeScript file's `require('./lazy')` is a call like any other to the compiler: it does not load the module, so a
// build that asks about that file alone has to.
func TestCacheFollowsARequire(t *testing.T) {
	root := copyFixture(t, "rules/dead-export/clean")
	lazy := filepath.Join(root, "src/lazy.ts")
	text, err := os.ReadFile(lazy)
	if err != nil {
		t.Fatal(err)
	}
	build.Load(discoverAt(t, root), version, "", true)
	for _, step := range []struct {
		name string
		edit func()
	}{
		{"the file that requires", func() { appendTo(t, filepath.Join(root, "src/render.ts"), "\n// Edited.\n") }},
		{"the module it requires", func() { appendTo(t, lazy, "\nexport const other = 1;\n") }},
		{"a name it reads is gone", func() {
			writeFile(t, lazy, strings.ReplaceAll(string(text), "lazyFrame", "lazyBorder"))
		}},
		{"and is back", func() { writeFile(t, lazy, string(text)) }},
		{"the module is gone", func() {
			if err := os.Remove(lazy); err != nil {
				t.Fatal(err)
			}
		}},
		{"the module is back", func() { writeFile(t, lazy, string(text)) }},
	} {
		step.edit()
		cached := build.Load(discoverAt(t, root), version, "", true)
		fresh := build.Build(discoverAt(t, root), version, nil).Model
		if got, want := canon(t, cached.Model), canon(t, fresh); !reflect.DeepEqual(got, want) {
			for key := range want {
				if !reflect.DeepEqual(got[key], want[key]) {
					t.Errorf("%s: %s of the cached model\n got %v\nwant %v", step.name, key, got[key], want[key])
				}
			}
		}
	}
}

func TestCacheFollowsWhatAGeneratedFileUses(t *testing.T) {
	root := copyFixture(t, "rules/dead-export/generated")
	uses := func(m *model.Model, name string) bool {
		return slices.ContainsFunc(m.Items, func(item model.Item) bool {
			return item.Name == name && slices.ContainsFunc(m.LeftOutUses, func(use model.LeftOutUse) bool { return use.Target == item.Key })
		})
	}
	first := build.Load(discoverAt(t, root), version, "", true)
	if !uses(first.Model, "request") || uses(first.Model, "upload") {
		t.Fatalf("the generated files use %+v", first.Model.LeftOutUses)
	}
	if again := build.Load(discoverAt(t, root), version, "", true); again.Resolved != 0 || !reflect.DeepEqual(canon(t, again.Model), canon(t, first.Model)) {
		t.Errorf("no edit: %d resolved, uses %+v", again.Resolved, again.Model.LeftOutUses)
	}
	writeFile(t, filepath.Join(root, "src/api.generated.ts"), "import { upload } from './http';\n\nexport const loadUser = (id: string) => upload('/users/', id);\n")
	changed := build.Load(discoverAt(t, root), version, "", true)
	// The client and what imports it.
	if uses(changed.Model, "request") || !uses(changed.Model, "upload") || changed.Resolved != 2 {
		t.Errorf("after an edit: %d resolved, uses %+v", changed.Resolved, changed.Model.LeftOutUses)
	}
}

// TestFactsOfAnotherSchemaAreReadAgain: a state written under another schema — what a file's facts hold changed with
// the same package version — gives no facts to reuse, even for files whose text is the same.
func TestFactsOfAnotherSchemaAreReadAgain(t *testing.T) {
	workspace := discoverAt(t, fixture(t, "basic"))
	first := build.Build(workspace, version, nil)
	stale := *first.State
	stale.Schema--
	stale.Files = map[string]build.FileRecord{}
	for file, record := range first.State.Files {
		record.Facts.Items = nil
		stale.Files[file] = record
	}
	again := build.Build(workspace, version, &stale)
	if len(again.Model.Items) != len(first.Model.Items) {
		t.Errorf("items: %d, want %d", len(again.Model.Items), len(first.Model.Items))
	}
}

func TestAnotherEditionOfOneVersionStartsAfresh(t *testing.T) {
	root := copyFixture(t, "basic")
	load := func(edition string) bool { return build.Load(discoverAt(t, root), version, edition, true).FromCache }
	for _, step := range []struct {
		edition string
		cached  bool
	}{{"", false}, {"", true}, {"+source", false}, {"+source", true}, {"", false}} {
		if got := load(step.edition); got != step.cached {
			t.Errorf("edition %q: from cache %v, want %v", step.edition, got, step.cached)
		}
	}
}
