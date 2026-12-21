package main

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/veksa/shallowlint/internal/config"
	"github.com/veksa/shallowlint/internal/jsjson"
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

func TestAgentGateBlocksOnceAndStaysOutOfTheWayOtherwise(t *testing.T) {
	folder := copyFixture(t, "rules/field-leak/fires")
	git(t, folder, "init", "--quiet")
	git(t, folder, "add", ".")
	git(t, folder, "commit", "--quiet", "-m", "start")
	// A change the person made before the session: not the agent's.
	writeFile(t, filepath.Join(folder, "src/before.ts"),
		"import type { RunQueue } from './queue/ring';\n\nexport const first = (queue: RunQueue): string | undefined => queue.items[0];\n")
	git(t, folder, "add", "src/before.ts")

	input := `{"session_id":"one","cwd":` + quoteJSON(folder) + `}`
	equal(t, "session-start", runWith(input, "hook", "session-start"), outcome{0, "", ""})
	equal(t, "clean stop", runWith(input, "hook", "stop"), outcome{0, "", ""})

	writeFile(t, filepath.Join(folder, "src/before.ts"),
		"import type { RunQueue } from './queue/ring';\n\nexport const first = (queue: RunQueue): string | undefined => queue.items[0];\nexport const size = (queue: RunQueue): number => queue.items.length;\n")
	blocked := runWith(input, "hook", "stop")
	equal(t, "blocked code", blocked.code, 0)
	output := decode(t, blocked.out)
	equal(t, "decision", field(output, "decision"), "block")
	reason, _ := field(output, "reason").(string)
	if !strings.Contains(reason, "worse than the baseline: 1 → 2") || !strings.Contains(reason, "Run `npx shallowlint`") {
		t.Errorf("reason %q", reason)
	}

	equal(t, "second stop", decode(t, runWith(input, "hook", "stop").out),
		map[string]any{"systemMessage": "shallowlint: 1 new or worse finding remains; not blocking again"})
	writeFile(t, filepath.Join(folder, "src/before.ts"),
		"import type { RunQueue } from './queue/ring';\n\nexport const first = (queue: RunQueue): string | undefined => queue.items[0];\n")
	equal(t, "fixed stop", runWith(input, "hook", "stop").out, "")

	writeFile(t, filepath.Join(folder, "shallowlint.config.json"), `{"heldInMind": 9}`)
	moved, _ := field(decode(t, runWith(input, "hook", "stop").out), "reason").(string)
	if !strings.HasPrefix(moved, "shallowlint: this session changed the shallowlint config") {
		t.Errorf("moved gate reason %q", moved)
	}

	never := `{"session_id":"never-started","cwd":` + quoteJSON(folder) + `}`
	equal(t, "never started", runWith(never, "hook", "stop").out, "")
	equal(t, "unknown event", runWith(input, "hook", "boot").code, 2)
}

func TestAgentGateChecksTheFolderTheSessionStartedIn(t *testing.T) {
	folder := copyFixture(t, "rules/field-leak/fires")
	git(t, folder, "init", "--quiet")
	git(t, folder, "add", ".")
	git(t, folder, "commit", "--quiet", "-m", "start")

	start := `{"session_id":"moved","cwd":` + quoteJSON(folder) + `}`
	equal(t, "session-start", runWith(start, "hook", "session-start"), outcome{0, "", ""})
	// The agent ran `cd src`: the session's cwd is a folder with no config and no baseline.
	inside := `{"session_id":"moved","cwd":` + quoteJSON(filepath.Join(folder, "src")) + `}`
	equal(t, "stop from a subfolder", runWith(inside, "hook", "stop"), outcome{0, "", ""})

	writeFile(t, filepath.Join(folder, "shallowlint.config.json"), `{"heldInMind": 9}`)
	moved, _ := field(decode(t, runWith(inside, "hook", "stop").out), "reason").(string)
	if !strings.HasPrefix(moved, "shallowlint: this session changed the shallowlint config") {
		t.Errorf("moved gate reason %q", moved)
	}
}

func TestAgentGateStaysWhenANewVersionChangesTheDefaults(t *testing.T) {
	baseline := filepath.Join(t.TempDir(), ".shallowlint-baseline.json")
	own, err := jsjson.Parse([]byte(`{"heldInMind": 9}`))
	if err != nil {
		t.Fatal(err)
	}
	before := config.LoadedConfig{Config: config.Default(), Source: "package.json", Own: own}
	// The same file read by a version whose defaults differ: a rule's threshold, a new rule.
	after := before
	after.Config.Rules.DuplicateCode.MinTokens = 80
	after.Config.Rules.ScatteredEnv.MinModules = 2
	equal(t, "new defaults", gateHash(after, baseline), gateHash(before, baseline))

	none := config.LoadedConfig{Config: config.Default()}
	upgraded := none
	upgraded.Config.HeldInMind = 8
	equal(t, "no config, new defaults", gateHash(upgraded, baseline), gateHash(none, baseline))

	changed, err := jsjson.Parse([]byte(`{"heldInMind": 8}`))
	if err != nil {
		t.Fatal(err)
	}
	edited := before
	edited.Own = changed
	if gateHash(edited, baseline) == gateHash(before, baseline) {
		t.Error("a person's change to the config does not move the gate")
	}
	moved := before
	moved.Source = "shallowlint.config.json"
	if gateHash(moved, baseline) == gateHash(before, baseline) {
		t.Error("the config moving to another file does not move the gate")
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
