package semantic

import (
	"slices"

	"github.com/microsoft/typescript-go/shim/ast"
	"github.com/microsoft/typescript-go/shim/checker"
	"github.com/microsoft/typescript-go/shim/scanner"
)

// ModuleUse is a place where a file hands on a module object — what `import()` gives, a namespace import — to code
// that takes it for another type (`lazy(() => import('./page'))`), or reads its exports by a key (`icons[name]`). No
// name in the file says which exports are read.
type ModuleUse struct {
	// Position is the UTF-16 start of the first name or string in the expression that holds the object.
	Position int
	// Exports are the exports the other type or the key names, or all of them when it names none.
	Exports []DeclKey
}

// throughDepth bounds how deep a value is followed into: a list of objects whose functions return a promise of a
// module is five types deep.
const throughDepth = 8

// moduleOf is the file of the repository whose module object a type is, or nil.
func (p *Project) moduleOf(t *checker.Type) *ast.Symbol {
	symbol := t.Symbol()
	if symbol == nil || symbol.Flags&ast.SymbolFlagsValueModule == 0 || symbol.ValueDeclaration == nil ||
		!ast.IsSourceFile(symbol.ValueDeclaration) ||
		p.repositoryFile(symbol.ValueDeclaration.AsSourceFile().FileName()) == "" {
		return nil
	}
	return symbol
}

// piece is a type inside another: what a promise gives, a function returns, a list or an object holds. in finds its
// counterpart in the type a place expects instead, nil when that has none.
type piece struct {
	held *checker.Type
	in   func(expected *checker.Type) *checker.Type
}

// pieces are the types inside t that may be module objects. An object or a function is looked into only when its file
// brings module objects itself: the values of every other one are of no interest and cost the checker's time.
func (p *Project) pieces(t *checker.Type) []piece {
	c := p.checker
	if t.Flags()&checker.TypeFlagsObject == 0 {
		return nil
	}
	if t.ObjectFlags()&checker.ObjectFlagsReference != 0 {
		if t.Symbol() != nil && t.Symbol().Name == "Promise" {
			return []piece{{c.GetPromisedTypeOfPromise(t), c.GetPromisedTypeOfPromise}}
		}
		var list []piece
		for i, argument := range c.GetTypeArguments(t) {
			list = append(list, piece{argument, p.argumentIn(i)})
		}
		return list
	}
	if t.ObjectFlags()&checker.ObjectFlagsAnonymous == 0 || !p.bringsModules(t.Symbol()) {
		return nil
	}
	var list []piece
	for _, signature := range c.GetSignaturesOfType(t, checker.SignatureKindCall) {
		if len(signature.TypeParameters()) > 0 {
			continue
		}
		list = append(list, piece{c.GetReturnTypeOfSignature(signature), p.resultIn(nil)})
	}
	for _, property := range c.GetPropertiesOfType(t) {
		list = append(list, piece{c.GetTypeOfSymbol(property), p.propertyIn(property.Name)})
	}
	return list
}

// argumentIn finds a type argument, or the type of a list's elements.
func (p *Project) argumentIn(index int) func(*checker.Type) *checker.Type {
	return func(t *checker.Type) *checker.Type {
		if t.Flags()&checker.TypeFlagsObject != 0 && t.ObjectFlags()&checker.ObjectFlagsReference != 0 {
			if arguments := p.checker.GetTypeArguments(t); index < len(arguments) {
				return arguments[index]
			}
		}
		return p.checker.GetNumberIndexType(t)
	}
}

// propertyIn finds the type of a property, by its name or by an index signature.
func (p *Project) propertyIn(name string) func(*checker.Type) *checker.Type {
	return func(t *checker.Type) *checker.Type {
		if named := p.checker.GetTypeOfPropertyOfType(t, name); named != nil {
			return named
		}
		return p.checker.GetStringIndexType(t)
	}
}

