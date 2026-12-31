package python

import (
	"slices"
	"strconv"
	"strings"

	"github.com/veksa/shallowlint/internal/model"
	"github.com/veksa/shallowlint/internal/python/parser"
)

type bindKind int

const (
	bItem   bindKind = iota // a definition that is an item
	bVar                    // a name assigned where no item is made: a loop target, a with target
	bImport                 // `import a.b` binds a; `import a.b as c` binds c to a.b
	bFrom                   // `from m import n`
)

// binding is what a module-level or function-level name is bound to.
type binding struct {
	kind     bindKind
	item     *item
	mod      *mod   // the module imported, or imported from
	external string // the package of a module outside the repository
	name     string // the name imported from mod
	sources  []source
}

// source is one value given to a variable or field: an expression, or an annotation, in the scope it is read in.
type source struct {
	expr       parser.Expr
	scope      *scope
	annotation bool
	// path picks a part of the value: `a, b = pair` gives b the value's part 1; -1 is an element of an iterable.
	path []int
	// with: the value is entered (`with x as y`).
	with bool
}

// item is a declaration of the model with what inference needs.
type item struct {
	model   model.Item
	file    *file
	cls     *class // the class a class item declares
	owner   *class // the class a member belongs to
	def     *parser.FunctionDef
	alias   *parser.TypeAlias
	sources []source
	hidden  bool
	// forwardsTo is the item a forwarder calls on with its own parameters, found by the reference walk.
	forwardsTo *model.DeclKey
	// selfAssigned: a class-level field also assigned through self, which makes it an instance field.
	selfAssigned bool
	// setOnInstance, setOnClass: assigned through a value of the class (`out.done = True`), through the class itself.
	setOnInstance, setOnClass bool
	annotated                 bool
	classVar                  bool
	final                     bool
	trivial                   bool // a method whose body only says it is not implemented
	abstractDeco              bool
}

type class struct {
	item      *item
	def       *parser.ClassDef
	file      *file
	scope     *scope
	members   map[string]*item
	init      *parser.FunctionDef
	methods   []*parser.FunctionDef
	finished  bool
	finishing bool
	bases     []*class
	// facts from the bases and decorators
	enum, protocol, typedDict, namedTuple, data, exception, abstract, frozen bool
}

var dataDecorators = map[string]bool{"dataclass": true, "attrs": true, "define": true, "frozen": true, "mutable": true,
	"dataclass_json": true, "pydantic_dataclass": true}

var dataBases = map[string]bool{"BaseModel": true, "BaseSettings": true, "RootModel": true, "Struct": true,
	"SQLModel": true, "DeclarativeBase": true, "NamedTuple": true, "TypedDict": true, "Document": true}

var enumBases = map[string]bool{"Enum": true, "IntEnum": true, "StrEnum": true, "Flag": true, "IntFlag": true,
	"ReprEnum": true}

// declare collects a file's module-level bindings and items, and its classes' members.
func (b *builder) declare(f *file) {
	f.top = map[string]*binding{}
	f.all = map[string]bool{}
	f.scope = &scope{kind: sModule, file: f, prepared: true, names: map[string]*local{}}
	b.declareBody(f, f.tree.Body, nil)
	if f.allUnknown {
		f.hasAll = false
	}
	for name, bind := range f.top {
		f.scope.names[name] = &local{bind: bind}
	}
	for _, it := range f.items {
		if it.model.Parent == nil {
			name := it.model.Name
			it.model.Exported = !strings.HasPrefix(name, "_")
			if f.hasAll {
				it.model.Exported = f.all[name]
			}
		}
	}
}

func (b *builder) newItem(f *file, name string, offset int, kind string, owner *class) *item {
	line, column := f.position(offset)
	it := &item{file: f, owner: owner, model: model.Item{
		Key: f.key(offset), Name: name, Kind: kind, Module: f.module, File: f.path, Line: line, Column: column,
		Exported: true, Visibility: "public", Decorators: []string{},
	}}
	// `_x` is private by convention, in a class and in a module alike: field-leak reports a module's private
	// name used outside its package.
	it.model.Visibility = visibility(name)
	if owner != nil {
		parent := owner.item.model.Key
		it.model.Parent = &parent
	}
	f.items = append(f.items, it)
	return it
}

