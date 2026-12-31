// Package gate keeps an agent from leaving the structure of a repository worse than it was when its session began. The
// hooks of Claude Code and of Codex run it: Start when a session starts, Stop each time the agent is about to stop.
package gate

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/veksa/shallowlint/internal/git"
	"github.com/veksa/shallowlint/internal/model"
	"github.com/veksa/shallowlint/internal/ratchet"
)

// Input is what a hook gets on stdin.
type Input struct {
	Session string `json:"session_id"`
	// Folder is where the agent is now.
	Folder string `json:"cwd"`
	// Source is why the session starts: startup, resume, clear, compact or fork.
	Source string `json:"source"`
}

// Answer is what a stop hook prints.
type Answer struct {
	Decision      string `json:"decision,omitempty"`
	Reason        string `json:"reason,omitempty"`
	SystemMessage string `json:"systemMessage,omitempty"`
}

// Check compares the findings of a folder with those it had at a revision, start. now is a commit of the folder's files
// as they are. False when it could not run.
type Check func(folder, now, start string) (ratchet.Result, bool)

// Start notes where a session begins and returns what to tell the agent. A session that goes on — after its context was
// compacted, or resumed — keeps the start it had: what it did before is its own.
func Start(folder string, input Input) (string, error) {
	notes, ok := storeOf(folder)
	if !ok {
		return "", nil
	}
	known, ok := notes.session(input.Session)
	if ok && input.Session != "" && known.Root == folder {
		_, err := git.Line(folder, "rev-parse", "--verify", "--quiet", known.Start+"^{commit}")
		ok = err == nil
	} else {
		ok = false
	}
	if !ok {
		start, err := ratchet.Snapshot(folder)
		if err != nil {
			return "", err
		}
		began := session{Root: folder, Began: time.Now().Format(time.RFC3339), Start: start}
		if err := notes.keepSession(input.Session, began); err != nil {
			return "", err
		}
	}
	notes.forgetSessions()
	if input.Source == "resume" {
		// The agent has its context, with what it was told at the start.
		return "", nil
	}
	return leftText(folder, notes.leftovers()), nil
}

// Stop checks what the session changed and returns the answer for the agent: a block while there are findings that are
// new or worse since the session began, or files it broke, which hide theirs. The same ones block once, so a gate the
// agent cannot satisfy does not loop. nil when there is nothing to say.
func Stop(folder string, input Input, check Check) (*Answer, error) {
	notes, ok := storeOf(folder)
	if !ok {
		return nil, nil
	}
	known, ok := notes.session(input.Session)
	if !ok {
		return nil, nil
	}
	if info, err := os.Stat(known.Root); err == nil && info.IsDir() {
		folder = known.Root
	}
	var seen []view
	for _, place := range places(folder, known, input.Folder) {
		found, err := look(place, check)
		if err != nil {
			return &Answer{SystemMessage: "shallowlint: the check could not run, the gate is open"}, err
		}
		seen = append(seen, found)
	}
	if err := notes.keepLeftovers(leftBy(seen, notes.leftovers())); err != nil {
		return nil, err
	}
	answer := judge(seen, &known)
	return answer, notes.keepSession(input.Session, known)
}

// judge decides whether the agent may stop, and notes in the session what it was told.
func judge(seen []view, known *session) *Answer {
	var against, older []string
	for _, v := range seen {
		against = append(against, v.against()...)
		for _, finding := range v.older {
			older = append(older, v.folder+"\n"+finding.Key)
		}
	}
	if len(against) == 0 {
		known.Blocked = ""
		told := hash(older)
		if len(older) == 0 || known.Told == told {
			return nil
		}
		known.Told = told
		return &Answer{SystemMessage: "shallowlint: nothing new or worse. " + olderText(seen)}
	}
	if blocked := hash(against); known.Blocked != blocked {
		known.Blocked = blocked
		return &Answer{Decision: "block", Reason: reason(seen, known.Start)}
	}
	return &Answer{SystemMessage: "shallowlint: " + remains(seen) + "; not blocking again"}
}

func hash(lines []string) string {
	lines = slices.Sorted(slices.Values(lines))
	sum := sha256.Sum256([]byte(strings.Join(lines, "\n")))
	return hex.EncodeToString(sum[:])
}

// place is a folder to check, and the commit it began the session with.
type place struct{ folder, start string }

// places are the folder the session started in and, when the agent works in another worktree of the repository, the
// same folder there. That one began where its HEAD was when the session did, or where it was made.
func places(folder string, known session, now string) []place {
	all := []place{{folder, known.Start}}
	began, err := time.Parse(time.RFC3339, known.Began)
	if now == "" || err != nil {
		return all
	}
	there, ok := counterpart(folder, now)
	if !ok {
		return all
	}
	// The second before: git's log knows no smaller parts, and what happened in that second came after.
	start, err := git.Line(there, "rev-parse", "--verify", "--quiet", "HEAD@{"+began.Add(-time.Second).Format(time.RFC3339)+"}")
	if err != nil {
		return all
	}
	return append(all, place{there, start})
}

