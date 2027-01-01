// Package semantic answers what a name means, on the TypeScript 7 compiler: one program per project and platform,
// positions looked up in a per-file table of identifiers and string literals, then resolved by the checker. It ports
// src/semantic/strada; positions in and out are UTF-16 offsets, as the facts have them.
package semantic

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/microsoft/typescript-go/shim/ast"
	"github.com/microsoft/typescript-go/shim/bundled"
	"github.com/microsoft/typescript-go/shim/checker"
	"github.com/microsoft/typescript-go/shim/collections"
	"github.com/microsoft/typescript-go/shim/compiler"
	"github.com/microsoft/typescript-go/shim/core"
	"github.com/microsoft/typescript-go/shim/module"
	"github.com/microsoft/typescript-go/shim/scanner"
	"github.com/microsoft/typescript-go/shim/tsoptions"
	"github.com/microsoft/typescript-go/shim/tspath"
	"github.com/microsoft/typescript-go/shim/vfs"
	"github.com/microsoft/typescript-go/shim/vfs/cachedvfs"
	"github.com/microsoft/typescript-go/shim/vfs/osvfs"

	"github.com/veksa/shallowlint/internal/discover"
	"github.com/veksa/shallowlint/internal/installed"
)

// Name is the backend's name in the model.
var Name = "typescript " + core.Version()

// DeclKey names a declaration: the file relative to the root and the UTF-16 start of its name, "src/queue.ts:120".
type DeclKey = string

// ModuleTarget is where an import specifier leads: kind "file" (File set), "package" (Name set), "declaration",
// "asset" or "unresolved".
type ModuleTarget struct {
	Kind string `json:"kind"`
	File string `json:"file,omitempty"`
	Name string `json:"name,omitempty"`
	// Own marks a package's name the repository gives itself: a path alias, or an ambient module it declares.
	Own bool `json:"own,omitempty"`
}

// Import is a specifier written in a file and the UTF-16 start of its string literal.
type Import struct {
	Specifier string
	Position  int
}

var (
	declarationPattern = regexp.MustCompile(`\.d\.[cm]?ts$|\.d\.[^/]+\.ts$`)
	scriptExtension    = regexp.MustCompile(`(?i)^(?:[cm]?[jt]sx?|json)$`)
	moduleSyntax       = regexp.MustCompile(`(?m)^[ \t]*(?:import[ \t]*[\w{*"']|export\b)`)
	augmentation       = regexp.MustCompile(`\bdeclare\s+(?:global|module)\b`)
)

// DeclaresGlobals tells whether a file can declare names every program sees: a declaration file, a script, a
// declare global or declare module augmentation. text == nil is unknown: yes.
func DeclaresGlobals(file string, text *string) bool {
	return declarationPattern.MatchString(file) || text == nil || !moduleSyntax.MatchString(*text) || augmentation.MatchString(*text)
}

// isAsset: a specifier that ends in an extension the compiler does not load, ./logo.svg.
func isAsset(specifier string) bool {
	dot := strings.LastIndexByte(specifier, '.')
	if dot < 0 || dot == len(specifier)-1 {
		return false
	}
	for _, c := range specifier[dot+1:] {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9') {
			return false
		}
	}
	return !scriptExtension.MatchString(specifier[dot+1:])
}

// Workspace is one model build: what the programs of a repository share — parsed files, the disk.
type Workspace struct {
	root     string
	fs       vfs.FS
	globals  map[string]bool
	cwd      string
	extended *extendedCache

	mu          sync.Mutex
	sourceFiles map[ast.SourceFileParseOptions]*ast.SourceFile
	realpaths   map[string]*string
	units       map[string]*positions
}

