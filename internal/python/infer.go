package python

import (
	"slices"

	"github.com/veksa/shallowlint/internal/python/parser"
)

type scopeKind int

const (
	sModule scopeKind = iota
	sClass
	sFunc
	sLambda
	sComp
)

// scope is where a name is looked up: a module, a class body, a function, a lambda or a comprehension.
type scope struct {
	kind     scopeKind
	file     *file
	parent   *scope
	cls      *class // a class body's class
	item     *item  // the item the scope's code belongs to
	def      *parser.FunctionDef
	names    map[string]*local
	globals  map[string]bool
	prepared bool
}

// local is a name of a scope: a binding of a module or a class, or a function's variable or parameter.
type local struct {
	bind    *binding
	sources []source
	param   *parser.Param
	// self is the class a method's first parameter stands for; classSelf when it is the class itself.
	self      *class
	classSelf bool
	// variable: a function's own variable, not a parameter: what it holds was made in the function.
	variable bool
}

type tkind uint8

const (
	tModule tkind = iota + 1
	tClass
	tInstance
	tFunc
	tSeq
	tMap
	tTuple
	tNone
	tCallable
)

// typ is one type a value may have.
type typ struct {
	kind  tkind
	mod   *mod
	cls   *class
	fn    *item // a function or method item
	elem  value // a sequence's element, a mapping's value
	key   value // a mapping's key
	parts []value
	ret   value // what a Callable returns
}

// value is the types an expression may have; nil when they are unknown.
type value []*typ

const maxUnion = 8

func union(a, b value) value {
	if len(a) == 0 {
		return b
	}
	out := a
	for _, t := range b {
		if len(out) >= maxUnion {
			break
		}
		if !slices.ContainsFunc(out, func(u *typ) bool { return same(u, t) }) {
			if len(out) == len(a) {
				out = slices.Clone(a)
			}
			out = append(out, t)
		}
	}
	return out
}

func same(a, b *typ) bool {
	if a == b {
		return true
	}
	if a.kind != b.kind {
		return false
	}
	switch a.kind {
	case tModule:
		return a.mod == b.mod
	case tClass, tInstance:
		return a.cls == b.cls
	case tFunc:
		return a.fn == b.fn
	case tNone:
		return true
	}
	return false
}

func (b *builder) instance(c *class) *typ {
	if t := b.instances[c]; t != nil {
		return t
	}
	t := &typ{kind: tInstance, cls: c}
	b.instances[c] = t
	return t
}

func (b *builder) classType(c *class) *typ {
	if t := b.classTypes[c]; t != nil {
		return t
	}
	t := &typ{kind: tClass, cls: c}
	b.classTypes[c] = t
	return t
}

var noneType = &typ{kind: tNone}

// lookup finds a name from a scope outwards; a class body is seen only by its own code, not by its methods.
func (b *builder) lookup(name string, s *scope) *local {
	for current := s; current != nil; current = current.parent {
		if current.kind == sClass && current != s {
			continue
		}
		if current.globals[name] {
			for current.parent != nil {
				current = current.parent
			}
			return current.names[name]
		}
		if l := current.names[name]; l != nil {
			return l
		}
	}
	return nil
}

// symbolOf is what a dotted name stands for.
func (b *builder) symbolOf(e parser.Expr, s *scope) symbol {
	switch n := e.(type) {
	case *parser.Name:
		l := b.lookup(n.ID, s)
		if l == nil {
			return symbol{}
		}
		if l.bind != nil {
			return b.resolve(l.bind)
		}
	case *parser.Attribute:
		base := b.symbolOf(n.Value, s)
		switch {
		case base.mod != nil:
			return b.lookupMember(base.mod, n.Attr)
		case base.item != nil && base.item.cls != nil:
			if member := b.member(base.item.cls, n.Attr); member != nil {
				return symbol{item: member}
			}
		}
	case *parser.Subscript:
		return b.symbolOf(n.Value, s)
	case *parser.Call:
		return symbol{}
	}
	return symbol{}
}

