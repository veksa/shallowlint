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

// reach takes what code may read of a value it takes for another type: the exports of the module objects in the value
// and the members of the classes whose instances or constructors it has.
type reach struct {
	export, member func(*ast.Symbol)
}

// throughDepth bounds how deep a value is followed into: a list of objects whose functions return a promise of a
// module is five types deep.
const throughDepth = 8

// through finds what code reads of the module objects and classes in a value once it takes the value for another type:
// `default` of what `() => Promise<{default: T}>` gives, `load` of a class handed as a `Store`. What keeps its own
// type is left out: whatever reads it next is seen to.
func (p *Project) through(actual *checker.Type, to place, depth int, found reach) {
	if depth == 0 || to.expected == nil || !p.holds(actual) {
		return
	}
	c := p.checker
	// `cache: Store | null` takes a `RedisStore | null`: the class meets the interface either way.
	for _, from := range c.GetNonNullableType(actual).Distributed() {
		if !p.holds(from) {
			continue
		}
		module, class := p.moduleOf(from), p.classOf(from)
		own := func(t *checker.Type) bool { return t.Symbol() != nil && (t.Symbol() == module || t.Symbol() == class) }
		choices := c.GetNonNullableType(to.expected).Distributed()
		if at := slices.IndexFunc(choices, own); at >= 0 {
			choices = choices[at : at+1] // A read through the union is one of the value's own type too.
		}
		for _, expected := range choices {
			if expected.IsTypeParameter() {
				if expected = c.GetConstraintOfTypeParameter(expected); expected == nil {
					expected = c.GetUnknownType()
				}
			}
			switch {
			case p.saysNothing(expected) || module != nil && c.GetStringIndexType(expected) != nil:
				p.everyExport(from, depth, found)
				continue
			case own(expected):
				p.inferred(from, to, depth, found)
			case module != nil:
				for _, property := range c.GetPropertiesOfType(expected) {
					if export := c.GetPropertyOfType(from, property.Name); export != nil {
						found.export(export)
					}
				}
			case class != nil:
				p.matched(from, class, expected, len(choices) == 1, found)
			}
			for _, inside := range p.pieces(from) {
				next := p.inside(to, inside.in)
				next.expected = inside.in(expected)
				p.through(inside.held, next, depth-1, found)
			}
		}
	}
}

// matched finds the members of the class a value is an instance or the constructor of that the expected type also has:
// the type itself for an instance, what its construct signatures build for a constructor (`metrics:
// BillingMetricsService` where `Type<BillingMetrics>` is expected), and every member of a class whose constructor goes
// where what it builds is untyped, unless that is one choice of several (only is false): `providers: [Store]`, a list
// of `Type<any> | {provide, useClass: Type<any>}`, registers the class under its own name, and its calls are seen.
func (p *Project) matched(value *checker.Type, class *ast.Symbol, expected *checker.Type, only bool, found reach) {
	instance := value
	targets := []*checker.Type{expected}
	if value == p.checker.GetTypeOfSymbol(class) {
		instance = p.checker.GetDeclaredTypeOfSymbol(class)
		targets = nil
		for _, signature := range p.checker.GetSignaturesOfType(expected, checker.SignatureKindConstruct) {
			targets = append(targets, p.checker.GetReturnTypeOfSignature(signature))
		}
	}
	for _, target := range targets {
		if target == nil || target.Symbol() == class {
			continue
		}
		// A constructor handed where `Type<unknown>` is expected goes to code that builds it and says nothing of
		// what it calls — a dependency container's `useExisting`: any member may be called.
		if only && instance != value && target.Flags()&(checker.TypeFlagsAny|checker.TypeFlagsUnknown) != 0 {
			target = instance
		}
		for _, property := range p.checker.GetPropertiesOfType(target) {
			if member := p.checker.GetPropertyOfType(instance, property.Name); member != nil {
				found.member(member)
			}
		}
	}
}

// inferred finds what a generic function reads of a value whose own type a call infers for its type parameter: what
// the parameter's constraint names (`register<T extends Plugin>(plugin: T)`), or, of a module object, any export when
// it has none and the type goes no further than the call.
func (p *Project) inferred(value *checker.Type, to place, depth int, found reach) {
	declared, parameter := p.constrained(to)
	switch {
	case parameter == nil:
	case declared != nil && !p.saysNothing(declared):
		p.through(value, place{expected: declared}, depth-1, found)
	case !p.mentions(p.checker.GetReturnTypeOfSignature(to.generic), parameter):
		p.everyExport(value, depth, found)
	}
}

