import XCTest
import SwiftUI
@testable import Levitate

final class QueuedWorkoutRowTests: XCTestCase {
    /// Queued rows keep the status beside the name and the menu centred up to
    /// the largest standard size; accessibility sizes put the status under the
    /// name and the menu at the name's first line.
    func testQueuedRowsStackOnlyAtAccessibilitySizes() {
        for size in [DynamicTypeSize.xSmall, .large, .xxxLarge] {
            XCTAssertFalse(QueuedWorkoutRow.stacks(at: size), "\(size)")
        }
        for size in [DynamicTypeSize.accessibility1, .accessibility3, .accessibility5] {
            XCTAssertTrue(QueuedWorkoutRow.stacks(at: size), "\(size)")
        }
    }
}