// OpenWorkspace opens a workspace over root. globals: the files, relative to root, that may declare global names.
// texts: file texts already read, by path relative to root.
func OpenWorkspace(root string, packages []discover.PackageFolder, globals map[string]bool, texts map[string]string) *Workspace {
	// The compiler asks the disk with forward slashes (C:/repo/src/a.ts on Windows); the overlay and every lookup by
	// root + "/" + file must spell the root the same way.
	root = tspath.NormalizePath(root)
	cwd, _ := os.Getwd()
	fs := bundled.WrapFS(cachedvfs.From(newOverlay(osvfs.FS(), root, packages, texts)))
	return &Workspace{
		root:        root,
		fs:          fs,
		globals:     globals,
		cwd:         tspath.NormalizePath(cwd),
		extended:    &extendedCache{entries: map[tspath.Path]*tsoptions.ExtendedConfigCacheEntry{}},
		sourceFiles: map[ast.SourceFileParseOptions]*ast.SourceFile{},
		realpaths:   map[string]*string{},
		units:       map[string]*positions{},
	}
}

// Close lets go of everything the workspace holds.
func (w *Workspace) Close() {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.sourceFiles = nil
	w.realpaths = nil
	w.units = nil
}

type extendedCache struct {
	mu      sync.Mutex
	entries map[tspath.Path]*tsoptions.ExtendedConfigCacheEntry
}

func (c *extendedCache) GetExtendedConfig(fileName string, p tspath.Path, stack []tspath.Path, host tsoptions.ParseConfigHost) *tsoptions.ExtendedConfigCacheEntry {
	c.mu.Lock()
	entry, ok := c.entries[p]
	c.mu.Unlock()
	if ok {
		return entry
	}
	entry = tsoptions.ParseExtendedConfig(fileName, p, stack, host, c)
	c.mu.Lock()
	c.entries[p] = entry
	c.mu.Unlock()
	return entry
}

// host shares parsed source files between the programs of a workspace, as the language service's registry does.
type host struct {
	compiler.CompilerHost
	workspace *Workspace
}

func (h *host) GetSourceFile(opts ast.SourceFileParseOptions) *ast.SourceFile {
	w := h.workspace
	w.mu.Lock()
	shared, ok := w.sourceFiles[opts]
	w.mu.Unlock()
	if ok {
		return shared
	}
	file := h.CompilerHost.GetSourceFile(opts)
	if file != nil {
		w.mu.Lock()
		if existing, ok := w.sourceFiles[opts]; ok {
			file = existing
		} else {
			w.sourceFiles[opts] = file
		}
		w.mu.Unlock()
	}
	return file
}

// platformOptions: Metro resolves .ios.ts, then .native.ts, then .ts; the web build .web.ts, then .ts. TypeScript 7
// has no baseUrl: a "*" path from it stands in, tried before node_modules as baseUrl was.
func platformOptions(options *core.CompilerOptions, platform discover.Platform) *core.CompilerOptions {
	result := options.Clone()
	result.NoEmit = core.TSTrue
	result.SkipLibCheck = core.TSTrue
	result.Incremental = core.TSUnknown
	result.TsBuildInfoFile = ""
	result.Composite = core.TSUnknown
	if platform != "" {
		if platform == "web" {
			result.ModuleSuffixes = []string{".web", ""}
		} else {
			result.ModuleSuffixes = []string{"." + string(platform), ".native", ""}
		}
		conditions := slices.Clone(options.CustomConditions)
		if !slices.Contains(conditions, "react-native") {
			conditions = append(conditions, "react-native")
		}
		result.CustomConditions = conditions
	}
	if options.BaseUrl != "" {
		paths := &collections.OrderedMap[string, []string]{}
		if options.Paths != nil {
			for key, value := range options.Paths.Entries() {
				paths.Set(key, value)
			}
		}
		if !paths.Has("*") {
			paths.Set("*", []string{"./*"})
		}
		result.Paths = paths
		result.PathsBasePath = options.BaseUrl
	}
	return result
}

