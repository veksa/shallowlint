package gate

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/veksa/shallowlint/internal/model"
	"github.com/veksa/shallowlint/internal/ratchet"
	"github.com/veksa/shallowlint/internal/rules"
)

// project is a repository where every `src/*.txt` lists its findings, a line `key=metric` each; one with a `{` in it
// does not parse.
type project struct {
	t      *testing.T
	folder string
	checks int
}

func newProject(t *testing.T, files map[string]string) *project {
	t.Helper()
	folder, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	p := &project{t: t, folder: filepath.Join(folder, "repo")}
	for name, text := range files {
		p.write(name, text)
	}
	p.git("init", "--quiet", "-b", "main")
	p.commit("start")
	return p
}

func (p *project) write(name, text string) {
	p.t.Helper()
	file := filepath.Join(p.folder, name)
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		p.t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
		p.t.Fatal(err)
	}
}

func (p *project) git(args ...string) string {
	p.t.Helper()
	command := exec.Command("git", append([]string{"-c", "user.name=test", "-c", "user.email=test@example.com",
		"-c", "commit.gpgsign=false"}, args...)...)
	command.Dir = p.folder
	out, err := command.CombinedOutput()
	if err != nil {
		p.t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func (p *project) commit(message string) {
	p.t.Helper()
	p.git("add", ".")
	p.git("commit", "--quiet", "-m", message)
}

func analyse(folder string) (ratchet.Found, error) {
	files, err := filepath.Glob(filepath.Join(folder, "src", "*.txt"))
	if err != nil {
		return ratchet.Found{}, err
	}
	var found ratchet.Found
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			return ratchet.Found{}, err
		}
		name := "src/" + filepath.Base(file)
		if strings.Contains(string(data), "{") {
			found.Unparsed = append(found.Unparsed, model.Unparsed{File: name, Line: 2, Column: 3, Message: "'}' expected."})
			continue
		}
		for _, row := range strings.Fields(string(data)) {
			key, metric, _ := strings.Cut(row, "=")
			value, err := strconv.Atoi(metric)
			if err != nil {
				return ratchet.Found{}, err
			}
			found.Findings = append(found.Findings, rules.Finding{Rule: rules.DeadExport, Key: key, Severity: "warning", Message: key + " is dead",
				File: name, Line: 1, Column: 1, Notes: []rules.Note{}, Metric: value})
		}
	}
	return found, nil
}

func (p *project) check(folder, now, start string) (ratchet.Result, bool) {
	p.checks++
	found, err := analyse(folder)
	if err != nil {
		p.t.Fatal(err)
	}
	result, err := ratchet.Run(found, ratchet.Options{Root: folder, WorkspaceRoot: folder, Base: &start, Action: ratchet.Check, AnalyseAt: analyse})
	if err != nil {
		p.t.Fatal(err)
	}
	return result, true
}

func (p *project) start(input Input) string {
	p.t.Helper()
	told, err := Start(p.folder, input)
	if err != nil {
		p.t.Fatal(err)
	}
	return told
}

func (p *project) stop(input Input) Answer {
	p.t.Helper()
	answer, err := Stop(p.folder, input, p.check)
	if err != nil {
		p.t.Fatal(err)
	}
	if answer == nil {
		return Answer{}
	}
	return *answer
}

// blocks checks that a stop is blocked for these findings, in this order, and for no others.
func (p *project) blocks(answer Answer, keys ...string) {
	p.t.Helper()
	var got []string
	for _, line := range strings.Split(answer.Reason, "\n") {
		if key, ok := strings.CutPrefix(line, "   = key: "); ok {
			got = append(got, key)
		}
	}
	if answer.Decision != "block" || !reflect.DeepEqual(got, keys) {
		p.t.Errorf("blocked for %v, want %v: %+v", got, keys, answer)
	}
}

func (p *project) passes(answer Answer) {
	p.t.Helper()
	if answer != (Answer{}) {
		p.t.Errorf("got %+v, want nothing", answer)
	}
}

var one, two = Input{Session: "one", Source: "startup"}, Input{Session: "two", Source: "startup"}

