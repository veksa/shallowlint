package golang

import (
	"go/ast"
	"go/types"
	"strings"
)

// The packages of other modules are on disk only once they are downloaded. What those that are not would call is not
// known, and nothing that they may call is taken for unused.

// missing are the packages of other modules that are not on disk, by the folder of the project that imports them. One of
// the repository's own modules that is not there is a generator's to make.
func (l *loader) missing(roots []rootPackage) map[string][]string {
	found := map[string][]string{}
	for _, r := range roots {
		if r.p.out == nil {
			continue
		}
		for _, where := range r.p.out.unresolved {
			_, imported, _ := strings.Cut(where, ": ")
			first, _, _ := strings.Cut(imported, "/")
			if strings.Contains(first, ".") && !l.isOwn(imported) {
				found[r.project.Dir] = append(found[r.project.Dir], imported)
			}
		}
	}
	return found
}

func (l *loader) isOwn(importPath string) bool {
	for _, mod := range l.modules {
		if within(importPath, mod.Path) {
			return true
		}
	}
	return false
}

// open are the packages of the repository whose values may get to code that is not on disk: the ones that import it, and
// those that import these or are imported by them, at any remove.
func (l *loader) open() map[*types.Package]bool {
	near := map[*types.Package][]*types.Package{}
	found := map[*types.Package]bool{}
	var queue []*types.Package
	for checked, p := range l.byTypes {
		if p.emitted == nil {
			continue
		}
		if p.out != nil && len(p.out.unresolved) > 0 {
			found[checked] = true
			queue = append(queue, checked)
		}
		for _, imported := range checked.Imports() {
			if to := l.byTypes[imported]; to != nil && to.emitted != nil {
				near[checked] = append(near[checked], imported)
				near[imported] = append(near[imported], checked)
			}
		}
	}
	for len(queue) > 0 {
		next := queue[0]
		queue = queue[1:]
		for _, other := range near[next] {
			if !found[other] {
				found[other] = true
				queue = append(queue, other)
			}
		}
	}
	return found
}

// unknown notes a name read off a value whose type is not known: it may be a member's of any type.
func (w *walker) unknown(id *ast.Ident) {
	selector, ok := w.above(1).(*ast.SelectorExpr)
	if !ok || selector.Sel != id {
		return
	}
	if base, ok := selector.X.(*ast.Ident); ok {
		if _, isPackage := w.e.info.Uses[base].(*types.PkgName); isPackage {
			return
		}
	}
	w.e.out.names = append(w.e.out.names, w.s.rel+": "+id.Name)
}
