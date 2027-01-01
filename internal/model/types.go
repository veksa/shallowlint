// Package model holds the model the rules read: modules, the items they declare, who refers to which item and how,
// and the imports between modules. It is plain data; its JSON form is what `shallowlint model --json` prints and what
// the frontends write.
package model

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"unicode"
)

// DeclKey is `file:offset`, the offset in UTF-16 code units of the declaration's name.
type DeclKey = string

// Platform is a React Native platform (`ios`, `android`, `web`), or "" for code that is not platform-specific;
// "" is written as null.
type Platform string

func (p Platform) MarshalJSON() ([]byte, error) {
	if p == "" {
		return []byte("null"), nil
	}
	return json.Marshal(string(p))
}

func (p *Platform) UnmarshalJSON(data []byte) error {
	if string(data) == "null" {
		*p = ""
		return nil
	}
	var s string
	if err := json.Unmarshal(data, &s); err != nil {
		return err
	}
	*p = Platform(s)
	return nil
}

// Key is the platform as a pass is named: the platform, or `-` for a project without platforms.
func (p Platform) Key() string {
	if p == "" {
		return "-"
	}
	return string(p)
}

// Module is a folder or a file without its extension and platform suffix; its parent is the folder above, up to the
// project's folder.
type Module struct {
	ID     string   `json:"id"`
	Parent *string  `json:"parent"`
	Files  []string `json:"files"`
	// Project is the config of the project the module belongs to.
	Project string `json:"project"`
}

type Item struct {
	Key    DeclKey `json:"key"`
	Name   string  `json:"name"`
	Kind   string  `json:"kind"`
	Module string  `json:"module"`
	File   string  `json:"file"`
	Line   int     `json:"line"`
	Column int     `json:"column"`
	// Parent is the enclosing item: a field's class, a member's interface.
	Parent     *DeclKey `json:"parent"`
	Exported   bool     `json:"exported"`
	Visibility string   `json:"visibility"`
	Static     bool     `json:"static"`
	Readonly   bool     `json:"readonly"`
	Decorators []string `json:"decorators"`
	// ForwardsTo is, for a forwarder, the item it calls on with its own parameters.
	ForwardsTo       *DeclKey `json:"forwardsTo"`
	ConstructorLogic bool     `json:"constructorLogic"`
	Constant         bool     `json:"constant"`
	Extends          *string  `json:"extends"`
	// Abstract is a class or a class member declared `abstract`.
	Abstract bool `json:"abstract,omitempty"`
	// DataShape is a type that only carries data, as its language declares it: a Kotlin data or value class, or a
	// class with a persistence or serialization annotation, a Python dataclass, NamedTuple or TypedDict. TypeScript
	// reads none.
	DataShape bool `json:"dataShape,omitempty"`
	// Supertypes are the types a type declares it extends, implements or conforms to, as its source names them and
	// without type arguments: TypeScript `extends` and `implements`, Kotlin and Swift supertype lists, Python bases,
	// Go embedded types, the traits a Rust type implements and a trait's supertraits.
	Supertypes []string `json:"supertypes,omitempty"`
	// Implements is a member used through another type: it overrides or implements a member of a supertype, or,
	// in TypeScript, which checks types by shape, a type its class's instances or constructor are handed to has a
	// member of its name, or one with no name that a function takes its type's values for (`isOpen(state)`, where
	// isOpen takes `{open: boolean}`). Kotlin and Swift read `override`, Rust a trait impl's functions, Go a method an
	// interface of the program or its dependencies has, TypeScript the checker's supertypes and the expected types of
	// the places values go; Python reads none.
	Implements bool `json:"implements,omitempty"`
	// Message is a message factory: a value built by a call that can be called and has a `type` or a `match` —
	// an action creator of typescript-fsa, Redux Toolkit or NgRx. TypeScript only.
	Message bool `json:"message,omitempty"`
	// Options are what a caller of a function or a method may leave out; TypeScript only.
	Options []Option `json:"options,omitempty"`
	// Numbered is, for a Go constant that takes its value from `iota`, the line its group starts on: with a constant
	// between the two gone, it has another value.
	Numbered int `json:"numbered,omitempty"`
	// Set names the closed set the item is a value of, one that is whole or not there: for a Go constant, the type of
	// its package it is a value of (`Off State = "off"`, `Low Level = iota`); for a Python name, the line of the
	// unpacking that declares it with others (`RED, GREEN = range(2)`).
	Set string `json:"set,omitempty"`
	// Beside is, for a name a pattern declares after its first one (`export const {add, remove} = slice.actions`), that
	// first one: the references of the value they are taken from are the first one's, and stand for each of them.
	Beside DeclKey `json:"beside,omitempty"`
}