func TestStopBlocksForWhatTheSessionAddedOrMadeWorseOnce(t *testing.T) {
	t.Parallel()
	p := newProject(t, map[string]string{"src/a.txt": "old=1 grows=1", "src/b.txt": "other=1"})
	p.passes(Answer{Reason: p.start(one)})
	p.passes(p.stop(one))
	if p.checks != 0 {
		t.Errorf("%d checks of a tree that did not change", p.checks)
	}

	p.write("src/c.txt", "added=1")
	p.write("src/b.txt", "other=1 grows=2")
	p.write("src/a.txt", "old=1")
	blocked := p.stop(one)
	p.blocks(blocked, "grows", "added")
	for _, want := range []string{"worse than the code the session started with: 1 → 2", "new: not in the code the session started with",
		"  - `dead-export`: delete what nothing reaches", "Older findings in the files this session changed:\n- dead-export: old is dead (src/a.txt:1)\n" +
			"- dead-export: other is dead (src/b.txt:1)\nThey block nothing."} {
		if !strings.Contains(blocked.Reason, want) {
			t.Errorf("no %q in\n%s", want, blocked.Reason)
		}
	}
	if strings.Contains(blocked.Reason, "`field-leak`") {
		t.Error("advice on a rule that did not fire")
	}
	if got := p.stop(one); got != (Answer{SystemMessage: "shallowlint: 2 new or worse findings remain; not blocking again"}) {
		t.Errorf("second stop: %+v", got)
	}
	// One of the two fixed: the agent is getting somewhere, so the other one blocks again.
	p.write("src/c.txt", "")
	p.blocks(p.stop(one), "grows")
	p.git("checkout", "--quiet", "--", ".")
	p.passes(p.stop(one))
}

func TestASessionThatGoesOnKeepsItsStart(t *testing.T) {
	t.Parallel()
	for _, source := range []string{"compact", "resume"} {
		p := newProject(t, map[string]string{"src/a.txt": ""})
		p.start(one)
		p.write("src/a.txt", "added=1")
		p.commit("the agent's own")
		p.start(Input{Session: "one", Source: source})
		p.blocks(p.stop(one), "added")
	}
	// Without an id nothing tells one session from the next.
	p := newProject(t, map[string]string{"src/a.txt": ""})
	p.start(Input{})
	p.write("src/a.txt", "added=1")
	p.start(Input{})
	p.passes(p.stop(Input{}))
	// The start is gone, as git drops what no branch holds after a while: the session begins again.
	p.start(one)
	notes, _ := storeOf(p.folder)
	known, _ := notes.session("one")
	known.Start = strings.Repeat("1", 40)
	if err := notes.keepSession("one", known); err != nil {
		t.Fatal(err)
	}
	p.start(one)
	p.passes(p.stop(one))
}

func TestWhatWasThereBeforeTheSessionIsNotItsOwn(t *testing.T) {
	t.Parallel()
	p := newProject(t, map[string]string{"src/a.txt": "", "src/staged.txt": ""})
	p.write("src/untracked.txt", "before=1")
	p.write("src/a.txt", "edited=1")
	p.write("src/staged.txt", "staged=1")
	p.git("add", "src/staged.txt")
	status := p.git("status", "--porcelain")
	p.start(one)
	if got := p.git("status", "--porcelain"); got != status {
		t.Errorf("status %q, was %q", got, status)
	}
	p.write("src/b.txt", "")
	p.passes(p.stop(one))
	p.write("src/untracked.txt", "before=2")
	p.blocks(p.stop(one), "before")
}

func TestOnlyAPersonLetsFindingsIn(t *testing.T) {
	t.Parallel()
	baseline := func(findings string) string { return `{"shallowlint":1,"findings":{` + findings + `}}` }
	p := newProject(t, map[string]string{"src/a.txt": "old=2 fixed=1", ratchet.BaselineFile: baseline(`"old":2,"fixed":1`)})
	p.start(one)
	// What `--shrink` does: a finding fixed, another one better.
	p.write("src/a.txt", "old=1")
	p.write(ratchet.BaselineFile, baseline(`"old":1`))
	if got := p.stop(one); got.Decision != "" {
		t.Errorf("a shrunk baseline: %+v", got)
	}

	p.write("src/b.txt", "added=1 more=1")
	p.write(ratchet.BaselineFile, baseline(`"old":1,"added":1`))
	moved := p.stop(one)
	p.blocks(moved, "more")
	if !strings.HasPrefix(moved.Reason, "shallowlint: this session added findings to .shallowlint-baseline.json. Only a person moves the gate") {
		t.Errorf("reason %q", moved.Reason)
	}
	if got := p.stop(one).SystemMessage; got != "shallowlint: this session added findings to .shallowlint-baseline.json, 1 new or worse finding remains; not blocking again" {
		t.Errorf("second stop %q", got)
	}

	// Once the baseline is back, the finding it let in counts again.
	p.write(ratchet.BaselineFile, baseline(`"old":1`))
	p.blocks(p.stop(one), "added", "more")
	p.write("src/b.txt", "")
	p.write("shallowlint.config.json", `{"heldInMind": 9}`)
	if got := p.stop(one); !strings.HasPrefix(got.Reason, "shallowlint: this session changed the shallowlint config. ") {
		t.Errorf("a new config: %+v", got)
	}
	p.write("shallowlint.config.json", `{"heldInMind": `)
	if got := p.stop(one); !strings.HasPrefix(got.Reason, "shallowlint: this session changed the shallowlint config. ") {
		t.Errorf("a broken config: %+v", got)
	}
	p.git("rm", "--quiet", "--cached", ratchet.BaselineFile)
	if err := os.Remove(filepath.Join(p.folder, ratchet.BaselineFile)); err != nil {
		t.Fatal(err)
	}
	if got := p.stop(one); !strings.HasPrefix(got.Reason, "shallowlint: this session changed the shallowlint config and deleted .shallowlint-baseline.json. ") {
		t.Errorf("no baseline: %+v", got)
	}
}