// OpenProject builds the program of a project on a platform. files: the files, relative to the root, that will be
// asked about; the program takes them and every program file that declares global names. required: what each of them
// takes by a `require(…)`. In a TypeScript file that is a call like any other to the compiler, which does not load the
// module by itself.
func (w *Workspace) OpenProject(project *discover.Project, platform discover.Platform, files []string, required map[string][]Import) *Project {
	options := platformOptions(project.Options(), platform)
	roots := make([]string, 0, len(files))
	seen := map[string]bool{}
	for _, file := range files {
		name := w.root + "/" + file
		if !seen[name] {
			seen[name] = true
			roots = append(roots, name)
		}
	}
	extra := project.Roots(w.root, func(file string) bool { return declarationPattern.MatchString(file) || w.globals[file] })
	for _, fileName := range extra {
		if !seen[fileName] {
			seen[fileName] = true
			roots = append(roots, fileName)
		}
	}
	p := w.open(project, options, roots, required)
	var missing []string
	for _, file := range files {
		for _, literal := range p.requires(file) {
			name := p.requiredFile(literal)
			if name != "" && !seen[name] && p.repositoryFile(name) != "" && p.program.GetSourceFile(name) == nil {
				seen[name] = true
				missing = append(missing, name)
			}
		}
	}
	if len(missing) == 0 {
		return p
	}
	p.Close()
	return w.open(project, options, append(roots, missing...), required)
}

// open builds the program of the roots, whole file names.
func (w *Workspace) open(project *discover.Project, options *core.CompilerOptions, roots []string, required map[string][]Import) *Project {
	config := project.Parsed.WithFileNames(roots)
	config.SetCompilerOptions(options)
	base := compiler.NewCompilerHost(w.cwd, w.fs, bundled.LibPath(), w.extended, nil, nil)
	h := &host{CompilerHost: base, workspace: w}
	program := compiler.NewProgram(compiler.ProgramOptions{Host: h, Config: config, UseSourceOfProjectReference: true})
	c, done := program.GetTypeChecker(context.Background())
	return &Project{
		workspace: w, program: program, checker: c, done: done, options: options, host: h, required: required,
		imports: map[string][]string{},
		holders: map[*checker.Type]bool{}, together: map[*ast.Node]*checker.Type{},
		takers: map[*checker.Type][]taker{}, unnamed: map[*checker.Type]bool{},
	}
}

// Project is the program of one project on one platform.
type Project struct {
	workspace *Workspace
	program   *compiler.Program
	checker   *checker.Checker
	done      func()
	options   *core.CompilerOptions
	host      *host
	resolver  *module.Resolver

	// required are the `require(…)` of the files asked about, imports the files already asked for imported.
	required map[string][]Import
	imports  map[string][]string

	lastFile  string
	lastTable map[int]*ast.Node

	// holders are the types already asked whether they hold a class or a module object, together the types of the
	// expressions where several values meet (typeOfAll).
	holders  map[*checker.Type]bool
	together map[*ast.Node]*checker.Type
	// takers are the functions already asked for takersOf, unnamed the types already asked whether they are inPlace.
	takers  map[*checker.Type][]taker
	unnamed map[*checker.Type]bool
}

// Close lets go of the program.
func (p *Project) Close() {
	if p.done != nil {
		p.done()
	}
	p.program, p.checker, p.done, p.resolver, p.lastTable, p.imports = nil, nil, nil, nil, nil, nil
	p.holders, p.together, p.takers, p.unnamed = nil, nil, nil, nil
}

func (p *Project) sourceFile(file string) *ast.SourceFile {
	return p.program.GetSourceFile(p.workspace.root + "/" + file)
}

// positions converts between UTF-8 byte offsets and UTF-16 offsets of one text.
type positions struct {
	// At the end of each non-ASCII rune: its byte offset and its UTF-16 offset.
	bytes, units []int
}

func newPositions(text string) *positions {
	p := &positions{}
	unit := 0
	for i, r := range text {
		size := utf8.RuneLen(r)
		if r < utf8.RuneSelf {
			unit++
			continue
		}
		if size < 0 {
			size = 1
		}
		if r > 0xFFFF {
			unit += 2
		} else {
			unit++
		}
		p.bytes = append(p.bytes, i+size)
		p.units = append(p.units, unit)
	}
	return p
}

