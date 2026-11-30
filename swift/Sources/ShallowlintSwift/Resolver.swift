import Foundation
import SwiftSyntax

struct Local {
    var type: TRef?
    var isParam: Bool
}

struct Stats {
    var memberSites = 0
    var implicitSites = 0
    var baseKnown = 0
    var baseInRepo = 0
    var memberResolved = 0
    var implicitResolved = 0
    var nameSites = 0
    var nameResolved = 0
    var references = 0
    var closureWrites = 0
    var propWrites = 0
    var memberwiseCalls = 0
    var memberwiseLabels = 0
    mutating func add(_ o: Stats) {
        closureWrites += o.closureWrites; propWrites += o.propWrites; memberwiseCalls += o.memberwiseCalls
        memberwiseLabels += o.memberwiseLabels
        memberSites += o.memberSites; implicitSites += o.implicitSites; baseKnown += o.baseKnown; baseInRepo += o.baseInRepo
        memberResolved += o.memberResolved; implicitResolved += o.implicitResolved; nameSites += o.nameSites
        nameResolved += o.nameResolved; references += o.references
    }
}

let mutatingNames: Set<String> = ["append", "insert", "remove", "removeAll", "removeFirst", "removeLast", "removeValue",
                                  "sort", "reverse", "shuffle", "popLast", "updateValue", "merge", "formUnion",
                                  "subtract", "removeSubrange", "replaceSubrange", "swapAt", "toggle", "contentsOf"]
let elementKeepers: Set<String> = ["filter", "sorted", "reversed", "shuffled", "prefix", "suffix", "dropFirst", "dropLast"]
let elementPickers: Set<String> = ["first", "last", "randomElement", "min", "max", "popLast", "removeFirst", "removeLast"]
let closureOverElements: Set<String> = ["forEach", "map", "compactMap", "flatMap", "filter", "first", "contains",
                                        "allSatisfy", "sorted", "min", "max", "firstIndex", "lastIndex", "last",
                                        "partition", "removeAll", "drop", "prefix"]

class Resolver: SyntaxVisitor {
    let table: SymbolTable
    private(set) var file: SourceFile!
    // What the walk is inside: changed only through the push and pop operations below.
    private var scopes: [[String: Local]] = []
    private var typeStack: [TypeInfo?] = []
    private var staticStack: [Bool] = [false]
    private var fromStack: [String?] = []
    private var genericsStack: [[String: TypeSyntax?]] = []
    private var returnStack: [TRef?] = []
    private var memo: [SyntaxIdentifier: TRef?] = [:]

    init(table: SymbolTable) {
        self.table = table
        super.init(viewMode: .sourceAccurate)
    }

    func run(_ file: SourceFile) {
        self.file = file
        scopes = []; typeStack = []; fromStack = []; genericsStack = []; returnStack = []
        walk(file.tree)
    }

    // MARK: What the walk is inside

    /// The item the code being walked belongs to: its function, property or type.
    var from: String? { fromStack.last ?? nil }

    /// The walk is outside every type declaration.
    var outsideTypes: Bool { typeStack.isEmpty }

    /// One of the types the walk is inside is named name.
    func inside(typeNamed name: String) -> Bool { typeStack.contains { $0?.name == name } }

    func pushType(_ t: TypeInfo?, from key: String?) {
        typeStack.append(t)
        fromStack.append(key)
        genericsStack.append(t?.generics ?? [:])
        staticStack.append(false)
    }

    func popType() {
        typeStack.removeLast(); fromStack.removeLast(); genericsStack.removeLast(); staticStack.removeLast()
    }

    /// Enters a function whose code belongs to key, or to the enclosing item when it has none: its generic parameters
    /// come first, so its parameters' types resolve against them.
    func pushFunction(from key: String?, params: FunctionParameterClauseSyntax?, generics: [String: TypeSyntax?],
                      returns: TypeSyntax?, isStatic: Bool) {
        genericsStack.append(generics)
        staticStack.append(isStatic)
        fromStack.append(key ?? from)
        var scope: [String: Local] = [:]
        for p in params?.parameters ?? [] {
            let name = (p.secondName ?? p.firstName).text
            scope[name] = Local(type: convertHere(p.type), isParam: true)
        }
        scopes.append(scope)
        returnStack.append(convertHere(returns))
    }

