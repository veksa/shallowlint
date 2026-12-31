package main

import (
	"encoding/json"
	"os"
	"path/filepath"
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

var claudeHooks = [][2]string{
	{"SessionStart", "npx shallowlint hook session-start"},
	{"Stop", "npx shallowlint hook stop"},
}

// initClaude adds the gate's hooks that are missing to .claude/settings.json; it returns the events it added.
func initClaude(root string) []string {
	file := filepath.Join(root, ".claude", "settings.json")
	settings := jsjson.NewObject()
	if data, err := os.ReadFile(file); err == nil {
		parsed, err := jsjson.Parse(data)
		if err != nil {
			panic(err)
		}
		object, ok := parsed.(*jsjson.Object)
		if !ok {
			panic("settings.json is not an object")
		}
		settings = object
	}
	hooks := jsjson.NewObject()
	if value, ok := settings.Get("hooks"); ok && value != nil {
		object, ok := value.(*jsjson.Object)
		if !ok {
			panic("hooks in settings.json is not an object")
		}
		hooks = object
	}
	var added []string
	for _, pair := range claudeHooks {
		event, command := pair[0], pair[1]
		var entries []jsjson.Value
		if value, ok := hooks.Get(event); ok && value != nil {
			list, ok := value.([]jsjson.Value)
			if !ok {
				panic("hooks." + event + " in settings.json is not an array")
			}
			entries = list
		}
		if slices.ContainsFunc(entries, hasGateHook) {
			continue
		}
		entry := jsjson.NewObject()
		hook := jsjson.NewObject()
		hook.Set("type", "command")
		hook.Set("command", command)
		entry.Set("hooks", []jsjson.Value{hook})
		hooks.Set(event, append(slices.Clone(entries), entry))
		added = append(added, event)
	}
	if len(added) == 0 {
		return added
	}
	settings.Set("hooks", hooks)
	out, err := jsjson.MarshalIndent(settings, "")
	if err != nil {
		panic(err)
	}
	if err := os.MkdirAll(filepath.Dir(file), 0o777); err != nil {
		panic(err)
	}
	if err := os.WriteFile(file, append(out, '\n'), 0o666); err != nil {
		panic(err)
	}
	return added
}

func hasGateHook(entry jsjson.Value) bool {
	object, ok := entry.(*jsjson.Object)
	if !ok {
		return false
	}
	value, _ := object.Get("hooks")
	list, _ := value.([]jsjson.Value)
	for _, hook := range list {
		if h, ok := hook.(*jsjson.Object); ok {
			if command, ok := h.Get("command"); ok {
				if text, ok := command.(string); ok && strings.Contains(text, "shallowlint hook") {
					return true
				}
			}
		}
	}
	return false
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
