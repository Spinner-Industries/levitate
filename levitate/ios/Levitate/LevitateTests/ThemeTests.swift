import XCTest
import SwiftUI
import UIKit
@testable import Levitate

/// The theme tokens (ADR 057, #2374): every colour token is an asset with a
/// light and a dark value, and the accent comes from the app icon.
final class ThemeTests: XCTestCase {
    private func resolved(_ token: Color.Theme.Token, _ style: UIUserInterfaceStyle) throws -> UIColor {
        let traits = UITraitCollection(userInterfaceStyle: style)
        let named = try XCTUnwrap(UIColor(named: token.rawValue, in: .main, compatibleWith: traits),
                                  "no colour set named \(token.rawValue) in Assets.xcassets")
        return named.resolvedColor(with: traits)
    }

    func testTheTokens() {
        XCTAssertEqual(Color.Theme.Token.allCases, [
            .accent, .rest, .record, .success, .todo, .warning, .danger, .coach, .surface, .onTint,
        ])
    }

    func testEveryTokenIsAnAssetWithItsOwnDarkValue() throws {
        for token in Color.Theme.Token.allCases {
            let light = try resolved(token, .light)
            let dark = try resolved(token, .dark)
            XCTAssertNotEqual(light, dark, "\(token.rawValue) has no dark value")
        }
    }

    func testTheTokenColoursAreTheAssets() {
        XCTAssertEqual(Color.Theme.accent, Color("AccentColor"))
        XCTAssertEqual(Color.Theme.rest, Color.Theme.Token.rest.color)
        XCTAssertEqual(Color.Theme.record, Color.Theme.Token.record.color)
        XCTAssertEqual(Color.Theme.success, Color.Theme.Token.success.color)
        XCTAssertEqual(Color.Theme.todo, Color.Theme.Token.todo.color)
        XCTAssertEqual(Color.Theme.warning, Color.Theme.Token.warning.color)
        XCTAssertEqual(Color.Theme.danger, Color.Theme.Token.danger.color)
        XCTAssertEqual(Color.Theme.coach, Color.Theme.Token.coach.color)
        XCTAssertEqual(Color.Theme.surface, Color.Theme.Token.surface.color)
        XCTAssertEqual(Color.Theme.onTint, Color.Theme.Token.onTint.color)
    }

    /// The icon's glow is a cyan-blue around 200°; both appearances keep that hue.
    func testTheAccentIsTheIconsCyanBlue() throws {
        for style in [UIUserInterfaceStyle.light, .dark] {
            var hue: CGFloat = 0, saturation: CGFloat = 0, brightness: CGFloat = 0, alpha: CGFloat = 0
            XCTAssertTrue(try resolved(.accent, style).getHue(&hue, saturation: &saturation, brightness: &brightness, alpha: &alpha))
            XCTAssertEqual(Double(hue * 360), 200, accuracy: 10, "\(style.rawValue)")
            XCTAssertGreaterThan(saturation, 0.7, "\(style.rawValue)")
        }
    }

    /// Still-to-do workouts are yellow (#107): a hue near 50°, apart from the
    /// warning token's orange and the accent's blue.
    func testTodoIsYellow() throws {
        for style in [UIUserInterfaceStyle.light, .dark] {
            var hue: CGFloat = 0, saturation: CGFloat = 0, brightness: CGFloat = 0, alpha: CGFloat = 0
            XCTAssertTrue(try resolved(.todo, style).getHue(&hue, saturation: &saturation, brightness: &brightness, alpha: &alpha))
            XCTAssertEqual(Double(hue * 360), 50, accuracy: 6, "\(style.rawValue)")
            XCTAssertGreaterThan(saturation, 0.8, "\(style.rawValue)")
        }
    }

