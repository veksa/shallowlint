import Foundation
import SwiftParser
import SwiftSyntax

// Targets are found without a build: the targets a Package.swift declares, the native targets of an Xcode project
// (build phases and folder-synchronized groups), a podspec's source globs. Files no target claims make one loose
// target per folder.

/// A compilation unit: files that see each other's internal declarations without imports.
struct Target {
    var name: String
    /// The manifest that declares it (Package.swift, X.xcodeproj, X.podspec), relative to the root.
    var config: String
    /// The folder of the project shallowlint passed, relative to the root ("" for the root).
    var dir: String
    var files: [String]
    var isTest: Bool
    var kind: String
}

/// A project folder shallowlint passed, and the manifest that names it in the model.
struct Project {
    var dir: String
    var config: String
    var manifests: [String]
}

/// Folders whose files never belong to a target: build outputs, dependency checkouts.
let skippedFolders: Set<String> = ["node_modules", "Pods", ".build", "build", "DerivedData", "SourcePackages",
                                   "Carthage", ".git", ".swiftpm"]

func parent(_ path: String) -> String {
    guard let slash = path.lastIndex(of: "/") else { return "" }
    return String(path[..<slash])
}

func join(_ a: String, _ b: String) -> String {
    if a.isEmpty { return b }
    if b.isEmpty { return a }
    return a + "/" + b
}

func normalize(_ path: String) -> String {
    var parts: [String] = []
    for part in path.split(separator: "/") {
        if part == "." { continue }
        if part == "..", !parts.isEmpty, parts.last != ".." { parts.removeLast(); continue }
        parts.append(String(part))
    }
    return parts.joined(separator: "/")
}

func under(_ file: String, _ dir: String) -> Bool {
    dir.isEmpty || file.hasPrefix(dir + "/")
}

func isManifest(_ file: String) -> Bool {
    file == "Package.swift" || file.hasSuffix("/Package.swift")
}

/// A test source by its path, for a folder no manifest describes.
func looksLikeTest(_ file: String) -> Bool {
    for part in file.split(separator: "/").dropLast() where part == "Tests" || part == "Test" || part.hasSuffix("Tests") {
        return true
    }
    return file.hasSuffix("Tests.swift") || file.hasSuffix("Test.swift")
}

/// The Swift sources under the project folders, for a run without a file list.
func walkSources(root: String, projects: [String]) -> [String] {
    var found = Set<String>()
    let manager = FileManager.default
    for project in projects {
        var pending = [project]
        while let folder = pending.popLast() {
            guard let entries = try? manager.contentsOfDirectory(atPath: join(root, folder)) else { continue }
            for name in entries {
                let relative = join(folder, name)
                var isDir: ObjCBool = false
                guard manager.fileExists(atPath: join(root, relative), isDirectory: &isDir) else { continue }
                if isDir.boolValue {
                    if !skippedFolders.contains(name) && !name.hasPrefix(".") && !name.hasSuffix(".xcodeproj") {
                        pending.append(relative)
                    }
                } else if name.hasSuffix(".swift") && !isManifest(relative) {
                    found.insert(relative)
                }
            }
        }
    }
    return found.sorted()
}

/// The manifests in a project folder: Package.swift first, then Xcode projects, then podspecs.
func findProject(root: String, dir: String) -> Project {
    let manager = FileManager.default
    let entries = ((try? manager.contentsOfDirectory(atPath: join(root, dir))) ?? []).sorted()
    var manifests: [String] = []
    if entries.contains("Package.swift") { manifests.append(join(dir, "Package.swift")) }
    for name in entries where name.hasSuffix(".xcodeproj")
        && manager.fileExists(atPath: join(root, join(join(dir, name), "project.pbxproj"))) {
        manifests.append(join(dir, name))
    }
    for name in entries where name.hasSuffix(".podspec") { manifests.append(join(dir, name)) }
    return Project(dir: dir, config: manifests.first ?? join(dir, "Package.swift"), manifests: manifests)
}

