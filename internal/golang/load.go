package golang

import (
	"bytes"
	"errors"
	"go/ast"
	"go/build"
	"go/parser"
	"go/scanner"
	"go/token"
	"go/types"
	"io"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/veksa/shallowlint/internal/genheader"
	"github.com/veksa/shallowlint/internal/model"
)

// kind is where a package comes from.
type kind int

const (
	// fromRepo is a package of the repository the model is for; one of its projects owns its files.
	fromRepo kind = iota
	// fromLocal is a package on disk outside the projects: a workspace or replacement folder, or a repository
	// folder no project owns. Read for its declarations only.
	fromLocal
	fromStd
	// fromModule is a package of a downloaded module (the module cache) or of a vendor folder.
	fromModule
)

// pkg is one package the reader loads: once, by whoever asks first.
type pkg struct {
	dir  string
	path string
	kind kind
	// scope resolves the package's imports: the module it belongs to, or the one that asked for it first.
	scope *scope
	// emitted are the files of the package the model is written for, relative to the root; nil for a package that
	// is only read for its declarations.
	emitted map[string]bool
	// platform is the index of the context the package is read for: a repository package picks its own, any other
	// is read for the platform of the package that imports it, once per platform.
	platform int

	// sources are the parsed files of a package the model is written for, for the build of its tests; leftOut the
	// ones of its folder that its own build has no place for.
	sources, leftOut []*source

	// done is closed once the package is read, nil until someone starts; needs is the package it waits for meanwhile.
	// Both are the loader's, under its lock.
	done  chan struct{}
	needs *pkg

	types *types.Package
	out   *packageModel
	// keys are the model keys of the items the package declares, by the position of their name.
	keys map[token.Pos]string
}

// scope is what resolves imports for the packages of one module: its go.mod, the go.work that governs it, its
// vendor folder.
type scope struct {
	mod    *goMod
	work   *goMod
	vendor string
}

// source is one parsed file of a package being checked.
type source struct {
	abs, rel string
	text     []byte
	file     *ast.File
	tf       *token.File
	// generated is why the file is left out of the model, or "" for a file whose items the model holds.
	generated string
	// lineUnits are the UTF-16 offsets of the line starts, made on first use; empty for an ASCII file.
	lineUnits []int
}

type loader struct {
	root      string
	fset      *token.FileSet
	toolchain Toolchain
	// modules are the modules whose folders are on disk — the repository's own and the workspace's — longest path
	// first, so the first that holds an import path is the one the go command would pick.
	modules []*goMod
	// generatedByConfig is why the config or .gitattributes calls a repository file generated, "" when neither does.
	generatedByConfig func(string) string

	mu      sync.Mutex
	pkgs    map[string]*pkg
	byTypes map[*types.Package]*pkg
	dirs    map[string]bool
	// circle: a package waited for one that waits for it, and the import between them was left unresolved.
	circle bool
	// apart: a downloaded package takes the versions its module asks for, never a package of the repository.
	apart bool
	// unresolved are the imports nothing provides, as `file: path`.
	unresolved map[string]bool
	// unparsed are the repository's files with a syntax error, by path.
	unparsed map[string]model.Unparsed
	// named are the repository's named types, by item key, as the package's own build (not its test build) checked
	// them: what implements which interface is read off them.
	named map[string]*types.TypeName
	// locals are the types the repository's functions declare for themselves.
	locals []*types.TypeName
	// inPlace are the methods of interfaces that packages outside the repository write in place, by name.
	inPlace map[string]map[shape]bool

	stats Stats

	scopes, works sync.Map

	// files are the repository's, for the templates among them; byBase the ones that may be, by their name.
	files  []string
	byBase struct {
		once  sync.Once
		files map[string][]string
	}
	// templates are the names each template file read so far uses, by its path.
	templates sync.Map
}