// Option is what a caller may leave out: a parameter, or a member of the object a parameter takes.
type Option struct {
	Name string `json:"name"`
	// Index is the parameter's place among the parameters, from 0.
	Index int `json:"index"`
	// Object: the option is a member of the parameter's object.
	Object bool `json:"object,omitempty"`
	// Type is the type that declares the member; "" when the object's type is written in place or is not known.
	Type DeclKey `json:"type,omitempty"`
}

type Reference struct {
	Target      DeclKey    `json:"target"`
	From        *DeclKey   `json:"from"`
	Module      string     `json:"module"`
	File        string     `json:"file"`
	Line        int        `json:"line"`
	Column      int        `json:"column"`
	Access      string     `json:"access"`
	InFunction  bool       `json:"inFunction"`
	InDecorator bool       `json:"inDecorator"`
	OnLocal     bool       `json:"onLocal"`
	JSX         bool       `json:"jsx"`
	HandedOver  bool       `json:"handedOver"`
	Platforms   []Platform `json:"platforms"`
	// Owned: the access lands on a value the function owns outright — one it built itself (a Go composite
	// literal) or holds by value (a Go struct's copy, a Rust binding or parameter that is not a reference). Changing
	// it is building the value, whatever its type. TypeScript sets none: a local there may alias anyone's object.
	Owned bool `json:"owned,omitempty"`
	// Subclass: the access comes from a subclass of the class that declares the field, as Kotlin's `protected`
	// allows; a Python subclass reaching an inherited field.
	Subclass bool `json:"subclass,omitempty"`
	// Argument is the name of the function the referring expression is passed to (`ofType` in `ofType(add)`, `case` in
	// `builder.case(add, …)`); TypeScript only, "" elsewhere.
	Argument string `json:"argument,omitempty"`
	// Member is the member read off the referring expression (`match` in `add.match(action)`); TypeScript only.
	Member string `json:"member,omitempty"`
	// Passed: the referring expression, a name or a member access, is handed on — an argument, an array element, an
	// object value, a spread; TypeScript only.
	Passed bool `json:"passed,omitempty"`
	// Valued: a write whose value is read too (`next = this.count++`, `this.ready ??= open()`); TypeScript only.
	Valued bool `json:"valued,omitempty"`
	// Draft: a write that lies under an immer draft, as a reducer's change of its state does; TypeScript only.
	Draft bool `json:"draft,omitempty"`
	// Default: the reference is all of an `export default name`, which uses the item for nothing; TypeScript only.
	Default bool `json:"default,omitempty"`
	// Arguments is how many arguments a call passes, or -1 when a spread or a template hides it; a JSX element passes
	// one, the props of its component. TypeScript only.
	Arguments int `json:"arguments,omitempty"`
	// Given is what the call gives each parameter, nothing past the last argument that tells. TypeScript only.
	Given []Given `json:"given,omitempty"`
	// Test: the access is test code inside a file that is not a test — a Rust `#[cfg(test)]` module. A test file's
	// references need no mark: the file is in the model's Tests.
	Test bool `json:"test,omitempty"`
}

// Given is what an argument sets: an object written at the call, or the props of an element.
type Given struct {
	Names []string `json:"names,omitempty"`
	// Untold: the argument does not tell.
	Untold bool `json:"untold,omitempty"`
}

