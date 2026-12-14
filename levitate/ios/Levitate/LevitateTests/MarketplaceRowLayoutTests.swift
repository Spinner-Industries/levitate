import XCTest
import SwiftUI
@testable import Levitate

/// The Library's Workouts rows give the name the full card width at
/// accessibility sizes (#2884).
final class MarketplaceRowLayoutTests: XCTestCase {

    /// The Free badge and exercise count sit beside the name up to the largest
    /// standard size and drop below it at accessibility sizes.
    func testWorkoutRowStacksDetailsOnlyAtAccessibilitySizes() {
        for size in [DynamicTypeSize.xSmall, .large, .xxxLarge] {
            XCTAssertFalse(WorkoutMarketRow.stacksDetails(at: size), "\(size)")
        }
        for size in [DynamicTypeSize.accessibility1, .accessibility3, .accessibility5] {
            XCTAssertTrue(WorkoutMarketRow.stacksDetails(at: size), "\(size)")
        }
    }
}