func discoverTargets(root: String, projects: [Project], swiftFiles: [String]) -> [Target] {
    var targets: [Target] = []
    let manifests = projects.flatMap(\.manifests)
    let packageDirs = manifests.filter(isManifest).map(parent)
    let known = Set(swiftFiles)
    func projectOf(_ dir: String) -> Project? {
        projects.filter { dir == $0.dir || under(dir, $0.dir) }.max { $0.dir.count < $1.dir.count }
    }
    for project in projects {
        for manifest in project.manifests {
            var found: [Target]
            if isManifest(manifest) {
                found = spmTargets(root: root, manifest: manifest, swiftFiles: swiftFiles, packageDirs: packageDirs)
            } else if manifest.hasSuffix(".xcodeproj") {
                found = xcodeTargets(root: root, project: manifest, known: known, swiftFiles: swiftFiles)
            } else {
                found = podTarget(root: root, podspec: manifest, swiftFiles: swiftFiles).map { [$0] } ?? []
            }
            for i in found.indices {
                found[i].config = project.config
                found[i].dir = project.dir
            }
            targets += found
        }
    }
    // Files no target claims: one loose target per folder, in the project that owns the folder.
    let claimed = Set(targets.flatMap(\.files))
    var loose: [String: [String]] = [:]
    for file in swiftFiles where !claimed.contains(file) { loose[parent(file), default: []].append(file) }
    for (dir, list) in loose.sorted(by: { $0.key < $1.key }) {
        let project = projectOf(dir)
        targets.append(Target(name: "loose:" + dir, config: project?.config ?? join(dir, "Package.swift"),
                              dir: project?.dir ?? dir, files: list.sorted(), isTest: list.allSatisfy(looksLikeTest),
                              kind: "loose"))
    }
    return targets
}

// MARK: SwiftPM

func stringLiteral(_ expr: ExprSyntax?, constants: [String: String]) -> String? {
    guard let expr else { return nil }
    if let lit = expr.as(StringLiteralExprSyntax.self) {
        return lit.segments.compactMap { $0.as(StringSegmentSyntax.self)?.content.text }.joined()
    }
    if let ref = expr.as(DeclReferenceExprSyntax.self) { return constants[ref.baseName.text] }
    return nil
}

private final class TargetCalls: SyntaxVisitor {
    var calls: [(String, LabeledExprListSyntax)] = []
    override func visit(_ node: FunctionCallExprSyntax) -> SyntaxVisitorContinueKind {
        if let m = node.calledExpression.as(MemberAccessExprSyntax.self), m.base == nil,
           ["target", "executableTarget", "testTarget", "macro"].contains(m.declName.baseName.text),
           node.arguments.first?.label?.text == "name" {
            calls.append((m.declName.baseName.text, node.arguments))
        }
        return .visitChildren
    }
}

