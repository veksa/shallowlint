// Package python reads Python code into the model, inside shallowlint: it parses every file with its own parser,
// resolves imports the way Python's finder does from where the code is run, and infers enough of the types —
// annotations, constructors, return values, fields assigned through self — to tell which class's member an
// attribute names. It never runs the code or reads the virtual environment: names from outside the repository
// are packages, and a receiver whose type it cannot tell gives no reference.
package python

import (
	"os"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/veksa/shallowlint/internal/model"
	"github.com/veksa/shallowlint/internal/python/parser"
)

// Project is a folder whose Python files are read together; Config is its marker file, or `<dir>/*.py` for
// files no marker owns.
type Project struct {
	Config string
	Dir    string
	Files  []string
}

// Summary is a project as the model lists it.
type Summary struct {
	Config string
	Dir    string
	Files  int
}

// Result is the model of the repository's Python code.
type Result struct {
	Projects    []Summary
	Modules     []model.Module
	Items       []model.Item
	References  []model.Reference
	Imports     []model.ImportEdge
	Diagnostics []string
}

// file is one module file.
type file struct {
	path    string // relative to the root, with / separators
	module  string // the module id: the path without .py, a package's folder for __init__.py
	dir     string // the folder of the file
	project *Project
	src     string
	tree    *parser.Module
	// lines are the offsets where lines start; units, for a file with non-ASCII text, the UTF-16 offset of every
	// byte offset.
	lines []int
	units []int32

	init   bool // __init__.py
	top    map[string]*binding
	stars  []*binding // `from x import *`
	all    map[string]bool
	hasAll bool
	// allUnknown: __all__ is built in a way only running the module tells.
	allUnknown bool
	items      []*item
	scope      *scope
}

// mod is a module an import can name: a file, or a folder without __init__.py (a namespace package).
type mod struct {
	id   string
	file *file // nil for a namespace package
	dir  string
	pkg  bool // a package or a namespace package: dir is its folder
}

type builder struct {
	root    string
	files   []*file
	byPath  map[string]*file
	dirs    map[string]bool // folders that hold a module file, at any depth
	modules map[string]bool // module ids of the model
	mods    map[string]*mod // by folder or file path
	result  *Result

	types       map[parser.Expr]value
	annotations map[parser.Expr]value
	parsed      map[*parser.Str]parser.Expr
	busy        map[any]bool
	scopes      map[any]*scope
	resolved    map[*binding]symbol
	instances   map[*class]*typ
	classTypes  map[*class]*typ
	itemValues  map[*item]value
	returns     map[*item]value
	classes     []*class
	defItems    map[*parser.FunctionDef]*item
	classDefs   map[*parser.ClassDef]*class
}

// Build reads the projects' files, relative to root, into the model.
func Build(root string, projects []Project) *Result {
	b := &builder{
		root: root, byPath: map[string]*file{}, dirs: map[string]bool{}, modules: map[string]bool{},
		mods: map[string]*mod{}, result: &Result{}, types: map[parser.Expr]value{}, busy: map[any]bool{},
		scopes: map[any]*scope{}, resolved: map[*binding]symbol{}, annotations: map[parser.Expr]value{},
		parsed: map[*parser.Str]parser.Expr{}, instances: map[*class]*typ{}, classTypes: map[*class]*typ{},
		itemValues: map[*item]value{}, returns: map[*item]value{}, defItems: map[*parser.FunctionDef]*item{},
		classDefs: map[*parser.ClassDef]*class{},
	}
	for i := range projects {
		project := &projects[i]
		b.result.Projects = append(b.result.Projects, Summary{Config: project.Config, Dir: project.Dir, Files: len(project.Files)})
		for _, name := range project.Files {
			f := &file{path: name, dir: dirOf(name), project: project, init: path.Base(name) == "__init__.py"}
			f.module = strings.TrimSuffix(name, ".py")
			if f.init {
				f.module = f.dir
			}
			b.files = append(b.files, f)
		}
	}
	b.read()
	// A package and a module of one name in one folder: Python imports the package; the module keeps its extension.
	taken := map[string]bool{}
	for _, f := range b.files {
		if f.init {
			taken[f.module] = true
		}
	}
	for _, f := range b.files {
		if !f.init && taken[f.module] {
			f.module = f.path
		}
		b.byPath[f.path] = f
		for folder := f.dir; ; folder = dirOf(folder) {
			if b.dirs[folder] {
				break
			}
			b.dirs[folder] = true
			if folder == "" {
				break
			}
		}
	}
	b.buildModules()
	for _, f := range b.files {
		if f.tree != nil {
			b.declare(f)
		}
	}
	for _, c := range b.classes {
		b.finish(c)
	}
	for _, f := range b.files {
		if f.tree != nil {
			b.walkFile(f)
		}
	}
	b.collectItems()
	return b.result
}