// classOf is the class a base expression names.
func (b *builder) classOf(e parser.Expr, s *scope) *class {
	sym := b.symbolOf(e, s)
	if sym.item != nil && sym.item.cls != nil {
		return sym.item.cls
	}
	if sym.item != nil && sym.item.model.Kind == "variable" && len(sym.item.sources) == 1 {
		// `Base = Other`, an alias of a class.
		source := sym.item.sources[0]
		if !source.annotation && source.path == nil && !b.busy[sym.item] {
			b.busy[sym.item] = true
			defer delete(b.busy, sym.item)
			return b.classOf(source.expr, source.scope)
		}
	}
	return nil
}

// member is a class's member by name, through its bases in order.
func (b *builder) member(c *class, name string) *item {
	b.finish(c)
	if it := c.members[name]; it != nil {
		return it
	}
	if b.busy[c] {
		return nil
	}
	b.busy[c] = true
	defer delete(b.busy, c)
	for _, base := range c.bases {
		if it := b.member(base, name); it != nil {
			return it
		}
	}
	return nil
}

// funcScope is a function's scope, with every name its body binds.
func (b *builder) funcScope(def *parser.FunctionDef, parent *scope) *scope {
	if s := b.scopes[def]; s != nil {
		return s
	}
	s := &scope{kind: sFunc, file: parent.file, parent: parent, def: def, names: map[string]*local{}, item: parent.item}
	b.scopes[def] = s
	method := parent.kind == sClass && parent.cls != nil
	decorators := decoratorNames(def.Decorators)
	static := slices.Contains(decorators, "staticmethod")
	classMethod := slices.Contains(decorators, "classmethod") || def.Name == "__new__" ||
		def.Name == "__init_subclass__" || def.Name == "__class_getitem__"
	if def.Params != nil {
		for i, param := range def.Params.List {
			l := &local{param: param}
			if i == 0 && method && !static && param.Kind == "" && param.Annotation == nil {
				l.self = parent.cls
				l.classSelf = classMethod
			}
			if param.Annotation != nil {
				l.sources = append(l.sources, source{expr: param.Annotation, scope: parent, annotation: true})
			} else if param.Default != nil {
				if c, ok := param.Default.(*parser.Constant); !ok || c.Kind != "None" {
					l.sources = append(l.sources, source{expr: param.Default, scope: parent})
				}
			}
			s.names[param.Name] = l
		}
	}
	b.prepare(s, def.Body)
	s.prepared = true
	return s
}

// lambdaScope and compScope are the scopes of a lambda's and a comprehension's own names.
func (b *builder) lambdaScope(n *parser.Lambda, parent *scope) *scope {
	if s := b.scopes[n]; s != nil {
		return s
	}
	s := &scope{kind: sLambda, file: parent.file, parent: parent, names: map[string]*local{}, item: parent.item}
	if n.Params != nil {
		for _, param := range n.Params.List {
			s.names[param.Name] = &local{param: param}
		}
	}
	b.scopes[n] = s
	return s
}

func (b *builder) compScope(n *parser.Comp, parent *scope) *scope {
	if s := b.scopes[n]; s != nil {
		return s
	}
	s := &scope{kind: sComp, file: parent.file, parent: parent, names: map[string]*local{}, item: parent.item}
	b.scopes[n] = s
	for _, g := range n.Generators {
		b.bindTarget(s, g.Target, source{expr: g.Iter, scope: s}, []int{-1})
	}
	return s
}

// prepare collects the names a function body binds, with the values given to them.
func (b *builder) prepare(s *scope, body []parser.Stmt) {
	for _, stmt := range body {
		b.prepareStmt(s, stmt)
	}
}

func (b *builder) variable(s *scope, name string) *local {
	if s.globals[name] {
		return nil
	}
	l := s.names[name]
	if l == nil {
		l = &local{variable: true}
		s.names[name] = l
	}
	return l
}

func (b *builder) bindTarget(s *scope, target parser.Expr, src source, path []int) {
	switch t := target.(type) {
	case *parser.Name:
		if l := b.variable(s, t.ID); l != nil && src.expr != nil {
			src.path = path
			l.sources = append(l.sources, src)
		}
	case *parser.Tuple:
		for i, elt := range t.Elts {
			b.bindTarget(s, elt, src, append(slices.Clone(path), i))
		}
	case *parser.List:
		for i, elt := range t.Elts {
			b.bindTarget(s, elt, src, append(slices.Clone(path), i))
		}
	case *parser.Starred:
		b.bindTarget(s, t.Value, source{}, nil)
	}
}

