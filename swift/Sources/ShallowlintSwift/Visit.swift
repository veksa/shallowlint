import Foundation
import SwiftSyntax

final class Walker: Resolver {
    // MARK: Declarations and scopes

    func enterType(_ node: some SyntaxProtocol) {
        let t = table.declTypes[node.id]
        typeStack.append(t)
        fromStack.append(table.extensionKeys[node.id] ?? t?.key)
        genericsStack.append(t?.generics ?? [:])
        staticStack.append(false)
    }

    func leaveType() {
        typeStack.removeLast(); fromStack.removeLast(); genericsStack.removeLast(); staticStack.removeLast()
    }

    override func visit(_ node: ClassDeclSyntax) -> SyntaxVisitorContinueKind { enterType(node); return .visitChildren }
    override func visitPost(_ node: ClassDeclSyntax) { leaveType() }
    override func visit(_ node: StructDeclSyntax) -> SyntaxVisitorContinueKind { enterType(node); return .visitChildren }
    override func visitPost(_ node: StructDeclSyntax) { leaveType() }
    override func visit(_ node: EnumDeclSyntax) -> SyntaxVisitorContinueKind { enterType(node); return .visitChildren }
    override func visitPost(_ node: EnumDeclSyntax) { leaveType() }
    override func visit(_ node: ActorDeclSyntax) -> SyntaxVisitorContinueKind { enterType(node); return .visitChildren }
    override func visitPost(_ node: ActorDeclSyntax) { leaveType() }
    override func visit(_ node: ProtocolDeclSyntax) -> SyntaxVisitorContinueKind { enterType(node); return .visitChildren }
    override func visitPost(_ node: ProtocolDeclSyntax) { leaveType() }
    override func visit(_ node: ExtensionDeclSyntax) -> SyntaxVisitorContinueKind {
        enterType(node)
        // The extended type's name is a use of the type.
        return .visitChildren
    }
    override func visitPost(_ node: ExtensionDeclSyntax) { leaveType() }

    func isStaticDecl(_ modifiers: DeclModifierListSyntax) -> Bool {
        modifiers.contains { $0.name.text == "static" || $0.name.text == "class" }
    }

    func enterFunction(id: SyntaxIdentifier, params: FunctionParameterClauseSyntax?, generics g: GenericParameterClauseSyntax?,
                       returns: TypeSyntax?, isStatic: Bool) {
        var gen: [String: TypeSyntax?] = [:]
        for p in g?.parameters ?? [] { gen[p.name.text] = p.inheritedType }
        genericsStack.append(gen)
        staticStack.append(isStatic)
        let m = table.declMembers[id]
        fromStack.append(m.map { $0.kind == "init" ? ($0.owner?.key ?? $0.key) : $0.key } ?? fromStack.last ?? nil)
        var scope: [String: Local] = [:]
        for p in params?.parameters ?? [] {
            let name = (p.secondName ?? p.firstName).text
            scope[name] = Local(type: convertHere(p.type), isParam: true)
        }
        scopes.append(scope)
        returnStack.append(convertHere(returns))
    }

    func leaveFunction() {
        genericsStack.removeLast(); staticStack.removeLast(); fromStack.removeLast(); scopes.removeLast(); returnStack.removeLast()
    }

