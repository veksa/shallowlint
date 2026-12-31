package semantic

import (
	"slices"

	"github.com/microsoft/typescript-go/shim/ast"
	"github.com/microsoft/typescript-go/shim/checker"
)

// Taken is what functions read of the values they take for an object type with no name of its own: one written in place
// as the parameter's type (`(state: {theme: string}) => state.theme`), inside another type, or declared in a function.
// What such a function reads is a member of that type, so no reference names the field of the value's own type.
type Taken struct {
	// Fields are the members of the values' own types that the functions' types have too.
	Fields []DeclKey
	// Shapes are the members of each such type where nothing says whose value it is taken for:
	// `useSelector((state: {theme: string}) => state.theme)`.
	Shapes [][]string
}

// taker is a parameter whose type has members written in place, by its place among the parameters.
type taker struct {
	index int
	as    *checker.Type
}

// takenDepth bounds how deep a type written in place is followed: `{session: {rows: {id: string}[]}}` is three deep.
const takenDepth = 5

// takenAt finds what a function that node calls, or hands to other code, reads through types written in place.
func (p *Project) takenAt(node *ast.Node, taken *Taken) {
	defer func() { _ = recover() }()
	c := p.checker
	switch {
	case ast.IsCallExpression(node) || ast.IsNewExpression(node):
		callee := node.Expression()
		if callee.Kind != ast.KindIdentifier && callee.Kind != ast.KindPropertyAccessExpression || len(node.Arguments()) == 0 {
			break
		}
		for _, to := range p.takersOf(c.GetTypeAtLocation(callee)) {
			if to.index < len(node.Arguments()) {
				p.takenAs(c.GetTypeAtLocation(node.Arguments()[to.index]), to.as, takenDepth, taken)
			}
		}
	case ast.IsJsxSpreadAttribute(node):
		if as := c.GetContextualType(node.Expression(), checker.ContextFlagsNone); as != nil {
			p.takenAs(c.GetTypeAtLocation(node.Expression()), as, takenDepth, taken)
		}
	}
	if !handed(node) || !mayTake(node) {
		return
	}
	takers := p.takersOf(c.GetTypeAtLocation(node))
	if len(takers) == 0 {
		return
	}
	expected := p.placeOf(node).expected
	if expected == nil {
		return
	}
	for _, to := range takers {
		if expected.Flags()&checker.TypeFlagsAnyOrUnknown != 0 {
			p.takenAs(nil, to.as, takenDepth, taken)
			continue
		}
		for _, function := range c.GetNonNullableType(expected).Distributed() {
			for _, signature := range c.GetSignaturesOfType(function, checker.SignatureKindCall) {
				given := c.GetTypeAtPosition(signature, to.index)
				if given == to.as { // Inferred from the annotation itself.
					given = nil
				}
				p.takenAs(given, to.as, takenDepth, taken)
			}
		}
	}
}

// mayTake: an expression that may be a function that says what it takes: one written there with an annotated
// parameter, or a name.
func mayTake(node *ast.Node) bool {
	switch node.Kind {
	case ast.KindIdentifier, ast.KindPropertyAccessExpression:
		return true
	case ast.KindArrowFunction, ast.KindFunctionExpression:
		return slices.ContainsFunc(node.Parameters(), func(parameter *ast.Node) bool { return parameter.Type() != nil })
	}
	return false
}

// takersOf are the parameters of a function or a constructor of the repository whose annotation has members written in
// place.
func (p *Project) takersOf(function *checker.Type) []taker {
	if function == nil || function.Flags()&checker.TypeFlagsObject == 0 {
		return nil
	}
	list, known := p.takers[function]
	if known {
		return list
	}
	for _, kind := range []checker.SignatureKind{checker.SignatureKindCall, checker.SignatureKindConstruct} {
		for _, signature := range p.checker.GetSignaturesOfType(function, kind) {
			declaration := signature.Declaration()
			if declaration == nil || !p.inRepository(declaration) {
				continue
			}
			for i, parameter := range declaration.Parameters() {
				if parameter.Type() == nil {
					continue
				}
				if as := p.bound(p.checker.GetTypeAtLocation(parameter)); p.inPlace(as) {
					list = append(list, taker{i, as})
				}
			}
		}
	}
	p.takers[function] = list
	return list
}

