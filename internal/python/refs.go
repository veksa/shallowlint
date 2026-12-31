package python

import (
	"slices"
	"strings"

	"github.com/veksa/shallowlint/internal/model"
	"github.com/veksa/shallowlint/internal/python/parser"
)

// ctx is where the walk is: the scope names are looked up in, the item the code belongs to, and how it runs.
type ctx struct {
	s    *scope
	from *item
	// inFunction: the code runs when a function is called, not when the module loads.
	inFunction  bool
	inDecorator bool
	// typeOnly: an annotation; typeChecking: under `if TYPE_CHECKING:`, which never runs.
	typeOnly, typeChecking bool
}

type walker struct {
	b *builder
	f *file
}

// mutators are the methods of the built-in containers that change them in place.
var mutators = map[string]bool{"append": true, "extend": true, "insert": true, "remove": true, "pop": true,
	"clear": true, "update": true, "add": true, "discard": true, "setdefault": true, "popitem": true, "sort": true,
	"reverse": true, "appendleft": true, "extendleft": true, "popleft": true}

func (b *builder) walkFile(f *file) {
	w := &walker{b: b, f: f}
	w.stmts(f.tree.Body, ctx{s: f.scope})
}

func (w *walker) emit(target *item, offset int, access string, c ctx, onLocal, handedOver bool) {
	key := w.f.key(offset)
	if key == target.model.Key {
		return
	}
	if c.typeOnly || c.typeChecking {
		access = "type"
	}
	line, column := w.f.position(offset)
	reference := model.Reference{
		Target: target.model.Key, Module: w.f.module, File: w.f.path, Line: line, Column: column, Access: access,
		InFunction: c.inFunction, InDecorator: c.inDecorator, OnLocal: onLocal, HandedOver: handedOver,
		Platforms: []model.Platform{},
	}
	if c.from != nil {
		from := c.from.model.Key
		reference.From = &from
		// A subclass reaching a member its base declares is inside, as Kotlin's `protected` is.
		// The class the code is in: a method's, or the class's own for code run in its body or its __init__.
		in := c.from.owner
		if c.from.cls != nil {
			in = c.from.cls
		}
		reference.Subclass = target.owner != nil && in != nil && in != target.owner && derives(in, target.owner)
	}
	w.b.result.References = append(w.b.result.References, reference)
}

// derives: class c has base among its bases, at any depth.
func derives(c, base *class) bool {
	seen := map[*class]bool{}
	queue := slices.Clone(c.bases)
	for len(queue) > 0 {
		next := queue[0]
		queue = queue[1:]
		if next == base {
			return true
		}
		if !seen[next] {
			seen[next] = true
			queue = append(queue, next.bases...)
		}
	}
	return false
}

func (w *walker) stmts(list []parser.Stmt, c ctx) {
	for _, stmt := range list {
		w.stmt(stmt, c)
	}
}

func (w *walker) defItem(def *parser.FunctionDef, c ctx) *item {
	if it := w.b.defItems[def]; it != nil {
		return it
	}
	return nil
}