// visibility of a member: `__x` is mangled, `_x` private by convention, dunders and the rest public.
func visibility(name string) string {
	switch {
	case strings.HasPrefix(name, "__") && !strings.HasSuffix(name, "__"):
		return "#private"
	case strings.HasPrefix(name, "_") && !strings.HasPrefix(name, "__"):
		return "private"
	}
	return "public"
}

func (b *builder) declareBody(f *file, body []parser.Stmt, typeOnly *bool) {
	for _, stmt := range body {
		b.declareStmt(f, stmt)
	}
}

func (b *builder) bindTop(f *file, name string, bind *binding) {
	if _, ok := f.top[name]; !ok {
		f.top[name] = bind
	}
}

func (b *builder) declareStmt(f *file, stmt parser.Stmt) {
	s := f.scope
	switch n := stmt.(type) {
	case *parser.FunctionDef:
		if existing := f.top[n.Name]; existing != nil {
			if existing.kind == bItem && existing.item.def != nil {
				b.defItems[n] = existing.item
				if existing.item.def.Returns == nil {
					existing.item.def = n
				}
			}
			return
		}
		it := b.newItem(f, n.Name, n.NamePos, "function", nil)
		it.def = n
		b.defItems[n] = it
		it.model.Decorators = decoratorNames(n.Decorators)
		b.bindTop(f, n.Name, &binding{kind: bItem, item: it})
	case *parser.ClassDef:
		if f.top[n.Name] != nil {
			return
		}
		c := b.declareClass(f, n, nil)
		b.bindTop(f, n.Name, &binding{kind: bItem, item: c.item})
	case *parser.Assign:
		for _, target := range n.Targets {
			b.declareTarget(f, target, source{expr: n.Value, scope: s}, nil, true)
		}
		if len(n.Targets) == 1 {
			if name, ok := n.Targets[0].(*parser.Name); ok && name.ID == "__all__" {
				f.hasAll = true
				addAll(f, n.Value)
			}
		}
	case *parser.AnnAssign:
		if name, ok := n.Target.(*parser.Name); ok {
			if name.ID == "__all__" {
				f.hasAll = true
				addAll(f, n.Value)
				return
			}
			sources := []source{{expr: n.Annotation, scope: s, annotation: true}}
			if n.Value != nil {
				sources = append(sources, source{expr: n.Value, scope: s})
			}
			b.declareName(f, name, sources, true)
			if bind := f.top[name.ID]; bind != nil && bind.item != nil && isFinal(n.Annotation) {
				bind.item.model.Readonly = true
			}
		}
	case *parser.AugAssign:
		if name, ok := n.Target.(*parser.Name); ok && name.ID == "__all__" {
			addAll(f, n.Value)
		}
	case *parser.TypeAlias:
		if f.top[n.Name.ID] == nil {
			it := b.newItem(f, n.Name.ID, n.Name.Offset, "type", nil)
			it.alias = n
			b.bindTop(f, n.Name.ID, &binding{kind: bItem, item: it})
		}
	case *parser.Import:
		for _, alias := range n.Names {
			name, bind := b.importBinding(f, alias)
			b.bindTop(f, name, bind)
		}
	case *parser.ImportFrom:
		for _, alias := range n.Names {
			if alias.Name == "*" {
				f.stars = append(f.stars, b.fromBinding(f, n, alias))
				continue
			}
			name := alias.Name
			if alias.AsName != "" {
				name = alias.AsName
			}
			b.bindTop(f, name, b.fromBinding(f, n, alias))
		}
	case *parser.ExprStmt:
		allCall(f, n.Value)
	case *parser.If:
		b.declareBody(f, n.Body, nil)
		b.declareBody(f, n.Else, nil)
	case *parser.Try:
		b.declareBody(f, n.Body, nil)
		for _, handler := range n.Handlers {
			b.declareBody(f, handler.Body, nil)
		}
		b.declareBody(f, n.Else, nil)
		b.declareBody(f, n.Finally, nil)
	case *parser.With:
		for _, w := range n.Items {
			if w.Target != nil {
				b.declareTarget(f, w.Target, source{expr: w.Context, scope: s, with: true}, nil, false)
			}
		}
		b.declareBody(f, n.Body, nil)
	case *parser.For:
		b.declareTarget(f, n.Target, source{expr: n.Iter, scope: s}, []int{-1}, false)
		b.declareBody(f, n.Body, nil)
		b.declareBody(f, n.Else, nil)
	case *parser.While:
		b.declareBody(f, n.Body, nil)
		b.declareBody(f, n.Else, nil)
	case *parser.Match:
		for _, c := range n.Cases {
			b.declareBody(f, c.Body, nil)
		}
	}
}

