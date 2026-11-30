import Foundation
import SwiftOperators
import SwiftParser
import SwiftSyntax

/// A parsed file, shared by every target that compiles it.
final class SourceFile {
    let path: String
    let module: String
    let tree: SourceFileSyntax
    let converter: SourceLocationConverter
    let ascii: Bool
    let source: String
    var imports: [String] = []
    /// The modules it imports with `@testable`, whose internal declarations it sees too.
    var testableImports: [String] = []
    var utf16At: [Int] = []
    var isMain: Bool { path == "main.swift" || path.hasSuffix("/main.swift") }

    init(root: String, path: String) {
        self.path = path
        self.module = String(path.dropLast(".swift".count))
        source = (try? String(contentsOfFile: join(root, path), encoding: .utf8)) ?? ""
        let parsed = Parser.parse(source: source)
        let folded = OperatorTable.standardOperators.foldAll(parsed, errorHandler: { _ in })
        tree = folded.as(SourceFileSyntax.self) ?? parsed
        converter = SourceLocationConverter(fileName: path, tree: tree)
        ascii = source.utf8.allSatisfy { $0 < 128 }
        for item in tree.statements {
            if let i = item.item.as(ImportDeclSyntax.self) {
                let name = i.path.map(\.name.text).joined(separator: ".")
                imports.append(name)
                if i.attributes.contains(where: { $0.as(AttributeSyntax.self)?.attributeName.trimmedDescription == "testable" }) {
                    testableImports.append(name)
                }
            }
        }
    }

    func key(_ position: AbsolutePosition) -> String {
        if ascii { return "\(path):\(position.utf8Offset)" }
        if utf16At.isEmpty {
            // UTF-16 offset at each UTF-8 offset.
            var table = [Int](repeating: 0, count: source.utf8.count + 1)
            var u8 = 0, u16 = 0
            for scalar in source.unicodeScalars {
                let n8 = String(scalar).utf8.count, n16 = scalar.utf16.count
                for k in 0..<n8 { table[u8 + k] = u16 }
                u8 += n8; u16 += n16
            }
            table[u8] = u16
            utf16At = table
        }
        return "\(path):\(utf16At[min(position.utf8Offset, utf16At.count - 1)])"
    }

    func lineColumn(_ position: AbsolutePosition) -> (Int, Int) {
        let l = converter.location(for: position)
        return (l.line, l.column)
    }
}

/// A type as the resolver knows it: an in-repository declaration (or an external type the repository extends), a
/// container of one, or an external type by name.
indirect enum TRef {
    case nominal(TypeInfo)
    case external(String)
    case array(TRef)
    case dict(TRef, TRef)
    case tuple([TRef?])
    case meta(TRef)
    case function(TRef?)
}

final class TypeInfo {
    let name: String
    var kind: String // class struct enum actor protocol typealias external
    var key: String?
    var file: SourceFile?
    weak var outer: TypeInfo?
    var nested: [String: TypeInfo] = [:]
    var members: [String: [MemberInfo]] = [:]
    /// Inheritance clauses with the lexical context they are written in.
    var inherited: [(TypeSyntax, TypeInfo?)] = []
    var aliasOf: TypeSyntax?
    var generics: [String: TypeSyntax?] = [:]
    var isPublic = false
    /// A private or fileprivate top-level type: only its own file sees it.
    var isFilePrivate = false
    private var resolvedInherited: [TRef]?
    private var isViewCache: Bool?
    init(name: String, kind: String) { self.name = name; self.kind = kind }
    var qualified: String { outer.map { $0.qualified + "." + name } ?? name }

    /// A type outside the repository, known only by name.
    var isExternal: Bool { kind == "external" }
    var isAlias: Bool { kind == "typealias" }
    var isStruct: Bool { kind == "struct" }
    /// Copied on assignment: a struct or an enum.
    var isValueType: Bool { kind == "struct" || kind == "enum" }

    func members(named name: String) -> [MemberInfo] { members[name] ?? [] }