// read loads and parses the files in parallel; a file that does not parse is reported and left out.
func (b *builder) read() {
	var wait sync.WaitGroup
	next := make(chan *file)
	var lock sync.Mutex
	for range runtime.GOMAXPROCS(0) {
		wait.Go(func() {
			for f := range next {
				data, err := os.ReadFile(filepath.Join(b.root, filepath.FromSlash(f.path)))
				if err != nil {
					lock.Lock()
					b.result.Diagnostics = append(b.result.Diagnostics, "python: "+f.path+": "+err.Error())
					lock.Unlock()
					continue
				}
				f.src = string(data)
				f.index()
				tree, err := parser.Parse(f.src)
				if err != nil {
					message := err.Error()
					if e, ok := err.(*parser.Error); ok {
						line, column := f.position(e.Offset)
						message = itoa(line) + ":" + itoa(column) + ": " + e.Message
					}
					lock.Lock()
					b.result.Diagnostics = append(b.result.Diagnostics, "python: "+f.path+":"+message)
					lock.Unlock()
					continue
				}
				f.tree = tree
			}
		})
	}
	for _, f := range b.files {
		next <- f
	}
	close(next)
	wait.Wait()
	slices.Sort(b.result.Diagnostics)
}

func (f *file) index() {
	f.lines = []int{0}
	ascii := true
	for i := 0; i < len(f.src); i++ {
		switch c := f.src[i]; {
		case c == '\n':
			f.lines = append(f.lines, i+1)
		case c == '\r' && (i+1 >= len(f.src) || f.src[i+1] != '\n'):
			f.lines = append(f.lines, i+1)
		case c >= 0x80:
			ascii = false
		}
	}
	if ascii {
		return
	}
	f.units = make([]int32, len(f.src)+1)
	unit := int32(0)
	for i := 0; i < len(f.src); {
		r, size := utf8.DecodeRuneInString(f.src[i:])
		for k := range size {
			f.units[i+k] = unit
		}
		unit += int32(utf16.RuneLen(r))
		if utf16.RuneLen(r) < 0 {
			unit++
		}
		i += size
	}
	f.units[len(f.src)] = unit
}

// unit is the UTF-16 offset of a byte offset, as the model's keys and columns count.
func (f *file) unit(offset int) int {
	if f.units == nil {
		return offset
	}
	return int(f.units[min(offset, len(f.src))])
}

// position is the 1-based line and UTF-16 column of a byte offset.
func (f *file) position(offset int) (int, int) {
	line, _ := slices.BinarySearch(f.lines, offset+1)
	start := f.lines[line-1]
	return line, f.unit(offset) - f.unit(start) + 1
}

func (f *file) key(offset int) model.DeclKey {
	return model.DeclKey(f.path + ":" + itoa(f.unit(offset)))
}

// buildModules lists the file modules and the folders above them up to their project's folder.
func (b *builder) buildModules() {
	type entry struct {
		parent  *string
		files   []string
		project string
	}
	entries := map[string]*entry{}
	add := func(id string, project *Project) *entry {
		if e, ok := entries[id]; ok {
			return e
		}
		e := &entry{files: []string{}, project: project.Config}
		if id != project.Dir {
			parent := dirOf(id)
			e.parent = &parent
		}
		entries[id] = e
		return e
	}
	for _, f := range b.files {
		if f.tree == nil {
			continue
		}
		e := add(f.module, f.project)
		e.files = append(e.files, f.path)
		if f.module == f.project.Dir {
			continue
		}
		for folder := dirOf(f.module); ; folder = dirOf(folder) {
			add(folder, f.project)
			if folder == f.project.Dir || folder == "" {
				break
			}
		}
	}
	for id, e := range entries {
		if e.parent != nil {
			if _, ok := entries[*e.parent]; !ok {
				e.parent = nil
			}
		}
		b.modules[id] = true
		b.result.Modules = append(b.result.Modules, model.Module{ID: id, Parent: e.parent, Files: e.files, Project: e.project})
	}
	slices.SortFunc(b.result.Modules, func(a, b model.Module) int { return strings.Compare(a.ID, b.ID) })
}

// collectItems puts the items into the result in file order.
func (b *builder) collectItems() {
	for _, f := range b.files {
		for _, it := range f.items {
			if it.hidden {
				continue
			}
			b.result.Items = append(b.result.Items, it.model)
		}
	}
}

func dirOf(name string) string {
	folder := path.Dir(name)
	if folder == "." {
		return ""
	}
	return folder
}

func join(folder, name string) string {
	if folder == "" {
		return name
	}
	return folder + "/" + name
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var digits [20]byte
	i := len(digits)
	negative := n < 0
	if negative {
		n = -n
	}
	for n > 0 {
		i--
		digits[i] = byte('0' + n%10)
		n /= 10
	}
	if negative {
		i--
		digits[i] = '-'
	}
	return string(digits[i:])
}