// resultIn finds what a function returns; inside an async function (fn, when given), also what its promise gives.
func (p *Project) resultIn(fn *ast.Node) func(*checker.Type) *checker.Type {
	return func(t *checker.Type) *checker.Type {
		signatures := p.checker.GetSignaturesOfType(t, checker.SignatureKindCall)
		if len(signatures) == 0 {
			return nil
		}
		result := p.checker.GetReturnTypeOfSignature(signatures[0])
		if fn != nil && ast.HasSyntacticModifier(fn, ast.ModifierFlagsAsync) {
			if promised := p.checker.GetPromisedTypeOfPromise(result); promised != nil {
				return p.checker.GetUnionType([]*checker.Type{promised, result})
			}
		}
		return result
	}
}

// bringsModules: a function or an object literal of a file that imports a file of the repository by `import()` or as
// a namespace, or hands one on as `export * as`.
func (p *Project) bringsModules(symbol *ast.Symbol) bool {
	if symbol == nil || len(symbol.Declarations) == 0 ||
		symbol.Flags&(ast.SymbolFlagsClass|ast.SymbolFlagsEnum|ast.SymbolFlagsValueModule) != 0 {
		return false
	}
	file := ast.GetSourceFileOfNode(symbol.Declarations[0])
	if file == nil {
		return false
	}
	brings, known := p.bringers[file]
	if known {
		return brings
	}
	for _, literal := range file.Imports() {
		whole := literal.Parent
		switch {
		case whole == nil:
			continue
		case ast.IsCallExpression(whole):
		case ast.IsImportDeclaration(whole):
			clause := whole.AsImportDeclaration().ImportClause
			if clause == nil || clause.AsImportClause().NamedBindings == nil ||
				!ast.IsNamespaceImport(clause.AsImportClause().NamedBindings) {
				continue
			}
		case ast.IsExportDeclaration(whole):
			if clause := whole.AsExportDeclaration().ExportClause; clause == nil || !ast.IsNamespaceExport(clause) {
				continue
			}
		default:
			continue
		}
		resolved := p.program.GetResolvedModule(file, literal.Text(), p.program.GetModeForUsageLocation(file, literal))
		if resolved != nil && resolved.ResolvedFileName != "" && p.repositoryFile(resolved.ResolvedFileName) != "" {
			brings = true
			break
		}
	}
	p.bringers[file] = brings
	return brings
}

// holdsModule: a value of the type is a module object of the repository or has one inside.
func (p *Project) holdsModule(t *checker.Type) bool {
	if t == nil || t.Flags()&(checker.TypeFlagsObject|checker.TypeFlagsUnion) == 0 {
		return false
	}
	holds, known := p.holders[t]
	if known {
		return holds
	}
	p.holders[t] = false // A type that holds itself ends here.
	if t.IsUnion() {
		holds = slices.ContainsFunc(t.Types(), p.holdsModule)
	} else {
		holds = p.moduleOf(t) != nil ||
			slices.ContainsFunc(p.pieces(t), func(inside piece) bool { return p.holdsModule(inside.held) })
	}
	p.holders[t] = holds
	return holds
}

// saysNothing: a type that names no member of its values — any, unknown, object, {} — so its code may read any.
func (p *Project) saysNothing(t *checker.Type) bool {
	if t.Flags()&(checker.TypeFlagsAny|checker.TypeFlagsUnknown|checker.TypeFlagsNonPrimitive) != 0 {
		return true
	}
	return t.Flags()&checker.TypeFlagsObject != 0 && len(p.checker.GetPropertiesOfType(t)) == 0 &&
		!p.checker.TypeHasCallOrConstructSignatures(t) && len(p.checker.GetIndexInfosOfType(t)) == 0
}

