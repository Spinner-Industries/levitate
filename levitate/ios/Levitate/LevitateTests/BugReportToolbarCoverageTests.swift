import XCTest

/// Toolbar items don't carry down a navigation stack or into sheets, so every
/// screen adds the bug button itself (#2288). This lint fails on a
/// `.navigationTitle` that isn't followed within a few lines by
/// `.bugReportToolbarItem()`, so a new screen can't silently drop it.
///
/// A view embedded inline in a screen that already adds the button would show
/// a second one; it says so with a `// bug-button: inherited — <why>` comment
/// in place of the modifier.
final class BugReportToolbarCoverageTests: XCTestCase {
    /// Screens with a title that must not offer the button.
    private static let exempt: Set<String> = [
        "BugReportSheet.swift",  // the report sheet itself
    ]

    private static let inheritedMarker = "// bug-button: inherited"

    /// How far after the title the modifier may sit, in lines.
    private static let window = 3

    private var sourceRoot: URL {
        URL(fileURLWithPath: #filePath)
            .deletingLastPathComponent()
            .deletingLastPathComponent()
            .appendingPathComponent("Levitate")
    }

    private func swiftFiles() throws -> [URL] {
        let enumerator = try XCTUnwrap(FileManager.default.enumerator(at: sourceRoot, includingPropertiesForKeys: nil))
        return enumerator.compactMap { $0 as? URL }.filter { $0.pathExtension == "swift" }
    }

    func testEveryNavigationTitleHasTheBugButton() throws {
        let files = try swiftFiles()
        XCTAssertGreaterThan(files.count, 50, "app sources not found under \(sourceRoot.path)")

        var titled = 0
        var missing: [String] = []
        for file in files where !Self.exempt.contains(file.lastPathComponent) {
            let lines = try String(contentsOf: file, encoding: .utf8).components(separatedBy: "\n")
            for (index, line) in lines.enumerated() where line.contains(".navigationTitle(") {
                titled += 1
                let following = lines[index...].prefix(Self.window + 1)
                if !following.contains(where: { $0.contains(".bugReportToolbarItem(") || $0.contains(Self.inheritedMarker) }) {
                    missing.append("\(file.lastPathComponent):\(index + 1)")
                }
            }
        }
        XCTAssertGreaterThan(titled, 0)
        XCTAssertEqual(missing, [], "add .bugReportToolbarItem() after .navigationTitle at these lines")
    }

    func testExemptFilesExist() throws {
        let names = Set(try swiftFiles().map(\.lastPathComponent))
        XCTAssertTrue(Self.exempt.isSubset(of: names), "stale exemption: \(Self.exempt.subtracting(names))")
    }
}
