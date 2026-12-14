import XCTest
import SwiftUI
@testable import Levitate

final class QueuedWorkoutRowTests: XCTestCase {
    /// Home's queued rows keep the name beside the repeat, calendar-plus and
    /// trash buttons up to the largest standard size; accessibility sizes stack
    /// them so the name no longer breaks mid-word in the column the buttons leave (#2149).
    func testQueuedRowsStackOnlyAtAccessibilitySizes() {
        for size in [DynamicTypeSize.xSmall, .large, .xxxLarge] {
            XCTAssertFalse(QueuedWorkoutRow.stacks(at: size), "\(size)")
        }
        for size in [DynamicTypeSize.accessibility1, .accessibility3, .accessibility5] {
            XCTAssertTrue(QueuedWorkoutRow.stacks(at: size), "\(size)")
        }
    }
}
