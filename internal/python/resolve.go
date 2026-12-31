package python

import (
	"regexp"
	"slices"
	"strings"
)

// stdlib are the top-level modules of Python's standard library: a folder of the repository found only by a guess
// of where the code runs (the project's folder, the root) does not hide them.
var stdlib = map[string]bool{}

func init() {
	for _, name := range strings.Fields(`abc annotationlib argparse array ast asyncio atexit base64 bdb binascii bisect
		builtins bz2 cProfile calendar cmath cmd code codecs codeop collections colorsys compileall compression
		concurrent configparser contextlib contextvars copy copyreg csv ctypes curses dataclasses datetime dbm decimal
		difflib dis doctest email encodings ensurepip enum errno faulthandler fcntl filecmp fileinput fnmatch fractions
		ftplib functools gc genericpath getopt getpass gettext glob graphlib grp gzip hashlib heapq hmac html http
		idlelib imaplib importlib inspect io ipaddress itertools json keyword linecache locale logging lzma mailbox
		marshal math mimetypes mmap modulefinder msvcrt multiprocessing netrc nt ntpath nturl2path numbers opcode
		operator optparse os pathlib pdb pickle pickletools pkgutil platform plistlib poplib posix posixpath pprint
		profile profiling pstats pty pwd py_compile pyclbr pydoc pydoc_data pyexpat queue quopri random re readline
		reprlib resource rlcompleter runpy sched secrets select selectors shelve shlex shutil signal site smtplib
		socket socketserver sqlite3 ssl stat statistics string stringprep struct subprocess symtable sys sysconfig
		syslog tabnanny tarfile tempfile termios textwrap this threading time timeit tkinter token tokenize tomllib
		trace traceback tracemalloc tty turtle turtledemo types typing unicodedata unittest urllib uuid venv warnings
		wave weakref webbrowser winreg winsound wsgiref xml xmlrpc zipapp zipfile zipimport zlib zoneinfo
		typing_extensions __future__`) {
		stdlib[name] = true
	}
}

// modAt is the module at a path without extension: a package (folder with __init__.py), then a plain module,
// then a namespace package (a folder of Python files), as Python's finder takes them. nil for none.
func (b *builder) modAt(p string) *mod {
	if m, ok := b.mods[p]; ok {
		return m
	}
	var m *mod
	if f := b.byPath[join(p, "__init__.py")]; f != nil {
		m = &mod{id: f.module, file: f, dir: p, pkg: true}
	} else if f := b.byPath[p+".py"]; f != nil && p != "" {
		m = &mod{id: f.module, file: f}
	} else if b.dirs[p] {
		m = &mod{dir: p, pkg: true}
		if b.modules[p] {
			m.id = p
		}
	}
	b.mods[p] = m
	return m
}

func (b *builder) hasInit(folder string) bool {
	return b.byPath[join(folder, "__init__.py")] != nil
}

type base struct {
	dir string
	// guessed: the folder is on the path only if the code runs from it; it does not hide the standard library.
	guessed bool
}

// bases are the folders an absolute import of the file is looked up in, first match wins: the file's own folder
// when it is a script's (no __init__.py); the folder above its top package, where `python -m` runs; the
// project's folder and its src; the folders above the file up to the repository root.
func (b *builder) bases(f *file) []base {
	var list []base
	seen := map[string]bool{}
	add := func(dir string, guessed bool) {
		if !seen[dir] && b.dirs[dir] {
			seen[dir] = true
			list = append(list, base{dir, guessed})
		}
	}
	if !b.hasInit(f.dir) {
		add(f.dir, false)
	}
	for _, dir := range pathInserts(f) {
		add(dir, false)
	}
	top := f.dir
	for top != "" && b.hasInit(top) {
		top = dirOf(top)
	}
	add(top, false)
	add(f.project.Dir, true)
	add(join(f.project.Dir, "src"), true)
	// A script that puts its folder or one above it on sys.path, as pyright guesses: the folders up to the root.
	for folder := f.dir; ; folder = dirOf(folder) {
		add(folder, true)
		if folder == "" {
			break
		}
	}
	return list
}

var (
	// pathInsert is a line that puts a folder beside the script on sys.path:
	// `sys.path.insert(0, os.path.join(os.path.dirname(os.path.abspath(__file__)), '..', 'lib'))`.
	pathInsert = regexp.MustCompile(`sys\.path\.(?:insert|append)\(.*__file__.*`)
	quoted     = regexp.MustCompile(`['"]([\w.-]+)['"]`)
)

// pathInserts are the folders f's sys.path lines name as parts joined to its own folder.
func pathInserts(f *file) []string {
	var dirs []string
	for _, line := range pathInsert.FindAllString(f.src, -1) {
		_, after, _ := strings.Cut(line, "__file__")
		dir := f.dir
		for _, part := range quoted.FindAllStringSubmatch(after, -1) {
			switch part[1] {
			case "..":
				dir = dirOf(dir)
			case ".":
			default:
				dir = join(dir, part[1])
			}
		}
		dirs = append(dirs, dir)
	}
	return dirs
}