// everyExport finds all the exports of the module objects in a value, with those of a module they hand on
// (`export * as`).
func (p *Project) everyExport(t *checker.Type, depth int, found reach) {
	if depth == 0 || !p.holds(t) {
		return
	}
	for _, from := range t.Distributed() {
		if p.moduleOf(from) == nil {
			for _, inside := range p.pieces(from) {
				p.everyExport(inside.held, depth-1, found)
			}
			continue
		}
		for _, export := range p.checker.GetPropertiesOfType(from) {
			found.export(export)
			p.everyExport(p.checker.GetTypeOfSymbol(export), depth-1, found)
		}
	}
}

// ── what a value holds ─────────────────────────────────────────────────────

// moduleOf is the file of the repository whose module object a type is, or nil.
func (p *Project) moduleOf(t *checker.Type) *ast.Symbol {
	symbol := t.Symbol()
	if symbol == nil || symbol.Flags&ast.SymbolFlagsValueModule == 0 || symbol.ValueDeclaration == nil ||
		!ast.IsSourceFile(symbol.ValueDeclaration) || !p.inRepository(symbol.ValueDeclaration) {
		return nil
	}
	return symbol
}

// classOf is the class of the repository a type is an instance or the constructor of, or nil.
func (p *Project) classOf(t *checker.Type) *ast.Symbol {
	symbol := t.Symbol()
	if symbol == nil || symbol.Flags&ast.SymbolFlagsClass == 0 || symbol.ValueDeclaration == nil ||
		!p.inRepository(symbol.ValueDeclaration) {
		return nil
	}
	return symbol
}

func (p *Project) inRepository(declaration *ast.Node) bool {
	file := ast.GetSourceFileOfNode(declaration)
	return file != nil && p.repositoryFile(file.FileName()) != ""
}

// holds: a value of the type is a module object or an instance or constructor of a class of the repository, or has one
// inside.
func (p *Project) holds(t *checker.Type) bool {
	if t == nil || t.Flags()&(checker.TypeFlagsObject|checker.TypeFlagsUnion) == 0 {
		return false
	}
	holds, known := p.holders[t]
	if known {
		return holds
	}
	p.holders[t] = false // A type that holds itself ends here.
	if t.IsUnion() {
		holds = slices.ContainsFunc(t.Types(), p.holds)
	} else {
		holds = p.moduleOf(t) != nil || p.classOf(t) != nil ||
			slices.ContainsFunc(p.pieces(t), func(inside piece) bool { return p.holds(inside.held) })
	}
	p.holders[t] = holds
	return holds
}

// piece is a type inside another: what a promise gives, a function returns, a list or an object holds. in finds its
// counterpart in the type a place expects instead, nil when that has none.
type piece struct {
	held *checker.Type
	in   func(expected *checker.Type) *checker.Type
}

// pieces are the types inside t: the type arguments of a promise, a list or another generic type, what a function of
// the repository returns, and the properties of an object it builds.
func (p *Project) pieces(t *checker.Type) []piece {
	c := p.checker
	if t.Flags()&checker.TypeFlagsObject == 0 {
		return nil
	}
	var list []piece
	if t.ObjectFlags()&checker.ObjectFlagsReference != 0 {
		if t.Symbol() != nil && t.Symbol().Name == "Promise" {
			return []piece{{c.GetPromisedTypeOfPromise(t), c.GetPromisedTypeOfPromise}}
		}
		for i, argument := range c.GetTypeArguments(t) {
			list = append(list, piece{argument, p.argumentIn(i)})
		}
		return list
	}
	built := t.Symbol()
	if t.ObjectFlags()&checker.ObjectFlagsAnonymous == 0 || built == nil || len(built.Declarations) == 0 ||
		built.Flags&(ast.SymbolFlagsClass|ast.SymbolFlagsEnum|ast.SymbolFlagsValueModule) != 0 ||
		!p.inRepository(built.Declarations[0]) {
		return nil
	}
	for _, signature := range c.GetSignaturesOfType(t, checker.SignatureKindCall) {
		if len(signature.TypeParameters()) == 0 {
			list = append(list, piece{c.GetReturnTypeOfSignature(signature), p.resultIn(nil)})
		}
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

// ── where it goes ──────────────────────────────────────────────────────────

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
		switch {
		case here.expected != nil:
		case p.untyped(expression.Parent):
			here.expected = p.checker.GetAnyType()
		case ast.IsReturnStatement(expression.Parent):
			if fn := ast.GetContainingFunction(expression); fn != nil {
				here.expected = p.resultIn(fn)(p.typeOfAll(fn))
			}
		}
		return here
	}
	around := p.placeOf(outer)
	next := p.inside(around, in)
	next.expected = here.expected
	switch {
	case here.expected != nil:
	case around.expected != nil && p.saysNothing(around.expected):
		next.expected = around.expected
	case around.expected != nil:
		next.expected = in(around.expected)
	case !ast.IsPropertyAssignment(expression.Parent) && !ast.IsShorthandPropertyAssignment(expression.Parent):
		next.expected = in(p.typeOfAll(outer))
	}
	return next
}