// through adds the exports that code reads of the module objects in a value once it takes the value for another type:
// `default` of what `() => Promise<{default: T}>` gives. A module object that keeps its own type adds none: whatever
// reads it next is seen to.
func (p *Project) through(actual *checker.Type, to place, depth int, add func(*ast.Symbol)) {
	if depth == 0 || to.expected == nil || !p.holdsModule(actual) {
		return
	}
	c := p.checker
	for _, from := range c.GetNonNullableType(actual).Distributed() {
		module := p.moduleOf(from)
		for _, expected := range c.GetNonNullableType(to.expected).Distributed() {
			if expected.IsTypeParameter() {
				if expected = c.GetConstraintOfTypeParameter(expected); expected == nil {
					p.everyExport(from, depth, add)
					continue
				}
			}
			switch {
			case p.saysNothing(expected) || module != nil && c.GetStringIndexType(expected) != nil:
				p.everyExport(from, depth, add)
			case module == nil:
				for _, inside := range p.pieces(from) {
					next := p.inside(to, inside.in)
					next.expected = inside.in(expected)
					p.through(inside.held, next, depth-1, add)
				}
			case p.moduleOf(expected) != module:
				for _, property := range c.GetPropertiesOfType(expected) {
					if export := c.GetPropertyOfType(from, property.Name); export != nil {
						add(export)
					}
				}
			default:
				p.inferred(from, to, depth, add)
			}
		}
	}
}

// inferred adds what a generic function reads of a module object whose own type a call infers for its type parameter:
// what the parameter's constraint names (`register<T extends Plugin>(plugin: T)`), or any export when it has none and
// the type goes no further than the call.
func (p *Project) inferred(module *checker.Type, to place, depth int, add func(*ast.Symbol)) {
	declared, parameter := p.constrained(to)
	switch {
	case parameter == nil:
	case declared != nil && !p.saysNothing(declared):
		p.through(module, place{expected: declared}, depth-1, add)
	case !p.mentions(p.checker.GetReturnTypeOfSignature(to.generic), parameter):
		p.everyExport(module, depth, add)
	}
}

// everyExport adds all the exports of the module objects in a value, with those of a module they hand on
// (`export * as`).
func (p *Project) everyExport(t *checker.Type, depth int, add func(*ast.Symbol)) {
	if depth == 0 || !p.holdsModule(t) {
		return
	}
	for _, from := range t.Distributed() {
		if p.moduleOf(from) == nil {
			for _, inside := range p.pieces(from) {
				p.everyExport(inside.held, depth-1, add)
			}
			continue
		}
		for _, export := range p.checker.GetPropertiesOfType(from) {
			add(export)
			p.everyExport(p.checker.GetTypeOfSymbol(export), depth-1, add)
		}
	}
}

// handedModules adds the exports the code at an expression's place may read of the module objects in its value.
func (p *Project) handedModules(expression *ast.Node, actual *checker.Type, add func(*ast.Symbol)) {
	if p.holdsModule(actual) {
		p.through(actual, p.placeOf(expression), throughDepth, add)
	}
}

// calledBack adds the exports that callbacks given to a method of a value with module objects inside read by the type
// they declare: `import('./a').then(register)`, `[a, b].forEach(register)`.
func (p *Project) calledBack(call *ast.Node, add func(*ast.Symbol)) {
	c := p.checker
	callee := call.Expression()
	if !ast.IsPropertyAccessExpression(callee) || len(call.Arguments()) == 0 {
		return
	}
	receiver := c.GetTypeAtLocation(callee.Expression())
	if !p.holdsModule(receiver) || p.moduleOf(receiver) != nil {
		return
	}
	signature := c.GetResolvedSignature(call)
	if signature == nil {
		return
	}
	for i, argument := range call.Arguments() {
		for _, declared := range c.GetSignaturesOfType(c.GetTypeAtLocation(argument), checker.SignatureKindCall) {
			for _, to := range c.GetNonNullableType(c.GetTypeAtPosition(signature, i)).Distributed() {
				for _, given := range c.GetSignaturesOfType(to, checker.SignatureKindCall) {
					for at := range min(len(declared.Parameters()), len(given.Parameters())) {
						p.through(c.GetTypeAtPosition(given, at), place{expected: c.GetTypeAtPosition(declared, at)}, throughDepth, add)
					}
				}
			}
		}
	}
}

// wholeObject is the object of an expression that reads it by a key or takes all it has — `icons[name]`,
// `name in icons`, `for (const name in icons)`, `{...icons}` — or nil.
func wholeObject(node *ast.Node) *ast.Node {
	switch {
	case ast.IsElementAccessExpression(node), ast.IsSpreadAssignment(node), ast.IsJsxSpreadAttribute(node):
		return node.Expression()
	case ast.IsForInStatement(node):
		return node.AsForInOrOfStatement().Expression
	case ast.IsBinaryExpression(node) && node.AsBinaryExpression().OperatorToken.Kind == ast.KindInKeyword:
		return node.AsBinaryExpression().Right
	}
	return nil
}

