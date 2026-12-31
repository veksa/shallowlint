package gate

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// commands are the hook commands an agent's settings hold for an event.
func commands(t *testing.T, file, event string) []string {
	t.Helper()
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	var settings struct {
		Hooks map[string][]struct {
			Hooks []struct{ Type, Command string }
		}
	}
	if err := json.Unmarshal(data, &settings); err != nil {
		t.Fatal(err)
	}
	var all []string
	for _, entry := range settings.Hooks[event] {
		for _, hook := range entry.Hooks {
			if hook.Type != "command" {
				t.Errorf("type %q", hook.Type)
			}
			all = append(all, hook.Command)
		}
	}
	return all
}

func agentNamed(name string) Agent {
	return Agents[slices.IndexFunc(Agents, func(a Agent) bool { return a.Name == name })]
}

func TestInstallKeepsWhatIsThereAndBringsItsOwnOldCommandUpToDate(t *testing.T) {
	folder := t.TempDir()
	file := filepath.Join(folder, ".claude", "settings.json")
	write := func(text string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	install := func(want ...string) {
		t.Helper()
		if set, err := agentNamed("claude").Install(folder); err != nil || !reflect.DeepEqual(set, want) {
			t.Errorf("set %v, %v, want %v", set, err, want)
		}
	}
	const start, stop = `cd "$CLAUDE_PROJECT_DIR" && npx shallowlint hook session-start`, `cd "$CLAUDE_PROJECT_DIR" && npx shallowlint hook stop`

	write(`{"permissions":{"allow":["Bash(ls)"]},"hooks":{"Stop":[{"hooks":[{"type":"command","command":"echo bye"}]}]}}`)
	install("SessionStart", "Stop")
	install()
	if got := commands(t, file, "Stop"); !reflect.DeepEqual(got, []string{"echo bye", stop}) {
		t.Errorf("Stop %v", got)
	}
	if got := commands(t, file, "SessionStart"); !reflect.DeepEqual(got, []string{start}) {
		t.Errorf("SessionStart %v", got)
	}
	var kept struct{ Permissions struct{ Allow []string } }
	if data, err := os.ReadFile(file); err != nil || json.Unmarshal(data, &kept) != nil || !reflect.DeepEqual(kept.Permissions.Allow, []string{"Bash(ls)"}) {
		t.Errorf("permissions %v", kept)
	}

	// What shallowlint wrote before 0.6 looked for itself in the folder the agent happened to be in.
	write(`{"hooks":{"SessionStart":[{"hooks":[{"type":"command","command":"npx shallowlint hook session-start"}]}],` +
		`"Stop":[{"hooks":[{"type":"command","command":"cd web && npx shallowlint hook stop","timeout":300}]}]}}`)
	install("SessionStart")
	if got := commands(t, file, "SessionStart"); !reflect.DeepEqual(got, []string{start}) {
		t.Errorf("SessionStart %v", got)
	}
	if got := commands(t, file, "Stop"); !reflect.DeepEqual(got, []string{"cd web && npx shallowlint hook stop"}) {
		t.Errorf("a person's own command: %v", got)
	}

	// The lines nobody changed stay as they were, indented as the person has them.
	const tabs = "{\n\t\"hooks\": {\n\t\t\"SessionStart\": [\n\t\t\t{\n\t\t\t\t\"hooks\": [\n\t\t\t\t\t{\n\t\t\t\t\t\t\"command\": \"npx shallowlint hook session-start\"\n\t\t\t\t\t}\n\t\t\t\t]\n\t\t\t}\n\t\t],\n" +
		"\t\t\"Stop\": [\n\t\t\t{\n\t\t\t\t\"hooks\": [\n\t\t\t\t\t{\n\t\t\t\t\t\t\"command\": \"cd web && npx shallowlint hook stop\"\n\t\t\t\t\t}\n\t\t\t\t]\n\t\t\t}\n\t\t]\n\t}\n}\n"
	write(tabs)
	install("SessionStart")
	want := strings.Replace(tabs, "npx shallowlint hook session-start", `cd \"$CLAUDE_PROJECT_DIR\" && npx shallowlint hook session-start`, 1)
	if data, err := os.ReadFile(file); err != nil || string(data) != want {
		t.Errorf("got\n%s\nwant\n%s", data, want)
	}

	for _, text := range []string{"[]", `{"hooks":[]}`, `{"hooks":{"Stop":{}}}`, "{"} {
		write(text)
		if _, err := agentNamed("claude").Install(folder); err == nil {
			t.Errorf("%s: no error", text)
		}
		if data, err := os.ReadFile(file); err != nil || string(data) != text {
			t.Errorf("%s became %s", text, data)
		}
	}
}

// A formatter that checks the JSON of the repository has nothing to change in the file.
func TestANewSettingsFileIsIndentedAsThePackageIs(t *testing.T) {
	folder := newProject(t, map[string]string{"package.json": "{\n\t\"name\": \"app\"\n}\n"}).folder
	for _, agent := range Agents {
		if _, err := agent.Install(folder); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(filepath.Join(folder, filepath.FromSlash(agent.File)))
		if err != nil || !strings.HasPrefix(string(data), "{\n\t\"hooks\": {\n\t\t\"SessionStart\": [\n\t\t\t{\n") {
			t.Errorf("%s: %v\n%s", agent.File, err, data)
		}
	}
}

// Codex does not tell a hook where the project is: the command finds the folder from the root of the repository.
func TestTheCodexCommandEntersTheFolderTheGateIsFor(t *testing.T) {
	p := newProject(t, map[string]string{"web app/package.json": "{}", "docs/readme.md": ""})
	for _, inside := range []string{"", "web app"} {
		folder := filepath.Join(p.folder, inside)
		codex := agentNamed("codex")
		if _, err := codex.Install(folder); err != nil {
			t.Fatal(err)
		}
		for event, name := range map[string]string{"SessionStart": "session-start", "Stop": "stop"} {
			got := commands(t, filepath.Join(folder, ".codex", "hooks.json"), event)
			if want := codex.enter(folder) + " && npx shallowlint hook " + name + " ."; !reflect.DeepEqual(got, []string{want}) {
				t.Errorf("%s: %v", event, got)
			}
		}
		// git says where the shell is: a shell on Windows writes paths of its own kind.
		shell := exec.Command("sh", "-c", codex.enter(folder)+" && git rev-parse --show-toplevel --show-prefix")
		shell.Dir = filepath.Join(p.folder, "docs")
		out, err := shell.CombinedOutput()
		top, prefix, _ := strings.Cut(string(out), "\n")
		if err != nil || top != filepath.ToSlash(p.folder) || strings.TrimSuffix(strings.TrimSpace(prefix), "/") != inside {
			t.Errorf("%q enters %q, %v", codex.enter(folder), out, err)
		}
	}
}
