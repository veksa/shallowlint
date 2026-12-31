// Package build builds the model: it reads every owned file's facts, resolves references and imports once per
// platform, and merges the passes so a reference seen on iOS and Android is one reference.
package build

import (
	"crypto/sha1"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"hash"
	"maps"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/veksa/shallowlint/internal/discover"
	"github.com/veksa/shallowlint/internal/model"
	"github.com/veksa/shallowlint/internal/semantic"
	"github.com/veksa/shallowlint/internal/syntax"
	"github.com/veksa/shallowlint/internal/textorder"
)

var extension = regexp.MustCompile(`\.(?:[cm]?tsx?|[cm]?jsx?)$`)

// ModuleOf is the module a file belongs to: its path without extension and platform suffix; an index file stands for
// its folder.
func ModuleOf(file string) string {
	suffix := discover.PlatformSuffix(file)
	stem := extension.ReplaceAllString(file, "")
	if suffix != "" {
		stem = stem[:len(stem)-(len(suffix)+1)]
	}
	if path.Base(stem) == "index" {
		dir := path.Dir(stem)
		if dir == "." {
			return ""
		}
		return dir
	}
	return stem
}

func parentOf(id, floor string) *string {
	if id == floor {
		return nil
	}
	parent := path.Dir(id)
	if parent == "." {
		parent = ""
	}
	if floor != "" && !strings.HasPrefix(parent+"/", floor+"/") {
		return nil
	}
	return &parent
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
const stateSchema = 18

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
	// Outside holds hashes of files outside the projects that a pass depends on.
	Outside map[string]string
	Listing string
}

// Result is a build's model, its state, and how many files the compiler was asked about.
type Result struct {
	Model    *model.Model
	State    *State
	Resolved int
}

type fileEntry struct {
	project *discover.Project
	facts   syntax.FileFacts
	module  string
}

type moduleDraft struct {
	parent  *string
	files   []string
	project string
}

var lockFiles = []string{"yarn.lock", "package-lock.json", "pnpm-lock.yaml", "bun.lock"}

func specifierTail(specifier string) string {
	parts := strings.Split(specifier, "/")
	return tailExtension.ReplaceAllString(parts[len(parts)-1], "")
}

var (
	tailExtension = regexp.MustCompile(`\.(?:[cm]?[jt]sx?)$`)
	firstDot      = regexp.MustCompile(`\..*$`)
)

func declKey(file string, position int) string { return file + ":" + strconv.Itoa(position) }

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