    /// Adds an inheritance clause an extension declares: the supertypes resolve again.
    func inherit(_ type: TypeSyntax, lexical: TypeInfo?) {
        inherited.append((type, lexical))
        resolvedInherited = nil
        isViewCache = nil
    }

    /// The types it inherits from, resolved once with resolve(syntax, lexical context, generics).
    func supertypes(_ resolve: (TypeSyntax, TypeInfo?, [String: TypeSyntax?]) -> TRef?) -> [TRef] {
        if let r = resolvedInherited { return r }
        resolvedInherited = []
        let r = inherited.compactMap { resolve($0.0, $0.1, generics) }
        resolvedInherited = r
        return r
    }

    /// A SwiftUI view: it conforms to View itself or through one of its supertypes.
    func isView(_ resolve: (TypeSyntax, TypeInfo?, [String: TypeSyntax?]) -> TRef?) -> Bool {
        if let c = isViewCache { return c }
        isViewCache = false
        var value = false
        for r in supertypes(resolve) {
            switch r {
            case .external(let n) where n == "View" || n == "SwiftUI.View": value = true
            case .nominal(let s) where s.isView(resolve): value = true
            default: break
            }
        }
        isViewCache = value
        return value
    }
}

final class MemberInfo {
    let name: String
    let kind: String // field accessor method case init subscript global-func global-var
    var isStatic: Bool
    var mutating = false
    var typeSyntax: TypeSyntax?
    var initExpr: ExprSyntax?
    var labels: [String] = []
    var params: [String: TypeSyntax] = [:]
    var key: String
    weak var owner: TypeInfo?
    var lexical: TypeInfo?
    var generics: [String: TypeSyntax?] = [:]
    var file: SourceFile
    var isPublic = false
    /// A private or fileprivate top-level declaration: only its own file sees it.
    var isFilePrivate = false
    var cachedType: TRef??
    var resolving = false
    init(name: String, kind: String, isStatic: Bool, key: String, file: SourceFile) {
        self.name = name; self.kind = kind; self.isStatic = isStatic; self.key = key; self.file = file
    }
}

/// Items of every target, by key; the first target to declare an item wins.
final class ItemStore {
    private(set) var items: [String: MItem] = [:]
    private(set) var order: [String] = []
    func add(_ item: MItem) {
        if items[item.key] == nil { order.append(item.key); items[item.key] = item }
    }

    /// Adds the types an extension conforms its type to.
    func addSupertypes(_ names: [String], to key: String) {
        guard var item = items[key] else { return }
        for name in names where !item.supertypes.contains(name) { item.supertypes.append(name) }
        items[key] = item
    }

    /// Marks observed state: the stored properties of an @Observable class and @Published ones are there for views to
    /// read.
    func markObserved() {
        for key in order {
            guard var item = items[key], item.kind == "field", !item.static, let parent = item.parent,
                  let owner = items[parent] else { continue }
            if owner.decorators.contains("Observable") || item.decorators.contains("Published") {
                item.decorators.append("observed")
                items[key] = item
            }
        }
    }
}

func modifierNames(_ modifiers: DeclModifierListSyntax) -> [String] {
    modifiers.map { m in m.detail.map { "\(m.name.text)(\($0.detail.text))" } ?? m.name.text }
}

func attributeNames(_ attributes: AttributeListSyntax) -> [String] {
    attributes.compactMap { $0.as(AttributeSyntax.self)?.attributeName.trimmedDescription }
        .map { name in name.split(separator: "<").first.map(String.init) ?? name }
}

/// Swift's access levels as the model's: private and fileprivate are hidden, internal is the module's, package and up
/// are public. Anything but private is exported: the rest of the target sees it without an import.
/// A private or fileprivate modifier: at the top level both mean the declaring file only.
func isFilePrivateModifier(_ mods: [String]) -> Bool { mods.contains("private") || mods.contains("fileprivate") }

