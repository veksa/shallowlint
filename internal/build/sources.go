package build

import (
	"crypto/sha1"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"hash"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/veksa/shallowlint/internal/discover"
	"github.com/veksa/shallowlint/internal/installed"
	"github.com/veksa/shallowlint/internal/model"
	"github.com/veksa/shallowlint/internal/semantic"
	"github.com/veksa/shallowlint/internal/syntax"
	"github.com/veksa/shallowlint/internal/textorder"
)

// sources are the files of a workspace, each read alone: no name in them has a meaning yet.
type sources struct {
	workspace *discover.Workspace
	// files are the ones that were read, order the one they were read in, hashes and texts what is in them.
	files         map[string]*fileEntry
	order         []string
	hashes, texts map[string]string
	// globals are the files that may declare names for every other one.
	globals map[string]bool
	// generated tells why a file is left out of the model.
	generated   map[string]string
	modules     map[string]*moduleDraft
	unparsed    []model.Unparsed
	diagnostics []string
	// key stands for all that the meaning of a name depends on besides the files' own texts.
	key string
	// outside are the hashes of files outside the projects, as they were asked for.
	outside map[string]string
}

type fileEntry struct {
	project *discover.Project
	facts   syntax.FileFacts
	// generated: the file is no code of the repository, so it has no module and nothing of it is in the model. But a
	// program runs it, so what it uses is in use.
	generated bool
	module    string
}

type moduleDraft struct {
	parent  *string
	files   []string
	project string
}

// readSources reads the files of the projects; what the last build read of the same text is taken from previous.
func readSources(workspace *discover.Workspace, version string, previous *State) *sources {
	s := &sources{
		workspace: workspace, files: map[string]*fileEntry{}, hashes: map[string]string{}, texts: map[string]string{},
		globals: map[string]bool{}, generated: map[string]string{}, modules: map[string]*moduleDraft{},
		diagnostics: slices.Clone(workspace.Diagnostics), outside: map[string]string{},
	}
	maps.Copy(s.generated, workspace.Generated)
	inputs := surroundings(workspace, version)
	for _, project := range workspace.Projects {
		for _, diagnostic := range project.Diagnostics {
			s.diagnostics = append(s.diagnostics, project.Config+": "+diagnostic)
		}
		for _, file := range slices.Concat(project.Files, project.Generated) {
			s.read(file, project, previous, inputs)
		}
	}
	for _, file := range unowned(workspace) {
		// A module nobody imports, such as the checks a framework generates for each page, changes no name.
		if text := readOptional(filepath.Join(workspace.Root, file)); semantic.DeclaresGlobals(file, &text) {
			inputs.add("program "+file, s.hashOutside(file))
			s.globals[file] = true
		}
	}
	s.key = hex.EncodeToString(inputs.h.Sum(nil))
	return s
}

func (s *sources) read(file string, project *discover.Project, previous *State, inputs key) {
	text, err := ReadText(s.workspace.Root, file)
	if err != nil {
		panic(err)
	}
	hash := hashText(text)
	s.hashes[file], s.texts[file] = hash, text
	if semantic.DeclaresGlobals(file, &text) {
		inputs.add("global "+file, hash)
		s.globals[file] = true
	}
	earlier, ok := previous.file(file)
	facts := earlier.Facts
	if !ok || earlier.Hash != hash {
		facts = syntax.ReadFacts(file, text)
	}
	if facts.GeneratedHeader && s.generated[file] == "" {
		s.generated[file] = "generated header"
	}
	s.order = append(s.order, file)
	s.files[file] = &fileEntry{project: project, facts: facts, generated: s.generated[file] != ""}
	if s.files[file].generated {
		return
	}
	if len(facts.ParseErrors) > 0 {
		s.diagnostics = append(s.diagnostics, file+": "+facts.ParseErrors[0])
	}
	if e := facts.SyntaxError; e != nil {
		line, column := syntax.Locate(facts.LineStarts, e.Position)
		s.unparsed = append(s.unparsed, model.NewUnparsed(file, text, line, column, e.Message))
	}
	s.files[file].module = s.addToModule(file, project)
}

// addToModule puts a file in its module, which it makes if need be, with those above it up to the project's folder.
func (s *sources) addToModule(file string, project *discover.Project) string {
	module := ModuleOf(file)
	for id := &module; id != nil && s.modules[*id] == nil; {
		parent := parentOf(*id, project.Dir)
		s.modules[*id] = &moduleDraft{parent: parent, files: []string{}, project: project.Config}
		id = parent
	}
	s.modules[module].files = append(s.modules[module].files, file)
	return module
}

