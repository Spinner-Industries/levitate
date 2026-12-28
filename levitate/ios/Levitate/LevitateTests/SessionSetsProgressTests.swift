import XCTest
@testable import Levitate

/// The bar above a workout in progress: sets logged against the sets planned.
final class SessionSetsProgressTests: XCTestCase {

    func testNothingPlannedShowsOnlyTheLoggedCount() {
        XCTAssertEqual(progress().label, "0 sets")
        XCTAssertEqual(progress((0, nil)).label, "0 sets")
        XCTAssertEqual(progress((1, nil)).label, "1 set")
        XCTAssertEqual(progress((3, nil), (2, nil)).label, "5 sets")
        XCTAssertEqual(progress((2, 0)).label, "2 sets", "a plan of zero sets is no plan")
    }

    func testPartlyDoneCountsAgainstThePlan() {
        XCTAssertEqual(progress((0, 3), (0, 3)).label, "0 of 6 sets")
        XCTAssertEqual(progress((2, 3), (0, 3)).label, "2 of 6 sets")
        XCTAssertEqual(progress((3, 3), (3, 3)).label, "6 of 6 sets")
        XCTAssertEqual(progress((0, 1)).label, "0 of 1 set")
    }

    func testSetsBeyondThePlanRaiseTheTotal() {
        XCTAssertEqual(progress((5, 1)).label, "5 of 5 sets")
        XCTAssertEqual(progress((5, 3), (0, 3)).label, "5 of 8 sets",
                       "extra sets of one exercise don't stand in for another's")
        XCTAssertEqual(progress((4, nil), (0, 3)).label, "4 of 7 sets",
                       "nor do sets of an exercise with no plan")
    }

    func testBarFractionStaysBetweenZeroAndOne() {
        XCTAssertEqual(progress().fraction, 0)
        XCTAssertEqual(progress((0, nil)).fraction, 0)
        XCTAssertEqual(progress((5, nil)).fraction, 1)
        XCTAssertEqual(progress((0, 3)).fraction, 0)
        XCTAssertEqual(progress((3, 3), (0, 3)).fraction, 0.5)
        XCTAssertEqual(progress((5, 1)).fraction, 1)
    }

    // MARK: - Helpers

    private func progress(_ exercises: (Int, Int?)...) -> SessionSetsProgress {
        SessionSetsProgress(exercises: exercises.map { .init(loggedCount: $0.0, plannedCount: $0.1) })
    }
}
