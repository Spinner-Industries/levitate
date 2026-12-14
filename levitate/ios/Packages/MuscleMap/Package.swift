// swift-tools-version: 5.9

// Vendored from https://github.com/melihcolpan/MuscleMap at 1.6.4
// (7dc03071e03052e8bd4f6351e9176994cd28aa7d); see README.md for local changes.

import PackageDescription

let package = Package(
    name: "MuscleMap",
    defaultLocalization: "en",
    platforms: [
        .iOS(.v17),
        .macOS(.v14)
    ],
    products: [
        .library(
            name: "MuscleMap",
            targets: ["MuscleMap"]
        ),
    ],
    targets: [
        .target(
            name: "MuscleMap",
            path: "Sources/MuscleMap",
            resources: [.process("Resources")]
        ),
    ]
)
