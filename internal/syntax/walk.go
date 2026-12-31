package syntax

import (
	"maps"
	"regexp"
	"slices"

	"github.com/microsoft/typescript-go/shim/ast"
	"github.com/microsoft/typescript-go/shim/scanner"
)

// walker collects items and references in the order the reference implementation does. Positions are byte offsets
// into the parsed text until ReadFacts converts them.
type walker struct {
	text     string
	exported map[string]bool

	items      []ItemFact
	references []ReferenceFact
	requires   []ImportFact

	itemStack     []int
	functionDepth int
	// locals are the names `const`/`let`/`var` declare inside each enclosing function body.
	locals []map[string]bool
	// drafts are, per enclosing function, the names bound to an immer draft.
	drafts []map[string]bool
	// built are, per enclosing function, the locals an object literal built.
	built          []map[string]bool
	decoratorDepth int
	typeDepth      int
	seenMembers    map[int]map[string]bool
	// quoted are the names written as strings where a property's name may stand.
	quoted map[string]bool
	// types are the interfaces and type aliases of the file's top level, by name.
	types map[string][]*ast.Node
}

func (w *walker) start(n *ast.Node) int {
	return scanner.SkipTrivia(w.text, n.Pos())
}

// ── items ──────────────────────────────────────────────────────────────────

func newItem(position int, name, kind string, exported bool) ItemFact {
	return ItemFact{
		Position: position, Name: name, Kind: kind, Exported: exported, Visibility: "public",
		Decorators: []string{}, Forward: -1,
	}
}

// addItem records an item unless one of the same name and space already stands for it under parent.
// addItem adds an item unless its parent already has one of that name in the same space, and returns the position of
// the item that holds the name: an overload's implementation then belongs to the first signature's item.
func (w *walker) addItem(item ItemFact, parent int) int {
	names := w.seenMembers[parent]
	if names == nil {
		names = map[string]bool{}
		w.seenMembers[parent] = names
	}
	space := "value"
	if item.Kind == "type" || item.Kind == "interface" {
		space = "type"
	}
	key := item.Name + "\x00" + space
	if names[key] {
		for _, kept := range w.items {
			if kept.Parent == parent && kept.Name == item.Name && (kept.Kind == "type" || kept.Kind == "interface") == (space == "type") {
				return kept.Position
			}
		}
		return item.Position
	}
	names[key] = true
	item.Parent = parent
	w.items = append(w.items, item)
	return item.Position
}

func (w *walker) exportedName(name string, exported bool) bool {
	return exported || w.exported[name]
}

func (w *walker) topLevel(statement *ast.Node) {
	if isReparsed(statement) {
		return
	}
	switch statement.Kind {
	case ast.KindImportDeclaration, ast.KindImportEqualsDeclaration, ast.KindExportDeclaration,
		ast.KindNamespaceExportDeclaration:
		return
	case ast.KindExportAssignment:
		if statement.AsExportAssignment().IsExportEquals {
			w.visit(statement.Expression())
			return
		}
		w.exportDefaultExpression(statement)
		return
	}
	flags := modifierFlags(statement)
	if flags&ast.ModifierFlagsDefault != 0 && flags&ast.ModifierFlagsExport != 0 {
		switch statement.Kind {
		case ast.KindFunctionDeclaration, ast.KindClassDeclaration, ast.KindInterfaceDeclaration:
			if statement.Name() != nil {
				w.declaration(statement, true)
				return
			}
			if statement.Kind == ast.KindInterfaceDeclaration {
				return
			}
			position := w.start(modifierNode(statement, ast.KindExportKeyword))
			item := newItem(position, "default", "default", true)
			if statement.Kind == ast.KindFunctionDeclaration {
				item.Options = w.optionsOf(statement, nil)
			}
			w.addItem(item, -1)
			if statement.Kind == ast.KindClassDeclaration {
				w.classBody(statement, position, true)
			} else {
				w.within(position, func() { w.visit(statement) })
			}
			return
		}
	}
	w.declaration(statement, flags&ast.ModifierFlagsExport != 0)
}

func (w *walker) exportDefaultExpression(statement *ast.Node) {
	declaration := skipParens(statement.Expression())
	if declaration == nil {
		return
	}
	position := w.start(statement)
	switch declaration.Kind {
	case ast.KindFunctionExpression, ast.KindArrowFunction, ast.KindClassExpression:
		item := newItem(position, "default", "default", true)
		item.Options = w.optionsOf(declaration, nil)
		w.addItem(item, -1)
		if declaration.Kind == ast.KindClassExpression {
			w.classBody(declaration, position, true)
		} else {
			w.within(position, func() { w.visit(declaration) })
		}
		return
	case ast.KindIdentifier:
		w.reference(w.start(declaration), declaration.Text(), AccessRead, refOptions{via: -1, isDefault: true})
		return
	}
	item := newItem(position, "default", "default", true)
	item.Options = w.optionsOf(declaration, nil)
	w.addItem(item, -1)
	w.within(position, func() {
		w.objectMembers(declaration, position, true)
		w.visit(declaration)
	})
}