    override func visit(_ node: FunctionDeclSyntax) -> SyntaxVisitorContinueKind {
        enterFunction(id: node.id, params: node.signature.parameterClause, generics: node.genericParameterClause,
                      returns: node.signature.returnClause?.type, isStatic: isStaticDecl(node.modifiers))
        return .visitChildren
    }
    override func visitPost(_ node: FunctionDeclSyntax) { leaveFunction() }
    override func visit(_ node: InitializerDeclSyntax) -> SyntaxVisitorContinueKind {
        enterFunction(id: node.id, params: node.signature.parameterClause, generics: node.genericParameterClause, returns: nil, isStatic: false)
        return .visitChildren
    }
    override func visitPost(_ node: InitializerDeclSyntax) { leaveFunction() }
    override func visit(_ node: SubscriptDeclSyntax) -> SyntaxVisitorContinueKind {
        enterFunction(id: node.id, params: node.parameterClause, generics: node.genericParameterClause,
                      returns: node.returnClause.type, isStatic: isStaticDecl(node.modifiers))
        return .visitChildren
    }
    override func visitPost(_ node: SubscriptDeclSyntax) { leaveFunction() }
    override func visit(_ node: DeinitializerDeclSyntax) -> SyntaxVisitorContinueKind {
        enterFunction(id: node.id, params: nil, generics: nil, returns: nil, isStatic: false); return .visitChildren
    }
    override func visitPost(_ node: DeinitializerDeclSyntax) { leaveFunction() }

    override func visit(_ node: PatternBindingSyntax) -> SyntaxVisitorContinueKind {
        if let m = table.declMembers[node.id] {
            fromStack.append(m.key)
            if let v = node.parent?.parent?.as(VariableDeclSyntax.self) { staticStack.append(isStaticDecl(v.modifiers)) } else { staticStack.append(false) }
            returnStack.append(typeOf(m, called: false, receiver: nil))
        }
        return .visitChildren
    }
    override func visitPost(_ node: PatternBindingSyntax) {
        if table.declMembers[node.id] != nil { fromStack.removeLast(); staticStack.removeLast(); returnStack.removeLast() }
    }

    override func visit(_ node: AccessorBlockSyntax) -> SyntaxVisitorContinueKind {
        depth += 1
        var scope: [String: Local] = [:]
        if let binding = node.parent?.as(PatternBindingSyntax.self) {
            let t = binding.typeAnnotation.flatMap { convertHere($0.type) }
            scope["newValue"] = Local(type: t, isParam: true)
            scope["oldValue"] = Local(type: t, isParam: true)
        }
        scopes.append(scope)
        return .visitChildren
    }
    override func visitPost(_ node: AccessorBlockSyntax) { depth -= 1; scopes.removeLast() }

    override func visit(_ node: CodeBlockSyntax) -> SyntaxVisitorContinueKind {
        depth += 1
        scopes.append(pendingBindings.removeValue(forKey: node.id) ?? [:])
        return .visitChildren
    }
    override func visitPost(_ node: CodeBlockSyntax) { depth -= 1; scopes.removeLast() }

    override func visit(_ node: ClosureExprSyntax) -> SyntaxVisitorContinueKind {
        depth += 1
        var scope: [String: Local] = [:]
        var element: TRef?
        // A closure over the elements of a collection: `items.forEach { $0.run() }`.
        var callNode: FunctionCallExprSyntax?
        if let call = node.parent?.as(FunctionCallExprSyntax.self) { callNode = call }
        else if let call = node.parent?.parent?.parent?.as(FunctionCallExprSyntax.self) { callNode = call }
        if let call = callNode, call.calledExpression.as(DeclReferenceExprSyntax.self)?.baseName.text == "Prop" {
            propClosures += 1
            propClosureIds.insert(node.id)
        }
        if let call = callNode, let m = call.calledExpression.as(MemberAccessExprSyntax.self), let base = m.base,
           closureOverElements.contains(m.declName.baseName.text) {
            let t = infer(base)
            if case .array(let e)? = t { element = e }
            else if case .dict(let k, let v)? = t { element = .tuple([k, v]) }
            else if m.declName.baseName.text == "map" || m.declName.baseName.text == "flatMap" { element = t }
        }
        if let element {
            scope["$0"] = Local(type: element, isParam: true)
            if case .tuple(let parts) = element {
                for (i, p) in parts.enumerated() { scope["$\(i)"] = Local(type: p, isParam: true) }
            }
        }
        switch node.signature?.parameterClause {
        case .simpleInput(let list)?:
            for (i, p) in list.enumerated() {
                var t: TRef? = i == 0 ? element : nil
                if case .tuple(let parts)? = element, list.count > 1, i < parts.count { t = parts[i] }
                scope[p.name.text] = Local(type: t, isParam: true)
            }
        case .parameterClause(let clause)?:
            for (i, p) in clause.parameters.enumerated() {
                let t = p.type.flatMap { convertHere($0) } ?? (i == 0 ? element : nil)
                scope[(p.secondName ?? p.firstName).text] = Local(type: t, isParam: true)
            }
        case nil: break
        }
        scopes.append(scope)
        returnStack.append(nil)
        return .visitChildren
    }
    override func visitPost(_ node: ClosureExprSyntax) {
        depth -= 1; scopes.removeLast(); returnStack.removeLast()
        if propClosureIds.remove(node.id) != nil { propClosures -= 1 }
    }

