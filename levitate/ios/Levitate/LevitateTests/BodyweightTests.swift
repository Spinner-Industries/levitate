import XCTest
import Foundation
@testable import Levitate

/// ADR 031 Task 8: scale bodyweight, logged in the user's weight-unit preference,
/// with a weekly prompt that is dismissible and never blocks.
final class BodyweightTests: XCTestCase {

    private let now = ServerDate.parse("2026-10-09T12:00:00Z")!
    private let day: TimeInterval = 24 * 60 * 60

    // MARK: - Weekly prompt

    func testPromptShowsWhenNothingLoggedAndNeverDismissed() {
        XCTAssertTrue(BodyweightPrompt.shouldShow(lastMeasuredAt: nil, dismissedAt: nil, now: now))
    }

    func testPromptHiddenForSevenDaysAfterDismissal() {
        for days in [0.0, 1, 6, 6.99] {
            XCTAssertFalse(
                BodyweightPrompt.shouldShow(lastMeasuredAt: nil, dismissedAt: now.addingTimeInterval(-days * day), now: now),
                "dismissed \(days) days ago"
            )
        }
        XCTAssertTrue(BodyweightPrompt.shouldShow(lastMeasuredAt: nil, dismissedAt: now.addingTimeInterval(-7 * day), now: now))
    }

    func testPromptHiddenForSevenDaysAfterAnEntry() {
        XCTAssertFalse(BodyweightPrompt.shouldShow(lastMeasuredAt: now.addingTimeInterval(-3 * day), dismissedAt: nil, now: now))
        XCTAssertTrue(BodyweightPrompt.shouldShow(lastMeasuredAt: now.addingTimeInterval(-8 * day), dismissedAt: nil, now: now))
    }

    func testRecentDismissalWinsOverStaleEntry() {
        XCTAssertFalse(BodyweightPrompt.shouldShow(
            lastMeasuredAt: now.addingTimeInterval(-30 * day),
            dismissedAt: now.addingTimeInterval(-2 * day),
            now: now
        ))
    }

    func testDismissalRoundTripsThroughStoredInterval() {
        let stored = BodyweightPrompt.storedValue(for: now)
        XCTAssertEqual(BodyweightPrompt.date(fromStored: stored), now)
        XCTAssertNil(BodyweightPrompt.date(fromStored: 0))
    }

    // MARK: - Units

    func testDisplayFollowsPreferenceRegardlessOfStoredUnit() {
        let kgEntry = BodyweightEntry(id: "a", weight: 80, unit: "kg", measuredAt: "2026-10-01T07:00:00Z")
        XCTAssertEqual(Bodyweight.label(kgEntry, unit: "kg"), "80 kg")
        XCTAssertEqual(Bodyweight.label(kgEntry, unit: "lb"), "176.4 lb")

        let lbEntry = BodyweightEntry(id: "b", weight: 180.5, unit: "lb", measuredAt: "2026-10-01T07:00:00Z")
        XCTAssertEqual(Bodyweight.label(lbEntry, unit: "lb"), "180.5 lb")
        XCTAssertEqual(Bodyweight.label(lbEntry, unit: "kg"), "81.9 kg")
    }

    func testParseAcceptsDecimalCommaAndRejectsNonPositive() {
        XCTAssertEqual(Bodyweight.parse("180.5"), 180.5)
        XCTAssertEqual(Bodyweight.parse(" 81,6 "), 81.6)
        XCTAssertNil(Bodyweight.parse(""))
        XCTAssertNil(Bodyweight.parse("0"))
        XCTAssertNil(Bodyweight.parse("-3"))
        XCTAssertNil(Bodyweight.parse("abc"))
    }

    // MARK: - Wire format

    func testDecodesEntry() throws {
        let json = #"""
        [{"id":"e1","user_id":"u1","measured_at":"2026-10-01T07:30:00Z","weight":180.5,"unit":"lb",
          "created_at":"2026-10-01T07:30:01.123Z"}]
        """#
        let entries = try JSONDecoder().decode([BodyweightEntry].self, from: Data(json.utf8))
        XCTAssertEqual(entries, [BodyweightEntry(id: "e1", weight: 180.5, unit: "lb", measuredAt: "2026-10-01T07:30:00Z")])
        XCTAssertEqual(entries[0].measuredDate, ServerDate.parse("2026-10-01T07:30:00Z"))
    }

    func testRequestEncodesSnakeCaseRFC3339() throws {
        let body = BodyweightRequest(weight: 81.6, unit: "kg", measuredAt: ServerDate.parse("2026-10-01T07:30:00Z")!)
        let object = try JSONSerialization.jsonObject(with: JSONEncoder().encode(body)) as? [String: Any]
        XCTAssertEqual(object?["weight"] as? Double, 81.6)
        XCTAssertEqual(object?["unit"] as? String, "kg")
        XCTAssertEqual(object?["measured_at"] as? String, "2026-10-01T07:30:00Z")
    }
}