    func popFunction() {
        genericsStack.removeLast(); staticStack.removeLast(); fromStack.removeLast(); scopes.removeLast(); returnStack.removeLast()
    }

    /// Enters a stored or computed property: its accessors' code belongs to it.
    func pushProperty(_ m: MemberInfo, isStatic: Bool) {
        fromStack.append(m.key)
        staticStack.append(isStatic)
        returnStack.append(typeOf(m, called: false, receiver: nil))
    }

    func popProperty() { fromStack.removeLast(); staticStack.removeLast(); returnStack.removeLast() }

    /// Enters a closure: its own parameters, and its own returns.
    func pushClosure(_ scope: [String: Local]) {
        scopes.append(scope)
        returnStack.append(nil)
    }

    func popClosure() { scopes.removeLast(); returnStack.removeLast() }

    func pushScope(_ scope: [String: Local] = [:]) { scopes.append(scope) }

    func popScope() { scopes.removeLast() }

    /// Declares the names a pattern binds in the innermost scope.
    func declare(_ pattern: PatternSyntax, _ type: TRef?) {
        if scopes.isEmpty { scopes.append([:]) }
        bind(pattern, type, into: &scopes[scopes.count - 1])
    }

    /// Declares a local in the innermost scope.
    func declare(_ name: String, _ type: TRef?) {
        if scopes.isEmpty { scopes.append([:]) }
        scopes[scopes.count - 1][name] = Local(type: type, isParam: false)
    }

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

    // MARK: Type names

    var generics: [String: TypeSyntax?] {
        var all: [String: TypeSyntax?] = [:]
        for g in genericsStack { all.merge(g) { $1 } }
        return all
    }

    func lookupTypeName(_ name: String, lexical: TypeInfo?) -> TypeInfo? {
        var t = lexical
        while let current = t {
            if current.name == name && current.outer == nil && !current.isExternal { return current }
            if let n = current.nested[name] { return n }
            // Nested types of supertypes are visible too.
            for case .nominal(let s) in inheritedOf(current) { if let n = s.nested[name] { return n } }
            t = current.outer
        }
        if let t = table.fileTypes[file.path]?[name] { return t }
        if let t = table.topTypes[name], !t.isFilePrivate || t.file?.path == file.path { return t }
        for other in table.imported {
            if let t = other.topTypes[name], t.isExternal || table.sees(other, type: t) { return t }
        }
        return nil
    }