func (w *walker) declaration(node *ast.Node, exported bool) {
	switch node.Kind {
	case ast.KindFunctionDeclaration:
		id := node.Name()
		if id == nil {
			w.visit(node)
			return
		}
		position := w.start(id)
		item := newItem(position, id.Text(), "function", w.exportedName(id.Text(), exported))
		item.Forward = w.forwardOf(node)
		item.Options = w.optionsOf(node, nil)
		owner := w.addItem(item, -1)
		w.within(owner, func() { w.visit(node) })
	case ast.KindClassDeclaration:
		id := node.Name()
		if id == nil {
			w.visit(node)
			return
		}
		position := w.start(id)
		isExported := w.exportedName(id.Text(), exported)
		item := newItem(position, id.Text(), "class", isExported)
		item.Decorators = decoratorNames(node)
		item.ConstructorLogic = hasConstructorLogic(node)
		item.Extends = superName(node)
		item.Supertypes = supertypesOf(node)
		item.Abstract = modifierFlags(node)&ast.ModifierFlagsAbstract != 0
		item.Options = w.constructorOptions(node)
		w.addItem(item, -1)
		w.classBody(node, position, isExported)
	case ast.KindInterfaceDeclaration:
		id := node.Name()
		position := w.start(id)
		isExported := w.exportedName(id.Text(), exported)
		item := newItem(position, id.Text(), "interface", isExported)
		item.Supertypes = supertypesOf(node)
		w.addItem(item, -1)
		w.typeMembers(node.Members(), position, isExported)
		w.within(position, func() {
			w.inType(func() {
				w.typeParameters(node)
				w.interfaceHeritage(node)
				w.list(node.Members())
			})
		})
	case ast.KindTypeAliasDeclaration:
		id := node.Name()
		position := w.start(id)
		isExported := w.exportedName(id.Text(), exported)
		w.addItem(newItem(position, id.Text(), "type", isExported), -1)
		annotation := ownType(node)
		if inner := skipParenType(annotation); inner != nil && inner.Kind == ast.KindTypeLiteral {
			w.typeMembers(inner.Members(), position, isExported)
		}
		w.within(position, func() {
			w.inType(func() {
				w.typeParameters(node)
				w.visit(annotation)
			})
		})
	case ast.KindEnumDeclaration:
		id := node.Name()
		position := w.start(id)
		isExported := w.exportedName(id.Text(), exported)
		w.addItem(newItem(position, id.Text(), "enum", isExported), -1)
		for _, member := range node.Members() {
			if name, ok := keyName(member.Name()); ok {
				w.addItem(newItem(w.start(member.Name()), name, "enum-member", isExported), position)
			}
			if initializer := member.Initializer(); initializer != nil {
				w.within(position, func() { w.visit(initializer) })
			}
		}
	case ast.KindVariableStatement:
		list := node.AsVariableStatement().DeclarationList
		isConst := list.Flags&(ast.NodeFlagsLet|ast.NodeFlagsConst|ast.NodeFlagsUsing) == ast.NodeFlagsConst
		for _, declarator := range list.AsVariableDeclarationList().Declarations.Nodes {
			target := declarator.Name()
			init := declarator.Initializer()
			annotation := ownType(declarator)
			if target.Kind == ast.KindIdentifier {
				name := target.Text()
				position := w.start(target)
				isExported := w.exportedName(name, exported)
				item := newItem(position, name, "variable", isExported)
				if init != nil {
					item.Forward = w.forwardOf(init)
					item.Constant = isConst && isConstantValue(init, 0, false)
					item.Options = w.optionsOf(init, annotation)
				}
				w.addItem(item, -1)
				w.within(position, func() {
					if annotation != nil {
						w.visitType(annotation)
					}
					if init != nil {
						w.objectMembers(init, position, isExported)
						w.visit(init)
					}
				})
			} else {
				w.within(w.patternItems(target, init, exported), func() {
					w.bindingPattern(target)
					w.visitType(annotation)
					w.visit(init)
				})
			}
		}
	case ast.KindModuleDeclaration:
		// A namespace (`namespace Actions { … }`) is one item: what its body uses, it uses. An ambient module
		// (`declare module 'x'`) or `declare global` declares nothing of this module.
		id := node.Name()
		if id == nil || id.Kind != ast.KindIdentifier || modifierFlags(node)&ast.ModifierFlagsAmbient != 0 {
			return
		}
		position := w.start(id)
		isExported := w.exportedName(id.Text(), exported)
		w.addItem(newItem(position, id.Text(), "namespace", isExported), -1)
		if body := node.Body(); body != nil {
			w.within(position, func() { w.namespaceBody(body, position, isExported) })
		}
	default:
		w.visit(node)
	}
}

// patternItems adds the names of `export const {add, remove} = slice.actions` as items, and returns the item its value
// belongs to: the first of them, or -1 when the module keeps one of the names to itself, or takes them from another
// module (`const {add} = require('./slice')`), and there is no item.
func (w *walker) patternItems(pattern, init *ast.Node, exported bool) int {
	names := boundNames(pattern, nil)
	if value := skipParens(init); value != nil && ast.IsCallExpression(value) && value.Expression().Kind == ast.KindIdentifier && value.Expression().Text() == "require" {
		return -1
	}
	if len(names) == 0 || slices.ContainsFunc(names, func(name *ast.Node) bool { return !w.exportedName(name.Text(), exported) }) {
		return -1
	}
	first := w.start(names[0])
	for i, name := range names {
		item := newItem(w.start(name), name.Text(), "variable", true)
		if i > 0 {
			item.Beside = first
		}
		w.addItem(item, -1)
	}
	return first
}

// namespaceBody reads a namespace's body: the variables and functions it exports are its members, items of their own
// (`export namespace Actions { export const add = … }` declares `Actions.add`); the rest is what the namespace uses.
func (w *walker) namespaceBody(body *ast.Node, namespace int, exported bool) {
	if body.Kind != ast.KindModuleBlock {
		w.visit(body)
		return
	}
	for _, statement := range body.Statements() {
		if modifierFlags(statement)&ast.ModifierFlagsExport == 0 || isReparsed(statement) {
			w.visit(statement)
			continue
		}
		switch statement.Kind {
		case ast.KindVariableStatement:
			list := statement.AsVariableStatement().DeclarationList
			isConst := list.Flags&(ast.NodeFlagsLet|ast.NodeFlagsConst|ast.NodeFlagsUsing) == ast.NodeFlagsConst
			for _, declarator := range list.AsVariableDeclarationList().Declarations.Nodes {
				target, init := declarator.Name(), declarator.Initializer()
				if target.Kind != ast.KindIdentifier {
					w.visit(declarator)
					continue
				}
				item := newItem(w.start(target), target.Text(), "variable", exported)
				if init != nil {
					item.Forward = w.forwardOf(init)
					item.Constant = isConst && isConstantValue(init, 0, false)
					item.Options = w.optionsOf(init, ownType(declarator))
				}
				owner := w.addItem(item, namespace)
				w.within(owner, func() {
					w.visitType(ownType(declarator))
					w.visit(init)
				})
			}
		case ast.KindFunctionDeclaration:
			id := statement.Name()
			if id == nil {
				w.visit(statement)
				continue
			}
			item := newItem(w.start(id), id.Text(), "function", exported)
			item.Forward = w.forwardOf(statement)
			item.Options = w.optionsOf(statement, nil)
			owner := w.addItem(item, namespace)
			w.within(owner, func() { w.visit(statement) })
		default:
			w.visit(statement)
		}
	}
}

func skipParenType(n *ast.Node) *ast.Node {
	for n != nil && n.Kind == ast.KindParenthesizedType {
		n = n.Type()
	}
	return n
}

