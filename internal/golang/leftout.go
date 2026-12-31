package golang

import (
	"go/ast"
	"go/token"
	"go/types"
	"maps"
	"path/filepath"
	"slices"

	"github.com/veksa/shallowlint/internal/model"
)

// The model leaves files out: the generated ones, no code of the repository's own, and the ones a package's build has
// no place for — another platform's, a custom tag's, a program `go run` takes alone (`//go:build ignore`). It has none
// of their declarations and none of their references. But a program runs them, so what they use is used: a wiring file
// calls the constructors, the Windows half of a package calls a helper that the other half has no need of.

// readLeftOut reads the files of a package's folder that its build has no place for, once every package of the
// repository is read; nil when there are none. The ones of the package itself are checked with its own files, and a
// name both declare is the own file's.
func (l *loader) readLeftOut(p *pkg) *packageModel {
	if len(p.leftOut) == 0 {
		return nil
	}
	byName := map[string][]*source{}
	for _, s := range l.parseEach(p.leftOut) {
		byName[s.file.Name.Name] = append(byName[s.file.Name.Name], s)
	}
	out := &packageModel{}
	for _, name := range slices.Sorted(maps.Keys(byName)) {
		files, module := byName[name], ""
		build := files
		if len(p.sources) > 0 && p.sources[0].file.Name.Name == name {
			build, module = append(slices.Clip(p.sources), files...), l.moduleOf(files[0].rel)
		}
		variant := &pkg{dir: p.dir, path: p.path, kind: fromRepo, scope: p.scope, platform: p.platform, emitted: p.emitted, keys: p.keys}
		e := &emitter{l: l, p: variant, info: l.checkBuild(variant, build, nil), out: out, known: map[*types.Package]*pkg{}}
		for _, s := range files {
			e.leftOutUses(s, module)
			e.namesByText(s)
		}
	}
	return out
}

// leftOutUses notes what a file left out uses of the repository's items, and the packages it imports. A method it
// adds to a type the model has belongs to that type, and is in use when the type is. A declaration named `_` checks
// something when it is compiled — that a type meets an interface, that constants have the values they had — and
// uses nothing.
func (e *emitter) leftOutUses(s *source, module string) {
	seen := map[model.LeftOutUse]bool{}
	add := func(use model.LeftOutUse) {
		if use.Module = module; !seen[use] {
			seen[use] = true
			e.out.leftOutUses = append(e.out.leftOutUses, use)
		}
	}
	for _, spec := range s.file.Imports {
		path, ok := stringOf(spec.Path)
		if !ok || path == "C" || path == "unsafe" {
			continue
		}
		if dir, k := e.l.resolve(path, e.p); dir != "" && k == fromRepo {
			add(model.LeftOutUse{Import: packageModule(filepath.ToSlash(mustRel(e.l.root, dir)))})
		}
	}
	uses := func(node ast.Node, from string) {
		ast.Inspect(node, func(n ast.Node) bool {
			if id, ok := n.(*ast.Ident); ok && e.info.Uses[id] != nil {
				if target := e.targetOf(e.info.Uses[id]); target != "" {
					add(model.LeftOutUse{From: from, Target: target})
				}
			}
			return true
		})
	}
	for _, decl := range s.file.Decls {
		switch d := decl.(type) {
		case *ast.FuncDecl:
			if d.Name.Name == "_" {
				continue
			}
			from := ""
			if d.Recv != nil && len(d.Recv.List) > 0 {
				if receiver := embeddedName(d.Recv.List[0].Type); receiver != nil && e.info.Uses[receiver] != nil {
					from = e.targetOf(e.info.Uses[receiver])
				}
			}
			uses(d, from)
		case *ast.GenDecl:
			if d.Tok == token.IMPORT {
				continue
			}
			for _, spec := range d.Specs {
				if values, ok := spec.(*ast.ValueSpec); ok && len(values.Names) == 1 && values.Names[0].Name == "_" {
					continue
				}
				uses(spec, "")
			}
		}
	}
}
