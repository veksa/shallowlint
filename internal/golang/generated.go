package golang

import (
	"go/ast"
	"go/token"
	"path/filepath"

	"github.com/veksa/shallowlint/internal/model"
)

// A generated file is no code of the repository's own: the model has none of its declarations and none of its
// references. But a program runs it, so what it uses is used: a wiring file calls the constructors, a file of
// queries fills in a type written by hand.

// generatedUses notes what a generated file uses of the repository's items, and the packages it imports. A method it
// adds to a type written by hand belongs to that type, and is in use when the type is. A declaration named `_` checks
// something when it is compiled — that a type meets an interface, that constants have the values they had — and
// uses nothing.
func (e *emitter) generatedUses(s *source) {
	module := e.l.moduleOf(s.rel)
	seen := map[model.GeneratedUse]bool{}
	add := func(use model.GeneratedUse) {
		if use.Module = module; !seen[use] {
			seen[use] = true
			e.out.generatedUses = append(e.out.generatedUses, use)
		}
	}
	for _, spec := range s.file.Imports {
		path, ok := stringOf(spec.Path)
		if !ok || path == "C" || path == "unsafe" {
			continue
		}
		if dir, k := e.l.resolve(path, e.p); dir != "" && k == fromRepo {
			add(model.GeneratedUse{Import: packageModule(filepath.ToSlash(mustRel(e.l.root, dir)))})
		}
	}
	uses := func(node ast.Node, from string) {
		ast.Inspect(node, func(n ast.Node) bool {
			if id, ok := n.(*ast.Ident); ok && e.info.Uses[id] != nil {
				if target := e.targetOf(e.info.Uses[id]); target != "" {
					add(model.GeneratedUse{From: from, Target: target})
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