// typeOfAll is the type the checker makes of all the values that meet in an expression — the elements of a list, the
// branches of `?:`, what a function returns. It leaves out a type that another of them covers: `[web, native]` is a
// `(typeof web)[]` when the two modules have the same exports, and what is read of native is then read of web.
func (p *Project) typeOfAll(node *ast.Node) *checker.Type {
	t, known := p.together[node]
	if !known {
		t = p.checker.GetTypeAtLocation(node)
		p.together[node] = t
	}
	return t
}

// saysNothing: a type that names no member of its values — any, unknown, object, {} — so its code may read any.
func (p *Project) saysNothing(t *checker.Type) bool {
	if t.Flags()&(checker.TypeFlagsAny|checker.TypeFlagsUnknown|checker.TypeFlagsNonPrimitive) != 0 {
		return true
	}
	return t.Flags()&checker.TypeFlagsObject != 0 && len(p.checker.GetPropertiesOfType(t)) == 0 &&
		!p.checker.TypeHasCallOrConstructSignatures(t) && len(p.checker.GetIndexInfosOfType(t)) == 0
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

// outerOf is the object, list or function an expression is a part of, and where in its type the expression's is; or
// the expression that gives its value to the place it stands in itself (`(value)`, `ready ? value : other`).
func (p *Project) outerOf(expression *ast.Node) (outer *ast.Node, in func(*checker.Type) *checker.Type) {
	parent := expression.Parent
	same := func(t *checker.Type) *checker.Type { return t }
	switch {
	case passesOn(parent, expression) || ast.IsSpreadAssignment(parent):
		if ast.IsSpreadAssignment(parent) {
			parent = parent.Parent
		}
		return parent, same
	case ast.IsPropertyAssignment(parent) || ast.IsShorthandPropertyAssignment(parent):
		if name := parent.Name(); name.Kind == ast.KindIdentifier || ast.IsStringLiteralLike(name) {
			return parent.Parent, p.propertyIn(name.Text())
		}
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

// passesOn: a parent whose value is the expression's own, so what takes the one takes the other: parentheses, `!`,
// `satisfies`, a branch of `?:`, an operand of `??` and `||`, the right one of `&&` and a comma.
func passesOn(parent, expression *ast.Node) bool {
	switch {
	case ast.IsParenthesizedExpression(parent) || ast.IsNonNullExpression(parent) || ast.IsSatisfiesExpression(parent):
		return true
	case ast.IsConditionalExpression(parent):
		return parent.AsConditionalExpression().Condition != expression
	case ast.IsBinaryExpression(parent):
		binary := parent.AsBinaryExpression()
		switch binary.OperatorToken.Kind {
		case ast.KindQuestionQuestionToken, ast.KindBarBarToken:
			return true
		case ast.KindAmpersandAmpersandToken, ast.KindCommaToken:
			return binary.Right == expression
		}
	}
	return false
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

// ── places that name no type ───────────────────────────────────────────────

// calledBack finds what callbacks given to a method of a value read of what it holds by the type they declare:
// `import('./a').then(register)`, `plugins.forEach(register)`.
func (p *Project) calledBack(call *ast.Node, found reach) {
	c := p.checker
	callee := call.Expression()
	if !ast.IsPropertyAccessExpression(callee) || len(call.Arguments()) == 0 {
		return
	}
	receiver := c.GetTypeAtLocation(callee.Expression())
	if !p.holds(receiver) || p.moduleOf(receiver) != nil || p.classOf(receiver) != nil {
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
						p.through(c.GetTypeAtPosition(given, at), place{expected: c.GetTypeAtPosition(declared, at)}, throughDepth, found)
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

// readWhole finds the exports of a module object that node, a wholeObject of it, may read: the ones the key's type
// names, those the place of a spread expects, or all of them.
func (p *Project) readWhole(node, object *ast.Node, found reach) {
	actual := p.checker.GetTypeAtLocation(object)
	if !p.holds(actual) {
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
			p.through(actual, to, throughDepth, found)
			return
		}
	}
	names := p.namesOf(key)
	for _, module := range p.checker.GetNonNullableType(actual).Distributed() {
		switch {
		case p.moduleOf(module) == nil:
		case names == nil:
			p.everyExport(module, throughDepth, found)
		default:
			for _, name := range names {
				if export := p.checker.GetPropertyOfType(module, name); export != nil {
					found.export(export)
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