func (w *walker) stmt(stmt parser.Stmt, c ctx) {
	b := w.b
	switch n := stmt.(type) {
	case *parser.FunctionDef:
		it := w.defItem(n, c)
		w.decorators(n.Decorators, c)
		outer := c
		if it != nil {
			outer.from = it
		}
		if n.Params != nil {
			for _, param := range n.Params.List {
				w.annotation(param.Annotation, outer)
				w.expr(param.Default, outer, "read", false)
			}
		}
		w.annotation(n.Returns, outer)
		inner := ctx{s: b.funcScope(n, c.s), from: outer.from, inFunction: true}
		w.stmts(n.Body, inner)
		if it != nil && it.model.Parent == nil {
			w.forwards(it, n, inner)
		}
	case *parser.ClassDef:
		w.decorators(n.Decorators, c)
		cls := b.classDefs[n]
		inner := c
		if cls != nil {
			inner.from = cls.item
			inner.s = cls.scope
		} else {
			inner.s = &scope{kind: sClass, file: w.f, parent: c.s, names: map[string]*local{}, item: c.s.item}
		}
		for _, base := range n.Bases {
			w.expr(base, inner.withScope(c.s), "read", false)
		}
		for _, k := range n.Keywords {
			w.expr(k.Value, inner.withScope(c.s), "read", false)
		}
		w.stmts(n.Body, inner)
	case *parser.Assign:
		value := c
		if len(n.Targets) == 1 {
			if it := w.declared(n.Targets[0], c); it != nil {
				value.from = it
			}
		}
		w.expr(n.Value, value, "read", false)
		for _, target := range n.Targets {
			w.target(target, c, "write")
		}
		if len(n.Targets) == 1 && c.s.kind == sModule {
			if it := w.declared(n.Targets[0], c); it != nil && it.model.Parent == nil && it.model.Kind == "variable" {
				w.alias(it, n.Value, c)
			}
		}
	case *parser.AnnAssign:
		value := c
		if it := w.declared(n.Target, c); it != nil {
			value.from = it
		}
		w.annotation(n.Annotation, value)
		w.expr(n.Value, value, "read", false)
		if n.Value != nil || c.s.kind != sClass {
			w.target(n.Target, c, "write")
		}
	case *parser.AugAssign:
		w.expr(n.Value, c, "read", false)
		w.target(n.Target, c, "write")
	case *parser.Delete:
		for _, target := range n.Targets {
			w.target(target, c, "write")
		}
	case *parser.TypeAlias:
		inner := c
		if bind := w.f.top[n.Name.ID]; bind != nil && bind.item != nil && bind.item.alias == n {
			inner.from = bind.item
		}
		w.annotation(n.Value, inner)
	case *parser.For:
		w.expr(n.Iter, c, "read", false)
		w.target(n.Target, c, "write")
		w.stmts(n.Body, c)
		w.stmts(n.Else, c)
	case *parser.While:
		w.expr(n.Test, c, "read", false)
		w.stmts(n.Body, c)
		w.stmts(n.Else, c)
	case *parser.If:
		w.expr(n.Test, c, "read", false)
		body := c
		switch {
		case typeChecking(n.Test):
			body.typeChecking = true
		case mainGuard(n.Test):
			body.inFunction = true
		}
		w.stmts(n.Body, body)
		w.stmts(n.Else, c)
	case *parser.With:
		for _, item := range n.Items {
			w.expr(item.Context, c, "read", false)
			if item.Target != nil {
				w.target(item.Target, c, "write")
			}
		}
		w.stmts(n.Body, c)
	case *parser.Try:
		w.stmts(n.Body, c)
		for _, h := range n.Handlers {
			w.expr(h.Type, c, "read", false)
			w.stmts(h.Body, c)
		}
		w.stmts(n.Else, c)
		w.stmts(n.Finally, c)
	case *parser.Match:
		w.expr(n.Subject, c, "read", false)
		for _, mc := range n.Cases {
			w.pattern(mc.Pattern, c)
			w.expr(mc.Guard, c, "read", false)
			w.stmts(mc.Body, c)
		}
	case *parser.Raise:
		w.expr(n.Exc, c, "read", false)
		w.expr(n.Cause, c, "read", false)
	case *parser.Return:
		w.expr(n.Value, c, "read", false)
	case *parser.Assert:
		w.expr(n.Test, c, "read", false)
		w.expr(n.Msg, c, "read", false)
	case *parser.ExprStmt:
		// A docstring is text, whatever it says.
		if text, ok := n.Value.(*parser.Str); !ok || !text.Plain {
			w.expr(n.Value, c, "read", false)
		}
	case *parser.Import:
		w.importStmt(n, c)
	case *parser.ImportFrom:
		w.importFrom(n, c)
	}
}

func (c ctx) withScope(s *scope) ctx {
	c.s = s
	return c
}

func typeChecking(test parser.Expr) bool {
	name := dotted(test)
	return name == "TYPE_CHECKING" || strings.HasSuffix(name, ".TYPE_CHECKING")
}

// mainGuard is `if __name__ == "__main__":`, whose body runs only when the file is run as a script.
func mainGuard(test parser.Expr) bool {
	compare, ok := test.(*parser.Compare)
	if !ok || len(compare.Comparators) != 1 {
		return false
	}
	name, ok := compare.Left.(*parser.Name)
	return ok && name.ID == "__name__"
}

