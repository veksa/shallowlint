package frontend

import (
	"sync"

	"github.com/veksa/shallowlint/internal/golang"
	"github.com/veksa/shallowlint/internal/installed"
)

var toolchain = sync.OnceValue(golang.FindToolchain)

// readGo reads Go modules with package golang and writes its records as a frontend's output.
func readGo(options Options, projects []Project) (*Output, error) {
	input := golang.Input{Root: options.Root, Files: options.Files, Generated: options.Generated, Toolchain: toolchain()}
	for _, project := range projects {
		input.Projects = append(input.Projects, golang.Project{Dir: project.Dir, Files: project.Files, Tests: project.Tests})
	}
	result, err := golang.Read(input)
	if err != nil {
		return nil, err
	}
	return outputOf(result), nil
}

func notDownloaded(missing map[string][]string) string {
	return "go: packages the code imports are not on disk (" + installed.List(missing) + "): run go mod download to check the methods they may call"
}

func outputOf(result *golang.Result) *Output {
	output := &Output{
		Protocol: Protocol, Frontend: "go", Backend: "go/types", Modules: result.Modules, Items: result.Items,
		References: result.References, Imports: result.Imports, Diagnostics: result.Diagnostics, Unparsed: result.Unparsed,
		Generated: result.Generated, LeftOutUses: result.LeftOutUses, UnresolvedImports: result.UnresolvedImports,
		UnresolvedNames: result.UnresolvedNames, Tests: result.Tests, Missing: result.Missing,
	}
	for _, project := range result.Projects {
		output.Projects = append(output.Projects, struct {
			Config string `json:"config"`
			Dir    string `json:"dir"`
			Files  int    `json:"files"`
		}{project.Config, project.Dir, project.Files})
	}
	return output
}
