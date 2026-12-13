package semantic

import (
	"github.com/microsoft/typescript-go/shim/ast"
	"github.com/microsoft/typescript-go/shim/checker"
)

// Implemented gives the class members in the repository that code reaches through another type, as the file shows
// it: a member of a class the file declares that a type the class extends or implements also has, inside the
// repository or outside it (`render` of a React component, `onModuleInit` of a Nest hook); and a member of a class
// whose instance or constructor the file hands where another type is expected — an argument, an initializer, a
// returned value, an object literal's property, an array element, an assigned value — that the expected type also
// has. TypeScript checks types by shape, so a class can satisfy an interface it never names: the members the
// interface has are then called through it.
//
// It also gives the names the file reads off a value of type `any` — `error.toError` in a `catch` — which may be any
// member's. Every such name is given, not only the names of the repository's members today: the result is cached per
// file, and a member added elsewhere later must still find the reads of its name here.
func (p *Project) Implemented(file string) (keys []DeclKey, untyped []string) {
	defer func() {
		if recover() != nil {
			keys, untyped = nil, nil
		}
	}()
	sourceFile := p.sourceFile(file)
	if sourceFile == nil {
		return nil, nil
	}
	seen := map[DeclKey]bool{}
	named := map[string]bool{}
	add := func(symbol *ast.Symbol) {
		if key := p.keyOf(symbol); key != "" && !seen[key] {
			seen[key] = true
			keys = append(keys, key)
		}
	}
	var visit func(node *ast.Node) bool
	visit = func(node *ast.Node) bool {
		if ast.IsClassLike(node) {
			p.inherited(node, add)
		}
		if handed(node) && mayBeInstance(node) {
			p.matched(node, add)
		}
		if ast.IsPropertyAccessExpression(node) {
			access := node.AsPropertyAccessExpression()
			// The checker's types cost: a name already found needs none.
			if name := access.Name().Text(); !named[name] &&
				access.Expression.Kind != ast.KindThisKeyword && access.Expression.Kind != ast.KindSuperKeyword {
				if receiver := p.checker.GetTypeAtLocation(access.Expression); receiver != nil &&
					receiver.Flags()&checker.TypeFlagsAny != 0 {
					named[name] = true
					untyped = append(untyped, name)
				}
			}
		}
		node.ForEachChild(visit)
		return false
	}
	sourceFile.AsNode().ForEachChild(visit)
	return keys, untyped
}

// inherited marks the instance members of a class that a type in its `extends` or `implements` clause also has.
func (p *Project) inherited(class *ast.Node, add func(*ast.Symbol)) {
	var supertypes []*checker.Type
	for _, element := range ast.GetExtendsHeritageClauseElements(class) {
		supertypes = append(supertypes, p.checker.GetTypeAtLocation(element))
	}
	for _, element := range ast.GetImplementsHeritageClauseElements(class) {
		supertypes = append(supertypes, p.checker.GetTypeAtLocation(element))
	}
	if len(supertypes) == 0 {
		return
	}
	for _, member := range class.Members() {
		name := ast.GetNameOfDeclaration(member)
		if name == nil || ast.IsStatic(member) || member.Symbol() == nil {
			continue
		}
		for _, supertype := range supertypes {
			if supertype != nil && p.checker.GetPropertyOfType(supertype, member.Symbol().Name) != nil {
				add(member.Symbol())
				break
			}
		}
	}
}

// handed: an expression in a place that gives it a type of its own — a call's argument, a variable's or a
// property's initializer, a returned value, an object literal's property, an array element, an assigned value.
func handed(node *ast.Node) bool {
	parent := node.Parent
	if parent == nil || !ast.IsExpression(node) {
		return false
	}
	switch {
	case ast.IsCallExpression(parent) || ast.IsNewExpression(parent):
		return parent.Expression() != node
	case ast.IsVariableDeclaration(parent) || ast.IsPropertyDeclaration(parent) || ast.IsParameterDeclaration(parent):
		return parent.Initializer() == node
	case ast.IsReturnStatement(parent) || ast.IsArrowFunction(parent):
		return true
	case ast.IsPropertyAssignment(parent):
		return parent.Initializer() == node
	case ast.IsArrayLiteralExpression(parent):
		return true
	case ast.IsBinaryExpression(parent):
		binary := parent.AsBinaryExpression()
		return binary.OperatorToken.Kind == ast.KindEqualsToken && binary.Right == node
	case ast.IsJsxExpression(parent):
		return true
	}
	return false
}