// declared is the item an assignment target declares or assigns at module or class level.
func (w *walker) declared(target parser.Expr, c ctx) *item {
	name, ok := target.(*parser.Name)
	if !ok {
		return nil
	}
	switch c.s.kind {
	case sModule:
		if bind := w.f.top[name.ID]; bind != nil && bind.kind == bItem {
			return bind.item
		}
	case sClass:
		if c.s.cls != nil {
			return c.s.cls.members[name.ID]
		}
	}
	return nil
}

func (w *walker) decorators(list []parser.Expr, c ctx) {
	c.inDecorator = true
	for _, d := range list {
		w.expr(d, c, "read", false)
	}
}

func (w *walker) annotation(e parser.Expr, c ctx) {
	if e == nil {
		return
	}
	c.typeOnly = true
	w.typeExpr(e, c)
}

// typeExpr walks an annotation, reading the names in its strings too.
func (w *walker) typeExpr(e parser.Expr, c ctx) {
	switch n := e.(type) {
	case *parser.Str:
		if parsed := w.b.parsedAnnotation(n, c.s); parsed != nil {
			w.typeExpr(parsed, c)
		}
	case *parser.Subscript:
		w.typeExpr(n.Value, c)
		if shortName(n.Value) == "Literal" {
			return
		}
		if tuple, ok := n.Index.(*parser.Tuple); ok {
			for _, elt := range tuple.Elts {
				w.typeExpr(elt, c)
			}
		} else {
			w.typeExpr(n.Index, c)
		}
	case *parser.BinOp:
		w.typeExpr(n.Left, c)
		w.typeExpr(n.Right, c)
	case *parser.List:
		for _, elt := range n.Elts {
			w.typeExpr(elt, c)
		}
	case *parser.Tuple:
		for _, elt := range n.Elts {
			w.typeExpr(elt, c)
		}
	default:
		w.expr(e, c, "type", false)
	}
}

// onLocal: the root of an attribute chain is a function's own variable, so the object was made there.
func (w *walker) onLocal(e parser.Expr, c ctx) bool {
	for {
		switch n := e.(type) {
		case *parser.Attribute:
			e = n.Value
			continue
		case *parser.Subscript:
			e = n.Value
			continue
		case *parser.Name:
			if c.s.kind == sModule || c.s.kind == sClass {
				return false
			}
			l := w.b.lookup(n.ID, c.s)
			return l != nil && l.variable && l.bind == nil && l.self == nil
		}
		return false
	}
}

// target walks an assignment target: the names and attributes it writes, the containers it changes.
func (w *walker) target(e parser.Expr, c ctx, access string) {
	switch n := e.(type) {
	case *parser.Name:
		w.name(n, c, access, false)
	case *parser.Attribute:
		w.expr(n.Value, c, "mutate", false)
		w.assigned(n, w.attribute(n, c, access, w.onLocal(n.Value, c), false), c)
	case *parser.Subscript:
		w.expr(n.Value, c, "mutate", false)
		w.expr(n.Index, c, "read", false)
	case *parser.Tuple:
		for _, elt := range n.Elts {
			w.target(elt, c, access)
		}
	case *parser.List:
		for _, elt := range n.Elts {
			w.target(elt, c, access)
		}
	case *parser.Starred:
		w.target(n.Value, c, access)
	}
}

// assigned notes whether a field is assigned through a value of its class or through the class itself.
func (w *walker) assigned(n *parser.Attribute, fields []symbol, c ctx) {
	onClass, onInstance := false, false
	for _, t := range w.b.typeOf(n.Value, c.s) {
		onClass = onClass || t.kind == tClass
		onInstance = onInstance || t.kind == tInstance
	}
	for _, field := range fields {
		if field.item != nil {
			field.item.setOnClass = field.item.setOnClass || onClass
			field.item.setOnInstance = field.item.setOnInstance || onInstance
		}
	}
}

// settleStatic makes a class-level field that code assigns only through values of the class a field of each value:
// what the class body gives it is the default. Known only once every file is walked.
func (b *builder) settleStatic() {
	for _, c := range b.classes {
		for _, member := range c.members {
			if member.model.Kind == "field" && !member.classVar && !member.model.Constant && member.setOnInstance && !member.setOnClass {
				member.model.Static = false
			}
		}
	}
}