func (w *walker) classBody(class *ast.Node, classPosition int, exported bool) {
	w.decorators(class)
	w.within(classPosition, func() { w.classHeritage(class) })
	for _, member := range class.Members() {
		if isReparsed(member) {
			continue
		}
		w.decorators(member)
		key := member.Name()
		named, isNamed := keyName(key)
		namedPosition := classPosition
		if isNamed {
			namedPosition = w.start(key)
		}
		common := func(kind string) ItemFact {
			item := newItem(namedPosition, named, kind, exported)
			item.Visibility = visibilityOf(member, key)
			flags := modifierFlags(member)
			item.Static = flags&ast.ModifierFlagsStatic != 0
			item.Readonly = flags&ast.ModifierFlagsReadonly != 0
			item.Abstract = flags&ast.ModifierFlagsAbstract != 0
			item.Decorators = decoratorNames(member)
			return item
		}
		switch member.Kind {
		case ast.KindPropertyDeclaration:
			if isNamed {
				w.addItem(common("field"), classPosition)
			}
			w.within(namedPosition, func() {
				w.computedKey(key)
				w.visitType(ownType(member))
				w.visit(member.Initializer())
			})
		case ast.KindConstructor:
			for _, parameter := range parametersOf(member) {
				if !isParameterProperty(parameter) {
					continue
				}
				target := parameter.Name()
				if target.Kind != ast.KindIdentifier {
					continue
				}
				item := newItem(w.start(target), target.Text(), "field", exported)
				item.Visibility = visibilityOf(parameter, nil)
				item.Readonly = modifierFlags(parameter)&ast.ModifierFlagsReadonly != 0
				item.Decorators = decoratorNames(parameter)
				w.addItem(item, classPosition)
			}
			w.within(classPosition, func() { w.function(member) })
		case ast.KindMethodDeclaration, ast.KindGetAccessor, ast.KindSetAccessor:
			if isNamed {
				kind := "accessor"
				if member.Kind == ast.KindMethodDeclaration {
					kind = "method"
				}
				item := common(kind)
				if kind == "method" {
					item.Forward = w.forwardOf(member)
					item.Options = w.optionsOf(member, nil)
				}
				w.addItem(item, classPosition)
			}
			w.within(namedPosition, func() {
				w.computedKey(key)
				w.function(member)
			})
		default:
			w.within(classPosition, func() { w.visit(member) })
		}
	}
}

func (w *walker) typeMembers(members []*ast.Node, parent int, exported bool) {
	for _, member := range members {
		switch member.Kind {
		case ast.KindPropertySignature, ast.KindMethodSignature, ast.KindGetAccessor, ast.KindSetAccessor:
		default:
			continue
		}
		name, ok := keyName(member.Name())
		if !ok {
			continue
		}
		kind := "method"
		if member.Kind == ast.KindPropertySignature {
			kind = "field"
		}
		item := newItem(w.start(member.Name()), name, kind, exported)
		item.Readonly = modifierFlags(member)&ast.ModifierFlagsReadonly != 0
		w.addItem(item, parent)
	}
}

// objectMembers records the members of an object literal a top-level const or default export holds.
func (w *walker) objectMembers(init *ast.Node, parent int, exported bool) {
	object := init
	for object != nil && isTransparent(object) {
		object = object.Expression()
	}
	if object == nil || object.Kind != ast.KindObjectLiteralExpression {
		return
	}
	for _, property := range object.Properties() {
		var value *ast.Node
		isFunction := false
		switch property.Kind {
		case ast.KindPropertyAssignment:
			value = skipParens(property.Initializer())
			isFunction = value != nil && (value.Kind == ast.KindFunctionExpression || value.Kind == ast.KindArrowFunction)
		case ast.KindShorthandPropertyAssignment:
		case ast.KindMethodDeclaration, ast.KindGetAccessor, ast.KindSetAccessor:
			value = property
			isFunction = true
		default:
			continue
		}
		name, ok := keyName(property.Name())
		if !ok {
			continue
		}
		kind := "property"
		if isFunction {
			kind = "method"
		}
		item := newItem(w.start(property.Name()), name, kind, exported)
		if isFunction {
			item.Forward = w.forwardOf(value)
		}
		w.addItem(item, parent)
	}
}

// ── references ─────────────────────────────────────────────────────────────

func (w *walker) within(item int, run func()) {
	w.itemStack = append(w.itemStack, item)
	run()
	w.itemStack = w.itemStack[:len(w.itemStack)-1]
}

func (w *walker) inType(run func()) {
	w.typeDepth++
	run()
	w.typeDepth--
}

func (w *walker) visitType(n *ast.Node) {
	if n == nil || isReparsed(n) {
		return
	}
	w.typeDepth++
	w.visit(n)
	w.typeDepth--
}

func (w *walker) decorators(n *ast.Node) {
	list := decoratorsOf(n)
	if len(list) == 0 {
		return
	}
	w.decoratorDepth++
	for _, decorator := range list {
		w.visit(decorator.Expression())
	}
	w.decoratorDepth--
}

type refOptions struct {
	via        int
	local      bool
	jsx        bool
	handedOver bool
	draft      bool
	isDefault  bool
	// use is the expression the reference names, for the call it is passed to and the member read off it.
	use *ast.Node
	// element is the JSX element whose component the reference names.
	element *element
}

// element is what a JSX element gives its component.
type element struct{ props GivenFact }

func (w *walker) reference(position int, name, access string, options refOptions) {
	kind := access
	if w.typeDepth > 0 {
		kind = AccessType
	}
	via := -1
	if access == AccessMutate {
		via = options.via
	}
	from := -1
	if len(w.itemStack) > 0 {
		from = w.itemStack[len(w.itemStack)-1]
	}
	argument, member, passed := usesOf(options.use)
	arguments, given := argumentsOf(options.use, kind)
	if options.element != nil {
		// A component takes one argument, its props.
		arguments, given = 1, []GivenFact{options.element.props}
	}
	w.references = append(w.references, ReferenceFact{
		Argument:    argument,
		Member:      member,
		Passed:      passed && kind == AccessRead,
		Valued:      kind == AccessWrite && isValued(options.use),
		Draft:       kind == AccessWrite && options.draft,
		Default:     options.isDefault,
		Arguments:   arguments,
		Given:       given,
		Via:         via,
		OnLocal:     options.local && (kind == AccessWrite || kind == AccessMutate),
		JSX:         options.jsx,
		HandedOver:  options.handedOver && kind == AccessRead,
		Position:    position,
		Name:        name,
		Access:      kind,
		From:        from,
		InFunction:  w.functionDepth > 0,
		InDecorator: w.decoratorDepth > 0,
	})
}

func (w *walker) plainReference(n *ast.Node, access string) {
	w.reference(w.start(n), n.Text(), access, refOptions{via: -1})
}

// effective is the node n stands in for once wrappers like `x!` and `x as T` are peeled off, and its parent.
func effective(n *ast.Node) (*ast.Node, *ast.Node) {
	for n.Parent != nil && isTransparent(n.Parent) {
		n = n.Parent
	}
	return n, n.Parent
}

func isWriteUse(user, node *ast.Node) bool {
	switch {
	case isAssignment(user):
		return user.AsBinaryExpression().Left == node
	case isUpdate(user), user.Kind == ast.KindDeleteExpression:
		return true
	}
	return false
}

