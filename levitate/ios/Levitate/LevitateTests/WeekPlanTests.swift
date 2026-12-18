import XCTest
import Foundation
@testable import Levitate

/// ADR 057 (#2368): This Week's optimistic remove and repeat toggle, and the
/// rollback when the API call fails.
final class WeekPlanTests: XCTestCase {

    private func queued(_ id: String, repeatWeekly: Bool = false) -> QueuedWorkout {
        let json = """
        {"id": "\(id)", "user_id": "u-1", "workout_name": "Workout \(id)",
         "repeat_weekly": \(repeatWeekly), "week_start": "2026-10-25"}
        """
        return try! JSONDecoder().decode(QueuedWorkout.self, from: Data(json.utf8))
    }

    private func makePlan(_ ids: [String]) -> WeekPlan {
        WeekPlan(queued: ids.map { queued($0) }, scheduled: [])
    }

    private func scheduled(_ id: String, on date: String, done: Bool = false, coach: Bool = false) -> ScheduledWorkout {
        let json = """
        {"id": "\(id)", "workout_id": "w", "workout_name": "W \(id)", "enrollment_id": null,
         "week_number": null, "day_in_week": null, "date": "\(date)T00:00:00Z", "notes": null,
         "flag_reason": null, "flag_note": null, "created_at": "2026-10-01T00:00:00Z",
         "updated_at": "2026-10-01T00:00:00Z", "assigned_by_coach": \(coach),
         "completed": \(done), "completed_log_id": \(done ? "\"log-\(id)\"" : "null")}
        """
        return try! JSONDecoder().decode(ScheduledWorkout.self, from: Data(json.utf8))
    }

    // MARK: - A logged scheduled workout is done

    private var wednesday: Date {
        var cal = Calendar(identifier: .gregorian)
        cal.timeZone = .current
        return cal.date(from: DateComponents(year: 2026, month: 12, day: 2, hour: 12))!
    }

    func testTodayLeavesOutWorkoutsAlreadyLogged() {
        let workouts = [
            scheduled("done", on: "2026-12-02", done: true),
            scheduled("todo", on: "2026-12-02"),
            scheduled("thu-done-early", on: "2026-12-03", done: true),
            scheduled("thu", on: "2026-12-03"),
        ]
        XCTAssertEqual(ScheduleWeek.today(workouts, now: wednesday).map(\.id), ["todo"])
        XCTAssertEqual(ScheduleWeek.upcoming(workouts, now: wednesday).map(\.id), ["thu"])
        XCTAssertFalse(ScheduleWeek.isTodayDone(workouts, now: wednesday))
    }

    func testTodayIsDoneWhenEverythingScheduledTodayIsLogged() {
        XCTAssertTrue(ScheduleWeek.isTodayDone([scheduled("a", on: "2026-12-02", done: true)], now: wednesday))
        // Nothing scheduled today is "nothing scheduled", not "done".
        XCTAssertFalse(ScheduleWeek.isTodayDone([scheduled("thu", on: "2026-12-03", done: true)], now: wednesday))
    }

    // The only workout scheduled this week is today's and it is logged: the
    // week is finished, not empty. Home must say "Done for today.", not show
    // the new-account "Nothing scheduled this week" state.
    func testWeekWhoseOnlyWorkoutIsLoggedIsNotEmpty() {
        let onlyDone = [scheduled("done", on: "2026-12-02", done: true)]
        XCTAssertFalse(ScheduleWeek.isWeekEmpty(scheduled: onlyDone, queuedCount: 0, now: wednesday))
        XCTAssertTrue(ScheduleWeek.today(onlyDone, now: wednesday).isEmpty)
        XCTAssertTrue(ScheduleWeek.isTodayDone(onlyDone, now: wednesday))
        // Nothing is left to select or start, though.
        XCTAssertFalse(ScheduleWeek.hasToDos(scheduled: onlyDone, queuedCount: 0, now: wednesday))
        XCTAssertTrue(ScheduleWeek.hasToDos(scheduled: onlyDone, queuedCount: 1, now: wednesday))
    }

