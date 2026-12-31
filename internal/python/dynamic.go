package python

import (
	"regexp"
	"strings"

	"github.com/veksa/shallowlint/internal/python/parser"
)

// A plugin package: code loads its modules by a name it builds, `importlib.import_module(f"{__package__}.plugins.{name}")`,
// and reads what each one defines by name, `module.PLUGIN` or `getattr(module, "ENABLED", False)`. Nothing imports
// those modules, so their names would read as dead. A public module-level name of such a module is used by the code
// that loads them when code reads it by a literal name through getattr, or when it is the package's protocol: two of
// its modules or more define it, and code reads it on a value of no known type.

// dynamicLoad is a call that loads the modules of pkg by a built name.
type dynamicLoad struct {
	w      *walker
	offset int
	c      ctx
	pkg    *mod
}

// noteDynamic records a call that loads modules by a built name, or reads an attribute by a literal one.
func (w *walker) noteDynamic(n *parser.Call, c ctx) {
	if len(n.Args) == 0 {
		return
	}
	if name, ok := n.Func.(*parser.Name); ok && (name.ID == "getattr" || name.ID == "hasattr") && w.b.lookup(name.ID, c.s) == nil {
		if len(n.Args) >= 2 {
			if s, ok := n.Args[1].(*parser.Str); ok && s.Plain {
				w.b.getattrNames[s.Value] = true
			}
		}
		return
	}
	if !w.importModule(n.Func, c) {
		return
	}
	if pkg := w.loadedPackage(n.Args[0]); pkg != nil {
		w.b.loads = append(w.b.loads, dynamicLoad{w: w, offset: n.Pos(), c: c, pkg: pkg})
	}
}

// importModule: e is importlib.import_module, through the module or imported from it.
func (w *walker) importModule(e parser.Expr, c ctx) bool {
	switch n := e.(type) {
	case *parser.Attribute:
		name, ok := n.Value.(*parser.Name)
		if !ok || n.Attr != "import_module" {
			return false
		}
		l := w.b.lookup(name.ID, c.s)
		return l != nil && l.bind != nil && l.bind.kind == bImport && l.bind.mod == nil && l.bind.external == "importlib"
	case *parser.Name:
		l := w.b.lookup(n.ID, c.s)
		return l != nil && l.bind != nil && l.bind.kind == bFrom && l.bind.mod == nil &&
			l.bind.external == "importlib" && l.bind.name == "import_module"
	}
	return false
}

// loadedPackage is the package whose modules a built name loads: a literal or `__name__`/`__package__` start, the
// package's path, then the module's name as the last part: `f"{__package__}.plugins.{name}"`, `"app.plugins." + name`.
func (w *walker) loadedPackage(e parser.Expr) *mod {
	var start *mod
	var prefix string
	switch n := e.(type) {
	case *parser.BinOp:
		s, ok := n.Left.(*parser.Str)
		if !ok || !s.Plain {
			return nil
		}
		prefix = s.Value
	case *parser.Str:
		parts, ok := fstringParts(w.f.src, n)
		if !ok || len(parts) < 2 || parts[len(parts)-1] != "" {
			return nil
		}
		if parts[0] == "" {
			name, ok := n.Fields[0].(*parser.Name)
			if !ok || len(n.Fields) != 2 {
				return nil
			}
			switch name.ID {
			case "__name__":
				start = w.b.modAt(w.f.module)
				if !w.f.init {
					return nil
				}
			case "__package__":
				start = w.b.modAt(w.f.dir)
			default:
				return nil
			}
			if start == nil || len(parts) != 3 {
				return nil
			}
			prefix = parts[1]
		} else {
			if len(n.Fields) != 1 || len(parts) != 2 {
				return nil
			}
			prefix = parts[0]
		}
	default:
		return nil
	}
	if !strings.HasSuffix(prefix, ".") {
		return nil
	}
	dotted := strings.Trim(prefix, ".")
	if start == nil {
		if dotted == "" {
			return nil
		}
		mods := w.b.absolute(w.f, dotted)
		if len(mods) != strings.Count(dotted, ".")+1 {
			return nil
		}
		return packageOf(mods[len(mods)-1])
	}
	if !strings.HasPrefix(prefix, ".") {
		return nil
	}
	pkg := start
	if dotted != "" {
		for _, segment := range strings.Split(dotted, ".") {
			if pkg = w.b.modAt(join(pkg.dir, segment)); pkg == nil {
				return nil
			}
		}
	}
	return packageOf(pkg)
}

