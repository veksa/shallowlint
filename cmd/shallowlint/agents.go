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

// agentsBlock is the block for AGENTS.md or CLAUDE.md; the README shows the same text. It is short, for every session
// reads it: what to ask about a rule comes with the report.
const agentsBlock = "- Run `npx shallowlint` after changing code or documents: it fails on what is new or worse than the baseline.\n" +
	"- Fix what it flags at the root, not with mechanical moves that hide it. The report says what to ask about each rule,\n" +
	"  `npx shallowlint explain <rule>` more.\n" +
	"- Only a person adds to `.shallowlint-baseline.json`; `npx shallowlint --shrink` takes out what is fixed.\n"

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

// explainCommand prints the docs page of the rule it is given.
func explainCommand(rest []string, io Io) int {
	if len(rest) == 1 {
		if docs, ok := explain(rest[0]); ok {
			io.Out(docs)
			return 0
		}
	}
	io.Err("explain one rule: " + ruleList() + "\n")
	return 2
}

// initCommand writes the hooks of the agents asked for, and tells git how to merge two branches' baselines.
func initCommand(root string, parsed parsedArgs, io Io) int {
	chosen := slices.DeleteFunc(slices.Clone(gate.Agents), func(a gate.Agent) bool { return !parsed.flags[a.Name] })
	if len(chosen) == 0 {
		io.Err("init needs a target: --claude, --codex or both\n")
		return 2
	}
	for _, a := range chosen {
		set, err := a.Install(root)
		switch {
		case err != nil:
			io.Err("shallowlint: " + err.Error() + "\n")
			return 2
		case len(set) == 0:
			io.Out("shallowlint: the hooks are already in " + a.File + "\n")
		default:
			io.Out("shallowlint: wrote the " + strings.Join(set, " and ") + " hooks to " + a.File + "\n")
			if a.Note != "" {
				io.Out(a.Note + "\n")
			}
		}
	}
	if wrote, err := ratchet.SetMerge(root); err != nil {
		io.Err("shallowlint: " + err.Error() + "\n")
		return 2
	} else if wrote {
		io.Out("shallowlint: told git in .gitattributes to merge the baselines of two branches line by line\n")
	}
	return 0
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