func (w *walker) name(n *parser.Name, c ctx, access string, handedOver bool) {
	l := w.b.lookup(n.ID, c.s)
	if l == nil || l.bind == nil {
		return
	}
	if sym := w.b.resolve(l.bind); sym.item != nil {
		w.emit(sym.item, n.Offset, access, c, false, handedOver)
	}
}

func (w *walker) attribute(n *parser.Attribute, c ctx, access string, onLocal, handedOver bool) []symbol {
	receiver := w.b.typeOf(n.Value, c.s)
	if len(receiver) == 0 {
		// A value of no known type: it may be a module loaded by a built name (dynamic.go).
		w.b.dynamicNames[n.Attr] = true
	}
	syms := w.b.attribute(receiver, n.Attr)
	for _, sym := range syms {
		if sym.item != nil {
			w.emit(sym.item, n.AttrPos, access, c, onLocal, handedOver)
		}
	}
	return syms
}

// expr walks an expression read with an access: the access goes to the expression's own name, the rest is read.
func (w *walker) expr(e parser.Expr, c ctx, access string, handedOver bool) {
	if e == nil {
		return
	}
	switch n := e.(type) {
	case *parser.Name:
		w.name(n, c, access, handedOver)
	case *parser.Attribute:
		inner := "read"
		if access == "type" {
			inner = "type"
		}
		w.expr(n.Value, c, inner, false)
		onLocal := access != "read" && access != "call" && access != "type" && w.onLocal(n.Value, c)
		w.attribute(n, c, access, onLocal, handedOver)
	case *parser.Call:
		w.noteDynamic(n, c)
		receiverAccess := "read"
		if attr, ok := n.Func.(*parser.Attribute); ok && mutators[attr.Attr] {
			if len(w.b.attribute(w.b.typeOf(attr.Value, c.s), attr.Attr)) == 0 {
				receiverAccess = "mutate"
			}
		}
		if attr, ok := n.Func.(*parser.Attribute); ok {
			w.expr(attr.Value, c, receiverAccess, false)
			w.attribute(attr, c, "call", false, false)
		} else {
			w.expr(n.Func, c, "call", false)
		}
		for _, arg := range n.Args {
			w.argument(arg, c)
		}
		for _, k := range n.Keywords {
			w.argument(k.Value, c)
		}
	case *parser.Subscript:
		inner := "read"
		if access == "type" {
			inner = "type"
		}
		w.expr(n.Value, c, inner, false)
		w.expr(n.Index, c, inner, false)
	case *parser.Slice:
		w.expr(n.Lower, c, "read", false)
		w.expr(n.Upper, c, "read", false)
		w.expr(n.Step, c, "read", false)
	case *parser.Starred:
		w.expr(n.Value, c, "read", handedOver)
	case *parser.DoubleStarred:
		w.expr(n.Value, c, "read", false)
	case *parser.Str:
		for _, field := range n.Fields {
			w.expr(field, c, "read", false)
		}
		w.namedObject(n, c)
	case *parser.BoolOp:
		for _, v := range n.Values {
			w.expr(v, c, "read", false)
		}
	case *parser.BinOp:
		w.expr(n.Left, c, "read", false)
		w.expr(n.Right, c, "read", false)
	case *parser.UnaryOp:
		w.expr(n.Operand, c, "read", false)
	case *parser.Compare:
		w.expr(n.Left, c, "read", false)
		for _, v := range n.Comparators {
			w.expr(v, c, "read", false)
		}
	case *parser.NamedExpr:
		w.expr(n.Value, c, "read", false)
	case *parser.Lambda:
		if n.Params != nil {
			for _, param := range n.Params.List {
				w.expr(param.Default, c, "read", false)
			}
		}
		inner := c
		inner.s = w.b.lambdaScope(n, c.s)
		inner.inFunction = true
		w.expr(n.Body, inner, "read", false)
	case *parser.IfExp:
		w.expr(n.Test, c, "read", false)
		w.expr(n.Body, c, "read", handedOver)
		w.expr(n.Else, c, "read", handedOver)
	case *parser.Dict:
		for i, v := range n.Values {
			w.expr(n.Keys[i], c, "read", false)
			w.element(v, c)
		}
	case *parser.Set:
		for _, v := range n.Elts {
			w.element(v, c)
		}
	case *parser.List:
		for _, v := range n.Elts {
			w.element(v, c)
		}
	case *parser.Tuple:
		for _, v := range n.Elts {
			w.element(v, c)
		}
	case *parser.Comp:
		inner := c
		inner.s = w.b.compScope(n, c.s)
		for i, g := range n.Generators {
			if i == 0 {
				w.expr(g.Iter, c, "read", false)
			} else {
				w.expr(g.Iter, inner, "read", false)
			}
			w.target(g.Target, inner, "write")
			for _, cond := range g.Ifs {
				w.expr(cond, inner, "read", false)
			}
		}
		w.expr(n.Elt, inner, "read", false)
		w.expr(n.Value, inner, "read", false)
	case *parser.Await:
		w.expr(n.Value, c, "read", false)
	case *parser.Yield:
		w.expr(n.Value, c, "read", false)
	}
}