type ImportEdge struct {
	From string `json:"from"`
	// To is a module id, or `package:<name>` for a package outside the repository.
	To       string `json:"to"`
	Kind     string `json:"kind"`
	Reexport bool   `json:"reexport"`
	// Reexports are the names of To's exports a TypeScript re-export hands on, as To exports them; none with Reexport
	// set is all of them (`export *`, a namespace, or a language that does not say).
	Reexports []string `json:"reexports,omitempty"`
	Specifier string   `json:"specifier"`
	// Own: the specifier is a name the repository gives itself — a path alias, an ambient module it declares.
	Own       bool       `json:"own,omitempty"`
	File      string     `json:"file"`
	Line      int        `json:"line"`
	Platforms []Platform `json:"platforms"`
}

// LeftOutUse is an item that a file left out of the model uses, or a module it imports.
type LeftOutUse struct {
	// Module is the one the file is a part of; empty for a file of none, as a program run by itself is.
	Module string `json:"module,omitempty"`
	// From is the key of the type a method of the file belongs to, when the type is not generated: the use is that
	// type's, not the module's.
	From   string `json:"from,omitempty"`
	Target string `json:"target,omitempty"`
	Import string `json:"import,omitempty"`
}

type ProjectSummary struct {
	Config    string     `json:"config"`
	Dir       string     `json:"dir"`
	Package   *string    `json:"package"`
	Presets   []string   `json:"presets"`
	Platforms []Platform `json:"platforms"`
	Files     int        `json:"files"`
	// Language is the project's language when a frontend other than TypeScript's read it: "kotlin", "swift", "rust",
	// "go", "python". Empty for TypeScript and JavaScript.
	Language string `json:"language,omitempty"`
}

type Model struct {
	Version    string           `json:"version"`
	Backend    string           `json:"backend"`
	Root       string           `json:"root"`
	Projects   []ProjectSummary `json:"projects"`
	Modules    []Module         `json:"modules"`
	Items      []Item           `json:"items"`
	References []Reference      `json:"references"`
	Imports    []ImportEdge     `json:"imports"`
	// Generated lists files left out as generated, with the reason, in order.
	Generated Ordered `json:"generated"`
	// LeftOutUses are what files left out of the model use of the repository's code: generated ones, and those a
	// package's build has no place for. No rule judges such a file, and its uses say nothing about the shape of the
	// code; but what one uses is in use while the file's module is loaded, or always when it has none.
	LeftOutUses []LeftOutUse `json:"leftOutUses,omitempty"`
	// Tests are the files of other languages' tests, by their language's rules (a Go `_test.go`, a Kotlin test
	// source set, a Swift test target, a Python file that imports pytest): read so that the rules can tell code only
	// tests use, never counted as callers. TypeScript tests are told by their path.
	Tests []string `json:"tests,omitempty"`
	// Scripts are the files whose top-level code does something by itself when they are run, and not only declares
	// names, tests left out: one that nothing imports is a program run by its path. Python reads them: a call of
	// library code (`print(total)`) is in no reference.
	Scripts []string `json:"scripts,omitempty"`
	// UnresolvedImports are imports no platform could resolve, as `file: specifier`.
	UnresolvedImports []string `json:"unresolvedImports"`
	// UnresolvedNames are names read in calls and accesses that could not be resolved, as `file: name`: a Kotlin call
	// on a value whose type is off the classpath, a TypeScript read off `any`, a name a Go template uses. A member of
	// that name may be the one called.
	UnresolvedNames []string `json:"unresolvedNames,omitempty"`
	// QuotedNames are the members' names TypeScript code writes as strings where a property's name may stand
	// (`state['total']`, `pick(state, 'total')`, a list of keys): a member of that name may be the one read. The props
	// `cloneElement(child, {active: true})` gives an element of whatever component are among them.
	QuotedNames []string `json:"quotedNames,omitempty"`
	// Shapes are the object types with no name — written in place as a parameter's type, inside another type, or declared
	// in a function — that TypeScript code takes a value for where nothing says whose it is
	// (`useSelector((state: {open: boolean}) => state.open)`), by their members: a value of any type with the same
	// members may be the one read.
	Shapes [][]string `json:"shapes,omitempty"`
	// Checked are the string literals the TypeScript compiler looks up in a list of strings where they are written.
	Checked     []TextAt `json:"checked,omitempty"`
	Diagnostics []string `json:"diagnostics"`
	// Unparsed are the source files with a syntax error. The model has only what their parser recovered, so no rule
	// reports anything in them, and a name written in one counts as used.
	Unparsed []Unparsed `json:"unparsed,omitempty"`
	// Entries is what reaches the code from outside it, read from file names and manifests; nil when not read.
	Entries *Entries `json:"entries,omitempty"`
	Scanned
	// PackageRoots are the repository's package.json folders and the ones each depends on; nil when not read.
	PackageRoots []PackageRoot `json:"packageRoots,omitempty"`
	// Manifests names more packages the code may import; nil when not read.
	Manifests *Manifests `json:"manifests,omitempty"`
	// Docs are the Markdown documents; nil when not read.
	Docs []Doc `json:"docs,omitempty"`
}

