import XCTest
import SwiftUI
@testable import Levitate

final class HomePromptCardTests: XCTestCase {
    /// Home's prompt cards keep icon, text and buttons on one row up to the largest
    /// standard size; accessibility sizes stack them so the text no longer breaks
    /// mid-word in the column left between the icon and the buttons (#2146).
    func testPromptCardsStackOnlyAtAccessibilitySizes() {
        for size in [DynamicTypeSize.xSmall, .large, .xxxLarge] {
            XCTAssertFalse(HomeView.promptCardStacks(at: size), "\(size)")
        }
        for size in [DynamicTypeSize.accessibility1, .accessibility3, .accessibility5] {
            XCTAssertTrue(HomeView.promptCardStacks(at: size), "\(size)")
        }
    }
}
