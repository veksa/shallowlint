package rules

import (
	"cmp"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/veksa/shallowlint/internal/model"
	"github.com/veksa/shallowlint/internal/textorder"
)

// nodeModules are the modules Node.js itself provides, importable without the `node:` prefix.
var nodeModules = map[string]bool{}

// hostModules are packages a bundler or a host provides, not a package manager.
var hostModules = map[string]bool{"server-only": true, "client-only": true, "bun": true, "electron": true}

func init() {
	for _, name := range strings.Fields(`assert async_hooks buffer child_process cluster console constants crypto dgram
		diagnostics_channel dns domain events fs http http2 https inspector module net os path perf_hooks process
		punycode querystring readline repl stream string_decoder sys timers tls trace_events tty url util v8 vm wasi
		worker_threads zlib`) {
		nodeModules[name] = true
	}
}

var importerFile = regexp.MustCompile(`\.[cm]?[jt]sx?$`)

// packageSpecifier is a bare specifier a package manager's package can have: `name`, `@scope/name`, and paths in them.
var packageSpecifier = regexp.MustCompile(`^(?:@[a-zA-Z0-9~][\w.~-]*/)?[a-zA-Z0-9][\w.-]*(?:/|$)`)

// undeclaredDependency reports a package the code imports and no package.json at the file's folder or above declares:
// it is there only because another package brought it, and goes or changes its version when that one does. One finding per
// package and package.json, listing the imports.
func undeclaredDependency(c *context) []Finding {
	if len(c.model.PackageRoots) == 0 {
		return nil
	}
	share := newSharing(c.model.PackageRoots)
	declares := map[string]map[string]bool{}
	for _, root := range c.model.PackageRoots {
		declares[root.Dir] = map[string]bool{}
		for _, name := range root.Declares {
			declares[root.Dir][name] = true
		}
	}
	ignored := map[string]bool{}
	for _, name := range c.config.Rules.UndeclaredDependency.Ignore {
		ignored[name] = true
	}
	above := map[string]bool{}
	var importMaps []string
	if c.model.Manifests != nil {
		for _, name := range c.model.Manifests.Above {
			above[name] = true
		}
		importMaps = c.model.Manifests.ImportMaps
	}
	own := map[string]map[string]bool{}
	for _, project := range c.model.Projects {
		if project.Package != nil {
			root := share.rootOf(project.Dir + "/package.json")
			if own[root] == nil {
				own[root] = map[string]bool{}
			}
			own[root][*project.Package] = true
		}
	}
	type group struct{ root, name string }
	imports := map[group][]*model.ImportEdge{}
	var order []group
	for i := range c.facts.imports {
		edge := &c.facts.imports[i]
		name, external := strings.CutPrefix(edge.To, "package:")
		if !external || edge.Own || !importerFile.MatchString(edge.File) || !packageSpecifier.MatchString(edge.Specifier) ||
			nodeModules[strings.SplitN(name, "/", 2)[0]] || hostModules[name] || ignored[name] || above[name] || above[typesOf(name)] ||
			slices.ContainsFunc(importMaps, func(dir string) bool { return inFolder(edge.File, dir) }) {
			continue
		}
		root, held, declared := "", false, false
		for _, dir := range share.dirs {
			if !inFolder(edge.File, dir) {
				continue
			}
			if !held {
				root, held = dir, true
				declared = own[dir][name]
			}
			declared = declared || declares[dir][name] || declares[dir][typesOf(name)]
		}
		if !held || declared {
			continue
		}
		g := group{root, name}
		if imports[g] == nil {
			order = append(order, g)
		}
		imports[g] = append(imports[g], edge)
	}
	findings := make([]Finding, 0, len(order))
	for _, g := range order {
		findings = append(findings, undeclaredFinding(g.root, g.name, imports[g]))
	}
	return findings
}

func inFolder(file, dir string) bool { return dir == "" || strings.HasPrefix(file, dir+"/") }

// typesOf is the package that holds another's types: `@types/hast`, `@types/babel__core`.
func typesOf(name string) string {
	return "@types/" + strings.Replace(strings.TrimPrefix(name, "@"), "/", "__", 1)
}

func undeclaredFinding(root, name string, imports []*model.ImportEdge) Finding {
	slices.SortStableFunc(imports, func(a, b *model.ImportEdge) int {
		return cmp.Or(textorder.Compare(a.File, b.File), a.Line-b.Line)
	})
	manifest := "package.json"
	if root != "" {
		manifest = root + "/package.json"
	}
	files := map[string]bool{}
	var notes []Note
	types := true
	for i, edge := range imports {
		files[edge.File] = true
		types = types && edge.Kind == "type"
		if i == maxPlaces {
			notes = append(notes, note(fmt.Sprintf("… %d more", len(imports)-maxPlaces)))
		}
		if i < maxPlaces {
			notes = append(notes, note(fmt.Sprintf("imported at %s:%d", edge.File, edge.Line)))
		}
	}
	what := "is imported"
	if types {
		what = "is imported for its types"
	}
	notes = append(notes, help("add it to "+manifest+" with the version the code is written for, or stop importing it"))
	return Finding{
		Rule:     UndeclaredDependency,
		Key:      "undeclared-dependency:" + Show(root) + "#" + name,
		Severity: "warning",
		Message: fmt.Sprintf("%s %s in %d %s, but %s does not declare it", name, what, len(files),
			pluralWord(len(files), "file", "files"), manifest),
		File:   imports[0].File,
		Line:   imports[0].Line,
		Column: 1,
		Notes:  notes,
		Metric: len(files),
	}
}