// counterpart is a folder of one worktree in the worktree another path is in; false when that is no other worktree of the
// same repository.
func counterpart(folder, other string) (string, bool) {
	const top = "--show-toplevel"
	here, err := git.Line(folder, "rev-parse", top)
	if err != nil {
		return "", false
	}
	there, err := git.Line(other, "rev-parse", top)
	if err != nil || there == here {
		return "", false
	}
	mine, ok := storeOf(folder)
	if !ok {
		return "", false
	}
	theirs, ok := storeOf(there)
	if !ok || !sameFolder(mine.folder, theirs.folder) {
		return "", false
	}
	inside, err := git.Line(folder, "rev-parse", "--show-prefix")
	if err != nil {
		return "", false
	}
	found := strings.TrimSuffix(there+"/"+inside, "/")
	info, err := os.Stat(found)
	return found, err == nil && info.IsDir()
}

// sameFolder compares the folders of two stores, which may not be there yet, by the ones they are in.
func sameFolder(one, other string) bool {
	a, errA := os.Stat(filepath.Dir(one))
	b, errB := os.Stat(filepath.Dir(other))
	return errA == nil && errB == nil && os.SameFile(a, b)
}

// view is what a stop saw in one place.
type view struct {
	place
	// checked: something changed there, so findings holds all that fire now.
	checked  bool
	findings []ratchet.Judged
	// failing are the findings the session added or made worse, older the others in the files it changed.
	failing, older []ratchet.Judged
	// broken are the files the session left with a syntax error.
	broken []model.Unparsed
	// loosened is how the session let more in, config what the config says now.
	loosened, config string
	let              *ratchet.Baseline
}

func look(p place, check Check) (view, error) {
	seen := view{place: p}
	now, err := ratchet.Snapshot(p.folder)
	if err != nil {
		return seen, err
	}
	if same, err := ratchet.SameFiles(p.folder, p.start, now); err != nil || same {
		return seen, err
	}
	before, err := settingsAt(p.folder, p.start)
	if err != nil {
		return seen, err
	}
	after := settingsIn(p.folder)
	seen.config = after.config
	seen.loosened, seen.let = loosened(before, after)
	result, ok := check(p.folder, now, p.start)
	if !ok {
		if seen.loosened != "" {
			return seen, nil
		}
		return seen, fmt.Errorf("no findings for %s", p.folder)
	}
	files, err := ratchet.ChangedFiles(p.folder, p.start, now)
	if err != nil {
		return seen, err
	}
	seen.checked, seen.findings, seen.broken = true, result.Comparison.Findings, result.Broken
	for _, finding := range seen.findings {
		switch {
		case ratchet.Changed(finding):
			// What the baseline lets in since then is about the settings, not about the finding.
			if !seen.let.Covers(finding.Key, finding.Metric) {
				seen.failing = append(seen.failing, finding)
			}
		case slices.Contains(files, finding.File):
			seen.older = append(seen.older, finding)
		}
	}
	return seen, nil
}

// against lists what the agent is blocked for in this place, a line each.
func (v view) against() []string {
	var lines []string
	if v.loosened != "" {
		lines = append(lines, v.folder+"\n"+v.loosened, v.config)
		for _, key := range v.let.Keys() {
			metric, _ := v.let.Get(key)
			lines = append(lines, fmt.Sprintf("%s=%v let in", key, metric))
		}
	}
	for _, finding := range v.failing {
		lines = append(lines, fmt.Sprintf("%s\n%s=%d", v.folder, finding.Key, finding.Metric))
	}
	for _, file := range v.broken {
		lines = append(lines, v.folder+"\n"+file.File+" does not parse")
	}
	return lines
}

// leftBy is what is still open of the leftovers after a stop: those that still fire, and what this session adds.
func leftBy(seen []view, left []leftover) []leftover {
	kept := slices.DeleteFunc(slices.Clone(left), func(l leftover) bool {
		if slices.ContainsFunc(seen, func(v view) bool { return v.checked && v.folder == l.Root }) {
			return true
		}
		_, err := os.Stat(l.Root)
		return err != nil
	})
	for _, v := range seen {
		for _, finding := range v.findings {
			open := slices.ContainsFunc(v.failing, func(f ratchet.Judged) bool { return f.Key == finding.Key }) ||
				slices.ContainsFunc(left, func(l leftover) bool { return l.Root == v.folder && l.Key == finding.Key })
			if open {
				kept = append(kept, leftover{Root: v.folder, Key: finding.Key, Metric: finding.Metric, Line: line(finding)})
			}
		}
	}
	return kept
}
