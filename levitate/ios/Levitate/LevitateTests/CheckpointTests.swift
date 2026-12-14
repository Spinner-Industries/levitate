import XCTest
import Foundation
import AuthKit
@testable import Levitate

/// ADR 031 Task 13: fixed-load AMRAP checkpoints — scheduling, reminders, and
/// warnings for unmet standardisation conditions.
final class CheckpointTests: XCTestCase {

    private var calendar: Calendar = {
        var c = Calendar(identifier: .gregorian)
        c.timeZone = TimeZone(identifier: "UTC")!
        return c
    }()
    private let now = ServerDate.parse("2026-10-09T12:00:00Z")!
    private let day: TimeInterval = 24 * 60 * 60

    private func checkpoint(id: String = "c1", slot: String = "lower", scheduledFor: String = "2026-10-12T09:00:00Z",
                            status: String = "scheduled", performedAt: String? = nil, reps: Int? = nil,
                            warnings: [String] = []) -> AMRAPCheckpoint {
        AMRAPCheckpoint(
            id: id, slot: slot, movementName: "Squat", load: 100, loadUnit: "kg", equipmentSetting: "pins 4",
            warmup: "bar x10", scheduledFor: scheduledFor, status: status, performedAt: performedAt, reps: reps,
            warnings: warnings, comparable: status == "completed" && warnings.isEmpty
        )
    }

    private func slot(_ name: String = "lower", scheduled: AMRAPCheckpoint? = nil, history: [AMRAPCheckpoint] = [],
                      nextEligibleAt: String? = nil, offered: Bool = true) -> CheckpointSlot {
        CheckpointSlot(slot: name, scheduled: scheduled, history: history, nextEligibleAt: nextEligibleAt, dueAt: nil, offered: offered)
    }

    // MARK: - Decoding and encoding

    func testDecodesSlots() throws {
        let json = """
        [{"slot":"lower","scheduled":null,"history":[{"id":"a","user_id":"u","slot":"lower","movement_name":"Squat",
          "load":100,"load_unit":"kg","equipment_setting":"","warmup":"","scheduled_for":"2026-08-01T09:00:00Z",
          "status":"completed","performed_at":"2026-08-01T09:05:00.123Z","performed_local_minute":545,"reps":12,
          "warnings":["not_first_exercise"],"comparable":false,"created_at":"2026-07-25T09:00:00Z"}],
          "next_eligible_at":"2026-09-12T09:05:00Z","due_at":"2026-09-26T09:05:00Z","offered":true}]
        """
        let slots = try JSONDecoder().decode([CheckpointSlot].self, from: Data(json.utf8))
        XCTAssertEqual(slots.count, 1)
        XCTAssertEqual(slots[0].history.first?.reps, 12)
        XCTAssertEqual(slots[0].history.first?.comparable, false)
        XCTAssertNotNil(slots[0].history.first?.performedDate)
        XCTAssertNotNil(slots[0].nextEligibleDate)
        XCTAssertEqual(slots[0].protocolSource?.loadLabel, "100 kg")
    }

    func testInheritedScheduleRequestOmitsProtocol() throws {
        let request = CheckpointScheduleRequest(slot: "lower", movementName: nil, load: nil, loadUnit: nil,
                                                equipmentSetting: nil, warmup: nil, scheduledFor: now)
        let json = try JSONSerialization.jsonObject(with: JSONEncoder().encode(request)) as! [String: Any]
        XCTAssertEqual(Set(json.keys), ["slot", "scheduled_for"])
        XCTAssertEqual(json["scheduled_for"] as? String, "2026-10-09T12:00:00Z")
    }

    func testResultRequestEncodesAnswers() throws {
        let request = CheckpointResultRequest(reps: 9, performedAt: now, localMinute: 720, firstExercise: true,
                                              sameWarmup: false, sameEquipmentSetting: true, volumeReduced: true,
                                              acknowledgeWarnings: false)
        let json = try JSONSerialization.jsonObject(with: JSONEncoder().encode(request)) as! [String: Any]
        XCTAssertEqual(json["reps"] as? Int, 9)
        XCTAssertEqual(json["local_minute"] as? Int, 720)
        XCTAssertEqual(json["same_warmup"] as? Bool, false)
        XCTAssertEqual(json["acknowledge_warnings"] as? Bool, false)
        XCTAssertEqual(json["performed_at"] as? String, "2026-10-09T12:00:00Z")
    }

    // MARK: - Warnings

