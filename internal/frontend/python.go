package frontend

import (
	"github.com/veksa/shallowlint/internal/python"
)

// readPython reads Python projects with package python and writes its records as a frontend's output.
func readPython(options Options, projects []Project) (*Output, error) {
	list := make([]python.Project, 0, len(projects))
	for _, project := range projects {
		list = append(list, python.Project{Config: project.Config, Dir: project.Dir, Files: project.Files, Tests: project.Tests})
	}
	result := python.Build(options.Root, list, options.Generated)
	output := &Output{
		Protocol: Protocol, Frontend: "python", Backend: "shallowlint", Modules: result.Modules, Items: result.Items,
		References: result.References, Imports: result.Imports, Diagnostics: result.Diagnostics, Unparsed: result.Unparsed,
		Generated: result.Generated, LeftOutUses: result.LeftOutUses, Tests: result.Tests, Scripts: result.Scripts,
	}
	for _, project := range result.Projects {
		output.Projects = append(output.Projects, struct {
			Config string `json:"config"`
			Dir    string `json:"dir"`
			Files  int    `json:"files"`
		}{project.Config, project.Dir, project.Files})
	}
	return output, nil
}
