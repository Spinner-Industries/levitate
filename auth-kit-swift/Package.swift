// swift-tools-version: 5.9
import PackageDescription

let package = Package(
    name: "auth-kit-swift",
    platforms: [.iOS(.v17), .macOS(.v13)],
    products: [
        .library(name: "AuthKit", targets: ["AuthKit"]),
    ],
    targets: [
        .target(
            name: "AuthKit",
            path: "Sources/AuthKit"
        ),
    ]
)
