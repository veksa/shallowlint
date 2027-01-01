package semantic

import (
	"maps"
	"slices"
	"strings"

	"github.com/microsoft/typescript-go/shim/ast"
	"github.com/microsoft/typescript-go/shim/checker"
)

// Text is a string literal of a file: where it begins and what it says.
type Text struct {
	Position int
	Value    string
}

// Checked gives the string literals that name something (`job:done`, not a word) and that the compiler looks up in a list
// of strings: one written where a union of them is expected, and one compared with a value of such a type. A misspelled one
// does not compile, whichever package declares the union.
func (p *Project) Checked(file string) (texts []Text) {
	table := p.table(file)
	for _, position := range slices.Sorted(maps.Keys(table)) {
		literal := table[position]
		if ast.IsStringLiteralLike(literal) && strings.ContainsAny(literal.Text(), "_-.:/") && p.isChecked(literal) {
			texts = append(texts, Text{position, literal.Text()})
		}
	}
	return texts
}

func (p *Project) isChecked(literal *ast.Node) (checked bool) {
	defer func() { _ = recover() }()
	value, whole := literal.Text(), literal
	for passesOn(whole.Parent, whole) {
		whole = whole.Parent
	}
	parent := whole.Parent
	switch {
	case ast.IsCaseClause(parent):
		return p.lists(p.checker.GetTypeAtLocation(parent.Parent.Parent.Expression()), value)
	case ast.IsBinaryExpression(parent) && isComparison(parent):
		other := parent.AsBinaryExpression().Left
		if other == whole {
			other = parent.AsBinaryExpression().Right
		}
		return p.lists(p.checker.GetTypeAtLocation(other), value)
	case !handed(whole) && !ast.IsJsxAttribute(parent):
		return false
	}
	here := p.placeOf(whole)
	if here.generic != nil && !namesItsTypes(whole) {
		// What a type parameter takes is made of the literal itself: only its constraint is a list.
		declared, parameter := p.constrained(here)
		if declared == nil || parameter != nil && declared.Flags()&checker.TypeFlagsIndex == 0 && !p.lists(declared, value) {
			return false
		}
	}
	return p.lists(here.expected, value)
}

func isComparison(node *ast.Node) bool {
	switch node.AsBinaryExpression().OperatorToken.Kind {
	case ast.KindEqualsEqualsToken, ast.KindEqualsEqualsEqualsToken, ast.KindExclamationEqualsToken,
		ast.KindExclamationEqualsEqualsToken:
		return true
	}
	return false
}

// namesItsTypes: the call an expression is an argument of, or a part of one, is given its type arguments (`new
// Set<Stage>([…])`), so none is inferred from the expression.
func namesItsTypes(expression *ast.Node) bool {
	for node := expression; node.Parent != nil; node = node.Parent {
		if call := node.Parent; (ast.IsCallExpression(call) || ast.IsNewExpression(call)) && call.Expression() != node {
			return len(call.TypeArguments()) > 0
		}
	}
	return false
}

// lists: a type takes some strings by name, value among them, and no other.
func (p *Project) lists(t *checker.Type, value string) (listed bool) {
	if t != nil && t.IsTypeParameter() {
		t = p.checker.GetBaseConstraintOfType(t)
	}
	if t == nil {
		return false
	}
	for _, one := range p.checker.GetNonNullableType(t).Distributed() {
		switch {
		case one.IsStringLiteral():
			listed = listed || one.AsLiteralType().Value() == value
		case one.Flags()&(checker.TypeFlagsString|checker.TypeFlagsIntersection|checker.TypeFlagsInstantiable) != 0 || p.saysNothing(one):
			return false
		}
	}
	return listed
}