// argument and element: a name passed on uncalled is handed over: the callee or the container holds it.
func (w *walker) argument(e parser.Expr, c ctx) {
	switch e.(type) {
	case *parser.Name, *parser.Attribute:
		w.expr(e, c, "read", true)
	default:
		w.expr(e, c, "read", false)
	}
}

func (w *walker) element(e parser.Expr, c ctx) {
	w.argument(e, c)
}

func (w *walker) pattern(p *parser.Pattern, c ctx) {
	if p == nil {
		return
	}
	w.expr(p.Value, c, "read", false)
	for _, key := range p.Keys {
		w.expr(key, c, "read", false)
	}
	for _, sub := range p.Patterns {
		w.pattern(sub, c)
	}
	if p.Kind == "class" && len(p.Keywords) > 0 {
		cls := w.b.classOf(p.Value, c.s)
		for _, k := range p.Keywords {
			if cls != nil {
				if member := w.b.member(cls, k.Attr); member != nil {
					w.emit(member, k.AttrPos, "read", c, false, false)
				}
			}
			w.pattern(k.Pattern, c)
		}
	}
}

// importKind is how an import loads its module: at load time, only for the type checker, or when first used.
func importKind(c ctx, lazy bool) string {
	switch {
	case c.typeChecking:
		return "type"
	case c.inFunction || lazy:
		return "dynamic"
	}
	return "value"
}

func (w *walker) edge(to, kind string, reexport bool, specifier string, offset int) {
	if to == w.f.module {
		return
	}
	line, _ := w.f.position(offset)
	w.b.result.Imports = append(w.b.result.Imports, model.ImportEdge{
		From: w.f.module, To: to, Kind: kind, Reexport: reexport, Specifier: specifier, File: w.f.path, Line: line,
		Platforms: []model.Platform{},
	})
}

func (w *walker) importStmt(n *parser.Import, c ctx) {
	kind := importKind(c, n.Lazy)
	for _, alias := range n.Names {
		mods := w.b.absolute(w.f, alias.Name)
		if mods == nil {
			w.edge("package:"+strings.SplitN(alias.Name, ".", 2)[0], kind, false, alias.Name, n.Offset)
			continue
		}
		// `import a.b.c` runs a/__init__.py and a/b/__init__.py first: a package whose __init__.py holds code
		// is reached too.
		for _, m := range mods[:len(mods)-1] {
			if m.id != "" && m.file != nil && m.file.runs() {
				w.edge(m.id, kind, false, alias.Name, n.Offset)
			}
		}
		if target := mods[len(mods)-1]; target.id != "" {
			w.edge(target.id, kind, false, alias.Name, n.Offset)
		}
	}
}

// runs: the file holds a statement beyond a docstring and pass.
func (f *file) runs() bool {
	for i, stmt := range f.tree.Body {
		switch n := stmt.(type) {
		case *parser.Pass:
			continue
		case *parser.ExprStmt:
			if _, doc := n.Value.(*parser.Str); doc && i == 0 {
				continue
			}
		}
		return true
	}
	return false
}

