package syntax

import (
	"strings"

	"github.com/microsoft/typescript-go/shim/ast"
	"github.com/microsoft/typescript-go/shim/jsnum"
)

var mutators = map[string]bool{
	"push": true, "pop": true, "shift": true, "unshift": true, "splice": true, "sort": true, "reverse": true,
	"fill": true, "copyWithin": true, "set": true, "add": true, "delete": true, "clear": true,
}

// recipeCalls take an immer recipe: the first parameter of the function passed to them is a draft.
var recipeCalls = map[string]bool{
	"produce": true, "createNextState": true, "createReducer": true, "case": true, "addCase": true,
	"addMatcher": true, "addDefaultCase": true,
}

// isReparsed marks a node the parser made from JSDoc in a JavaScript file: not in the code itself.
func isReparsed(n *ast.Node) bool {
	return n != nil && n.Flags&ast.NodeFlagsReparsed != 0
}

// isTransparent marks expression wrappers that do not change what is accessed.
func isTransparent(n *ast.Node) bool {
	switch n.Kind {
	case ast.KindNonNullExpression, ast.KindAsExpression, ast.KindSatisfiesExpression,
		ast.KindTypeAssertionExpression, ast.KindParenthesizedExpression:
		return true
	}
	return false
}

// skipParens drops parentheses (which the reference parser does not keep) and JSDoc casts.
func skipParens(n *ast.Node) *ast.Node {
	for n != nil {
		switch {
		case n.Kind == ast.KindParenthesizedExpression:
			n = n.Expression()
		case isReparsed(n) && (n.Kind == ast.KindAsExpression || n.Kind == ast.KindSatisfiesExpression || n.Kind == ast.KindTypeAssertionExpression):
			n = n.Expression()
		default:
			return n
		}
	}
	return nil
}

// unwrap peels transparent wrappers and `await`.
func unwrap(n *ast.Node) *ast.Node {
	for n != nil && (isTransparent(n) || n.Kind == ast.KindAwaitExpression) {
		n = n.Expression()
	}
	return n
}

func isMember(n *ast.Node) bool {
	return n != nil && (n.Kind == ast.KindPropertyAccessExpression || n.Kind == ast.KindElementAccessExpression)
}

func isFunctionLike(n *ast.Node) bool {
	switch n.Kind {
	case ast.KindFunctionExpression, ast.KindArrowFunction, ast.KindFunctionDeclaration:
		return true
	}
	return false
}

func isAssignment(n *ast.Node) bool {
	if n == nil || n.Kind != ast.KindBinaryExpression {
		return false
	}
	op := n.AsBinaryExpression().OperatorToken.Kind
	return op >= ast.KindFirstAssignment && op <= ast.KindLastAssignment
}

func isPlainAssignment(n *ast.Node) bool {
	return n != nil && n.Kind == ast.KindBinaryExpression && n.AsBinaryExpression().OperatorToken.Kind == ast.KindEqualsToken
}

// isUpdate is `++`/`--`, prefix or postfix.
func isUpdate(n *ast.Node) bool {
	var op ast.Kind
	switch n.Kind {
	case ast.KindPrefixUnaryExpression:
		op = n.AsPrefixUnaryExpression().Operator
	case ast.KindPostfixUnaryExpression:
		op = n.AsPostfixUnaryExpression().Operator
	default:
		return false
	}
	return op == ast.KindPlusPlusToken || op == ast.KindMinusMinusToken
}

func isImportCall(n *ast.Node) bool {
	return n.Kind == ast.KindCallExpression && n.Expression().Kind == ast.KindImportKeyword
}

// modifierFlags are the node's own modifiers, without those a JSDoc tag added.
func modifierFlags(n *ast.Node) ast.ModifierFlags {
	var flags ast.ModifierFlags
	for _, modifier := range n.ModifierNodes() {
		if !isReparsed(modifier) {
			flags |= ast.ModifierToFlag(modifier.Kind)
		}
	}
	return flags
}

func modifierNode(n *ast.Node, kind ast.Kind) *ast.Node {
	for _, modifier := range n.ModifierNodes() {
		if modifier.Kind == kind && !isReparsed(modifier) {
			return modifier
		}
	}
	return nil
}

func decoratorsOf(n *ast.Node) []*ast.Node {
	var list []*ast.Node
	for _, modifier := range n.ModifierNodes() {
		if modifier.Kind == ast.KindDecorator && !isReparsed(modifier) {
			list = append(list, modifier)
		}
	}
	return list
}

func nodes(list *ast.NodeList) []*ast.Node {
	if list == nil {
		return nil
	}
	return list.Nodes
}

func parametersOf(n *ast.Node) []*ast.Node {
	var list []*ast.Node
	for _, parameter := range n.Parameters() {
		if !isReparsed(parameter) {
			list = append(list, parameter)
		}
	}
	return list
}

