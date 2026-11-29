package frontend

import (
	"path"
	"strings"

	"github.com/veksa/shallowlint/internal/model"
	"github.com/veksa/shallowlint/internal/textorder"
)

// merge adds a frontend's records to the model. A folder module both sides have stays one module, owned by the
// project that had it first; a file module whose id another language already holds (Show.ts and Show.kt in one
// folder) takes its extension, so the two never merge into one module.
func merge(d Descriptor, m *model.Model, output *Output) {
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
	// The files the frontend calls tests, and those its language's test pattern names.
	tests := map[string]bool{}
	for _, file := range output.Tests {
		if !tests[file] {
			tests[file] = true
			part.Tests = append(part.Tests, file)
		}
	}
	for _, module := range output.Modules {
		for _, file := range module.Files {
			if d.Tests != nil && d.Tests.MatchString(file) && !tests[file] {
				tests[file] = true
				part.Tests = append(part.Tests, file)
			}
		}
	}
	part.Generated = output.Generated
	part.UnresolvedImports = output.UnresolvedImports
	part.Diagnostics = output.Diagnostics
	m.Merge(part, func(a, b model.Module) int {
		if c := textorder.Compare(a.ID, b.ID); c != 0 {
			return c
		}
		return textorder.CodeUnits(a.ID, b.ID)
	})
}

// ModelOf is the model of a frontend's output alone, as shallowlint would merge it into a repository with no
// TypeScript: what the rules' tests read.
func ModelOf(d Descriptor, root string, data []byte) (*model.Model, error) {
	output, err := Decode(d, data)
	if err != nil {
		return nil, err
	}
	m := &model.Model{
		Root: root, Projects: []model.ProjectSummary{}, Modules: []model.Module{}, Items: []model.Item{},
		References: []model.Reference{}, Imports: []model.ImportEdge{}, Generated: model.Ordered{},
		UnresolvedImports: []string{}, Diagnostics: []string{},
	}
	merge(d, m, output)
	return m, nil
}
