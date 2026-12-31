package golang

import (
	"bytes"
	"go/ast"
	"go/token"
	"go/types"
	"maps"
	"slices"
	"strings"

	"github.com/veksa/shallowlint/internal/model"
)

// Go never says that a type implements an interface: whoever holds a value by one calls the methods the interface
// lists, and no reference leads from the call to the type's own.

// contract is an interface with methods, and its name when it has one.
type contract struct {
	name string
	t    *types.Interface
	// generic: it has type parameters, so what it asks for depends on where it is used.
	generic bool
	// constraint: it bounds a type parameter by more than its methods (`comparable`, `*T`, `~int | ~string`), so no
	// value is held by it.
	constraint bool
}

// contractOf is the interface a type name declares, if it declares one with methods.
func contractOf(obj types.Object) (contract, bool) {
	if _, ok := obj.(*types.TypeName); !ok {
		return contract{}, false
	}
	named, ok := obj.Type().(*types.Named)
	if !ok {
		return contract{}, false
	}
	t, ok := named.Underlying().(*types.Interface)
	if !ok || t.NumMethods() == 0 {
		return contract{}, false
	}
	return contract{obj.Name(), t, named.TypeParams().Len() > 0, !t.IsMethodSet()}, true
}

// meets: the type, or a pointer to it, may stand where the interface is asked for. With type parameters on either side
// it may for some of their values: when the type has every method of the interface, with the same parameters and
// results but for the ones that hold a type parameter.
func (c contract) meets(named *types.Named) bool {
	if !c.generic && named.TypeParams().Len() == 0 {
		return types.Implements(named, c.t) || types.Implements(types.NewPointer(named), c.t)
	}
	for want := range c.t.Methods() {
		found, _, _ := types.LookupFieldOrMethod(named, true, want.Pkg(), want.Name())
		method, ok := found.(*types.Func)
		if !ok || !alike(method.Signature(), want.Signature()) {
			return false
		}
	}
	return true
}

// alike: two signatures are the same, or would be for some values of their type parameters.
func alike(a, b *types.Signature) bool {
	same := func(a, b *types.Tuple) bool {
		if a.Len() != b.Len() {
			return false
		}
		for i := range a.Len() {
			x, y := a.At(i).Type(), b.At(i).Type()
			if !types.Identical(x, y) && !hasTypeParam(x) && !hasTypeParam(y) {
				return false
			}
		}
		return true
	}
	return a.Variadic() == b.Variadic() && same(a.Params(), b.Params()) && same(a.Results(), b.Results())
}

// hasTypeParam: the type is a type parameter or is built of one.
func hasTypeParam(t types.Type) bool {
	switch t := types.Unalias(t).(type) {
	case *types.TypeParam:
		return true
	case *types.Named:
		for i := range t.TypeArgs().Len() {
			if hasTypeParam(t.TypeArgs().At(i)) {
				return true
			}
		}
	case *types.Map:
		return hasTypeParam(t.Key()) || hasTypeParam(t.Elem())
	case interface{ Elem() types.Type }:
		return hasTypeParam(t.Elem())
	case *types.Signature:
		return hasTypeParam(t.Params()) || hasTypeParam(t.Results())
	case *types.Tuple:
		for v := range t.Variables() {
			if hasTypeParam(v.Type()) {
				return true
			}
		}
	}
	return false
}

// addImplemented adds to each named type the repository interfaces it implements, by name: the rules read them as
// the other languages' declared supertypes. It marks the methods an interface calls on the way.
func (l *loader) addImplemented(items []model.Item) {
	var interfaces []contract
	for _, key := range slices.Sorted(maps.Keys(l.named)) {
		if c, ok := contractOf(l.named[key]); ok && !c.constraint {
			interfaces = append(interfaces, c)
		}
	}
	l.markImplementing(items)
	if len(interfaces) == 0 {
		return
	}
	// A type can implement only an interface whose first method it has: index them by it, so a type is checked
	// against a few interfaces, not all.
	byFirst := map[string][]int{}
	for index, candidate := range interfaces {
		first := candidate.t.Method(0).Name()
		byFirst[first] = append(byFirst[first], index)
	}
	for i := range items {
		item := &items[i]
		obj := l.named[item.Key]
		if obj == nil || item.Kind == "interface" {
			continue
		}
		named, ok := obj.Type().(*types.Named)
		if !ok {
			continue
		}
		var indexes []int
		methods := types.NewMethodSet(types.NewPointer(named))
		for selection := range methods.Methods() {
			indexes = append(indexes, byFirst[selection.Obj().Name()]...)
		}
		slices.Sort(indexes)
		for _, index := range indexes {
			candidate := interfaces[index]
			if !slices.Contains(item.Supertypes, candidate.name) && candidate.meets(named) {
				item.Supertypes = append(item.Supertypes, candidate.name)
			}
		}
	}
}