func (b *builder) prepareStmt(s *scope, stmt parser.Stmt) {
	f := s.file
	b.prepareWalrus(s, stmt)
	switch n := stmt.(type) {
	case *parser.FunctionDef:
		b.variable(s, n.Name)
	case *parser.ClassDef:
		b.variable(s, n.Name)
	case *parser.Assign:
		for _, target := range n.Targets {
			b.bindTarget(s, target, source{expr: n.Value, scope: s}, nil)
		}
	case *parser.AnnAssign:
		b.bindTarget(s, n.Target, source{expr: n.Annotation, scope: s, annotation: true}, nil)
		if n.Value != nil {
			b.bindTarget(s, n.Target, source{expr: n.Value, scope: s}, nil)
		}
	case *parser.AugAssign:
		b.bindTarget(s, n.Target, source{}, nil)
	case *parser.For:
		b.bindTarget(s, n.Target, source{expr: n.Iter, scope: s}, []int{-1})
		b.prepare(s, n.Body)
		b.prepare(s, n.Else)
	case *parser.While:
		b.prepare(s, n.Body)
		b.prepare(s, n.Else)
	case *parser.If:
		b.prepare(s, n.Body)
		b.prepare(s, n.Else)
	case *parser.With:
		for _, w := range n.Items {
			if w.Target != nil {
				b.bindTarget(s, w.Target, source{expr: w.Context, scope: s, with: true}, nil)
			}
		}
		b.prepare(s, n.Body)
	case *parser.Try:
		b.prepare(s, n.Body)
		for _, h := range n.Handlers {
			if h.Name != "" {
				if l := b.variable(s, h.Name); l != nil && h.Type != nil {
					l.sources = append(l.sources, source{expr: h.Type, scope: s, annotation: true})
				}
			}
			b.prepare(s, h.Body)
		}
		b.prepare(s, n.Else)
		b.prepare(s, n.Finally)
	case *parser.Match:
		for _, c := range n.Cases {
			b.preparePattern(s, c.Pattern)
			b.prepare(s, c.Body)
		}
	case *parser.Delete:
		for _, target := range n.Targets {
			b.bindTarget(s, target, source{}, nil)
		}
	case *parser.Global:
		if s.globals == nil {
			s.globals = map[string]bool{}
		}
		for _, name := range n.Names {
			s.globals[name] = true
			delete(s.names, name)
		}
	case *parser.Nonlocal:
		for _, name := range n.Names {
			if l := s.names[name]; l != nil && l.param == nil {
				delete(s.names, name)
			}
			if s.globals == nil {
				s.globals = map[string]bool{}
			}
		}
		for _, name := range n.Names {
			if s.parent != nil {
				if l := b.lookup(name, s.parent); l != nil {
					s.names[name] = l
				}
			}
		}
	case *parser.Import:
		for _, alias := range n.Names {
			name, bind := b.importBinding(f, alias)
			if !s.globals[name] {
				s.names[name] = &local{bind: bind}
			}
		}
	case *parser.ImportFrom:
		for _, alias := range n.Names {
			if alias.Name == "*" {
				continue
			}
			name := alias.Name
			if alias.AsName != "" {
				name = alias.AsName
			}
			if !s.globals[name] {
				s.names[name] = &local{bind: b.fromBinding(f, n, alias)}
			}
		}
	}
}

// prepareWalrus binds the targets of `:=` in a statement's own expressions, which bind in the function.
func (b *builder) prepareWalrus(s *scope, stmt parser.Stmt) {
	switch stmt.(type) {
	case *parser.FunctionDef, *parser.ClassDef:
		return
	}
	var visit func(n parser.Node) bool
	visit = func(n parser.Node) bool {
		switch v := n.(type) {
		case *parser.NamedExpr:
			if l := b.variable(s, v.Target.ID); l != nil {
				l.sources = append(l.sources, source{expr: v.Value, scope: s})
			}
		case *parser.Lambda, *parser.FunctionDef, *parser.ClassDef:
			return false
		case *parser.If, *parser.For, *parser.While, *parser.With, *parser.Try, *parser.Match:
			return n == stmt
		}
		return true
	}
	parser.Inspect(stmt, func(n parser.Node) bool {
		if n != stmt {
			if _, ok := n.(parser.Stmt); ok {
				return false
			}
		}
		return visit(n)
	})
}