// Unparsed is a source file with a syntax error: the first one in it.
type Unparsed struct {
	File    string `json:"file"`
	Line    int    `json:"line"`
	Column  int    `json:"column"`
	Message string `json:"message"`
	// Language is the file's, as ProjectSummary has it: empty for TypeScript and JavaScript.
	Language string `json:"language,omitempty"`
	// Names are the words of the file: a parser that recovers may still have lost the code that uses them.
	Names []string `json:"names,omitempty"`
}

// NewUnparsed is a file of this text with a syntax error at this place.
func NewUnparsed(file, text string, line, column int, message string) Unparsed {
	names := strings.FieldsFunc(text, func(r rune) bool {
		return r != '_' && r != '$' && !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
	slices.Sort(names)
	return Unparsed{File: file, Line: line, Column: column, Message: message, Names: slices.Compact(names)}
}

func (u Unparsed) String() string {
	return fmt.Sprintf("%s:%d:%d does not parse, so nothing in it is checked: %s", u.File, u.Line, u.Column, u.Message)
}

// PackageRoot is a folder with a package.json: an npm package or project of its own. Code in two of them can be
// shared only when one depends on the other or both depend on a third.
type PackageRoot struct {
	// Dir is the folder, relative to the root ("" for the root).
	Dir string `json:"dir"`
	// Uses are the folders of the repository's own packages it depends on, as its package manager resolves them.
	Uses []string `json:"uses,omitempty"`
	// ForTests are those of Uses, by their names, that only a development dependency or an optional peer stands for: the package
	// may be installed without them.
	ForTests map[string]string `json:"forTests,omitempty"`
	// Declares are the packages its package.json names as a dependency of any kind.
	Declares []string `json:"declares,omitempty"`
	// Idle are the repository's own packages its package.json names and nothing in the folder uses.
	Idle []IdleDependency `json:"idle,omitempty"`
}

// IdleDependency is a dependency nothing uses, and the line of the package.json it is on.
type IdleDependency struct {
	Name string `json:"name"`
	Line int    `json:"line"`
}

// Manifests is what names the packages the code may import besides the repository's package.json files.
type Manifests struct {
	// Above are the packages that package.json files in the folders above the checked one declare, up to the git
	// repository's root: a check of one folder of a workspace still finds what the workspace's root installs.
	Above []string `json:"above,omitempty"`
	// ImportMaps are the folders with a Deno config: what is in them names its packages there.
	ImportMaps []string `json:"importMaps,omitempty"`
}

// Body is a function body the clone scan fingerprinted: where it is, how many tokens it has and the hash of its
// tokens with names renamed in order of first use and literals made one.
type Body struct {
	File string `json:"file"`
	// Name is the function's name, "" for a function with none.
	Name string `json:"name"`
	// Within is the top-level declaration a function with no name is in, "" when there is none.
	Within  string `json:"within,omitempty"`
	Line    int    `json:"line"`
	EndLine int    `json:"endLine"`
	Tokens  int    `json:"tokens"`
	Hash    string `json:"hash"`
	// Literals is two hexadecimal digits for each literal, in order: how many of them two copies do not share.
	Literals string `json:"literals,omitempty"`
}

// LongFunction is a function and how much code it has of its own: what is in the functions inside it is theirs.
type LongFunction struct {
	File string `json:"file"`
	// Name is the function's name, "" for a function with none; Within is then the top-level declaration it is in.
	Name   string `json:"name"`
	Within string `json:"within,omitempty"`
	Line   int    `json:"line"`
	// Lines are its own lines, from its header to its end.
	Lines int `json:"lines"`
	// Decisions are its own branches and loops: `if`, `for`, `catch`, `&&`, `? :`, not the cases of a `switch`.
	Decisions int `json:"decisions"`
}

// Twin is a function name two modules of one language both declare, among several names they share, and how alike
// the two bodies are once names are made one.
type Twin struct {
	Name string   `json:"name"`
	A    TwinSide `json:"a"`
	B    TwinSide `json:"b"`
	// Similarity is in percent: twice the longest run of tokens the bodies have in common, in order, over the tokens
	// of both.
	Similarity int `json:"similarity"`
	// Exact: the bodies are copies, as duplicate-code reads them.
	Exact bool `json:"exact,omitempty"`
}

// TwinSide is one function of a Twin.
type TwinSide struct {
	// Module is the module of the file, or the file itself when no frontend read it.
	Module string `json:"module"`
	File   string `json:"file"`
	Line   int    `json:"line"`
	Tokens int    `json:"tokens"`
}

// TextAt is a string literal on a line of a file.
type TextAt struct {
	File  string `json:"file"`
	Line  int    `json:"line"`
	Value string `json:"value"`
}

// StringUse is a string literal that names something — an event, a key, a file — as a constant's value or written
// inline.
type StringUse struct {
	// Value is the text between the quotes, as written.
	Value  string `json:"value"`
	Module string `json:"module"`
	File   string `json:"file"`
	Line   int    `json:"line"`
	Column int    `json:"column"`
	// Constant is the name of the constant the literal is the value of; "" for a literal written inline.
	Constant string `json:"constant,omitempty"`
	// Type is the type that lists the constant among others: the enum it is a member of, the named type of a Go constant.
	Type string `json:"type,omitempty"`
	// Typed: the literal is a member of a TypeScript union type, or of the list one is made of, so the compiler checks the value
	// where the type reaches.
	Typed bool `json:"typed,omitempty"`
	// Checked: the compiler looks the literal up in a list of strings where it is written, as it does for an argument of a union
	// type that a dependency declares.
	Checked bool `json:"checked,omitempty"`
}

// EnvRead is a read or a write of an environment variable, with what the code falls back to or compares it with right
// where it reads it.
type EnvRead struct {
	Key    string `json:"key"`
	Module string `json:"module"`
	File   string `json:"file"`
	Line   int    `json:"line"`
	Column int    `json:"column"`
	// Fallback is the value used when the variable is not set (`?? 'local'`, `.get(k, 'dev')`), as written; a
	// fallback that is not a literal is its first token in parentheses.
	Fallback    string `json:"fallback,omitempty"`
	HasFallback bool   `json:"hasFallback,omitempty"`
	// Compare is the literal the value is compared with (`=== 'production'`).
	Compare string `json:"compare,omitempty"`
	// Write: the code sets the variable.
	Write bool `json:"write,omitempty"`
}

// Entries are the ways into the code that no reference in it shows: files a tool or the platform starts, class names
// a manifest names, packages others import.
type Entries struct {
	// Files are source files the platform or a tool loads by itself: a package's main or bin, a router's pages, a
	// config, a script, a Rust binary, a Python `__main__`.
	Files []string `json:"files,omitempty"`
	// Names are type names a manifest, a plist, a storyboard or a module config names: the platform builds them.
	Names []string `json:"names,omitempty"`
	// Surface are the files a published package hands to its users (a non-private package's exports), kept alive
	// when the rules read the project as a library.
	Surface []string `json:"surface,omitempty"`
	// Libraries are the configs of the projects that read as libraries by their build files: a SwiftPM `.library`
	// product or a pod, a Gradle project that publishes, a Rust crate with a lib and no binary.
	Libraries []string `json:"libraries,omitempty"`
	// Loaded are the files a program loads by a name pattern it builds at run time: the suites an eval runner imports
	// from a folder it reads (`await import(file)` over the names ending in `.eval.ts`).
	Loaded []string `json:"loaded,omitempty"`
	// Members are member names a serialized file calls by name: a Unity event's handler, an animation event. One with
	// its type (`Build.Run`) is a static method a build starts by its full name, as Unity's `-executeMethod` does;
	// `Build.Run*` stands for those a script builds the name of.
	Members []string `json:"members,omitempty"`
	// Objects are what a command takes from a module it names by its import path, as `file#name`
	// (`uvicorn app.server:api`), or `file#` when it only loads the module. The file's other names are not used by it.
	Objects []string `json:"objects,omitempty"`
}

// Empty is the model of a repository with no TypeScript, before the frontends add theirs: every list there and
// empty, so it encodes as the TypeScript build's does.
func Empty(version, root string, diagnostics []string) *Model {
	if diagnostics == nil {
		diagnostics = []string{}
	}
	return &Model{
		Version: version, Root: root, Projects: []ProjectSummary{}, Modules: []Module{}, Items: []Item{},
		References: []Reference{}, Imports: []ImportEdge{}, Generated: Ordered{}, UnresolvedImports: []string{},
		Diagnostics: diagnostics,
	}
}

// Merge adds part's records after the model's own and keeps the modules in order by compare.
func (m *Model) Merge(part Model, compare func(a, b Module) int) {
	m.Projects = append(m.Projects, part.Projects...)
	m.Modules = append(m.Modules, part.Modules...)
	slices.SortStableFunc(m.Modules, compare)
	m.Items = append(m.Items, part.Items...)
	m.References = append(m.References, part.References...)
	m.Imports = append(m.Imports, part.Imports...)
	m.Generated = append(m.Generated, part.Generated...)
	m.LeftOutUses = append(m.LeftOutUses, part.LeftOutUses...)
	m.Tests = append(m.Tests, part.Tests...)
	m.Scripts = append(m.Scripts, part.Scripts...)
	m.UnresolvedImports = append(m.UnresolvedImports, part.UnresolvedImports...)
	m.UnresolvedNames = append(m.UnresolvedNames, part.UnresolvedNames...)
	m.Diagnostics = append(m.Diagnostics, part.Diagnostics...)
	m.Unparsed = append(m.Unparsed, part.Unparsed...)
}

// AddTests notes the files named as tests, beside the ones their language tells.
func (m *Model) AddTests(named func(file string) bool) {
	known := map[string]bool{}
	for _, file := range m.Tests {
		known[file] = true
	}
	for _, module := range m.Modules {
		for _, file := range module.Files {
			if !known[file] && named(file) {
				known[file] = true
				m.Tests = append(m.Tests, file)
			}
		}
	}
}

// Note adds a diagnostic.
func (m *Model) Note(diagnostic string) {
	m.Diagnostics = append(m.Diagnostics, diagnostic)
}

// ItemList is the items, in model order, as pointers into the model: for indexes that must not copy them.
func (m *Model) ItemList() []*Item {
	list := make([]*Item, len(m.Items))
	for i := range m.Items {
		list[i] = &m.Items[i]
	}
	return list
}

// ReferenceList is the references, in model order, as pointers into the model: for indexes that must not copy them.
func (m *Model) ReferenceList() []*Reference {
	list := make([]*Reference, len(m.References))
	for i := range m.References {
		list[i] = &m.References[i]
	}
	return list
}

// Share gives once each string the item has in common with many others, to put one copy in the place of them all.
func (i *Item) Share(once func(*string)) {
	once(&i.Module)
	once(&i.File)
}

// everyPlatform is the platforms of a reference that belongs to no single one, shared by all of them.
var everyPlatform = []Platform{""}

// Share is Item.Share for a reference, with the list of its platforms.
func (r *Reference) Share(once func(*string)) {
	once((*string)(&r.Target))
	if r.From != nil {
		once((*string)(r.From))
	}
	once(&r.Module)
	once(&r.File)
	once(&r.Access)
	if len(r.Platforms) == 1 && r.Platforms[0] == "" {
		r.Platforms = everyPlatform
	}
}

// Scanned is what the clone scan reads from the source files; each list is nil when it was not read.
type Scanned struct {
	// Bodies are the function bodies whose fingerprint another body shares.
	Bodies []Body `json:"bodies,omitempty"`
	// Long are the functions with many lines of their own.
	Long []LongFunction `json:"long,omitempty"`
	// Twins are the same-named functions of two modules that share several names, with how alike their bodies are.
	Twins []Twin `json:"twins,omitempty"`
	// Strings are the string literals whose value a constant declares and another file writes too.
	Strings []StringUse `json:"strings,omitempty"`
	// Envs are the reads and writes of environment variables with a literal key.
	Envs []EnvRead `json:"envs,omitempty"`
}

// Doc is a Markdown document of the repository.
type Doc struct {
	File string `json:"file"`
	// Characters and Bytes are how long it is, a line's end counted as one: a checkout on Windows writes two.
	Characters int `json:"characters"`
	Bytes      int `json:"bytes"`
	// Description is how long the `description` it opens with is: what an agent reads of a skill to choose it.
	Description int `json:"description,omitempty"`
	// Gone is what it points to that is not there.
	Gone []Gone `json:"gone,omitempty"`
	// Loose: nothing in the repository names it, nor the folder it is in.
	Loose bool `json:"loose,omitempty"`
}

// Gone is a thing a document points to and the repository has no more.
type Gone struct {
	// Kind is "file" for the path of a file git once had, "script" for one a package.json once had, "link", or "glob" for
	// one under `paths` in an agent's rule that matches no file.
	Kind string `json:"kind"`
	Name string `json:"name"`
	Line int    `json:"line"`
	// Now is where the only file of the same name is.
	Now string `json:"now,omitempty"`
}

// Pair is one entry of an Ordered object.
type Pair struct{ Key, Value string }

// Ordered is a JSON object of strings that keeps its key order, as a JavaScript object does.
type Ordered []Pair

func (o Ordered) MarshalJSON() ([]byte, error) {
	var b bytes.Buffer
	b.WriteByte('{')
	for i, pair := range o {
		if i > 0 {
			b.WriteByte(',')
		}
		b.Write(Quote(pair.Key))
		b.WriteByte(':')
		b.Write(Quote(pair.Value))
	}
	b.WriteByte('}')
	return b.Bytes(), nil
}

func (o *Ordered) UnmarshalJSON(data []byte) error {
	decoder := json.NewDecoder(bytes.NewReader(data))
	if _, err := decoder.Token(); err != nil {
		return err
	}
	*o = (*o)[:0]
	for decoder.More() {
		key, err := decoder.Token()
		if err != nil {
			return err
		}
		var value string
		if err := decoder.Decode(&value); err != nil {
			return err
		}
		*o = append(*o, Pair{key.(string), value})
	}
	return nil
}

// Quote writes a string as JSON.stringify does: no HTML escapes.
func Quote(s string) []byte {
	var b bytes.Buffer
	encoder := json.NewEncoder(&b)
	encoder.SetEscapeHTML(false)
	_ = encoder.Encode(s)
	return bytes.TrimRight(b.Bytes(), "\n")
}