// declareTarget binds the names of an assignment target at module level: items when makeItems, else plain names.
func (b *builder) declareTarget(f *file, target parser.Expr, src source, path []int, makeItems bool) {
	switch t := target.(type) {
	case *parser.Name:
		src.path = path
		b.declareName(f, t, []source{src}, makeItems)
	case *parser.Tuple:
		b.declareUnpacking(f, t.Elts, src, path, makeItems)
	case *parser.List:
		b.declareUnpacking(f, t.Elts, src, path, makeItems)
	case *parser.Starred:
		b.declareTarget(f, t.Value, source{}, nil, makeItems)
	}
}

// declareUnpacking binds the names of `a, b = …`. As many are taken as the value gives, so none of them can go alone.
func (b *builder) declareUnpacking(f *file, targets []parser.Expr, src source, path []int, makeItems bool) {
	before := len(f.items)
	for i, target := range targets {
		b.declareTarget(f, target, src, append(slices.Clone(path), i), makeItems)
	}
	if names := f.items[before:]; len(names) > 1 {
		for _, it := range names {
			it.model.Set = strconv.Itoa(names[0].model.Line)
		}
	}
}

func (b *builder) declareName(f *file, name *parser.Name, sources []source, makeItem bool) {
	if name.ID == "__all__" || name.ID == "__slots__" {
		return
	}
	if existing := f.top[name.ID]; existing != nil {
		if existing.kind == bItem && existing.item.model.Kind == "variable" {
			existing.item.sources = append(existing.item.sources, sources...)
		} else if existing.kind == bVar {
			existing.sources = append(existing.sources, sources...)
		}
		return
	}
	if !makeItem {
		f.top[name.ID] = &binding{kind: bVar, sources: sources}
		return
	}
	it := b.newItem(f, name.ID, name.Offset, "variable", nil)
	it.sources = sources
	if isConstantName(name.ID) {
		it.model.Readonly = true
		it.model.Constant = true
	}
	f.top[name.ID] = &binding{kind: bItem, item: it}
}

// isConstantName: UPPER_CASE, Python's spelling of a constant.
func isConstantName(name string) bool {
	letters := false
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z':
			return false
		case r >= 'A' && r <= 'Z':
			letters = true
		}
	}
	return letters
}

// addAll adds the names of a list or tuple of strings to __all__; any other form, as pyright reads it, leaves
// __all__ unknown, and the module exports every name without an underscore.
func addAll(f *file, value parser.Expr) {
	var elts []parser.Expr
	switch v := value.(type) {
	case *parser.List:
		elts = v.Elts
	case *parser.Tuple:
		elts = v.Elts
	case *parser.BinOp:
		addAll(f, v.Left)
		addAll(f, v.Right)
		return
	default:
		f.allUnknown = true
		return
	}
	for _, elt := range elts {
		if s, ok := elt.(*parser.Str); ok && s.Plain {
			f.all[s.Value] = true
		} else {
			f.allUnknown = true
		}
	}
}

// allCall reads `__all__.append("x")`, `__all__.extend([...])` and `__all__.remove("x")`.
func allCall(f *file, e parser.Expr) {
	call, ok := e.(*parser.Call)
	if !ok || len(call.Args) != 1 {
		return
	}
	attr, ok := call.Func.(*parser.Attribute)
	if !ok || dotted(attr.Value) != "__all__" {
		return
	}
	switch attr.Attr {
	case "append":
		addAll(f, &parser.List{Elts: call.Args})
	case "extend":
		addAll(f, call.Args[0])
	case "remove":
		if s, ok := call.Args[0].(*parser.Str); ok && s.Plain {
			delete(f.all, s.Value)
		}
	}
}

// importBinding is the name `import alias` binds and what it binds it to.
func (b *builder) importBinding(f *file, alias parser.Alias) (string, *binding) {
	mods := b.absolute(f, alias.Name)
	first := strings.SplitN(alias.Name, ".", 2)[0]
	if alias.AsName != "" {
		bind := &binding{kind: bImport, external: first}
		if len(mods) == strings.Count(alias.Name, ".")+1 {
			bind.mod = mods[len(mods)-1]
		} else if mods != nil {
			bind.external = ""
		}
		return alias.AsName, bind
	}
	bind := &binding{kind: bImport, external: first}
	if mods != nil {
		bind.mod = mods[0]
		bind.external = ""
	}
	return first, bind
}