func (b *builder) preparePattern(s *scope, p *parser.Pattern) {
	if p == nil {
		return
	}
	if p.Name != "" {
		l := b.variable(s, p.Name)
		if l != nil && p.Kind == "as" && len(p.Patterns) == 1 && p.Patterns[0].Kind == "class" {
			l.sources = append(l.sources, source{expr: p.Patterns[0].Value, scope: s, annotation: true})
		}
	}
	for _, sub := range p.Patterns {
		b.preparePattern(s, sub)
	}
	for _, k := range p.Keywords {
		b.preparePattern(s, k.Pattern)
	}
}

// localValue is what a name may hold.
func (b *builder) localValue(l *local) value {
	if l.bind != nil {
		return b.symbolValue(b.resolve(l.bind))
	}
	if l.self != nil {
		if l.classSelf {
			return value{b.classType(l.self)}
		}
		return value{b.instance(l.self)}
	}
	v := b.sourcesValue(l.sources)
	if l.param != nil && v != nil {
		switch l.param.Kind {
		case "*":
			return value{{kind: tSeq, elem: v}}
		case "**":
			return value{{kind: tMap, elem: v}}
		}
	}
	return v
}

// sourcesValue is the value of a variable from what is given to it: its declared type when it has one.
func (b *builder) sourcesValue(sources []source) value {
	annotated := slices.ContainsFunc(sources, func(s source) bool { return s.annotation })
	var v value
	for _, src := range sources {
		if src.expr == nil || annotated != src.annotation {
			continue
		}
		var part value
		if src.annotation {
			part = b.evalAnnotation(src.expr, src.scope)
		} else {
			part = b.typeOf(src.expr, src.scope)
		}
		if src.with {
			part = b.entered(part)
		}
		for _, index := range src.path {
			part = b.partOf(part, index)
		}
		v = union(v, part)
	}
	return v
}

func (b *builder) symbolValue(sym symbol) value {
	switch {
	case sym.item != nil:
		return b.itemValue(sym.item)
	case sym.mod != nil:
		return value{{kind: tModule, mod: sym.mod}}
	case sym.bind != nil:
		if b.busy[sym.bind] {
			return nil
		}
		b.busy[sym.bind] = true
		defer delete(b.busy, sym.bind)
		return b.sourcesValue(sym.bind.sources)
	}
	return nil
}

// itemValue is what an item holds when its name is read.
func (b *builder) itemValue(it *item) value {
	switch it.model.Kind {
	case "class", "enum", "interface":
		if it.cls != nil {
			return value{b.classType(it.cls)}
		}
	case "function", "method":
		return value{{kind: tFunc, fn: it}}
	case "accessor":
		return b.returnType(it)
	case "enum-member":
		return value{b.instance(it.owner)}
	case "field", "variable":
		if v, ok := b.itemValues[it]; ok {
			return v
		}
		if b.busy[it] {
			return nil
		}
		b.busy[it] = true
		v := b.sourcesValue(it.sources)
		delete(b.busy, it)
		b.itemValues[it] = v
		return v
	}
	return nil
}

// scopeOf is the scope a function item's annotations are read in, and its own scope.
func (b *builder) defScopes(it *item) (*scope, *scope) {
	parent := it.file.scope
	if it.owner != nil {
		parent = it.owner.scope
	}
	return parent, b.funcScope(it.def, parent)
}

// returnType is what a function or accessor returns: its annotation, else what its return statements give.
func (b *builder) returnType(it *item) value {
	if it.def == nil {
		return nil
	}
	if v, ok := b.returns[it]; ok {
		return v
	}
	if b.busy[it.def] {
		return nil
	}
	b.busy[it.def] = true
	defer delete(b.busy, it.def)
	parent, own := b.defScopes(it)
	var v value
	if it.def.Returns != nil {
		v = b.evalAnnotation(it.def.Returns, parent)
		if it.def.Async && generator(it.def.Body) {
			v = nil
		}
	} else if !generator(it.def.Body) {
		for _, ret := range returns(it.def.Body) {
			if ret.Value != nil {
				v = union(v, b.typeOf(ret.Value, own))
			}
		}
	}
	b.returns[it] = v
	return v
}

