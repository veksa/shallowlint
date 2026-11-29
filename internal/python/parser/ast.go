// Package parser reads Python source into a syntax tree: the statements and expressions of Python 3.14, with the
// byte offset of every name. It keeps what a model of the code needs — names, attributes, calls, assignments,
// definitions, imports, annotations, the fields of f-strings — and drops literal values but strings.
package parser

// Node is any node of the tree; Pos is the byte offset where it starts.
type Node interface{ Pos() int }

// Expr is an expression.
type Expr interface {
	Node
	expr()
}

// Stmt is a statement.
type Stmt interface {
	Node
	stmt()
}

type at struct{ Offset int }

func (a at) Pos() int { return a.Offset }

// Expressions.

type (
	// Name is an identifier.
	Name struct {
		at
		ID string
	}
	// Attribute is `Value.Attr`; AttrPos is the offset of Attr.
	Attribute struct {
		at
		Value   Expr
		Attr    string
		AttrPos int
	}
	Call struct {
		at
		Func     Expr
		Args     []Expr // positional arguments, Starred for *args
		Keywords []Keyword
	}
	Subscript struct {
		at
		Value Expr
		Index Expr // a Tuple for `a[x, y]`, a Slice for `a[1:2]`
	}
	Slice struct {
		at
		Lower, Upper, Step Expr
	}
	Starred struct {
		at
		Value Expr
	}
	// DoubleStarred is `**x` in a dict display.
	DoubleStarred struct {
		at
		Value Expr
	}
	// Constant is a number, True, False, None or `...`.
	Constant struct {
		at
		Kind string // "number", "True", "False", "None", "..."
	}
	// Str is one string literal or several adjacent ones. Value is the text between the quotes when the string has
	// one part, no escapes and no fields; Fields are the expressions of f-string and t-string replacement fields.
	Str struct {
		at
		Value string
		// Plain: Value is the string's exact text, which starts at ValuePos.
		Plain    bool
		ValuePos int
		Bytes    bool
		Fields   []Expr
	}
	BoolOp struct {
		at
		Values []Expr
	}
	BinOp struct {
		at
		Left  Expr
		Op    string
		Right Expr
	}
	UnaryOp struct {
		at
		Op      string
		Operand Expr
	}
	Compare struct {
		at
		Left        Expr
		Comparators []Expr
	}
	// NamedExpr is `Target := Value`.
	NamedExpr struct {
		at
		Target *Name
		Value  Expr
	}
	Lambda struct {
		at
		Params *Params
		Body   Expr
	}
	IfExp struct {
		at
		Test, Body, Else Expr
	}
	Dict struct {
		at
		Keys   []Expr // nil for a `**x` entry, whose value is a DoubleStarred
		Values []Expr
	}
	Set struct {
		at
		Elts []Expr
	}
	List struct {
		at
		Elts []Expr
	}
	Tuple struct {
		at
		Elts []Expr
	}
	// Comp is a list, set or dict comprehension, or a generator expression; Kind is "list", "set", "dict" or "gen".
	Comp struct {
		at
		Kind       string
		Elt        Expr
		Value      Expr // the value of a dict comprehension
		Generators []Comprehension
	}
	Await struct {
		at
		Value Expr
	}
	Yield struct {
		at
		Value Expr
		From  bool
	}
)

// Keyword is `Arg=Value` in a call, or `**Value` when Arg is "".
type Keyword struct {
	Arg    string
	ArgPos int
	Value  Expr
}

// Comprehension is one `for Target in Iter if Ifs...` clause.
type Comprehension struct {
	Target Expr
	Iter   Expr
	Ifs    []Expr
	Async  bool
}

// Params are a function's or a lambda's parameters, in order.
type Params struct {
	List []*Param
}

// Param is one parameter: Kind is "" for a plain one, "*" for *args, "**" for **kwargs.
type Param struct {
	Name       string
	NamePos    int
	Kind       string
	Annotation Expr
	Default    Expr
	// KeywordOnly: after `*` or `*args`; PositionalOnly: before `/`.
	KeywordOnly, PositionalOnly bool
}

func (*Name) expr()          {}
func (*Attribute) expr()     {}
func (*Call) expr()          {}
func (*Subscript) expr()     {}
func (*Slice) expr()         {}
func (*Starred) expr()       {}
func (*DoubleStarred) expr() {}
func (*Constant) expr()      {}
func (*Str) expr()           {}
func (*BoolOp) expr()        {}
func (*BinOp) expr()         {}
func (*UnaryOp) expr()       {}
func (*Compare) expr()       {}
func (*NamedExpr) expr()     {}
func (*Lambda) expr()        {}
func (*IfExp) expr()         {}
func (*Dict) expr()          {}
func (*Set) expr()           {}
func (*List) expr()          {}
func (*Tuple) expr()         {}
func (*Comp) expr()          {}
func (*Await) expr()         {}
func (*Yield) expr()         {}

// Statements.

