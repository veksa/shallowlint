// swift-tools-version:6.0
// The Swift frontend of shallowlint: reads the Swift of a repository's SwiftPM packages, Xcode projects and pods with
// SwiftSyntax — parse, a symbol table per target, receiver types — and prints their model as JSON. No build, no
// compiler index. swift-syntax is pinned to the release of the toolchain it is built with (6.4 → 604).
import PackageDescription

let package = Package(
    name: "shallowlint-swift",
    platforms: [.macOS(.v13)],
    products: [
        .executable(name: "shallowlint-swift", targets: ["shallowlint-swift"]),
    ],
    dependencies: [
        .package(url: "https://github.com/swiftlang/swift-syntax.git", exact: "604.0.0"),
    ],
    targets: [
        .target(
            name: "ShallowlintSwift",
            dependencies: [
                .product(name: "SwiftSyntax", package: "swift-syntax"),
                .product(name: "SwiftParser", package: "swift-syntax"),
                .product(name: "SwiftOperators", package: "swift-syntax"),
            ],
            swiftSettings: [.swiftLanguageMode(.v5)]
        ),
        .executableTarget(
            name: "shallowlint-swift",
            dependencies: ["ShallowlintSwift"],
            swiftSettings: [.swiftLanguageMode(.v5)]
        ),
        .testTarget(
            name: "ShallowlintSwiftTests",
            dependencies: ["ShallowlintSwift"],
            swiftSettings: [.swiftLanguageMode(.v5)]
        ),
    ]
)