func (b *builder) fromBinding(f *file, n *parser.ImportFrom, alias parser.Alias) *binding {
	bind := &binding{kind: bFrom, name: alias.Name}
	var mods []*mod
	if n.Level > 0 {
		mods = b.relative(f.dir, n.Level, n.Module)
	} else {
		mods = b.absolute(f, n.Module)
		if mods == nil {
			bind.external = strings.SplitN(n.Module, ".", 2)[0]
		}
	}
	want := 1
	if n.Module != "" {
		want = strings.Count(n.Module, ".") + 1
		if n.Level > 0 {
			want++
		}
	}
	if len(mods) == want {
		bind.mod = mods[len(mods)-1]
	}
	return bind
}

func decoratorNames(decorators []parser.Expr) []string {
	names := []string{}
	for _, decorator := range decorators {
		if name := shortName(decorator); name != "" {
			names = append(names, name)
		}
	}
	return names
}

// shortName is the last name of a dotted expression, of a call's callee, of a subscript's base: `a.b(c)` is b.
func shortName(e parser.Expr) string {
	switch n := e.(type) {
	case *parser.Name:
		return n.ID
	case *parser.Attribute:
		return n.Attr
	case *parser.Call:
		return shortName(n.Func)
	case *parser.Subscript:
		return shortName(n.Value)
	}
	return ""
}

// dotted is the text of a dotted name, "" for any other expression.
func dotted(e parser.Expr) string {
	switch n := e.(type) {
	case *parser.Name:
		return n.ID
	case *parser.Attribute:
		if left := dotted(n.Value); left != "" {
			return left + "." + n.Attr
		}
	}
	return ""
}

func isFinal(annotation parser.Expr) bool {
	return shortName(annotation) == "Final"
}

func isClassVar(annotation parser.Expr) bool {
	return shortName(annotation) == "ClassVar"
}

// declareClass makes the class's item and its members'.
func (b *builder) declareClass(f *file, def *parser.ClassDef, outer *class) *class {
	it := b.newItem(f, def.Name, def.NamePos, "class", outer)
	if outer != nil {
		it.model.Visibility = visibility(def.Name)
	}
	it.model.Decorators = decoratorNames(def.Decorators)
	c := &class{item: it, def: def, file: f, members: map[string]*item{}}
	it.cls = c
	b.classes = append(b.classes, c)
	b.classDefs[def] = c
	parentScope := f.scope
	if outer != nil {
		parentScope = outer.scope
	}
	c.scope = &scope{kind: sClass, file: f, parent: parentScope, cls: c, item: it, names: map[string]*local{}, prepared: true}
	b.declareMembers(c, def.Body)
	for _, method := range c.methods {
		b.declareSelfFields(c, method)
	}
	for name, member := range c.members {
		c.scope.names[name] = &local{bind: &binding{kind: bItem, item: member}}
	}
	return c
}

func (b *builder) addMember(c *class, name string, offset int, kind string) *item {
	if existing := c.members[name]; existing != nil {
		return existing
	}
	it := b.newItem(c.file, name, offset, kind, c)
	c.members[name] = it
	return it
}

