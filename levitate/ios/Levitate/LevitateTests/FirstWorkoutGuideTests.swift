import XCTest
@testable import Levitate

/// The first workout tour's guided first workout: its three steps tick on
/// the real saves, it guides the first workout created during the tour only,
/// and closing it leaves the tour active.
@MainActor
final class FirstWorkoutGuideTests: XCTestCase {
    private var defaults: UserDefaults!
    private let suiteName = "FirstWorkoutGuideTests"
    private let userID = UUID()

    override func setUp() {
        super.setUp()
        defaults = UserDefaults(suiteName: suiteName)
        defaults.removePersistentDomain(forName: suiteName)
    }

    override func tearDown() {
        defaults.removePersistentDomain(forName: suiteName)
        defaults = nil
        super.tearDown()
    }

    private var guide: FirstWorkoutGuide? { FirstWorkoutGuide.guide(for: userID, in: defaults) }

    private func shows(forRootID rootID: String?) -> Bool {
        FirstWorkoutGuide.shows(forRootID: rootID, for: userID, in: defaults)
    }

    // MARK: - When it shows

    func testShowsOnTheCreateScreenWhileTheTourIsActive() {
        XCTAssertFalse(shows(forRootID: nil), "no tour, no guide")

        FirstWorkoutTour.begin(for: userID, in: defaults)

        XCTAssertTrue(shows(forRootID: nil))
        XCTAssertEqual(FirstWorkoutGuide().currentStep, .name)
    }

    func testNeverShowsOnceTheTourHasEnded() {
        FirstWorkoutTour.begin(for: userID, in: defaults)
        FirstWorkoutTour.end(for: userID, in: defaults)

        XCTAssertFalse(shows(forRootID: nil))
        FirstWorkoutGuide.workoutCreated(rootID: "root-1", for: userID, in: defaults)
        XCTAssertNil(guide, "a workout created after the tour starts no guide")
    }

    func testGuidesOnlyTheFirstWorkoutCreated() {
        FirstWorkoutTour.begin(for: userID, in: defaults)

        FirstWorkoutGuide.workoutCreated(rootID: "root-1", for: userID, in: defaults)
        FirstWorkoutGuide.workoutCreated(rootID: "root-2", for: userID, in: defaults)

        XCTAssertEqual(guide?.workoutRootID, "root-1")
        XCTAssertTrue(shows(forRootID: "root-1"))
        XCTAssertFalse(shows(forRootID: "root-2"), "a second workout is not guided")
        XCTAssertFalse(shows(forRootID: nil), "the create screen shows no guide for a second workout")
    }

    // MARK: - Steps tick on the real actions

    func testNamingTheWorkoutCompletesStepOne() {
        FirstWorkoutTour.begin(for: userID, in: defaults)

        FirstWorkoutGuide.workoutCreated(rootID: "root-1", for: userID, in: defaults)

        XCTAssertEqual(guide?.done, [.name])
        XCTAssertEqual(guide?.currentStep, .exercise)
    }

    func testAddingAnExerciseCompletesStepTwo() {
        FirstWorkoutTour.begin(for: userID, in: defaults)
        FirstWorkoutGuide.workoutCreated(rootID: "root-1", for: userID, in: defaults)

        FirstWorkoutGuide.exerciseAdded(rootID: "root-other", for: userID, in: defaults)
        XCTAssertEqual(guide?.done, [.name], "another workout's exercise ticks nothing")

        FirstWorkoutGuide.exerciseAdded(rootID: "root-1", for: userID, in: defaults)
        XCTAssertEqual(guide?.done, [.name, .exercise])
        XCTAssertEqual(guide?.currentStep, .week)
    }