// readWhole adds the exports of a module object that node, a wholeObject of it, may read: the ones the key's type
// names, those the place of a spread expects, or all of them.
func (p *Project) readWhole(node, object *ast.Node, add func(*ast.Symbol)) {
	actual := p.checker.GetTypeAtLocation(object)
	if !p.holdsModule(actual) {
		return
	}
	var key *ast.Node
	switch {
	case ast.IsElementAccessExpression(node):
		key = node.AsElementAccessExpression().ArgumentExpression
	case ast.IsBinaryExpression(node):
		key = node.AsBinaryExpression().Left
	case !ast.IsForInStatement(node):
		if to := p.placeOf(object); to.expected != nil {
			p.through(actual, to, throughDepth, add)
			return
		}
	}
	names := p.namesOf(key)
	for _, module := range p.checker.GetNonNullableType(actual).Distributed() {
		switch {
		case p.moduleOf(module) == nil:
		case names == nil:
			p.everyExport(module, throughDepth, add)
		default:
			for _, name := range names {
				if export := p.checker.GetPropertyOfType(module, name); export != nil {
					add(export)
				}
			}
		}
	}
}

// namesOf are the names a key may be, when its type is made of literals: `'open'`, `keyof typeof icons`. nil when it
// may be any.
func (p *Project) namesOf(key *ast.Node) []string {
	if key == nil {
		return nil
	}
	var names []string
	for _, one := range p.checker.GetTypeAtLocation(key).Distributed() {
		if !one.IsStringLiteral() {
			return nil
		}
		names = append(names, one.AsLiteralType().Value().(string))
	}
	return names
}

// place is where a value goes.
type place struct {
	// expected is the type the place expects of the value, nil when the value keeps its own type there.
	expected *checker.Type
	// declared is the same type as the generic function called declares it, its type parameters not yet filled in; nil
	// outside a generic call. parameter is the type parameter whose constraint declared was found in, if it was.
	declared, parameter *checker.Type
	generic             *checker.Signature
}

// placeOf is the place an expression stands in. One inside an object, a list or a function that goes to code that says
// nothing of it (`register({plugin})` where register takes any) says nothing either.
func (p *Project) placeOf(expression *ast.Node) place {
	here := place{expected: p.checker.GetContextualType(expression, checker.ContextFlagsNone)}
	if call := expression.Parent; ast.IsCallExpression(call) || ast.IsNewExpression(call) {
		index := slices.Index(call.Arguments(), expression)
		signature := p.checker.GetResolvedSignature(call)
		if index >= 0 && signature != nil && signature.Target() != nil {
			here.generic = signature.Target()
			here.declared = p.checker.GetTypeAtPosition(here.generic, index)
		}
		return here
	}
	outer, in := p.outerOf(expression)
	if outer == nil {
		if here.expected == nil && p.untyped(expression.Parent) {
			here.expected = p.checker.GetAnyType()
		}
		return here
	}
	around := p.placeOf(outer)
	if here.expected == nil && around.expected != nil && p.saysNothing(around.expected) {
		here.expected = around.expected
	}
	next := p.inside(around, in)
	next.expected = here.expected
	return next
}

// untyped: a parent that hands what it holds to code the checker has no type for — an attribute of a component of a
// package with no types, a generator's `yield`, whose result is any.
func (p *Project) untyped(parent *ast.Node) bool {
	switch {
	case ast.IsYieldExpression(parent):
		return true
	case ast.IsJsxExpression(parent) && ast.IsJsxAttribute(parent.Parent):
		component := p.checker.GetTypeAtLocation(parent.Parent.Parent.Parent.TagName())
		return component != nil && component.Flags()&checker.TypeFlagsAny != 0
	}
	return false
}