    func testConditionsNotMetParsesA422() {
        let error = APIError.httpError(422, #"{"error":"standardisation conditions not met","warnings":["insufficient_rest","different_time_of_day"]}"#)
        XCTAssertEqual(Checkpoints.conditionsNotMet(from: error)?.warnings, ["insufficient_rest", "different_time_of_day"])
        XCTAssertNil(Checkpoints.conditionsNotMet(from: APIError.httpError(400, "reps must be zero or more")))
        XCTAssertNil(Checkpoints.conditionsNotMet(from: APIError.conflict("too soon")))
    }

    func testEveryWarningHasWords() {
        for code in ["not_first_exercise", "insufficient_rest", "different_time_of_day",
                     "different_warmup", "different_equipment_setting", "no_volume_reduction"] {
            XCTAssertNotEqual(Checkpoints.warningText(code), code)
        }
    }

    func testLocalMinute() {
        XCTAssertEqual(Checkpoints.localMinute(now, calendar: calendar), 720)
        XCTAssertEqual(Checkpoints.localMinute(ServerDate.parse("2026-10-09T23:59:00Z")!, calendar: calendar), 1439)
    }

    // MARK: - Scheduling dates

    func testDefaultDateLeavesRoomForVolumeReduction() {
        let date = Checkpoints.defaultDate(for: slot(), now: now, calendar: calendar)
        XCTAssertEqual(date, ServerDate.parse("2026-10-14T09:00:00Z"))
    }

    func testDefaultDateKeepsPreviousTimeOfDayAndRespectsEligibility() {
        let previous = checkpoint(status: "completed", performedAt: "2026-09-01T17:30:00Z", reps: 10)
        let s = slot(history: [previous], nextEligibleAt: "2026-10-20T17:30:00Z", offered: false)
        XCTAssertEqual(Checkpoints.defaultDate(for: s, now: now, calendar: calendar), ServerDate.parse("2026-10-20T17:30:00Z"))
        XCTAssertEqual(Checkpoints.earliestDate(for: s, now: now), ServerDate.parse("2026-10-20T17:30:00Z"))
        XCTAssertEqual(Checkpoints.earliestDate(for: slot(), now: now), now)
    }

    // MARK: - Home reminder

    func testReminderIsDueOnTheDayAndWhenOverdue() {
        let today = checkpoint(scheduledFor: "2026-10-09T18:00:00Z")
        XCTAssertEqual(CheckpointReminder.current([slot(scheduled: today, offered: false)], now: now, calendar: calendar), .due(today))
        let missed = checkpoint(scheduledFor: "2026-10-05T18:00:00Z")
        XCTAssertEqual(CheckpointReminder.current([slot(scheduled: missed, offered: false)], now: now, calendar: calendar), .due(missed))
    }

    func testReminderTapersWithinFourDays() {
        let soon = checkpoint(scheduledFor: "2026-10-13T09:00:00Z")
        XCTAssertEqual(CheckpointReminder.current([slot(scheduled: soon, offered: false)], now: now, calendar: calendar), .taper(soon))
        let later = checkpoint(scheduledFor: "2026-10-14T09:00:00Z")
        XCTAssertNil(CheckpointReminder.current([slot(scheduled: later, offered: false)], now: now, calendar: calendar))
    }

    func testReminderOffersOnlyRetestsAndRespectsDismissal() {
        XCTAssertNil(CheckpointReminder.current([slot()], now: now, calendar: calendar), "first checkpoints are not pushed on Home")
        let retest = slot(history: [checkpoint(status: "completed", performedAt: "2026-08-01T09:00:00Z", reps: 10)])
        XCTAssertEqual(CheckpointReminder.current([retest], now: now, calendar: calendar), .offered(retest))
        XCTAssertNil(CheckpointReminder.current([retest], offerDismissedAt: now.addingTimeInterval(-3 * day), now: now, calendar: calendar))
        XCTAssertEqual(CheckpointReminder.current([retest], offerDismissedAt: now.addingTimeInterval(-8 * day), now: now, calendar: calendar), .offered(retest))
    }

    func testReminderPrefersTheMostUrgent() {
        let retest = slot("upper_pull", history: [checkpoint(slot: "upper_pull", status: "completed", performedAt: "2026-08-01T09:00:00Z", reps: 10)])
        let soon = checkpoint(id: "soon", scheduledFor: "2026-10-12T09:00:00Z")
        let today = checkpoint(id: "today", slot: "upper_push", scheduledFor: "2026-10-09T19:00:00Z")
        let slots = [slot(scheduled: soon, offered: false), slot("upper_push", scheduled: today, offered: false), retest]
        XCTAssertEqual(CheckpointReminder.current(slots, now: now, calendar: calendar), .due(today))
    }

    // MARK: - Notifications

    func testNotificationPlanRemindsAtTaperStartAndAnHourBefore() {
        let c = checkpoint(scheduledFor: "2026-10-16T09:00:00Z")
        let items = CheckpointNotificationPlan.items(for: c, now: now, calendar: calendar)
        XCTAssertEqual(items.map(\.identifier), ["checkpoint-c1-taper", "checkpoint-c1-day"])
        XCTAssertEqual(items[0].date, ServerDate.parse("2026-10-12T09:00:00Z"))
        XCTAssertEqual(items[1].date, ServerDate.parse("2026-10-16T08:00:00Z"))
        XCTAssertTrue(items[1].body.contains("100 kg"))
    }

    func testNotificationPlanSkipsPastReminders() {
        let c = checkpoint(scheduledFor: "2026-10-10T09:00:00Z")
        XCTAssertEqual(CheckpointNotificationPlan.items(for: c, now: now, calendar: calendar).map(\.identifier), ["checkpoint-c1-day"])
        let past = checkpoint(scheduledFor: "2026-10-09T12:30:00Z")
        XCTAssertTrue(CheckpointNotificationPlan.items(for: past, now: now, calendar: calendar).isEmpty)
    }
}
