package gate

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/veksa/shallowlint/internal/git"
	"github.com/veksa/shallowlint/internal/jsjson"
)

// Agent is a program whose hooks run the gate.
type Agent struct {
	// Name is what `init` calls it: its option.
	Name string
	// File is where its hooks are written, relative to the folder.
	File string
	// Note is what is left for the person to do, "" for nothing.
	Note string
	// enter is the shell command that goes to the folder the gate is for, from wherever the agent is: npx looks for
	// shallowlint from there.
	enter func(folder string) string
	// folder is what the hook is told about that folder: "" when the agent's program tells it by itself.
	folder string
}

// Agents are the programs the gate can be installed for.
var Agents = []Agent{
	{
		Name: "claude", File: ".claude/settings.json",
		enter: func(string) string { return `cd "$CLAUDE_PROJECT_DIR"` },
	},
	{
		Name: "codex", File: ".codex/hooks.json",
		enter: func(folder string) string {
			inside, _ := git.Line(folder, "rev-parse", "--show-prefix")
			return `cd "` + strings.TrimSuffix("$(git rev-parse --show-toplevel)/"+inside, "/") + `"`
		},
		folder: " .",
		Note:   "Codex runs them once you trust them: open the project in Codex and type /hooks.",
	},
}

// Install writes the gate's hooks into the agent's settings in a folder, keeping what is there; it returns the events it
// set, none when they were set already.
func (a Agent) Install(root string) ([]string, error) {
	file := filepath.Join(root, filepath.FromSlash(a.File))
	settings := jsjson.NewObject()
	before, err := os.ReadFile(file)
	if err == nil {
		parsed, err := jsjson.Parse(before)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", a.File, err)
		}
		object, ok := parsed.(*jsjson.Object)
		if !ok {
			return nil, fmt.Errorf("%s is not an object", a.File)
		}
		settings = object
	}
	hooks := jsjson.NewObject()
	if value, ok := settings.Get("hooks"); ok && value != nil {
		object, ok := value.(*jsjson.Object)
		if !ok {
			return nil, fmt.Errorf("hooks in %s is not an object", a.File)
		}
		hooks = object
	}
	var set []string
	for _, pair := range [][2]string{{"SessionStart", "session-start"}, {"Stop", "stop"}} {
		event, command := pair[0], a.enter(root)+" && npx shallowlint hook "+pair[1]+a.folder
		var entries []jsjson.Value
		if value, ok := hooks.Get(event); ok && value != nil {
			list, ok := value.([]jsjson.Value)
			if !ok {
				return nil, fmt.Errorf("hooks.%s in %s is not an array", event, a.File)
			}
			entries = list
		}
		if hook := gateHook(entries); hook != nil {
			// Only what an earlier version wrote is brought up to date: anything else is the person's own way to run it.
			if written, _ := hook.Get("command"); written != "npx shallowlint hook "+pair[1] {
				continue
			}
			hook.Set("command", command)
		} else {
			hook := jsjson.NewObject()
			hook.Set("type", "command")
			hook.Set("command", command)
			entry := jsjson.NewObject()
			entry.Set("hooks", []jsjson.Value{hook})
			hooks.Set(event, append(slices.Clone(entries), entry))
		}
		set = append(set, event)
	}
	if len(set) == 0 {
		return nil, nil
	}
	settings.Set("hooks", hooks)
	like := before
	if len(like) == 0 {
		// A new file is indented as the repository's own are, so that its formatter leaves it alone.
		like, _ = os.ReadFile(filepath.Join(root, "package.json"))
	}
	out, err := jsjson.MarshalLike(like, settings)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(file), 0o777); err != nil {
		return nil, err
	}
	return set, os.WriteFile(file, append(out, '\n'), 0o666)
}

// gateHook is the hook among an event's entries that runs the gate; nil when none does.
func gateHook(entries []jsjson.Value) *jsjson.Object {
	for _, entry := range entries {
		object, ok := entry.(*jsjson.Object)
		if !ok {
			continue
		}
		value, _ := object.Get("hooks")
		list, _ := value.([]jsjson.Value)
		for _, hook := range list {
			if h, ok := hook.(*jsjson.Object); ok {
				command, _ := h.Get("command")
				if text, ok := command.(string); ok && strings.Contains(text, "shallowlint hook") {
					return h
				}
			}
		}
	}
	return nil
}