// accessOf is how the expression is used.
func accessOf(expression *ast.Node) string {
	node, parent := effective(expression)
	if parent == nil {
		return AccessRead
	}
	if isWriteUse(parent, node) {
		return AccessWrite
	}
	switch parent.Kind {
	case ast.KindCallExpression, ast.KindNewExpression:
		if parent.Expression() == node {
			return AccessCall
		}
	case ast.KindTaggedTemplateExpression:
		if parent.AsTaggedTemplateExpression().Tag == node {
			return AccessCall
		}
	case ast.KindPropertyAccessExpression, ast.KindElementAccessExpression:
		if parent.Expression() != node {
			break
		}
		member, user := effective(parent)
		if user == nil {
			return AccessRead
		}
		if isWriteUse(user, member) {
			return AccessMutate
		}
		if user.Kind == ast.KindCallExpression && user.Expression() == member && parent.Kind == ast.KindPropertyAccessExpression {
			if property := parent.Name(); property.Kind == ast.KindIdentifier && mutators[property.Text()] {
				return AccessMutate
			}
		}
	}
	return AccessRead
}

// usesOf tells how the expression a reference names is used: the name of the function it is an argument of
// (`ofType` in `ofType(add)`, `case` in `builder.case(add, …)`), the member read off it (`match` in `add.match(a)`),
// and whether it is handed on at all (isHandedOver).
func usesOf(expression *ast.Node) (argument, member string, passed bool) {
	if expression == nil {
		return "", "", false
	}
	node, parent := effective(expression)
	if parent == nil {
		return "", "", false
	}
	switch parent.Kind {
	case ast.KindCallExpression, ast.KindNewExpression:
		if parent.Expression() != node && !isImportCall(parent) {
			switch callee := skipParens(parent.Expression()); {
			case callee == nil:
			case callee.Kind == ast.KindIdentifier:
				argument = callee.Text()
			case callee.Kind == ast.KindPropertyAccessExpression && callee.Name().Kind == ast.KindIdentifier:
				argument = callee.Name().Text()
			}
		}
	case ast.KindPropertyAccessExpression:
		if parent.Expression() == node && parent.Name().Kind == ast.KindIdentifier {
			member = parent.Name().Text()
		}
	}
	return argument, member, isHandedOver(expression)
}

// isHandedOver: the name is only passed on — a call argument, an array element, an object value or a spread.
func isHandedOver(name *ast.Node) bool {
	node, parent := effective(name)
	if parent == nil {
		return false
	}
	switch parent.Kind {
	case ast.KindCallExpression:
		return !isImportCall(parent) && parent.Expression() != node
	case ast.KindNewExpression:
		return parent.Expression() != node
	case ast.KindArrayLiteralExpression, ast.KindSpreadElement, ast.KindSpreadAssignment:
		return true
	case ast.KindPropertyAssignment:
		return parent.Initializer() == node
	case ast.KindShorthandPropertyAssignment:
		return parent.Name() == node
	}
	return false
}

// mutatorOf is the position of a mutating method called on the expression — `set` in `x.store.set(k, v)` — or -1.
func (w *walker) mutatorOf(expression *ast.Node) int {
	node, parent := effective(expression)
	if parent == nil || !isMember(parent) || parent.Expression() != node {
		return -1
	}
	var property *ast.Node
	if parent.Kind == ast.KindPropertyAccessExpression {
		property = parent.Name()
	} else {
		property = skipParens(parent.AsElementAccessExpression().ArgumentExpression)
	}
	if property != nil && property.Kind == ast.KindIdentifier && mutators[property.Text()] {
		return w.start(property)
	}
	return -1
}

// draftOf is the names the first parameter of an immer recipe binds.
func draftOf(fn *ast.Node) []string {
	parameters := parametersOf(fn)
	if len(parameters) == 0 {
		return nil
	}
	first := parameters[0]
	names := func() []string {
		if isParameterProperty(first) {
			return nil
		}
		return bindingNames(first.Name())
	}
	node, parent := effective(fn)
	if parent == nil {
		return nil
	}
	if parent.Kind == ast.KindCallExpression && parent.Expression() != node && recipeCalls[calleeName(parent)] {
		return names()
	}
	var object *ast.Node
	switch {
	case fn.Kind == ast.KindMethodDeclaration || fn.Kind == ast.KindGetAccessor || fn.Kind == ast.KindSetAccessor:
		if fn.Parent != nil && fn.Parent.Kind == ast.KindObjectLiteralExpression {
			object = fn.Parent
		}
	case parent.Kind == ast.KindPropertyAssignment && parent.Initializer() == node:
		if parent.Parent != nil && parent.Parent.Kind == ast.KindObjectLiteralExpression {
			object = parent.Parent
		}
	}
	if object == nil {
		return nil
	}
	holder := object.Parent
	for holder != nil && holder.Kind == ast.KindParenthesizedExpression {
		holder = holder.Parent
	}
	if holder == nil || holder.Kind != ast.KindPropertyAssignment {
		return nil
	}
	key := holder.Name()
	if key.Kind == ast.KindComputedPropertyName {
		key = unwrap(key.Expression())
	}
	if key != nil && key.Kind == ast.KindIdentifier && key.Text() == "reducers" {
		return names()
	}
	return nil
}

// isLocal: object is a variable declared inside an enclosing function body, or lies under an immer draft.
func (w *walker) isLocal(object *ast.Node) bool {
	receiver := unwrap(object)
	if receiver != nil && receiver.Kind == ast.KindIdentifier {
		for _, scope := range w.locals {
			if scope[receiver.Text()] {
				return true
			}
		}
	}
	computed := false
	for guard := 0; isMember(receiver) && guard < 64; guard++ {
		if receiver.Kind == ast.KindElementAccessExpression {
			computed = true
		}
		receiver = unwrap(receiver.Expression())
	}
	if receiver == nil || receiver.Kind != ast.KindIdentifier {
		return false
	}
	root := receiver.Text()
	if w.isDraft(object) {
		return true
	}
	return !computed && len(w.built) > 0 && w.built[len(w.built)-1][root]
}

// isDraft: object is an immer draft or lies under one.
func (w *walker) isDraft(object *ast.Node) bool {
	receiver := unwrap(object)
	for guard := 0; isMember(receiver) && guard < 64; guard++ {
		receiver = unwrap(receiver.Expression())
	}
	if receiver == nil || receiver.Kind != ast.KindIdentifier {
		return false
	}
	for _, scope := range w.drafts {
		if scope[receiver.Text()] {
			return true
		}
	}
	return false
}

// isValued: the write's value is read where it stands. An assignment that keeps a value already there (`??=`, `||=`,
// `&&=`) reads it to decide; any other reads it when the expression is more than a statement of its own.
func isValued(expression *ast.Node) bool {
	if expression == nil {
		return false
	}
	_, write := effective(expression)
	if write == nil || write.Kind == ast.KindDeleteExpression {
		return false
	}
	if write.Kind == ast.KindBinaryExpression {
		switch write.AsBinaryExpression().OperatorToken.Kind {
		case ast.KindQuestionQuestionEqualsToken, ast.KindBarBarEqualsToken, ast.KindAmpersandAmpersandEqualsToken:
			return true
		}
	}
	node, user := effective(write)
	if user == nil {
		return false
	}
	switch user.Kind {
	case ast.KindExpressionStatement, ast.KindVoidExpression:
		return false
	case ast.KindForStatement:
		return user.AsForStatement().Condition == node
	}
	return true
}