    func testSpacingAndRadiiAscend() {
        let spacing = [Theme.Spacing.xSmall, Theme.Spacing.small, Theme.Spacing.medium, Theme.Spacing.large, Theme.Spacing.xLarge]
        XCTAssertEqual(spacing, spacing.sorted())
        XCTAssertEqual(Set(spacing).count, spacing.count)
        let radii = [Theme.Radius.small, Theme.Radius.medium, Theme.Radius.large]
        XCTAssertEqual(radii, radii.sorted())
        XCTAssertEqual(Set(radii).count, radii.count)
    }
}

/// Colours are named only in `Theme.swift` (#2374). This lint fails on a
/// system colour (`.orange`, `Color.red`, `Color.accentColor`…) or a colour
/// built from components anywhere else in the app's sources, so a view can't
/// drift off the palette.
///
/// A colour that must not follow the theme says so with a
/// `// theme: exempt — <why>` comment on its line.
final class ThemeColorLiteralTests: XCTestCase {
    private static let exempt: Set<String> = [
        "Theme.swift",     // the palette itself
        "BandData.swift",  // each band's swatch is the physical band's colour
    ]

    private static let exemptMarker = "// theme: exempt"

    private static let literal = try! NSRegularExpression(pattern:
        #"(?<!Palette)\.(red|orange|yellow|green|mint|teal|cyan|blue|indigo|purple|pink|brown|gray|grey|white|black|accentColor)\b"#
        + #"|\bColor\((red|hue|white|\.sRGB|\.displayP3|#colorLiteral)\b"#
        + #"|\bUIColor\((red|hue|white): *[0-9.]"#)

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

    /// The line with any trailing `//` comment removed, unless the `//` sits
    /// inside a string literal.
    private static func code(_ line: String) -> String {
        var inString = false
        var previous: Character?
        for index in line.indices {
            let character = line[index]
            if character == "\"" { inString.toggle() }
            if !inString, character == "/", previous == "/" {
                return String(line[..<line.index(before: index)])
            }
            previous = character
        }
        return line
    }

    func testNoColourLiteralsOutsideTheTheme() throws {
        let files = try swiftFiles()
        XCTAssertGreaterThan(files.count, 50, "app sources not found under \(sourceRoot.path)")

        var found: [String] = []
        for file in files where !Self.exempt.contains(file.lastPathComponent) {
            let lines = try String(contentsOf: file, encoding: .utf8).components(separatedBy: "\n")
            for (index, line) in lines.enumerated() where !line.contains(Self.exemptMarker) {
                let code = Self.code(line)
                if Self.literal.firstMatch(in: code, range: NSRange(code.startIndex..., in: code)) != nil {
                    found.append("\(file.lastPathComponent):\(index + 1)")
                }
            }
        }
        XCTAssertEqual(found, [], "use a Color.Theme token instead of a colour literal at these lines")
    }

    func testTheLintCatchesLiterals() {
        for line in [
            ".foregroundStyle(.orange)",
            ".background(Color.red.opacity(0.1))",
            ".tint(.accentColor)",
            "Color.accentColor",
            "Color(red: 0.2, green: 0.3, blue: 0.4)",
            "UIColor(red: 0.2, green: 0.3, blue: 0.4, alpha: 1)",
        ] {
            XCTAssertNotNil(Self.literal.firstMatch(in: line, range: NSRange(line.startIndex..., in: line)), line)
        }
        for line in [
            ".foregroundStyle(Color.Theme.warning)",
            ".foregroundStyle(.secondary)",
            "return Color.Theme.Palette.indigo",
            "Color(.tertiarySystemFill)",
            #"Text("Red band")"#,
            "let link = \"https://example.com\" ",
        ] {
            let code = Self.code(line)
            XCTAssertNil(Self.literal.firstMatch(in: code, range: NSRange(code.startIndex..., in: code)), line)
        }
        XCTAssertEqual(Self.code(".foregroundStyle(.secondary) // was .orange"), ".foregroundStyle(.secondary) ")
    }

    func testExemptFilesExist() throws {
        let names = Set(try swiftFiles().map(\.lastPathComponent))
        XCTAssertTrue(Self.exempt.isSubset(of: names), "stale exemption: \(Self.exempt.subtracting(names))")
    }
}
