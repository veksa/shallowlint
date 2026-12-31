// Package syntax reads one file's facts from its syntax tree: which identifiers may name an item, how each one is
// used, which items the file declares and what it imports. Positions are offsets in UTF-16 code units.
package syntax

import "sort"

// Import kinds.
const (
	ImportValue      = "value"
	ImportType       = "type"
	ImportDynamic    = "dynamic"
	ImportRequire    = "require"
	ImportSideEffect = "side-effect"
)

type ImportFact struct {
	Specifier string `json:"specifier"`
	Kind      string `json:"kind"`
	// Reexport marks `export … from`.
	Reexport bool `json:"reexport"`
	// Reexports are the names, as the source module exports them, a re-export hands on (`a` of `export {a as b}`);
	// ReexportsAll marks `export *` and a re-exported namespace, which hand on all of them.
	Reexports    []string `json:"reexports,omitempty"`
	ReexportsAll bool     `json:"reexportsAll,omitempty"`
	// Names are the local names of value bindings: used only as types, the import is erased.
	Names []string `json:"names"`
	// Bindings are all local names the import binds.
	Bindings []string `json:"bindings"`
	// Position is the start of the specifier literal.
	Position int `json:"position"`
}

// Access kinds.
const (
	AccessRead   = "read"
	AccessWrite  = "write"
	AccessMutate = "mutate"
	AccessCall   = "call"
	AccessType   = "type"
)

// ModuleObject is the name of the reference an `import()` is: the module it loads, whose exports it does not name.
const ModuleObject = "import()"

type ReferenceFact struct {
	// Via is, for a mutate, the position of the mutating method's name (`set` in `x.store.set(k, v)`), or -1.
	Via        int  `json:"via"`
	OnLocal    bool `json:"onLocal"`
	JSX        bool `json:"jsx"`
	HandedOver bool `json:"handedOver"`
	// Argument is the name of the function the named expression is passed to (`ofType` in `ofType(add)`), "" when it
	// is not an argument.
	Argument string `json:"argument,omitempty"`
	// Member is the member read off the named expression (`match` in `add.match(a)`), "" when none.
	Member string `json:"member,omitempty"`
	// Passed: the named expression is handed on — an argument, an array element, an object value, a spread —
	// whether it is a name or a member access.
	Passed bool `json:"passed,omitempty"`
	// Valued: a write whose value is read too: `x++` inside an expression, `(x ??= y)`, `a = b.c = 1`.
	Valued bool `json:"valued,omitempty"`
	// Draft: a write that lies under an immer draft, as a reducer's change of its state does.
	Draft bool `json:"draft,omitempty"`
	// Default: the reference is all of an `export default name`: it says what the module exports and uses it for nothing.
	Default bool `json:"default,omitempty"`
	// Arguments is how many arguments a call passes, or -1 when a spread or a template hides it; 0 for other uses. A
	// JSX element passes one, the props.
	Arguments int `json:"arguments,omitempty"`
	// Given is what the call gives each parameter, nothing past the last argument that tells.
	Given    []GivenFact `json:"given,omitempty"`
	Position int         `json:"position"`
	Name     string      `json:"name"`
	Access   string      `json:"access"`
	// From is the position of the enclosing item, or -1 at module level.
	From        int  `json:"from"`
	InFunction  bool `json:"inFunction"`
	InDecorator bool `json:"inDecorator"`
}

type ItemFact struct {
	Position int    `json:"position"`
	Name     string `json:"name"`
	Kind     string `json:"kind"`
	// Parent is the position of the enclosing item, or -1.
	Parent     int      `json:"parent"`
	Exported   bool     `json:"exported"`
	Visibility string   `json:"visibility"`
	Static     bool     `json:"static"`
	Readonly   bool     `json:"readonly"`
	Decorators []string `json:"decorators"`
	// Forward is the position of the callee's name when the item only forwards its parameters, or -1.
	Forward          int     `json:"forward"`
	ConstructorLogic bool    `json:"constructorLogic"`
	Constant         bool    `json:"constant"`
	Extends          *string `json:"extends"`
	Abstract         bool    `json:"abstract,omitempty"`
	// Supertypes are the types a class or interface extends or implements, as written.
	Supertypes []string `json:"supertypes,omitempty"`
	// Options are what a caller of a function or a method with a body may leave out.
	Options []OptionFact `json:"options,omitempty"`
	// Beside is the position of the first name of the pattern that declares the item with others, 0 for that one itself.
	Beside int `json:"beside,omitempty"`
}

// GivenFact is what an argument sets: an object written at the call, or the props of an element.
type GivenFact struct {
	Names []string `json:"names,omitempty"`
	// Untold: the argument does not tell. It is a mark of its own, for the cache does not keep an empty list apart from
	// one that is not there.
	Untold bool `json:"untold,omitempty"`
}

// OptionFact is what a caller may leave out: a parameter, or a member of the object a parameter takes.
type OptionFact struct {
	Name string `json:"name"`
	// Index is the parameter's place among the parameters, from 0.
	Index int `json:"index"`
	// Object: the option is a member of the parameter's object.
	Object bool `json:"object,omitempty"`
	// Type is the type of the file that declares the member, by the position of its name; 0 when the object's type is
	// written in place or is not known.
	Type int `json:"type,omitempty"`
}

// SyntaxError is what the parser says about a place in a file.
type SyntaxError struct {
	Position int    `json:"position"`
	Message  string `json:"message"`
}

type FileFacts struct {
	Imports    []ImportFact    `json:"imports"`
	Items      []ItemFact      `json:"items"`
	References []ReferenceFact `json:"references"`
	// LineStarts are the UTF-16 offsets where each line starts.
	LineStarts   []int    `json:"lineStarts"`
	LocalExports []string `json:"localExports"`
	// Renamed are the names the module exports something under that is declared by another: `open` of
	// `export {openDialog as open}`, with or without a source.
	Renamed         []string `json:"renamed,omitempty"`
	GeneratedHeader bool     `json:"generatedHeader"`
	// SyntaxError is the first place the file does not parse at; nil when it does.
	SyntaxError *SyntaxError `json:"syntaxError,omitempty"`
	// ParseErrors are what the compiler refuses in a file that parses: `declare` where all is ambient already.
	ParseErrors []string `json:"parseErrors"`
	// Quoted are the names written as strings where a property's name may stand: `state['total']`, `pick(state, 'total')`,
	// a list of keys.
	Quoted []string `json:"quoted,omitempty"`
}

// Locate turns a position into a 1-based line and column.
func Locate(lineStarts []int, position int) (line, column int) {
	index := sort.Search(len(lineStarts), func(i int) bool { return lineStarts[i] > position }) - 1
	if index < 0 {
		index = 0
	}
	start := 0
	if index < len(lineStarts) {
		start = lineStarts[index]
	}
	return index + 1, position - start + 1
}