    func testWeekIsEmptyOnlyWithNothingScheduledFromTodayAndNothingQueued() {
        XCTAssertTrue(ScheduleWeek.isWeekEmpty(scheduled: [], queuedCount: 0, now: wednesday))
        // Past days and other weeks do not count; a queued workout does.
        let elsewhere = [scheduled("monday-gone", on: "2026-11-30"), scheduled("next-week", on: "2026-12-07")]
        XCTAssertTrue(ScheduleWeek.isWeekEmpty(scheduled: elsewhere, queuedCount: 0, now: wednesday))
        XCTAssertFalse(ScheduleWeek.isWeekEmpty(scheduled: elsewhere, queuedCount: 1, now: wednesday))
        XCTAssertFalse(ScheduleWeek.isWeekEmpty(scheduled: [scheduled("sat-done", on: "2026-12-05", done: true)],
                                                queuedCount: 0, now: wednesday))
    }

    func testScheduledWorkoutWithoutCompletionFieldsIsNotDone() {
        let json = """
        {"id": "old", "workout_id": "w", "workout_name": "W", "enrollment_id": null,
         "week_number": null, "day_in_week": null, "date": "2026-12-02T00:00:00Z", "notes": null,
         "flag_reason": null, "flag_note": null, "created_at": "2026-10-01T00:00:00Z",
         "updated_at": "2026-10-01T00:00:00Z"}
        """
        let workout = try! JSONDecoder().decode(ScheduledWorkout.self, from: Data(json.utf8))
        XCTAssertFalse(workout.isCompleted)
        XCTAssertNil(workout.completedLogId)
    }

    func testCalendarDotsTurnGreenForLoggedScheduledWorkouts() {
        let done = scheduled("done", on: "2026-12-02", done: true)
        let todo = scheduled("todo", on: "2026-12-02")
        let coach = scheduled("coach", on: "2026-12-02", coach: true)
        // The logged workout's own dot is green; it is not also drawn as to do.
        XCTAssertEqual(CalendarDayDot.dots(scheduled: [done], dayHasLog: true), [.done])
        XCTAssertEqual(CalendarDayDot.dots(scheduled: [todo, done, coach], dayHasLog: true), [.done, .todo, .todo])
        // A log nothing was scheduled for still gets a green dot beside the to-dos.
        XCTAssertEqual(CalendarDayDot.dots(scheduled: [todo], dayHasLog: true), [.done, .todo])
        XCTAssertEqual(CalendarDayDot.dots(scheduled: [], dayHasLog: true), [.done])
        XCTAssertEqual(CalendarDayDot.dots(scheduled: [todo], dayHasLog: false), [.todo])
        XCTAssertEqual(CalendarDayDot.dots(scheduled: [todo, todo, todo, todo], dayHasLog: true).count, 3)
    }

    /// A dot's colour depends only on whether its workout is done (#107): a
    /// coach-assigned workout is no different, and a missed one from a past
    /// day keeps its to-do dot.
    func testCalendarDotsAreTodoUntilDoneWhateverTheDate() {
        let missed = scheduled("missed", on: "2025-01-06")
        let coachMissed = scheduled("coach-missed", on: "2025-01-06", coach: true)
        let future = scheduled("future", on: "2099-01-06", coach: true)
        let pastDone = scheduled("past-done", on: "2025-01-06", done: true)
        XCTAssertEqual(CalendarDayDot.dots(scheduled: [missed, coachMissed], dayHasLog: false), [.todo, .todo])
        XCTAssertEqual(CalendarDayDot.dots(scheduled: [future], dayHasLog: false), [.todo])
        XCTAssertEqual(CalendarDayDot.dots(scheduled: [missed, pastDone], dayHasLog: true), [.done, .todo])
    }

    // MARK: - Upcoming's This Week