    func convert(_ syntax: TypeSyntax?, lexical: TypeInfo?, generics: [String: TypeSyntax?], depth: Int = 0) -> TRef? {
        guard let syntax, depth < 12 else { return nil }
        if let id = syntax.as(IdentifierTypeSyntax.self) {
            let name = id.name.text
            let args: [TypeSyntax] = id.genericArgumentClause?.arguments.compactMap {
                if case .type(let t) = $0.argument { return t } else { return nil }
            } ?? []
            if let g = generics[name] {
                return convert(g, lexical: lexical, generics: [:], depth: depth + 1)
            }
            switch name {
            case "Self": return lexical.map { .nominal($0) }
            case "Array", "Set", "ArraySlice", "ContiguousArray":
                return .array(convert(args.first, lexical: lexical, generics: generics, depth: depth + 1) ?? .external("?"))
            case "Optional", "Binding", "State", "Published", "StateObject", "ObservedObject", "Bindable", "FocusState",
                 "Box", "Weak", "Lazy", "AsyncStream", "CurrentValueSubject", "PassthroughSubject":
                if let first = args.first { return convert(first, lexical: lexical, generics: generics, depth: depth + 1) }
            case "Dictionary":
                if args.count == 2 {
                    return .dict(convert(args[0], lexical: lexical, generics: generics, depth: depth + 1) ?? .external("?"),
                                 convert(args[1], lexical: lexical, generics: generics, depth: depth + 1) ?? .external("?"))
                }
            default: break
            }
            if let t = lookupTypeName(name, lexical: lexical) {
                if t.isAlias {
                    return convert(t.aliasOf, lexical: t.outer, generics: [:], depth: depth + 1)
                }
                return .nominal(t)
            }
            return .external(name)
        }
        if let m = syntax.as(MemberTypeSyntax.self) {
            let base = convert(m.baseType, lexical: lexical, generics: generics, depth: depth + 1)
            if case .nominal(let b)? = base, let n = b.nested[m.name.text] {
                if n.isAlias { return convert(n.aliasOf, lexical: n.outer, generics: [:], depth: depth + 1) }
                return .nominal(n)
            }
            return .external(m.trimmedDescription)
        }
        if let o = syntax.as(OptionalTypeSyntax.self) { return convert(o.wrappedType, lexical: lexical, generics: generics, depth: depth + 1) }
        if let o = syntax.as(ImplicitlyUnwrappedOptionalTypeSyntax.self) { return convert(o.wrappedType, lexical: lexical, generics: generics, depth: depth + 1) }
        if let a = syntax.as(ArrayTypeSyntax.self) { return .array(convert(a.element, lexical: lexical, generics: generics, depth: depth + 1) ?? .external("?")) }
        if let d = syntax.as(DictionaryTypeSyntax.self) {
            return .dict(convert(d.key, lexical: lexical, generics: generics, depth: depth + 1) ?? .external("?"),
                         convert(d.value, lexical: lexical, generics: generics, depth: depth + 1) ?? .external("?"))
        }
        if let s = syntax.as(SomeOrAnyTypeSyntax.self) { return convert(s.constraint, lexical: lexical, generics: generics, depth: depth + 1) }
        if let a = syntax.as(AttributedTypeSyntax.self) { return convert(a.baseType, lexical: lexical, generics: generics, depth: depth + 1) }
        if let c = syntax.as(CompositionTypeSyntax.self) {
            for e in c.elements { if let r = convert(e.type, lexical: lexical, generics: generics, depth: depth + 1), case .nominal = r { return r } }
            return nil
        }
        if let t = syntax.as(TupleTypeSyntax.self) {
            if t.elements.count == 1 { return convert(t.elements.first!.type, lexical: lexical, generics: generics, depth: depth + 1) }
            return .tuple(t.elements.map { convert($0.type, lexical: lexical, generics: generics, depth: depth + 1) })
        }
        if let f = syntax.as(FunctionTypeSyntax.self) { return .function(convert(f.returnClause.type, lexical: lexical, generics: generics, depth: depth + 1)) }
        if let m = syntax.as(MetatypeTypeSyntax.self) { return convert(m.baseType, lexical: lexical, generics: generics, depth: depth + 1).map { .meta($0) } }
        return nil
    }

    func convertHere(_ syntax: TypeSyntax?) -> TRef? { convert(syntax, lexical: currentType, generics: generics) }

    var currentType: TypeInfo? { typeStack.last ?? nil }

    func inheritedOf(_ t: TypeInfo) -> [TRef] {
        t.supertypes { convert($0, lexical: $1, generics: $2) }
    }

    func isView(_ t: TypeInfo) -> Bool {
        t.isView { convert($0, lexical: $1, generics: $2) }
    }

    // MARK: Members

