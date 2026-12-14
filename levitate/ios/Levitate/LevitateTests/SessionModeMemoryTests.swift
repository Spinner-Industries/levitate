import XCTest
@testable import Levitate

/// Start on Home opens the mode last used for a workout's lineage, else the
/// workout's default mode (#2361).
final class SessionModeMemoryTests: XCTestCase {
    private var defaults: UserDefaults!
    private let suiteName = "SessionModeMemoryTests"

    override func setUp() {
        super.setUp()
        defaults = UserDefaults(suiteName: suiteName)
        defaults.removePersistentDomain(forName: suiteName)
    }

    override func tearDown() {
        defaults.removePersistentDomain(forName: suiteName)
        super.tearDown()
    }

    func testFallsBackToTheWorkoutsDefaultMode() {
        XCTAssertEqual(SessionModeMemory.choice(rootId: "root-a", defaultMode: "youLead", defaults: defaults), .youLead)
        XCTAssertEqual(SessionModeMemory.choice(rootId: "root-a", defaultMode: "appLeads", defaults: defaults), .appLeads)
    }

    func testAnUnknownDefaultModeIsYouLead() {
        XCTAssertEqual(SessionModeMemory.choice(rootId: "root-a", defaultMode: "", defaults: defaults), .youLead)
    }

    func testTheLastUsedModeWinsOverTheDefault() {
        SessionModeMemory.record(.appLeads, rootId: "root-a", defaults: defaults)
        XCTAssertEqual(SessionModeMemory.choice(rootId: "root-a", defaultMode: "youLead", defaults: defaults), .appLeads)

        SessionModeMemory.record(.combine, rootId: "root-a", defaults: defaults)
        XCTAssertEqual(SessionModeMemory.choice(rootId: "root-a", defaultMode: "youLead", defaults: defaults), .combine)
    }

    func testModesAreRememberedPerWorkoutRoot() {
        SessionModeMemory.record(.appLeads, rootId: "root-a", defaults: defaults)
        XCTAssertEqual(SessionModeMemory.choice(rootId: "root-b", defaultMode: "youLead", defaults: defaults), .youLead)
    }

    func testAWorkoutWithNoRootIsNeverRemembered() {
        SessionModeMemory.record(.appLeads, rootId: "", defaults: defaults)
        XCTAssertEqual(SessionModeMemory.choice(rootId: "", defaultMode: "youLead", defaults: defaults), .youLead)
    }

    func testAnUnreadableStoredValueFallsBackToTheDefault() {
        defaults.set("sideways", forKey: SessionModeMemory.keyPrefix + "root-a")
        XCTAssertEqual(SessionModeMemory.choice(rootId: "root-a", defaultMode: "appLeads", defaults: defaults), .appLeads)
    }

    /// The remembered (or default) choice leads the Start Workout dialog.
    func testOrderedChoicesPutThePreselectedChoiceFirst() {
        XCTAssertEqual(WorkoutDetailView.StartChoice.ordered(preselected: .appLeads), [.appLeads, .youLead, .combine])
        XCTAssertEqual(WorkoutDetailView.StartChoice.ordered(preselected: .combine), [.combine, .youLead, .appLeads])
        XCTAssertEqual(WorkoutDetailView.StartChoice.ordered(preselected: .youLead), [.youLead, .appLeads, .combine])
    }

    func testLastUsedIsNilUntilAModeIsRecorded() {
        XCTAssertNil(SessionModeMemory.lastUsed(rootId: "root-a", defaults: defaults))
        SessionModeMemory.record(.youLead, rootId: "root-a", defaults: defaults)
        XCTAssertEqual(SessionModeMemory.lastUsed(rootId: "root-a", defaults: defaults), .youLead)
    }

    /// The remembered choice reads "(Last Used)"; the default keeps "(Default)"
    /// when it is a different choice.
    func testTitlesMarkTheLastUsedChoice() {
        XCTAssertEqual(WorkoutDetailView.StartChoice.allCases.map { $0.title(defaultMode: "youLead", lastUsed: .appLeads) },
                       ["You Lead (Default)", "App Leads (Last Used)", "Combine with Other Workout"])
        XCTAssertEqual(WorkoutDetailView.StartChoice.allCases.map { $0.title(defaultMode: "youLead", lastUsed: .youLead) },
                       ["You Lead (Last Used)", "App Leads", "Combine with Other Workout"])
        XCTAssertEqual(WorkoutDetailView.StartChoice.allCases.map { $0.title(defaultMode: "appLeads", lastUsed: .combine) },
                       ["You Lead", "App Leads (Default)", "Combine with Other Workout (Last Used)"])
    }
}

/// Start on Home never starts a second session for a scheduled workout already
/// logged that day; it opens the detail screen, which shows the completion.
final class HomeStartCompletionTests: XCTestCase {
    private func scheduled(workoutId: String? = "w-1", day: String = "2026-10-31") -> ScheduledWorkout {
        ScheduledWorkout(
            id: "sw-1", workoutId: workoutId, workoutName: "Push", enrollmentId: nil,
            weekNumber: nil, dayInWeek: nil, date: "\(day)T00:00:00Z", notes: nil,
            flagReason: nil, flagNote: nil, createdAt: "", updatedAt: "",
            assignedByCoach: nil, coachName: nil, coachUserId: nil, coachClientRelationshipId: nil
        )
    }

    /// A log at local noon on `day`, so the test holds in any time zone.
    private func log(workoutID: String? = "w-1", day: DateComponents = DateComponents(year: 2026, month: 10, day: 31)) -> WorkoutLogSummary {
        var components = day
        components.hour = 12
        let date = Calendar.current.date(from: components)!
        return WorkoutLogSummary(
            id: "log-1", workoutID: workoutID, workoutName: "Push",
            date: ISO8601DateFormatter().string(from: date), durationSeconds: 1800,
            sessionMode: "youLead", notes: nil, setCount: 10, createdAt: ""
        )
    }

    func testStartsDirectlyWithNoLogs() {
        XCTAssertTrue(SessionModeMemory.startsDirectly(scheduled(), logs: []))
    }

    func testASameDayLogForTheWorkoutBlocksADirectStart() {
        XCTAssertNotNil(scheduled().completionLog(in: [log()]))
        XCTAssertFalse(SessionModeMemory.startsDirectly(scheduled(), logs: [log()]))
    }

    func testALogOnAnotherDayDoesNotBlock() {
        let yesterday = log(day: DateComponents(year: 2026, month: 10, day: 30))
        XCTAssertTrue(SessionModeMemory.startsDirectly(scheduled(), logs: [yesterday]))
    }

    func testALogForAnotherWorkoutDoesNotBlock() {
        XCTAssertTrue(SessionModeMemory.startsDirectly(scheduled(), logs: [log(workoutID: "w-2")]))
    }

    func testAnUnlinkedScheduledWorkoutMatchesNoLog() {
        XCTAssertNil(scheduled(workoutId: nil).completionLog(in: [log(workoutID: nil)]))
    }
}