// hashOutside is the hash of a file no project has, or nothing when it is not there. A path with a slash at the end is a
// folder, which only is there or is not.
func (s *sources) hashOutside(file string) string {
	hash, ok := s.outside[file]
	if !ok {
		name := filepath.Join(s.workspace.Root, file)
		if text, err := os.ReadFile(name); err == nil {
			hash = hashText(decode(text))
		} else if info, err := os.Stat(name); err == nil && info.IsDir() && strings.HasSuffix(file, "/") {
			hash = folderThere
		}
		s.outside[file] = hash
	}
	return hash
}

// state is what the next build can reuse of this one.
func (s *sources) state(version string, found passes) *State {
	state := &State{Version: version, Schema: stateSchema, Key: s.key, Files: map[string]FileRecord{}, Outside: map[string]string{},
		Listing: s.workspace.Listing}
	for file := range s.globals {
		if s.files[file] == nil {
			state.Outside[file] = s.hashOutside(file)
		}
	}
	for file, entry := range s.files {
		record := FileRecord{Hash: s.hashes[file], Project: entry.project.Config, Facts: entry.facts, Passes: found[file]}
		if record.Passes == nil {
			record.Passes = map[string]Pass{}
		}
		state.Files[file] = record
		for _, pass := range record.Passes {
			for _, dependency := range pass.Dependencies {
				if s.files[dependency] == nil {
					state.Outside[dependency] = s.hashOutside(dependency)
				}
			}
		}
	}
	return state
}

// unowned are the files that programs take in though no project has them.
func unowned(workspace *discover.Workspace) []string {
	owned, found := map[string]bool{}, map[string]bool{}
	for _, project := range workspace.Projects {
		for _, file := range slices.Concat(project.Files, project.Generated) {
			owned[file] = true
		}
	}
	for _, project := range workspace.Projects {
		for _, file := range project.Unowned(workspace.Root, func(file string) bool { return owned[file] }) {
			found[file] = true
		}
	}
	return slices.SortedFunc(maps.Keys(found), textorder.CodeUnits)
}

var lockFiles = []string{"yarn.lock", "package-lock.json", "pnpm-lock.yaml", "bun.lock"}

// surroundings is the key of what the meaning of a name depends on besides the files of the projects: the versions, the
// packages, the configs. The files that declare names for every other one are added to it as they are read.
func surroundings(workspace *discover.Workspace, version string) key {
	root := workspace.Root
	inputs := key{sha256.New()}
	inputs.add("version", version)
	inputs.add("schema", strconv.Itoa(stateSchema))
	inputs.add("backend", semantic.Name)
	for _, lock := range lockFiles {
		inputs.add(lock, readOptional(filepath.Join(root, lock)))
	}
	inputs.add("generated", marshal(workspace.Generated))
	inputs.add("root", root)
	inputs.add("packages", marshal(workspace.Packages))
	inputs.add("package.json", readOptional(filepath.Join(root, "package.json")))
	inputs.add("installed", installed.Packages(root, installed.Folders(root, workspace.Files.Files)))
	for _, pkg := range workspace.Packages {
		inputs.add("package "+pkg.Dir, readOptional(filepath.Join(root, pkg.Dir, "package.json")))
	}
	for _, project := range workspace.Projects {
		inputs.add("config", project.Config+"\n"+readOptional(project.ConfigPath))
		inputs.add("options", marshal(project.Options()))
		inputs.add("platforms", marshal(project.Platforms))
		if project.Package != nil {
			inputs.add("package", readOptional(filepath.Join(root, project.Package.Dir, "package.json")))
		}
	}
	return inputs
}

type key struct {
	h hash.Hash
}

func (k key) add(label, text string) {
	k.h.Write([]byte(label))
	k.h.Write([]byte{0})
	k.h.Write([]byte(text))
	k.h.Write([]byte{0})
}

func marshal(value any) string {
	out, _ := json.Marshal(value)
	return string(out)
}

// decode reads bytes as Node's utf8 decoding does: an invalid byte becomes U+FFFD.
func decode(data []byte) string {
	if utf8.Valid(data) {
		return string(data)
	}
	var b strings.Builder
	for len(data) > 0 {
		r, size := utf8.DecodeRune(data)
		b.WriteRune(r)
		data = data[size:]
	}
	return b.String()
}

// ReadText reads a file without its byte order mark: the compiler drops it, and positions must agree.
func ReadText(root, file string) (string, error) {
	data, err := os.ReadFile(filepath.Join(root, file))
	if err != nil {
		return "", err
	}
	return strings.TrimPrefix(decode(data), "\uFEFF"), nil
}

func readOptional(file string) string {
	data, err := os.ReadFile(file)
	if err != nil {
		return ""
	}
	return decode(data)
}

func hashText(text string) string {
	sum := sha1.Sum([]byte(text))
	return hex.EncodeToString(sum[:])
}
