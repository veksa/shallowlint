package golang

import (
	"go/ast"
	"go/token"
	"go/types"
	"slices"
)

// An address (`&x`) changes nothing by itself: x changes where someone writes through the pointer. Where the pointer
// goes tells who may. A call it is passed to (`json.Unmarshal(data, &x)`) and whoever gets it as an untyped target
// (`map[string]any{"name": &x}`) write through it out of sight; a local variable that holds it is followed through the
// function. A pointer that is returned, kept in a field or compared is only another name for x: what is written
// through it is a write where it is written.

// pointers is what a function does with the pointers its local variables hold.
type pointers struct {
	// written: something is assigned through the variable — `*p = v`, `p.count++`, `*one.into = v`.
	written map[*types.Var]bool
	// passed: the variable itself is an argument of a call.
	passed map[*types.Var]bool
}

// collectPointers notes what a function's body does through its local variables and parameters.
func (w *walker) collectPointers(body *ast.BlockStmt) {
	if body == nil {
		return
	}
	if w.pointers.written == nil {
		w.pointers = pointers{written: map[*types.Var]bool{}, passed: map[*types.Var]bool{}}
	}
	write := func(expr ast.Expr) {
		if v, path := w.chain(expr); v != nil && !w.byValue(path) {
			w.pointers.written[v] = true
		}
	}
	// ranged are the value variables of ranges over a local variable: a write through an element is one through what
	// the list holds.
	var ranged [][2]*types.Var
	ast.Inspect(body, func(n ast.Node) bool {
		switch node := n.(type) {
		case *ast.AssignStmt:
			for _, lhs := range node.Lhs {
				write(lhs)
			}
		case *ast.IncDecStmt:
			write(node.X)
		case *ast.RangeStmt:
			if node.Tok == token.ASSIGN {
				write(node.Key)
				write(node.Value)
			}
			if value, list := w.local(node.Value), w.local(node.X); value != nil && list != nil {
				ranged = append(ranged, [2]*types.Var{value, list})
			}
		case *ast.CallExpr:
			if w.isType(node.Fun) {
				break
			}
			if w.isBuiltin(node.Fun, "delete", "clear", "copy") && len(node.Args) > 0 {
				write(node.Args[0])
			}
			if w.isBuiltin(node.Fun) {
				break
			}
			for _, arg := range node.Args {
				if v := w.local(arg); v != nil {
					w.pointers.passed[v] = true
				}
				if address, ok := unparen(arg).(*ast.UnaryExpr); ok && address.Op == token.AND {
					write(address.X)
				}
			}
		}
		return true
	})
	for changed := true; changed; {
		changed = false
		for _, pair := range ranged {
			if w.pointers.written[pair[0]] && !w.pointers.written[pair[1]] {
				w.pointers.written[pair[1]] = true
				changed = true
			}
		}
	}
}

// local is the function's variable or parameter an expression names, or nil.
func (w *walker) local(expr ast.Expr) *types.Var {
	if expr == nil {
		return nil
	}
	id, ok := unparen(expr).(*ast.Ident)
	if !ok {
		return nil
	}
	v, ok := w.e.info.ObjectOf(id).(*types.Var)
	if !ok || v.IsField() || v.Pkg() == nil || v.Parent() == v.Pkg().Scope() {
		return nil
	}
	return v
}

// changedThrough tells whether the address expression `level` steps above the identifier being read goes where its
// variable is written through it.
func (w *walker) changedThrough(level int) bool {
	value, _ := w.above(level).(ast.Expr)
	// held: the pointer is a part of a composite literal. targets: of a list or a table of pointers to plain values,
	// which is one of places to write to, as a scan's or a decoder's.
	held, targets := false, false
	keeps := func(name ast.Expr) bool {
		v := w.local(name)
		return v != nil && (w.pointers.written[v] || !held && w.pointers.passed[v])
	}
	for level++; ; level++ {
		switch user := w.above(level).(type) {
		case *ast.ParenExpr:
			value = user
		case *ast.KeyValueExpr:
			value = user
		case *ast.UnaryExpr:
			if user.Op != token.AND {
				return false
			}
			value = user
		case *ast.CompositeLit:
			element := w.elementOf(level, value)
			if isUntyped(element) {
				return true
			}
			_, fields := typeUnder(w.literalType(level)).(*types.Struct)
			pointer, _ := typeUnder(element).(*types.Pointer)
			if pointer != nil && !fields {
				_, record := pointer.Elem().Underlying().(*types.Struct)
				targets = targets || !record
			}
			held, value = true, user
		case *ast.CallExpr:
			switch {
			case user.Fun == value:
				return false
			case w.isType(user.Fun):
				// A conversion hands the pointer on.
				value = user
			case w.isBuiltin(user.Fun, "append"):
				list, _ := typeUnder(w.typeOf(user.Args[0])).(*types.Slice)
				if list != nil && isUntyped(list.Elem()) {
					return true
				}
				held, value = true, user
			case w.isBuiltin(user.Fun):
				return false
			default:
				// An optional value in a record (`Job{Lang: &o.Lang}`) is read by who gets the record.
				return !held || targets
			}
		case *ast.AssignStmt:
			i := slices.Index(user.Rhs, value)
			return i >= 0 && len(user.Lhs) == len(user.Rhs) && keeps(user.Lhs[i])
		case *ast.ValueSpec:
			i := slices.Index(user.Values, value)
			return i >= 0 && len(user.Names) == len(user.Values) && keeps(user.Names[i])
		case *ast.RangeStmt:
			// The elements are read one by one: each is the pointer itself, or a record that holds it.
			v := w.local(user.Value)
			return user.X == value && v != nil && (w.pointers.written[v] || w.pointers.passed[v])
		default:
			return false
		}
	}
}

