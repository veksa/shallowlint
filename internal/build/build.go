// Package build builds the model: it reads every owned file's facts, resolves references and imports once per
// platform, and merges the passes so a reference seen on iOS and Android is one reference.
package build

import (
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/veksa/shallowlint/internal/discover"
	"github.com/veksa/shallowlint/internal/model"
)

// Result is a build's model, its state, and how many files the compiler was asked about.
type Result struct {
	Model    *model.Model
	State    *State
	Resolved int
}

// Build builds the model of a discovered workspace, reusing what previous has where nothing changed.
func Build(workspace *discover.Workspace, version string, previous *State) *Result {
	if previous != nil && previous.Version != version {
		previous = nil
	}
	files := readSources(workspace, version, previous)
	declared := declarationsOf(files)
	found, asked := resolve(files, declared, previous)
	g := newGraph(files, declared)
	for _, project := range workspace.Projects {
		for _, platform := range project.Platforms {
			for _, file := range slices.Concat(project.Files, project.Generated) {
				if pass, ok := found[file][model.Platform(platform).Key()]; ok {
					g.take(file, model.Platform(platform), pass)
				}
			}
		}
	}
	return &Result{Model: g.model(version), State: files.state(version, found), Resolved: asked}
}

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
