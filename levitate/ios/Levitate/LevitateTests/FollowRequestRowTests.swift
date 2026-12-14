import XCTest
import SwiftUI
@testable import Levitate

final class FollowRequestRowTests: XCTestCase {
    /// Follow Requests keeps the person beside Accept and Decline up to the
    /// largest standard size; accessibility sizes stack the buttons under the
    /// person so no label breaks mid-word (#2945).
    func testRequestRowsStackOnlyAtAccessibilitySizes() {
        for size in [DynamicTypeSize.xSmall, .large, .xxxLarge] {
            XCTAssertFalse(FollowRequestsView.stacks(at: size), "\(size)")
        }
        for size in [DynamicTypeSize.accessibility1, .accessibility3, .accessibility5] {
            XCTAssertTrue(FollowRequestsView.stacks(at: size), "\(size)")
        }
    }

    /// A person row puts the avatar above the name at accessibility sizes, so
    /// the handle has the row's full width (#2945).
    func testPersonRowsStackOnlyAtAccessibilitySizes() {
        for size in [DynamicTypeSize.xSmall, .large, .xxxLarge] {
            XCTAssertFalse(PersonRow.stacks(at: size), "\(size)")
        }
        for size in [DynamicTypeSize.accessibility1, .accessibility3, .accessibility5] {
            XCTAssertTrue(PersonRow.stacks(at: size), "\(size)")
        }
    }
}
