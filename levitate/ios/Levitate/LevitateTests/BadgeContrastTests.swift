import XCTest
import SwiftUI
import UIKit
@testable import Levitate

/// Badge text against its own 15% tint on a list row clears WCAG 1.4.3's
/// 4.5:1 in both appearances ("Strength Milestone" was system orange
/// on pale orange, about 1.95:1 in light mode).
final class BadgeContrastTests: XCTestCase {
    private typealias RGB = (red: Double, green: Double, blue: Double)

    private func environment(_ scheme: ColorScheme) -> EnvironmentValues {
        var environment = EnvironmentValues()
        environment.colorScheme = scheme
        return environment
    }

    /// `color` drawn over `background`, both in gamma-encoded sRGB.
    private func composite(_ color: Color, over background: RGB, in environment: EnvironmentValues) -> RGB {
        let resolved = color.resolve(in: environment)
        let alpha = Double(resolved.opacity)
        func blend(_ top: Float, _ bottom: Double) -> Double { alpha * Double(top) + (1 - alpha) * bottom }
        return (blend(resolved.red, background.red), blend(resolved.green, background.green), blend(resolved.blue, background.blue))
    }

    private func luminance(_ rgb: RGB) -> Double {
        func linear(_ channel: Double) -> Double {
            channel <= 0.04045 ? channel / 12.92 : pow((channel + 0.055) / 1.055, 2.4)
        }
        return 0.2126 * linear(rgb.red) + 0.7152 * linear(rgb.green) + 0.0722 * linear(rgb.blue)
    }

    private func contrast(text: Color, tint: Color, opacity: Double = 0.15, scheme: ColorScheme) -> Double {
        let values = environment(scheme)
        let row = composite(Color(uiColor: .secondarySystemGroupedBackground), over: (0, 0, 0), in: values)
        let capsule = composite(tint.opacity(opacity), over: row, in: values)
        let foreground = composite(text, over: capsule, in: values)
        let (lighter, darker) = (max(luminance(foreground), luminance(capsule)), min(luminance(foreground), luminance(capsule)))
        return (lighter + 0.05) / (darker + 0.05)
    }

    func testGoalCategoryBadgesAreReadable() {
        let options = GoalCategoryOption.all + [GoalCategoryOption.option(for: "unknown_category")]
        for option in options {
            for scheme in [ColorScheme.light, .dark] {
                let ratio = contrast(text: option.textColor, tint: option.color, scheme: scheme)
                XCTAssertGreaterThanOrEqual(ratio, 4.5, "\(option.displayName) in \(scheme): \(ratio):1")
            }
        }
    }

    /// The badge pairs the QA check failed on, plus the tier badge's same hues.
    func testPaletteTextColoursAreReadableOnTheirTint() {
        let pairs: [(String, Color, Color)] = [
            ("orange", Color.Theme.Palette.orange, Color.Theme.Palette.orangeText),
            ("blue", Color.Theme.Palette.blue, Color.Theme.Palette.blueText),
            ("purple", Color.Theme.Palette.purple, Color.Theme.Palette.purpleText),
        ]
        for (name, tint, text) in pairs {
            for scheme in [ColorScheme.light, .dark] {
                let ratio = contrast(text: text, tint: tint, scheme: scheme)
                XCTAssertGreaterThanOrEqual(ratio, 4.5, "\(name) in \(scheme): \(ratio):1")
            }
        }
    }

    /// App Leads' Finish button: its label on the solid accent (#364: white on
    /// the dark accent was about 2.3:1).
    func testOnTintIsReadableOnTheSolidAccent() {
        for scheme in [ColorScheme.light, .dark] {
            let ratio = contrast(text: Color.Theme.onTint, tint: Color.Theme.accent, opacity: 1, scheme: scheme)
            XCTAssertGreaterThanOrEqual(ratio, 4.5, "\(scheme): \(ratio):1")
        }
    }

    /// The asset catalog has the text colours, each with its own dark value.
    func testPaletteTextColoursAreAssets() throws {
        for name in ["PaletteOrangeText", "PaletteBlueText", "PalettePurpleText"] {
            let light = try XCTUnwrap(UIColor(named: name, in: .main, compatibleWith: UITraitCollection(userInterfaceStyle: .light)), name)
            let dark = try XCTUnwrap(UIColor(named: name, in: .main, compatibleWith: UITraitCollection(userInterfaceStyle: .dark)), name)
            XCTAssertNotEqual(light.resolvedColor(with: UITraitCollection(userInterfaceStyle: .light)),
                              dark.resolvedColor(with: UITraitCollection(userInterfaceStyle: .dark)), name)
        }
    }
}