    func testThisWeekFromTodayLeavesOutPastDaysAndOtherWeeks() {
        // Wednesday 2026-12-02; the week runs Sunday 11-29 to Saturday 12-05.
        var cal = Calendar(identifier: .gregorian)
        cal.timeZone = .current
        let now = cal.date(from: DateComponents(year: 2026, month: 12, day: 2, hour: 12))!
        let workouts = [
            scheduled("sat", on: "2026-12-05"),
            scheduled("monday-gone", on: "2026-11-30"),
            scheduled("today", on: "2026-12-02"),
            scheduled("next-week", on: "2026-12-07"),
            scheduled("thu", on: "2026-12-03"),
        ]
        XCTAssertEqual(ScheduleWeek.fromToday(workouts, now: now).map(\.id), ["today", "thu", "sat"])
    }

    func testThisWeekRowsAreLabelledWithTheirDay() {
        var cal = Calendar(identifier: .gregorian)
        cal.timeZone = .current
        let now = cal.date(from: DateComponents(year: 2026, month: 12, day: 2, hour: 12))!
        XCTAssertEqual(ScheduleWeek.dayLabel(scheduled("today", on: "2026-12-02"), now: now), "Today")
        let thursday = cal.date(from: DateComponents(year: 2026, month: 12, day: 3))!
        XCTAssertEqual(
            ScheduleWeek.dayLabel(scheduled("thu", on: "2026-12-03"), now: now),
            thursday.formatted(.dateTime.weekday(.abbreviated).month(.abbreviated).day()))
    }

    // MARK: - Remove and restore

    func testRemoveTakesTheItemOut() {
        var plan = makePlan(["a", "b", "c"])
        let removed = plan.removeQueued(id: "b")
        XCTAssertEqual(removed?.index, 1)
        XCTAssertEqual(removed?.item.id, "b")
        XCTAssertEqual(plan.queued.map(\.id), ["a", "c"])
    }

    func testRemovingAnUnknownIDChangesNothing() {
        var plan = makePlan(["a"])
        XCTAssertNil(plan.removeQueued(id: "zzz"))
        XCTAssertEqual(plan.queued.map(\.id), ["a"])
    }

    func testRestorePutsItBackWhereItWas() {
        var plan = makePlan(["a", "b", "c"])
        let removed = plan.removeQueued(id: "b")!
        plan.restoreQueued(removed)
        XCTAssertEqual(plan.queued.map(\.id), ["a", "b", "c"])
    }

    func testRestoreAfterTheListShrankAppends() {
        var plan = makePlan(["a", "b", "c"])
        let removed = plan.removeQueued(id: "c")!
        _ = plan.removeQueued(id: "b")
        plan.restoreQueued(removed)
        XCTAssertEqual(plan.queued.map(\.id), ["a", "c"])
    }

    func testRestoreDoesNotDuplicateAnItemAReloadBroughtBack() {
        var plan = makePlan(["a", "b"])
        let removed = plan.removeQueued(id: "b")!
        plan.queued.append(queued("b"))
        plan.restoreQueued(removed)
        XCTAssertEqual(plan.queued.map(\.id), ["a", "b"])
    }

    // MARK: - Replace

    func testReplaceSwapsTheItemWithTheSameID() {
        var plan = makePlan(["a", "b"])
        plan.replaceQueued(queued("b", repeatWeekly: true))
        XCTAssertEqual(plan.queued.map(\.id), ["a", "b"])
        XCTAssertTrue(plan.queued[1].repeatWeekly)
    }

    func testToggleRollbackRestoresTheOriginal() {
        var plan = makePlan(["a"])
        let original = plan.queued[0]
        var flipped = original
        flipped.repeatWeekly.toggle()
        plan.replaceQueued(flipped)
        XCTAssertTrue(plan.queued[0].repeatWeekly)

        plan.replaceQueued(original)
        XCTAssertFalse(plan.queued[0].repeatWeekly)
    }

    func testReplacingAnUnknownIDChangesNothing() {
        var plan = makePlan(["a"])
        plan.replaceQueued(queued("zzz"))
        XCTAssertEqual(plan.queued.map(\.id), ["a"])
    }
}
