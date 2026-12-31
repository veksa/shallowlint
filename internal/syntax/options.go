package syntax

import "github.com/microsoft/typescript-go/shim/ast"

// optionsOf are what a caller of a function with a body may leave out: its optional parameters and the optional
// members of the objects it takes. annotation is the type the variable that holds the function is declared with: it
// sets the parameters itself, and only a component's (`FC<Props>`) tells here what they are.
func (w *walker) optionsOf(value, annotation *ast.Node) []OptionFact {
	fn, props := w.component(value, annotation)
	switch {
	case fn == nil || fn.Body() == nil:
		return nil
	case props != nil:
		return w.optionalMembers(props, 0, 0)
	case fn != skipParens(value):
		// What wraps the component gives it its other parameters.
		if parameters := parametersOf(fn); len(parameters) > 0 {
			return w.objectOptions(parameters[0], 0)
		}
		return nil
	}
	return w.parameterOptions(fn)
}

// constructorOptions are what `new` of a class may leave out.
func (w *walker) constructorOptions(class *ast.Node) []OptionFact {
	for _, member := range class.Members() {
		if member.Kind == ast.KindConstructor && member.Body() != nil && !isReparsed(member) {
			return w.parameterOptions(member)
		}
	}
	return nil
}

func (w *walker) parameterOptions(fn *ast.Node) []OptionFact {
	var options []OptionFact
	index := 0
	for _, parameter := range parametersOf(fn) {
		name := parameter.Name()
		if name.Kind == ast.KindIdentifier && name.Text() == "this" {
			continue
		}
		declaration := parameter.AsParameterDeclaration()
		if declaration.DotDotDotToken == nil {
			if name.Kind == ast.KindIdentifier && (declaration.QuestionToken != nil || declaration.Initializer != nil) {
				options = append(options, OptionFact{Name: name.Text(), Index: index})
			}
			options = append(options, w.objectOptions(parameter, index)...)
		}
		index++
	}
	return options
}

// wrappers take a component and give one with the same props.
var wrappers = map[string]bool{"memo": true, "forwardRef": true, "observer": true}

// component is the function a value is, and the type of its props when that stands outside its parameters: in the type
// arguments of what wraps it (`forwardRef<Ref, Props>(…)`) or of the variable's type (`FC<Props>`). nil for a value
// that is no function, or whose variable has another type.
func (w *walker) component(value, annotation *ast.Node) (fn, props *ast.Node) {
	if annotation != nil {
		arguments := typeArgumentsOf(annotation)
		if len(arguments) == 0 || !componentTypes[typeName(annotation)] {
			return nil, nil
		}
		props = arguments[0]
	}
	fn = skipParens(value)
	for fn != nil && fn.Kind == ast.KindCallExpression && wrappers[calleeName(fn)] && len(fn.Arguments()) > 0 {
		if arguments := fn.TypeArguments(); props == nil && len(arguments) > 0 {
			props = arguments[len(arguments)-1]
		}
		fn = skipParens(fn.Arguments()[0])
	}
	if fn == nil || !isFunction(fn) {
		return nil, nil
	}
	return fn, props
}

// componentTypes are the types a variable that holds a component is declared with; the first type argument is its props.
var componentTypes = map[string]bool{"FC": true, "FunctionComponent": true, "VFC": true, "ComponentType": true}

// objectOptions are the members of a parameter's object a caller may leave out: the optional ones of its type, or,
// where no type tells, those the pattern gives a default.
func (w *walker) objectOptions(parameter *ast.Node, index int) []OptionFact {
	if annotation := ownType(parameter); annotation != nil {
		return w.optionalMembers(annotation, index, 0)
	}
	if parameter.Name().Kind != ast.KindObjectBindingPattern {
		return nil
	}
	var options []OptionFact
	for _, element := range parameter.Name().Elements() {
		key := element.AsBindingElement().PropertyName
		if key == nil {
			key = element.Name()
		}
		if name, ok := keyName(key); ok && element.Initializer() != nil {
			options = append(options, OptionFact{Name: name, Index: index, Object: true})
		}
	}
	return options
}

// optionalMembers are the optional members of a type written in place or declared in the file.
func (w *walker) optionalMembers(annotation *ast.Node, index, depth int) []OptionFact {
	annotation = skipParenType(annotation)
	if annotation == nil || depth > 8 {
		return nil
	}
	switch annotation.Kind {
	case ast.KindTypeLiteral:
		return w.optionalOf(annotation.Members(), index, 0)
	case ast.KindIntersectionType:
		var options []OptionFact
		for _, part := range annotation.AsIntersectionTypeNode().Types.Nodes {
			options = append(options, w.optionalMembers(part, index, depth+1)...)
		}
		return options
	case ast.KindTypeReference:
		name := typeName(annotation)
		if arguments := annotation.TypeArguments(); sameMembers[name] && len(arguments) > 0 {
			return w.optionalMembers(arguments[0], index, depth+1)
		}
		return w.optionalOfNamed(name, index, depth)
	}
	return nil
}

// sameMembers are the generic types that have the members of their argument.
var sameMembers = map[string]bool{"Readonly": true, "PropsWithChildren": true}