// argumentsOf is how many arguments a call of the expression passes, or -1 when they cannot be counted, and what they
// are known to give.
func argumentsOf(expression *ast.Node, access string) (count int, given []GivenFact) {
	if expression == nil || access != AccessCall {
		return 0, nil
	}
	_, call := effective(expression)
	if call == nil || call.Kind != ast.KindCallExpression && call.Kind != ast.KindNewExpression {
		return -1, nil
	}
	for _, argument := range call.Arguments() {
		if argument.Kind == ast.KindSpreadElement {
			return -1, nil
		}
	}
	return len(call.Arguments()), givenBy(call)
}

func isFunction(n *ast.Node) bool {
	switch n.Kind {
	case ast.KindFunctionDeclaration, ast.KindFunctionExpression, ast.KindArrowFunction, ast.KindMethodDeclaration:
		return true
	}
	return false
}

// keyProperty names a property whose string value is the name of another object's property: `dataIndex: 'total'`.
var keyProperty = regexp.MustCompile(`(?i)(?:key|field|index|prop|property|accessor)$`)

// quote records a string that stands where a property's name may: an index, an argument, an entry of a list, the
// left side of `in`.
func (w *walker) quote(n *ast.Node) {
	node, parent := effective(n)
	if parent == nil || w.typeDepth > 0 {
		return
	}
	switch parent.Kind {
	case ast.KindElementAccessExpression, ast.KindArrayLiteralExpression, ast.KindCallExpression, ast.KindNewExpression:
	case ast.KindBinaryExpression:
		binary := parent.AsBinaryExpression()
		if binary.OperatorToken.Kind != ast.KindInKeyword || binary.Left != node {
			return
		}
	case ast.KindPropertyAssignment:
		if name, ok := keyName(parent.Name()); !ok || !keyProperty.MatchString(name) {
			return
		}
	default:
		return
	}
	w.quoteName(n.Text())
}

func (w *walker) quoteName(name string) {
	if w.quoted == nil {
		w.quoted = map[string]bool{}
	}
	w.quoted[name] = true
}

func (w *walker) quotedNames() []string {
	return slices.Sorted(maps.Keys(w.quoted))
}

// ── patterns ───────────────────────────────────────────────────────────────

// bindingPattern walks a declared binding: its names declare, its keys read properties of the destructured value.
func (w *walker) bindingPattern(n *ast.Node) {
	if n == nil {
		return
	}
	switch n.Kind {
	case ast.KindObjectBindingPattern:
		for _, element := range n.Elements() {
			binding := element.AsBindingElement()
			if binding.DotDotDotToken != nil {
				w.bindingPattern(element.Name())
				continue
			}
			key := binding.PropertyName
			if key == nil {
				key = element.Name()
			}
			switch key.Kind {
			case ast.KindComputedPropertyName:
				w.visit(key.Expression())
			case ast.KindIdentifier:
				w.plainReference(key, AccessRead)
			}
			w.bindingPattern(element.Name())
			w.visit(binding.Initializer)
		}
	case ast.KindArrayBindingPattern:
		for _, element := range n.Elements() {
			if element.Kind != ast.KindBindingElement {
				continue
			}
			w.bindingPattern(element.Name())
			w.visit(element.Initializer())
		}
	}
}

func (w *walker) parameter(parameter *ast.Node) {
	w.decorators(parameter)
	w.bindingPattern(parameter.Name())
	w.visitType(ownType(parameter))
	w.visit(parameter.Initializer())
}

// signatureParameter is a parameter of a function type or signature: its names read like expressions.
func (w *walker) signatureParameter(parameter *ast.Node) {
	annotation := ownType(parameter)
	w.genericBinding(parameter.Name(), annotation)
	if parameter.Name().Kind == ast.KindIdentifier {
		w.visitType(annotation)
	}
	w.visit(parameter.Initializer())
}

// genericBinding walks a binding the way a plain tree walk sees it: each property of an object pattern walks the
// whole pattern again.
func (w *walker) genericBinding(n *ast.Node, annotation *ast.Node) {
	switch n.Kind {
	case ast.KindIdentifier:
		w.plainReference(n, AccessRead)
	case ast.KindObjectBindingPattern:
		for _, element := range n.Elements() {
			if element.AsBindingElement().DotDotDotToken != nil {
				w.genericBinding(element.Name(), nil)
				continue
			}
			w.bindingPattern(n)
			w.visitType(annotation)
		}
		w.visitType(annotation)
	case ast.KindArrayBindingPattern:
		for _, element := range n.Elements() {
			if element.Kind != ast.KindBindingElement {
				continue
			}
			w.genericBinding(element.Name(), nil)
			w.visit(element.Initializer())
		}
		w.visitType(annotation)
	}
}

// genericTarget walks a destructuring assignment target the way a plain tree walk sees it.
func (w *walker) genericTarget(n *ast.Node) {
	n = skipParens(n)
	switch n.Kind {
	case ast.KindObjectLiteralExpression:
		for _, property := range n.Properties() {
			if property.Kind == ast.KindSpreadAssignment {
				w.genericTarget(property.Expression())
				continue
			}
			w.patternTarget(n)
		}
	case ast.KindArrayLiteralExpression:
		for _, element := range n.Elements() {
			switch {
			case element.Kind == ast.KindOmittedExpression:
			case element.Kind == ast.KindSpreadElement:
				w.genericTarget(element.Expression())
			case isPlainAssignment(element):
				w.genericTarget(element.AsBinaryExpression().Left)
				w.visit(element.AsBinaryExpression().Right)
			default:
				w.genericTarget(element)
			}
		}
	case ast.KindIdentifier:
		w.plainReference(n, AccessRead)
	default:
		w.visit(n)
	}
}

// patternTarget walks an object destructuring target as a pattern: keys read, values bind.
func (w *walker) patternTarget(object *ast.Node) {
	for _, property := range object.Properties() {
		switch property.Kind {
		case ast.KindSpreadAssignment:
			w.patternValue(property.Expression())
		case ast.KindPropertyAssignment:
			switch key := property.Name(); key.Kind {
			case ast.KindComputedPropertyName:
				w.visit(key.Expression())
			case ast.KindIdentifier:
				w.plainReference(key, AccessRead)
			}
			w.patternValue(property.Initializer())
		case ast.KindShorthandPropertyAssignment:
			w.plainReference(property.Name(), AccessRead)
			w.visit(property.AsShorthandPropertyAssignment().ObjectAssignmentInitializer)
		}
	}
}