// mayBeInstance: an expression whose value may be a class's instance or constructor, by its syntax alone — not a
// literal, a function, a unary operator's result or JSX.
func mayBeInstance(node *ast.Node) bool {
	switch node.Kind {
	case ast.KindStringLiteral, ast.KindNumericLiteral, ast.KindBigIntLiteral, ast.KindNoSubstitutionTemplateLiteral,
		ast.KindTemplateExpression, ast.KindTrueKeyword, ast.KindFalseKeyword, ast.KindNullKeyword,
		ast.KindRegularExpressionLiteral, ast.KindObjectLiteralExpression, ast.KindArrayLiteralExpression,
		ast.KindArrowFunction, ast.KindFunctionExpression, ast.KindPrefixUnaryExpression,
		ast.KindPostfixUnaryExpression, ast.KindTypeOfExpression, ast.KindVoidExpression, ast.KindDeleteExpression,
		ast.KindJsxElement, ast.KindJsxSelfClosingElement, ast.KindJsxFragment, ast.KindTaggedTemplateExpression:
		return false
	}
	return true
}

// matched marks the members of the class an expression's value is an instance or the constructor of, that the type
// the place expects also has: the expected type itself for an instance, what its construct signatures build for a
// constructor (`metrics: BillingMetricsService` where `Type<BillingMetrics>` is expected), and every member of a
// class whose constructor goes where what it builds is untyped.
func (p *Project) matched(expression *ast.Node, add func(*ast.Symbol)) {
	// `cache: Store | null` takes a `RedisStore | null`: the class meets the interface either way. The value's own
	// type first: most values are no class of the repository and need no expected type.
	actual := p.checker.GetTypeAtLocation(expression)
	if actual == nil {
		return
	}
	actual = p.checker.GetNonNullableType(actual)
	class := actual.Symbol()
	if class == nil || class.Flags&ast.SymbolFlagsClass == 0 || p.keyOf(class) == "" {
		return
	}
	expected := p.checker.GetContextualType(expression, checker.ContextFlagsNone)
	if expected == nil {
		return
	}
	expected = p.checker.GetNonNullableType(expected)
	instance := actual
	targets := []*checker.Type{expected}
	if actual == p.checker.GetTypeOfSymbol(class) {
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
		if instance != actual && target.Flags()&(checker.TypeFlagsAny|checker.TypeFlagsUnknown) != 0 {
			target = instance
		}
		for _, property := range p.checker.GetPropertiesOfType(target) {
			if member := p.checker.GetPropertyOfType(instance, property.Name); member != nil {
				add(member)
			}
		}
	}
}

// Messages gives the message factories the file declares: a variable, at the top level or exported from a namespace,
// whose initializer is a call and whose type can be called and has a `type` or a `match` property — what an action
// creator of typescript-fsa, Redux Toolkit or NgRx is.
func (p *Project) Messages(file string) (keys []DeclKey) {
	defer func() {
		if recover() != nil {
			keys = nil
		}
	}()
	sourceFile := p.sourceFile(file)
	if sourceFile == nil {
		return nil
	}
	var statements func(list []*ast.Node)
	statements = func(list []*ast.Node) {
		for _, statement := range list {
			switch statement.Kind {
			case ast.KindVariableStatement:
				for _, declarator := range statement.AsVariableStatement().DeclarationList.AsVariableDeclarationList().Declarations.Nodes {
					if p.isMessage(declarator) {
						if key := p.keyOf(declarator.Symbol()); key != "" {
							keys = append(keys, key)
						}
					}
				}
			case ast.KindModuleDeclaration:
				if body := statement.Body(); body != nil && body.Kind == ast.KindModuleBlock {
					statements(body.Statements())
				}
			}
		}
	}
	statements(sourceFile.Statements.Nodes)
	return keys
}

func (p *Project) isMessage(declarator *ast.Node) bool {
	init := declarator.Initializer()
	for init != nil && (init.Kind == ast.KindParenthesizedExpression || init.Kind == ast.KindAsExpression ||
		init.Kind == ast.KindSatisfiesExpression) {
		init = init.Expression()
	}
	if init == nil || init.Kind != ast.KindCallExpression || declarator.Name().Kind != ast.KindIdentifier ||
		declarator.Symbol() == nil {
		return false
	}
	factory := p.checker.GetTypeAtLocation(declarator.Name())
	if factory == nil || len(p.checker.GetSignaturesOfType(factory, checker.SignatureKindCall)) == 0 {
		return false
	}
	return p.checker.GetPropertyOfType(factory, "type") != nil || p.checker.GetPropertyOfType(factory, "match") != nil
}
