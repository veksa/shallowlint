package build

import (
	"slices"

	"github.com/veksa/shallowlint/internal/discover"
	"github.com/veksa/shallowlint/internal/model"
	"github.com/veksa/shallowlint/internal/semantic"
	"github.com/veksa/shallowlint/internal/syntax"
)

// passes are what the compiler found in each file on each platform.
type passes map[string]map[string]Pass

func (p passes) set(file, platform string, pass Pass) {
	if p[file] == nil {
		p[file] = map[string]Pass{}
	}
	p[file][platform] = pass
}

// resolve asks the compiler what the names in the files mean, and tells how many files it asked about. What the last
// build was told of a file still holds unless something the file depends on has changed.
func resolve(s *sources, declared *declarations, previous *State) (passes, int) {
	found, asked := passes{}, 0
	var stale map[string]bool
	if previous != nil && previous.Key == s.key {
		stale = previous.stale(s)
	}
	session := semantic.OpenWorkspace(s.workspace.Root, s.workspace.Packages, s.globals, s.texts)
	defer session.Close()
	for _, project := range s.workspace.Projects {
		for _, platform := range project.Platforms {
			id := model.Platform(platform).Key()
			var ask []string
			for _, file := range slices.Concat(project.Files, project.Generated) {
				// A generated file that imports nothing uses nothing of the repository's.
				if entry := s.files[file]; !discover.VisibleOn(file, platform) || entry.generated && len(entry.facts.Imports) == 0 {
					continue
				}
				if stale != nil && !stale[file] {
					if pass, ok := previous.Files[file].Passes[id]; ok {
						found.set(file, id, pass)
						continue
					}
				}
				ask = append(ask, file)
			}
			if len(ask) == 0 {
				continue
			}
			asked += len(ask)
			program := session.OpenProject(project, platform, ask, s.required(ask))
			for _, file := range ask {
				found.set(file, id, s.passOf(program, file, declared))
			}
			program.Close()
		}
	}
	return found, asked
}

// required are the `require(…)` calls of the files.
func (s *sources) required(files []string) map[string][]semantic.Import {
	required := map[string][]semantic.Import{}
	for _, file := range files {
		for _, fact := range s.files[file].facts.Imports {
			if fact.Kind == syntax.ImportRequire {
				required[file] = append(required[file], semantic.Import{Specifier: fact.Specifier, Position: fact.Position})
			}
		}
	}
	return required
}

// passOf asks a program about one of its files.
func (s *sources) passOf(program *semantic.Project, file string, declared *declarations) Pass {
	facts := &s.files[file].facts
	bound := map[string]bool{}
	imports := make([]semantic.Import, len(facts.Imports))
	for i, fact := range facts.Imports {
		imports[i] = semantic.Import{Specifier: fact.Specifier, Position: fact.Position}
		for _, binding := range fact.Bindings {
			bound[binding] = true
		}
	}
	// named are the references that may name an item, called those a method is called on.
	var named, called, calledAt []int
	positions := []int{}
	for index, reference := range facts.References {
		if declared.names[reference.Name] || bound[reference.Name] {
			named = append(named, index)
			positions = append(positions, reference.Position)
		}
		if reference.Via >= 0 {
			called = append(called, index)
			calledAt = append(calledAt, reference.Via)
		}
	}
	var calls []int
	for at, builtIn := range program.BuiltIn(file, calledAt) {
		if !builtIn {
			calls = append(calls, called[at])
		}
	}
	targets := []Target{}
	add := func(index int, key string) {
		if declared.items.at[key] != nil {
			targets = append(targets, Target{index, key})
		}
	}
	for at, keys := range program.Resolve(file, positions) {
		for _, key := range keys {
			add(named[at], key)
		}
	}
	reached := program.Reached(file)
	for _, use := range reached.Modules {
		index := slices.IndexFunc(facts.References, func(reference syntax.ReferenceFact) bool { return reference.Position == use.Position })
		if index < 0 {
			continue
		}
		for _, export := range use.Exports {
			add(index, export)
		}
	}
	messages := program.Messages(file)
	return Pass{
		Targets:      targets,
		Imports:      program.ResolveImports(file, imports),
		Dependencies: program.Dependencies(file, func(file string) bool { return s.files[file] != nil }),
		Implemented:  reached.Implemented,
		Untyped:      reached.Untyped,
		Taken:        reached.Taken,
		Messages:     messages,
		Calls:        calls,
		Checked:      program.Checked(file),
	}
}
