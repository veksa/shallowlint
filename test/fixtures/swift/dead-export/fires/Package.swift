// swift-tools-version:5.9
import PackageDescription

let package = Package(
    name: "Demo",
    targets: [
        .executableTarget(name: "Demo"),
        .testTarget(name: "DemoTests", dependencies: ["Demo"]),
    ]
)