func (p *positions) toUnits(b int) int {
	if len(p.bytes) == 0 {
		return b
	}
	i, found := slices.BinarySearch(p.bytes, b)
	if !found {
		i--
	}
	if i < 0 {
		return b
	}
	return b - p.bytes[i] + p.units[i]
}

func (w *Workspace) positionsOf(file *ast.SourceFile) *positions {
	name := file.FileName()
	w.mu.Lock()
	defer w.mu.Unlock()
	known, ok := w.units[name]
	if !ok {
		known = newPositions(file.Text())
		w.units[name] = known
	}
	return known
}

func (p *Project) table(file string) map[int]*ast.Node {
	if p.lastTable != nil && p.lastFile == file {
		return p.lastTable
	}
	sourceFile := p.sourceFile(file)
	if sourceFile == nil {
		return nil
	}
	units := p.workspace.positionsOf(sourceFile)
	table := map[int]*ast.Node{}
	var visit func(node *ast.Node) bool
	visit = func(node *ast.Node) bool {
		if node.Kind == ast.KindIdentifier || node.Kind == ast.KindPrivateIdentifier || ast.IsStringLiteralLike(node) {
			table[units.toUnits(scanner.GetTokenPosOfNode(node, sourceFile, false))] = node
		}
		node.ForEachChild(visit)
		return false
	}
	sourceFile.AsNode().ForEachChild(visit)
	p.lastFile, p.lastTable = file, table
	return table
}

// repositoryFile is the file relative to the root, or "" outside it or in node_modules.
func (p *Project) repositoryFile(fileName string) string {
	file := p.fileOf(fileName)
	if file == ".." || strings.HasPrefix(file, "../") {
		return ""
	}
	return file
}

// fileOf is the file relative to the root, which may lie beside it, or "" in node_modules and for the compiler's own.
func (p *Project) fileOf(fileName string) string {
	w := p.workspace
	w.mu.Lock()
	known, ok := w.realpaths[fileName]
	w.mu.Unlock()
	if ok {
		if known == nil {
			return ""
		}
		return *known
	}
	real, err := filepath.EvalSymlinks(fileName)
	if err != nil {
		real = fileName
	}
	relative := discover.RelativeTo(w.root, real)
	var result *string
	// The compiler's own lib files have no place on disk (`bundled:///libs/lib.es5.d.ts`).
	if filepath.IsAbs(fileName) && relative != "" && !filepath.IsAbs(relative) && !installed.Inside(relative) {
		result = &relative
	}
	w.mu.Lock()
	w.realpaths[fileName] = result
	w.mu.Unlock()
	if result == nil {
		return ""
	}
	return *result
}

func (p *Project) symbolAt(node *ast.Node) *ast.Symbol {
	parent := node.Parent
	if parent != nil && ast.IsShorthandPropertyAssignment(parent) && parent.Name() == node {
		return p.checker.GetShorthandAssignmentValueSymbol(parent)
	}
	if parent != nil && ast.IsBindingElement(parent) && parent.Parent != nil && ast.IsObjectBindingPattern(parent.Parent) {
		element := parent.AsBindingElement()
		key := element.PropertyName
		if key == nil && parent.Name() == node {
			key = node
		}
		if key == node && (node.Kind == ast.KindIdentifier || node.Kind == ast.KindPrivateIdentifier) {
			t := p.checker.GetTypeAtLocation(parent.Parent)
			if property := p.checker.GetPropertyOfType(t, node.Text()); property != nil {
				return property
			}
		}
	}
	// `require('./service').service`, `const {service} = require('./service')`: a TypeScript file's require is
	// untyped, so the name is looked up in the exports of the module the string points at.
	if parent != nil && ast.IsBindingElement(parent) && parent.Parent != nil && parent.Parent.Parent != nil &&
		ast.IsVariableDeclaration(parent.Parent.Parent) {
		element := parent.AsBindingElement()
		if key := element.PropertyName; key == node || (key == nil && parent.Name() == node) {
			if module := p.requiredModule(parent.Parent.Parent.Initializer()); module != nil {
				return p.checker.TryGetMemberInModuleExports(node.Text(), module)
			}
		}
	}
	symbol := p.checker.GetSymbolAtLocation(node)
	if symbol == nil && parent != nil && ast.IsPropertyAccessExpression(parent) && parent.Name() == node {
		if module := p.requiredModule(p.requiredBy(parent.Expression())); module != nil {
			return p.checker.TryGetMemberInModuleExports(node.Text(), module)
		}
	}
	return symbol
}