func (b *builder) declareMembers(c *class, body []parser.Stmt) {
	f := c.file
	for _, stmt := range body {
		switch n := stmt.(type) {
		case *parser.FunctionDef:
			c.methods = append(c.methods, n)
			decorators := decoratorNames(n.Decorators)
			if n.Name == "__init__" || n.Name == "__new__" {
				if n.Name == "__init__" && c.init == nil {
					c.init = n
				}
				continue
			}
			if accessorPart(n.Decorators) {
				continue
			}
			if existing := c.members[n.Name]; existing != nil {
				if existing.def != nil {
					b.defItems[n] = existing
					if existing.def.Returns == nil {
						existing.def = n
					}
				}
				continue
			}
			kind := "method"
			if slices.Contains(decorators, "property") || slices.Contains(decorators, "cached_property") ||
				slices.Contains(decorators, "abstractproperty") {
				kind = "accessor"
			}
			it := b.addMember(c, n.Name, n.NamePos, kind)
			it.def = n
			b.defItems[n] = it
			it.model.Decorators = decorators
			it.model.Static = slices.Contains(decorators, "staticmethod") || slices.Contains(decorators, "classmethod")
			it.abstractDeco = slices.ContainsFunc(decorators, func(d string) bool { return strings.HasPrefix(d, "abstract") })
			it.trivial = trivialBody(n.Body)
		case *parser.ClassDef:
			if c.members[n.Name] != nil {
				continue
			}
			nested := b.declareClass(f, n, c)
			c.members[n.Name] = nested.item
		case *parser.AnnAssign:
			name, ok := n.Target.(*parser.Name)
			if !ok || strings.HasPrefix(name.ID, "__") && strings.HasSuffix(name.ID, "__") {
				continue
			}
			it := b.addMember(c, name.ID, name.Offset, "field")
			it.annotated = true
			it.classVar = it.classVar || isClassVar(n.Annotation)
			it.final = it.final || isFinal(n.Annotation)
			it.sources = append(it.sources, source{expr: n.Annotation, scope: c.scope, annotation: true})
			if n.Value != nil {
				it.sources = append(it.sources, source{expr: n.Value, scope: c.scope})
			}
		case *parser.Assign:
			for _, target := range n.Targets {
				b.declareClassTarget(c, target, source{expr: n.Value, scope: c.scope}, nil)
			}
		case *parser.If:
			b.declareMembers(c, n.Body)
			b.declareMembers(c, n.Else)
		case *parser.Try:
			b.declareMembers(c, n.Body)
			for _, handler := range n.Handlers {
				b.declareMembers(c, handler.Body)
			}
			b.declareMembers(c, n.Else)
			b.declareMembers(c, n.Finally)
		case *parser.With:
			b.declareMembers(c, n.Body)
		}
	}
}

func (b *builder) declareClassTarget(c *class, target parser.Expr, src source, path []int) {
	switch t := target.(type) {
	case *parser.Name:
		if strings.HasPrefix(t.ID, "__") && strings.HasSuffix(t.ID, "__") {
			return
		}
		it := b.addMember(c, t.ID, t.Offset, "field")
		src.path = path
		it.sources = append(it.sources, src)
	case *parser.Tuple:
		for i, elt := range t.Elts {
			b.declareClassTarget(c, elt, src, append(slices.Clone(path), i))
		}
	case *parser.List:
		for i, elt := range t.Elts {
			b.declareClassTarget(c, elt, src, append(slices.Clone(path), i))
		}
	}
}

// accessorPart: `@x.setter` or `@x.deleter`, the other halves of a property declared above.
func accessorPart(decorators []parser.Expr) bool {
	for _, decorator := range decorators {
		if a, ok := decorator.(*parser.Attribute); ok && (a.Attr == "setter" || a.Attr == "deleter" || a.Attr == "getter") {
			return true
		}
	}
	return false
}

// trivialBody: a body that only documents and says it is not implemented: `...`, `pass`, `raise NotImplementedError`.
func trivialBody(body []parser.Stmt) bool {
	for _, stmt := range body {
		switch n := stmt.(type) {
		case *parser.Pass:
			if n.Word != "pass" {
				return false
			}
		case *parser.ExprStmt:
			switch v := n.Value.(type) {
			case *parser.Str:
			case *parser.Constant:
				if v.Kind != "..." {
					return false
				}
			default:
				return false
			}
		case *parser.Raise:
			if shortName(n.Exc) != "NotImplementedError" {
				return false
			}
		default:
			return false
		}
	}
	return true
}

// selfName is the name a method's first parameter gives the instance (or the class, in a classmethod).
func selfName(def *parser.FunctionDef) string {
	for _, d := range def.Decorators {
		if shortName(d) == "staticmethod" {
			return ""
		}
	}
	if def.Params == nil || len(def.Params.List) == 0 || def.Params.List[0].Kind != "" {
		return ""
	}
	return def.Params.List[0].Name
}

