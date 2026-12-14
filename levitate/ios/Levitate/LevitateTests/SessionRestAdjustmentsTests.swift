import XCTest
@testable import Levitate

/// −15 s / +15 s on a running rest (#2349): the running rest's end moves, and
/// the new length is kept for the exercise's remaining sets this session.
final class SessionRestAdjustmentsTests: XCTestCase {

    private let now = Date(timeIntervalSince1970: 1_000_000)

    func testPlusFifteenMovesTheEndDateAndTheStoredRest() {
        var adjustments = SessionRestAdjustments()
        let end = now.addingTimeInterval(40)

        let moved = SessionRestAdjustments.endDate(end, movedBy: SessionRestAdjustments.step, now: now)
        adjustments.adjust("ex-1", planned: 90, by: SessionRestAdjustments.step)

        XCTAssertEqual(moved, now.addingTimeInterval(55))
        XCTAssertEqual(adjustments.duration(for: "ex-1", planned: 90), 105)
    }

    func testAdjustmentsAccumulateAcrossTaps() {
        var adjustments = SessionRestAdjustments()
        adjustments.adjust("ex-1", planned: 90, by: 15)
        adjustments.adjust("ex-1", planned: 90, by: 15)
        adjustments.adjust("ex-1", planned: 90, by: -15)
        XCTAssertEqual(adjustments.duration(for: "ex-1", planned: 90), 105)
    }

    func testOtherRestsKeepTheirPlannedLength() {
        var adjustments = SessionRestAdjustments()
        adjustments.adjust("ex-1", planned: 90, by: 15)
        XCTAssertEqual(adjustments.duration(for: "ex-2", planned: 60), 60)
        XCTAssertEqual(adjustments.duration(for: "afterround-ss", planned: 120), 120)
    }

    func testMinusFifteenNeverGoesBelowZero() {
        var adjustments = SessionRestAdjustments()
        adjustments.adjust("ex-1", planned: 10, by: -15)
        XCTAssertEqual(adjustments.duration(for: "ex-1", planned: 10), 0)

        let end = now.addingTimeInterval(5)
        XCTAssertEqual(SessionRestAdjustments.endDate(end, movedBy: -15, now: now), now)
        XCTAssertEqual(SessionRestAdjustments.remaining(5, movedBy: -15), 0)
    }

    func testMinusFifteenShortensTheRunningRest() {
        let end = now.addingTimeInterval(40)
        XCTAssertEqual(SessionRestAdjustments.endDate(end, movedBy: -15, now: now), now.addingTimeInterval(25))
        XCTAssertEqual(SessionRestAdjustments.remaining(40, movedBy: -15), 25)
    }

    func testSetReplacesTheRestForTheSession() {
        var adjustments = SessionRestAdjustments()
        adjustments.adjust("afterround-ss", planned: 90, by: 15)
        adjustments.set("afterround-ss", to: 45)
        XCTAssertEqual(adjustments.duration(for: "afterround-ss", planned: 90), 45)
        // 0 is a real value for a superset rest, not "use the plan".
        adjustments.set("afterround-ss", to: 0)
        XCTAssertEqual(adjustments.duration(for: "afterround-ss", planned: 90), 0)
        adjustments.set("afterround-ss", to: -5)
        XCTAssertEqual(adjustments.duration(for: "afterround-ss", planned: 90), 0)
    }

    func testResetRestoresThePlannedLength() {
        var adjustments = SessionRestAdjustments()
        adjustments.adjust("ex-1", planned: 90, by: 15)
        adjustments.reset("ex-1")
        XCTAssertEqual(adjustments.duration(for: "ex-1", planned: 75), 75)
    }

    /// The ring grows with +15 s and never reads more than full.
    func testRingTotalFollowsTheAdjustment() {
        XCTAssertEqual(SessionRestAdjustments.ringTotal(60, movedBy: 15, remaining: 55), 75)
        XCTAssertEqual(SessionRestAdjustments.ringTotal(60, movedBy: -15, remaining: 25), 45)
        XCTAssertEqual(SessionRestAdjustments.ringTotal(10, movedBy: -15, remaining: 0), 0)
        XCTAssertEqual(SessionRestAdjustments.ringTotal(20, movedBy: -15, remaining: 18), 18)
    }
}