    override func visit(_ node: ForStmtSyntax) -> SyntaxVisitorContinueKind {
        let element = elementOf(infer(node.sequence))
        var scope: [String: Local] = [:]
        bind(node.pattern, element, into: &scope)
        scopes.append(scope)
        return .visitChildren
    }
    override func visitPost(_ node: ForStmtSyntax) { scopes.removeLast() }

    func bind(_ pattern: PatternSyntax, _ type: TRef?, into scope: inout [String: Local]) {
        if let id = pattern.as(IdentifierPatternSyntax.self) { scope[id.identifier.text] = Local(type: type, isParam: false) }
        else if let tuple = pattern.as(TuplePatternSyntax.self) {
            for (i, el) in tuple.elements.enumerated() {
                var t: TRef?
                if case .tuple(let parts)? = type, i < parts.count { t = parts[i] }
                bind(el.pattern, t, into: &scope)
            }
        } else if let b = pattern.as(ValueBindingPatternSyntax.self) { bind(b.pattern, type, into: &scope) }
    }

    override func visitPost(_ node: VariableDeclSyntax) {
        // Locals: a declaration inside a function body.
        guard depth > 0, node.parent?.is(MemberBlockItemSyntax.self) == false else { return }
        for binding in node.bindings where table.declMembers[binding.id] == nil {
            let t = binding.typeAnnotation.flatMap { convertHere($0.type) } ?? binding.initializer.flatMap { infer($0.value) }
            if scopes.isEmpty { scopes.append([:]) }
            bind(binding.pattern, t, into: &scopes[scopes.count - 1])
        }
    }

    override func visitPost(_ node: OptionalBindingConditionSyntax) {
        guard let id = node.pattern.as(IdentifierPatternSyntax.self) else { return }
        let name = id.identifier.text
        if name == "self" { return }
        var t: TRef?
        if let a = node.typeAnnotation { t = convertHere(a.type) }
        else if let v = node.initializer?.value { t = infer(v) }
        else if case .local(let l) = resolveName(name, labels: nil) { t = l.type }
        else if case .member(let m) = resolveName(name, labels: nil) {
            // `if let name` reads the property of the same name.
            t = typeOf(m, called: false, receiver: nil)
            record(m.key, at: id.identifier, access: "read")
        }
        // An `if` or `while` binding lives in its body; a `guard` binding in the rest of the enclosing block.
        if let body = node.parent?.parent?.parent.flatMap({ $0.as(IfExprSyntax.self)?.body ?? $0.as(WhileStmtSyntax.self)?.body }) {
            pendingBindings[body.id, default: [:]][name] = Local(type: t, isParam: false)
            return
        }
        if scopes.isEmpty { scopes.append([:]) }
        scopes[scopes.count - 1][name] = Local(type: t, isParam: false)
    }

    // MARK: References

    func record(_ target: String, at token: TokenSyntax, access: String, onLocal: Bool = false, jsx: Bool = false, handedOver: Bool = false) {
        if table.target.isTest { return }
        let (line, column) = file.lineColumn(token.positionAfterSkippingLeadingTrivia)
        // Swift runs no file's code on load: globals and statics start on first use, members in an init. Only the
        // top-level code of main.swift runs at once.
        let eager = depth == 0 && typeStack.isEmpty && file.isMain
        references.append(MReference(target: target, from: fromStack.last ?? nil, module: file.module, file: file.path,
                                     line: line, column: column, access: access, inFunction: !eager,
                                     inDecorator: propClosures > 0 && (access == "write" || access == "mutate"),
                                     onLocal: onLocal, jsx: jsx, handedOver: handedOver))
        stats.references += 1
    }