func visibility(_ mods: [String]) -> (String, Bool) {
    if mods.contains("private") || mods.contains("fileprivate") { return ("private", false) }
    if mods.contains("public") || mods.contains("open") || mods.contains("package") { return ("public", true) }
    return ("internal", true)
}

func isPublicModifier(_ mods: [String]) -> Bool { mods.contains("public") || mods.contains("open") }

/// The symbol table of one target: what its files declare, and the public declarations of the repository targets it
/// imports.
final class SymbolTable {
    let target: Target
    let files: [SourceFile]
    let store: ItemStore
    var topTypes: [String: TypeInfo] = [:]
    /// Static members of an external protocol's extension constrained to one conforming type
    /// (`extension ButtonStyle where Self == CardButtonStyle { static func card() }`), by name: the protocol is the
    /// context of `.buttonStyle(.card())`, which the resolver does not see. Each comes with the type `Self` stands for.
    var selfStatics: [String: [(member: MemberInfo, selfType: TypeSyntax, lexical: TypeInfo?)]] = [:]
    /// The private and fileprivate top-level types of each file, by its path: each file sees only its own.
    var fileTypes: [String: [String: TypeInfo]] = [:]
    var globals: [String: [MemberInfo]] = [:]
    var declTypes: [SyntaxIdentifier: TypeInfo] = [:]
    private var declMembers: [SyntaxIdentifier: MemberInfo] = [:]
    /// Extension declarations and the item that stands for an extension of an external type.
    var extensionKeys: [SyntaxIdentifier: String] = [:]
    /// The repository targets its files import.
    private(set) var imported: [SymbolTable] = []
    /// The imported targets it sees the internal declarations of: those imported with `@testable`.
    private var testable = Set<ObjectIdentifier>()
    var pendingExtensions: [(ExtensionDeclSyntax, SourceFile)] = []

    init(target: Target, files: [SourceFile], store: ItemStore) {
        self.target = target; self.files = files; self.store = store
    }

    /// The member a declaration declares: a function, an init, a property's binding.
    func member(declaredBy id: SyntaxIdentifier) -> MemberInfo? { declMembers[id] }

    /// Links the targets its files import, out of every table by target name.
    func link(_ tables: [String: SymbolTable]) {
        let imports = Set(files.flatMap(\.imports))
        imported = imports.sorted().compactMap { tables[$0] }.filter { $0 !== self }
        testable = Set(files.flatMap(\.testableImports).compactMap { tables[$0] }.map(ObjectIdentifier.init))
    }

    /// Whether its files see a type of an imported target: a public one, or any but a private one through
    /// `@testable import`.
    func sees(_ other: SymbolTable, type t: TypeInfo) -> Bool { sees(other, isPublic: t.isPublic, key: t.key) }

    /// Whether its files see a global of an imported target, as a type.
    func sees(_ other: SymbolTable, global g: MemberInfo) -> Bool { sees(other, isPublic: g.isPublic, key: g.key) }

    private func sees(_ other: SymbolTable, isPublic: Bool, key: String?) -> Bool {
        if isPublic { return true }
        guard testable.contains(ObjectIdentifier(other)), let key, let item = store.items[key] else { return false }
        return item.visibility != "private"
    }

    func build() {
        for file in files {
            for item in file.tree.statements { collectTop(item.item, file: file) }
        }
        for (ext, file) in pendingExtensions { collectExtension(ext, file: file) }
    }

    func emitItem(name: String, kind: String, file: SourceFile, position: AbsolutePosition, parent: String?,
                  mods: [String], attrs: [String], isStatic: Bool, readonly: Bool, constructorLogic: Bool = false,
                  constant: Bool = false, extends: String? = nil, dataShape: Bool = false,
                  supertypes: [String] = []) -> String {
        let key = file.key(position)
        let (line, column) = file.lineColumn(position)
        let (vis, exported) = visibility(mods)
        store.add(MItem(key: key, name: name, kind: kind, module: file.module, file: file.path, line: line, column: column,
                        parent: parent, exported: exported, visibility: vis, static: isStatic, readonly: readonly,
                        decorators: attrs, constructorLogic: constructorLogic, constant: constant,
                        extends: extends, dataShape: dataShape, supertypes: supertypes, implements: mods.contains("override")))
        return key
    }

