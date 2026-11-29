package main

import (
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// copyLeaks copies the fixture with three field leaks: `MailChannel.name` (2 places), `RunQueue.items` (3) and
// `State.count` (1).
func copyLeaks(t *testing.T) string { return copyFixture(t, "rules/field-leak/fires") }

func check(argv ...string) outcome { return runCLI(append(argv, "--no-cache")...) }

const extraRead = "import type { RunQueue } from './queue/ring';\n\nexport const size = (queue: RunQueue): number => queue.items.length;\n"

func TestBaselineRecordsThenFailsOnlyOnNewAndWorse(t *testing.T) {
	folder := copyLeaks(t)
	equal(t, "first check", check(folder).code, 1)

	equal(t, "update", check(folder, "--update-baseline").code, 0)
	file := filepath.Join(folder, ".shallowlint-baseline.json")
	equal(t, "baseline", decode(t, readFile(t, file)), map[string]any{
		"shallowlint": float64(1),
		"findings": map[string]any{
			"field-leak:src/mail/channel.ts#MailChannel.name": float64(2),
			"field-leak:src/queue/ring.ts#RunQueue.items":     float64(3),
			"field-leak:src/state/types.ts#State.count":       float64(1),
		},
	})

	known := check(folder)
	equal(t, "known code", known.code, 0)
	equal(t, "known out", known.out, "3 findings no worse than the baseline (--all lists them)\n\nshallowlint: 3 errors (0 new), 0 warnings\n")
	if out := check(folder, "--all").out; !strings.HasPrefix(out, "error[field-leak]: MailChannel.name") {
		t.Errorf("--all:\n%s", out)
	}

	writeFile(t, filepath.Join(folder, "src/extra.ts"), extraRead)
	worse := check(folder)
	equal(t, "worse code", worse.code, 1)
	if !strings.Contains(worse.out, "= note: worse than the baseline: 3 → 4") ||
		!strings.Contains(worse.out, "shallowlint: 3 errors (0 new, 1 worse), 0 warnings") {
		t.Errorf("worse:\n%s", worse.out)
	}
	removeFile(t, filepath.Join(folder, "src/extra.ts"))

	writeFile(t, filepath.Join(folder, "src/ui/view.ts"),
		"import type { State } from '../state/types';\n\nexport const read = (state: State): number => state.count;\n")
	stale := check(folder)
	equal(t, "stale code", stale.code, 0)
	if !strings.Contains(stale.out, "1 baseline key no longer fires:\n  field-leak:src/state/types.ts#State.count") {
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
		"field-leak:src/mail/channel.ts#MailChannel.name", "field-leak:src/queue/ring.ts#RunQueue.items",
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

	writeFile(t, filepath.Join(folder, "src/extra.ts"), extraRead)
	worse := check(folder, "--base", "HEAD")
	equal(t, "worse code", worse.code, 1)
	if !strings.Contains(worse.out, "worse than the baseline: 3 → 4") {
		t.Errorf("worse:\n%s", worse.out)
	}

	if lines := strings.Split(strings.TrimSpace(git(t, folder, "worktree", "list")), "\n"); len(lines) != 1 {
		t.Errorf("worktrees %v", lines)
	}
	equal(t, "missing revision", check(folder, "--base", "no-such-rev").err, "no such revision: no-such-rev\n")
}

func TestSarifBaselineStatesAndGithubAnnotationsForNewFindingsOnly(t *testing.T) {
	folder := copyLeaks(t)
	check(folder, "--update-baseline")
	writeFile(t, filepath.Join(folder, "src/extra.ts"), extraRead)

	results, _ := field(decode(t, check(folder, "--format", "sarif").out), "runs", 0, "results").([]any)
	var states [][2]any
	for _, result := range results {
		states = append(states, [2]any{field(result, "partialFingerprints", "shallowlintKey"), field(result, "baselineState")})
	}
	equal(t, "sarif", states, [][2]any{
		{"field-leak:src/mail/channel.ts#MailChannel.name", "unchanged"},
		{"field-leak:src/queue/ring.ts#RunQueue.items", "updated"},
		{"field-leak:src/state/types.ts#State.count", "unchanged"},
	})

	github := strings.Split(check(folder, "--format", "github").out, "\n")
	annotation := regexp.MustCompile(`^::error file=src/queue/ring\.ts,line=\d+,col=\d+,title=shallowlint field-leak::RunQueue\.items`)
	if len(github) < 2 || !annotation.MatchString(github[0]) {
		t.Fatalf("github:\n%s", strings.Join(github, "\n"))
	}
	equal(t, "github summary", github[1], "shallowlint: 3 errors (0 new, 1 worse), 0 warnings")

	json := decode(t, check(folder, "--json").out)
	equal(t, "json baseline", field(json, "baseline"), ".shallowlint-baseline.json")
	var statuses []any
	for _, judged := range field(json, "findings").([]any) {
		statuses = append(statuses, field(judged, "status"))
	}
	equal(t, "json statuses", statuses, []any{"known", "worse", "known"})
}