    func isValueType(_ t: TRef?) -> Bool {
        switch t {
        case .array?, .dict?, .tuple?: return true
        case .nominal(let n)?: return n.kind == "struct" || n.kind == "enum"
        default: return false
        }
    }

    /// How an expression that names an item uses it.
    func access(of expr: ExprSyntax, valueType: () -> Bool) -> (String, Bool) {
        let me = Syntax(expr)
        if let call = me.parent?.as(FunctionCallExprSyntax.self), call.calledExpression.id == me.id { return ("call", false) }
        var top = me
        var isTop = true
        var mutatingCall = false
        while let p = top.parent {
            if let m = p.as(MemberAccessExprSyntax.self), m.base?.id == top.id {
                if isTop, let call = p.parent?.as(FunctionCallExprSyntax.self), call.calledExpression.id == p.id {
                    mutatingCall = mutatingNames.contains(m.declName.baseName.text)
                    break
                }
                top = p; isTop = false
            } else if p.is(OptionalChainingExprSyntax.self) || p.is(ForceUnwrapExprSyntax.self) {
                top = p
            } else if let s = p.as(SubscriptCallExprSyntax.self), s.calledExpression.id == top.id {
                top = p; isTop = false
            } else { break }
        }
        let onLocal = chainRootIsLocal(expr)
        if mutatingCall { return (valueType() ? "mutate" : "read", onLocal) }
        if let i = top.parent?.as(InfixOperatorExprSyntax.self), i.leftOperand.id == top.id {
            if i.operator.is(AssignmentExprSyntax.self) {
                return (isTop ? "write" : (valueType() ? "mutate" : "read"), onLocal)
            }
            if let op = i.operator.as(BinaryOperatorExprSyntax.self), op.operator.text.hasSuffix("="),
               !["==", "!=", "<=", ">=", "===", "!=="].contains(op.operator.text) {
                return (isTop ? "mutate" : (valueType() ? "mutate" : "read"), onLocal)
            }
        }
        if top.parent?.is(InOutExprSyntax.self) == true { return (isTop || valueType() ? "mutate" : "read", onLocal) }
        return ("read", false)
    }

    func chainRootIsLocal(_ expr: ExprSyntax) -> Bool {
        var e: ExprSyntax? = expr
        while let current = e {
            if let m = current.as(MemberAccessExprSyntax.self) { e = m.base; continue }
            if let o = current.as(OptionalChainingExprSyntax.self) { e = o.expression; continue }
            if let f = current.as(ForceUnwrapExprSyntax.self) { e = f.expression; continue }
            if let s = current.as(SubscriptCallExprSyntax.self) { e = s.calledExpression; continue }
            // A value reached from a local, from self or from the own type's statics is the function's own copy or its
            // type's own state: writing into it changes nobody else's object.
            if let d = current.as(DeclReferenceExprSyntax.self) {
                let n = d.baseName.text
                if d.baseName.tokenKind == .keyword(.self) || d.baseName.tokenKind == .keyword(.Self) { return true }
                if let l = lookupLocal(n) { return !l.isParam }
                if let first = n.first, first.isLowercase { return true }
                return typeStack.contains { $0?.name == n }
            }
            return false
        }
        return false
    }

    func isHandedOver(_ expr: ExprSyntax) -> Bool {
        guard let parent = expr.parent else { return false }
        if let arg = parent.as(LabeledExprSyntax.self), arg.parent?.parent?.is(FunctionCallExprSyntax.self) == true { return true }
        return parent.is(ArrayElementSyntax.self)
    }