    func collectTop(_ item: CodeBlockItemSyntax.Item, file: SourceFile) {
        if let decl = item.as(DeclSyntax.self) {
            if let ext = decl.as(ExtensionDeclSyntax.self) { pendingExtensions.append((ext, file)); return }
            if let type = collectType(decl, file: file, outer: nil) {
                type.isFilePrivate = isFilePrivateModifier(modifierNames(decl.asProtocol(WithModifiersSyntax.self)?.modifiers ?? []))
                if type.isFilePrivate { fileTypes[file.path, default: [:]][type.name] = type }
                // Another file's private type of the name must not stand for a type every file sees.
                if let known = topTypes[type.name], !(known.isFilePrivate && !type.isFilePrivate) { return }
                topTypes[type.name] = type
                return
            }
            if let f = decl.as(FunctionDeclSyntax.self) {
                let mods = modifierNames(f.modifiers)
                let key = emitItem(name: f.name.text, kind: "function", file: file, position: f.name.positionAfterSkippingLeadingTrivia,
                                   parent: nil, mods: mods, attrs: attributeNames(f.attributes), isStatic: false, readonly: false)
                let m = MemberInfo(name: f.name.text, kind: "method", isStatic: false, key: key, file: file)
                m.typeSyntax = f.signature.returnClause?.type
                fillParams(m, f.signature.parameterClause, generics: f.genericParameterClause)
                m.isPublic = isPublicModifier(mods)
                m.isFilePrivate = isFilePrivateModifier(mods)
                globals[m.name, default: []].append(m)
                declMembers[f.id] = m
            } else if let v = decl.as(VariableDeclSyntax.self) {
                let mods = modifierNames(v.modifiers)
                for binding in v.bindings {
                    guard let id = binding.pattern.as(IdentifierPatternSyntax.self) else { continue }
                    let isLet = v.bindingSpecifier.text == "let"
                    let constant = isLet && binding.initializer.map { isLiteral($0.value) } == true
                    let key = emitItem(name: id.identifier.text, kind: "variable", file: file,
                                       position: id.identifier.positionAfterSkippingLeadingTrivia, parent: nil, mods: mods,
                                       attrs: attributeNames(v.attributes), isStatic: false, readonly: isLet, constant: constant)
                    let m = MemberInfo(name: id.identifier.text, kind: "global-var", isStatic: false, key: key, file: file)
                    m.typeSyntax = binding.typeAnnotation?.type
                    m.initExpr = binding.initializer?.value
                    m.isPublic = isPublicModifier(mods)
                    m.isFilePrivate = isFilePrivateModifier(mods)
                    globals[m.name, default: []].append(m)
                    declMembers[binding.id] = m
                }
            }
        }
    }

    func fillParams(_ m: MemberInfo, _ clause: FunctionParameterClauseSyntax, generics: GenericParameterClauseSyntax?) {
        for p in clause.parameters {
            let label = p.firstName.text
            m.labels.append(label)
            m.params[label] = p.type
        }
        for g in generics?.parameters ?? [] { m.generics[g.name.text] = g.inheritedType }
    }

