import XCTest
@testable import Levitate

/// What Home's hero card shows for today, and which workouts stay as rows
/// under it.
final class HomeTodayTests: XCTestCase {

    /// Wednesday 2026-12-02, local noon.
    private var wednesday: Date { day(2) }

    private func day(_ day: Int) -> Date {
        Calendar(identifier: .gregorian).date(from: DateComponents(year: 2026, month: 12, day: day, hour: 12))!
    }

    private func scheduled(_ id: String, on date: String = "2026-12-02", done: Bool = false) -> ScheduledWorkout {
        let json = """
        {"id": "\(id)", "workout_id": "w", "workout_name": "W \(id)", "enrollment_id": null,
         "week_number": null, "day_in_week": null, "date": "\(date)T00:00:00Z", "notes": null,
         "flag_reason": null, "flag_note": null, "created_at": "2026-10-01T00:00:00Z",
         "updated_at": "2026-10-01T00:00:00Z", "completed": \(done)}
        """
        return try! JSONDecoder().decode(ScheduledWorkout.self, from: Data(json.utf8))
    }

    private func queued(_ id: String, weekdays: [Int] = [], done: [Int] = [], skipped: [Int] = []) -> QueuedWorkout {
        let json = """
        {"id": "\(id)", "user_id": "u-1", "workout_id": "w", "workout_name": "Q \(id)", "week_start": "2026-11-29",
         "weekdays": \(weekdays), "done_weekdays": \(done), "skipped_weekdays": \(skipped)}
        """
        return try! JSONDecoder().decode(QueuedWorkout.self, from: Data(json.utf8))
    }

    private func today(scheduled: [ScheduledWorkout] = [], queued: [QueuedWorkout] = [],
                       isResuming: Bool = false) -> HomeToday {
        HomeToday(WeekPlan(queued: queued, scheduled: scheduled), isResuming: isResuming, now: wednesday)
    }

    // MARK: - A workout today

    func testTodaysWorkoutIsTheHeroWithNoRows() {
        let only = scheduled("a")
        let home = today(scheduled: [only, scheduled("thu", on: "2026-12-03")])
        XCTAssertEqual(home.hero, .workout(.scheduled(only)))
        XCTAssertTrue(home.rows.isEmpty)
    }

    func testTheFirstOfSeveralIsTheHeroAndTheOthersStayAsRows() {
        let first = scheduled("a"), second = scheduled("b"), pinned = queued("q", weekdays: [3])
        let home = today(scheduled: [first, second], queued: [pinned])
        XCTAssertEqual(home.hero, .workout(.scheduled(first)))
        XCTAssertEqual(home.rows, [.scheduled(second), .pinned(pinned)])
    }

    func testADoneWorkoutGivesWayToTheNextOne() {
        let next = scheduled("b")
        let home = today(scheduled: [scheduled("a", done: true), next])
        XCTAssertEqual(home.hero, .workout(.scheduled(next)))
        XCTAssertTrue(home.rows.isEmpty)
    }

    /// A workout pinned to today's weekday is today's workout too.
    func testAPinnedWorkoutIsTheHeroWhenNothingIsScheduled() {
        let pinned = queued("q", weekdays: [3])
        XCTAssertEqual(today(queued: [pinned]).hero, .workout(.pinned(pinned)))
    }

    // MARK: - Done, nothing today, an empty week

    func testTodayIsDoneOnceEveryWorkoutIsLogged() {
        let home = today(scheduled: [scheduled("a", done: true)])
        XCTAssertEqual(home.hero, .done)
        XCTAssertTrue(home.rows.isEmpty)
    }

    func testTodayIsDoneOnceItsPinnedWorkoutIs() {
        XCTAssertEqual(today(queued: [queued("q", weekdays: [3], done: [3])]).hero, .done)
    }