    /// Finds a member in a type, its extensions and its supertypes.
    func findMember(_ t: TypeInfo, _ name: String, isStatic: Bool?, labels: [String]?, seen: inout Set<ObjectIdentifier>) -> MemberInfo? {
        if !seen.insert(ObjectIdentifier(t)).inserted { return nil }
        if t.isAlias, case .nominal(let real)? = convert(t.aliasOf, lexical: t.outer, generics: [:]) {
            return findMember(real, name, isStatic: isStatic, labels: labels, seen: &seen)
        }
        if case let list = t.members(named: name), !list.isEmpty {
            var candidates = list
            if let isStatic {
                let filtered = candidates.filter { $0.isStatic == isStatic || $0.kind == "case" }
                if !filtered.isEmpty { candidates = filtered }
            }
            if let labels, candidates.count > 1 {
                if let exact = candidates.first(where: { $0.labels == labels }) { return exact }
            }
            // A name that is not called is the property, not a method of the same name.
            if labels == nil, candidates.count > 1, let value = candidates.first(where: { $0.kind != "method" }) { return value }
            return candidates.first
        }
        for case .nominal(let s) in inheritedOf(t) {
            if let m = findMember(s, name, isStatic: isStatic, labels: labels, seen: &seen) { return m }
        }
        // An external supertype the repository extends (`extension View { ... }`).
        for case .external(let n) in inheritedOf(t) {
            if let e = table.topTypes[n], e.isExternal, let m = findMember(e, name, isStatic: isStatic, labels: labels, seen: &seen) { return m }
        }
        return nil
    }

    func member(of type: TRef?, _ name: String, isStatic: Bool, labels: [String]?) -> MemberInfo? {
        guard let type else { return nil }
        var seen = Set<ObjectIdentifier>()
        switch type {
        case .nominal(let t): return findMember(t, name, isStatic: isStatic, labels: labels, seen: &seen)
        case .external(let n):
            if let e = lookupTypeName(n, lexical: nil), e.isExternal { return findMember(e, name, isStatic: isStatic, labels: labels, seen: &seen) }
            return nil
        case .meta(let inner): return member(of: inner, name, isStatic: true, labels: labels)
        case .array:
            if let e = table.topTypes["Array"] ?? table.topTypes["Collection"] ?? table.topTypes["Sequence"] { return findMember(e, name, isStatic: isStatic, labels: labels, seen: &seen) }
            return nil
        default: return nil
        }
    }

    /// The type a member gives, read (`call == false`) or called.
    func typeOf(_ m: MemberInfo, called: Bool, receiver: TRef?) -> TRef? {
        switch m.kind {
        case "case": return m.owner.map { .nominal($0) }
        case "init": return m.owner.map { .nominal($0) }
        case "method", "subscript":
            if !called && m.kind == "method" { return nil }
            if m.typeSyntax?.trimmedDescription == "Self" { return receiver }
            return convert(m.typeSyntax, lexical: m.lexical, generics: m.generics.merging(m.owner?.generics ?? [:]) { a, _ in a })
        default:
            var t: TRef?
            if let cached = m.cachedType { t = cached } else if m.resolving { return nil } else {
                m.resolving = true
                if let s = m.typeSyntax { t = convert(s, lexical: m.lexical, generics: m.owner?.generics ?? [:]) }
                else if let e = m.initExpr { t = inferDetached(e, selfType: m.owner) }
                m.resolving = false
                m.cachedType = .some(t)
            }
            if called, case .function(let r)? = t { return r }
            return t
        }
    }

    /// Infers an expression outside the current function: a property initializer read from elsewhere.
    func inferDetached(_ e: ExprSyntax, selfType: TypeInfo?) -> TRef? {
        let saved = (scopes, typeStack, genericsStack, staticStack)
        scopes = []; typeStack = [selfType]; genericsStack = []; staticStack = [false]
        defer { (scopes, typeStack, genericsStack, staticStack) = saved }
        return infer(e)
    }

    // MARK: Inference

    func lookupLocal(_ name: String) -> Local? {
        for scope in scopes.reversed() { if let l = scope[name] { return l } }
        return nil
    }

    func elementOf(_ t: TRef?) -> TRef? {
        switch t {
        case .array(let e)?: return e
        case .dict(let k, let v)?: return .tuple([k, v])
        case .nominal(let n)?:
            // A collection type of the repository: its subscript or iterator element is unknown here.
            _ = n; return nil
        default: return nil
        }
    }

    func infer(_ e: ExprSyntax) -> TRef? {
        if let cached = memo[e.id] { return cached }
        memo[e.id] = .some(nil)
        let r = inferUncached(e)
        memo[e.id] = .some(r)
        return r
    }

