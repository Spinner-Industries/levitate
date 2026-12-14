import XCTest
import SwiftUI
@testable import Levitate

/// The one card treatment (#2375): what each style fills and strokes with.
final class CardStyleTests: XCTestCase {

    func testStandardIsTheSurfaceWithAHairline() {
        let style = CardStyle.standard
        XCTAssertEqual(style.fill, Color.Theme.surface)
        XCTAssertEqual(style.stroke, Color(.separator))
        XCTAssertEqual(style.strokeWidth, 0.5)
    }

    func testEmphasisedKeepsTheSurfaceAndStrokesInItsTint() {
        let style = CardStyle.emphasised(Color.Theme.rest)
        XCTAssertEqual(style.fill, Color.Theme.surface)
        XCTAssertEqual(style.stroke, Color.Theme.rest.opacity(0.5))
        XCTAssertEqual(style.strokeWidth, 1)
    }

    func testEmphasisedDefaultsToTheAccent() {
        XCTAssertEqual(CardStyle.emphasised(), .emphasised(Color.Theme.accent))
    }

    func testTintedFillsWithItsTintAndHasNoStroke() {
        let style = CardStyle.tinted(Color.Theme.accent)
        XCTAssertEqual(style.fill, Color.Theme.accent.opacity(0.1))
        XCTAssertEqual(style.strokeWidth, 0)
    }

    func testCardsUseTheThemeRadius() {
        XCTAssertEqual(CardStyle.defaultRadius, Theme.Radius.medium)
    }
}