func spmTargets(root: String, manifest: String, swiftFiles: [String], packageDirs: [String]) -> [Target] {
    let dir = parent(manifest)
    guard let source = try? String(contentsOfFile: join(root, manifest), encoding: .utf8) else { return [] }
    let tree = Parser.parse(source: source)
    var constants: [String: String] = [:]
    for item in tree.statements {
        if let v = item.item.as(VariableDeclSyntax.self), let b = v.bindings.first,
           let name = b.pattern.as(IdentifierPatternSyntax.self)?.identifier.text,
           let value = stringLiteral(b.initializer?.value, constants: constants) {
            constants[name] = value
        }
    }
    let finder = TargetCalls(viewMode: .sourceAccurate)
    finder.walk(tree)
    let nested = packageDirs.filter { $0 != dir && under($0, dir) }
    let realRoot = URL(fileURLWithPath: root).resolvingSymlinksInPath().path
    var result: [Target] = []
    for (kind, args) in finder.calls {
        var name = "", path: String?, excludes: [String] = [], sources: [String]?
        for arg in args {
            switch arg.label?.text {
            case "name": name = stringLiteral(arg.expression, constants: constants) ?? ""
            case "path": path = stringLiteral(arg.expression, constants: constants)
            case "exclude":
                excludes = arg.expression.as(ArrayExprSyntax.self)?.elements
                    .compactMap { stringLiteral($0.expression, constants: constants) } ?? []
            case "sources":
                sources = arg.expression.as(ArrayExprSyntax.self)?.elements
                    .compactMap { stringLiteral($0.expression, constants: constants) }
            default: break
            }
        }
        if name.isEmpty { continue }
        let isTest = kind == "testTarget"
        var targetDir = normalize(join(dir, path ?? ((isTest ? "Tests/" : "Sources/") + name)))
        // A target folder can be a symlink into another part of the repository.
        let real = URL(fileURLWithPath: join(root, targetDir)).resolvingSymlinksInPath().path
        if real.hasPrefix(realRoot + "/") { targetDir = String(real.dropFirst(realRoot.count + 1)) }
        func inside(_ file: String, _ relative: String) -> Bool {
            let full = normalize(join(targetDir, relative))
            return file == full || under(file, full)
        }
        var files = swiftFiles.filter { f in under(f, targetDir) && !nested.contains(where: { n in under(f, n) }) }
        files = files.filter { f in !excludes.contains { inside(f, $0) } }
        if let sources { files = files.filter { f in sources.contains { inside(f, $0) } } }
        result.append(Target(name: name, config: manifest, dir: dir, files: files, isTest: isTest, kind: "spm"))
    }
    return result
}

// MARK: Xcode

func xcodeTargets(root: String, project: String, known: Set<String>, swiftFiles: [String]) -> [Target] {
    let projectDir = parent(project)
    guard let data = FileManager.default.contents(atPath: join(root, join(project, "project.pbxproj"))),
          let plist = try? PropertyListSerialization.propertyList(from: data, format: nil) as? [String: Any],
          let objects = plist["objects"] as? [String: [String: Any]] else { return [] }
    var parentOf: [String: String] = [:]
    for id in objects.keys.sorted() {
        for child in objects[id]?["children"] as? [String] ?? [] where parentOf[child] == nil { parentOf[child] = id }
    }
    var pathCache: [String: String?] = [:]
    func pathOf(_ id: String) -> String? {
        if let cached = pathCache[id] { return cached }
        guard let object = objects[id] else { return nil }
        let own = object["path"] as? String ?? ""
        var result: String?
        switch object["sourceTree"] as? String ?? "<group>" {
        case "<group>":
            if let p = parentOf[id] { result = pathOf(p).map { join($0, own) } } else { result = join(projectDir, own) }
        case "SOURCE_ROOT": result = join(projectDir, own)
        default: result = nil
        }
        result = result.map(normalize)
        pathCache[id] = result
        return result
    }
    // Exceptions of folder-synchronized groups: group → target → paths relative to the group.
    var exceptions: [String: [String: [String]]] = [:]
    for (id, object) in objects where object["isa"] as? String == "PBXFileSystemSynchronizedRootGroup" {
        for exceptionID in object["exceptions"] as? [String] ?? [] {
            guard let ex = objects[exceptionID], ex["isa"] as? String == "PBXFileSystemSynchronizedBuildFileExceptionSet",
                  let target = ex["target"] as? String else { continue }
            exceptions[id, default: [:]][target] = ex["membershipExceptions"] as? [String] ?? []
        }
    }
    var result: [Target] = []
    let nativeTargets = objects.filter { $0.value["isa"] as? String == "PBXNativeTarget" }
        .map { (id: $0.key, object: $0.value, name: $0.value["name"] as? String ?? $0.key) }
        .sorted { ($0.name, $0.id) < ($1.name, $1.id) }
    for (id, object, name) in nativeTargets {
        let productType = object["productType"] as? String ?? ""
        var files = Set<String>()
        for phase in object["buildPhases"] as? [String] ?? [] {
            guard objects[phase]?["isa"] as? String == "PBXSourcesBuildPhase" else { continue }
            for buildFile in objects[phase]?["files"] as? [String] ?? [] {
                if let ref = objects[buildFile]?["fileRef"] as? String, let path = pathOf(ref), path.hasSuffix(".swift") {
                    files.insert(path)
                }
            }
        }
        let groups = object["fileSystemSynchronizedGroups"] as? [String] ?? []
        for group in groups {
            guard let folder = pathOf(group) else { continue }
            let excluded = Set((exceptions[group]?[id] ?? []).map { normalize(join(folder, $0)) })
            for file in swiftFiles where under(file, folder) && !excluded.contains(file) { files.insert(file) }
        }
        // Folders of other targets that add files to this one through their exceptions.
        for group in exceptions.keys.sorted() where !groups.contains(group) {
            guard let list = exceptions[group]?[id], let folder = pathOf(group) else { continue }
            for relative in list where relative.hasSuffix(".swift") { files.insert(normalize(join(folder, relative))) }
        }
        let isTest = productType.contains("unit-test") || productType.contains("ui-testing")
        result.append(Target(name: name, config: project, dir: projectDir,
                             files: files.filter { known.contains($0) }.sorted(), isTest: isTest, kind: "xcode"))
    }
    return result
}