func (w *walker) patternValue(value *ast.Node) {
	value = skipParens(value)
	if value == nil {
		return
	}
	switch {
	case value.Kind == ast.KindIdentifier:
	case value.Kind == ast.KindObjectLiteralExpression:
		w.patternTarget(value)
	case value.Kind == ast.KindArrayLiteralExpression:
		for _, element := range value.Elements() {
			switch {
			case element.Kind == ast.KindOmittedExpression:
			case element.Kind == ast.KindSpreadElement:
				w.patternValue(element.Expression())
			default:
				w.patternValue(element)
			}
		}
	case isPlainAssignment(value):
		w.patternValue(value.AsBinaryExpression().Left)
		w.visit(value.AsBinaryExpression().Right)
	default:
		w.visit(value)
	}
}

// ── visiting ───────────────────────────────────────────────────────────────

func (w *walker) function(fn *ast.Node) {
	draft := draftOf(fn)
	w.visitType(ownType(fn))
	w.typeParameters(fn)
	for _, parameter := range parametersOf(fn) {
		w.parameter(parameter)
	}
	body := fn.Body()
	if body == nil {
		return
	}
	w.functionDepth++
	w.locals = append(w.locals, map[string]bool{})
	drafts := make(map[string]bool, len(draft))
	for _, name := range draft {
		drafts[name] = true
	}
	w.drafts = append(w.drafts, drafts)
	w.built = append(w.built, map[string]bool{})
	w.visit(body)
	w.locals = w.locals[:len(w.locals)-1]
	w.drafts = w.drafts[:len(w.drafts)-1]
	w.built = w.built[:len(w.built)-1]
	w.functionDepth--
}

// signature walks a method, call or accessor signature: its parameters read like expressions.
func (w *walker) signature(n *ast.Node) {
	w.computedKey(n.Name())
	w.typeParameters(n)
	for _, parameter := range parametersOf(n) {
		w.signatureParameter(parameter)
	}
	w.visitType(ownType(n))
}

func (w *walker) typeParameters(n *ast.Node) {
	for _, parameter := range typeParametersOf(n) {
		w.typeParameter(parameter)
	}
}

func (w *walker) typeParameter(parameter *ast.Node) {
	data := parameter.AsTypeParameterDeclaration()
	w.inType(func() {
		w.visit(data.Constraint)
		w.visit(data.DefaultType)
	})
}

func (w *walker) computedKey(key *ast.Node) {
	if key != nil && key.Kind == ast.KindComputedPropertyName {
		w.visit(key.Expression())
	}
}

func (w *walker) classHeritage(class *ast.Node) {
	w.typeParameters(class)
	for _, clause := range nodes(class.ClassLikeData().HeritageClauses) {
		if isReparsed(clause) {
			continue
		}
		extends := clause.AsHeritageClause().Token == ast.KindExtendsKeyword
		for _, t := range nodes(clause.AsHeritageClause().Types) {
			switch {
			case isReparsed(t):
				continue
			case t.Kind == ast.KindExpressionWithTypeArguments:
				w.visit(t.Expression())
			case t.Kind == ast.KindTypeReference:
				w.heritageName(t.AsTypeReferenceNode().TypeName)
			default:
				continue
			}
			for _, argument := range t.TypeArguments() {
				if extends {
					w.visit(argument)
				} else {
					w.visitType(argument)
				}
			}
		}
	}
}

// heritageName walks `ns.Base` in `implements ns.Base` the way the reference tree holds it: as a member expression.
func (w *walker) heritageName(name *ast.Node) {
	switch name.Kind {
	case ast.KindIdentifier:
		w.plainReference(name, AccessRead)
	case ast.KindQualifiedName:
		w.heritageName(name.AsQualifiedName().Left)
		w.plainReference(name.AsQualifiedName().Right, AccessRead)
	}
}

func (w *walker) interfaceHeritage(node *ast.Node) {
	for _, clause := range nodes(node.AsInterfaceDeclaration().HeritageClauses) {
		for _, t := range nodes(clause.AsHeritageClause().Types) {
			w.visitType(t)
		}
	}
}

func (w *walker) variableDeclaration(declarator *ast.Node) {
	target := declarator.Name()
	if len(w.locals) > 0 {
		scope := w.locals[len(w.locals)-1]
		for _, name := range bindingNames(target) {
			scope[name] = true
		}
	}
	init := declarator.Initializer()
	if target.Kind == ast.KindIdentifier && len(w.built) > 0 {
		if value := unwrap(init); value != nil && value.Kind == ast.KindObjectLiteralExpression {
			w.built[len(w.built)-1][target.Text()] = true
		}
	}
	w.bindingPattern(target)
	w.visitType(ownType(declarator))
	w.visit(init)
}

func (w *walker) list(list []*ast.Node) {
	for _, n := range list {
		w.visit(n)
	}
}

func (w *walker) typeList(list []*ast.Node) {
	for _, n := range list {
		w.visitType(n)
	}
}

func isComponentName(name string) bool {
	if name == "" {
		return false
	}
	c := name[0]
	return c >= 'A' && c <= 'Z' || c == '_' || c == '$'
}

func (w *walker) jsxTag(tag *ast.Node, given *element) {
	switch tag.Kind {
	case ast.KindIdentifier:
		if isComponentName(tag.Text()) {
			w.reference(w.start(tag), tag.Text(), AccessCall, refOptions{via: -1, jsx: true, element: given})
		}
	case ast.KindPropertyAccessExpression:
		w.jsxMember(tag, given)
	case ast.KindJsxNamespacedName:
		namespaced := tag.AsJsxNamespacedName()
		for _, part := range []*ast.Node{namespaced.Namespace, tag.Name()} {
			if isComponentName(part.Text()) {
				w.reference(w.start(part), part.Text(), AccessCall, refOptions{via: -1, jsx: true})
			}
		}
	}
}

// jsxMember reads a tag such as `Card.Header`: the last name is the component.
func (w *walker) jsxMember(member *ast.Node, given *element) {
	object := member.Expression()
	switch object.Kind {
	case ast.KindPropertyAccessExpression:
		w.jsxMember(object, nil)
	case ast.KindIdentifier:
		w.reference(w.start(object), object.Text(), AccessCall, refOptions{via: -1, jsx: true})
	}
	name := member.Name()
	w.reference(w.start(name), name.Text(), AccessRead, refOptions{via: -1, jsx: true, element: given})
}

func (w *walker) jsxOpening(node, tag *ast.Node, typeArguments []*ast.Node, attributes *ast.Node, children []*ast.Node) {
	w.jsxTag(tag, &element{props: propsGiven(node, attributes, children)})
	w.typeList(typeArguments)
	for _, attribute := range attributes.Properties() {
		switch attribute.Kind {
		case ast.KindJsxAttribute:
			w.visit(attribute.Initializer())
		case ast.KindJsxSpreadAttribute:
			w.visit(attribute.Expression())
		}
	}
}

