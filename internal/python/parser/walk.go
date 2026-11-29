package parser

// Inspect calls f for node and, while f returns true, for every expression and statement under it, in source order.
func Inspect(node Node, f func(Node) bool) {
	if node == nil || !f(node) {
		return
	}
	switch n := node.(type) {
	case *Attribute:
		Inspect(n.Value, f)
	case *Call:
		Inspect(n.Func, f)
		exprs(n.Args, f)
		inspectKeywords(n.Keywords, f)
	case *Subscript:
		Inspect(n.Value, f)
		Inspect(n.Index, f)
	case *Slice:
		inspectExpr(n.Lower, f)
		inspectExpr(n.Upper, f)
		inspectExpr(n.Step, f)
	case *Starred:
		Inspect(n.Value, f)
	case *DoubleStarred:
		Inspect(n.Value, f)
	case *Str:
		exprs(n.Fields, f)
	case *BoolOp:
		exprs(n.Values, f)
	case *BinOp:
		Inspect(n.Left, f)
		Inspect(n.Right, f)
	case *UnaryOp:
		Inspect(n.Operand, f)
	case *Compare:
		Inspect(n.Left, f)
		exprs(n.Comparators, f)
	case *NamedExpr:
		Inspect(n.Target, f)
		Inspect(n.Value, f)
	case *Lambda:
		params(n.Params, f)
		Inspect(n.Body, f)
	case *IfExp:
		Inspect(n.Body, f)
		Inspect(n.Test, f)
		Inspect(n.Else, f)
	case *Dict:
		for i, value := range n.Values {
			inspectExpr(n.Keys[i], f)
			Inspect(value, f)
		}
	case *Set:
		exprs(n.Elts, f)
	case *List:
		exprs(n.Elts, f)
	case *Tuple:
		exprs(n.Elts, f)
	case *Comp:
		Inspect(n.Elt, f)
		inspectExpr(n.Value, f)
		for _, g := range n.Generators {
			Inspect(g.Target, f)
			Inspect(g.Iter, f)
			exprs(g.Ifs, f)
		}
	case *Await:
		Inspect(n.Value, f)
	case *Yield:
		inspectExpr(n.Value, f)

	case *FunctionDef:
		exprs(n.Decorators, f)
		typeParams(n.TypeParams, f)
		params(n.Params, f)
		inspectExpr(n.Returns, f)
		stmts(n.Body, f)
	case *ClassDef:
		exprs(n.Decorators, f)
		typeParams(n.TypeParams, f)
		exprs(n.Bases, f)
		inspectKeywords(n.Keywords, f)
		stmts(n.Body, f)
	case *Return:
		inspectExpr(n.Value, f)
	case *Delete:
		exprs(n.Targets, f)
	case *Assign:
		exprs(n.Targets, f)
		Inspect(n.Value, f)
	case *AugAssign:
		Inspect(n.Target, f)
		Inspect(n.Value, f)
	case *AnnAssign:
		Inspect(n.Target, f)
		Inspect(n.Annotation, f)
		inspectExpr(n.Value, f)
	case *TypeAlias:
		Inspect(n.Name, f)
		typeParams(n.TypeParams, f)
		Inspect(n.Value, f)
	case *For:
		Inspect(n.Target, f)
		Inspect(n.Iter, f)
		stmts(n.Body, f)
		stmts(n.Else, f)
	case *While:
		Inspect(n.Test, f)
		stmts(n.Body, f)
		stmts(n.Else, f)
	case *If:
		Inspect(n.Test, f)
		stmts(n.Body, f)
		stmts(n.Else, f)
	case *With:
		for _, item := range n.Items {
			Inspect(item.Context, f)
			inspectExpr(item.Target, f)
		}
		stmts(n.Body, f)
	case *Match:
		Inspect(n.Subject, f)
		for _, c := range n.Cases {
			pattern(c.Pattern, f)
			inspectExpr(c.Guard, f)
			stmts(c.Body, f)
		}
	case *Raise:
		inspectExpr(n.Exc, f)
		inspectExpr(n.Cause, f)
	case *Try:
		stmts(n.Body, f)
		for _, h := range n.Handlers {
			inspectExpr(h.Type, f)
			stmts(h.Body, f)
		}
		stmts(n.Else, f)
		stmts(n.Finally, f)
	case *Assert:
		Inspect(n.Test, f)
		inspectExpr(n.Msg, f)
	case *ExprStmt:
		Inspect(n.Value, f)
	}
}

// inspectExpr skips a nil expression, which is a nil interface only when it was never set.
func inspectExpr(e Expr, f func(Node) bool) {
	if e != nil {
		Inspect(e, f)
	}
}

func exprs(list []Expr, f func(Node) bool) {
	for _, e := range list {
		inspectExpr(e, f)
	}
}

func stmts(list []Stmt, f func(Node) bool) {
	for _, s := range list {
		Inspect(s, f)
	}
}

func inspectKeywords(list []Keyword, f func(Node) bool) {
	for _, k := range list {
		Inspect(k.Value, f)
	}
}

func params(p *Params, f func(Node) bool) {
	if p == nil {
		return
	}
	for _, param := range p.List {
		inspectExpr(param.Annotation, f)
		inspectExpr(param.Default, f)
	}
}

func typeParams(list []*TypeParam, f func(Node) bool) {
	for _, t := range list {
		inspectExpr(t.Bound, f)
		inspectExpr(t.Default, f)
	}
}

func pattern(p *Pattern, f func(Node) bool) {
	if p == nil {
		return
	}
	inspectExpr(p.Value, f)
	exprs(p.Keys, f)
	for _, sub := range p.Patterns {
		pattern(sub, f)
	}
	for _, k := range p.Keywords {
		pattern(k.Pattern, f)
	}
}