    /// Resolves a bare name: a local, a member of self, a type, a global.
    enum NameTarget { case local(Local), member(MemberInfo), type(TypeInfo), externalType(String), global(MemberInfo), none }

    func resolveName(_ raw: String, labels: [String]?) -> NameTarget {
        var name = raw
        if name.hasPrefix("$") && name.count > 1 && !name.dropFirst().allSatisfy(\.isNumber) { name = String(name.dropFirst()) }
        if let l = lookupLocal(name) { return .local(l) }
        if let t = currentType {
            var seen = Set<ObjectIdentifier>()
            if let m = findMember(t, name, isStatic: nil, labels: labels, seen: &seen) { return .member(m) }
            if name.hasPrefix("_"), let m = findMember(t, String(name.dropFirst()), isStatic: nil, labels: labels, seen: &seen) { return .member(m) }
        }
        if let t = lookupTypeName(name, lexical: currentType), !t.isExternal { return .type(t) }
        if let list = visibleGlobals(name), let g = list.first { return .global(exactOverload(list, labels) ?? g) }
        for other in table.imported {
            let list = other.globals[name]?.filter { table.sees(other, global: $0) } ?? []
            if let g = list.first { return .global(exactOverload(list, labels) ?? g) }
        }
        if name.first?.isUppercase == true { return .externalType(name) }
        return .none
    }

    /// The static members of a name that extensions pinning `Self` declare, in the target and the ones it imports.
    func selfStatics(_ name: String) -> [(member: MemberInfo, selfType: TypeSyntax, lexical: TypeInfo?)] {
        var found = table.selfStatics[name] ?? []
        for other in table.imported {
            found += (other.selfStatics[name] ?? []).filter { table.sees(other, global: $0.member) }
        }
        return found
    }

    /// The target's globals of a name this file sees: another file's private or fileprivate one is not among them.
    func visibleGlobals(_ name: String) -> [MemberInfo]? {
        let list = table.globals[name]?.filter { !$0.isFilePrivate || $0.file.path == file.path } ?? []
        return list.isEmpty ? nil : list
    }

    /// The one overload of a global function whose argument labels are the call's, when exactly one is. A last
    /// unlabelled argument may be a trailing closure, which fills a labelled parameter too.
    func exactOverload(_ list: [MemberInfo], _ labels: [String]?) -> MemberInfo? {
        guard let labels, list.count > 1 else { return nil }
        let matching = list.filter { m in
            guard m.kind == "method", m.labels.count == labels.count else { return false }
            return zip(m.labels, labels).enumerated().allSatisfy { i, pair in
                pair.0 == pair.1 || (i == labels.count - 1 && pair.1 == "_")
            }
        }
        return matching.count == 1 ? matching[0] : nil
    }

    /// The global functions a use of `g` may go to: `g` alone when it has no overloads or the call's labels pick it,
    /// else every overload — a defaulted argument, a trailing closure for a labelled parameter or a function passed
    /// by name leaves the choice to the type checker, and a use must not be lost.
    func overloads(of g: MemberInfo, labels: [String]?) -> [MemberInfo] {
        guard g.kind == "method" else { return [g] }
        var list = visibleGlobals(g.name) ?? []
        if !list.contains(where: { $0 === g }) {
            list = table.imported.lazy.compactMap { other in
                other.globals[g.name].flatMap { found in found.contains(where: { $0 === g }) ? found : nil }
            }.first ?? [g]
        }
        let methods = list.filter { $0.kind == "method" }
        if methods.count <= 1 || exactOverload(list, labels) != nil { return [g] }
        return methods
    }

    func callLabels(_ call: FunctionCallExprSyntax?) -> [String]? {
        guard let call else { return nil }
        var labels = call.arguments.map { $0.label?.text ?? "_" }
        if call.trailingClosure != nil { labels.append("_") }
        return labels
    }

