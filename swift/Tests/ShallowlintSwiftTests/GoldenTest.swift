import Foundation
import XCTest
@testable import ShallowlintSwift

/// Golden models: each case under test/fixtures/swift — `model` and every `<rule>/<side>` — is read and its model compared with `<case>.golden.json` beside it. The Go rule tests read
/// the same files. To record them again: `SHALLOWLINT_UPDATE=1 swift test`.
final class GoldenTest: XCTestCase {
    let repository = URL(fileURLWithPath: #filePath).deletingLastPathComponent().deletingLastPathComponent()
        .deletingLastPathComponent().deletingLastPathComponent()
    var fixtures: URL { repository.appendingPathComponent("test/fixtures/swift") }
    let update = !(ProcessInfo.processInfo.environment["SHALLOWLINT_UPDATE"] ?? "").isEmpty

    func hasMarker(_ dir: URL) -> Bool {
        let names = (try? FileManager.default.contentsOfDirectory(atPath: dir.path)) ?? []
        return names.contains { $0 == "Package.swift" || $0.hasSuffix(".xcodeproj") || $0.hasSuffix(".podspec") }
    }

    func folders(under dir: URL) -> [URL] {
        var result: [URL] = []
        var pending = [dir]
        while let folder = pending.popLast() {
            result.append(folder)
            let names = (try? FileManager.default.contentsOfDirectory(atPath: folder.path)) ?? []
            for name in names where !name.hasPrefix(".") && !name.hasSuffix(".xcodeproj") {
                var isDir: ObjCBool = false
                let child = folder.appendingPathComponent(name)
                if FileManager.default.fileExists(atPath: child.path, isDirectory: &isDir), isDir.boolValue {
                    pending.append(child)
                }
            }
        }
        return result.sorted { $0.path < $1.path }
    }

    /// `model`, a repository of several projects, and each `<rule>/<side>`.
    func cases() -> [URL] {
        let children = folders(under: fixtures).filter { $0.deletingLastPathComponent().path == fixtures.path }
        return children.flatMap { child in
            child.lastPathComponent == "model" ? [child]
                : folders(under: child).filter { $0.deletingLastPathComponent().path == child.path }
        }
    }

    /// The projects of a case, as shallowlint finds them: folders with a manifest.
    func projects(_ caseDir: URL) -> [String] {
        folders(under: caseDir).filter(hasMarker).map { folder in
            folder.path == caseDir.path ? "" : String(folder.path.dropFirst(caseDir.path.count + 1))
        }
    }

    func model(_ caseDir: URL, tests: Bool = true) -> String {
        buildModel(Options(root: caseDir.path, projects: projects(caseDir), tests: tests))
    }

    func testModelsMatchTheGoldenFiles() throws {
        let all = cases()
        XCTAssertGreaterThanOrEqual(all.count, 7, "found \(all.count) cases under \(fixtures.path)")
        var failed: [String] = []
        for caseDir in all {
            // The frontend's version is written as 0.0.0: a release bumps the version, not the goldens.
            let output = model(caseDir).replacingOccurrences(
                of: "\"frontend\":\"shallowlint-swift \(frontendVersion)\"", with: "\"frontend\":\"shallowlint-swift 0.0.0\"") + "\n"
            let golden = caseDir.deletingLastPathComponent().appendingPathComponent(caseDir.lastPathComponent + ".golden.json")
            if update {
                try output.write(to: golden, atomically: true, encoding: .utf8)
                continue
            }
            guard let expected = try? String(contentsOf: golden, encoding: .utf8) else {
                XCTFail("no golden file \(golden.path)")
                continue
            }
            if expected != output { failed.append(String(caseDir.path.dropFirst(fixtures.path.count + 1))) }
        }
        XCTAssertEqual(failed, [], "models differ from the golden files; record with SHALLOWLINT_UPDATE=1 and review the diff")
    }

    func testTheOutputIsTheSameOnEveryRun() {
        let caseDir = fixtures.appendingPathComponent("model")
        XCTAssertEqual(model(caseDir), model(caseDir))
    }

    func testTestTargetsAreReadAndListedAsTestsOnlyWithTheFlag() {
        let caseDir = fixtures.appendingPathComponent("model")
        XCTAssertFalse(model(caseDir, tests: false).contains("StoreTests"))
        let output = model(caseDir)
        XCTAssertTrue(output.contains("\"tests\":[\""), output)
        // The test's uses of the code are references from its file.
        XCTAssertTrue(output.contains("\"module\":\"kit/Tests/KitTests/FormatterTests\""), output)
    }

    func testTheFileListLimitsTheModel() {
        let caseDir = fixtures.appendingPathComponent("model")
        let output = buildModel(Options(root: caseDir.path, projects: ["kit"], files: ["kit/Sources/Kit/Formatter.swift"]))
        XCTAssertTrue(output.contains("\"name\":\"Formatter\""))
        XCTAssertFalse(output.contains("main.swift"))
    }

    func testTargetsComeFromEveryKindOfManifest() {
        let caseDir = fixtures.appendingPathComponent("model")
        let projects = projects(caseDir).map { findProject(root: caseDir.path, dir: $0) }
        let files = walkSources(root: caseDir.path, projects: projects.map(\.dir))
        let targets = discoverTargets(root: caseDir.path, projects: projects, swiftFiles: files)
        let summary = targets.map { "\($0.kind) \($0.name)\($0.isTest ? " test" : ""): \($0.files.joined(separator: " "))" }
        XCTAssertEqual(summary, [
            "xcode DemoApp: app/DemoApp/DemoApp.swift app/DemoApp/Store.swift app/Legacy/Bridge.swift",
            "xcode DemoAppTests test: app/DemoAppTests/StoreTests.swift",
            "spm Kit: kit/Sources/Kit/Formatter.swift",
            "spm kitctl: kit/Sources/kitctl/main.swift",
            "spm KitTests test: kit/Tests/KitTests/FormatterTests.swift",
            "pod DemoPod: pod/ios/PodModule.swift",
            "loose loose:app/DemoApp: app/DemoApp/Preview.swift",
            "loose loose:pod/ios/Internal: pod/ios/Internal/Scratch.swift",
        ])
    }

    func testAPodIsOneModuleOfAllItsSubspecsSourceFiles() throws {
        let root = FileManager.default.temporaryDirectory.appendingPathComponent("pod-\(UUID().uuidString)")
        try FileManager.default.createDirectory(at: root, withIntermediateDirectories: true)
        defer { try? FileManager.default.removeItem(at: root) }
        try """
        Pod::Spec.new do |s|
          s.name = 'Demo'
          s.subspec 'Core' do |core|
            core.source_files = 'Core.swift', 'Link.swift',
                                'Dht/Format.swift'
          end
          s.subspec 'Module' do |mod|
            mod.source_files = ['Module.swift']
          end
        end
        """.write(to: root.appendingPathComponent("Demo.podspec"), atomically: true, encoding: .utf8)
        let files = ["Core.swift", "Link.swift", "Dht/Format.swift", "Module.swift", "Scratch.swift"]
        let target = try XCTUnwrap(podTarget(root: root.path, podspec: "Demo.podspec", swiftFiles: files))
        XCTAssertEqual(target.files, ["Core.swift", "Link.swift", "Dht/Format.swift", "Module.swift"])
    }

    func testOptionsFollowTheProtocol() throws {
        let options = try parseOptions(["--root", "/r", "--project", "", "--project", "a/./b", "--files-from", "-"]) {
            "a/b/X.swift\n\na/b/Y.swift\n"
        }
        XCTAssertEqual(options.root, "/r")
        XCTAssertEqual(options.projects, ["", "a/b"])
        XCTAssertEqual(options.files, ["a/b/X.swift", "a/b/Y.swift"])
        XCTAssertThrowsError(try parseOptions(["--project", "a"]) { "" })
        XCTAssertThrowsError(try parseOptions(["--root", "/r", "--bogus"]) { "" })
    }

    func testTheVersionIsShallowlints() throws {
        let data = try Data(contentsOf: repository.appendingPathComponent("package.json"))
        let package = try JSONSerialization.jsonObject(with: data) as? [String: Any]
        XCTAssertEqual(package?["version"] as? String, frontendVersion)
    }
}
