package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode/utf16"

	"github.com/veksa/shallowlint"
	"github.com/veksa/shallowlint/internal/config"
	"github.com/veksa/shallowlint/internal/jsjson"
	"github.com/veksa/shallowlint/internal/ratchet"
	"github.com/veksa/shallowlint/internal/report"
	"github.com/veksa/shallowlint/internal/rules"
)

// agentsBlock is the block for AGENTS.md or CLAUDE.md; the README shows the same text.
const agentsBlock = "- Run `npx shallowlint` to check the code's structure.\n" +
	"- Fix what it flags at the root, not with mechanical moves that hide it.\n" +
	"  - `module-cycle`, `tangle`: which layer should each module sit on? Which module should know about which?\n" +
	"  - `field-leak`, `shallow-module`: why do these fields and functions exist, and how are they used? Can they go\n" +
	"    behind a narrow interface? Fix the leaks of one type together, not one at a time.\n" +
	"  - `shared-mutable-state`, `layers`: which module should own this state? Which way should the dependency point?\n" +
	"  - `dead-export`: delete what nothing reaches, with its tests; if a framework starts it, list it as an entry.\n" +
	"  - `dead-member`: delete the methods nothing calls, with their tests; if a framework calls one by name, say so in the code.\n" +
	"  - `duplicate-code`: which module should own this code? Keep one copy there and call it from each place.\n" +
	"  - `cloned-module`: what do these modules have in common? Write it once and let each pass in what is its own.\n" +
	"  - `twin-constant`: which module owns this name? Import its constant everywhere; across languages, share one file or generate one side.\n" +
	"  - `scattered-env`: read the variable once, in one config module with one default, and pass the value on.\n" +
	"  - `dead-handler`: is this message still meant to happen? Dispatch it where it happens, or delete it with its handlers.\n" +
	"  - `write-only-state`: who was meant to read this? Use the value there, or delete the field with the code that writes it.\n" +
	"  - `unused-option`: does anyone need this choice? Delete the parameter and keep its default in the body.\n" +
	"  - `undeclared-dependency`: add the package to the package.json of the code that imports it, or stop importing it.\n"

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

type hookInput struct {
	SessionID *string `json:"session_id"`
	Cwd       *string `json:"cwd"`
}

type session struct {
	// Root is the folder the session started in: the stop checks it, wherever the agent has moved since.
	Root    string  `json:"root"`
	Start   string  `json:"start"`
	Gate    string  `json:"gate"`
	Blocked *string `json:"blocked"`
}

const maxReason = 12_000

func gitOutput(cwd string, args ...string) (string, bool) {
	cmd := exec.Command("git", args...)
	cmd.Dir = cwd
	out, err := cmd.Output()
	if err != nil {
		return "", false
	}
	return strings.TrimSpace(string(out)), true
}

func sessionFile(root string, input hookInput) string {
	common, ok := gitOutput(root, "rev-parse", "--git-common-dir")
	if !ok {
		return ""
	}
	id := "default"
	if input.SessionID != nil {
		id = *input.SessionID
	}
	var safe strings.Builder
	for _, r := range id {
		switch {
		case r == '_' || r == '.' || r == '-' || r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z':
			safe.WriteRune(r)
		case r > 0xFFFF:
			// Two UTF-16 units, two replacements, as replaceAll on a JavaScript string does.
			safe.WriteString("__")
		default:
			safe.WriteByte('_')
		}
	}
	base := common
	if !filepath.IsAbs(base) {
		base = filepath.Join(root, common)
	}
	return filepath.Join(base, "shallowlint", "sessions", safe.String()+".json")
}

func readSession(file string) *session {
	data, err := os.ReadFile(file)
	if err != nil {
		return nil
	}
	var s session
	if json.Unmarshal(data, &s) != nil {
		return nil
	}
	return &s
}

func writeSession(file string, s session) {
	out, err := jsjson.Marshal(s)
	if err != nil {
		panic(err)
	}
	if err := os.MkdirAll(filepath.Dir(file), 0o777); err != nil {
		panic(err)
	}
	if err := os.WriteFile(file, append(out, '\n'), 0o666); err != nil {
		panic(err)
	}
}

// gateHash hashes the gate: the config as a person wrote it, where it lives, and the baseline file's bytes. Not the
// defaults: a new version of shallowlint that changes them does not move the gate a person set.
func gateHash(loaded config.LoadedConfig, baselineFile string) string {
	baseline, _ := os.ReadFile(baselineFile)
	settings, err := jsjson.Marshal([]any{loaded.Source, loaded.Own})
	if err != nil {
		panic(err)
	}
	h := sha256.New()
	h.Write(settings)
	h.Write([]byte{0})
	h.Write(baseline)
	return hex.EncodeToString(h.Sum(nil))
}

func startSession(root string, input hookInput, gate string) {
	file := sessionFile(root, input)
	if file == "" {
		return
	}
	start, _ := gitOutput(root, "stash", "create")
	if start == "" {
		start, _ = gitOutput(root, "rev-parse", "--verify", "--quiet", "HEAD")
	}
	if start == "" {
		return
	}
	writeSession(file, session{Root: root, Start: start, Gate: gate})
}