type (
	FunctionDef struct {
		at
		Name       string
		NamePos    int
		Decorators []Expr
		TypeParams []*TypeParam
		Params     *Params
		Returns    Expr
		Body       []Stmt
		Async      bool
	}
	ClassDef struct {
		at
		Name       string
		NamePos    int
		Decorators []Expr
		TypeParams []*TypeParam
		Bases      []Expr
		Keywords   []Keyword
		Body       []Stmt
	}
	Return struct {
		at
		Value Expr
	}
	Delete struct {
		at
		Targets []Expr
	}
	// Assign is `Targets[0] = Targets[1] = ... = Value`.
	Assign struct {
		at
		Targets []Expr
		Value   Expr
	}
	AugAssign struct {
		at
		Target Expr
		Op     string
		Value  Expr
	}
	AnnAssign struct {
		at
		Target     Expr
		Annotation Expr
		Value      Expr
	}
	TypeAlias struct {
		at
		Name       *Name
		TypeParams []*TypeParam
		Value      Expr
	}
	For struct {
		at
		Target Expr
		Iter   Expr
		Body   []Stmt
		Else   []Stmt
		Async  bool
	}
	While struct {
		at
		Test Expr
		Body []Stmt
		Else []Stmt
	}
	If struct {
		at
		Test Expr
		Body []Stmt
		Else []Stmt // an elif is an If alone in Else
	}
	With struct {
		at
		Items []WithItem
		Body  []Stmt
		Async bool
	}
	Match struct {
		at
		Subject Expr
		Cases   []MatchCase
	}
	Raise struct {
		at
		Exc, Cause Expr
	}
	Try struct {
		at
		Body     []Stmt
		Handlers []Handler
		Else     []Stmt
		Finally  []Stmt
	}
	Assert struct {
		at
		Test, Msg Expr
	}
	// Import is `import Names`; Lazy marks `lazy import` (Python 3.15), which loads the module on first use.
	Import struct {
		at
		Names []Alias
		Lazy  bool
	}
	// ImportFrom is `from Module import Names`; Level counts the leading dots, Names is one "*" alias for a star.
	ImportFrom struct {
		at
		Module    string
		ModulePos int
		Level     int
		Names     []Alias
		Lazy      bool
	}
	Global struct {
		at
		Names []string
	}
	Nonlocal struct {
		at
		Names []string
	}
	ExprStmt struct {
		at
		Value Expr
	}
	// Pass is pass, break or continue.
	Pass struct {
		at
		Word string
	}
)

// Alias is `Name as AsName` in an import; NamePos and AsPos are their offsets, AsName "" when there is no `as`.
type Alias struct {
	Name    string
	NamePos int
	AsName  string
	AsPos   int
}

type WithItem struct {
	Context Expr
	Target  Expr
}

type Handler struct {
	Type    Expr
	Name    string
	NamePos int
	Body    []Stmt
}

type MatchCase struct {
	Pattern *Pattern
	Guard   Expr
	Body    []Stmt
}

// Pattern is a match pattern, reduced to what it binds and what it reads.
type Pattern struct {
	// Kind is "value", "capture" (a bare name, or `_`), "sequence", "mapping", "class", "or", "as", "star".
	Kind string
	// Value is the expression of a value pattern, the class of a class pattern.
	Value Expr
	// Name and NamePos: the name a capture, star, as or mapping-rest pattern binds; "" for none.
	Name    string
	NamePos int
	// Patterns are the sub-patterns: elements, alternatives, the class's positional ones, the mapping's values.
	Patterns []*Pattern
	// Keys are the mapping pattern's keys.
	Keys []Expr
	// Keywords are the class pattern's `attr=pattern` ones.
	Keywords []PatternKeyword
}

type PatternKeyword struct {
	Attr    string
	AttrPos int
	Pattern *Pattern
}

// TypeParam is `T`, `T: bound`, `*Ts` or `**P` of a generic def, class or type alias.
type TypeParam struct {
	Name    string
	NamePos int
	Bound   Expr
	Default Expr
}

func (*FunctionDef) stmt() {}
func (*ClassDef) stmt()    {}
func (*Return) stmt()      {}
func (*Delete) stmt()      {}
func (*Assign) stmt()      {}
func (*AugAssign) stmt()   {}
func (*AnnAssign) stmt()   {}
func (*TypeAlias) stmt()   {}
func (*For) stmt()         {}
func (*While) stmt()       {}
func (*If) stmt()          {}
func (*With) stmt()        {}
func (*Match) stmt()       {}
func (*Raise) stmt()       {}
func (*Try) stmt()         {}
func (*Assert) stmt()      {}
func (*Import) stmt()      {}
func (*ImportFrom) stmt()  {}
func (*Global) stmt()      {}
func (*Nonlocal) stmt()    {}
func (*ExprStmt) stmt()    {}
func (*Pass) stmt()        {}

// Module is a parsed file.
type Module struct {
	Body []Stmt
}