// MARK: CocoaPods

func globRegex(_ glob: String) -> NSRegularExpression? {
    var pattern = "^"
    var i = glob.startIndex
    while i < glob.endIndex {
        if glob[i...].hasPrefix("**/") {
            pattern += "(?:.*/)?"
            i = glob.index(i, offsetBy: 3)
            continue
        }
        switch glob[i] {
        case "*": pattern += "[^/]*"
        case "?": pattern += "[^/]"
        case "{": pattern += "(?:"
        case "}": pattern += ")"
        case ",": pattern += "|"
        default: pattern += NSRegularExpression.escapedPattern(for: String(glob[i]))
        }
        i = glob.index(after: i)
    }
    return try? NSRegularExpression(pattern: pattern + "$")
}

func podTarget(root: String, podspec: String, swiftFiles: [String]) -> Target? {
    guard let text = try? String(contentsOfFile: join(root, podspec), encoding: .utf8) else { return nil }
    let dir = parent(podspec)
    // Every `source_files =` of the spec and its subspecs, which CocoaPods builds into one module: an array, or one
    // or more comma-separated strings that may run over several lines.
    func globs(_ key: String) -> [String] {
        let assignment = try! NSRegularExpression(
            pattern: "\\.\(key)\\s*=\\s*(\\[[^\\]]*\\]|['\"][^'\"]*['\"](?:\\s*,\\s*['\"][^'\"]*['\"])*)")
        let literal = try! NSRegularExpression(pattern: "['\"]([^'\"]*)['\"]")
        return assignment.matches(in: text, range: NSRange(text.startIndex..., in: text)).flatMap { match in
            let value = String(text[Range(match.range(at: 1), in: text)!])
            return literal.matches(in: value, range: NSRange(value.startIndex..., in: value))
                .map { String(value[Range($0.range(at: 1), in: value)!]) }
        }
    }
    let includes = globs("source_files").compactMap(globRegex)
    let excludes = globs("exclude_files").compactMap(globRegex)
    if includes.isEmpty { return nil }
    let files = swiftFiles.filter { file in
        guard under(file, dir) else { return false }
        let relative = dir.isEmpty ? file : String(file.dropFirst(dir.count + 1))
        let range = NSRange(relative.startIndex..., in: relative)
        return includes.contains { $0.firstMatch(in: relative, range: range) != nil }
            && !excludes.contains { $0.firstMatch(in: relative, range: range) != nil }
    }
    if files.isEmpty { return nil }
    let name = String(podspec.split(separator: "/").last!.dropLast(".podspec".count))
    return Target(name: name, config: podspec, dir: dir, files: files, isTest: false, kind: "pod")
}
