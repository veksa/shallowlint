package rules_test

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"github.com/veksa/shallowlint/internal/build"
	"github.com/veksa/shallowlint/internal/clones"
	"github.com/veksa/shallowlint/internal/discover"
	"github.com/veksa/shallowlint/internal/docs"
	"github.com/veksa/shallowlint/internal/entries"
	"github.com/veksa/shallowlint/internal/model"
	"github.com/veksa/shallowlint/internal/rules"
)

// built is the model the build makes of test/fixtures/rules/<path>, with its entries, as a check reads them.
func built(t *testing.T, path string) *model.Model {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", "..", "test", "fixtures", "rules", path))
	if err != nil {
		t.Fatal(err)
	}
	return builtAt(t, root)
}

func builtAt(t *testing.T, root string) *model.Model {
	t.Helper()
	workspace, err := discover.Discover(root, discover.Options{})
	if err != nil {
		t.Fatal(err)
	}
	m := build.Build(workspace, "0.0.0-test", nil).Model
	m.Entries = entries.Scan(workspace.Files.Root, workspace.Files.Files, m.Projects)
	m.Scanned = clones.Scan(workspace.Files.Root, m)
	m.PackageRoots = workspace.PackageRoots(m.Imports)
	m.Manifests = workspace.Manifests
	m.Docs = docs.Scan(docs.Repository{Root: workspace.Files.Root, Files: workspace.Files.Files})
	return m
}

func checkBuilt(t *testing.T, path string) []rules.Finding {
	t.Helper()
	return rules.Run(built(t, path), fixtureConfig(t, filepath.Join("..", "..", "test", "fixtures", "rules", path)))
}