func typeParametersOf(n *ast.Node) []*ast.Node {
	var list []*ast.Node
	for _, parameter := range n.TypeParameters() {
		if !isReparsed(parameter) {
			list = append(list, parameter)
		}
	}
	return list
}

// ownType is the node's written type, not one a JSDoc tag supplied.
func ownType(n *ast.Node) *ast.Node {
	t := n.Type()
	if isReparsed(t) {
		return nil
	}
	return t
}

func isParameterProperty(parameter *ast.Node) bool {
	return modifierFlags(parameter)&ast.ModifierFlagsParameterPropertyModifier != 0
}

func isRest(parameter *ast.Node) bool {
	switch parameter.Kind {
	case ast.KindParameter:
		return parameter.AsParameterDeclaration().DotDotDotToken != nil
	case ast.KindBindingElement:
		return parameter.AsBindingElement().DotDotDotToken != nil
	}
	return false
}

// numberName is a numeric key as JavaScript names it: `0x10` is "16".
func numberName(text string) string {
	return jsnum.FromString(strings.ReplaceAll(text, "_", "")).String()
}

// keyName is the name of a non-computed key (`items`, `#items`, `'items'`, `1`).
func keyName(key *ast.Node) (string, bool) {
	if key == nil {
		return "", false
	}
	switch key.Kind {
	case ast.KindIdentifier, ast.KindPrivateIdentifier, ast.KindStringLiteral:
		return key.Text(), true
	case ast.KindNumericLiteral:
		return numberName(key.Text()), true
	}
	return "", false
}

func decoratorNames(n *ast.Node) []string {
	names := []string{}
	for _, decorator := range decoratorsOf(n) {
		expression := skipParens(decorator.Expression())
		if expression != nil && expression.Kind == ast.KindCallExpression {
			expression = skipParens(expression.Expression())
		}
		for isMember(expression) {
			if expression.Kind == ast.KindPropertyAccessExpression {
				expression = expression.Name()
			} else {
				expression = skipParens(expression.AsElementAccessExpression().ArgumentExpression)
			}
		}
		if expression != nil && expression.Kind == ast.KindIdentifier {
			names = append(names, expression.Text())
		}
	}
	return names
}

func visibilityOf(n *ast.Node, key *ast.Node) string {
	if key != nil && key.Kind == ast.KindPrivateIdentifier {
		return "#private"
	}
	flags := modifierFlags(n)
	if flags&ast.ModifierFlagsPrivate != 0 {
		return "private"
	}
	if flags&ast.ModifierFlagsProtected != 0 {
		return "protected"
	}
	return "public"
}

// isReceiver is a plain receiver chain: `this`, `name`, `this.store.repository`.
func isReceiver(n *ast.Node) bool {
	current := unwrap(n)
	if current == nil {
		return false
	}
	switch current.Kind {
	case ast.KindThisKeyword, ast.KindIdentifier, ast.KindSuperKeyword:
		return true
	case ast.KindPropertyAccessExpression:
		return isReceiver(current.Expression())
	}
	return false
}

// forwardOf is the position of the callee's name when fn only calls one function with its own parameters, else -1.
func (w *walker) forwardOf(fn *ast.Node) int {
	node := unwrap(fn)
	if node == nil {
		return -1
	}
	switch node.Kind {
	case ast.KindFunctionExpression, ast.KindArrowFunction, ast.KindFunctionDeclaration,
		ast.KindMethodDeclaration, ast.KindGetAccessor, ast.KindSetAccessor:
	default:
		return -1
	}
	parameters := map[string]bool{}
	for _, parameter := range parametersOf(node) {
		name := parameter.Name()
		if isParameterProperty(parameter) || name.Kind != ast.KindIdentifier {
			return -1
		}
		parameters[name.Text()] = true
	}
	body := node.Body()
	if body == nil {
		return -1
	}
	if body.Kind == ast.KindBlock {
		statements := body.Statements()
		if len(statements) != 1 {
			return -1
		}
		switch only := statements[0]; only.Kind {
		case ast.KindReturnStatement, ast.KindExpressionStatement:
			body = only.Expression()
		default:
			return -1
		}
	}
	call := unwrap(body)
	if call == nil || call.Kind != ast.KindCallExpression || isImportCall(call) {
		return -1
	}
	used := map[string]bool{}
	for _, argument := range call.Arguments() {
		value := skipParens(argument)
		if value.Kind == ast.KindSpreadElement {
			value = skipParens(value.Expression())
		}
		if value == nil || value.Kind != ast.KindIdentifier {
			return -1
		}
		name := value.Text()
		if !parameters[name] || used[name] {
			return -1
		}
		used[name] = true
	}
	callee := unwrap(call.Expression())
	if callee == nil {
		return -1
	}
	if callee.Kind == ast.KindIdentifier {
		return w.start(callee)
	}
	if callee.Kind == ast.KindPropertyAccessExpression && isReceiver(callee.Expression()) {
		if property := callee.Name(); property.Kind == ast.KindIdentifier {
			return w.start(property)
		}
	}
	return -1
}