type blockOutput struct {
	Decision string `json:"decision"`
	Reason   string `json:"reason"`
}

type messageOutput struct {
	SystemMessage string `json:"systemMessage"`
}

// sliceUnits is String.prototype.slice(0, n): n UTF-16 units, a split pair left as a lone surrogate (written as U+FFFD).
func sliceUnits(text string, n int) string {
	units := utf16.Encode([]rune(text))
	if len(units) <= n {
		return text
	}
	return string(utf16.Decode(units[:n]))
}

func unitLength(text string) int { return len(utf16.Encode([]rune(text))) }

func stopSession(root string, input hookInput, gate string, check func(start string) (*ratchet.Result, int)) any {
	file := sessionFile(root, input)
	if file == "" {
		return nil
	}
	s := readSession(file)
	if s == nil {
		return nil
	}
	moved := s.Gate != gate
	var result *ratchet.Result
	if !moved {
		result, _ = check(s.Start)
		if result == nil {
			return messageOutput{"shallowlint: the check could not run, the gate is open"}
		}
	}
	var blocking []ratchet.Judged
	if result != nil {
		for _, finding := range result.Comparison.Findings {
			if ratchet.Failing(finding) {
				blocking = append(blocking, finding)
			}
		}
	}
	if !moved && len(blocking) == 0 {
		if s.Blocked != nil {
			s.Blocked = nil
			writeSession(file, *s)
		}
		return nil
	}
	subject := "gate"
	if !moved {
		lines := make([]string, len(blocking))
		for i, finding := range blocking {
			lines[i] = finding.Key + "=" + strconv.Itoa(finding.Metric)
		}
		slices.Sort(lines)
		subject = strings.Join(lines, "\n")
	}
	sum := sha256.Sum256([]byte(subject))
	fingerprint := hex.EncodeToString(sum[:])
	if s.Blocked != nil && *s.Blocked == fingerprint {
		if moved {
			return messageOutput{"shallowlint: the config or the baseline changed in this session; not blocking again"}
		}
		remains := "findings remain"
		if len(blocking) == 1 {
			remains = "finding remains"
		}
		return messageOutput{"shallowlint: " + strconv.Itoa(len(blocking)) + " new or worse " + remains + "; not blocking again"}
	}
	s.Blocked = &fingerprint
	writeSession(file, *s)
	if moved {
		return blockOutput{"block", "shallowlint: this session changed the shallowlint config or .shallowlint-baseline.json. " +
			"Only a person moves the gate: restore them and fix the findings instead, or ask the user to make that change."}
	}
	reason := "shallowlint found structural findings that are new or worse since this session started:\n\n" +
		report.FormatComparison(result.Comparison, true, false) + "\n" + agentsBlock
	if unitLength(reason) > maxReason {
		reason = sliceUnits(reason, maxReason) + "\n…"
	}
	return blockOutput{"block", reason}
}

// hook is `hook session-start|stop [path]`, the agent gate. It never fails the session: problems go to stderr and the
// exit code is 0; a block is Claude Code's JSON on stdout.
func hook(event, target *string, io Io) int {
	if event == nil || (*event != "session-start" && *event != "stop") {
		io.Err("hook needs an event: session-start or stop\n")
		return 2
	}
	var input hookInput
	text := ""
	if io.Input != nil {
		text = io.Input()
	}
	if jsjson.Trim(text) != "" {
		if json.Unmarshal([]byte(text), &input) != nil {
			// Not JSON: run with the defaults.
			input = hookInput{}
		}
	}
	folder := "."
	if target != nil {
		folder = *target
	} else if input.Cwd != nil {
		folder = *input.Cwd
	}
	root := resolvePath(folder)
	if _, err := os.Stat(root); err != nil {
		return 0
	}
	if *event == "stop" && target == nil {
		// The agent may have changed folder since the start: the gate is the one of the folder it started in.
		if s := readSession(sessionFile(root, input)); s != nil && s.Root != "" {
			if _, err := os.Stat(s.Root); err == nil {
				root = s.Root
			}
		}
	}
	loaded, err := config.Load(root)
	if err != nil {
		if configError, ok := err.(*config.ConfigError); ok {
			io.Err("shallowlint: config error: " + configError.Message + "\n")
			return 0
		}
		panic(err)
	}
	real, err := filepath.EvalSymlinks(root)
	if err != nil {
		panic(err)
	}
	gate := gateHash(loaded, filepath.Join(real, ratchet.BaselineFile))
	if *event == "session-start" {
		startSession(root, input, gate)
		return 0
	}
	quiet := Io{Out: func(string) {}, Err: io.Err}
	output := stopSession(root, input, gate, func(start string) (*ratchet.Result, int) {
		return checkFolder(root, loaded.Config, quiet, checkOptions{cache: true, base: &start, action: ratchet.Check})
	})
	if output != nil {
		out, err := jsjson.Marshal(output)
		if err != nil {
			panic(err)
		}
		io.Out(string(out) + "\n")
	}
	return 0
}
