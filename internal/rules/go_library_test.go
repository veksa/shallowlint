package rules

import (
	"path"
	"slices"
	"strings"
	"testing"

	"github.com/veksa/shallowlint/internal/config"
	"github.com/veksa/shallowlint/internal/model"
)

// A Go module with commands is a library when they leave most of its packages alone; an application's forgotten
// package stays reported.
func TestAGoLibraryMayHaveCommands(t *testing.T) {
	for _, test := range []struct {
		name string
		// packages are a module's, `folder` or `folder: imports`; the ones ending in `!` have a `main`.
		packages []string
		// dead are the packages reported.
		dead []string
	}{
		{"nothing runs", []string{"queue", "store"}, nil},
		{"an application", []string{"cmd/server!: queue store", "queue", "store", "internal/ring"}, []string{"internal/ring"}},
		{"one package left out", []string{"cmd/server!: queue", "queue", "store"}, []string{"store"}},
		{"half of the packages left out", []string{"cmd/server!: queue cache", "queue", "cache", "store", "ring"}, []string{"ring", "store"}},
		{"the only package left out", []string{".!", "store"}, []string{"store"}},
		{"a generator that uses none", []string{"cmd/gen!", "queue", "store", "internal/ring"}, []string{"internal/ring"}},
		{"a generator that uses one of three", []string{"cmd/gen!: queue", "queue", "store", "ring"}, nil},
		{"the module's own package and a generator", []string{"cmd/gen!", "."}, nil},
		{"the generator's own package", []string{"cmd/gen!", "cmd/gen/names", "queue", "store"}, []string{"cmd/gen/names"}},
		{"only examples run", []string{"examples/fill!: queue", "queue", "store"}, nil},
		{"an example of an application's kit", []string{"cmd/server!: kit store", "examples/fill!: kit", "kit", "store", "old"}, []string{"old"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			m := &model.Model{Projects: []model.ProjectSummary{{Config: "go.mod", Language: "go"}}}
			for _, line := range test.packages {
				folder, imports, _ := strings.Cut(line, ": ")
				folder, command := strings.CutSuffix(folder, "!")
				file := path.Join(folder, "code.go")
				m.Modules = append(m.Modules, model.Module{ID: folder, Project: "go.mod", Files: []string{file}})
				if command {
					m.Items = append(m.Items, model.Item{Key: file + ":main", Name: "main", Kind: "function", Module: folder, File: file, Line: 1})
				} else {
					m.Items = append(m.Items, model.Item{Key: file + ":Do", Name: "Do", Kind: "function", Exported: true, Module: folder, File: file, Line: 1})
				}
				for _, to := range strings.Fields(imports) {
					from := file + ":main"
					m.Imports = append(m.Imports, model.ImportEdge{From: folder, To: to, Kind: "static", File: file, Line: 1})
					m.References = append(m.References, model.Reference{Target: path.Join(to, "code.go") + ":Do", From: &from, Module: folder, File: file, Line: 1})
				}
			}
			var dead []string
			for _, finding := range Run(m, config.Default()) {
				if finding.Rule == DeadExport {
					dead = append(dead, path.Dir(finding.File))
				}
			}
			slices.Sort(dead)
			if !slices.Equal(dead, test.dead) {
				t.Errorf("dead %v, want %v", dead, test.dead)
			}
		})
	}
}
