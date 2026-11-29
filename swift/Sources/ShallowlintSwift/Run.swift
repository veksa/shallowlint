import Foundation

/// The backend: the parser the model comes from, pinned in Package.swift.
public let backend = "swift-syntax 604.0.0"

public struct Options {
    /// The repository root, absolute.
    public var root: String
    /// The project folders, relative to the root; "" is the root.
    public var projects: [String]
    /// The source files, relative to the root; nil to walk the project folders.
    public var files: [String]?
    /// Keep test targets in the model.
    public var tests: Bool

    public init(root: String, projects: [String], files: [String]? = nil, tests: Bool = false) {
        self.root = root
        self.projects = projects
        self.files = files
        self.tests = tests
    }
}

public struct OptionsError: Error, CustomStringConvertible {
    public var description: String
}

/// Reads the command line: `--root <dir> --project <dir>... [--files-from <file>|-] [--tests]`.
public func parseOptions(_ args: [String], stdin: () -> String) throws -> Options {
    var root: String?
    var projects: [String] = []
    var files: [String]?
    var tests = false
    var i = 0
    func next(_ flag: String) throws -> String {
        i += 1
        guard i < args.count else { throw OptionsError(description: "\(flag) needs a value") }
        return args[i]
    }
    while i < args.count {
        switch args[i] {
        case "--root": root = try next("--root")
        case "--project": projects.append(normalize(try next("--project")))
        case "--files-from":
            let source = try next("--files-from")
            let text: String
            if source == "-" {
                text = stdin()
            } else {
                guard let content = try? String(contentsOfFile: source, encoding: .utf8) else {
                    throw OptionsError(description: "cannot read \(source)")
                }
                text = content
            }
            files = text.split(whereSeparator: \.isNewline).map { $0.trimmingCharacters(in: .whitespaces) }
                .filter { !$0.isEmpty }
        case "--tests": tests = true
        default: throw OptionsError(description: "unknown argument \(args[i])")
        }
        i += 1
    }
    guard let root else { throw OptionsError(description: "--root is required") }
    let absolute = URL(fileURLWithPath: root).standardizedFileURL.path
    var seen = Set<String>()
    let unique = (projects.isEmpty ? [""] : projects).filter { seen.insert($0).inserted }
    return Options(root: absolute, projects: unique, files: files, tests: tests)
}

