package build_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"github.com/veksa/shallowlint/internal/build"
	"github.com/veksa/shallowlint/internal/model"
)

// copyFixture copies a fixture into a temporary folder with an empty node_modules, where the cache lives.
func copyFixture(t *testing.T, name string) string {
	t.Helper()
	root := filepath.Join(t.TempDir(), name)
	if err := os.CopyFS(root, os.DirFS(fixture(t, name))); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(root, "node_modules"), 0o755); err != nil {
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