func (w *walker) requireCall(call *ast.Node) {
	callee := skipParens(call.Expression())
	args := call.Arguments()
	if callee == nil || callee.Kind != ast.KindIdentifier || callee.Text() != "require" || len(args) == 0 {
		return
	}
	argument := skipParens(args[0])
	specifier, ok := stringValue(w.text, w.start(argument), argument.End())
	if !ok {
		return
	}
	w.requires = append(w.requires, ImportFact{
		Specifier: specifier, Kind: ImportRequire, Names: []string{}, Bindings: []string{}, Position: w.start(argument),
	})
}

// importCall records what an `import('./page')` gives as a reference at its specifier: which exports of the module it
// stands for is the checker's to say.
func (w *walker) importCall(call *ast.Node) {
	if args := call.Arguments(); len(args) > 0 {
		if specifier := skipParens(args[0]); specifier != nil && ast.IsStringLiteralLike(specifier) {
			w.reference(w.start(specifier), ModuleObject, AccessRead, refOptions{via: -1})
		}
	}
}

func (w *walker) visit(n *ast.Node) {
	if n == nil {
		return
	}
	if isReparsed(n) {
		switch n.Kind {
		case ast.KindAsExpression, ast.KindSatisfiesExpression, ast.KindTypeAssertionExpression:
			w.visit(n.Expression())
		}
		return
	}
	switch n.Kind {
	case ast.KindIdentifier:
		if n.Text() == "this" {
			// `typeof this.items` names `this` with an identifier.
			return
		}
		w.reference(w.start(n), n.Text(), accessOf(n), refOptions{via: w.mutatorOf(n), handedOver: isHandedOver(n), use: n})
	case ast.KindPropertyAccessExpression:
		object := n.Expression()
		w.visit(object)
		name := n.Name()
		w.reference(w.start(name), name.Text(), accessOf(n), refOptions{via: w.mutatorOf(n), local: w.isLocal(object), draft: w.isDraft(object), use: n})
	case ast.KindStringLiteral, ast.KindNoSubstitutionTemplateLiteral:
		w.quote(n)
	case ast.KindElementAccessExpression:
		w.visit(n.Expression())
		w.visit(n.AsElementAccessExpression().ArgumentExpression)
	case ast.KindQualifiedName:
		qualified := n.AsQualifiedName()
		w.visit(qualified.Left)
		if qualified.Right.Kind == ast.KindIdentifier {
			w.plainReference(qualified.Right, AccessType)
		}
	case ast.KindCallExpression:
		w.requireCall(n)
		w.clonedProps(n)
		if isImportCall(n) {
			w.importCall(n)
		} else {
			w.visit(n.Expression())
		}
		w.typeList(n.TypeArguments())
		w.list(n.Arguments())
	case ast.KindNewExpression:
		w.visit(n.Expression())
		w.typeList(n.TypeArguments())
		w.list(n.Arguments())
	case ast.KindTaggedTemplateExpression:
		tagged := n.AsTaggedTemplateExpression()
		w.visit(tagged.Tag)
		w.typeList(n.TypeArguments())
		w.visit(tagged.Template)
	case ast.KindTemplateExpression:
		for _, span := range nodes(n.AsTemplateExpression().TemplateSpans) {
			w.visit(span.Expression())
		}
	case ast.KindParenthesizedExpression, ast.KindNonNullExpression, ast.KindSpreadElement, ast.KindSpreadAssignment,
		ast.KindDeleteExpression, ast.KindTypeOfExpression, ast.KindVoidExpression, ast.KindAwaitExpression,
		ast.KindYieldExpression, ast.KindExpressionStatement, ast.KindReturnStatement, ast.KindThrowStatement,
		ast.KindDecorator, ast.KindJsxExpression, ast.KindJsxSpreadAttribute, ast.KindComputedPropertyName:
		w.visit(n.Expression())
	case ast.KindAsExpression, ast.KindSatisfiesExpression:
		w.visit(n.Expression())
		w.visitType(n.Type())
	case ast.KindTypeAssertionExpression:
		w.visitType(n.Type())
		w.visit(n.Expression())
	case ast.KindArrayLiteralExpression:
		w.list(n.Elements())
	case ast.KindObjectLiteralExpression:
		for _, property := range n.Properties() {
			switch property.Kind {
			case ast.KindPropertyAssignment:
				w.computedKey(property.Name())
				w.visit(property.Initializer())
			case ast.KindShorthandPropertyAssignment:
				w.visit(property.Name())
				w.visit(property.AsShorthandPropertyAssignment().ObjectAssignmentInitializer)
			case ast.KindSpreadAssignment:
				w.visit(property)
			case ast.KindMethodDeclaration, ast.KindGetAccessor, ast.KindSetAccessor:
				w.computedKey(property.Name())
				w.function(property)
			}
		}
	case ast.KindFunctionExpression, ast.KindArrowFunction, ast.KindFunctionDeclaration:
		w.function(n)
	case ast.KindClassExpression, ast.KindClassDeclaration:
		w.decorators(n)
		w.classHeritage(n)
		w.list(n.Members())
	case ast.KindPropertyDeclaration:
		w.decorators(n)
		w.computedKey(n.Name())
		w.visitType(ownType(n))
		w.visit(n.Initializer())
	case ast.KindGetAccessor, ast.KindSetAccessor:
		if n.Parent != nil && (n.Parent.Kind == ast.KindInterfaceDeclaration || n.Parent.Kind == ast.KindTypeLiteral) {
			w.signature(n)
			return
		}
		w.decorators(n)
		w.computedKey(n.Name())
		w.function(n)
	case ast.KindMethodDeclaration, ast.KindConstructor:
		w.decorators(n)
		w.computedKey(n.Name())
		w.function(n)
	case ast.KindClassStaticBlockDeclaration:
		w.visit(n.Body())
	case ast.KindBinaryExpression:
		binary := n.AsBinaryExpression()
		left := skipParens(binary.Left)
		if isPlainAssignment(n) && left != nil && (left.Kind == ast.KindObjectLiteralExpression || left.Kind == ast.KindArrayLiteralExpression) {
			w.genericTarget(left)
		} else {
			w.visit(binary.Left)
		}
		w.visit(binary.Right)
	case ast.KindPrefixUnaryExpression:
		w.visit(n.AsPrefixUnaryExpression().Operand)
	case ast.KindPostfixUnaryExpression:
		w.visit(n.AsPostfixUnaryExpression().Operand)
	case ast.KindConditionalExpression:
		conditional := n.AsConditionalExpression()
		w.visit(conditional.Condition)
		w.visit(conditional.WhenTrue)
		w.visit(conditional.WhenFalse)
	case ast.KindJsxElement:
		element := n.AsJsxElement()
		opening := element.OpeningElement.AsJsxOpeningElement()
		w.jsxOpening(n, opening.TagName, element.OpeningElement.TypeArguments(), opening.Attributes, nodes(element.Children))
		w.list(nodes(element.Children))
	case ast.KindJsxSelfClosingElement:
		element := n.AsJsxSelfClosingElement()
		w.jsxOpening(n, element.TagName, n.TypeArguments(), element.Attributes, nil)
	case ast.KindJsxFragment:
		w.list(nodes(n.AsJsxFragment().Children))
	case ast.KindBlock, ast.KindModuleBlock:
		w.list(n.Statements())
	case ast.KindVariableStatement:
		w.visit(n.AsVariableStatement().DeclarationList)
	case ast.KindVariableDeclarationList:
		for _, declarator := range n.AsVariableDeclarationList().Declarations.Nodes {
			w.variableDeclaration(declarator)
		}
	case ast.KindIfStatement:
		statement := n.AsIfStatement()
		w.visit(statement.Expression)
		w.visit(statement.ThenStatement)
		w.visit(statement.ElseStatement)
	case ast.KindDoStatement:
		w.visit(n.AsDoStatement().Statement)
		w.visit(n.Expression())
	case ast.KindWhileStatement:
		w.visit(n.Expression())
		w.visit(n.AsWhileStatement().Statement)
	case ast.KindForStatement:
		statement := n.AsForStatement()
		w.visit(statement.Initializer)
		w.visit(statement.Condition)
		w.visit(statement.Incrementor)
		w.visit(statement.Statement)
	case ast.KindForInStatement, ast.KindForOfStatement:
		statement := n.AsForInOrOfStatement()
		initializer := skipParens(statement.Initializer)
		if initializer != nil && (initializer.Kind == ast.KindObjectLiteralExpression || initializer.Kind == ast.KindArrayLiteralExpression) {
			w.genericTarget(initializer)
		} else {
			w.visit(statement.Initializer)
		}
		w.visit(statement.Expression)
		w.visit(statement.Statement)
	case ast.KindSwitchStatement:
		w.visit(n.Expression())
		for _, clause := range nodes(n.AsSwitchStatement().CaseBlock.AsCaseBlock().Clauses) {
			if clause.Kind == ast.KindCaseClause {
				w.visit(clause.Expression())
			}
			w.list(clause.Statements())
		}
	case ast.KindLabeledStatement:
		w.visit(n.AsLabeledStatement().Statement)
	case ast.KindTryStatement:
		statement := n.AsTryStatement()
		w.visit(statement.TryBlock)
		if statement.CatchClause != nil {
			clause := statement.CatchClause.AsCatchClause()
			if declaration := clause.VariableDeclaration; declaration != nil {
				w.bindingPattern(declaration.Name())
				w.visitType(ownType(declaration))
			}
			w.visit(clause.Block)
		}
		w.visit(statement.FinallyBlock)
	case ast.KindWithStatement:
		w.visit(n.Expression())
		w.visit(n.AsWithStatement().Statement)
	case ast.KindInterfaceDeclaration:
		w.inType(func() {
			w.typeParameters(n)
			w.interfaceHeritage(n)
		})
		w.list(n.Members())
	case ast.KindTypeAliasDeclaration:
		w.inType(func() {
			w.typeParameters(n)
			w.visit(ownType(n))
		})
	case ast.KindEnumDeclaration:
		for _, member := range n.Members() {
			w.visit(member.Initializer())
		}
	// ── types ──
	case ast.KindTypeReference:
		w.visit(n.AsTypeReferenceNode().TypeName)
		w.typeList(n.TypeArguments())
	case ast.KindExpressionWithTypeArguments:
		w.visit(n.Expression())
		w.typeList(n.TypeArguments())
	case ast.KindTypeQuery:
		w.visit(n.AsTypeQueryNode().ExprName)
		w.typeList(n.TypeArguments())
	case ast.KindImportType:
		// `import('./types').Input`: the qualifier names a declaration of the module the string points at.
		if qualifier := n.AsImportTypeNode().Qualifier; qualifier != nil {
			if qualifier.Kind == ast.KindIdentifier {
				w.plainReference(qualifier, AccessType)
			} else {
				w.visit(qualifier)
			}
		}
		w.typeList(n.TypeArguments())
	case ast.KindTypeLiteral:
		w.list(n.Members())
	case ast.KindPropertySignature:
		w.computedKey(n.Name())
		w.visitType(ownType(n))
	case ast.KindMethodSignature, ast.KindCallSignature, ast.KindConstructSignature, ast.KindFunctionType,
		ast.KindConstructorType:
		w.signature(n)
	case ast.KindIndexSignature:
		w.decorators(n)
		for _, parameter := range parametersOf(n) {
			w.signatureParameter(parameter)
		}
		w.visitType(ownType(n))
	case ast.KindMappedType:
		mapped := n.AsMappedTypeNode()
		w.visit(mapped.TypeParameter.AsTypeParameterDeclaration().Constraint)
		w.visit(mapped.NameType)
		w.visitType(mapped.Type)
	case ast.KindTemplateLiteralType:
		for _, span := range nodes(n.AsTemplateLiteralTypeNode().TemplateSpans) {
			w.visit(span.Type())
		}
	case ast.KindNamedTupleMember:
		member := n.AsNamedTupleMember()
		run := func() {
			w.plainReference(n.Name(), AccessRead)
			w.visit(member.Type)
		}
		if member.DotDotDotToken != nil {
			w.inType(run)
		} else {
			run()
		}
	case ast.KindTypePredicate:
		w.visitType(n.Type())
	case ast.KindTypeOperator, ast.KindOptionalType, ast.KindRestType:
		w.visitType(n.Type())
	case ast.KindParenthesizedType:
		w.visit(n.Type())
	case ast.KindArrayType:
		w.visit(n.AsArrayTypeNode().ElementType)
	case ast.KindTupleType:
		w.list(n.Elements())
	case ast.KindUnionType:
		w.list(nodes(n.AsUnionTypeNode().Types))
	case ast.KindIntersectionType:
		w.list(nodes(n.AsIntersectionTypeNode().Types))
	case ast.KindIndexedAccessType:
		indexed := n.AsIndexedAccessTypeNode()
		w.visit(indexed.ObjectType)
		w.visit(indexed.IndexType)
	case ast.KindConditionalType:
		conditional := n.AsConditionalTypeNode()
		w.visit(conditional.CheckType)
		w.visit(conditional.ExtendsType)
		w.visit(conditional.TrueType)
		w.visit(conditional.FalseType)
	case ast.KindInferType:
		w.typeParameter(n.AsInferTypeNode().TypeParameter)
	case ast.KindTypeParameter:
		w.typeParameter(n)
	}
}