/// Builds the model of the projects and returns it as JSON; a summary line goes to `log`.
public func buildModel(_ options: Options, log: (String) -> Void = { _ in }) -> String {
    let started = Date()
    let root = options.root
    let projects = options.projects.sorted().map { findProject(root: root, dir: $0) }
    let swiftFiles = (options.files ?? walkSources(root: root, projects: options.projects))
        .map(normalize)
        .filter { file in file.hasSuffix(".swift") && !isManifest(file) && options.projects.contains { under(file, $0) } }
    let targets = discoverTargets(root: root, projects: projects, swiftFiles: Array(Set(swiftFiles)).sorted())

    var parsed: [String: SourceFile] = [:]
    func sourceFile(_ path: String) -> SourceFile {
        if let f = parsed[path] { return f }
        let f = SourceFile(root: root, path: path)
        parsed[path] = f
        return f
    }
    let store = ItemStore()
    var tables: [SymbolTable] = []
    // Test targets are left out: their uses of the code are not callers for the rules.
    for target in targets where (options.tests || !target.isTest) && !target.files.isEmpty {
        let table = SymbolTable(target: target, files: target.files.map(sourceFile), store: store)
        table.build()
        tables.append(table)
    }
    var byName: [String: SymbolTable] = [:]
    for table in tables where byName[table.target.name] == nil { byName[table.target.name] = table }
    for table in tables {
        let imports = Set(table.files.flatMap(\.imports))
        table.imported = imports.sorted().compactMap { byName[$0] }.filter { $0 !== table }
    }

    var references: [MReference] = []
    var seen = Set<String>()
    var stats = Stats()
    for table in tables {
        let walker = Walker(table: table)
        for file in table.files { walker.run(file) }
        for r in walker.references where seen.insert("\(r.target)|\(r.file)|\(r.line)|\(r.column)").inserted {
            references.append(r)
        }
        stats.add(walker.stats)
    }

    // Observed state: the stored properties of an @Observable class and @Published ones are there for views to read.
    for key in store.order {
        guard var item = store.items[key], item.kind == "field", !item.static, let parent = item.parent,
              let owner = store.items[parent] else { continue }
        if owner.decorators.contains("Observable") || item.decorators.contains("Published") {
            item.decorators.append("observed")
            store.items[key] = item
        }
    }

    // Modules: each file without its extension, and the folders above it up to the outermost project folder.
    let modelFiles = Set(tables.flatMap { $0.files.map(\.path) }).sorted()
    let projectDirs = projects.map(\.dir)
    func projectOf(_ file: String) -> Project? {
        projects.filter { under(file, $0.dir) }.max { $0.dir.count < $1.dir.count }
    }
    var modules: [String: MModule] = [:]
    for file in modelFiles {
        let config = projectOf(file)?.config ?? ""
        let top = projectDirs.filter { under(file, $0) }.min { $0.count < $1.count } ?? ""
        let id = String(file.dropLast(".swift".count))
        modules[id] = MModule(id: id, parent: parent(file), files: [file], project: config)
        var folder = parent(file)
        while modules[folder] == nil {
            let isTop = folder == top || folder.isEmpty
            modules[folder] = MModule(id: folder, parent: isTop ? nil : parent(folder), files: [], project: config)
            if isTop { break }
            folder = parent(folder)
        }
    }

    let items = store.order.map { store.items[$0]! }.sorted(by: positionOrder)
    references.sort { a, b in
        (a.file, a.line, a.column, a.target, a.access) < (b.file, b.line, b.column, b.target, b.access)
    }

    // Import edges: a target's files see each other without imports, so an edge is a module whose items a file uses.
    var edges: [String: MImport] = [:]
    var edgeOrder: [String] = []
    for r in references {
        guard let item = store.items[r.target], item.module != r.module else { continue }
        let id = r.module + "\u{0}" + item.module
        if var e = edges[id] {
            if r.access != "type" && e.kind == "type" {
                e.kind = "value"
                e.file = r.file
                e.line = r.line
                edges[id] = e
            }
        } else {
            edges[id] = MImport(from: r.module, to: item.module, kind: r.access == "type" ? "type" : "value",
                                specifier: item.module, file: r.file, line: r.line)
            edgeOrder.append(id)
        }
    }

    var counts: [String: Int] = [:]
    for table in tables { counts[table.target.dir, default: 0] += table.files.count }
    var diagnostics: [String] = []
    if modelFiles.isEmpty { diagnostics.append("swift: no Swift sources found in the projects' targets") }
    let model = MModel(
        frontend: "shallowlint-swift \(frontendVersion)", backend: backend,
        projects: projects.map { MProject(config: $0.config, dir: $0.dir, files: counts[$0.dir] ?? 0) },
        modules: modules.values.sorted { $0.id < $1.id }, items: items, references: references,
        imports: edgeOrder.map { edges[$0]! }, diagnostics: diagnostics)
    let ms = Int(Date().timeIntervalSince(started) * 1000)
    log("shallowlint-swift: \(tables.count) targets, \(modelFiles.count) files, \(items.count) items, "
        + "\(references.count) references, \(edges.count) imports, \(ms) ms; open questions: "
        + "\(stats.closureWrites) closure writes, \(stats.propWrites) writes in Prop closures, "
        + "\(stats.memberwiseCalls) memberwise inits with \(stats.memberwiseLabels) labels")
    return model.json
}

/// Items by file, then by offset in it.
func positionOrder(_ a: MItem, _ b: MItem) -> Bool {
    if a.file != b.file { return a.file < b.file }
    return offset(a.key) < offset(b.key)
}

func offset(_ key: String) -> Int {
    guard let colon = key.lastIndex(of: ":") else { return 0 }
    return Int(key[key.index(after: colon)...]) ?? 0
}
