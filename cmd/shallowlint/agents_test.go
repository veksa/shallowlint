package main

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestAgentsBlockIsTheOneTheReadmeShows(t *testing.T) {
	equal(t, "agents-md", runCLI("agents-md").out, agentsBlock)
	readme := readFile(t, filepath.Join("..", "..", "README.md"))
	if !strings.Contains(readme, "```markdown\n"+agentsBlock+"```") {
		t.Error("the README does not show the AGENTS.md block")
	}
}

func TestExplainPrintsARuleDocsPage(t *testing.T) {
	if out := runCLI("explain", "field-leak").out; !strings.HasPrefix(out, "# `field-leak`") {
		t.Errorf("got %q", out)
	}
	unknown := runCLI("explain", "nope")
	equal(t, "code", unknown.code, 2)
	equal(t, "err", unknown.err, "explain one rule: module-cycle, tangle, field-leak, shallow-module, shared-mutable-state, layers, dead-export, dead-member, duplicate-code, cloned-module, twin-constant, scattered-env, dead-handler, write-only-state, unused-option, undeclared-dependency\n")
}

func TestInitClaudeAddsTheHooksOnceAndKeepsTheOtherSettings(t *testing.T) {
	folder := t.TempDir()
	runCLI("init", folder)
	equal(t, "init without a target", runCLI("init", folder).code, 2)
	settings := filepath.Join(folder, ".claude", "settings.json")
	writeFile(t, settings, `{"permissions":{"allow":["Bash(ls)"]},"hooks":{"Stop":[{"hooks":[{"type":"command","command":"echo bye"}]}]}}`)

	equal(t, "first", runCLI("init", "--claude", folder).out, "shallowlint: added SessionStart and Stop hooks to .claude/settings.json\n")
	equal(t, "second", runCLI("init", "--claude", folder).out, "shallowlint: the hooks are already in .claude/settings.json\n")
	written := decode(t, readFile(t, settings))
	equal(t, "permissions", field(written, "permissions"), map[string]any{"allow": []any{"Bash(ls)"}})
	stop, _ := field(written, "hooks", "Stop").([]any)
	var commands []any
	for _, entry := range stop {
		commands = append(commands, field(entry, "hooks", 0, "command"))
	}
	equal(t, "Stop", commands, []any{"echo bye", "npx shallowlint hook stop"})
	equal(t, "SessionStart", field(written, "hooks", "SessionStart", 0, "hooks", 0, "command"), "npx shallowlint hook session-start")
}

func TestAgentGateChecksWhatTheSessionChanged(t *testing.T) {
	t.Setenv("CLAUDE_PROJECT_DIR", "")
	folder := copyFixture(t, "rules/field-leak/fires")
	git(t, folder, "init", "--quiet")
	git(t, folder, "add", ".")
	git(t, folder, "commit", "--quiet", "-m", "start")
	// A file the person made before the session and git does not know: not the agent's.
	before := "import type { RunQueue } from './queue/ring';\n\nexport const first = (queue: RunQueue): string | undefined => queue.items[0];\n"
	writeFile(t, filepath.Join(folder, "src/before.ts"), before)

	input := `{"session_id":"one","source":"startup","cwd":` + quoteJSON(folder) + `}`
	equal(t, "session-start", runWith(input, "hook", "session-start"), outcome{0, "", ""})
	equal(t, "nothing changed", runWith(input, "hook", "stop"), outcome{0, "", ""})
	writeFile(t, filepath.Join(folder, "src/other.ts"), "export const other = 1;\n")
	removeFile(t, filepath.Join(folder, "src/other.ts"))
	equal(t, "clean stop", runWith(input, "hook", "stop"), outcome{0, "", ""})

	writeFile(t, filepath.Join(folder, "src/before.ts"), before+"export const size = (queue: RunQueue): number => queue.items.length;\n")
	blocked := runWith(input, "hook", "stop")
	equal(t, "blocked code", blocked.code, 0)
	output := decode(t, blocked.out)
	equal(t, "decision", field(output, "decision"), "block")
	reason, _ := field(output, "reason").(string)
	for _, want := range []string{"error[field-leak]: RunQueue.items is read by src/before", "1 → 2", "  - `field-leak`, `shallow-module`: why do"} {
		if !strings.Contains(reason, want) {
			t.Errorf("no %q in %q", want, reason)
		}
	}
	if strings.Contains(reason, "`dead-export`") {
		t.Errorf("advice on a rule that did not fire: %q", reason)
	}
	equal(t, "second stop", decode(t, runWith(input, "hook", "stop").out),
		map[string]any{"systemMessage": "shallowlint: 1 new or worse finding remains; not blocking again"})

	next := `{"session_id":"two","source":"startup","cwd":` + quoteJSON(folder) + `}`
	if told := runWith(next, "hook", "session-start").out; !strings.Contains(told, "- field-leak: RunQueue.items is read by src/before") {
		t.Errorf("the next session is told %q", told)
	}
	equal(t, "never started", runWith(`{"session_id":"never-started","cwd":`+quoteJSON(folder)+`}`, "hook", "stop").out, "")
	equal(t, "unknown event", runWith(input, "hook", "boot").code, 2)
	equal(t, "no JSON", runWith("not JSON", "hook", "stop", folder), outcome{0, "", ""})
}