// returns are a body's return statements, outside the functions and classes it defines.
func returns(body []parser.Stmt) []*parser.Return {
	var list []*parser.Return
	for _, stmt := range body {
		parser.Inspect(stmt, func(n parser.Node) bool {
			switch v := n.(type) {
			case *parser.FunctionDef, *parser.ClassDef, *parser.Lambda:
				return false
			case *parser.Return:
				list = append(list, v)
			case parser.Expr:
				return false
			}
			return true
		})
	}
	return list
}

func generator(body []parser.Stmt) bool {
	found := false
	for _, stmt := range body {
		parser.Inspect(stmt, func(n parser.Node) bool {
			switch n.(type) {
			case *parser.FunctionDef, *parser.ClassDef, *parser.Lambda:
				return false
			case *parser.Yield:
				found = true
			}
			return !found
		})
	}
	return found
}

// entered is what `with x as y` gives y: what x's __enter__ returns.
func (b *builder) entered(v value) value {
	var out value
	for _, t := range v {
		if t.kind != tInstance {
			continue
		}
		for _, name := range []string{"__enter__", "__aenter__"} {
			if enter := b.member(t.cls, name); enter != nil && enter.def != nil {
				out = union(out, b.returnType(enter))
				break
			}
		}
	}
	return out
}

// partOf is the part of a value an unpacking target gets; -1 is an element of an iterable.
func (b *builder) partOf(v value, index int) value {
	var out value
	for _, t := range v {
		switch {
		case index < 0:
			out = union(out, b.elementOf(value{t}))
		case t.kind == tTuple:
			if index < len(t.parts) {
				out = union(out, t.parts[index])
			}
		case t.kind == tSeq:
			out = union(out, t.elem)
		}
	}
	return out
}

// elementOf is what iterating a value gives.
func (b *builder) elementOf(v value) value {
	var out value
	for _, t := range v {
		switch t.kind {
		case tSeq:
			out = union(out, t.elem)
		case tMap:
			out = union(out, t.key)
		case tTuple:
			for _, part := range t.parts {
				out = union(out, part)
			}
		case tInstance:
			if b.busy[t] {
				continue
			}
			b.busy[t] = true
			if next := b.member(t.cls, "__next__"); next != nil && next.def != nil {
				out = union(out, b.returnType(next))
			} else if iter := b.member(t.cls, "__iter__"); iter != nil && iter.def != nil {
				out = union(out, b.elementOf(b.returnType(iter)))
			}
			delete(b.busy, t)
		}
	}
	return out
}

// attribute is the members an attribute of a value names.
func (b *builder) attribute(v value, name string) []symbol {
	var out []symbol
	for _, t := range v {
		var sym symbol
		switch t.kind {
		case tModule:
			sym = b.lookupMember(t.mod, name)
		case tClass, tInstance:
			if it := b.member(t.cls, name); it != nil {
				sym = symbol{item: it}
			}
		}
		if !sym.empty() && !slices.Contains(out, sym) {
			out = append(out, sym)
		}
	}
	return out
}

// typeOf is the value an expression may have, in the scope it is written in.
func (b *builder) typeOf(e parser.Expr, s *scope) value {
	if e == nil {
		return nil
	}
	if v, ok := b.types[e]; ok {
		return v
	}
	if b.busy[e] {
		return nil
	}
	b.busy[e] = true
	v := b.computeType(e, s)
	delete(b.busy, e)
	b.types[e] = v
	return v
}