// bound is a type, or the constraint of a type parameter, which is nil when it has none.
func (p *Project) bound(t *checker.Type) *checker.Type {
	if t != nil && t.IsTypeParameter() {
		return p.checker.GetConstraintOfTypeParameter(t)
	}
	return t
}

// takenAs finds the members of a value's own type that a type it is taken for has written in place, there or deeper
// (`{session: {theme: string}}`). given is nil where nothing says whose value it is.
func (p *Project) takenAs(given, as *checker.Type, depth int, taken *Taken) {
	c := p.checker
	if depth == 0 || given == as || !p.inPlace(as) {
		return
	}
	if given = p.bound(given); given != nil && given.Flags()&checker.TypeFlagsAnyOrUnknown != 0 {
		given = nil
	}
	for _, shape := range c.GetNonNullableType(as).Distributed() {
		if element := c.GetNumberIndexType(shape); element != nil {
			var elements *checker.Type
			if given != nil {
				if elements = c.GetNumberIndexType(c.GetNonNullableType(given)); elements == nil {
					continue
				}
			}
			p.takenAs(elements, element, depth-1, taken)
			continue
		}
		properties := c.GetPropertiesOfType(shape)
		if given == nil {
			if slices.ContainsFunc(properties, writtenInPlace) {
				names := make([]string, len(properties))
				for i, property := range properties {
					names[i] = property.Name
				}
				taken.Shapes = append(taken.Shapes, names)
			}
			for _, property := range properties {
				p.takenAs(nil, c.GetTypeOfSymbol(property), depth-1, taken)
			}
			continue
		}
		for _, value := range c.GetNonNullableType(given).Distributed() {
			for _, property := range properties {
				member := c.GetPropertyOfType(value, property.Name)
				if member == nil {
					continue
				}
				if writtenInPlace(property) {
					if key := p.keyOf(member, false); key != "" && !slices.Contains(taken.Fields, key) {
						taken.Fields = append(taken.Fields, key)
					}
				}
				p.takenAs(c.GetTypeOfSymbol(member), c.GetTypeOfSymbol(property), depth-1, taken)
			}
		}
	}
}

// inPlace: a type of the repository has members written in place, its own or in the type of one of them.
func (p *Project) inPlace(t *checker.Type) bool {
	if t == nil || t.Flags()&(checker.TypeFlagsObject|checker.TypeFlagsUnionOrIntersection) == 0 {
		return false
	}
	has, known := p.unnamed[t]
	if known {
		return has
	}
	p.unnamed[t] = false // A type that holds itself ends here.
	switch element := p.checker.GetNumberIndexType(t); {
	case t.Flags()&checker.TypeFlagsUnionOrIntersection != 0:
		has = slices.ContainsFunc(t.Types(), p.inPlace)
	case element != nil:
		has = p.inPlace(element)
	default:
		has = slices.ContainsFunc(p.checker.GetPropertiesOfType(t), func(property *ast.Symbol) bool {
			return len(property.Declarations) > 0 && p.inRepository(property.Declarations[0]) &&
				(writtenInPlace(property) || hasTypeLiteral(property.Declarations[0].Type()))
		})
	}
	p.unnamed[t] = has
	return has
}

// writtenInPlace: a member of an object type that has no name at the top level of a module or a namespace.
func writtenInPlace(member *ast.Symbol) bool {
	if len(member.Declarations) == 0 {
		return false
	}
	owner := member.Declarations[0].Parent
	if owner == nil {
		return false
	}
	switch owner.Kind {
	case ast.KindTypeLiteral:
		for owner = owner.Parent; owner.Kind == ast.KindParenthesizedType; {
			owner = owner.Parent
		}
		if !ast.IsTypeAliasDeclaration(owner) {
			return true
		}
	case ast.KindInterfaceDeclaration:
	default:
		return false
	}
	return !ast.IsSourceFile(owner.Parent) && !ast.IsModuleBlock(owner.Parent)
}

// hasTypeLiteral: an object type is written somewhere in a type.
func hasTypeLiteral(annotation *ast.Node) bool {
	if annotation == nil {
		return false
	}
	if annotation.Kind == ast.KindTypeLiteral {
		return true
	}
	return annotation.ForEachChild(hasTypeLiteral)
}