func TestRulesOnBuiltFixtures(t *testing.T) {
	expected := snapshots(t)
	for _, rule := range rules.RULES {
		t.Run(string(rule), func(t *testing.T) {
			var findings []rules.Finding
			for _, finding := range checkBuilt(t, string(rule)+"/fires") {
				if finding.Rule == rule {
					findings = append(findings, finding)
				}
			}
			if len(findings) == 0 {
				t.Fatal("no findings")
			}
			matches(t, expected, string(rule)+" > fires where it should, with a stable message", formatted(findings))
			if clean := checkBuilt(t, string(rule)+"/clean"); len(clean) != 0 {
				t.Errorf("clean fixture has findings: %+v", clean)
			}
		})
	}

	t.Run("module cycle keys and hidden cycles", func(t *testing.T) {
		var got [][3]any
		for _, finding := range checkBuilt(t, "module-cycle/fires") {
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
	})

	// The path of a route may have a plus in it, as the key of a cycle has between its modules.
	t.Run("a cycle in a folder named with a plus is not a tangle too", func(t *testing.T) {
		var got []string
		for _, finding := range checkBuilt(t, "module-cycle/plus") {
			if finding.Rule == rules.ModuleCycle || finding.Rule == rules.Tangle {
				got = append(got, finding.Key)
			}
		}
		if want := []string{"module-cycle:src/routes/+shop+src/routes/+shop/cart"}; !reflect.DeepEqual(got, want) {
			t.Errorf("got %v, want %v", got, want)
		}
	})

	t.Run("a list of values kept twice is one finding", func(t *testing.T) {
		got := map[string]string{}
		for _, finding := range checkBuilt(t, "twin-constant/lists") {
			got[finding.Key] = fmt.Sprintf("%s (%d)", finding.Message, finding.Metric)
		}
		want := map[string]string{
			"twin-constant:src/events+src/legacy": "2 values are written both in src/events and in src/legacy (2)",
			"twin-constant:src/events+src/worker": `the value of RETRY_QUEUE, "jobs-retry", is written again in src/worker (2)`,
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("got %v, want %v", got, want)
		}
	})

	// The package declares the union, so the compiler checks every place of src/watch, and none of src/log: one takes any string,
	// and the other makes its type of the value it is given.
	t.Run("a value the compiler looks up in a union of a package", func(t *testing.T) {
		root := t.TempDir()
		if err := os.CopyFS(root, os.DirFS(filepath.Join("..", "..", "test", "fixtures", "rules", "twin-constant", "checked"))); err != nil {
			t.Fatal(err)
		}
		installed := filepath.Join(root, "node_modules", "job-kit")
		if err := os.MkdirAll(installed, 0o755); err != nil {
			t.Fatal(err)
		}
		for name, text := range map[string]string{
			"package.json": `{"name": "job-kit", "version": "1.0.0", "types": "index.d.ts"}`,
			"index.d.ts": `export type Outcome = 'sent-off' | 'put-back';
export declare function onEnd(outcome: Outcome, options: {then: Outcome}): void;
export declare function mark<const T extends string>(name: T): T;
export declare function pick<T, K extends keyof T>(from: T, key: K): T[K];
export declare const counts: {'sent-off': number; 'put-back': number};
`,
		} {
			if err := os.WriteFile(filepath.Join(installed, name), []byte(text), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		var got []string
		for _, finding := range rules.Run(builtAt(t, root), fixtureConfig(t, root)) {
			if finding.Rule == rules.TwinConstant {
				got = append(got, fmt.Sprintf("%s: %s (%d)", finding.Key, finding.Message, finding.Metric))
			}
		}
		want := []string{`twin-constant:src/log+src/names: the value of Ending.sentOff, "sent-off", is written again in src/log (2)`}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("got %v, want %v", got, want)
		}
	})

	// The two tables beside the copies have the same form, and every value in them is another one.
	t.Run("a body written twice in one file", func(t *testing.T) {
		findings := checkBuilt(t, "duplicate-code/repeated")
		if len(findings) != 1 || findings[0].Key != "duplicate-code:src/queue.ts" || findings[0].Metric != 66 ||
			findings[0].Message != "the body of pause is written 2 times in src/queue.ts: 9 lines, 66 tokens" ||
			findings[0].Notes[0].Text != "stop (line 19) has the body of pause (line 9)" {
			t.Errorf("findings %+v", findings)
		}
	})

	// Five of its twenty values are its own: a caller could pass them in.
	t.Run("a long body copied with a few other values", func(t *testing.T) {
		findings := checkBuilt(t, "duplicate-code/values")
		if len(findings) != 1 || findings[0].Key != "duplicate-code:src/mobile/keys.ts+src/web/keys.ts" ||
			findings[0].Message != "the body of actionOf is copied in 2 files: 24 lines, 65 tokens" {
			t.Errorf("findings %+v", findings)
		}
	})

	t.Run("a forwarder counts as its target", func(t *testing.T) {
		findings := checkBuilt(t, "shallow-module/fires")
		if len(findings) == 0 || findings[0].Key != "shallow-module:src/store<-src/app" ||
			findings[0].Message != "src/app uses 9 exports of src/store, which hides 2" {
			t.Errorf("findings %+v", findings)
		}
	})

	t.Run("platform variants count once", func(t *testing.T) {
		findings := checkBuilt(t, "shallow-module/platforms")
		if len(findings) != 1 || findings[0].Message != "src/screen uses 8 exports of src/files, which hides 0" {
			t.Fatalf("findings %+v", findings)
		}
		if text := findings[0].Notes[0].Text; text != "uses: drop, keep, open, pick, read, save, share, write" {
			t.Errorf("note %q", text)
		}
	})
}

func TestFindingKeysAreUniqueOnBuiltFixtures(t *testing.T) {
	for _, rule := range rules.RULES {
		seen := map[string]bool{}
		for _, finding := range checkBuilt(t, string(rule)+"/fires") {
			if seen[finding.Key] {
				t.Errorf("%s: key %s is given twice", rule, finding.Key)
			}
			seen[finding.Key] = true
		}
	}
}

// TestDuplicateCodeOfWhatOnlyTestsHave: a package that has the kit for its tests alone, as a development dependency or an optional
// peer, could not ship what it would take from it. One that has it so and whose own code imports it, as a bundled page does, could.
func TestDuplicateCodeOfWhatOnlyTestsHave(t *testing.T) {
	var keys []string
	for _, finding := range checkBuilt(t, "duplicate-code/development") {
		if finding.Rule == rules.DuplicateCode {
			keys = append(keys, finding.Key)
		}
	}
	if want := []string{"duplicate-code:kit/src/total.ts+panel/src/total.ts+shop/src/total.ts"}; !reflect.DeepEqual(keys, want) {
		t.Errorf("keys = %v, want %v", keys, want)
	}
}

// TestDuplicateCodeOnlyBetweenRootsThatCanShare: a copy is reported only between files that could share code — one
// package root, or roots where one depends on the other or both depend on a third. Independent projects, and two
// workspaces that each have a package of one name, are left alone.
func TestDuplicateCodeOnlyBetweenRootsThatCanShare(t *testing.T) {
	var keys []string
	for _, finding := range checkBuilt(t, "duplicate-code/roots") {
		if finding.Rule == rules.DuplicateCode {
			keys = append(keys, finding.Key)
		}
	}
	want := []string{
		"duplicate-code:kit/src/total.ts+site/src/total.ts",
		"duplicate-code:phone/screens/cart/src/total.ts+phone/screens/order/src/total.ts",
	}
	if !reflect.DeepEqual(keys, want) {
		t.Errorf("keys = %v, want %v", keys, want)
	}
}

// TestErrorClassesAreData: a caller that tells a module's error classes apart knows data, through a chain of them too.
// The module's functions and an error class with methods still count, and the classes are not hidden items.
func TestErrorClassesAreData(t *testing.T) {
	findings := checkBuilt(t, "shallow-module/errors")
	if len(findings) != 1 || findings[0].Message != "src/describe uses 9 exports of src/failures, which hides 1" {
		t.Fatalf("findings %+v", findings)
	}
}

// TestAnEntryGlobWinsOverATestName: a file an entry glob lists is an entry even when its name reads as a test's
// (`*.eval.ts`), so what it uses is alive. The glob has `**` in the middle and `*` within a segment.
func TestAnEntryGlobWinsOverATestName(t *testing.T) {
	for _, finding := range checkBuilt(t, "dead-export/entry-tests") {
		t.Errorf("finding %s: %s", finding.Key, finding.Message)
	}
}

// TestAnEvalSuiteAProgramImportsIsNotATest: an eval suite a runner imports, the runner started by a package.json
// script, is the runner's code: what the suite uses is alive.
func TestAnEvalSuiteAProgramImportsIsNotATest(t *testing.T) {
	for _, finding := range checkBuilt(t, "dead-export/eval-runner") {
		t.Errorf("finding %s: %s", finding.Key, finding.Message)
	}
}

// TestAnEvalSuiteAProgramLoadsByItsNameIsNotATest: a runner that imports its suites by a path it builds from their
// names (`.eval.ts`) loads them, so what they use is alive; an eval suite outside the runner's folder stays a test.
func TestAnEvalSuiteAProgramLoadsByItsNameIsNotATest(t *testing.T) {
	var keys []string
	for _, finding := range checkBuilt(t, "dead-export/eval-loader") {
		keys = append(keys, finding.Key)
	}
	want := []string{"dead-export:src/quality/text/checks.ts#unusedCheck", "dead-export:src/score.ts#scoreOf"}
	if !slices.Equal(keys, want) {
		t.Errorf("got %v, want %v", keys, want)
	}
}

// TestAScriptOutsideEveryTsconfigIsRead: a script a package.json runs in a folder no tsconfig covers is read with
// default options, along with the orphan files it imports: what it uses of a project is alive, and a dead export of
// its own helper is reported.
func TestAScriptOutsideEveryTsconfigIsRead(t *testing.T) {
	var keys []string
	for _, finding := range checkBuilt(t, "dead-export/loose-script") {
		keys = append(keys, finding.Key)
	}
	if want := []string{"dead-export:tooling/lib/format.ts#unusedFormat"}; !slices.Equal(keys, want) {
		t.Errorf("got %v, want %v", keys, want)
	}
}

// TestPublicMembersOfAnEntryClassAreAPI: a class an entry file declares, or one an entry annotation starts, is called
// from outside the code, so only its private members can be dead.
func TestPublicMembersOfAnEntryClassAreAPI(t *testing.T) {
	var keys []string
	for _, finding := range checkBuilt(t, "dead-member/entry-api") {
		keys = append(keys, finding.Key)
	}
	if want := []string{"dead-member:src/plugin.ts#Plugin"}; !slices.Equal(keys, want) {
		t.Errorf("got %v, want %v", keys, want)
	}
}

// TestTheNamesAPatternExportsAreExports: `export const { upper, lower } = casesOf('en')` exports two names, each used or
// not on its own; what they are taken from is alive as long as one of them is.
func TestTheNamesAPatternExportsAreExports(t *testing.T) {
	var got []string
	for _, finding := range checkBuilt(t, "dead-export/pattern-exports") {
		line := finding.Key
		for _, note := range finding.Notes {
			if note.Kind == "note" {
				line += ": " + note.Text
			}
		}
		got = append(got, line)
	}
	want := []string{
		"dead-export:src/cases.ts#upper",
		"dead-export:src/marks.ts: only it keeps 1 more dead export: marksOf (src/marksOf.ts) — they go with it",
	}
	if !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

// TestANamedReexportKeepsOnlyTheNamesItLists: a library's index that re-exports two names of a module keeps those
// two, so a test hook beside them is reported; `export *` keeps all.
func TestANamedReexportKeepsOnlyTheNamesItLists(t *testing.T) {
	var keys []string
	for _, finding := range checkBuilt(t, "dead-export/named-reexport") {
		keys = append(keys, finding.Key)
	}
	if want := []string{"dead-export:src/config.ts#resetConfigForTests"}; !slices.Equal(keys, want) {
		t.Errorf("got %v, want %v", keys, want)
	}
}

// TestALoadedModuleKeepsWhatItsPlaceReads: a module object that `import()` gives, handed to code that takes it for
// another type, keeps the exports that type names, or all of them when it names none; the others beside them are still
// reported, and so are those of a module loaded only to run (`await import('./telemetry')`).
func TestALoadedModuleKeepsWhatItsPlaceReads(t *testing.T) {
	var keys []string
	for _, finding := range checkBuilt(t, "dead-export/loaded-modules") {
		if finding.Rule == rules.DeadExport {
			keys = append(keys, finding.Key)
		}
	}
	want := []string{
		"dead-export:src/dialog.ts#closeDialog",
		"dead-export:src/help-panel.ts#hideHelp",
		"dead-export:src/pages/about-page.ts#aboutTitle",
		"dead-export:src/pages/cart.ts#cartTitle",
		"dead-export:src/pages/cold.ts#Cold",
		"dead-export:src/pages/home.ts#homeTitle",
		"dead-export:src/pages/profile.ts#profileTitle",
		"dead-export:src/pages/settings.ts#settingsTitle",
		"dead-export:src/plugins/audit.ts#auditExtra",
		"dead-export:src/plugins/limits.ts#limitsExtra",
		"dead-export:src/plugins/metrics.ts#metricsExtra",
		"dead-export:src/plugins/panel.ts#panelExtra",
		"dead-export:src/plugins/quota.ts#quotaExtra",
		"dead-export:src/screens/inbox.ts#inboxTitle",
		"dead-export:src/telemetry.ts#flushTelemetry",
	}
	if !slices.Equal(keys, want) {
		t.Errorf("got %v, want %v", keys, want)
	}
}

// TestWhatAGeneratedFileUsesIsUsed: a generated file, by its name, its folder or its header, is no code of the
// repository, but a program runs it: a client calls the function that sends its requests, a table of routes takes in the
// pages. What stands beside that is still reported, and a generated test keeps nothing in use.
func TestWhatAGeneratedFileUsesIsUsed(t *testing.T) {
	var keys []string
	for _, finding := range checkBuilt(t, "dead-export/generated") {
		keys = append(keys, finding.Key)
	}
	want := []string{
		"dead-export:src/http.ts#upload",
		"dead-export:src/pages/about.ts#title",
		"dead-export:src/retry.ts#forTests",
		"dead-member:src/http.ts#Client",
	}
	if !slices.Equal(keys, want) {
		t.Errorf("got %v, want %v", keys, want)
	}
}

// TestAMemberNoCallSetsIsAnUnusedOption: the members of the object a function takes, the props of a component among
// them, are options too. A type two functions take is judged by the calls of both; an object that is not written at
// the call, a type used elsewhere and a component given props unseen leave nothing to judge.
func TestAMemberNoCallSetsIsAnUnusedOption(t *testing.T) {
	var got []string
	for _, finding := range checkBuilt(t, "unused-option/objects") {
		got = append(got, fmt.Sprintf("%s:%d %s", finding.File, finding.Line, finding.Message))
	}
	want := []string{
		"src/badge.tsx:4 BadgeBase takes an optional tone that no call passes",
		"src/badge.tsx:8 FieldProps has an optional hint that no call of Field passes",
		"src/badge.tsx:18 IGap has an optional gap that no call of Row passes",
		"src/badge.tsx:23 IRowProps has an optional right that no call of Row passes",
		"src/card.tsx:8 ICardProps has an optional footer that no call of Card passes",
		"src/files.ts:3 IOpenOptions has an optional mode that no call of open passes",
		"src/files.ts:10 Pool takes an optional idle that no call passes",
		"src/range.ts:5 IRange has an optional step that no call of first, last passes",
	}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("got  %q\nwant %q", got, want)
	}
}

// TestAnExportReadUnderAnotherNameIsUsed: an item exported under another name (`export {openDialog as open}`, a named
// default) and read off its module by that name is used; the ones beside it are not.
func TestAnExportReadUnderAnotherNameIsUsed(t *testing.T) {
	var keys []string
	for _, finding := range checkBuilt(t, "dead-export/renamed-exports") {
		keys = append(keys, finding.Key)
	}
	want := []string{
		"dead-export:src/dialog.ts#closeDialog",
		"dead-export:src/later.ts#laterTitle",
		"dead-export:src/loaded.ts#loadedTitle",
		"dead-export:src/motor-parts.ts#stopMotor",
		"dead-export:src/page.ts#pageTitle",
	}
	if !slices.Equal(keys, want) {
		t.Errorf("got %v, want %v", keys, want)
	}
}

// TestAValueAndAnImportedTypeOfOneName: `import type {Card}` and `const Card` are two things with one name. A use as a
// value keeps what the value uses, a use as a type keeps the type, and neither keeps the other.
func TestAValueAndAnImportedTypeOfOneName(t *testing.T) {
	var got []string
	for _, finding := range checkBuilt(t, "dead-export/shared-name") {
		got = append(got, finding.Key+": "+finding.Message)
	}
	want := []string{
		"dead-export:src/parts.ts#plain: plain is used only by dead code: Label",
		"dead-export:src/types.ts#Badge: Badge is exported but never used",
	}
	if !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

// TestANamespaceUsedAsAValueKeepsWhatIsRead: a namespace import read by a key, spread, listed or handed on keeps the
// exports the key's or the place's type names, all of them when it names none, and no other.
func TestANamespaceUsedAsAValueKeepsWhatIsRead(t *testing.T) {
	var keys []string
	for _, finding := range checkBuilt(t, "dead-export/namespace-object") {
		keys = append(keys, finding.Key)
	}
	want := []string{
		"dead-export:src/asked.ts#askedExtra",
		"dead-export:src/handed.ts#handedExtra",
		"dead-export:src/literal.ts#literalExtra",
		"dead-export:src/narrowed.ts#narrowedExtra",
		"dead-export:src/props.ts#propsExtra",
		"dead-export:src/typed.ts#typedExtra",
	}
	if !slices.Equal(keys, want) {
		t.Errorf("got %v, want %v", keys, want)
	}
}

// TestAClassMeetsAnInterfaceByShape: a class that never names the interface it is used through keeps the members the
// interface has, by whatever route its instance gets there; the others beside them are still reported, and so is a
// class that only code knowing nothing of it takes.
func TestAClassMeetsAnInterfaceByShape(t *testing.T) {
	var got []string
	for _, finding := range checkBuilt(t, "dead-member/by-shape") {
		got = append(got, finding.Message)
	}
	want := []string{
		"SystemClock.reset is never called",
		"OpenedStore.purge is never called",
		"RetypedStore.purge is never called",
		"AuditPlugin.stop is never called",
		"LimitsPlugin.stop is never called",
		"MetricsPlugin.stop is never called",
		"TracePlugin.setup is never called",
		"ListedQueue.push is never called",
		"FileStore.purge is never called",
		"MemoryStore.purge is never called",
		"ProxyStore.purge is never called",
		"SharedStore.purge is never called",
		"Scheduler takes an optional clock that no call passes",
	}
	if !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

// TestAMemberReadThroughAUnionIsOneOfEach: `storage.load` on a `FileStorage | MemoryStorage` calls either, and so does
// a call through a type the checker made of two that look the same. What only one type of the union is asked for, or
// none, is still reported.
func TestAMemberReadThroughAUnionIsOneOfEach(t *testing.T) {
	var got []string
	for _, finding := range checkBuilt(t, "dead-member/union-read") {
		got = append(got, finding.Message)
	}
	want := []string{
		"shake is exported but never used",
		"PatternRule.explain is never called",
		"MemoryStorage.sync is never called",
	}
	if !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

// TestAMemberOfAClassOverAnUnknownOneMayBeCalled: what a class from a package that is not installed calls on itself is
// not known, so a method over it is not dead, private ones aside, which it cannot call. A known base says what it calls.
func TestAMemberOfAClassOverAnUnknownOneMayBeCalled(t *testing.T) {
	var got []string
	for _, finding := range checkBuilt(t, "dead-member/unknown-base") {
		got = append(got, finding.Message)
	}
	want := []string{
		"Plain.flush is never called",
		"2 members of Traced are never called: retry, #count",
	}
	if !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

// TestAFileInAHiddenFolderUsesTheCode: no tsconfig's wildcard reaches `.storybook/preview.ts` or a release script in a
// hidden folder above every tsconfig, yet what they import is used; what they leave beside it is still reported.
func TestAFileInAHiddenFolderUsesTheCode(t *testing.T) {
	var keys []string
	for _, finding := range checkBuilt(t, "dead-export/hidden-folder") {
		keys = append(keys, finding.Key)
	}
	want := []string{
		"dead-export:web/src/frame.ts#wideFrame",
		"dead-export:web/src/plans.ts#planTitle",
		"dead-export:web/src/theme.ts#nightTheme",
	}
	if !slices.Equal(keys, want) {
		t.Errorf("got %v, want %v", keys, want)
	}
}

// TestPlatformVariantsShareTheTestsThatUseThem: a test resolves `./media` to the file of one platform, and what it
// uses there is tested in the other's file too; what only one of them has stays its own.
func TestPlatformVariantsShareTheTestsThatUseThem(t *testing.T) {
	var got []string
	for _, finding := range checkBuilt(t, "dead-export/platform-variants") {
		got = append(got, finding.File+": "+finding.Message)
	}
	want := []string{
		"src/media.native.ts: dropMedia is exported but never used",
		"src/media.native.ts: holdMedia is used only by tests",
		"src/media.ts: holdMedia is used only by tests",
		"src/player.native.ts: Player.seek is called only by tests",
		"src/player.ts: Player.seek is called only by tests",
	}
	if !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

// TestAFieldReadThroughATypeWithNoNameIsRead: a function that takes a value for a type written in place reads the fields
// of the value's own type; a type of the same members that no such value goes to says nothing of them.
func TestAFieldReadThroughATypeWithNoNameIsRead(t *testing.T) {
	var got []string
	for _, finding := range checkBuilt(t, "write-only-state/in-place") {
		if finding.Rule == rules.WriteOnlyState {
			got = append(got, finding.Message)
		}
	}
	want := []string{
		"Row.unreadNote is written, but nothing reads it",
		"4 fields of State are written, but nothing reads them: unreadPayload, unreadProps, unreadOther, unreadTotal",
	}
	if !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

// TestAMethodNamedLikeAChangeCountsByItsType: `set` and `add` change a collection of the language or the platform; of a
// class of a package or of the repository they are operations.
func TestAMethodNamedLikeAChangeCountsByItsType(t *testing.T) {
	var got []string
	for _, finding := range checkBuilt(t, "shared-mutable-state/by-type") {
		if finding.Rule == rules.SharedMutableState {
			got = append(got, finding.Key)
		}
	}
	want := []string{
		"shared-mutable-state:src/shared.ts#either",
		"shared-mutable-state:src/shared.ts#headers",
		"shared-mutable-state:src/shared.ts#labels",
		"shared-mutable-state:src/shared.ts#seen",
		"shared-mutable-state:src/shared.ts#sizes",
	}
	if !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}
