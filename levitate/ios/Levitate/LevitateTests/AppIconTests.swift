import XCTest
import UIKit
@testable import Levitate

/// One icon per concept (ADR 057, #2376).
final class AppIconTests: XCTestCase {

    func testNoTwoConceptsShareASymbol() {
        var seen: [String: AppIcon] = [:]
        for icon in AppIcon.allCases {
            if let other = seen[icon.systemImage] {
                XCTFail("\(icon) and \(other) both use \(icon.systemImage)")
            }
            seen[icon.systemImage] = icon
        }
    }

    func testEverySymbolExists() {
        for icon in AppIcon.allCases {
            XCTAssertNotNil(UIImage(systemName: icon.systemImage), "\(icon): no SF Symbol named \(icon.systemImage)")
        }
    }

    func testTheConceptsTheIssueNames() {
        let required: [AppIcon] = [
            .workout, .progression, .exercise, .movement, .gym, .band, .machine,
            .bodyweight, .records, .reports, .checkpoints, .injuries, .goals, .reviewQueue,
        ]
        XCTAssertTrue(Set(required).isSubset(of: Set(AppIcon.allCases)))
    }

    /// The duplicates the issue called out: bands drew the training figure and
    /// machines the dumbbell.
    func testBandsAndMachinesHaveTheirOwnSymbols() {
        XCTAssertNotEqual(AppIcon.band.systemImage, AppIcon.train.systemImage)
        XCTAssertNotEqual(AppIcon.machine.systemImage, AppIcon.exercise.systemImage)
        XCTAssertNotEqual(AppIcon.band.systemImage, "figure.strengthtraining.traditional")
        XCTAssertNotEqual(AppIcon.machine.systemImage, "dumbbell")
    }
}
