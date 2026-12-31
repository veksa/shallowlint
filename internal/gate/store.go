package gate

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/veksa/shallowlint/internal/git"
	"github.com/veksa/shallowlint/internal/jsjson"
)

// store is where the gate keeps its notes: `.git/shallowlint`, shared by the worktrees of a repository.
type store struct{ folder string }

// storeOf is the store of the repository a folder is in; false outside git.
func storeOf(folder string) (store, bool) {
	common, err := git.Line(folder, "rev-parse", "--git-common-dir")
	if err != nil {
		return store{}, false
	}
	if !filepath.IsAbs(common) {
		common = filepath.Join(folder, common)
	}
	return store{filepath.Join(common, "shallowlint")}, true
}

// session is what the gate knows of an agent's session.
type session struct {
	// Root is the folder the session started in: the stop checks it, wherever the agent has moved since.
	Root string `json:"root"`
	// Began is when it started, Start the working tree at that moment, as a commit.
	Began string `json:"began"`
	Start string `json:"start"`
	// Blocked is a hash of what the last stop was blocked for, "" when the last one passed: the same does not block twice.
	Blocked string `json:"blocked"`
	// Told is a hash of the older findings the person was last told about.
	Told string `json:"told"`
}

// maxAge is how long the notes on a session are kept after its last hook.
const maxAge = 30 * 24 * time.Hour

// sessionFile is the file of a session: its id, with every character that has no place in a file name replaced.
func (s store) sessionFile(id string) string {
	if id == "" {
		id = "default"
	}
	safe := strings.Map(func(r rune) rune {
		if r == '_' || r == '.' || r == '-' || r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' {
			return r
		}
		return '_'
	}, id)
	return filepath.Join(s.folder, "sessions", safe+".json")
}

func (s store) session(id string) (session, bool) {
	var found session
	ok := read(s.sessionFile(id), &found)
	return found, ok && found.Start != ""
}

func (s store) keepSession(id string, kept session) error { return write(s.sessionFile(id), kept) }

// forgetSessions drops the notes of sessions that ended long ago.
func (s store) forgetSessions() {
	folder := filepath.Join(s.folder, "sessions")
	entries, _ := os.ReadDir(folder)
	for _, entry := range entries {
		if info, err := entry.Info(); err == nil && info.Mode().IsRegular() && time.Since(info.ModTime()) > maxAge {
			_ = os.Remove(filepath.Join(folder, entry.Name()))
		}
	}
}

// leftover is a finding a session added, or made worse, and did not fix.
type leftover struct {
	// Root is the folder that was checked.
	Root   string `json:"root"`
	Key    string `json:"key"`
	Metric int    `json:"metric"`
	// Line is the finding in one line.
	Line string `json:"line"`
}

func (s store) leftoversFile() string { return filepath.Join(s.folder, "leftovers.json") }

func (s store) leftovers() []leftover {
	var found []leftover
	read(s.leftoversFile(), &found)
	return found
}

func (s store) keepLeftovers(kept []leftover) error {
	if kept == nil {
		kept = []leftover{}
	}
	return write(s.leftoversFile(), kept)
}

func read(file string, value any) bool {
	data, err := os.ReadFile(file)
	return err == nil && json.Unmarshal(data, value) == nil
}

// write writes aside, then moves: another session's hook never reads half a file.
func write(file string, value any) error {
	out, err := jsjson.Marshal(value)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(file), 0o777); err != nil {
		return err
	}
	partial := file + "." + strconv.Itoa(os.Getpid())
	if err := os.WriteFile(partial, append(out, '\n'), 0o666); err != nil {
		return err
	}
	return os.Rename(partial, file)
}