func packageOf(m *mod) *mod {
	if m == nil || !m.pkg {
		return nil
	}
	return m
}

// fstringParts are the literal texts of an f-string around its fields: one more than the fields, "" where two meet
// or at an end. ok is false for a string this does not read: several literals, a prefix other than f, escapes.
func fstringParts(src string, s *parser.Str) ([]string, bool) {
	at := s.Pos()
	if at >= len(src) || (src[at] != 'f' && src[at] != 'F') {
		return nil, false
	}
	at++
	if at >= len(src) || (src[at] != '"' && src[at] != '\'') {
		return nil, false
	}
	quote := src[at]
	at++
	parts := []string{""}
	for depth := 0; at < len(src); at++ {
		ch := src[at]
		switch {
		case depth == 0 && ch == quote:
			if len(parts) != len(s.Fields)+1 {
				return nil, false
			}
			return parts, true
		case ch == '\\' || ch == '\n':
			return nil, false
		case depth == 0 && ch == '{':
			if at+1 < len(src) && src[at+1] == '{' {
				return nil, false
			}
			depth = 1
		case depth > 0 && ch == '{':
			depth++
		case depth > 0 && ch == '}':
			if depth--; depth == 0 {
				parts = append(parts, "")
			}
		case depth == 0:
			parts[len(parts)-1] += string(ch)
		}
	}
	return nil, false
}

// emitLoads gives every load the names its package's modules define that code reads by name.
func (b *builder) emitLoads() {
	for _, load := range b.loads {
		var defined []*item
		count := map[string]int{}
		for _, f := range b.files {
			if f.test || f.tree == nil || f.module == load.pkg.dir || !b.inPackage(f, load.pkg) {
				continue
			}
			for _, it := range f.items {
				name := it.model.Name
				if it.owner == nil && !it.hidden && !strings.HasPrefix(name, "_") && f.top[name] != nil {
					defined = append(defined, it)
					count[name]++
				}
			}
		}
		for _, it := range defined {
			name := it.model.Name
			if b.getattrNames[name] || count[name] > 1 && b.dynamicNames[name] {
				load.w.emit(it, load.offset, "read", load.c, false, false)
			}
		}
	}
}

// inPackage: f is a module right inside pkg, or a package right inside it.
func (b *builder) inPackage(f *file, pkg *mod) bool {
	if f.init {
		return dirOf(f.dir) == pkg.dir
	}
	return f.dir == pkg.dir
}

// objectPath is `package.module:name`, the way a server, a task queue or an entry point is told what to load:
// `uvicorn.run("app.server:api")`.
var objectPath = regexp.MustCompile(`^[A-Za-z_]\w*(?:\.[A-Za-z_]\w*)*:[A-Za-z_]\w*$`)

// namedObject: a string that names an object of a repository's module by its path uses it: whoever gets the string
// imports the module, when it runs, and takes the object.
func (w *walker) namedObject(n *parser.Str, c ctx) {
	if !n.Plain || n.Bytes || c.typeOnly || !objectPath.MatchString(n.Value) {
		return
	}
	module, name, _ := strings.Cut(n.Value, ":")
	mods := w.b.absolute(w.f, module)
	if len(mods) != strings.Count(module, ".")+1 {
		return
	}
	target := mods[len(mods)-1]
	sym := w.b.lookupMember(target, name)
	if sym.empty() || sym.mod != nil {
		return
	}
	if target.id != "" {
		w.edge(target.id, "dynamic", false, module, n.Offset)
	}
	if sym.item != nil {
		w.emit(sym.item, n.ValuePos, "read", c, false, false)
	}
}