// localTypes are the named types a package's functions declare for themselves.
func localTypes(info *types.Info) []*types.TypeName {
	var locals []*types.TypeName
	for _, obj := range info.Defs {
		if declared, ok := obj.(*types.TypeName); ok && declared.Pkg() != nil && declared.Parent() != declared.Pkg().Scope() {
			locals = append(locals, declared)
		}
	}
	return locals
}

// shape is how many parameters and results a method has.
type shape struct{ params, results int }

func shapeOf(t *ast.FuncType) shape { return shape{t.Params.NumFields(), t.Results.NumFields()} }

// noteInPlace notes the methods of the interfaces that a package outside the repository writes in place, in a
// function's body or its parameters (`case interface{ FlushError() error }:` in net/http). Such a package is read
// for its declarations alone, so an interface there has no type: its methods are known by name and shape.
func (l *loader) noteInPlace(sources []*source) {
	found := map[string]map[shape]bool{}
	for _, s := range sources {
		if !hasInterfaceInPlace(s.text) {
			continue
		}
		eachInPlace(s.file, func(name string, t *ast.FuncType) {
			if found[name] == nil {
				found[name] = map[shape]bool{}
			}
			found[name][shapeOf(t)] = true
		})
	}
	if len(found) == 0 {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.inPlace == nil {
		l.inPlace = map[string]map[shape]bool{}
	}
	for name, shapes := range found {
		if l.inPlace[name] == nil {
			l.inPlace[name] = map[shape]bool{}
		}
		maps.Copy(l.inPlace[name], shapes)
	}
}

// hasInterfaceInPlace: the text may have an interface with a method somewhere else than in a line that declares one,
// told without parsing.
func hasInterfaceInPlace(text []byte) bool {
	for from := 0; ; {
		i := bytes.Index(text[from:], []byte("interface"))
		if i < 0 {
			return false
		}
		at := from + i
		from = at + len("interface")
		rest := bytes.TrimLeft(text[from:], " \t")
		if len(rest) == 0 || rest[0] != '{' {
			continue
		}
		if rest = bytes.TrimLeft(rest[1:], " \t\r\n"); len(rest) == 0 || rest[0] == '}' {
			continue
		}
		if line := text[bytes.LastIndexByte(text[:at], '\n')+1:]; !bytes.HasPrefix(line, []byte("type ")) {
			return true
		}
	}
}

// eachInPlace calls each for the methods of a file's interfaces that no type declaration names.
func eachInPlace(file *ast.File, each func(name string, t *ast.FuncType)) {
	named := map[*ast.InterfaceType]bool{}
	ast.Inspect(file, func(node ast.Node) bool {
		switch node := node.(type) {
		case *ast.TypeSpec:
			if t, ok := node.Type.(*ast.InterfaceType); ok {
				named[t] = true
			}
		case *ast.InterfaceType:
			if named[node] {
				break
			}
			for _, field := range node.Methods.List {
				if t, ok := field.Type.(*ast.FuncType); ok {
					for _, name := range field.Names {
						each(name.Name, t)
					}
				}
			}
		}
		return true
	})
}

// markImplementing marks the methods an interface calls: of an interface of the repository, of a package it imports
// or of the standard library (`Write` of an `io.Writer`, `ServeHTTP` of an `http.Handler`) — one the method's type,
// or a pointer to it, implements, and that has a method of the method's name.
func (l *loader) markImplementing(items []model.Item) {
	byName := map[string][]contract{}
	seen := map[*types.Interface]bool{}
	addInterface := func(c contract) {
		if seen[c.t] {
			return
		}
		seen[c.t] = true
		for method := range c.t.Methods() {
			byName[method.Name()] = append(byName[method.Name()], c)
		}
	}
	addInterface(contract{t: errorInterface})
	packages := slices.SortedFunc(maps.Keys(l.byTypes), func(a, b *types.Package) int { return strings.Compare(a.Path(), b.Path()) })
	for _, checked := range packages {
		scope := checked.Scope()
		for _, name := range scope.Names() {
			if c, ok := contractOf(scope.Lookup(name)); ok {
				addInterface(c)
			}
		}
	}
	for _, local := range l.locals {
		if c, ok := contractOf(local); ok {
			addInterface(c)
		}
	}
	// An interface written in place — `x.(interface{ Images(…) })` — has no name to look up: a method it lists is
	// taken as called through it by its name alone.
	inPlace := map[string]bool{}
	for _, checked := range packages {
		for _, file := range l.byTypes[checked].sources {
			eachInPlace(file.file, func(name string, _ *ast.FuncType) { inPlace[name] = true })
		}
	}
	served := slices.ContainsFunc(packages, func(checked *types.Package) bool {
		return l.byTypes[checked].emitted != nil && slices.ContainsFunc(checked.Imports(), func(imported *types.Package) bool {
			return imported.Path() == "net/rpc"
		})
	})
	promoted := l.promoted(byName)
	open := l.open()
	for i := range items {
		item := &items[i]
		if item.Kind == "method" && item.Parent != nil && !item.Abstract {
			item.Implements = inPlace[item.Name] || served && l.isServed(item) || promoted[item.Key] || l.meetsOne(item, byName) ||
				token.IsExported(item.Name) && l.named[*item.Parent] != nil && open[l.named[*item.Parent].Pkg()]
		}
	}
}

// meetsOne: an interface calls the method on a value of the type that declares it.
func (l *loader) meetsOne(item *model.Item, byName map[string][]contract) bool {
	if len(byName[item.Name]) == 0 && l.inPlace[item.Name] == nil || l.named[*item.Parent] == nil {
		return false
	}
	named, ok := l.named[*item.Parent].Type().(*types.Named)
	return ok && (l.isCalledInPlace(named, item.Name) ||
		slices.ContainsFunc(byName[item.Name], func(c contract) bool { return c.meets(named) }))
}

// promoted are the methods, by key, that an interface calls through a type that embeds theirs: a base that has only some
// of an interface's methods meets it once another type embeds the base and adds the rest.
func (l *loader) promoted(byName map[string][]contract) map[string]bool {
	found := map[string]bool{}
	for _, obj := range slices.Concat(slices.Collect(maps.Values(l.named)), l.locals) {
		named, ok := obj.Type().(*types.Named)
		if !ok || !embeds(named) {
			continue
		}
		for selection := range types.NewMethodSet(types.NewPointer(named)).Methods() {
			method, ok := selection.Obj().(*types.Func)
			if !ok || len(selection.Index()) == 1 || len(byName[method.Name()]) == 0 {
				continue
			}
			declared := l.byTypes[method.Pkg()]
			if declared == nil {
				continue
			}
			if key := declared.keys[method.Pos()]; key != "" && !found[key] {
				found[key] = slices.ContainsFunc(byName[method.Name()], func(c contract) bool { return c.meets(named) })
			}
		}
	}
	return found
}

// isCalledInPlace: an interface that a package outside the repository writes in place lists a method of the name and
// the shape of the type's (noteInPlace).
func (l *loader) isCalledInPlace(named *types.Named, name string) bool {
	if l.inPlace[name] == nil {
		return false
	}
	found, _, _ := types.LookupFieldOrMethod(named, true, named.Obj().Pkg(), name)
	method, ok := found.(*types.Func)
	return ok && l.inPlace[name][shape{method.Signature().Params().Len(), method.Signature().Results().Len()}]
}

// embeds: a struct with an embedded field.
func embeds(named *types.Named) bool {
	fields, ok := named.Underlying().(*types.Struct)
	if !ok {
		return false
	}
	for field := range fields.Fields() {
		if field.Embedded() {
			return true
		}
	}
	return false
}

// isServed: a method of the shape net/rpc serves, `func (t *T) Name(args A, reply *R) error`. It finds the methods of
// a registered value by reflection.
func (l *loader) isServed(item *model.Item) bool {
	obj := l.named[*item.Parent]
	if obj == nil || !token.IsExported(item.Name) {
		return false
	}
	method, _, _ := types.LookupFieldOrMethod(obj.Type(), true, obj.Pkg(), item.Name)
	fn, ok := method.(*types.Func)
	if !ok {
		return false
	}
	signature := fn.Signature()
	if signature.Params().Len() != 2 || signature.Results().Len() != 1 {
		return false
	}
	_, pointer := signature.Params().At(1).Type().(*types.Pointer)
	return pointer && types.Identical(signature.Results().At(0).Type(), types.Universe.Lookup("error").Type())
}