    func testNothingTodayWithWorkLaterInTheWeek() {
        XCTAssertEqual(today(scheduled: [scheduled("thu", on: "2026-12-03")]).hero, .nothingToday)
        XCTAssertEqual(today(queued: [queued("q")]).hero, .nothingToday)
        // Skipped for the day is not done.
        XCTAssertEqual(today(queued: [queued("q", weekdays: [3], skipped: [3])]).hero, .nothingToday)
    }

    func testAWeekWithNothingInItIsEmpty() {
        XCTAssertEqual(today().hero, .emptyWeek)
    }

    // MARK: - A workout in progress

    func testAWorkoutInProgressTakesTheHerosPlaceAndTodaysWorkoutsStayAsRows() {
        let first = scheduled("a"), second = scheduled("b")
        let home = today(scheduled: [first, second], isResuming: true)
        XCTAssertEqual(home.hero, .inProgress)
        XCTAssertEqual(home.rows, [.scheduled(first), .scheduled(second)])
    }

    func testAWorkoutInProgressOutranksDoneAndEmpty() {
        XCTAssertEqual(today(scheduled: [scheduled("a", done: true)], isResuming: true).hero, .inProgress)
        XCTAssertEqual(today(isResuming: true).hero, .inProgress)
    }

    // MARK: - The summary line

    func testTheSummaryNamesTheExercisesAndTheEstimate() {
        XCTAssertEqual(PlannedWorkoutSummary(exerciseCount: 6, estimatedSeconds: 45 * 60).text, "6 exercises · about 45 min")
        XCTAssertEqual(PlannedWorkoutSummary(exerciseCount: 1, estimatedSeconds: 65 * 60).text, "1 exercise · about 1 h 5 min")
    }

    func testTheSummaryLeavesOutWhatThePlanDoesNotHave() {
        XCTAssertEqual(PlannedWorkoutSummary(exerciseCount: 3, estimatedSeconds: 0).text, "3 exercises")
        XCTAssertNil(PlannedWorkoutSummary(exerciseCount: 0, estimatedSeconds: 0).text)
    }

    func testTheWeekPlansSummariesAreKeyedByScheduledAndQueuedRow() throws {
        let json = """
        {"week_start": "2026-11-30", "entries": [
          {"workout_id": "w-1", "days": [
             {"date": "2026-12-02", "scheduled_workout_id": "s-1", "start_time": null, "notes": null},
             {"date": "2026-12-04", "scheduled_workout_id": "s-2", "start_time": null, "notes": null}],
           "queued_workout_ids": ["q-1"],
           "workout": {"id": "w-1", "name": "Push", "exercise_count": 5},
           "estimate": {"required_sec": 2700, "with_optional_sec": 3000, "unestimated": []}},
          {"workout_id": "w-2", "days": [], "queued_workout_ids": ["q-2"],
           "workout": {"id": "w-2", "name": "Pull", "exercise_count": 1},
           "estimate": {"required_sec": 0, "with_optional_sec": 0, "unestimated": ["e-1"]}}
        ], "orphans": []}
        """
        let summaries = try JSONDecoder().decode(WeekPlanSummaries.self, from: Data(json.utf8)).byRowID
        let push = PlannedWorkoutSummary(exerciseCount: 5, estimatedSeconds: 2700)
        XCTAssertEqual(summaries, ["s-1": push, "s-2": push, "q-1": push,
                                   "q-2": PlannedWorkoutSummary(exerciseCount: 1, estimatedSeconds: 0)])
    }

    /// The API's week plan starts on a Monday. This Week starts on Sunday, so
    /// on a Sunday today's pinned workouts are in the next plan.
    func testTheWeekPlansThatHoldToday() {
        XCTAssertEqual(ScheduleWeek.weekPlanStarts(day(2)), ["2026-11-30"])
        XCTAssertEqual(ScheduleWeek.weekPlanStarts(day(5)), ["2026-11-30"], "Saturday")
        XCTAssertEqual(ScheduleWeek.weekPlanStarts(day(6)), ["2026-11-30", "2026-12-07"], "Sunday")
        XCTAssertEqual(ScheduleWeek.weekPlanStarts(day(7)), ["2026-12-07"], "Monday")
    }
}