    func inferUncached(_ e: ExprSyntax) -> TRef? {
        if let d = e.as(DeclReferenceExprSyntax.self) {
            let name = d.baseName.text
            switch d.baseName.tokenKind {
            case .keyword(.self): return currentType.map { (staticStack.last ?? false) ? .meta(.nominal($0)) : .nominal($0) }
            case .keyword(.Self): return currentType.map { .meta(.nominal($0)) }
            default: break
            }
            switch resolveName(name, labels: nil) {
            case .local(let l): return l.type
            case .member(let m): return typeOf(m, called: false, receiver: currentType.map { .nominal($0) })
            case .type(let t):
                if t.isAlias, let r = convert(t.aliasOf, lexical: t.outer, generics: [:]) { return .meta(r) }
                return .meta(.nominal(t))
            case .externalType(let n): return .meta(.external(n))
            case .global(let g): return typeOf(g, called: false, receiver: nil)
            case .none: return nil
            }
        }
        if let s = e.as(SuperExprSyntax.self) {
            _ = s
            return currentType.flatMap { t in inheritedOf(t).first { if case .nominal = $0 { return true } else { return false } } }
        }
        if let m = e.as(MemberAccessExprSyntax.self) {
            let name = m.declName.baseName.text
            let receiver: TRef?
            if let base = m.base { receiver = infer(base) } else { receiver = contextualType(ExprSyntax(m)).map { .meta($0) } }
            if name == "self" { return receiver }
            if name == "init", case .meta(let inner)? = receiver { return .function(inner) }
            if case .meta(let inner)? = receiver {
                if case .nominal(let t) = inner, let n = t.nested[name] {
                    if n.isAlias, let r = convert(n.aliasOf, lexical: n.outer, generics: [:]) { return .meta(r) }
                    return .meta(.nominal(n))
                }
                if let mem = member(of: inner, name, isStatic: true, labels: nil) { return typeOf(mem, called: false, receiver: inner) }
                return nil
            }
            if case .array(let el)? = receiver {
                if elementPickers.contains(name) { return el }
                if elementKeepers.contains(name) { return receiver }
                if name == "indices" || name == "count" || name == "isEmpty" { return nil }
            }
            if case .dict(let k, let v)? = receiver {
                if name == "values" { return .array(v) }
                if name == "keys" { return .array(k) }
            }
            if let mem = member(of: receiver, name, isStatic: false, labels: nil) { return typeOf(mem, called: false, receiver: receiver) }
            return nil
        }
        if let c = e.as(FunctionCallExprSyntax.self) {
            var callee = c.calledExpression
            if let g = callee.as(GenericSpecializationExprSyntax.self) { callee = g.expression }
            if let m = callee.as(MemberAccessExprSyntax.self) {
                let name = m.declName.baseName.text
                let receiver: TRef?
                if let base = m.base { receiver = infer(base) } else { receiver = contextualType(ExprSyntax(c)).map { .meta($0) } }
                if case .meta(let inner)? = receiver {
                    if name == "init" { return inner }
                    if case .nominal(let t) = inner, let n = t.nested[name] { return .nominal(n) }
                    if let mem = member(of: inner, name, isStatic: true, labels: callLabels(c)) { return typeOf(mem, called: true, receiver: inner) }
                    return nil
                }
                if case .array(let el)? = receiver {
                    if elementKeepers.contains(name) { return receiver }
                    if elementPickers.contains(name) { return el }
                    if name == "enumerated" { return .array(.tuple([.external("Int"), el])) }
                    if name == "map" || name == "compactMap" || name == "flatMap" { return closureResult(c, element: el).map { .array($0) } }
                }
                if case .dict(_, let v)? = receiver, name == "mapValues" || name == "filter" { _ = v; return receiver }
                if let mem = member(of: receiver, name, isStatic: false, labels: callLabels(c)) { return typeOf(mem, called: true, receiver: receiver) }
                return nil
            }
            if let d = callee.as(DeclReferenceExprSyntax.self) {
                switch resolveName(d.baseName.text, labels: callLabels(c)) {
                case .type(let t):
                    if t.isAlias { return convert(t.aliasOf, lexical: t.outer, generics: [:]) }
                    return .nominal(t)
                case .externalType(let n): return .external(n)
                case .member(let m): return typeOf(m, called: true, receiver: currentType.map { .nominal($0) })
                case .global(let g): return typeOf(g, called: true, receiver: nil)
                case .local(let l): if case .function(let r)? = l.type { return r }; return nil
                case .none: return nil
                }
            }
            if let a = callee.as(ArrayExprSyntax.self), let first = a.elements.first {
                // `[Foo]()`
                if case .meta(let inner)? = infer(first.expression) { return .array(inner) }
                return nil
            }
            if let t = infer(callee) {
                if case .meta(let inner) = t { return inner }
                if case .function(let r) = t { return r }
            }
            return nil
        }
        if let o = e.as(OptionalChainingExprSyntax.self) { return infer(o.expression) }
        if let f = e.as(ForceUnwrapExprSyntax.self) { return infer(f.expression) }
        if let t = e.as(TryExprSyntax.self) { return infer(t.expression) }
        if let a = e.as(AwaitExprSyntax.self) { return infer(a.expression) }
        if let t = e.as(TupleExprSyntax.self) {
            if t.elements.count == 1 { return infer(t.elements.first!.expression) }
            return .tuple(t.elements.map { infer($0.expression) })
        }
        if let a = e.as(AsExprSyntax.self) { return convertHere(a.type) }
        if let t = e.as(TernaryExprSyntax.self) { return infer(t.thenExpression) ?? infer(t.elseExpression) }
        if let i = e.as(InfixOperatorExprSyntax.self) {
            if let op = i.operator.as(BinaryOperatorExprSyntax.self), op.operator.text == "??" { return infer(i.leftOperand) ?? infer(i.rightOperand) }
            if i.operator.is(AsExprSyntax.self) || i.operator.is(UnresolvedAsExprSyntax.self), let t = i.rightOperand.as(TypeExprSyntax.self) { return convertHere(t.type) }
            return nil
        }
        if let s = e.as(SubscriptCallExprSyntax.self) {
            let base = infer(s.calledExpression)
            switch base {
            case .array(let el)?: return el
            case .dict(_, let v)?: return v
            default:
                if let m = member(of: base, "subscript", isStatic: false, labels: nil) { return typeOf(m, called: true, receiver: base) }
                return nil
            }
        }
        if e.is(StringLiteralExprSyntax.self) { return .external("String") }
        if e.is(IntegerLiteralExprSyntax.self) { return .external("Int") }
        if e.is(FloatLiteralExprSyntax.self) { return .external("Double") }
        if e.is(BooleanLiteralExprSyntax.self) { return .external("Bool") }
        if let a = e.as(ArrayExprSyntax.self) {
            if let first = a.elements.first { return .array(infer(first.expression) ?? .external("?")) }
            return nil
        }
        if let t = e.as(TypeExprSyntax.self) { return convertHere(t.type).map { .meta($0) } }
        if let g = e.as(GenericSpecializationExprSyntax.self) { return infer(g.expression) }
        return nil
    }

