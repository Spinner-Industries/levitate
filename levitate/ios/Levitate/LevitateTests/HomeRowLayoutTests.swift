import XCTest
import SwiftUI
@testable import Levitate

/// Home's Today and This Week rows keep each element in its own space at
/// accessibility sizes (#2147).
final class HomeRowLayoutTests: XCTestCase {

    /// A scheduled row's coach badge sits beside the name up to the largest standard
    /// size and drops below it at accessibility sizes.
    func testScheduledRowStacksBadgeOnlyAtAccessibilitySizes() {
        for size in [DynamicTypeSize.xSmall, .large, .xxxLarge] {
            XCTAssertFalse(TodayWorkoutRow.stacksBadge(at: size), "\(size)")
        }
        for size in [DynamicTypeSize.accessibility1, .accessibility3, .accessibility5] {
            XCTAssertTrue(TodayWorkoutRow.stacksBadge(at: size), "\(size)")
        }
    }
}
