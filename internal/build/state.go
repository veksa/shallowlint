package build

import (
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/veksa/shallowlint/internal/semantic"
	"github.com/veksa/shallowlint/internal/syntax"
	"github.com/veksa/shallowlint/internal/textorder"
)

// Target is a reference, by its index in the file's facts, and a declaration it names. One reference may have several:
// a member read through a union is one of each of its types, and a module object handed on names the exports the code
// there may read.
type Target struct {
	Index int
	Key   string
}

// Pass is what one semantic pass found in one file.
type Pass struct {
	Targets      []Target
	Imports      []semantic.ModuleTarget
	Dependencies []string
	// Implemented are the class members the file's code reaches through another type.
	Implemented []string
	// Untyped are the names the file reads off a value of type `any`: a member of that name may be the one read.
	Untyped []string
	// Taken is what functions read of values the file hands them, through types with no name.
	Taken semantic.Taken
	// Messages are the message factories the file declares.
	Messages []string
	// Calls are the references a method with the name of a change is called on (`queue` in `queue.add('job')`) that is no
	// built-in's: the repository or a package declares it, or nothing says what it is.
	Calls []int
	// Checked are the string literals the compiler looks up in a list of strings.
	Checked []semantic.Text
}

// FileRecord is a file as the next build can reuse it.
type FileRecord struct {
	Hash    string
	Project string
	Facts   syntax.FileFacts
	// Passes by platform key: ios, android, web, or - for a project without platforms.
	Passes map[string]Pass
}

// stateSchema is the number of the cached state's meaning: what a Pass holds and how it was computed. Bump it with every
// change to State, Pass or what goes into them (a filter, a new field, a fix in the semantic pass): the cache then
// starts afresh even when the package version stays the same, as it does between releases.
const stateSchema = 28

// State is what a build hands the next one.
type State struct {
	Version string
	// Edition is the build of shallowlint that wrote the state, "" for a released one.
	Edition string
	// Schema is the stateSchema the state was written with: a file's facts are reused only under the same schema and
	// version, as the passes are.
	Schema int
	Key    string
	Files  map[string]FileRecord
	// Outside holds hashes of what no project has: the files that declare names for every other one, and the paths that a
	// pass depends on, with or without something there.
	Outside map[string]string
	Listing string
}

func (s *State) file(file string) (FileRecord, bool) {
	if s == nil || s.Schema != stateSchema {
		return FileRecord{}, false
	}
	record, ok := s.Files[file]
	return record, ok
}

// folderThere stands in Outside for a folder.
const folderThere = "folder"

// outside are the files of Outside.
func (s *State) outside() []string {
	if s == nil {
		return nil
	}
	var files []string
	for file, hash := range s.Outside {
		if hash != "" && hash != folderThere {
			files = append(files, file)
		}
	}
	slices.SortFunc(files, textorder.CodeUnits)
	return files
}

// stale are the files whose names may mean something else than when the state was made: the ones that changed or are
// gone, the ones that depend on those, and the ones whose imports an added file may take over.
func (s *State) stale(now *sources) map[string]bool {
	stale := map[string]bool{}
	var changed, added []string
	for file, record := range s.Files {
		entry, ok := now.files[file]
		if !ok || now.hashes[file] != record.Hash {
			changed = append(changed, file)
		} else if record.Project != entry.project.Config {
			stale[file] = true
		}
	}
	for file, hash := range s.Outside {
		if now.hashOutside(file) != hash {
			changed = append(changed, file)
		}
	}
	s.spread(changed, stale)
	for _, file := range now.order {
		if _, ok := s.Files[file]; !ok {
			added = append(added, file)
		}
	}
	if len(added) > 0 {
		s.takenOver(added, stale)
	}
	return stale
}

// spread marks the files that changed as stale, and all that depend on them.
func (s *State) spread(changed []string, stale map[string]bool) {
	dependents := map[string][]string{}
	for file, record := range s.Files {
		for _, pass := range record.Passes {
			for _, dependency := range pass.Dependencies {
				dependents[dependency] = append(dependents[dependency], file)
			}
		}
	}
	for _, file := range changed {
		stale[file] = true
	}
	for queue := changed; len(queue) > 0; {
		next := queue[len(queue)-1]
		queue = queue[:len(queue)-1]
		for _, dependent := range dependents[next] {
			if !stale[dependent] {
				stale[dependent] = true
				queue = append(queue, dependent)
			}
		}
	}
}

// takenOver marks the added files as stale, and the ones with an import that an added file can take over from where it
// led, or from nowhere: ./money from money/index.ts.
func (s *State) takenOver(added []string, stale map[string]bool) {
	names := map[string]bool{"": true, ".": true, "..": true}
	for _, file := range added {
		stale[file] = true
		names[path.Base(ModuleOf(file))] = true
		names[firstDot.ReplaceAllString(path.Base(file), "")] = true
	}
	for file, record := range s.Files {
		if !stale[file] && record.mayLeadTo(names) {
			stale[file] = true
		}
	}
}

// mayLeadTo tells whether an import of the file leads nowhere, or ends with one of the names.
func (r FileRecord) mayLeadTo(names map[string]bool) bool {
	for _, pass := range r.Passes {
		if slices.ContainsFunc(pass.Imports, func(target semantic.ModuleTarget) bool { return target.Kind == "unresolved" }) {
			return true
		}
	}
	return slices.ContainsFunc(r.Facts.Imports, func(fact syntax.ImportFact) bool { return names[specifierTail(fact.Specifier)] })
}

func specifierTail(specifier string) string {
	parts := strings.Split(specifier, "/")
	return tailExtension.ReplaceAllString(parts[len(parts)-1], "")
}

var (
	tailExtension = regexp.MustCompile(`\.(?:[cm]?[jt]sx?)$`)
	firstDot      = regexp.MustCompile(`\..*$`)
)
