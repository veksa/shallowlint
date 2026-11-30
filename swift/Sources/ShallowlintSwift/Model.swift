// The model shallowlint reads (protocol v1), written by hand: lists of flat records, one record of a top-level list
// per line so a golden file diffs by record, keys in the order the Go side and the Kotlin frontend write them.

struct MModule {
    var id: String
    var parent: String?
    var files: [String]
    var project: String
}

struct MItem {
    var key: String
    var name: String
    var kind: String
    var module: String
    var file: String
    var line: Int
    var column: Int
    var parent: String?
    var exported: Bool
    var visibility: String
    var `static`: Bool
    var readonly: Bool
    var decorators: [String]
    var constructorLogic: Bool
    var constant: Bool
    var extends: String?
    var dataShape: Bool
    /// The types the declaration and its extensions inherit from or conform to, as written, without generic arguments.
    var supertypes: [String] = []
    var implements = false
}

struct MReference {
    var target: String
    var from: String?
    var module: String
    var file: String
    var line: Int
    var column: Int
    var access: String
    var inFunction: Bool
    // inDecorator: a write inside an Expo `Prop(...)` closure, the declaration that wires a view prop.
    var inDecorator: Bool = false
    var onLocal: Bool
    var jsx: Bool
    var handedOver: Bool
}

struct MImport {
    var from: String
    var to: String
    var kind: String
    var specifier: String
    var file: String
    var line: Int
}

struct MProject {
    var config: String
    var dir: String
    var files: Int
}

struct MModel {
    var frontend: String
    var backend: String
    var projects: [MProject]
    var modules: [MModule]
    var items: [MItem]
    var references: [MReference]
    var imports: [MImport]
    var diagnostics: [String]
    /// The files of test targets: read so that their uses of the code are known, never callers for the rules.
    var tests: [String] = []
}

/// A small JSON writer for the model's flat records.
struct JSONWriter {
    private(set) var out = ""
    private var first: [Bool] = []

    private mutating func separate() {
        guard let last = first.last else { return }
        if last { first[first.count - 1] = false } else { out += "," }
    }

    private mutating func key(_ name: String) {
        separate()
        string(name)
        out += ":"
    }

    private mutating func string(_ value: String) {
        out += "\""
        for scalar in value.unicodeScalars {
            switch scalar {
            case "\"": out += "\\\""
            case "\\": out += "\\\\"
            case "\n": out += "\\n"
            case "\r": out += "\\r"
            case "\t": out += "\\t"
            default:
                if scalar.value < 0x20 {
                    let hex = String(scalar.value, radix: 16)
                    out += "\\u" + String(repeating: "0", count: 4 - hex.count) + hex
                } else {
                    out.unicodeScalars.append(scalar)
                }
            }
        }
        out += "\""
    }

    mutating func object(_ name: String? = nil, _ body: (inout JSONWriter) -> Void) {
        if let name { key(name) } else { separate() }
        if first.count == 2 { out += "\n" }
        out += "{"
        first.append(true)
        body(&self)
        first.removeLast()
        out += "}"
    }

    mutating func array(_ name: String, _ body: (inout JSONWriter) -> Void) {
        key(name)
        out += "["
        first.append(true)
        body(&self)
        first.removeLast()
        if first.count == 1 { out += "\n" }
        out += "]"
    }

    mutating func value(_ text: String) {
        separate()
        string(text)
    }

    mutating func field(_ name: String, _ text: String?) {
        key(name)
        if let text { string(text) } else { out += "null" }
    }

    mutating func field(_ name: String, _ number: Int) {
        key(name)
        out += String(number)
    }

    mutating func field(_ name: String, _ flag: Bool) {
        key(name)
        out += flag ? "true" : "false"
    }

    mutating func raw(_ name: String, _ json: String) {
        key(name)
        out += json
    }
}

extension MModel {
    var json: String {
        var w = JSONWriter()
        w.object { w in
            w.field("protocol", 1)
            w.field("frontend", frontend)
            w.field("backend", backend)
            w.array("projects") { w in
                for p in projects {
                    w.object { w in
                        w.field("config", p.config)
                        w.field("dir", p.dir)
                        w.field("files", p.files)
                    }
                }
            }
            w.array("modules") { w in
                for m in modules {
                    w.object { w in
                        w.field("id", m.id)
                        w.field("parent", m.parent)
                        w.array("files") { w in for f in m.files.sorted() { w.value(f) } }
                        w.field("project", m.project)
                    }
                }
            }
            w.array("items") { w in
                for i in items {
                    w.object { w in
                        w.field("key", i.key)
                        w.field("name", i.name)
                        w.field("kind", i.kind)
                        w.field("module", i.module)
                        w.field("file", i.file)
                        w.field("line", i.line)
                        w.field("column", i.column)
                        w.field("parent", i.parent)
                        w.field("exported", i.exported)
                        w.field("visibility", i.visibility)
                        w.field("static", i.static)
                        w.field("readonly", i.readonly)
                        w.array("decorators") { w in for d in i.decorators { w.value(d) } }
                        w.field("forwardsTo", nil as String?)
                        w.field("constructorLogic", i.constructorLogic)
                        w.field("constant", i.constant)
                        w.field("extends", i.extends)
                        if i.dataShape { w.field("dataShape", true) }
                        if !i.supertypes.isEmpty { w.array("supertypes") { w in for s in i.supertypes { w.value(s) } } }
                        if i.implements { w.field("implements", true) }
                    }
                }
            }
            w.array("references") { w in
                for r in references {
                    w.object { w in
                        w.field("target", r.target)
                        w.field("from", r.from)
                        w.field("module", r.module)
                        w.field("file", r.file)
                        w.field("line", r.line)
                        w.field("column", r.column)
                        w.field("access", r.access)
                        w.field("inFunction", r.inFunction)
                        w.field("inDecorator", r.inDecorator)
                        w.field("onLocal", r.onLocal)
                        w.field("jsx", r.jsx)
                        w.field("handedOver", r.handedOver)
                        w.raw("platforms", "[null]")
                    }
                }
            }
            w.array("imports") { w in
                for e in imports {
                    w.object { w in
                        w.field("from", e.from)
                        w.field("to", e.to)
                        w.field("kind", e.kind)
                        w.field("reexport", false)
                        w.field("specifier", e.specifier)
                        w.field("file", e.file)
                        w.field("line", e.line)
                        w.raw("platforms", "[null]")
                    }
                }
            }
            w.array("diagnostics") { w in for d in diagnostics { w.value(d) } }
            if !tests.isEmpty { w.array("tests") { w in for t in tests { w.value(t) } } }
        }
        return w.out
    }
}