// requiredBy is the `require(…)` call a name stands for, `props` of `const props = require('./props')`, or the
// expression itself.
func (p *Project) requiredBy(expression *ast.Node) *ast.Node {
	if expression == nil || expression.Kind != ast.KindIdentifier {
		return expression
	}
	symbol := p.checker.GetSymbolAtLocation(expression)
	if symbol == nil || symbol.ValueDeclaration == nil || !ast.IsVariableDeclaration(symbol.ValueDeclaration) {
		return expression
	}
	declaration := symbol.ValueDeclaration
	if declaration.Name() == nil || declaration.Name().Kind != ast.KindIdentifier || declaration.Initializer() == nil {
		return expression
	}
	return declaration.Initializer()
}

// requiredModule is the module symbol of a `require('<literal>')` call, or nil.
func (p *Project) requiredModule(call *ast.Node) *ast.Symbol {
	for call != nil && ast.IsParenthesizedExpression(call) {
		call = call.Expression()
	}
	if call == nil || !ast.IsCallExpression(call) {
		return nil
	}
	callee := call.Expression()
	arguments := call.Arguments()
	if callee.Kind != ast.KindIdentifier || callee.Text() != "require" || len(arguments) != 1 ||
		!ast.IsStringLiteralLike(arguments[0]) {
		return nil
	}
	if module := p.checker.GetSymbolAtLocation(arguments[0]); module != nil && module.ValueDeclaration != nil &&
		ast.IsSourceFile(module.ValueDeclaration) {
		return module
	}
	if resolved := p.requiredFile(arguments[0]); resolved != "" {
		if target := p.program.GetSourceFile(resolved); target != nil {
			return target.Symbol
		}
	}
	return nil
}

// requiredFile is the file the string of a `require(…)` leads to, or "". A TypeScript file's require is not bound to a
// module: the string is resolved as an import would be.
func (p *Project) requiredFile(literal *ast.Node) string {
	containing := ast.GetSourceFileOfNode(literal)
	if containing == nil {
		return ""
	}
	return p.resolveModule(literal.Text(), containing.FileName(), p.program.GetModeForUsageLocation(containing, literal))
}

// requires are the strings of the `require(…)` calls in a file that was asked about.
func (p *Project) requires(file string) (literals []*ast.Node) {
	if len(p.required[file]) == 0 {
		return nil
	}
	table := p.table(file)
	for _, one := range p.required[file] {
		if node := table[one.Position]; node != nil && ast.IsStringLiteralLike(node) {
			literals = append(literals, node)
		}
	}
	return literals
}