    func testPuttingItOnThisWeekCompletesStepThreeAndSendsTheUserHome() {
        FirstWorkoutTour.begin(for: userID, in: defaults)
        FirstWorkoutGuide.workoutCreated(rootID: "root-1", for: userID, in: defaults)
        FirstWorkoutGuide.exerciseAdded(rootID: "root-1", for: userID, in: defaults)

        XCTAssertFalse(FirstWorkoutGuide.putOnThisWeek(rootID: "root-other", for: userID, in: defaults))
        XCTAssertTrue(FirstWorkoutGuide.putOnThisWeek(rootID: "root-1", for: userID, in: defaults), "goes Home")

        XCTAssertEqual(guide?.isFinished, true)
        XCTAssertNil(guide?.currentStep)
        XCTAssertFalse(shows(forRootID: "root-1"), "a finished guide goes away")
        XCTAssertFalse(FirstWorkoutGuide.putOnThisWeek(rootID: "root-1", for: userID, in: defaults),
                       "putting it on the week again sends no one Home")
        XCTAssertTrue(FirstWorkoutTour.isActive(for: userID, in: defaults), "the tour goes on to the session")
    }

    func testOnlyADayFromTodayThisWeekPutsItOnThisWeek() {
        var cal = Calendar(identifier: .gregorian)
        cal.timeZone = .current
        let wednesday = cal.date(from: DateComponents(year: 2026, month: 12, day: 2, hour: 12))!

        XCTAssertTrue(FirstWorkoutGuide.isThisWeek(scheduled(on: "2026-12-02"), now: wednesday))
        XCTAssertTrue(FirstWorkoutGuide.isThisWeek(scheduled(on: "2026-12-05"), now: wednesday))
        XCTAssertFalse(FirstWorkoutGuide.isThisWeek(scheduled(on: "2026-12-01"), now: wednesday), "a day gone by")
        XCTAssertFalse(FirstWorkoutGuide.isThisWeek(scheduled(on: "2026-12-07"), now: wednesday), "next week")
    }

    // MARK: - Closing

    func testClosingHidesTheGuideButKeepsTheTour() {
        FirstWorkoutTour.begin(for: userID, in: defaults)
        FirstWorkoutGuide.workoutCreated(rootID: "root-1", for: userID, in: defaults)

        FirstWorkoutGuide.close(for: userID, in: defaults)

        XCTAssertFalse(shows(forRootID: "root-1"))
        XCTAssertTrue(FirstWorkoutTour.isActive(for: userID, in: defaults))
        XCTAssertEqual(guide?.workoutRootID, "root-1", "the workout stays the guided one")
        FirstWorkoutGuide.exerciseAdded(rootID: "root-1", for: userID, in: defaults)
        XCTAssertFalse(FirstWorkoutGuide.putOnThisWeek(rootID: "root-1", for: userID, in: defaults),
                       "a closed guide sends no one Home")
    }

    func testClosingOnTheCreateScreenGuidesNoWorkout() {
        FirstWorkoutTour.begin(for: userID, in: defaults)

        FirstWorkoutGuide.close(for: userID, in: defaults)
        FirstWorkoutGuide.workoutCreated(rootID: "root-1", for: userID, in: defaults)

        XCTAssertFalse(shows(forRootID: nil))
        XCTAssertFalse(shows(forRootID: "root-1"))
        XCTAssertTrue(FirstWorkoutTour.isActive(for: userID, in: defaults))
    }

    func testIsKeptPerUser() {
        let other = UUID()
        FirstWorkoutTour.begin(for: userID, in: defaults)
        FirstWorkoutTour.begin(for: other, in: defaults)
        FirstWorkoutGuide.workoutCreated(rootID: "root-1", for: userID, in: defaults)

        XCTAssertNil(FirstWorkoutGuide.guide(for: other, in: defaults))
        XCTAssertTrue(FirstWorkoutGuide.shows(forRootID: nil, for: other, in: defaults))
    }

    // MARK: - Helpers

    private func scheduled(on date: String) -> ScheduledWorkout {
        let json = """
        {"id": "s", "workout_id": "w", "workout_name": "W", "enrollment_id": null,
         "week_number": null, "day_in_week": null, "date": "\(date)T00:00:00Z", "notes": null,
         "flag_reason": null, "flag_note": null, "created_at": "2026-10-01T00:00:00Z",
         "updated_at": "2026-10-01T00:00:00Z"}
        """
        return try! JSONDecoder().decode(ScheduledWorkout.self, from: Data(json.utf8))
    }
}