func (b *builder) computeType(e parser.Expr, s *scope) value {
	switch n := e.(type) {
	case *parser.Name:
		if l := b.lookup(n.ID, s); l != nil {
			return b.localValue(l)
		}
	case *parser.Attribute:
		var v value
		for _, sym := range b.attribute(b.typeOf(n.Value, s), n.Attr) {
			v = union(v, b.symbolValue(sym))
		}
		return v
	case *parser.Call:
		return b.callType(n, s)
	case *parser.Subscript:
		var out value
		for _, t := range b.typeOf(n.Value, s) {
			switch t.kind {
			case tSeq, tMap:
				if _, slice := n.Index.(*parser.Slice); slice {
					out = union(out, value{t})
				} else {
					out = union(out, t.elem)
				}
			case tTuple:
				for _, part := range t.parts {
					out = union(out, part)
				}
			case tClass:
				out = union(out, value{t})
			case tInstance:
				if get := b.member(t.cls, "__getitem__"); get != nil && get.def != nil {
					out = union(out, b.returnType(get))
				}
			}
		}
		return out
	case *parser.IfExp:
		return union(b.typeOf(n.Body, s), b.typeOf(n.Else, s))
	case *parser.BoolOp:
		var out value
		for _, part := range n.Values {
			out = union(out, b.typeOf(part, s))
		}
		return out
	case *parser.Await:
		return b.typeOf(n.Value, s)
	case *parser.NamedExpr:
		return b.typeOf(n.Value, s)
	case *parser.Constant:
		if n.Kind == "None" {
			return value{noneType}
		}
	case *parser.List:
		return value{{kind: tSeq, elem: b.elements(n.Elts, s)}}
	case *parser.Set:
		return value{{kind: tSeq, elem: b.elements(n.Elts, s)}}
	case *parser.Tuple:
		t := &typ{kind: tTuple}
		for _, elt := range n.Elts {
			if _, star := elt.(*parser.Starred); star {
				return value{{kind: tSeq, elem: b.elements(n.Elts, s)}}
			}
			t.parts = append(t.parts, b.typeOf(elt, s))
		}
		return value{t}
	case *parser.Dict:
		t := &typ{kind: tMap}
		for i, val := range n.Values {
			if n.Keys[i] == nil {
				continue
			}
			t.key = union(t.key, b.typeOf(n.Keys[i], s))
			t.elem = union(t.elem, b.typeOf(val, s))
		}
		return value{t}
	case *parser.Comp:
		inner := b.compScope(n, s)
		switch n.Kind {
		case "dict":
			return value{{kind: tMap, key: b.typeOf(n.Elt, inner), elem: b.typeOf(n.Value, inner)}}
		default:
			return value{{kind: tSeq, elem: b.typeOf(n.Elt, inner)}}
		}
	}
	return nil
}

func (b *builder) elements(elts []parser.Expr, s *scope) value {
	var out value
	for _, elt := range elts {
		if star, ok := elt.(*parser.Starred); ok {
			out = union(out, b.elementOf(b.typeOf(star.Value, s)))
			continue
		}
		out = union(out, b.typeOf(elt, s))
	}
	return out
}

func (b *builder) builtin(name string, s *scope) bool {
	return b.lookup(name, s) == nil
}