// keyOf is the declaration a symbol leads to through its aliases. An import of a type and a value the file declares
// under the same name (`import type {Step}`, `const Step`) are one symbol to the checker, an alias and a value at once:
// a use as a type means the type, any other the value.
func (p *Project) keyOf(symbol *ast.Symbol, asType bool) (key DeclKey) {
	meaning := ast.SymbolFlagsValue
	if asType {
		meaning = ast.SymbolFlagsType
	}
	target := symbol
	for target != nil && target.Flags&ast.SymbolFlagsAlias != 0 && target.Flags&meaning == 0 {
		next := p.aliased(target)
		if next == target {
			return ""
		}
		target = next
	}
	if target == nil {
		return ""
	}
	declaration := target.ValueDeclaration
	if declaration == nil && len(target.Declarations) > 0 {
		declaration = target.Declarations[0]
		if own := slices.IndexFunc(target.Declarations, func(one *ast.Node) bool {
			return !ast.IsAliasSymbolDeclaration(one)
		}); own > 0 {
			declaration = target.Declarations[own]
		}
	}
	if declaration == nil {
		return ""
	}
	sourceFile := ast.GetSourceFileOfNode(declaration)
	if sourceFile == nil {
		return ""
	}
	file := p.repositoryFile(sourceFile.FileName())
	if file == "" || ast.IsSourceFile(declaration) {
		return ""
	}
	anchor := declaration
	if name := ast.GetNameOfDeclaration(declaration); name != nil && !ast.IsExportAssignment(declaration) {
		anchor = name
	}
	position := p.workspace.positionsOf(sourceFile).toUnits(scanner.GetTokenPosOfNode(anchor, sourceFile, false))
	return file + ":" + strconv.Itoa(position)
}

func (p *Project) aliased(symbol *ast.Symbol) (target *ast.Symbol) {
	defer func() {
		if recover() != nil {
			target = nil
		}
	}()
	return p.checker.GetAliasedSymbol(symbol)
}

// Resolve gives the declarations each position in file names, after following aliases: none for a name declared outside
// the repository or not resolved, and one of each type for a member read through a union (`storage.load` where storage
// is a `FileStorage | MemoryStorage`).
func (p *Project) Resolve(file string, positions []int) [][]DeclKey {
	table := p.table(file)
	result := make([][]DeclKey, len(positions))
	for i, position := range positions {
		if node := table[position]; node != nil && !ast.IsStringLiteralLike(node) {
			result[i] = p.safeKeys(node)
		}
	}
	return result
}

// BuiltIn tells, for each position of a method's name, whether the method is one of the language's or the platform's
// own: `set` of a Map, `push` of an array.
func (p *Project) BuiltIn(file string, positions []int) []bool {
	table := p.table(file)
	result := make([]bool, len(positions))
	for i, position := range positions {
		if node := table[position]; node != nil {
			result[i] = p.isBuiltIn(node)
		}
	}
	return result
}

func (p *Project) isBuiltIn(name *ast.Node) (builtIn bool) {
	defer func() { _ = recover() }()
	symbol := p.symbolAt(name)
	if symbol == nil {
		return false
	}
	// On a union, the method of each of its types.
	for _, method := range p.checker.GetRootSymbols(symbol) {
		for _, declaration := range method.Declarations {
			if p.inRepository(declaration) {
				return false
			}
			builtIn = builtIn || declaredForEveryone(declaration)
		}
	}
	return builtIn
}

// declaredForEveryone: a declaration no file has to import — one of the compiler's lib files, or what a package
// declares for every program (React Native's `Headers`).
func declaredForEveryone(declaration *ast.Node) bool {
	for node := declaration; node != nil; node = node.Parent {
		switch {
		case ast.IsSourceFile(node):
			return !ast.IsExternalModule(node.AsSourceFile())
		case ast.IsModuleDeclaration(node) && ast.IsGlobalScopeAugmentation(node):
			return true
		case ast.IsModuleDeclaration(node) && ast.IsStringLiteral(node.Name()):
			return false // `declare module 'queue'`
		}
	}
	return false
}

func (p *Project) safeKeys(node *ast.Node) (keys []DeclKey) {
	defer func() { _ = recover() }()
	symbol, asType := p.symbolAt(node), ast.IsPartOfTypeNode(node)
	if key := p.keyOf(symbol, asType); key != "" {
		keys = append(keys, key)
	}
	// The checker makes a symbol of its own for a member of a union, an intersection, a mapped or a spread type.
	if symbol != nil && symbol.Flags&ast.SymbolFlagsTransient != 0 {
		for _, root := range p.checker.GetRootSymbols(symbol) {
			if key := p.keyOf(root, asType); key != "" && !slices.Contains(keys, key) {
				keys = append(keys, key)
			}
		}
	}
	return keys
}