// Stats are counts for the measurements: how many packages of each origin were read, how many imports stayed
// unresolved.
type Stats struct {
	Repo, Local, Std, Module int64
	Unresolved               int64
	TypeErrors               int64
	ConstrainedOut           int64
	// Tests counts the test files read.
	Tests int64
}

var errUnresolved = errors.New("not found")

// contexts are the platforms a repository package is read for: the one that keeps most of its files wins, the
// first on a tie. Downloaded and standard packages are read for the first, so they agree with each other.
var contexts = []build.Context{platform("linux", "amd64"), platform("darwin", "arm64"), platform("windows", "amd64")}

func platform(goos, goarch string) build.Context {
	c := build.Default
	c.GOOS, c.GOARCH = goos, goarch
	c.CgoEnabled = true
	c.BuildTags = nil
	// Not the toolchain's own tags, which tell how shallowlint was built. The second version of encoding/json is behind
	// one, on by default from Go 1.27: whoever imports it or its Marshaler has it on.
	c.ToolTags = []string{"goexperiment.jsonv2"}
	c.Dir = ""
	return c
}

// matches tells whether a file is part of its package on the platform: its name suffix and its build constraints.
func matches(c build.Context, abs string, text []byte) bool {
	c.OpenFile = func(string) (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(text)), nil }
	ok, err := c.MatchFile(filepath.Dir(abs), filepath.Base(abs))
	return ok && err == nil
}

func (l *loader) isDir(dir string) bool {
	l.mu.Lock()
	known, ok := l.dirs[dir]
	l.mu.Unlock()
	if ok {
		return known
	}
	info, err := os.Stat(dir)
	value := err == nil && info.IsDir()
	l.mu.Lock()
	l.dirs[dir] = value
	l.mu.Unlock()
	return value
}

// resolve finds the folder of an import as the go command would, without running it: the standard library's vendor
// folder for the library's own imports, the modules on disk, the replacements, the standard library, the vendor
// folder, then the module cache at the version go.mod requires.
func (l *loader) resolve(importPath string, from *pkg) (string, kind) {
	if from.kind == fromStd && l.toolchain.GOROOT != "" {
		if dir := filepath.Join(l.toolchain.GOROOT, "src", "vendor", filepath.FromSlash(importPath)); l.isDir(dir) {
			return dir, fromStd
		}
	}
	apart := l.apart && from.kind == fromModule
	for _, mod := range l.modules {
		if within(importPath, mod.Path) && !apart {
			// Copies and exercises share a path (`module app`): a package imports from its own module.
			if s := from.scope; s != nil && s.mod != nil && s.mod.Path == mod.Path {
				mod = s.mod
			}
			dir := filepath.Join(mod.Dir, filepath.FromSlash(strings.TrimPrefix(strings.TrimPrefix(importPath, mod.Path), "/")))
			if l.isDir(dir) {
				return dir, l.kindOf(dir)
			}
			break
		}
	}
	s := from.scope
	if s != nil {
		for _, file := range []*goMod{s.work, s.mod} {
			if file == nil {
				continue
			}
			for _, r := range file.Replace {
				if !within(importPath, r.Old) {
					continue
				}
				if r.Version != "" && s.mod != nil && s.mod.Require[r.Old] != r.Version {
					continue
				}
				rest := strings.TrimPrefix(strings.TrimPrefix(importPath, r.Old), "/")
				if r.Dir != "" {
					if dir := filepath.Join(r.Dir, filepath.FromSlash(rest)); l.isDir(dir) && !apart {
						return dir, l.kindOf(dir)
					}
				} else if dir := l.cached(r.New, r.NewVersion, rest); dir != "" {
					return dir, fromModule
				}
			}
		}
	}
	first, _, _ := strings.Cut(importPath, "/")
	if !strings.Contains(first, ".") && l.toolchain.GOROOT != "" {
		if dir := filepath.Join(l.toolchain.GOROOT, "src", filepath.FromSlash(importPath)); l.isDir(dir) {
			return dir, fromStd
		}
	}
	if s == nil || s.mod == nil {
		return "", 0
	}
	if s.vendor != "" {
		if dir := filepath.Join(s.vendor, filepath.FromSlash(importPath)); l.isDir(dir) {
			return dir, fromModule
		}
		return "", 0
	}
	best := ""
	for module := range s.mod.Require {
		if within(importPath, module) && len(module) > len(best) {
			best = module
		}
	}
	if best != "" {
		if dir := l.cached(best, s.mod.Require[best], strings.TrimPrefix(strings.TrimPrefix(importPath, best), "/")); dir != "" {
			return dir, fromModule
		}
	}
	return "", 0
}