func TestTheConfigInPackageJSONMovesTheGateAndTheRestOfTheFileDoesNot(t *testing.T) {
	t.Parallel()
	p := newProject(t, map[string]string{"package.json": `{"name":"app","shallowlint":{"heldInMind":9}}`})
	p.start(one)
	p.write("package.json", `{ "name": "app", "version": "2.0.0", "shallowlint": { "heldInMind": 9 } }`)
	p.passes(p.stop(one))
	p.write("package.json", `{"name":"app"}`)
	if got := p.stop(one); got.Decision != "block" {
		t.Errorf("got %+v", got)
	}
}

func TestStopChecksTheWorktreeTheAgentWorksIn(t *testing.T) {
	t.Parallel()
	p := newProject(t, map[string]string{"src/a.txt": "", "deep/src/x.txt": ""})
	p.write("src/a.txt", "before=1")
	p.commit("a finding")
	p.start(one)
	side := filepath.Join(filepath.Dir(p.folder), "side")
	p.git("worktree", "add", "--quiet", "-b", "side", side, "HEAD~1")
	there := Input{Session: "one", Folder: filepath.Join(side, "src")}
	p.passes(p.stop(there))

	if err := os.WriteFile(filepath.Join(side, "src", "a.txt"), []byte("added=1"), 0o644); err != nil {
		t.Fatal(err)
	}
	command := exec.Command("git", "-c", "user.name=test", "-c", "user.email=test@example.com", "-c", "commit.gpgsign=false", "commit", "--quiet", "-am", "side")
	command.Dir = side
	if out, err := command.CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	blocked := p.stop(there)
	p.blocks(blocked, "added")
	if !strings.Contains(blocked.Reason, "since this session started. In "+filepath.ToSlash(side)+":") {
		t.Errorf("reason %q", blocked.Reason)
	}
	// Another repository is not this session's.
	p.passes(p.stop(Input{Session: "one", Folder: newProject(t, map[string]string{"src/a.txt": "x=1"}).folder}))
}

func TestTheNextSessionIsToldWhatWasLeft(t *testing.T) {
	t.Parallel()
	p := newProject(t, map[string]string{"src/a.txt": ""})
	p.start(one)
	p.write("src/a.txt", "left=1 fixed=1")
	p.blocks(p.stop(one), "left", "fixed")
	p.write("src/a.txt", "left=2")
	p.stop(one)
	p.commit("one")

	want := "shallowlint: earlier sessions in this folder added these findings and left them:\n- dead-export: left is dead (src/a.txt:1)\n"
	if told := p.start(two); !strings.HasPrefix(told, want) {
		t.Errorf("told %q", told)
	}
	if told := p.start(Input{Session: "two", Source: "resume"}); told != "" {
		t.Errorf("told again on resume: %q", told)
	}
	if told := p.start(Input{Session: "two", Source: "compact"}); !strings.HasPrefix(told, want) {
		t.Errorf("told after compaction: %q", told)
	}
	// A person let it in.
	p.write(ratchet.BaselineFile, `{"shallowlint":1,"findings":{"left":2}}`)
	if told := p.start(Input{Session: "three"}); told != "" {
		t.Errorf("told of a finding in the baseline: %q", told)
	}
	p.write(ratchet.BaselineFile, `{"shallowlint":1,"findings":{"left":1}}`)
	if told := p.start(Input{Session: "four"}); told == "" {
		t.Error("not told of a finding worse than the baseline")
	}
	p.write("src/a.txt", "")
	p.stop(two)
	if told := p.start(Input{Session: "five"}); told != "" {
		t.Errorf("told of a finding that is fixed: %q", told)
	}
}

