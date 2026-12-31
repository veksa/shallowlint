package frontend

import (
	"path"
	"strings"

	"github.com/veksa/shallowlint/internal/model"
	"github.com/veksa/shallowlint/internal/textorder"
)

// Merge adds a frontend's records to the model. A folder module both sides have stays one module, owned by the
// project that had it first; a file module whose id another language already holds (Show.ts and Show.kt in one
// folder) takes its extension, so the two never merge into one module.
func Merge(d Descriptor, m *model.Model, output *Output) {
	existing := map[string]bool{}
	for _, module := range m.Modules {
		existing[module.ID] = true
	}
	renamed := map[string]string{}
	for _, module := range output.Modules {
		if existing[module.ID] && len(module.Files) > 0 {
			renamed[module.ID] = module.ID + path.Ext(module.Files[0])
		}
	}
	id := func(module string) string {
		if to, ok := renamed[module]; ok {
			return to
		}
		return module
	}

	var part model.Model
	for _, project := range output.Projects {
		part.Projects = append(part.Projects, model.ProjectSummary{
			Config: project.Config, Dir: project.Dir, Presets: []string{}, Platforms: []model.Platform{""},
			Files: project.Files, Language: d.Language,
		})
	}
	for _, module := range output.Modules {
		module.ID = id(module.ID)
		if existing[module.ID] {
			continue
		}
		if module.Parent != nil {
			parent := id(*module.Parent)
			module.Parent = &parent
		}
		if module.Files == nil {
			module.Files = []string{}
		}
		part.Modules = append(part.Modules, module)
	}
	for _, item := range output.Items {
		item.Module = id(item.Module)
		if item.Decorators == nil {
			item.Decorators = []string{}
		}
		part.Items = append(part.Items, item)
	}
	for _, reference := range output.References {
		reference.Module = id(reference.Module)
		if reference.Platforms == nil {
			reference.Platforms = []model.Platform{""}
		}
		part.References = append(part.References, reference)
	}
	for _, edge := range output.Imports {
		edge.From = id(edge.From)
		if !strings.HasPrefix(edge.To, "package:") {
			edge.To = id(edge.To)
		}
		if edge.Platforms == nil {
			edge.Platforms = []model.Platform{""}
		}
		part.Imports = append(part.Imports, edge)
	}
	part.Tests = testsOf(d, output)
	part.Scripts = output.Scripts
	part.Generated = output.Generated
	for _, use := range output.LeftOutUses {
		use.Module, use.Import = id(use.Module), id(use.Import)
		part.LeftOutUses = append(part.LeftOutUses, use)
	}
	part.UnresolvedImports = output.UnresolvedImports
	part.UnresolvedNames = output.UnresolvedNames
	part.Diagnostics = output.Diagnostics
	for _, file := range output.Unparsed {
		file.Language = d.Language
		part.Unparsed = append(part.Unparsed, file)
	}
	m.Merge(part, func(a, b model.Module) int {
		if c := textorder.Compare(a.ID, b.ID); c != 0 {
			return c
		}
		return textorder.CodeUnits(a.ID, b.ID)
	})
}

// testsOf are the files the frontend calls tests, and those its language's test pattern names.
func testsOf(d Descriptor, output *Output) []string {
	var tests []string
	named := map[string]bool{}
	add := func(file string) {
		if !named[file] {
			named[file] = true
			tests = append(tests, file)
		}
	}
	for _, file := range output.Tests {
		add(file)
	}
	for _, module := range output.Modules {
		for _, file := range module.Files {
			if d.Tests != nil && d.Tests.MatchString(file) {
				add(file)
			}
		}
	}
	return tests
}