// absolute resolves a dotted module name imported by f to the modules of its prefixes: `a.b.c` gives a, a.b,
// a.b.c, as far as they are in the repository, in f's project first. nil when the first one is not: the module is a
// package's.
func (b *builder) absolute(f *file, dotted string) []*mod {
	segments := strings.Split(dotted, ".")
	var best []*mod
	for _, base := range b.bases(f) {
		if base.guessed && stdlib[segments[0]] {
			continue
		}
		first := b.modAt(join(base.dir, segments[0]))
		if first == nil {
			continue
		}
		// A folder that holds only the start of the name does not end the search, as pyright takes it: the
		// longest match wins, the first of equal ones.
		if mods := b.chain(first, segments[1:]); len(mods) > len(best) {
			best = mods
			if len(best) == len(segments) {
				break
			}
		}
	}
	// Python looks no further than the first package of the name. A folder with no __init__.py is none, and may be the
	// other project's own, named as the package it holds: `kit/src/kit`.
	if (best == nil || best[0].file == nil) && (len(best) < len(segments) || best[len(best)-1].file == nil) && !stdlib[segments[0]] {
		if mods := b.installed(segments); mods != nil {
			return mods
		}
	}
	return best
}

// installed are the modules a name leads to in another project of the repository, which the importing one installs: a
// workspace's member, a dependency by its path. Python finds it as it finds a library, so only the whole name tells:
// it has to end in a file — a folder of scripts may share a library's name (`docker/`) — of one project, not two.
func (b *builder) installed(segments []string) []*mod {
	roots, ok := b.holders[segments[0]]
	if !ok {
		for _, project := range b.projects {
			for _, dir := range []string{project.Dir, join(project.Dir, "src")} {
				if b.modAt(join(dir, segments[0])) != nil && !slices.Contains(roots, dir) {
					roots = append(roots, dir)
				}
			}
		}
		b.holders[segments[0]] = roots
	}
	var found []*mod
	for _, dir := range roots {
		mods := b.chain(b.modAt(join(dir, segments[0])), segments[1:])
		if len(mods) < len(segments) || mods[len(mods)-1].file == nil {
			continue
		}
		if found != nil {
			return nil
		}
		found = mods
	}
	return found
}

// relative resolves the name after the dots of `from .x import`: level dots from a package's folder.
func (b *builder) relative(folder string, level int, dotted string) []*mod {
	for range level - 1 {
		if folder == "" {
			return nil
		}
		folder = dirOf(folder)
	}
	start := b.modAt(folder)
	if start == nil {
		return nil
	}
	if dotted == "" {
		return []*mod{start}
	}
	return b.chain(start, strings.Split(dotted, "."))
}

// chain follows submodules from a module.
func (b *builder) chain(first *mod, rest []string) []*mod {
	mods := []*mod{first}
	current := first
	for _, segment := range rest {
		if !current.pkg {
			break
		}
		next := b.modAt(join(current.dir, segment))
		if next == nil {
			break
		}
		mods = append(mods, next)
		current = next
	}
	return mods
}

// symbol is what a name stands for: an item, a module, a module-level name that is no item, or a package's name.
type symbol struct {
	item     *item
	mod      *mod
	bind     *binding
	external string
}

func (s symbol) empty() bool {
	return s.item == nil && s.mod == nil && s.bind == nil && s.external == ""
}

// resolve is what a binding stands for, following imports through the modules that re-export them.
func (b *builder) resolve(bind *binding) symbol {
	if sym, ok := b.resolved[bind]; ok {
		return sym
	}
	if b.busy[bind] {
		return symbol{}
	}
	b.busy[bind] = true
	defer delete(b.busy, bind)
	var sym symbol
	switch bind.kind {
	case bItem:
		sym = symbol{item: bind.item}
	case bVar:
		sym = symbol{bind: bind}
	case bImport:
		if bind.mod != nil {
			sym = symbol{mod: bind.mod}
		} else {
			sym = symbol{external: bind.external}
		}
	case bFrom:
		if bind.mod == nil {
			sym = symbol{external: bind.external}
		} else {
			sym = b.lookupMember(bind.mod, bind.name)
		}
	}
	b.resolved[bind] = sym
	return sym
}

// lookupMember is a module's attribute: a name it binds, one of its star imports, then a submodule.
func (b *builder) lookupMember(m *mod, name string) symbol {
	if f := m.file; f != nil {
		if bind := f.top[name]; bind != nil {
			if sym := b.resolve(bind); !sym.empty() {
				return sym
			}
		}
		if !strings.HasPrefix(name, "_") || f.all[name] {
			for _, star := range f.stars {
				if star.mod == nil {
					continue
				}
				if source := star.mod.file; source != nil && source.hasAll && !source.all[name] {
					continue
				}
				if b.busy[star] {
					continue
				}
				b.busy[star] = true
				sym := b.lookupMember(star.mod, name)
				delete(b.busy, star)
				if !sym.empty() {
					return sym
				}
			}
		}
	}
	if m.pkg {
		if sub := b.modAt(join(m.dir, name)); sub != nil {
			return symbol{mod: sub}
		}
	}
	return symbol{}
}