func (w *walker) importFrom(n *parser.ImportFrom, c ctx) {
	kind := importKind(c, n.Lazy)
	specifier := strings.Repeat(".", n.Level) + n.Module
	var source *mod
	if n.Level == 0 {
		mods := w.b.absolute(w.f, n.Module)
		if mods == nil {
			w.edge("package:"+strings.SplitN(n.Module, ".", 2)[0], kind, false, specifier, n.Offset)
			return
		}
		if len(mods) == strings.Count(n.Module, ".")+1 {
			source = mods[len(mods)-1]
		}
	} else {
		want := 1
		if n.Module != "" {
			want += strings.Count(n.Module, ".") + 1
		}
		if mods := w.b.relative(w.f.dir, n.Level, n.Module); len(mods) == want {
			source = mods[len(mods)-1]
		}
	}
	if source == nil {
		return
	}
	// One edge a module the statement reaches, a re-export when any of its names is one.
	type reach struct {
		id, specifier string
		reexport      bool
	}
	var reached []reach
	link := func(m *mod, reexport bool, specifier string) {
		if m.id == "" {
			return
		}
		for i := range reached {
			if reached[i].id == m.id {
				reached[i].reexport = reached[i].reexport || reexport
				return
			}
		}
		reached = append(reached, reach{m.id, specifier, reexport})
	}
	defer func() {
		for _, r := range reached {
			w.edge(r.id, kind, r.reexport, r.specifier, n.Offset)
		}
	}()
	ref := c
	ref.from = nil
	for _, alias := range n.Names {
		if alias.Name == "*" {
			link(source, true, specifier)
			continue
		}
		bound := alias.Name
		if alias.AsName != "" {
			bound = alias.AsName
		}
		reexport := c.s.kind == sModule && (w.f.init || alias.AsName == alias.Name || w.f.all[bound])
		sym := w.b.lookupMember(source, alias.Name)
		// A package that imports its own submodule (`from . import views` in its __init__.py) binds the name itself.
		if sym.mod != nil && (source.file == nil || source.file == w.f || source.file.top[alias.Name] == nil) {
			sub := specifier + "." + alias.Name
			if strings.HasSuffix(specifier, ".") {
				sub = specifier + alias.Name
			}
			link(sym.mod, reexport, sub)
			continue
		}
		link(source, reexport, specifier)
		if sym.item != nil {
			w.emit(sym.item, alias.NamePos, "read", ref, false, false)
		}
	}
}

// alias: `name = function` at module level makes name a forwarder to the function.
func (w *walker) alias(it *item, e parser.Expr, c ctx) {
	switch e.(type) {
	case *parser.Name, *parser.Attribute:
	default:
		return
	}
	sym := w.b.symbolOf(e, c.s)
	if sym.item != nil && sym.item.model.Kind == "function" && sym.item != it {
		key := sym.item.model.Key
		it.forwardsTo = &key
	}
}

// forwards: a function whose body only calls another with its own parameters, in order, forwards to it.
func (w *walker) forwards(it *item, def *parser.FunctionDef, c ctx) {
	body := def.Body
	if len(body) > 0 {
		if s, ok := body[0].(*parser.ExprStmt); ok {
			if _, doc := s.Value.(*parser.Str); doc {
				body = body[1:]
			}
		}
	}
	if len(body) != 1 {
		return
	}
	var call parser.Expr
	switch s := body[0].(type) {
	case *parser.Return:
		call = s.Value
	case *parser.ExprStmt:
		call = s.Value
	}
	if a, ok := call.(*parser.Await); ok {
		call = a.Value
	}
	n, ok := call.(*parser.Call)
	if !ok || len(n.Keywords) > 0 || def.Params == nil {
		return
	}
	if len(n.Args) != len(def.Params.List) {
		return
	}
	for i, param := range def.Params.List {
		var name *parser.Name
		switch arg := n.Args[i].(type) {
		case *parser.Name:
			name = arg
		case *parser.Starred:
			name, _ = arg.Value.(*parser.Name)
			if param.Kind != "*" {
				return
			}
		}
		if name == nil || name.ID != param.Name || param.Kind == "**" {
			return
		}
	}
	var target *item
	switch f := n.Func.(type) {
	case *parser.Name:
		target = w.b.symbolOf(f, c.s).item
	case *parser.Attribute:
		for _, sym := range w.b.attribute(w.b.typeOf(f.Value, c.s), f.Attr) {
			if sym.item != nil {
				target = sym.item
				break
			}
		}
	}
	if target != nil && target != it && (target.model.Kind == "function" || target.model.Kind == "method") {
		key := target.model.Key
		it.forwardsTo = &key
	}
}
