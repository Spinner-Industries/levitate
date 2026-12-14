import XCTest
@testable import Levitate

final class InjuryLabelTests: XCTestCase {
    func testReferenceKeysReadAsLabels() {
        XCTAssertEqual(InjuryLabel.text("upper_back"), "Upper back")
        XCTAssertEqual(InjuryLabel.text("shoulder"), "Shoulder")
        XCTAssertEqual(InjuryLabel.text("tendinopathy"), "Tendinopathy")
        XCTAssertEqual(InjuryLabel.text(""), "")
    }
}