func isConstantLiteral(n *ast.Node) bool {
	switch n.Kind {
	case ast.KindStringLiteral, ast.KindNumericLiteral, ast.KindBigIntLiteral, ast.KindRegularExpressionLiteral,
		ast.KindTrueKeyword, ast.KindFalseKeyword, ast.KindNullKeyword:
		return true
	}
	return false
}

// isConstantValue is a value fixed when written: literals, arithmetic over them and other names, arrays, objects,
// sets and maps of them, a call that only scales constants.
func isConstantValue(n *ast.Node, depth int, operand bool) bool {
	if depth > 16 {
		return false
	}
	value := unwrap(n)
	if value == nil {
		return false
	}
	nested := func(inner *ast.Node, asOperand bool) bool {
		return inner != nil && isConstantValue(inner, depth+1, asOperand)
	}
	switch value.Kind {
	case ast.KindIdentifier:
		return operand
	case ast.KindPropertyAccessExpression:
		return (operand || depth > 0) && nested(value.Expression(), true)
	case ast.KindElementAccessExpression:
		return false
	case ast.KindCallExpression:
		callee := unwrap(value.Expression())
		args := value.Arguments()
		if callee == nil || (callee.Kind != ast.KindIdentifier && !isMember(callee)) || len(args) == 0 {
			return false
		}
		for _, argument := range args {
			if !nested(argument, true) {
				return false
			}
		}
		return true
	case ast.KindNoSubstitutionTemplateLiteral:
		return true
	case ast.KindTemplateExpression:
		if !operand {
			return false
		}
		for _, span := range nodes(value.AsTemplateExpression().TemplateSpans) {
			if !nested(span.Expression(), true) {
				return false
			}
		}
		return true
	case ast.KindArrowFunction:
		body := value.Body()
		if depth != 0 || body == nil || body.Kind == ast.KindBlock {
			return false
		}
		inner := unwrap(body)
		return inner != nil && (inner.Kind == ast.KindTemplateExpression || inner.Kind == ast.KindNoSubstitutionTemplateLiteral) && nested(inner, true)
	case ast.KindPrefixUnaryExpression:
		if isUpdate(value) {
			return false
		}
		return nested(value.AsPrefixUnaryExpression().Operand, true)
	case ast.KindTypeOfExpression, ast.KindVoidExpression, ast.KindDeleteExpression:
		return nested(value.Expression(), true)
	case ast.KindBinaryExpression:
		binary := value.AsBinaryExpression()
		switch op := binary.OperatorToken.Kind; {
		case op >= ast.KindFirstAssignment && op <= ast.KindLastAssignment,
			op == ast.KindAmpersandAmpersandToken, op == ast.KindBarBarToken, op == ast.KindQuestionQuestionToken,
			op == ast.KindCommaToken:
			return false
		}
		return nested(binary.Left, true) && nested(binary.Right, true)
	case ast.KindArrayLiteralExpression:
		for _, element := range value.Elements() {
			if element.Kind == ast.KindOmittedExpression {
				continue
			}
			if !nested(element, false) {
				return false
			}
		}
		return true
	case ast.KindObjectLiteralExpression:
		for _, property := range value.Properties() {
			if property.Kind != ast.KindPropertyAssignment {
				return false
			}
			if name := property.Name(); name.Kind == ast.KindComputedPropertyName && !nested(name.Expression(), true) {
				return false
			}
			if !nested(property.Initializer(), false) {
				return false
			}
		}
		return true
	case ast.KindNewExpression:
		callee := unwrap(value.Expression())
		args := value.Arguments()
		if callee == nil || callee.Kind != ast.KindIdentifier || (callee.Text() != "Set" && callee.Text() != "Map") || len(args) > 1 {
			return false
		}
		for _, argument := range args {
			if !nested(argument, false) {
				return false
			}
		}
		return true
	}
	return isConstantLiteral(value)
}

// superName is the name a class extends: `Error`, or `HttpException` in `extends common.HttpException`.
func superName(class *ast.Node) *string {
	for _, clause := range nodes(class.ClassLikeData().HeritageClauses) {
		if isReparsed(clause) || clause.AsHeritageClause().Token != ast.KindExtendsKeyword {
			continue
		}
		types := nodes(clause.AsHeritageClause().Types)
		if len(types) == 0 || types[0].Kind != ast.KindExpressionWithTypeArguments {
			return nil
		}
		parent := unwrap(types[0].Expression())
		var name *ast.Node
		switch {
		case parent == nil:
		case parent.Kind == ast.KindIdentifier:
			name = parent
		case parent.Kind == ast.KindPropertyAccessExpression:
			name = parent.Name()
		case parent.Kind == ast.KindElementAccessExpression:
			name = parent.AsElementAccessExpression().ArgumentExpression
		}
		if name != nil && name.Kind == ast.KindIdentifier {
			text := name.Text()
			return &text
		}
		return nil
	}
	return nil
}