// Build builds the model of a discovered workspace, reusing what previous has where nothing changed.
func Build(workspace *discover.Workspace, version string, previous *State) *Result {
	if previous != nil && previous.Version != version {
		previous = nil
	}
	root := workspace.Root
	generated := map[string]string{}
	for file, reason := range workspace.Generated {
		generated[file] = reason
	}
	diagnostics := slices.Clone(workspace.Diagnostics)
	var unparsed []model.Unparsed

	files := map[string]*fileEntry{}
	var fileOrder []string
	hashes := map[string]string{}
	texts := map[string]string{}
	modules := map[string]*moduleDraft{}
	addModule := func(id string, project *discover.Project) {
		current := &id
		for current != nil {
			if _, ok := modules[*current]; ok {
				break
			}
			parent := parentOf(*current, project.Dir)
			modules[*current] = &moduleDraft{parent: parent, files: []string{}, project: project.Config}
			current = parent
		}
	}

	inputs := key{sha256.New()}
	inputs.add("version", version)
	inputs.add("schema", strconv.Itoa(stateSchema))
	inputs.add("backend", semantic.Name)
	for _, lock := range lockFiles {
		inputs.add(lock, readOptional(filepath.Join(root, lock)))
	}
	generatedList := make([][2]string, 0, len(workspace.Generated))
	for file, reason := range workspace.Generated {
		generatedList = append(generatedList, [2]string{file, reason})
	}
	slices.SortFunc(generatedList, func(a, b [2]string) int { return textorder.CodeUnits(a[0], b[0]) })
	inputs.add("generated", marshal(generatedList))
	inputs.add("root", root)
	inputs.add("packages", marshal(workspace.Packages))
	inputs.add("package.json", readOptional(filepath.Join(root, "package.json")))
	for _, pkg := range workspace.Packages {
		inputs.add("package "+pkg.Dir, readOptional(filepath.Join(root, pkg.Dir, "package.json")))
	}
	owned := map[string]bool{}
	globals := map[string]bool{}
	for _, project := range workspace.Projects {
		inputs.add("config", project.Config+"\n"+readOptional(project.ConfigPath))
		inputs.add("options", marshal(project.Options()))
		inputs.add("platforms", marshal(project.Platforms))
		if project.Package != nil {
			inputs.add("package", readOptional(filepath.Join(root, project.Package.Dir, "package.json")))
		}
		for _, file := range project.Files {
			owned[file] = true
		}
	}

	for _, project := range workspace.Projects {
		for _, diagnostic := range project.Diagnostics {
			diagnostics = append(diagnostics, project.Config+": "+diagnostic)
		}
		for _, file := range project.Files {
			text, err := ReadText(root, file)
			if err != nil {
				panic(err)
			}
			h := hashText(text)
			hashes[file] = h
			texts[file] = text
			if semantic.DeclaresGlobals(file, &text) {
				inputs.add("global "+file, h)
				globals[file] = true
			}
			var facts syntax.FileFacts
			if earlier, ok := previous.file(file); ok && earlier.Hash == h {
				facts = earlier.Facts
			} else {
				facts = syntax.ReadFacts(file, text)
			}
			if facts.GeneratedHeader {
				generated[file] = "generated header"
				continue
			}
			if len(facts.ParseErrors) > 0 {
				diagnostics = append(diagnostics, file+": "+facts.ParseErrors[0])
			}
			module := ModuleOf(file)
			addModule(module, project)
			modules[module].files = append(modules[module].files, file)
			if _, seen := files[file]; !seen {
				fileOrder = append(fileOrder, file)
				if e := facts.SyntaxError; e != nil {
					line, column := syntax.Locate(facts.LineStarts, e.Position)
					unparsed = append(unparsed, model.NewUnparsed(file, text, line, column, e.Message))
				}
			}
			files[file] = &fileEntry{project: project, facts: facts, module: module}
		}
	}
	unownedSet := map[string]bool{}
	for _, project := range workspace.Projects {
		for _, file := range project.Unowned(root, func(file string) bool { return owned[file] }) {
			unownedSet[file] = true
		}
	}
	unowned := make([]string, 0, len(unownedSet))
	for file := range unownedSet {
		unowned = append(unowned, file)
	}
	slices.SortFunc(unowned, textorder.CodeUnits)
	for _, file := range unowned {
		inputs.add("program "+file, hashText(readOptional(filepath.Join(root, file))))
		globals[file] = true
	}
	stateKey := hex.EncodeToString(inputs.h.Sum(nil))

	outsideHashes := map[string]string{}
	hashOutside := func(file string) string {
		h, ok := outsideHashes[file]
		if !ok {
			h = hashText(readOptional(filepath.Join(root, file)))
			outsideHashes[file] = h
		}
		return h
	}

	var reusable *State
	if previous != nil && previous.Key == stateKey {
		reusable = previous
	}
	dirty := map[string]bool{}
	if reusable != nil {
		var changed []string
		for file, record := range reusable.Files {
			entry, ok := files[file]
			if !ok || hashes[file] != record.Hash {
				changed = append(changed, file)
			} else if record.Project != entry.project.Config {
				dirty[file] = true
			}
		}
		for file, h := range reusable.Outside {
			if hashOutside(file) != h {
				changed = append(changed, file)
			}
		}
		dependents := map[string][]string{}
		for file, record := range reusable.Files {
			for _, pass := range record.Passes {
				for _, dependency := range pass.Dependencies {
					dependents[dependency] = append(dependents[dependency], file)
				}
			}
		}
		queue := slices.Clone(changed)
		for _, file := range changed {
			dirty[file] = true
		}
		for len(queue) > 0 {
			next := queue[len(queue)-1]
			queue = queue[:len(queue)-1]
			for _, dependent := range dependents[next] {
				if dirty[dependent] {
					continue
				}
				dirty[dependent] = true
				queue = append(queue, dependent)
			}
		}
		// An added file can take over a specifier that led elsewhere, or nowhere: ./money from money/index.ts.
		var added []string
		for _, file := range fileOrder {
			if _, ok := reusable.Files[file]; !ok {
				added = append(added, file)
			}
		}
		if len(added) > 0 {
			names := map[string]bool{"": true, ".": true, "..": true}
			for _, file := range added {
				dirty[file] = true
				names[path.Base(ModuleOf(file))] = true
				names[firstDot.ReplaceAllString(path.Base(file), "")] = true
			}
			for file, record := range reusable.Files {
				if dirty[file] {
					continue
				}
				unresolved := false
				for _, pass := range record.Passes {
					for _, target := range pass.Imports {
						if target.Kind == "unresolved" {
							unresolved = true
						}
					}
				}
				if !unresolved {
					for _, fact := range record.Facts.Imports {
						if names[specifierTail(fact.Specifier)] {
							unresolved = true
							break
						}
					}
				}
				if unresolved {
					dirty[file] = true
				}
			}
		}
	}

	items := map[string]*model.Item{}
	var itemOrder []string
	forwards := map[string]string{}
	var forwardOrder []string
	resolvedAt := map[string]string{}
	for _, file := range fileOrder {
		entry := files[file]
		for _, item := range entry.facts.Items {
			k := declKey(file, item.Position)
			line, column := syntax.Locate(entry.facts.LineStarts, item.Position)
			var parent *string
			if item.Parent >= 0 {
				p := declKey(file, item.Parent)
				parent = &p
			}
			decorators := item.Decorators
			if decorators == nil {
				decorators = []string{}
			}
			if _, ok := items[k]; !ok {
				itemOrder = append(itemOrder, k)
			}
			items[k] = &model.Item{
				Key: k, Name: item.Name, Kind: item.Kind, Module: entry.module, File: file, Line: line, Column: column,
				Parent: parent, Exported: item.Exported, Visibility: item.Visibility, Static: item.Static,
				Readonly: item.Readonly, Decorators: decorators, ConstructorLogic: item.ConstructorLogic,
				Constant: item.Constant, Extends: item.Extends, Abstract: item.Abstract, Supertypes: item.Supertypes,
			}
			for _, option := range item.Options {
				items[k].Options = append(items[k].Options, model.Option{Name: option.Name, Index: option.Index})
			}
			if item.Forward >= 0 {
				if _, ok := forwards[k]; !ok {
					forwardOrder = append(forwardOrder, k)
				}
				forwards[k] = declKey(file, item.Forward)
			}
		}
	}

	// itemNames are the names a reference may name an item by: its own, and the ones a module exports it under
	// (`export {openDialog as open}`, `export default openDialog`), which code reads off the module's object.
	itemNames := map[string]bool{"default": true}
	for _, entry := range files {
		for _, name := range entry.facts.Renamed {
			itemNames[name] = true
		}
	}
	// memberNames: the names a read off `any` may be a member of.
	memberNames := map[string]bool{}
	for _, item := range items {
		itemNames[item.Name] = true
		if item.Parent != nil {
			memberNames[item.Name] = true
		}
	}
	references := map[string]*model.Reference{}
	var referenceOrder []string
	imports := map[string]*model.ImportEdge{}
	var importOrder []string
	unresolvedImports := map[string]bool{}
	resolvedSomewhere := map[string]bool{}

	passes := map[string]map[string]Pass{}
	setPass := func(file, platform string, pass Pass) {
		record, ok := passes[file]
		if !ok {
			record = map[string]Pass{}
			passes[file] = record
		}
		record[platform] = pass
	}
	ownedFiles := func(project *discover.Project) []string {
		var list []string
		for _, file := range project.Files {
			if _, ok := files[file]; ok {
				list = append(list, file)
			}
		}
		return list
	}
	resolved := 0
	{
		session := semantic.OpenWorkspace(root, workspace.Packages, globals, texts)
		for _, project := range workspace.Projects {
			ownedList := ownedFiles(project)
			for _, platform := range project.Platforms {
				platformID := model.Platform(platform).Key()
				var ask []string
				for _, file := range ownedList {
					if !discover.VisibleOn(file, platform) {
						continue
					}
					if reusable != nil && !dirty[file] {
						if record, ok := reusable.Files[file]; ok {
							if earlier, ok := record.Passes[platformID]; ok {
								setPass(file, platformID, earlier)
								continue
							}
						}
					}
					ask = append(ask, file)
				}
				if len(ask) == 0 {
					continue
				}
				resolved += len(ask)
				semanticProject := session.OpenProject(project, platform, ask)
				for _, file := range ask {
					facts := files[file].facts
					bound := map[string]bool{}
					for _, fact := range facts.Imports {
						for _, binding := range fact.Bindings {
							bound[binding] = true
						}
					}
					var candidates []int
					positions := []int{}
					for index, reference := range facts.References {
						if itemNames[reference.Name] || bound[reference.Name] {
							candidates = append(candidates, index)
							positions = append(positions, reference.Position)
						}
					}
					var called, calledAt []int
					for index, reference := range facts.References {
						if reference.Via >= 0 {
							called = append(called, index)
							calledAt = append(calledAt, reference.Via)
						}
					}
					var calls []int
					for at, builtIn := range semanticProject.BuiltIn(file, calledAt) {
						if !builtIn {
							calls = append(calls, called[at])
						}
					}
					targets := []Target{}
					for at, found := range semanticProject.Resolve(file, positions) {
						for _, target := range found {
							if _, ok := items[target]; ok {
								targets = append(targets, Target{candidates[at], target})
							}
						}
					}
					importList := make([]semantic.Import, len(facts.Imports))
					for i, fact := range facts.Imports {
						importList[i] = semantic.Import{Specifier: fact.Specifier, Position: fact.Position}
					}
					reached := semanticProject.Reached(file)
					for _, use := range reached.Modules {
						index := slices.IndexFunc(facts.References, func(reference syntax.ReferenceFact) bool {
							return reference.Position == use.Position
						})
						for _, export := range use.Exports {
							if _, ok := items[export]; ok && index >= 0 {
								targets = append(targets, Target{index, export})
							}
						}
					}
					messages := semanticProject.Messages(file)
					setPass(file, platformID, Pass{
						Targets:      targets,
						Imports:      semanticProject.ResolveImports(file, importList),
						Dependencies: semanticProject.Dependencies(file),
						Implemented:  reached.Implemented,
						Untyped:      reached.Untyped,
						Taken:        reached.Taken,
						Messages:     messages,
						Calls:        calls,
					})
				}
				semanticProject.Close()
			}
		}
		session.Close()
	}

	untypedNames := map[string]bool{}
	shapes := map[string][]string{}
	for _, project := range workspace.Projects {
		ownedList := ownedFiles(project)
		for _, platform := range project.Platforms {
			mp := model.Platform(platform)
			for _, file := range ownedList {
				if !discover.VisibleOn(file, platform) {
					continue
				}
				entry := files[file]
				pass, ok := passes[file][mp.Key()]
				if !ok {
					continue
				}
				facts, module := entry.facts, entry.module
				for _, key := range pass.Implemented {
					if item := items[key]; item != nil {
						item.Implements = true
					}
				}
				for _, key := range pass.Messages {
					if item := items[key]; item != nil {
						item.Message = true
					}
				}
				for _, name := range pass.Untyped {
					// Only a name some member has may be the member read; the filter is here, not in the cached pass.
					if memberNames[name] {
						untypedNames[file+": "+name] = true
					}
				}
				if !discover.IsTestFile(file) {
					for _, key := range pass.Taken.Fields {
						if item := items[key]; item != nil {
							item.Implements = true
						}
					}
					for _, names := range pass.Taken.Shapes {
						shapes[strings.Join(names, " ")] = names
					}
				}

				for _, target := range pass.Targets {
					if target.Index >= len(facts.References) {
						continue
					}
					reference := facts.References[target.Index]
					if _, ok := items[target.Key]; !ok {
						continue
					}
					at := declKey(file, reference.Position)
					if at == target.Key {
						continue
					}
					if _, ok := resolvedAt[at]; !ok {
						resolvedAt[at] = target.Key
					}
					id := at + ">" + target.Key
					// queue.add(job) on a class of the repository or a package is a call to its interface, not a mutation of
					// queue.
					access := reference.Access
					if slices.Contains(pass.Calls, target.Index) {
						access = syntax.AccessRead
					}
					if existing, ok := references[id]; ok {
						if access == syntax.AccessRead {
							existing.Access = access
						}
						if !slices.Contains(existing.Platforms, mp) {
							existing.Platforms = append(existing.Platforms, mp)
						}
						continue
					}
					line, column := syntax.Locate(facts.LineStarts, reference.Position)
					var from *string
					if reference.From >= 0 {
						f := declKey(file, reference.From)
						from = &f
					}
					references[id] = &model.Reference{
						Target: target.Key, From: from, Module: module, File: file, Line: line, Column: column,
						Access: access, InFunction: reference.InFunction, InDecorator: reference.InDecorator,
						OnLocal: reference.OnLocal, JSX: reference.JSX, HandedOver: reference.HandedOver,
						Argument: reference.Argument, Member: reference.Member, Passed: reference.Passed,
						Valued: reference.Valued, Draft: reference.Draft, Arguments: reference.Arguments,
						Platforms: []model.Platform{mp},
					}
					referenceOrder = append(referenceOrder, id)
				}

				// A value import whose names are only used as types is erased: a type edge. Decorator metadata keeps
				// the types of a decorated class's members at runtime, so a file with decorators erases nothing.
				keepsTypes := false
				if project.Options().EmitDecoratorMetadata.IsTrue() {
					for _, reference := range facts.References {
						if reference.InDecorator {
							keepsTypes = true
							break
						}
					}
				}
				valueUses := map[string]bool{}
				for _, reference := range facts.References {
					if reference.Access != syntax.AccessType {
						valueUses[reference.Name] = true
					}
				}
				for _, name := range facts.LocalExports {
					valueUses[name] = true
				}
				typeOnly := func(fact syntax.ImportFact) bool {
					if keepsTypes || fact.Reexport || len(fact.Names) == 0 {
						return false
					}
					for _, name := range fact.Names {
						if valueUses[name] {
							return false
						}
					}
					return true
				}
				for index, fact := range facts.Imports {
					if index >= len(pass.Imports) {
						break
					}
					target := pass.Imports[index]
					where := file + ": " + fact.Specifier
					if target.Kind != "unresolved" {
						resolvedSomewhere[where] = true
					}
					var to string
					switch target.Kind {
					case "file":
						if targetEntry, ok := files[target.File]; ok {
							to = targetEntry.module
						} else if _, isGenerated := generated[target.File]; isGenerated {
							continue
						} else {
							to = ModuleOf(target.File)
						}
					case "package":
						to = "package:" + target.Name
					case "declaration", "asset":
						continue
					default:
						unresolvedImports[where] = true
						continue
					}
					if to == module {
						continue
					}
					kind := fact.Kind
					if kind == syntax.ImportValue && typeOnly(fact) {
						kind = syntax.ImportType
					}
					id := file + ":" + strconv.Itoa(fact.Position) + ">" + to
					if existing, ok := imports[id]; ok {
						// `import {a} from './a'; export {a}` is one edge that re-exports what it imports.
						if fact.Reexport {
							// An edge that hands on all of its module's exports stays so.
							if !existing.Reexport || existing.Reexports != nil {
								existing.Reexports = reexported(existing.Reexports, fact)
							}
							existing.Reexport = true
							if kind == syntax.ImportValue {
								existing.Kind = kind
							}
						}
						if !slices.Contains(existing.Platforms, mp) {
							existing.Platforms = append(existing.Platforms, mp)
						}
						continue
					}
					line, _ := syntax.Locate(facts.LineStarts, fact.Position)
					imports[id] = &model.ImportEdge{
						From: module, To: to, Kind: kind, Reexport: fact.Reexport, Specifier: fact.Specifier,
						File: file, Line: line, Platforms: []model.Platform{mp}, Own: target.Own,
					}
					if fact.Reexport {
						imports[id].Reexports = reexported(nil, fact)
					}
					importOrder = append(importOrder, id)
				}
			}
		}
	}

	for _, k := range forwardOrder {
		item := items[k]
		if target, ok := resolvedAt[forwards[k]]; ok && item != nil && target != k {
			t := target
			item.ForwardsTo = &t
		}
	}

	projects := make([]model.ProjectSummary, 0, len(workspace.Projects))
	for _, project := range workspace.Projects {
		var name *string
		if project.Package != nil {
			name = project.Package.Name
		}
		platforms := make([]model.Platform, len(project.Platforms))
		for i, platform := range project.Platforms {
			platforms[i] = model.Platform(platform)
		}
		presets := project.Presets
		if presets == nil {
			presets = []string{}
		}
		projects = append(projects, model.ProjectSummary{
			Config: project.Config, Dir: project.Dir, Package: name, Presets: presets, Platforms: platforms,
			Files: len(ownedFiles(project)),
		})
	}

	moduleList := make([]model.Module, 0, len(modules))
	for id, draft := range modules {
		moduleFiles := slices.Clone(draft.files)
		slices.SortFunc(moduleFiles, textorder.CodeUnits)
		moduleList = append(moduleList, model.Module{ID: id, Parent: draft.parent, Files: moduleFiles, Project: draft.project})
	}
	// Map insertion order breaks localeCompare ties in the reference; ids are unique, so the order is total but for
	// strings ICU calls equal.
	slices.SortStableFunc(moduleList, func(a, b model.Module) int {
		if c := textorder.Compare(a.ID, b.ID); c != 0 {
			return c
		}
		return textorder.CodeUnits(a.ID, b.ID)
	})

	records := map[string]FileRecord{}
	outside := map[string]string{}
	for _, file := range fileOrder {
		entry := files[file]
		filePasses := passes[file]
		if filePasses == nil {
			filePasses = map[string]Pass{}
		}
		records[file] = FileRecord{Hash: hashes[file], Project: entry.project.Config, Facts: entry.facts, Passes: filePasses}
		for _, pass := range filePasses {
			for _, dependency := range pass.Dependencies {
				if _, ok := files[dependency]; !ok {
					outside[dependency] = hashOutside(dependency)
				}
			}
		}
	}

	itemList := make([]model.Item, 0, len(itemOrder))
	for _, k := range itemOrder {
		itemList = append(itemList, *items[k])
	}
	referenceList := make([]model.Reference, 0, len(referenceOrder))
	for _, id := range referenceOrder {
		referenceList = append(referenceList, *references[id])
	}
	importList := make([]model.ImportEdge, 0, len(importOrder))
	for _, id := range importOrder {
		importList = append(importList, *imports[id])
	}
	generatedPairs := make(model.Ordered, 0, len(generated))
	for file, reason := range generated {
		generatedPairs = append(generatedPairs, model.Pair{Key: file, Value: reason})
	}
	slices.SortStableFunc(generatedPairs, func(a, b model.Pair) int {
		if c := textorder.Compare(a.Key, b.Key); c != 0 {
			return c
		}
		return textorder.CodeUnits(a.Key, b.Key)
	})
	unresolvedList := []string{}
	for where := range unresolvedImports {
		if !resolvedSomewhere[where] {
			unresolvedList = append(unresolvedList, where)
		}
	}
	slices.SortFunc(unresolvedList, textorder.CodeUnits)
	untypedList := slices.SortedFunc(maps.Keys(untypedNames), textorder.CodeUnits)
	quoted := map[string]bool{}
	for file, entry := range files {
		// A test names a member in what it says, not to read it.
		if discover.IsTestFile(file) {
			continue
		}
		for _, name := range entry.facts.Quoted {
			if memberNames[name] {
				quoted[name] = true
			}
		}
	}
	var shapeList [][]string
	for _, names := range slices.SortedFunc(maps.Keys(shapes), textorder.CodeUnits) {
		shapeList = append(shapeList, shapes[names])
	}
	if diagnostics == nil {
		diagnostics = []string{}
	}

	return &Result{
		Model: &model.Model{
			Version: version, Backend: semantic.Name, Root: root, Projects: projects, Modules: moduleList,
			Items: itemList, References: referenceList, Imports: importList, Generated: generatedPairs,
			UnresolvedImports: unresolvedList, UnresolvedNames: untypedList,
			QuotedNames: slices.SortedFunc(maps.Keys(quoted), textorder.CodeUnits), Shapes: shapeList, Diagnostics: diagnostics,
			Unparsed: unparsed,
		},
		State:    &State{Version: version, Schema: stateSchema, Key: stateKey, Files: records, Outside: outside, Listing: workspace.Listing},
		Resolved: resolved,
	}
}

func (s *State) file(file string) (FileRecord, bool) {
	if s == nil || s.Schema != stateSchema {
		return FileRecord{}, false
	}
	record, ok := s.Files[file]
	return record, ok
}

// reexported adds the names a re-export fact hands on to an edge's: all of them is no names.
func reexported(names []string, fact syntax.ImportFact) []string {
	if fact.ReexportsAll || len(fact.Reexports) == 0 {
		return nil
	}
	for _, name := range fact.Reexports {
		if !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	return names
}