    func collectType(_ decl: DeclSyntax, file: SourceFile, outer: TypeInfo?) -> TypeInfo? {
        var kind = "", name: TokenSyntax?, members: MemberBlockSyntax?, inheritance: InheritanceClauseSyntax?
        var mods: DeclModifierListSyntax?, attrs: AttributeListSyntax?, generics: GenericParameterClauseSyntax?
        if let d = decl.as(ClassDeclSyntax.self) { kind = "class"; name = d.name; members = d.memberBlock; inheritance = d.inheritanceClause; mods = d.modifiers; attrs = d.attributes; generics = d.genericParameterClause }
        else if let d = decl.as(StructDeclSyntax.self) { kind = "struct"; name = d.name; members = d.memberBlock; inheritance = d.inheritanceClause; mods = d.modifiers; attrs = d.attributes; generics = d.genericParameterClause }
        else if let d = decl.as(EnumDeclSyntax.self) { kind = "enum"; name = d.name; members = d.memberBlock; inheritance = d.inheritanceClause; mods = d.modifiers; attrs = d.attributes; generics = d.genericParameterClause }
        else if let d = decl.as(ActorDeclSyntax.self) { kind = "actor"; name = d.name; members = d.memberBlock; inheritance = d.inheritanceClause; mods = d.modifiers; attrs = d.attributes; generics = d.genericParameterClause }
        else if let d = decl.as(ProtocolDeclSyntax.self) { kind = "protocol"; name = d.name; members = d.memberBlock; inheritance = d.inheritanceClause; mods = d.modifiers; attrs = d.attributes }
        else if let d = decl.as(TypeAliasDeclSyntax.self) {
            let t = TypeInfo(name: d.name.text, kind: "typealias")
            t.outer = outer; t.file = file; t.aliasOf = d.initializer.value
            let m = modifierNames(d.modifiers)
            t.isPublic = isPublicModifier(m)
            t.key = emitItem(name: d.name.text, kind: "type", file: file, position: d.name.positionAfterSkippingLeadingTrivia,
                             parent: outer?.key, mods: m, attrs: [], isStatic: false, readonly: false)
            declTypes[d.id] = t
            return t
        } else { return nil }
        guard let name else { return nil }
        let t = TypeInfo(name: name.text, kind: kind)
        t.outer = outer; t.file = file
        let modList = modifierNames(mods!)
        t.isPublic = isPublicModifier(modList)
        for g in generics?.parameters ?? [] { t.generics[g.name.text] = g.inheritedType }
        let inheritedNames = inheritance?.inheritedTypes.map { $0.type.trimmedDescription } ?? []
        for i in inheritance?.inheritedTypes ?? [] { t.inherited.append((i.type, outer)) }
        declTypes[decl.id] = t
        // Shape facts for the item.
        let memberDecls = members?.members.map(\.decl) ?? []
        var constructorLogic = false, instanceMembers = 0, cases = 0, staticLets = 0
        for d in memberDecls {
            if let i = d.as(InitializerDeclSyntax.self), let body = i.body, !body.statements.allSatisfy(isPlainAssignment) { constructorLogic = true }
            if let v = d.as(VariableDeclSyntax.self) {
                let isStatic = v.modifiers.contains { ["static", "class"].contains($0.name.text) }
                if isStatic && v.bindingSpecifier.text == "let" { staticLets += 1 } else if !isStatic { instanceMembers += 1 } else { instanceMembers += 1 }
            } else if d.is(FunctionDeclSyntax.self) || d.is(SubscriptDeclSyntax.self) { instanceMembers += 1 }
            else if let c = d.as(EnumCaseDeclSyntax.self) { cases += c.elements.count }
        }
        let constant = kind != "protocol" && instanceMembers == 0 && cases == 0 && staticLets > 0
        var extends = inheritedNames.first
        if inheritedNames.contains(where: { $0 == "Error" || $0 == "LocalizedError" || $0.hasSuffix("Error") }) { extends = "Error" }
        // A struct is a value: a "type" item, data unless it has methods, and filling in a copy is not a leak. An enum
        // is an enum, as in Kotlin. A class the coders read and write field by field declares itself data.
        let itemKind: String
        switch kind {
        case "protocol": itemKind = "interface"
        case "struct": itemKind = "type"
        case "enum": itemKind = "enum"
        default: itemKind = "class"
        }
        let coded = inheritedNames.contains { codableNames.contains($0) }
        t.key = emitItem(name: t.name, kind: itemKind, file: file, position: name.positionAfterSkippingLeadingTrivia,
                         parent: outer?.key, mods: modList, attrs: attributeNames(attrs!), isStatic: false,
                         readonly: false, constructorLogic: constructorLogic, constant: constant, extends: extends,
                         dataShape: itemKind == "class" && coded,
                         supertypes: (inheritance?.inheritedTypes ?? []).flatMap { writtenTypes($0.type) })
        if let members { collectMembers(members, into: t, file: file, inProtocol: kind == "protocol", extensionKey: nil) }
        return t
    }