// declareSelfFields adds the fields a method assigns through self, as pyright declares them.
func (b *builder) declareSelfFields(c *class, def *parser.FunctionDef) {
	self := selfName(def)
	if self == "" {
		return
	}
	classMethod := slices.Contains(decoratorNames(def.Decorators), "classmethod")
	s := b.funcScope(def, c.scope)
	var visit func(body []parser.Stmt)
	var target func(t parser.Expr, src source, path []int)
	target = func(t parser.Expr, src source, path []int) {
		switch n := t.(type) {
		case *parser.Attribute:
			name, ok := n.Value.(*parser.Name)
			if !ok || name.ID != self {
				return
			}
			it := c.members[n.Attr]
			if it == nil {
				it = b.addMember(c, n.Attr, n.AttrPos, "field")
				it.model.Static = classMethod
			} else if it.model.Kind == "field" && !classMethod {
				it.selfAssigned = true
			}
			if it.model.Kind != "field" {
				return
			}
			src.path = path
			it.sources = append(it.sources, src)
		case *parser.Tuple:
			for i, elt := range n.Elts {
				target(elt, src, append(slices.Clone(path), i))
			}
		case *parser.List:
			for i, elt := range n.Elts {
				target(elt, src, append(slices.Clone(path), i))
			}
		}
	}
	visit = func(body []parser.Stmt) {
		for _, stmt := range body {
			switch n := stmt.(type) {
			case *parser.Assign:
				for _, t := range n.Targets {
					target(t, source{expr: n.Value, scope: s}, nil)
				}
			case *parser.AnnAssign:
				target(n.Target, source{expr: n.Annotation, scope: s, annotation: true}, nil)
				if n.Value != nil {
					target(n.Target, source{expr: n.Value, scope: s}, nil)
				}
			case *parser.AugAssign:
				target(n.Target, source{}, nil)
			case *parser.If:
				visit(n.Body)
				visit(n.Else)
			case *parser.For:
				visit(n.Body)
				visit(n.Else)
			case *parser.While:
				visit(n.Body)
				visit(n.Else)
			case *parser.With:
				visit(n.Body)
			case *parser.Try:
				visit(n.Body)
				for _, handler := range n.Handlers {
					visit(handler.Body)
				}
				visit(n.Else)
				visit(n.Finally)
			case *parser.Match:
				for _, c := range n.Cases {
					visit(c.Body)
				}
			}
		}
	}
	visit(def.Body)
}

