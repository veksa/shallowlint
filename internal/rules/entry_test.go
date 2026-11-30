package rules

import (
	"slices"
	"testing"

	"github.com/veksa/shallowlint/internal/config"
	"github.com/veksa/shallowlint/internal/model"
)

// An entry glob that keeps nothing alive says so: one that matches only files no project reads, and one that matches
// nothing at all. One that matches a read file is quiet.
func TestEntryGlobsThatMatchNoReadFileAreWarned(t *testing.T) {
	cfg := config.Default()
	cfg.Rules.DeadExport.Entry = []string{"site/.gen/**", "site/src/main.ts", "site/missing/**"}
	m := &model.Model{Modules: []model.Module{{ID: "site/src/main", Files: []string{"site/src/main.ts"}}}}
	files := []string{"site/.gen/docs.ts", "site/src/main.ts"}
	want := []string{
		`rules.dead-export.entry "site/.gen/**" matches only files shallowlint does not read (site/.gen/docs.ts): an entry must be a source file of a project, not excluded or generated`,
		`rules.dead-export.entry "site/missing/**" matches no file`,
	}
	if got := EntryWarnings(m, cfg, files); !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}