    /// The result of a single-expression closure over elements: `items.map { $0.name }`.
    func closureResult(_ call: FunctionCallExprSyntax, element: TRef) -> TRef? {
        guard let closure = call.trailingClosure ?? call.arguments.first?.expression.as(ClosureExprSyntax.self),
              closure.statements.count == 1, let expr = closure.statements.first?.item.as(ExprSyntax.self) else { return nil }
        var scope: [String: Local] = ["$0": Local(type: element, isParam: true)]
        if let name = closureParamNames(closure).first { scope[name] = Local(type: element, isParam: true) }
        scopes.append(scope)
        defer { scopes.removeLast() }
        memo[expr.id] = nil
        let r = inferUncached(expr)
        return r
    }

    func closureParamNames(_ closure: ClosureExprSyntax) -> [String] {
        switch closure.signature?.parameterClause {
        case .simpleInput(let list)?: return list.map(\.name.text)
        case .parameterClause(let clause)?: return clause.parameters.map { ($0.secondName ?? $0.firstName).text }
        case nil: return []
        }
    }

    /// The type an implicit member expression (`.loading`) is checked against, where the context gives it.
    func contextualType(_ e: ExprSyntax) -> TRef? {
        var node = Syntax(e)
        // `.foo(...)`: the call is what the context sees.
        if let p = node.parent?.as(FunctionCallExprSyntax.self), p.calledExpression.id == node.id { node = Syntax(p) }
        while let p = node.parent, p.is(OptionalChainingExprSyntax.self) || p.is(ForceUnwrapExprSyntax.self) || p.is(TryExprSyntax.self) || p.is(AwaitExprSyntax.self) { node = p }
        guard let parent = node.parent else { return nil }
        if let i = parent.as(InfixOperatorExprSyntax.self) {
            let other = i.leftOperand.id == node.id ? i.rightOperand : i.leftOperand
            if other.id == node.id { return nil }
            if i.operator.is(AssignmentExprSyntax.self) { return infer(other) }
            if let op = i.operator.as(BinaryOperatorExprSyntax.self), ["==", "!=", "??", "~="].contains(op.operator.text) { return infer(other) }
            return nil
        }
        if parent.is(ExpressionPatternSyntax.self) {
            // `case .foo:` in a switch, or `if case .foo = x`.
            var up: Syntax? = parent
            while let u = up {
                if let s = u.as(SwitchExprSyntax.self) { return infer(s.subject) }
                if let m = u.as(MatchingPatternConditionSyntax.self) { return infer(m.initializer.value) }
                up = u.parent
            }
            return nil
        }
        if parent.is(ReturnStmtSyntax.self) { return returnStack.last ?? nil }
        if let item = parent.as(CodeBlockItemSyntax.self), let list = item.parent?.as(CodeBlockItemListSyntax.self), list.count == 1 {
            return returnStack.last ?? nil
        }
        if let initializer = parent.as(InitializerClauseSyntax.self), let binding = initializer.parent?.as(PatternBindingSyntax.self) {
            if let t = binding.typeAnnotation?.type { return convertHere(t) }
            if let m = table.member(declaredBy: binding.id) { return typeOf(m, called: false, receiver: nil) }
            return nil
        }
        if let arg = parent.as(LabeledExprSyntax.self), let list = arg.parent?.as(LabeledExprListSyntax.self),
           let call = list.parent?.as(FunctionCallExprSyntax.self) {
            let label = arg.label?.text ?? "_"
            guard let callee = calleeMember(call) else { return nil }
            if let t = callee.params[label] { return convert(t, lexical: callee.lexical, generics: callee.generics) }
            return nil
        }
        return nil
    }