    func collectMembers(_ block: MemberBlockSyntax, into t: TypeInfo, file: SourceFile, inProtocol: Bool, extensionKey: String?) {
        let parentKey = extensionKey ?? t.key
        // A protocol's requirements and an enum's cases have the access of their type.
        let inherited = inProtocol && t.isPublic ? ["public"] : []
        for member in block.members {
            let decl = member.decl
            if let nested = collectType(decl, file: file, outer: t) {
                t.nested[nested.name] = nested
                continue
            }
            if let v = decl.as(VariableDeclSyntax.self) {
                let mods = modifierNames(v.modifiers) + inherited
                let attrs = attributeNames(v.attributes)
                let isStatic = mods.contains("static") || mods.contains("class")
                for binding in v.bindings {
                    guard let id = binding.pattern.as(IdentifierPatternSyntax.self) else { continue }
                    var computed = false
                    var hasSetter = false
                    switch binding.accessorBlock?.accessors {
                    case .getter: computed = true
                    case .accessors(let list):
                        let names = list.map(\.accessorSpecifier.text)
                        computed = !names.allSatisfy { $0 == "willSet" || $0 == "didSet" }
                        hasSetter = names.contains("set")
                    case nil: break
                    }
                    // An observed property runs the owner's code on every change, like a setter.
                    let observed = binding.accessorBlock != nil && !computed
                    let kind = inProtocol ? "field" : (computed || observed ? "accessor" : "field")
                    // Immutable: a `let`, or a computed property with no setter. A `private(set) var` still changes.
                    let readonly = v.bindingSpecifier.text == "let" || (computed && !hasSetter)
                    let constant = isStatic && v.bindingSpecifier.text == "let" && binding.initializer.map { isLiteral($0.value) } == true
                    let key = emitItem(name: id.identifier.text, kind: kind, file: file,
                                       position: id.identifier.positionAfterSkippingLeadingTrivia, parent: parentKey,
                                       mods: mods, attrs: attrs, isStatic: isStatic, readonly: readonly, constant: constant)
                    let m = MemberInfo(name: id.identifier.text, kind: computed ? "accessor" : "field", isStatic: isStatic, key: key, file: file)
                    m.typeSyntax = binding.typeAnnotation?.type
                    m.initExpr = binding.initializer?.value
                    m.owner = t; m.lexical = t; m.isPublic = isPublicModifier(mods)
                    if m.typeSyntax == nil, let env = v.attributes.compactMap({ $0.as(AttributeSyntax.self) }).first(where: { $0.attributeName.trimmedDescription == "Environment" }),
                       case .argumentList(let args) = env.arguments, let first = args.first,
                       let typeExpr = first.expression.as(MemberAccessExprSyntax.self), typeExpr.declName.baseName.text == "self",
                       let base = typeExpr.base {
                        m.typeSyntax = TypeSyntax(IdentifierTypeSyntax(name: .identifier(base.trimmedDescription)))
                    }
                    t.members[m.name, default: []].append(m)
                    declMembers[binding.id] = m
                }
            } else if let f = decl.as(FunctionDeclSyntax.self) {
                let mods = modifierNames(f.modifiers) + inherited
                let isStatic = mods.contains("static") || mods.contains("class")
                let key = emitItem(name: f.name.text, kind: "method", file: file, position: f.name.positionAfterSkippingLeadingTrivia,
                                   parent: parentKey, mods: mods, attrs: attributeNames(f.attributes), isStatic: isStatic, readonly: false)
                let m = MemberInfo(name: f.name.text, kind: "method", isStatic: isStatic, key: key, file: file)
                m.typeSyntax = f.signature.returnClause?.type
                m.mutating = mods.contains("mutating")
                fillParams(m, f.signature.parameterClause, generics: f.genericParameterClause)
                m.owner = t; m.lexical = t; m.isPublic = isPublicModifier(mods)
                t.members[m.name, default: []].append(m)
                declMembers[f.id] = m
            } else if let c = decl.as(EnumCaseDeclSyntax.self) {
                for element in c.elements {
                    let key = emitItem(name: element.name.text, kind: "enum-member", file: file,
                                       position: element.name.positionAfterSkippingLeadingTrivia, parent: parentKey,
                                       mods: t.isPublic ? ["public"] : [], attrs: [], isStatic: true, readonly: true, constant: true)
                    let m = MemberInfo(name: element.name.text, kind: "case", isStatic: true, key: key, file: file)
                    m.owner = t; m.lexical = t; m.isPublic = t.isPublic
                    for p in element.parameterClause?.parameters ?? [] { m.labels.append(p.firstName?.text ?? "_") }
                    t.members[m.name, default: []].append(m)
                }
            } else if let i = decl.as(InitializerDeclSyntax.self) {
                // Not an item: a call to it is a use of the type. Kept for argument labels and parameter types.
                let m = MemberInfo(name: "init", kind: "init", isStatic: true, key: t.key ?? "", file: file)
                fillParams(m, i.signature.parameterClause, generics: i.genericParameterClause)
                m.owner = t; m.lexical = t; m.isPublic = isPublicModifier(modifierNames(i.modifiers))
                t.members["init", default: []].append(m)
                declMembers[i.id] = m
            } else if let s = decl.as(SubscriptDeclSyntax.self) {
                let mods = modifierNames(s.modifiers)
                let key = emitItem(name: "subscript", kind: "method", file: file, position: s.subscriptKeyword.positionAfterSkippingLeadingTrivia,
                                   parent: parentKey, mods: mods, attrs: [], isStatic: mods.contains("static"), readonly: false)
                let m = MemberInfo(name: "subscript", kind: "subscript", isStatic: mods.contains("static"), key: key, file: file)
                m.typeSyntax = s.returnClause.type
                m.owner = t; m.lexical = t
                t.members["subscript", default: []].append(m)
                declMembers[s.id] = m
            }
        }
    }