// finish settles what a class is once its bases can be resolved: its kind, data shape, abstractness, and its
// members' static and readonly flags.
func (b *builder) finish(c *class) {
	if c.finished || c.finishing {
		return
	}
	c.finishing = true
	defer func() { c.finishing = false; c.finished = true }()
	it := c.item
	decorators := it.model.Decorators
	for _, d := range c.def.Decorators {
		name := shortName(d)
		text := dotted(d)
		if call, ok := d.(*parser.Call); ok {
			text = dotted(call.Func)
			for _, k := range call.Keywords {
				if k.Arg == "frozen" {
					if v, ok := k.Value.(*parser.Constant); ok && v.Kind == "True" {
						c.frozen = true
					}
				}
			}
		}
		if dataDecorators[name] || text == "attr.s" || text == "attr.attrs" {
			c.data = true
		}
		if name == "frozen" {
			c.frozen = true
		}
	}
	extends := ""
	for _, baseExpr := range c.def.Bases {
		name := shortName(baseExpr)
		written := baseExpr
		if subscript, ok := written.(*parser.Subscript); ok {
			written = subscript.Value
		}
		if text := dotted(written); text != "" {
			it.model.Supertypes = append(it.model.Supertypes, text)
		}
		if extends == "" && name != "" && name != "object" && name != "Generic" && name != "ABC" && name != "Protocol" {
			extends = name
		}
		switch {
		case enumBases[name]:
			c.enum = true
		case name == "Protocol":
			c.protocol = true
		case name == "TypedDict":
			c.typedDict = true
		case name == "NamedTuple" || name == "namedtuple":
			c.namedTuple = true
			c.frozen = true
		case name == "ABC":
			c.abstract = true
		case name == "BaseException" || name == "Exception" || strings.HasSuffix(name, "Error") ||
			strings.HasSuffix(name, "Exception") || name == "Warning":
			c.exception = true
		}
		if dataBases[name] || dotted(baseExpr) == "models.Model" {
			c.data = true
		}
		if base := b.classOf(baseExpr, c.file.scope); base != nil && base != c {
			b.finish(base)
			c.bases = append(c.bases, base)
			c.enum = c.enum || base.enum
			c.typedDict = c.typedDict || base.typedDict
			c.data = c.data || base.data || base.namedTuple
			c.exception = c.exception || base.exception
			c.frozen = c.frozen || base.frozen
		} else if b.declarativeBase(baseExpr, c.file.scope) {
			c.data = true
		}
	}
	// `self.x = ...` in a subclass assigns the field a base declares with a type, or its property: no new field.
	for name, member := range c.members {
		if member.model.Kind != "field" || member.annotated || slices.ContainsFunc(member.sources, func(s source) bool { return s.scope == c.scope }) {
			continue
		}
		for _, base := range c.bases {
			if inherited := b.member(base, name); inherited != nil && (inherited.annotated || inherited.model.Kind == "accessor") {
				member.hidden = true
				delete(c.members, name)
				break
			}
		}
	}
	for _, k := range c.def.Keywords {
		if k.Arg == "metaclass" && shortName(k.Value) == "ABCMeta" {
			c.abstract = true
		}
	}
	if c.exception && !strings.HasSuffix(extends, "Error") && !strings.HasSuffix(extends, "Exception") {
		extends = "Exception"
	}
	if extends != "" {
		it.model.Extends = &extends
	}
	switch {
	case c.enum:
		it.model.Kind = "enum"
	case c.protocol || c.typedDict:
		it.model.Kind = "interface"
	}
	it.model.DataShape = (c.data || c.typedDict || c.namedTuple) && !c.exception
	for _, member := range c.members {
		if member.abstractDeco || c.protocol {
			member.model.Abstract = true
		}
	}
	abstract := c.abstract || c.protocol
	for _, member := range c.members {
		if member.model.Abstract {
			abstract = true
		}
	}
	if abstract && !c.protocol {
		for _, member := range c.members {
			if member.trivial && member.model.Kind != "class" {
				member.model.Abstract = true
			}
		}
	}
	it.model.Abstract = abstract
	it.model.ConstructorLogic = c.init != nil && constructorLogic(c.init)
	for _, d := range decorators {
		if d == "dataclass" {
			it.model.ConstructorLogic = false
		}
	}
	for _, member := range c.members {
		if member.model.Kind != "field" {
			continue
		}
		if c.enum {
			if !strings.HasPrefix(member.model.Name, "_") {
				member.model.Kind = "enum-member"
				member.model.Static = true
				member.model.Readonly = true
				member.model.Constant = true
			}
			continue
		}
		if member.classVar || !member.annotated && !member.selfAssigned && len(member.sources) > 0 &&
			member.sources[0].scope == c.scope {
			member.model.Static = true
		}
		if member.final || c.frozen {
			member.model.Readonly = true
		}
		if member.model.Static && isConstantName(member.model.Name) {
			member.model.Readonly = true
			member.model.Constant = true
		}
	}
	if !it.model.Exported || it.model.Visibility != "public" {
		for _, member := range c.members {
			member.model.Exported = false
		}
	} else {
		for _, member := range c.members {
			member.model.Exported = member.model.Visibility == "public"
		}
	}
}

// constructorLogic: __init__ does more than document, assign through self and call the base's __init__.
func constructorLogic(def *parser.FunctionDef) bool {
	self := selfName(def)
	for _, stmt := range def.Body {
		switch n := stmt.(type) {
		case *parser.Pass:
			continue
		case *parser.ExprStmt:
			if _, ok := n.Value.(*parser.Str); ok {
				continue
			}
			if call, ok := n.Value.(*parser.Call); ok {
				if a, ok := call.Func.(*parser.Attribute); ok && a.Attr == "__init__" {
					continue
				}
			}
			return true
		case *parser.Assign:
			for _, target := range n.Targets {
				if !selfTarget(target, self) {
					return true
				}
			}
		case *parser.AnnAssign:
			if !selfTarget(n.Target, self) {
				return true
			}
		default:
			return true
		}
	}
	return false
}

func selfTarget(target parser.Expr, self string) bool {
	switch t := target.(type) {
	case *parser.Attribute:
		name, ok := t.Value.(*parser.Name)
		return ok && name.ID == self && self != ""
	case *parser.Tuple:
		for _, elt := range t.Elts {
			if !selfTarget(elt, self) {
				return false
			}
		}
		return true
	}
	return false
}

// declarativeBase: the base is a variable made by SQLAlchemy's declarative_base(), whose subclasses are tables.
func (b *builder) declarativeBase(e parser.Expr, s *scope) bool {
	sym := b.symbolOf(e, s)
	if sym.item == nil || sym.item.model.Kind != "variable" || len(sym.item.sources) == 0 {
		return false
	}
	call, ok := sym.item.sources[0].expr.(*parser.Call)
	return ok && shortName(call.Func) == "declarative_base"
}