// supertypesOf lists the types a class or interface names in its `extends` and `implements` clauses, as written and
// without type arguments: `Base`, `ns.Port`. A class that extends a call (`extends Mixin(Base)`) names none there.
func supertypesOf(node *ast.Node) []string {
	var clauses []*ast.Node
	if node.Kind == ast.KindInterfaceDeclaration {
		clauses = nodes(node.AsInterfaceDeclaration().HeritageClauses)
	} else {
		clauses = nodes(node.ClassLikeData().HeritageClauses)
	}
	var names []string
	for _, clause := range clauses {
		if isReparsed(clause) {
			continue
		}
		for _, t := range nodes(clause.AsHeritageClause().Types) {
			var name *ast.Node
			switch t.Kind {
			case ast.KindExpressionWithTypeArguments:
				name = unwrap(t.Expression())
			case ast.KindTypeReference:
				name = t.AsTypeReferenceNode().TypeName
			}
			if text, ok := entityName(name); ok {
				names = append(names, text)
			}
		}
	}
	return names
}

// entityName is the dotted text of `a`, `a.b` or `a.B` as a name or a property access.
func entityName(n *ast.Node) (string, bool) {
	if n == nil {
		return "", false
	}
	switch n.Kind {
	case ast.KindIdentifier:
		return n.Text(), true
	case ast.KindQualifiedName:
		left, ok := entityName(n.AsQualifiedName().Left)
		return left + "." + n.AsQualifiedName().Right.Text(), ok
	case ast.KindPropertyAccessExpression:
		left, ok := entityName(unwrap(n.Expression()))
		return left + "." + n.Name().Text(), ok && n.Name().Kind == ast.KindIdentifier
	}
	return "", false
}

// calleeName is the name a call calls: `produce` in `produce(…)`, `case` in `builder.case(…)`.
func calleeName(call *ast.Node) string {
	callee := unwrap(call.Expression())
	if callee == nil {
		return ""
	}
	var property *ast.Node
	switch callee.Kind {
	case ast.KindIdentifier:
		return callee.Text()
	case ast.KindPropertyAccessExpression:
		property = callee.Name()
	case ast.KindElementAccessExpression:
		property = unwrap(callee.AsElementAccessExpression().ArgumentExpression)
	}
	if property != nil && property.Kind == ast.KindIdentifier {
		return property.Text()
	}
	return ""
}

// bindingNames are the names a binding declares: `a`, `{ b, c: d }`, `[e, ...f]`.
func boundNames(n *ast.Node, into []*ast.Node) []*ast.Node {
	if n == nil {
		return into
	}
	switch n.Kind {
	case ast.KindIdentifier:
		return append(into, n)
	case ast.KindObjectBindingPattern, ast.KindArrayBindingPattern:
		for _, element := range n.Elements() {
			if element.Kind == ast.KindBindingElement {
				into = boundNames(element.Name(), into)
			}
		}
	}
	return into
}

// bindingNames are the names a binding declares, as text.
func bindingNames(n *ast.Node) []string {
	var names []string
	for _, name := range boundNames(n, nil) {
		names = append(names, name.Text())
	}
	return names
}

// isInitialization is `super(...)` or `this.x = value`: setting up fields, not logic of its own.
func isInitialization(statement *ast.Node) bool {
	if statement.Kind != ast.KindExpressionStatement {
		return false
	}
	expression := unwrap(statement.Expression())
	if expression == nil {
		return false
	}
	if expression.Kind == ast.KindCallExpression {
		callee := unwrap(expression.Expression())
		return callee != nil && callee.Kind == ast.KindSuperKeyword
	}
	if !isAssignment(expression) {
		return false
	}
	left := unwrap(expression.AsBinaryExpression().Left)
	if !isMember(left) {
		return false
	}
	object := unwrap(left.Expression())
	return object != nil && object.Kind == ast.KindThisKeyword
}

func hasConstructorLogic(class *ast.Node) bool {
	for _, member := range class.Members() {
		if member.Kind != ast.KindConstructor || isReparsed(member) {
			continue
		}
		body := member.Body()
		if body == nil {
			return false
		}
		for _, statement := range body.Statements() {
			if !isReparsed(statement) && !isInitialization(statement) {
				return true
			}
		}
		return false
	}
	return false
}
