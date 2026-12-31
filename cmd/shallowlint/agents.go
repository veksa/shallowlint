package main

import (
	"encoding/json"
	"os"
	"slices"
	"strings"

	"github.com/veksa/shallowlint"
	"github.com/veksa/shallowlint/internal/config"
	"github.com/veksa/shallowlint/internal/gate"
	"github.com/veksa/shallowlint/internal/jsjson"
	"github.com/veksa/shallowlint/internal/ratchet"
	"github.com/veksa/shallowlint/internal/rules"
)

// agentsBlock is the block for AGENTS.md or CLAUDE.md; the README shows the same text.
var agentsBlock = "- Run `npx shallowlint` to check the code's structure.\n" +
	"- Fix what it flags at the root, not with mechanical moves that hide it.\n" +
	rules.Advice(func(rules.RuleID) bool { return true })

func ruleList() string {
	names := make([]string, len(rules.RULES))
	for i, rule := range rules.RULES {
		names[i] = string(rule)
	}
	return strings.Join(names, ", ")
}

// explain is the docs page of a rule; false for an unknown rule.
func explain(rule string) (string, bool) {
	if !slices.Contains(rules.RULES, rules.RuleID(rule)) {
		return "", false
	}
	return shallowlint.RuleDocs(rule)
}

// hook is `hook session-start|stop [path]`, the agent gate. It never fails the session: problems go to stderr and the
// exit code is 0; what the agent has to know is on stdout.
func hook(event, target *string, io Io) int {
	if event == nil || (*event != "session-start" && *event != "stop") {
		io.Err("hook needs an event: session-start or stop\n")
		return 2
	}
	var input gate.Input
	if io.Input != nil {
		if text := io.Input(); json.Unmarshal([]byte(text), &input) != nil {
			// Not JSON: run with the defaults.
			input = gate.Input{}
		}
	}
	folder := "."
	switch project := os.Getenv("CLAUDE_PROJECT_DIR"); {
	case target != nil:
		folder = *target
	case project != "":
		// The agent may have moved, even into another repository; this is where the session started.
		folder = project
	case input.Folder != "":
		folder = input.Folder
	}
	root := resolvePath(folder)
	if _, err := os.Stat(root); err != nil {
		return 0
	}
	if *event == "session-start" {
		told, err := gate.Start(root, input)
		if err != nil {
			io.Err("shallowlint: " + err.Error() + "\n")
		}
		io.Out(told)
		return 0
	}
	answer, err := gate.Stop(root, input, func(folder, now, start string) (ratchet.Result, bool) {
		loaded, err := config.Load(folder)
		if err != nil {
			io.Err("shallowlint: config error: " + err.Error() + "\n")
			return ratchet.Result{}, false
		}
		result, _ := checkFolder(folder, loaded.Config, Io{Out: func(string) {}, Err: io.Err},
			checkOptions{cache: true, base: &start, now: now, action: ratchet.Check})
		if result == nil {
			return ratchet.Result{}, false
		}
		return *result, true
	})
	if err != nil {
		io.Err("shallowlint: " + err.Error() + "\n")
	}
	if answer != nil {
		out, err := jsjson.Marshal(answer)
		if err != nil {
			panic(err)
		}
		io.Out(string(out) + "\n")
	}
	return 0
}
