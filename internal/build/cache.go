package build

import (
	"bytes"
	"encoding/gob"
	"os"
	"path/filepath"
	"strconv"

	"github.com/veksa/shallowlint/internal/discover"
	"github.com/veksa/shallowlint/internal/model"
)

// stateFile is the cache's state. It is not called state.bin: a file of that name, left in the same folder by builds
// before 0.1.0, holds another format and is never read.
const stateFile = "state.go.bin"

// CacheDir is the cache folder, or "" when the repository has no node_modules to keep it in.
func CacheDir(root string) string {
	modules := filepath.Join(root, "node_modules")
	if _, err := os.Stat(modules); err != nil {
		return ""
	}
	return filepath.Join(modules, ".cache", "shallowlint")
}

// Cached is a model and what it cost.
type Cached struct {
	Model *model.Model
	// FromCache: nothing was asked of the compiler, every file's pass came from the cache.
	FromCache bool
	// Resolved counts the files the compiler was asked about, once per platform.
	Resolved int
	// Outside are the files no project has that the code reads: data, types, and what a generator made.
	Outside []string
}

func readState(file string) *State {
	data, err := os.ReadFile(file)
	if err != nil {
		return nil
	}
	var state State
	if gob.NewDecoder(bytes.NewReader(data)).Decode(&state) != nil || state.Files == nil {
		// A broken cache: build afresh.
		return nil
	}
	return &state
}

// Load builds the model, reusing and then storing the last build's state when cache is on. edition tells apart programs of
// one version: "" for a released one.
func Load(workspace *discover.Workspace, version, edition string, cache bool) Cached {
	dir := ""
	if cache {
		dir = CacheDir(workspace.Root)
	}
	var previous *State
	file := ""
	if dir != "" {
		file = filepath.Join(dir, stateFile)
		if previous = readState(file); previous != nil && previous.Edition != edition {
			previous = nil
		}
	}
	result := Build(workspace, version, previous)
	result.State.Edition = edition
	if dir != "" && (result.Resolved > 0 || !sameFiles(previous, result.State)) {
		writeState(dir, file, result.State)
	}
	return Cached{Model: result.Model, FromCache: result.Resolved == 0, Resolved: result.Resolved, Outside: result.State.outside()}
}

// OutsideBefore is the Outside of the last build of a folder, as its cache has it.
func OutsideBefore(root string) []string {
	if dir := CacheDir(root); dir != "" {
		return readState(filepath.Join(dir, stateFile)).outside()
	}
	return nil
}

func writeState(dir, file string, state *State) {
	var data bytes.Buffer
	if gob.NewEncoder(&data).Encode(state) != nil {
		return
	}
	if os.MkdirAll(dir, 0o777) != nil {
		return
	}
	// Written aside, then moved: a run stopped halfway leaves the old state, not half of a new one.
	partial := file + "." + strconv.Itoa(os.Getpid())
	if os.WriteFile(partial, data.Bytes(), 0o666) != nil {
		os.Remove(partial)
		return
	}
	if os.Rename(partial, file) != nil {
		os.Remove(partial)
	}
}

// sameFiles: the same key and the same files with the same text, so there is nothing new to write.
func sameFiles(previous, state *State) bool {
	if previous == nil || previous.Key != state.Key || len(previous.Files) != len(state.Files) {
		return false
	}
	for file, record := range previous.Files {
		if current, ok := state.Files[file]; !ok || current.Hash != record.Hash {
			return false
		}
	}
	return true
}