// cached is the folder of a package in the module cache, or "" when the module was never downloaded.
func (l *loader) cached(module, version, rest string) string {
	if l.toolchain.GOMODCACHE == "" || version == "" {
		return ""
	}
	dir := filepath.Join(l.toolchain.GOMODCACHE, filepath.FromSlash(escapePath(module)+"@"+escapePath(version)), filepath.FromSlash(rest))
	if l.isDir(dir) {
		return dir
	}
	return ""
}

// kindOf tells a repository package from another local one.
func (l *loader) kindOf(dir string) kind {
	if rel, err := filepath.Rel(l.root, dir); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return fromRepo
	}
	return fromLocal
}

// get is the package of a folder, made once: a repository package once, any other once per platform.
func (l *loader) get(dir, importPath string, k kind, s *scope, platform int) *pkg {
	key := dir
	if k != fromRepo {
		key = dir + "\x00" + strconv.Itoa(platform)
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if p, ok := l.pkgs[key]; ok {
		return p
	}
	p := &pkg{dir: dir, path: importPath, kind: k, scope: s, platform: platform}
	l.pkgs[key] = p
	return p
}

// scopeOf is the scope of the module that holds a folder: the nearest go.mod among the modules on disk.
func (l *loader) scopeOf(dir string, fallback *scope) *scope {
	var best *goMod
	for _, mod := range l.modules {
		if (dir == mod.Dir || strings.HasPrefix(dir, mod.Dir+string(filepath.Separator))) && (best == nil || len(mod.Dir) > len(best.Dir)) {
			best = mod
		}
	}
	if best == nil {
		return fallback
	}
	return l.scopeFor(best)
}

func (l *loader) scopeFor(mod *goMod) *scope {
	if s, ok := l.scopes.Load(mod); ok {
		return s.(*scope)
	}
	s := &scope{mod: mod}
	for folder := mod.Dir; ; folder = filepath.Dir(folder) {
		if work := l.work(folder); work != nil {
			s.work = work
			break
		}
		if folder == l.root || filepath.Dir(folder) == folder || !strings.HasPrefix(folder, l.root) {
			break
		}
	}
	if info, err := os.Stat(filepath.Join(mod.Dir, "vendor", "modules.txt")); err == nil && !info.IsDir() {
		s.vendor = filepath.Join(mod.Dir, "vendor")
	}
	actual, _ := l.scopes.LoadOrStore(mod, s)
	return actual.(*scope)
}

func (l *loader) work(folder string) *goMod {
	if w, ok := l.works.Load(folder); ok {
		return w.(*goMod)
	}
	w := readGoMod(filepath.Join(folder, "go.work"))
	l.works.Store(folder, w)
	return w
}

// importer resolves the imports of one package, loading each imported package in the asking goroutine when no one
// else has started it.
type importer struct {
	l    *loader
	from *pkg
	// override are packages that stand in for a folder's: an external test package imports the build of its
	// package that holds the in-package tests.
	override map[string]*types.Package
}

func (im *importer) Import(importPath string) (*types.Package, error) {
	return im.ImportFrom(importPath, "", 0)
}

func (im *importer) ImportFrom(importPath, _ string, _ types.ImportMode) (*types.Package, error) {
	if importPath == "unsafe" {
		return types.Unsafe, nil
	}
	dir, k := im.l.resolve(importPath, im.from)
	if stand, ok := im.override[dir]; ok && dir != "" {
		return stand, nil
	}
	var target *pkg
	if dir != "" {
		s := im.from.scope
		if k == fromRepo || k == fromLocal {
			s = im.l.scopeOf(dir, s)
		}
		target = im.l.get(dir, importPath, k, s, im.from.platform)
	}
	if target == nil || !im.l.load(target, im.from) {
		if im.from.emitted != nil {
			atomic.AddInt64(&im.l.stats.Unresolved, 1)
		}
		return nil, errUnresolved
	}
	if target.types == nil {
		return nil, errUnresolved
	}
	return target.types, nil
}

// load reads and checks a package once, for the one that imports it, nil for none; a caller that comes while another
// goroutine loads it waits. False when that would last forever: the package waits, itself or through others, for the
// one that imports it.
func (l *loader) load(p, from *pkg) bool {
	l.mu.Lock()
	if from != nil {
		for next := p; next != nil; next = next.needs {
			if next == from {
				l.circle = true
				l.mu.Unlock()
				return false
			}
		}
		from.needs = p
	}
	first := p.done == nil
	if first {
		p.done = make(chan struct{})
	}
	l.mu.Unlock()
	if first {
		l.check(p)
		close(p.done)
	}
	<-p.done
	if from != nil {
		l.mu.Lock()
		from.needs = nil
		l.mu.Unlock()
	}
	return true
}

// filesOf reads the package's Go files that are not tests, with their text.
func (l *loader) filesOf(p *pkg) []*source {
	entries, err := os.ReadDir(p.dir)
	if err != nil {
		return nil
	}
	var sources []*source
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") ||
			strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_") {
			continue
		}
		abs := filepath.Join(p.dir, name)
		text, err := os.ReadFile(abs)
		if err != nil {
			continue
		}
		s := &source{abs: abs, text: text}
		if p.emitted != nil {
			s.rel = filepath.ToSlash(mustRel(l.root, abs))
		}
		sources = append(sources, s)
	}
	return sources
}