func (p *Project) moduleResolver() *module.Resolver {
	if p.resolver == nil {
		p.resolver = module.NewResolver(p.host, p.options, "", "", nil)
	}
	return p.resolver
}

func (p *Project) resolveModule(specifier, containingFile string, mode core.ResolutionMode) (resolved string) {
	defer func() {
		if recover() != nil {
			resolved = ""
		}
	}()
	found, _ := p.moduleResolver().ResolveModuleName(specifier, containingFile, mode, nil)
	if found == nil {
		return ""
	}
	return found.ResolvedFileName
}

// ResolveImports tells where each import specifier written in file leads on this platform.
func (p *Project) ResolveImports(file string, imports []Import) []ModuleTarget {
	table := p.table(file)
	sourceFile := p.sourceFile(file)
	result := make([]ModuleTarget, len(imports))
	for i, fact := range imports {
		node := table[fact.Position]
		literal := node != nil && ast.IsStringLiteralLike(node)
		resolved := ""
		if literal {
			resolved = p.moduleFileOf(node)
		}
		if resolved == "" && sourceFile != nil {
			var mode core.ResolutionMode
			if literal {
				mode = p.program.GetModeForUsageLocation(sourceFile, node)
			}
			resolved = p.resolveModule(fact.Specifier, sourceFile.FileName(), mode)
		}
		name := discover.PackageName(fact.Specifier)
		switch {
		case resolved != "":
			if inRepository := p.repositoryFile(resolved); inRepository != "" && !declarationPattern.MatchString(inRepository) {
				result[i] = ModuleTarget{Kind: "file", File: inRepository}
			} else if name != "" {
				result[i] = ModuleTarget{Kind: "package", Name: name}
			} else {
				result[i] = ModuleTarget{Kind: "declaration"}
			}
		case isAsset(fact.Specifier):
			result[i] = ModuleTarget{Kind: "asset"}
		case name != "":
			result[i] = ModuleTarget{Kind: "package", Name: name}
		default:
			result[i] = ModuleTarget{Kind: "unresolved"}
		}
		if result[i].Kind == "package" {
			result[i].Own = p.isAlias(fact.Specifier) || literal && p.isOwnAmbient(node) ||
				resolved != "" && p.repositoryFile(resolved) != ""
		}
	}
	return result
}

// isAlias: the config's `paths` name the specifier.
func (p *Project) isAlias(specifier string) bool {
	options := p.program.Options()
	if options.Paths == nil {
		return false
	}
	for pattern := range options.Paths.Keys() {
		before, after, star := strings.Cut(pattern, "*")
		if !star && specifier == pattern || star && before != "" && len(specifier) >= len(before)+len(after) &&
			strings.HasPrefix(specifier, before) && strings.HasSuffix(specifier, after) {
			return true
		}
	}
	return false
}

// isOwnAmbient: the literal names a module a file of the repository declares (`declare module 'x'`).
func (p *Project) isOwnAmbient(node *ast.Node) (own bool) {
	defer func() {
		if recover() != nil {
			own = false
		}
	}()
	symbol := p.checker.GetSymbolAtLocation(node)
	if symbol == nil || symbol.ValueDeclaration == nil || symbol.ValueDeclaration.Kind != ast.KindModuleDeclaration {
		return false
	}
	return p.repositoryFile(ast.GetSourceFileOfNode(symbol.ValueDeclaration).FileName()) != ""
}

func (p *Project) moduleFileOf(node *ast.Node) (fileName string) {
	defer func() {
		if recover() != nil {
			fileName = ""
		}
	}()
	symbol := p.checker.GetSymbolAtLocation(node)
	if symbol == nil || symbol.ValueDeclaration == nil || !ast.IsSourceFile(symbol.ValueDeclaration) {
		return ""
	}
	return symbol.ValueDeclaration.AsSourceFile().FileName()
}

func codeUnits(a, b string) int {
	// The files are ASCII paths nearly always; UTF-8 order equals UTF-16 order below U+10000.
	return strings.Compare(a, b)
}