    /// The function or initializer a call goes to, when it is in the repository.
    func calleeMember(_ call: FunctionCallExprSyntax) -> MemberInfo? {
        let labels = callLabels(call)
        var callee = call.calledExpression
        if let g = callee.as(GenericSpecializationExprSyntax.self) { callee = g.expression }
        if let d = callee.as(DeclReferenceExprSyntax.self) {
            switch resolveName(d.baseName.text, labels: labels) {
            case .type(let t):
                var seen = Set<ObjectIdentifier>()
                return findMember(t, "init", isStatic: true, labels: labels, seen: &seen)
            case .member(let m): return m
            case .global(let g): return g
            default: return nil
            }
        }
        if let m = callee.as(MemberAccessExprSyntax.self), let base = m.base {
            let receiver = infer(base)
            if case .meta(let inner)? = receiver {
                if case .nominal(let t) = inner, let n = t.nested[m.declName.baseName.text] {
                    var seen = Set<ObjectIdentifier>()
                    return findMember(n, "init", isStatic: true, labels: labels, seen: &seen)
                }
                return member(of: inner, m.declName.baseName.text, isStatic: true, labels: labels)
            }
            return member(of: receiver, m.declName.baseName.text, isStatic: false, labels: labels)
        }
        return nil
    }
}