func (b *builder) callType(n *parser.Call, s *scope) value {
	arg := func(i int) parser.Expr {
		if i < len(n.Args) {
			return n.Args[i]
		}
		return nil
	}
	if m := b.namedModule(n, s); m != nil {
		return value{{kind: tModule, mod: m}}
	}
	if name, ok := n.Func.(*parser.Name); ok && b.builtin(name.ID, s) {
		switch name.ID {
		case "cast":
			if a := arg(0); a != nil {
				return b.evalAnnotation(a, s)
			}
		case "list", "sorted", "reversed", "set", "frozenset", "iter", "filter":
			a := arg(0)
			if name.ID == "filter" {
				a = arg(1)
			}
			if a != nil {
				return value{{kind: tSeq, elem: b.elementOf(b.typeOf(a, s))}}
			}
			return value{{kind: tSeq}}
		case "tuple":
			if a := arg(0); a != nil {
				return value{{kind: tSeq, elem: b.elementOf(b.typeOf(a, s))}}
			}
		case "dict":
			if a := arg(0); a != nil {
				for _, t := range b.typeOf(a, s) {
					if t.kind == tMap {
						return value{t}
					}
				}
			}
			return value{{kind: tMap}}
		case "enumerate":
			if a := arg(0); a != nil {
				return value{{kind: tSeq, elem: value{{kind: tTuple, parts: []value{nil, b.elementOf(b.typeOf(a, s))}}}}}
			}
		case "zip":
			t := &typ{kind: tTuple}
			for _, a := range n.Args {
				t.parts = append(t.parts, b.elementOf(b.typeOf(a, s)))
			}
			return value{{kind: tSeq, elem: value{t}}}
		case "next":
			if a := arg(0); a != nil {
				return b.elementOf(b.typeOf(a, s))
			}
		case "min", "max":
			if len(n.Args) == 1 {
				return b.elementOf(b.typeOf(n.Args[0], s))
			}
			return b.elements(n.Args, s)
		case "super":
			return b.superType(s)
		case "type":
			var out value
			for _, t := range b.typeOf(arg(0), s) {
				if t.kind == tInstance {
					out = union(out, value{b.classType(t.cls)})
				}
			}
			return out
		}
		return nil
	}
	if attr, ok := n.Func.(*parser.Attribute); ok {
		var out value
		for _, t := range b.typeOf(attr.Value, s) {
			switch t.kind {
			case tMap:
				switch attr.Attr {
				case "get", "pop", "setdefault", "__getitem__":
					out = union(out, t.elem)
				case "items":
					out = union(out, value{{kind: tSeq, elem: value{{kind: tTuple, parts: []value{t.key, t.elem}}}}})
				case "values":
					out = union(out, value{{kind: tSeq, elem: t.elem}})
				case "keys":
					out = union(out, value{{kind: tSeq, elem: t.key}})
				case "copy":
					out = union(out, value{t})
				}
			case tSeq:
				switch attr.Attr {
				case "pop", "__getitem__":
					out = union(out, t.elem)
				case "copy":
					out = union(out, value{t})
				}
			}
		}
		if out != nil {
			return out
		}
	}
	var out value
	for _, t := range b.typeOf(n.Func, s) {
		switch t.kind {
		case tClass:
			out = union(out, value{b.instance(t.cls)})
		case tFunc:
			out = union(out, b.returnType(t.fn))
		case tCallable:
			out = union(out, t.ret)
		case tInstance:
			if call := b.member(t.cls, "__call__"); call != nil && call.def != nil {
				out = union(out, b.returnType(call))
			}
		}
	}
	return out
}

// superType is what super() stands for in a method: the bases of the class the method is in.
func (b *builder) superType(s *scope) value {
	for current := s; current != nil; current = current.parent {
		if current.kind == sClass && current.cls != nil {
			b.finish(current.cls)
			var out value
			for _, base := range current.cls.bases {
				out = union(out, value{b.instance(base)})
			}
			return out
		}
	}
	return nil
}

var seqAnnotations = map[string]bool{"List": true, "list": true, "Sequence": true, "Iterable": true, "Iterator": true,
	"Set": true, "set": true, "FrozenSet": true, "frozenset": true, "Collection": true, "Generator": true,
	"AsyncIterator": true, "AsyncIterable": true, "AsyncGenerator": true, "MutableSequence": true, "MutableSet": true,
	"AbstractSet": true, "deque": true, "Deque": true, "KeysView": true, "ValuesView": true, "Reversible": true}

var mapAnnotations = map[string]bool{"Dict": true, "dict": true, "Mapping": true, "MutableMapping": true,
	"DefaultDict": true, "defaultdict": true, "OrderedDict": true, "Counter": true, "ChainMap": true}

var wrapperAnnotations = map[string]bool{"Annotated": true, "ClassVar": true, "Final": true, "Required": true,
	"NotRequired": true, "ReadOnly": true, "InitVar": true, "TypeGuard": false}

// evalAnnotation is the value an annotation declares.
func (b *builder) evalAnnotation(e parser.Expr, s *scope) value {
	if e == nil {
		return nil
	}
	if v, ok := b.annotations[e]; ok {
		return v
	}
	if b.busy[e] {
		return nil
	}
	b.busy[e] = true
	v := b.computeAnnotation(e, s)
	delete(b.busy, e)
	b.annotations[e] = v
	return v
}

func (b *builder) parsedAnnotation(n *parser.Str, s *scope) parser.Expr {
	if !n.Plain {
		return nil
	}
	if e, ok := b.parsed[n]; ok {
		return e
	}
	e, err := parser.ParseExpression(s.file.src, n.ValuePos, n.ValuePos+len(n.Value))
	if err != nil {
		e = nil
	}
	b.parsed[n] = e
	return e
}