// isUntyped: a value of any type may stand there, so a pointer there is a target whoever reads it writes to.
func isUntyped(t types.Type) bool {
	if _, parameter := t.(*types.TypeParam); parameter || t == nil {
		return false
	}
	empty, ok := t.Underlying().(*types.Interface)
	return ok && empty.Empty()
}

// elementOf is the type a composite literal, `level` steps above the identifier, gives one of its elements: of the
// list or the map, or of the field it fills in; nil when it is not known.
func (w *walker) elementOf(level int, element ast.Expr) types.Type {
	literal := w.above(level).(*ast.CompositeLit)
	switch t := typeUnder(w.literalType(level)).(type) {
	case *types.Slice:
		return t.Elem()
	case *types.Array:
		return t.Elem()
	case *types.Map:
		return t.Elem()
	case *types.Struct:
		if pair, ok := element.(*ast.KeyValueExpr); ok {
			name, _ := pair.Key.(*ast.Ident)
			for field := range t.Fields() {
				if name != nil && field.Name() == name.Name {
					return field.Type()
				}
			}
			return nil
		}
		if i := slices.Index(literal.Elts, element); i >= 0 && i < t.NumFields() {
			return t.Field(i).Type()
		}
	}
	return nil
}

// literalType is the type of the composite literal `level` steps above the identifier; one that leaves its type out
// has the type of an element of the literal around it.
func (w *walker) literalType(level int) types.Type {
	literal := w.above(level).(*ast.CompositeLit)
	if literal.Type != nil {
		return w.typeNamed(literal.Type)
	}
	element := ast.Expr(literal)
	level++
	if pair, ok := w.above(level).(*ast.KeyValueExpr); ok {
		if pair.Key == element {
			return nil
		}
		element = pair
		level++
	}
	if _, ok := w.above(level).(*ast.CompositeLit); !ok {
		return nil
	}
	t := w.elementOf(level, element)
	if pointer, ok := typeUnder(t).(*types.Pointer); ok {
		return pointer.Elem()
	}
	return t
}

// typeNamed is the type a type expression names, as far as an element's type needs: nil when it is not known.
func (w *walker) typeNamed(expr ast.Expr) types.Type {
	switch t := expr.(type) {
	case *ast.ParenExpr:
		return w.typeNamed(t.X)
	case *ast.Ident:
		if name, ok := w.e.info.Uses[t].(*types.TypeName); ok {
			return name.Type()
		}
	case *ast.SelectorExpr:
		return w.typeNamed(t.Sel)
	case *ast.IndexExpr:
		return w.typeNamed(t.X)
	case *ast.IndexListExpr:
		return w.typeNamed(t.X)
	case *ast.StarExpr:
		if inner := w.typeNamed(t.X); inner != nil {
			return types.NewPointer(inner)
		}
	case *ast.ArrayType:
		if element := w.typeNamed(t.Elt); element != nil {
			return types.NewSlice(element)
		}
	case *ast.MapType:
		if element := w.typeNamed(t.Value); element != nil {
			return types.NewMap(types.Typ[types.String], element)
		}
	case *ast.InterfaceType:
		if t.Methods == nil || len(t.Methods.List) == 0 {
			return types.Universe.Lookup("any").Type()
		}
	case *ast.StructType:
		// Code being written may name a field twice, which a struct type refuses.
		var fields []*types.Var
		seen := map[string]bool{}
		for _, field := range t.Fields.List {
			fieldType := w.typeNamed(field.Type)
			if fieldType == nil {
				fieldType = types.Typ[types.Invalid]
			}
			names := field.Names
			if len(names) == 0 {
				if name := embeddedName(field.Type); name != nil {
					names = []*ast.Ident{name}
				}
			}
			for _, name := range names {
				if !seen[name.Name] {
					seen[name.Name] = true
					fields = append(fields, types.NewField(name.Pos(), nil, name.Name, fieldType, false))
				}
			}
		}
		return types.NewStruct(fields, nil)
	}
	return nil
}
