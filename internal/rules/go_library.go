package rules

import (
	"path"
	"strings"

	"github.com/veksa/shallowlint/internal/model"
)

// Nothing in a Go module says that it is a library. One where nothing runs is. One with commands is an application as
// a rule: they run on its packages, and a package they leave out is forgotten. But a library keeps commands too — a
// generator, an updater under `cmd/` — and those leave out most of what it has for the modules that import it.

// goCommands finds the packages with a `main` and the modules that have one. An example shows how to use what the
// module hands out: it runs, but the module is not there to run it.
func (d *liveness) goCommands() {
	d.commands, d.runs = map[string]bool{}, map[string]string{}
	dirs := map[string]string{}
	for _, project := range d.c.model.Projects {
		dirs[project.Config] = project.Dir
	}
	for _, item := range d.tops {
		if item.Kind != "function" || item.Name != "main" || d.f.languageOf(item.Module) != "go" || d.f.isTest(item.File) {
			continue
		}
		config := d.projectOf[item.Module]
		inside := "/" + strings.TrimPrefix(item.File, dirs[config])
		example := strings.Contains(inside, "/example/") || strings.Contains(inside, "/examples/")
		d.commands[item.Module] = !example
		if !example {
			d.runs[config] = dirs[config]
		}
	}
}

// importable: other modules may import the item's package. A command and what `internal/` holds they cannot, and what
// a module keeps under `cmd/` beside its commands is theirs.
func (d *liveness) importable(item *model.Item) bool {
	if _, command := d.commands[item.Module]; command || strings.Contains("/"+item.File, "/internal/") {
		return false
	}
	dir, runs := d.runs[d.projectOf[item.Module]]
	return !runs || !strings.HasPrefix(item.File, path.Join(dir, "cmd")+"/")
}

// goLibraries are the configs of the Go modules other modules import: nothing in them runs, or their commands reach
// less than half of the packages they let others import. One package left out is a forgotten one, unless it is the
// module's own, which its path names.
func (d *liveness) goLibraries() []string {
	reached := map[string]bool{}
	queue := []string{noModule}
	for module, runs := range d.commands {
		if runs {
			queue = append(queue, module)
		}
	}
	for len(queue) > 0 {
		module := queue[len(queue)-1]
		queue = queue[:len(queue)-1]
		if reached[module] {
			continue
		}
		reached[module] = true
		for _, edge := range d.importsFrom[module] {
			queue = append(queue, edge.To)
		}
	}
	// open are the packages with something for others, and left the ones of them no command reaches, by module.
	type packages struct {
		open, left map[string]bool
		own        bool
	}
	found := map[string]*packages{}
	for _, item := range d.tops {
		if !item.Exported || d.f.languageOf(item.Module) != "go" || d.f.isTest(item.File) || !d.importable(item) {
			continue
		}
		config := d.projectOf[item.Module]
		if found[config] == nil {
			found[config] = &packages{open: map[string]bool{}, left: map[string]bool{}}
		}
		found[config].open[item.Module] = true
		if !reached[item.Module] {
			found[config].left[item.Module] = true
			found[config].own = found[config].own || path.Dir(item.File) == path.Join(".", d.runs[config])
		}
	}
	var libraries []string
	for _, project := range d.c.model.Projects {
		if project.Language != "go" {
			continue
		}
		_, runs := d.runs[project.Config]
		of := found[project.Config]
		if !runs || of != nil && 2*len(of.left) > len(of.open) && (len(of.left) > 1 || of.own) {
			libraries = append(libraries, project.Config)
		}
	}
	return libraries
}