    func collectExtension(_ ext: ExtensionDeclSyntax, file: SourceFile) {
        // Find the extended type: nested names walk through the declared types.
        var t: TypeInfo?
        let parts = ext.extendedType.trimmedDescription.split(separator: "<").first.map { $0.split(separator: ".").map(String.init) } ?? []
        if let first = parts.first {
            t = topTypes[first]
            for part in parts.dropFirst() { t = t?.nested[part] }
        }
        var extensionKey: String?
        if t == nil || t?.kind == "external" {
            // An extension of an external type: the extension itself is the item its members belong to.
            let name = parts.joined(separator: ".")
            if t == nil {
                let e = TypeInfo(name: name, kind: "external")
                topTypes[name] = e
                t = e
            }
            let mods = modifierNames(ext.modifiers)
            var staticLets = 0, other = 0
            for m in ext.memberBlock.members {
                if let v = m.decl.as(VariableDeclSyntax.self), v.modifiers.contains(where: { $0.name.text == "static" }), v.bindingSpecifier.text == "let" { staticLets += 1 } else { other += 1 }
            }
            extensionKey = emitItem(name: name, kind: "class", file: file, position: ext.extendedType.positionAfterSkippingLeadingTrivia,
                                    parent: nil, mods: mods, attrs: ["extension"], isStatic: false, readonly: false,
                                    constant: other == 0 && staticLets > 0)
            if t!.key == nil { t!.key = extensionKey }
        }
        guard let t else { return }
        for i in ext.inheritanceClause?.inheritedTypes ?? [] { t.inherit(i.type, lexical: t.outer) }
        if let key = extensionKey ?? t.key {
            store.addSupertypes((ext.inheritanceClause?.inheritedTypes ?? []).flatMap { writtenTypes($0.type) }, to: key)
        }
        extensionKeys[ext.id] = extensionKey ?? t.key
        declTypes[ext.id] = t
        collectMembers(ext.memberBlock, into: t, file: file, inProtocol: false, extensionKey: extensionKey)
        if t.isExternal, let selfType = sameTypeAsSelf(ext.genericWhereClause) {
            for decl in ext.memberBlock.members.map(\.decl) {
                var ids: [SyntaxIdentifier] = []
                if let f = decl.as(FunctionDeclSyntax.self), f.modifiers.contains(where: { $0.name.text == "static" }) { ids = [f.id] }
                if let v = decl.as(VariableDeclSyntax.self), v.modifiers.contains(where: { $0.name.text == "static" }) { ids = v.bindings.map(\.id) }
                for id in ids {
                    if let m = declMembers[id] { selfStatics[m.name, default: []].append((m, selfType, t.outer)) }
                }
            }
        }
    }
}