func mustRel(root, abs string) string {
	rel, err := filepath.Rel(root, abs)
	if err != nil {
		return abs
	}
	return rel
}

// buildable keeps the files of the package's platform: for a repository package, the platform that keeps most of
// them, the first on a tie.
func (l *loader) buildable(p *pkg, sources []*source) []*source {
	keep := func(c build.Context) []*source {
		var kept []*source
		for _, s := range sources {
			if matches(c, s.abs, s.text) {
				kept = append(kept, s)
			}
		}
		return kept
	}
	if p.kind != fromRepo {
		return keep(contexts[p.platform])
	}
	var best []*source
	for i, c := range contexts {
		if kept := keep(c); i == 0 || len(kept) > len(best) {
			best = kept
			p.platform = i
		}
	}
	if p.emitted != nil {
		atomic.AddInt64(&l.stats.ConstrainedOut, int64(len(sources)-len(best)))
	}
	return best
}

// parse parses the files; a package's files must agree on its name, so files of another name (a stray `main`) are
// left out, the name most files have winning.
func (l *loader) parse(p *pkg, sources []*source) []*source {
	var parsed []*source
	names := map[string]int{}
	for _, s := range sources {
		file, err := parser.ParseFile(l.fset, s.abs, s.text, parser.SkipObjectResolution|parser.AllErrors)
		if file == nil {
			continue
		}
		if p.emitted[s.rel] {
			l.noteUnparsed(s, err)
		}
		s.file = file
		s.tf = l.fset.File(file.Package)
		names[file.Name.Name]++
		parsed = append(parsed, s)
	}
	if len(names) > 1 {
		best := ""
		for name, count := range names {
			if best == "" || count > names[best] || (count == names[best] && (name == path.Base(filepath.ToSlash(p.dir)) || (best != path.Base(filepath.ToSlash(p.dir)) && name < best))) {
				best = name
			}
		}
		kept := parsed[:0]
		for _, s := range parsed {
			if s.file.Name.Name == best {
				kept = append(kept, s)
			}
		}
		parsed = kept
	}
	return parsed
}