func TestOlderFindingsInChangedFilesAreShownOnceAndBlockNothing(t *testing.T) {
	t.Parallel()
	old := make([]string, 12)
	for i := range old {
		old[i] = fmt.Sprintf("old%02d=1", i)
	}
	p := newProject(t, map[string]string{"src/a.txt": strings.Join(old, " "), "src/b.txt": "elsewhere=1"})
	p.start(one)
	p.write("src/a.txt", strings.Join(old, "\n"))
	got := p.stop(one)
	if got.Decision != "" || !strings.HasPrefix(got.SystemMessage, "shallowlint: nothing new or worse. Older findings in the files this session changed:\n- dead-export: old00 is dead (src/a.txt:1)\n") ||
		!strings.HasSuffix(got.SystemMessage, "- … and 2 more\n") || strings.Contains(got.SystemMessage, "elsewhere") {
		t.Errorf("got %+v", got)
	}
	p.passes(p.stop(one))
}

// A file that stops parsing hides its findings, so the gate does not let it pass for a clean one.
func TestStopBlocksForAFileTheSessionBroke(t *testing.T) {
	t.Parallel()
	p := newProject(t, map[string]string{"src/a.txt": "old=1", "src/b.txt": "hidden=1 {"})
	p.start(one)
	p.write("src/a.txt", "old=1 added=1 {")
	blocked := p.stop(one)
	want := "shallowlint: files that no longer parse since this session started, so nothing in them is checked. Mend them, unless another " +
		"session working in this folder is in the middle of an edit.\n- " + filepath.Join(p.folder, "src", "a.txt") + ":2:3: '}' expected.\n"
	if blocked.Decision != "block" || strings.TrimSpace(blocked.Reason) != strings.TrimSpace(want) {
		t.Errorf("got %+v, want %s", blocked, want)
	}
	if got := p.stop(one); got != (Answer{SystemMessage: "shallowlint: 1 file does not parse; not blocking again"}) {
		t.Errorf("second stop: %+v", got)
	}
	p.write("src/a.txt", "old=1 added=1")
	p.blocks(p.stop(one), "added")

	// Mended by the session, the other file shows what it had before.
	p.write("src/a.txt", "old=1")
	p.write("src/b.txt", "hidden=1")
	if got := p.stop(one); got.Decision != "" || !strings.Contains(got.SystemMessage, "- dead-export: hidden is dead (src/b.txt:1)") {
		t.Errorf("mended: %+v", got)
	}
}

func TestStopSaysWhenTheCheckCouldNotRun(t *testing.T) {
	t.Parallel()
	p := newProject(t, map[string]string{"src/a.txt": ""})
	p.start(one)
	p.write("src/a.txt", "added=1")
	answer, err := Stop(p.folder, one, func(string, string, string) (ratchet.Result, bool) { return ratchet.Result{}, false })
	if err == nil || answer == nil || *answer != (Answer{SystemMessage: "shallowlint: the check could not run, the gate is open"}) {
		t.Errorf("got %+v, %v", answer, err)
	}
	if answer, err := Stop(p.folder, Input{Session: "never started"}, p.check); answer != nil || err != nil {
		t.Errorf("a session with no start: %+v, %v", answer, err)
	}
	outside := t.TempDir()
	if told, err := Start(outside, one); told != "" || err != nil {
		t.Errorf("outside git: %q, %v", told, err)
	}
}

func TestALongReasonKeepsTheAdvice(t *testing.T) {
	t.Parallel()
	p := newProject(t, map[string]string{"src/a.txt": ""})
	p.start(one)
	var many strings.Builder
	for i := range 200 {
		fmt.Fprintf(&many, "finding%03d=1\n", i)
	}
	p.write("src/a.txt", many.String())
	reason := p.stop(one).Reason
	if len(reason) > 9_000 || !strings.Contains(reason, "more: `npx shallowlint --base ") || !strings.Contains(reason, "Fix them at the root") {
		t.Errorf("%d characters:\n%s", len(reason), reason)
	}
}
