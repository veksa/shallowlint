package golang

import (
	"go/ast"
	"go/parser"
	"go/types"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
)

// readTests reads the `_test.go` files of a package once the repository's packages are loaded, the way `go test`
// builds them: the in-package tests checked together with the package's own files, as a second copy of it, and the
// external `_test` package checked on its own against that copy. Only the test files' records are written: the
// package's own come from its first read, and the copy's objects in them carry the same positions, so their keys
// are the same.
func (l *loader) readTests(p *pkg, files map[string]bool) *packageModel {
	var listed []*source
	for _, s := range l.testFilesOf(p.dir) {
		s.rel = filepath.ToSlash(mustRel(l.root, s.abs))
		if files[s.rel] && matches(contexts[p.platform], s.abs, s.text) {
			listed = append(listed, s)
		}
	}
	if len(listed) == 0 {
		return nil
	}
	parsed := l.parseEach(listed)
	name := ""
	for _, s := range p.sources {
		name = s.file.Name.Name
		break
	}
	var inside, outside []*source
	for _, s := range parsed {
		if strings.HasSuffix(s.file.Name.Name, "_test") && s.file.Name.Name != name {
			outside = append(outside, s)
		} else if name == "" || s.file.Name.Name == name {
			inside = append(inside, s)
		}
	}
	out := &packageModel{}
	variant := p
	if len(inside) > 0 {
		variant = &pkg{dir: p.dir, path: p.path, kind: fromRepo, scope: p.scope, platform: p.platform, emitted: files, keys: p.keys}
		l.checkTests(variant, append(slices.Clip(p.sources), inside...), inside, nil)
		out.add(variant.out)
	}
	if len(outside) > 0 {
		external := &pkg{dir: p.dir, path: p.path + "_test", kind: fromRepo, scope: p.scope, platform: p.platform, emitted: files}
		var override map[string]*types.Package
		if variant.types != nil {
			override = map[string]*types.Package{p.dir: variant.types}
		}
		l.checkTests(external, outside, outside, override)
		out.add(external.out)
	}
	return out
}

// parseEach parses files one by one, whatever packages they say to be of: the external tests' name differs from the
// package's own.
func (l *loader) parseEach(sources []*source) []*source {
	var parsed []*source
	for _, s := range sources {
		file, err := parser.ParseFile(l.fset, s.abs, s.text, parser.SkipObjectResolution)
		if file == nil {
			continue
		}
		if err != nil {
			l.note(s.rel + ": " + firstError(err))
		}
		s.file, s.tf = file, l.fset.File(file.Package)
		parsed = append(parsed, s)
	}
	return parsed
}

// checkTests type-checks a test build of a package and writes the records of its test files.
func (l *loader) checkTests(p *pkg, sources, tests []*source, override map[string]*types.Package) {
	info := l.checkBuild(p, sources, override)
	for _, s := range tests {
		s.generated = l.generatedReason(s)
	}
	l.emit(p, tests, info)
}

// checkBuild type-checks a second build of a package, of files its own build has not.
func (l *loader) checkBuild(p *pkg, sources []*source, override map[string]*types.Package) *types.Info {
	files := make([]*ast.File, len(sources))
	for i, s := range sources {
		files[i] = s.file
	}
	info := &types.Info{Uses: map[*ast.Ident]types.Object{}, Defs: map[*ast.Ident]types.Object{}}
	config := types.Config{
		Importer:    &importer{l: l, from: p, override: override},
		FakeImportC: true,
		Error:       func(error) {},
		Sizes:       types.SizesFor("gc", "amd64"),
	}
	checked, _ := config.Check(p.path, l.fset, files, info)
	l.mu.Lock()
	p.types = checked
	if checked != nil {
		l.byTypes[checked] = p
	}
	l.mu.Unlock()
	return info
}

// testFilesOf reads the folder's `_test.go` files, with their text.
func (l *loader) testFilesOf(dir string) []*source {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var sources []*source
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, "_test.go") || strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_") {
			continue
		}
		abs := filepath.Join(dir, name)
		if text, err := os.ReadFile(abs); err == nil {
			sources = append(sources, &source{abs: abs, text: text})
		}
	}
	atomic.AddInt64(&l.stats.Tests, int64(len(sources)))
	return sources
}

// add appends another package model's records.
func (out *packageModel) add(other *packageModel) {
	if other == nil {
		return
	}
	out.items = append(out.items, other.items...)
	out.references = append(out.references, other.references...)
	out.imports = append(out.imports, other.imports...)
	out.generated = append(out.generated, other.generated...)
	out.leftOutUses = append(out.leftOutUses, other.leftOutUses...)
	out.unresolved = append(out.unresolved, other.unresolved...)
	out.names = append(out.names, other.names...)
	out.files = append(out.files, other.files...)
}