    func emitMember(_ m: MemberInfo, expr: ExprSyntax, token: TokenSyntax) {
        let (acc, onLocal) = access(of: expr) { isValueType(typeOf(m, called: false, receiver: nil)) }
        if acc == "write" { countWrite(expr) }
        record(m.key, at: token, access: acc, onLocal: onLocal, handedOver: acc == "read" && isHandedOver(expr))
    }

    func emitType(_ t: TypeInfo, expr: ExprSyntax, token: TokenSyntax) {
        guard let key = t.key, t.kind != "external" else { return }
        var (acc, _) = access(of: expr) { false }
        if let call = expr.parent?.as(MemberAccessExprSyntax.self), call.declName.baseName.text == "init" { acc = "call" }
        record(key, at: token, access: acc, jsx: acc == "call" && isView(t), handedOver: acc == "read" && isHandedOver(expr))
        if acc == "call" { countMemberwise(t, expr: expr) }
    }

    // MARK: Counts for the open questions (stderr only)

    /// A write of a closure (`x.onY = { }`) and a write inside an Expo `Prop("name") { view, value in }` closure.
    func countWrite(_ expr: ExprSyntax) {
        var top = Syntax(expr)
        while let p = top.parent, p.is(MemberAccessExprSyntax.self) || p.is(OptionalChainingExprSyntax.self) { top = p }
        if let i = top.parent?.as(InfixOperatorExprSyntax.self), i.rightOperand.is(ClosureExprSyntax.self) {
            stats.closureWrites += 1
        }
        var node: Syntax? = Syntax(expr)
        while let current = node {
            if current.is(ClosureExprSyntax.self), let call = current.parent?.as(FunctionCallExprSyntax.self)
                ?? current.parent?.parent?.parent?.as(FunctionCallExprSyntax.self),
               let name = call.calledExpression.as(DeclReferenceExprSyntax.self)?.baseName.text, name == "Prop" {
                stats.propWrites += 1
                return
            }
            node = current.parent
        }
    }

    /// A struct built with its memberwise init: each labelled argument sets a stored field no reference records.
    func countMemberwise(_ t: TypeInfo, expr: ExprSyntax) {
        guard t.kind == "struct", let call = expr.parent?.as(FunctionCallExprSyntax.self), call.calledExpression.id == expr.id
        else { return }
        let labels = call.arguments.compactMap { $0.label?.text }
        if labels.isEmpty { return }
        let inits = t.members["init"] ?? []
        if inits.contains(where: { $0.labels == labels }) { return }
        stats.memberwiseCalls += 1
        stats.memberwiseLabels += labels.count
    }

    override func visit(_ node: DeclReferenceExprSyntax) -> SyntaxVisitorContinueKind {
        if let m = node.parent?.as(MemberAccessExprSyntax.self), m.declName.id == node.id { return .visitChildren }
        if node.parent?.is(KeyPathPropertyComponentSyntax.self) == true { return .visitChildren }
        switch node.baseName.tokenKind {
        case .identifier, .dollarIdentifier: break
        case .keyword(.Self):
            // `Self.limit` and `Self(...)` use the enclosing type.
            if let t = currentType, t.kind != "external" { emitType(t, expr: ExprSyntax(node), token: node.baseName) }
            return .visitChildren
        default: return .visitChildren
        }
        stats.nameSites += 1
        let call = node.parent?.as(FunctionCallExprSyntax.self).flatMap { $0.calledExpression.id == node.id ? $0 : nil }
        switch resolveName(node.baseName.text, labels: callLabels(call)) {
        case .member(let m):
            stats.nameResolved += 1
            if m.kind == "init" { return .visitChildren }
            emitMember(m, expr: ExprSyntax(node), token: node.baseName)
        case .type(let t):
            stats.nameResolved += 1
            emitType(t, expr: ExprSyntax(node), token: node.baseName)
        case .global(let g):
            stats.nameResolved += 1
            emitMember(g, expr: ExprSyntax(node), token: node.baseName)
        case .local: stats.nameResolved += 1
        case .externalType: stats.nameResolved += 1
        case .none:
            debug.append("name \(file.path):\(file.lineColumn(node.positionAfterSkippingLeadingTrivia).0) \(node.baseName.text)")
        }
        return .visitChildren
    }