func (b *builder) computeAnnotation(e parser.Expr, s *scope) value {
	switch n := e.(type) {
	case *parser.Str:
		if parsed := b.parsedAnnotation(n, s); parsed != nil {
			return b.evalAnnotation(parsed, s)
		}
	case *parser.Constant:
		if n.Kind == "None" {
			return value{noneType}
		}
	case *parser.BinOp:
		if n.Op == "|" {
			return union(b.evalAnnotation(n.Left, s), b.evalAnnotation(n.Right, s))
		}
	case *parser.Name, *parser.Attribute:
		sym := b.symbolOf(e, s)
		switch {
		case sym.item != nil:
			return b.itemAnnotation(sym.item)
		case sym.bind != nil:
			return b.aliasAnnotation(sym.bind.sources, sym.bind)
		case sym.mod != nil, sym.external != "":
			return nil
		}
		switch shortName(e) {
		case "Self":
			for current := s; current != nil; current = current.parent {
				if current.kind == sClass && current.cls != nil {
					return value{b.instance(current.cls)}
				}
			}
		case "list", "set", "frozenset", "List", "Set", "Sequence", "Iterable":
			return value{{kind: tSeq}}
		case "dict", "Dict", "Mapping":
			return value{{kind: tMap}}
		}
	case *parser.Subscript:
		name := shortName(n.Value)
		var args []parser.Expr
		if tuple, ok := n.Index.(*parser.Tuple); ok {
			args = tuple.Elts
		} else {
			args = []parser.Expr{n.Index}
		}
		at := func(i int) value {
			if i < len(args) {
				return b.evalAnnotation(args[i], s)
			}
			return nil
		}
		if sym := b.symbolOf(n.Value, s); sym.item != nil && sym.item.cls != nil {
			return value{b.instance(sym.item.cls)}
		}
		switch {
		case name == "Optional":
			return at(0)
		case name == "Union":
			var out value
			for i := range args {
				out = union(out, at(i))
			}
			return out
		case wrapperAnnotations[name]:
			return at(0)
		case name == "Callable":
			return value{{kind: tCallable, ret: at(len(args) - 1)}}
		case name == "Awaitable" || name == "Coroutine":
			return at(len(args) - 1)
		case seqAnnotations[name]:
			return value{{kind: tSeq, elem: at(0)}}
		case mapAnnotations[name]:
			if name == "Counter" {
				return value{{kind: tMap, key: at(0)}}
			}
			return value{{kind: tMap, key: at(0), elem: at(1)}}
		case name == "Tuple" || name == "tuple":
			if len(args) == 2 {
				if c, ok := args[1].(*parser.Constant); ok && c.Kind == "..." {
					return value{{kind: tSeq, elem: at(0)}}
				}
			}
			t := &typ{kind: tTuple}
			for i := range args {
				t.parts = append(t.parts, at(i))
			}
			return value{t}
		case name == "type" || name == "Type":
			var out value
			for _, t := range at(0) {
				if t.kind == tInstance {
					out = union(out, value{b.classType(t.cls)})
				}
			}
			return out
		}
	}
	return nil
}

// itemAnnotation is the value an item declares when it is written as an annotation.
func (b *builder) itemAnnotation(it *item) value {
	switch {
	case it.cls != nil:
		return value{b.instance(it.cls)}
	case it.alias != nil:
		return b.evalAnnotation(it.alias.Value, it.file.scope)
	case it.model.Kind == "variable":
		return b.aliasAnnotation(it.sources, it)
	}
	return nil
}

// aliasAnnotation reads a variable as a type alias: `Alias = Union[A, B]`.
func (b *builder) aliasAnnotation(sources []source, key any) value {
	if len(sources) != 1 || sources[0].annotation || sources[0].path != nil || b.busy[key] {
		return nil
	}
	b.busy[key] = true
	defer delete(b.busy, key)
	switch sources[0].expr.(type) {
	case *parser.Call, *parser.Constant, *parser.Dict, *parser.List, *parser.Tuple, *parser.Comp, *parser.Lambda:
		return nil
	}
	return b.evalAnnotation(sources[0].expr, sources[0].scope)
}