// outerOf is the object, list or function an expression is a part of, and where in its type the expression's is.
func (p *Project) outerOf(expression *ast.Node) (outer *ast.Node, in func(*checker.Type) *checker.Type) {
	parent := expression.Parent
	switch {
	case ast.IsPropertyAssignment(parent) || ast.IsShorthandPropertyAssignment(parent):
		if name := parent.Name(); name.Kind == ast.KindIdentifier || ast.IsStringLiteralLike(name) {
			return parent.Parent, p.propertyIn(name.Text())
		}
	case ast.IsSpreadAssignment(parent):
		return parent.Parent, func(object *checker.Type) *checker.Type { return object }
	case ast.IsArrayLiteralExpression(parent):
		return parent, p.argumentIn(0)
	case ast.IsArrowFunction(parent):
		return parent, p.resultIn(parent)
	case ast.IsReturnStatement(parent):
		fn := ast.GetContainingFunction(parent)
		switch {
		case fn == nil:
		case ast.IsFunctionExpressionOrArrowFunction(fn):
			return fn, p.resultIn(fn)
		case ast.IsMethodDeclaration(fn) && ast.IsObjectLiteralExpression(fn.Parent) && fn.Name().Kind == ast.KindIdentifier:
			method, result := p.propertyIn(fn.Name().Text()), p.resultIn(fn)
			return fn.Parent, func(object *checker.Type) *checker.Type {
				if t := method(object); t != nil {
					return result(t)
				}
				return nil
			}
		}
	}
	return nil, nil
}

// inside is a part of a place: in finds it in the types the place has.
func (p *Project) inside(outer place, in func(*checker.Type) *checker.Type) place {
	declared, parameter := p.constrained(outer)
	part := place{generic: outer.generic, parameter: parameter}
	if declared == nil {
		return part
	}
	for _, one := range p.checker.GetNonNullableType(declared).Distributed() {
		if part.declared = in(one); part.declared != nil {
			break
		}
	}
	return part
}

// constrained is the declared type of a place with the constraint of a type parameter of the called function in its
// stead (nil when it has none), and that type parameter.
func (p *Project) constrained(to place) (declared, parameter *checker.Type) {
	if to.declared == nil {
		return nil, to.parameter
	}
	for _, one := range p.checker.GetNonNullableType(to.declared).Distributed() {
		if one.IsTypeParameter() && slices.Contains(to.generic.TypeParameters(), one) {
			return p.checker.GetConstraintOfTypeParameter(one), one
		}
	}
	return to.declared, to.parameter
}

// mentions: a type is a type parameter or is built from it.
func (p *Project) mentions(t, parameter *checker.Type) bool {
	switch {
	case t == parameter:
		return true
	case t == nil || t.Flags()&(checker.TypeFlagsIntrinsic|checker.TypeFlagsPrimitive) != 0:
		return false
	case t.Flags()&checker.TypeFlagsUnionOrIntersection != 0:
		return slices.ContainsFunc(t.Types(), func(part *checker.Type) bool { return p.mentions(part, parameter) })
	case t.Flags()&checker.TypeFlagsObject == 0:
		return true
	case t.ObjectFlags()&checker.ObjectFlagsReference != 0:
		return slices.ContainsFunc(p.checker.GetTypeArguments(t),
			func(part *checker.Type) bool { return p.mentions(part, parameter) })
	}
	return t.ObjectFlags()&checker.ObjectFlagsClassOrInterface == 0
}

// anchorOf is the UTF-16 start of the first name or string in an expression, where the file's facts have a reference.
func (p *Project) anchorOf(expression *ast.Node) int {
	file := ast.GetSourceFileOfNode(expression)
	var first *ast.Node
	var visit func(node *ast.Node) bool
	visit = func(node *ast.Node) bool {
		if node.Kind == ast.KindIdentifier || node.Kind == ast.KindPrivateIdentifier || ast.IsStringLiteralLike(node) {
			first = node
			return true
		}
		return node.ForEachChild(visit)
	}
	if visit(expression); first == nil {
		return -1
	}
	return p.workspace.positionsOf(file).toUnits(scanner.GetTokenPosOfNode(first, file, false))
}