/// The type a `where Self == T` requirement pins `Self` to.
func sameTypeAsSelf(_ clause: GenericWhereClauseSyntax?) -> TypeSyntax? {
    for requirement in clause?.requirements ?? [] {
        if let same = requirement.requirement.as(SameTypeRequirementSyntax.self) {
            let (left, right) = (same.leftType.trimmedDescription, same.rightType.trimmedDescription)
            if left == "Self", let type = same.rightType.as(TypeSyntax.self) { return type }
            if right == "Self", let type = same.leftType.as(TypeSyntax.self) { return type }
        }
    }
    return nil
}

let codableNames: Set<String> = ["Codable", "Encodable", "Decodable"]

/// The names an inheritance clause entry writes, without generic arguments: `Codable`, `Foundation.NSObject`, both
/// sides of `A & B`, `Sendable` in `@unchecked Sendable` and `P` in `any P`.
func writtenTypes(_ type: TypeSyntax) -> [String] {
    if let t = type.as(IdentifierTypeSyntax.self) { return [t.name.text] }
    if let t = type.as(MemberTypeSyntax.self) { return writtenTypes(t.baseType).map { "\($0).\(t.name.text)" } }
    if let t = type.as(AttributedTypeSyntax.self) { return writtenTypes(t.baseType) }
    if let t = type.as(SomeOrAnyTypeSyntax.self) { return writtenTypes(t.constraint) }
    if let t = type.as(CompositionTypeSyntax.self) { return t.elements.flatMap { writtenTypes($0.type) } }
    return []
}

func isPlainAssignment(_ item: CodeBlockItemSyntax) -> Bool {
    if let e = item.item.as(InfixOperatorExprSyntax.self), e.operator.is(AssignmentExprSyntax.self) { return true }
    if let e = item.item.as(ExprSyntax.self), let call = e.as(FunctionCallExprSyntax.self),
       let m = call.calledExpression.as(MemberAccessExprSyntax.self), m.declName.baseName.text == "init",
       let base = m.base?.as(SuperExprSyntax.self), base.superKeyword.text == "super" { return true }
    return false
}

func isLiteral(_ e: ExprSyntax) -> Bool {
    if e.is(StringLiteralExprSyntax.self) || e.is(IntegerLiteralExprSyntax.self) || e.is(FloatLiteralExprSyntax.self)
        || e.is(BooleanLiteralExprSyntax.self) || e.is(NilLiteralExprSyntax.self) { return true }
    if let a = e.as(ArrayExprSyntax.self) { return a.elements.allSatisfy { isLiteral($0.expression) } }
    if let d = e.as(DictionaryExprSyntax.self), case .elements(let list) = d.content { return list.allSatisfy { isLiteral($0.key) && isLiteral($0.value) } }
    if let p = e.as(PrefixOperatorExprSyntax.self) { return isLiteral(p.expression) }
    if let i = e.as(InfixOperatorExprSyntax.self) { return isLiteral(i.leftOperand) && isLiteral(i.rightOperand) }
    return false
}