// noteUnparsed keeps the first syntax error of a file of the repository, if the parser found any.
func (l *loader) noteUnparsed(s *source, err error) {
	var found scanner.ErrorList
	if !errors.As(err, &found) {
		return
	}
	first := found[0]
	l.mu.Lock()
	l.unparsed[s.rel] = model.NewUnparsed(s.rel, string(s.text), first.Pos.Line, first.Pos.Column, first.Msg)
	l.mu.Unlock()
}

// check parses and type-checks a package: a repository package in full, with the information the model needs;
// any other only for its declarations.
func (l *loader) check(p *pkg) {
	all := l.filesOf(p)
	sources := l.parse(p, l.buildable(p, all))
	for _, s := range all {
		if p.emitted[s.rel] && !slices.Contains(sources, s) {
			p.leftOut = append(p.leftOut, s)
		}
	}
	switch p.kind {
	case fromRepo:
		atomic.AddInt64(&l.stats.Repo, 1)
	case fromLocal:
		atomic.AddInt64(&l.stats.Local, 1)
	case fromStd:
		atomic.AddInt64(&l.stats.Std, 1)
	case fromModule:
		atomic.AddInt64(&l.stats.Module, 1)
	}
	if len(sources) == 0 {
		return
	}
	files := make([]*ast.File, len(sources))
	for i, s := range sources {
		files[i] = s.file
	}
	im := &importer{l: l, from: p}
	emitted := p.emitted != nil
	var info *types.Info
	if emitted {
		info = &types.Info{Uses: map[*ast.Ident]types.Object{}, Defs: map[*ast.Ident]types.Object{}}
	}
	var typeErrors int64
	config := types.Config{
		Importer:         im,
		FakeImportC:      true,
		IgnoreFuncBodies: !emitted,
		Error: func(err error) {
			typeErrors++
			if os.Getenv("SL_DEBUG") != "" && emitted {
				println(err.Error())
			}
		},
		Sizes: types.SizesFor("gc", "amd64"),
	}
	checked, _ := config.Check(p.path, l.fset, files, info)
	if emitted {
		atomic.AddInt64(&l.stats.TypeErrors, typeErrors)
	}
	l.mu.Lock()
	p.types = checked
	if checked != nil {
		l.byTypes[checked] = p
	}
	l.mu.Unlock()
	if !emitted {
		l.noteInPlace(sources)
	} else {
		l.mu.Lock()
		l.locals = append(l.locals, localTypes(info)...)
		l.mu.Unlock()
		for _, s := range sources {
			if s.rel == "" || !p.emitted[s.rel] {
				s.generated = "skip"
				continue
			}
			if reason := l.generatedReason(s); reason != "" {
				s.generated = reason
			}
		}
		p.sources = sources
		l.emit(p, sources, info)
	}
}

// generatedReason is why a file counts as generated: a `// Code generated … DO NOT EDIT.` line before the package
// clause or another generator's comment in the first lines, or the config.
func (l *loader) generatedReason(s *source) string {
	if hasGeneratedHeader(s.text) || genheader.Has(s.text) {
		return "generated header"
	}
	if l.generatedByConfig != nil {
		return l.generatedByConfig(s.rel)
	}
	return ""
}

func hasGeneratedHeader(text []byte) bool {
	for len(text) > 0 {
		line := text
		if i := bytes.IndexByte(text, '\n'); i >= 0 {
			line, text = text[:i], text[i+1:]
		} else {
			text = nil
		}
		line = bytes.TrimRight(line, "\r")
		if bytes.HasPrefix(line, []byte("package ")) || bytes.Equal(line, []byte("package")) {
			return false
		}
		if bytes.HasPrefix(line, []byte("// Code generated ")) && bytes.HasSuffix(line, []byte(" DO NOT EDIT.")) {
			return true
		}
	}
	return false
}