func TestAgentGateChecksTheFolderTheSessionStartedIn(t *testing.T) {
	t.Setenv("CLAUDE_PROJECT_DIR", "")
	folder := copyFixture(t, "rules/field-leak/fires")
	other := copyFixture(t, "rules/field-leak/clean")
	for _, repository := range []string{folder, other} {
		git(t, repository, "init", "--quiet")
		git(t, repository, "add", ".")
		git(t, repository, "commit", "--quiet", "-m", "start")
	}
	start := `{"session_id":"moved","cwd":` + quoteJSON(folder) + `}`
	equal(t, "session-start", runWith(start, "hook", "session-start"), outcome{0, "", ""})
	writeFile(t, filepath.Join(folder, "src/report.ts"), worseReport)

	// The agent ran `cd src`, then `cd` into another repository; Claude Code tells where the session started.
	inside := `{"session_id":"moved","cwd":` + quoteJSON(filepath.Join(folder, "src")) + `}`
	outside := `{"session_id":"moved","cwd":` + quoteJSON(other) + `}`
	equal(t, "stop from a subfolder", field(decode(t, runWith(inside, "hook", "stop").out), "decision"), "block")
	equal(t, "stop from another repository, start not known", runWith(outside, "hook", "stop"), outcome{0, "", ""})
	t.Setenv("CLAUDE_PROJECT_DIR", folder)
	equal(t, "stop from another repository", decode(t, runWith(outside, "hook", "stop").out),
		map[string]any{"systemMessage": "shallowlint: 1 new or worse finding remains; not blocking again"})
}

func TestAgentGateIsOpenWhenTheCheckCannotRun(t *testing.T) {
	t.Setenv("CLAUDE_PROJECT_DIR", "")
	folder := t.TempDir()
	writeFile(t, filepath.Join(folder, "notes.txt"), "nothing to check\n")
	git(t, folder, "init", "--quiet")
	input := `{"session_id":"one","cwd":` + quoteJSON(folder) + `}`
	equal(t, "session-start", runWith(input, "hook", "session-start"), outcome{0, "", ""})
	writeFile(t, filepath.Join(folder, "notes.txt"), "still nothing\n")
	stop := runWith(input, "hook", "stop")
	equal(t, "message", decode(t, stop.out), map[string]any{"systemMessage": "shallowlint: the check could not run, the gate is open"})
	if stop.code != 0 || !strings.Contains(stop.err, "projects found under") {
		t.Errorf("code %d, %q", stop.code, stop.err)
	}
}

func quoteJSON(text string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range text {
		if r == '"' || r == '\\' {
			b.WriteByte('\\')
		}
		b.WriteRune(r)
	}
	b.WriteByte('"')
	return b.String()
}
