import XCTest
@testable import Levitate

/// The Live Activity's content (#2351): which set is being worked, out of how
/// many, and when the running rest ends.
final class WorkoutLiveActivityTests: XCTestCase {

    private typealias State = WorkoutActivityAttributes.ContentState
    private let now = Date(timeIntervalSince1970: 1_000_000)

    func testBeforeAnySetIsLoggedTheFirstSetIsWorked() {
        let state = State.session(exerciseName: "Push-Up", setsLogged: 0, plannedSets: 3, restEndsAt: nil, now: now)
        XCTAssertEqual(state, State(exerciseName: "Push-Up", setNumber: 1, setCount: 3, restEndsAt: nil))
        XCTAssertEqual(state.setLabel, "Set 1 of 3")
        XCTAssertEqual(state.compactSetLabel, "1/3")
    }

    func testALoggedSetMovesToTheNextAndCarriesTheRest() {
        let end = now.addingTimeInterval(90)
        let state = State.session(exerciseName: "Push-Up", setsLogged: 1, plannedSets: 3, restEndsAt: end, now: now)
        XCTAssertEqual(state.setNumber, 2)
        XCTAssertEqual(state.restEndsAt, end)
        XCTAssertEqual(state.setLabel, "Set 2 of 3")
    }

    func testTheSetNumberStopsAtThePlannedCount() {
        let state = State.session(exerciseName: "Push-Up", setsLogged: 3, plannedSets: 3, restEndsAt: nil, now: now)
        XCTAssertEqual(state.setNumber, 3)
        XCTAssertEqual(state.setLabel, "Set 3 of 3")
    }

    func testAnOpenEndedExerciseHasNoCount() {
        for planned in [nil, 0] as [Int?] {
            let state = State.session(exerciseName: "Row", setsLogged: 4, plannedSets: planned, restEndsAt: nil, now: now)
            XCTAssertNil(state.setCount)
            XCTAssertEqual(state.setLabel, "Set 5")
            XCTAssertEqual(state.compactSetLabel, "5")
        }
    }

    func testARestThatHasEndedIsDropped() {
        let state = State.session(exerciseName: "Row", setsLogged: 1, plannedSets: 3,
                                  restEndsAt: now.addingTimeInterval(-1), now: now)
        XCTAssertNil(state.restEndsAt)
    }
}