func (w *walker) optionalOfNamed(name string, index, depth int) []OptionFact {
	var options []OptionFact
	for _, declaration := range w.types[name] {
		position := w.start(declaration.Name())
		if declaration.Kind == ast.KindInterfaceDeclaration {
			options = append(options, w.optionalOf(declaration.Members(), index, position)...)
			for _, base := range supertypesOf(declaration) {
				options = append(options, w.optionalOfNamed(base, index, depth+1)...)
			}
			continue
		}
		for _, option := range w.optionalMembers(ownType(declaration), index, depth+1) {
			if option.Type == 0 {
				option.Type = position
			}
			options = append(options, option)
		}
	}
	return options
}

func (w *walker) optionalOf(members []*ast.Node, index, of int) []OptionFact {
	var options []OptionFact
	for _, member := range members {
		if member.Kind != ast.KindPropertySignature && member.Kind != ast.KindMethodSignature || member.QuestionToken() == nil {
			continue
		}
		if name, ok := keyName(member.Name()); ok {
			options = append(options, OptionFact{Name: name, Index: index, Object: true, Type: of})
		}
	}
	return options
}

// typesOf are the interfaces and the type aliases a file declares at its top level, by name.
func typesOf(statements []*ast.Node) map[string][]*ast.Node {
	types := map[string][]*ast.Node{}
	for _, statement := range statements {
		if statement.Kind == ast.KindInterfaceDeclaration || statement.Kind == ast.KindTypeAliasDeclaration {
			types[statement.Name().Text()] = append(types[statement.Name().Text()], statement)
		}
	}
	return types
}

// typeName is the last name of a type reference: `FC` of `React.FC<Props>`; "" for any other type.
func typeName(annotation *ast.Node) string {
	annotation = skipParenType(annotation)
	if annotation == nil || annotation.Kind != ast.KindTypeReference {
		return ""
	}
	name := annotation.AsTypeReferenceNode().TypeName
	if name.Kind == ast.KindQualifiedName {
		name = name.AsQualifiedName().Right
	}
	return name.Text()
}

func typeArgumentsOf(annotation *ast.Node) []*ast.Node {
	if annotation = skipParenType(annotation); annotation == nil || annotation.Kind != ast.KindTypeReference {
		return nil
	}
	return annotation.TypeArguments()
}

// givenBy is what a call gives each parameter, as far as it is written at the call; nothing when no argument tells.
func givenBy(call *ast.Node) []GivenFact {
	var given []GivenFact
	for i, argument := range call.Arguments() {
		set := membersSet(argument)
		if set.Untold {
			continue
		}
		for len(given) < i {
			given = append(given, GivenFact{Untold: true})
		}
		given = append(given, set)
	}
	return given
}

// membersSet are the names an object literal sets. No other argument tells, nor does one with a name that is computed.
func membersSet(argument *ast.Node) GivenFact {
	for argument != nil && isTransparent(argument) {
		argument = argument.Expression()
	}
	if argument == nil || argument.Kind != ast.KindObjectLiteralExpression {
		return GivenFact{Untold: true}
	}
	var set GivenFact
	for _, property := range argument.Properties() {
		name, ok := keyName(property.Name())
		if !ok {
			return GivenFact{Untold: true}
		}
		set.Names = append(set.Names, name)
	}
	return set
}

// propsGiven are the names of the props an element gives its component. A spread hides some, and the element is given
// more by the one around it in `<Trigger asChild><Button/></Trigger>`.
func propsGiven(element, attributes *ast.Node, children []*ast.Node) GivenFact {
	if isSlotted(element) {
		return GivenFact{Untold: true}
	}
	var set GivenFact
	for _, attribute := range attributes.Properties() {
		if attribute.Kind != ast.KindJsxAttribute {
			return GivenFact{Untold: true}
		}
		set.Names = append(set.Names, attribute.Name().Text())
	}
	for _, child := range children {
		if child.Kind == ast.KindJsxText && child.AsJsxText().ContainsOnlyTriviaWhiteSpaces ||
			child.Kind == ast.KindJsxExpression && child.Expression() == nil {
			continue
		}
		set.Names = append(set.Names, "children")
		break
	}
	return set
}

// isSlotted: the element stands in one that hands its own props to its child.
func isSlotted(element *ast.Node) bool {
	parent := element.Parent
	for parent != nil && (parent.Kind == ast.KindJsxExpression || parent.Kind == ast.KindParenthesizedExpression ||
		parent.Kind == ast.KindConditionalExpression || parent.Kind == ast.KindBinaryExpression) {
		parent = parent.Parent
	}
	if parent == nil || parent.Kind != ast.KindJsxElement {
		return false
	}
	for _, attribute := range parent.AsJsxElement().OpeningElement.AsJsxOpeningElement().Attributes.Properties() {
		if attribute.Kind == ast.KindJsxAttribute && attribute.Name().Text() == "asChild" {
			return true
		}
	}
	return false
}

// clonedProps notes the props `cloneElement(child, {active: true})` gives an element of whatever component: names that
// may be used unseen, as those written as strings are.
func (w *walker) clonedProps(call *ast.Node) {
	if arguments := call.Arguments(); len(arguments) > 1 && calleeName(call) == "cloneElement" {
		for _, name := range membersSet(arguments[1]).Names {
			w.quoteName(name)
		}
	}
}