    override func visit(_ node: MemberAccessExprSyntax) -> SyntaxVisitorContinueKind {
        let name = node.declName.baseName.text
        if name == "self" || name == "init" || name.first?.isNumber == true { return .visitChildren }
        if node.base == nil { stats.implicitSites += 1 } else { stats.memberSites += 1 }
        let call = node.parent?.as(FunctionCallExprSyntax.self).flatMap { $0.calledExpression.id == node.id ? $0 : nil }
        let receiver: TRef?
        if let base = node.base { receiver = infer(base) } else { receiver = contextualType(ExprSyntax(node)).map { .meta($0) } }
        if node.base != nil, receiver != nil { stats.baseKnown += 1 }
        var inRepo = false
        var stripped = name
        if stripped.hasPrefix("$") { stripped = String(stripped.dropFirst()) }
        switch receiver {
        case .meta(let inner)?:
            if case .nominal(let t) = inner, let n = t.nested[name] {
                inRepo = true
                emitType(n, expr: ExprSyntax(node), token: node.declName.baseName)
                break
            }
            if let m = member(of: inner, stripped, isStatic: true, labels: callLabels(call)) {
                inRepo = true
                if m.kind != "init" { emitMember(m, expr: ExprSyntax(node), token: node.declName.baseName) }
            } else if case .nominal = inner { inRepo = true }
        case let r?:
            if let m = member(of: r, stripped, isStatic: false, labels: callLabels(call)) {
                inRepo = true
                emitMember(m, expr: ExprSyntax(node), token: node.declName.baseName)
            } else if case .nominal = r { inRepo = true }
        case nil: break
        }
        if node.base != nil && inRepo { stats.baseInRepo += 1 }
        if node.base == nil, inRepo { stats.implicitResolved += 1 }
        if references.last?.line == file.lineColumn(node.declName.baseName.positionAfterSkippingLeadingTrivia).0,
           references.last?.column == file.lineColumn(node.declName.baseName.positionAfterSkippingLeadingTrivia).1 {
            stats.memberResolved += 1
        } else if node.base != nil && receiver == nil {
            debug.append("member \(file.path):\(file.lineColumn(node.positionAfterSkippingLeadingTrivia).0) \(node.trimmedDescription.prefix(80).replacingOccurrences(of: "\n", with: " "))")
        }
        return .visitChildren
    }

    override func visit(_ node: IdentifierTypeSyntax) -> SyntaxVisitorContinueKind {
        let name = node.name.text
        if generics[name] != nil || name == "Self" { return .visitChildren }
        if let t = lookupTypeName(name, lexical: currentType), t.kind != "external", let key = t.key {
            record(key, at: node.name, access: "type")
        }
        return .visitChildren
    }

    override func visit(_ node: MemberTypeSyntax) -> SyntaxVisitorContinueKind {
        if case .nominal(let b)? = convertHere(node.baseType), let n = b.nested[node.name.text], let key = n.key {
            record(key, at: node.name, access: "type")
        }
        return .visitChildren
    }

    override func visit(_ node: KeyPathExprSyntax) -> SyntaxVisitorContinueKind {
        var current: TRef? = node.root.flatMap { convertHere($0) } ?? currentType.map { .nominal($0) }
        if node.root == nil {
            // `\.name` with no root: the context decides; `self`'s type is the common case in views.
            current = nil
        }
        for component in node.components {
            guard case .property(let p) = component.component else { current = nil; continue }
            let name = p.declName.baseName.text
            if let m = member(of: current, name, isStatic: false, labels: nil) {
                record(m.key, at: p.declName.baseName, access: "read")
                current = typeOf(m, called: false, receiver: current)
            } else { current = nil }
        }
        return .visitChildren
    }
}
