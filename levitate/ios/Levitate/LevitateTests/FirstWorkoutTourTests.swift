import XCTest
@testable import Levitate

/// The first workout tour's state on the device: it begins when onboarding
/// ends here, is kept per user, ends on a finished session or Not now and
/// stays ended. Also the workout Home's tour card names.
@MainActor
final class FirstWorkoutTourTests: XCTestCase {
    private var defaults: UserDefaults!
    private let suiteName = "FirstWorkoutTourTests"
    private let userID = UUID(uuidString: "00000000-0000-0000-0000-000000000002")!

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

    // MARK: - Begins at onboarding's end

    func testBeginsWhenAProgramIsStarted() async {
        // Starting a program ends onboarding as finished.
        await finishOnboarding(finished: true)
        XCTAssertTrue(FirstWorkoutTour.isActive(for: userID, in: defaults))
    }

    func testBeginsWhenAStarterWorkoutIsAdded() async {
        let model = OnboardingModel(profile: Self.profile())
        // Three welcome cards, then units, experience and focus.
        while !model.isLastStep { model.advance() }
        await finishOnboarding(model.answers(finished: true))
        XCTAssertTrue(FirstWorkoutTour.isActive(for: userID, in: defaults))
    }

    func testBeginsOnIllBuildMyOwn() async {
        let model = OnboardingModel(profile: Self.profile())
        // Three welcome cards, then units, experience and focus.
        while !model.isLastStep { model.advance() }
        XCTAssertTrue(model.isLastStep)
        await finishOnboarding(model.answers(finished: true))
        XCTAssertTrue(FirstWorkoutTour.isActive(for: userID, in: defaults))
    }

    func testBeginsOnSkip() async {
        await finishOnboarding(finished: false)
        XCTAssertTrue(FirstWorkoutTour.isActive(for: userID, in: defaults))
    }

    func testBeginsEvenWhenSavingOnboardingFails() async {
        let gate = ProfileGateModel(defaults: defaults)
        await gate.load { Self.profile() }

        await gate.finishOnboarding(OnboardingAnswers(experienceAnswered: false, trainingStart: nil, focus: nil)) { _, _ in
            throw TestError.failed
        }

        XCTAssertTrue(FirstWorkoutTour.isActive(for: userID, in: defaults))
    }

    // MARK: - Never begins any other way

    func testNeverBeginsForAProfileAlreadyOnboarded() async {
        let gate = ProfileGateModel(defaults: defaults)
        await gate.load { Self.profile(onboardedAt: "2026-11-01T00:00:00Z") }
        XCTAssertNil(FirstWorkoutTour.state(for: userID, in: defaults))

        // Onboarding finished elsewhere: even a stray finish here starts nothing.
        await gate.finishOnboarding(OnboardingAnswers(experienceAnswered: true, trainingStart: nil, focus: nil)) { _, profile in
            profile
        }
        XCTAssertNil(FirstWorkoutTour.state(for: userID, in: defaults))
        XCTAssertFalse(FirstWorkoutTour.isActive(for: userID, in: defaults))
    }

    func testRetryingPendingAnswersDoesNotBeginIt() async {
        let gate = ProfileGateModel(defaults: defaults)
        OnboardingCompletion.setPending(
            OnboardingAnswers(experienceAnswered: false, trainingStart: nil, focus: nil), for: userID, in: defaults
        )
        await gate.load { Self.profile() }

        await gate.retryPendingOnboarding { _, _ in Self.profile(onboardedAt: "2026-11-01T00:00:00Z") }

        XCTAssertNil(FirstWorkoutTour.state(for: userID, in: defaults))
    }

    // MARK: - Per user

    func testIsKeptPerUser() {
        let other = UUID()
        FirstWorkoutTour.begin(for: userID, in: defaults)

        XCTAssertTrue(FirstWorkoutTour.isActive(for: userID, in: defaults))
        XCTAssertFalse(FirstWorkoutTour.isActive(for: other, in: defaults))

        FirstWorkoutTour.end(for: userID, in: defaults)
        FirstWorkoutTour.begin(for: other, in: defaults)
        XCTAssertFalse(FirstWorkoutTour.isActive(for: userID, in: defaults))
        XCTAssertTrue(FirstWorkoutTour.isActive(for: other, in: defaults))
    }

    // MARK: - Ends for good

    func testEndsWhenASessionIsFinished() {
        FirstWorkoutTour.begin(for: userID, in: defaults)

        XCTAssertTrue(FirstWorkoutTour.finishSession(for: userID, in: defaults), "the closing line shows")

        XCTAssertFalse(FirstWorkoutTour.isActive(for: userID, in: defaults))
        XCTAssertFalse(FirstWorkoutTour.finishSession(for: userID, in: defaults), "a later session shows no closing line")
    }

    func testAFinishedSessionWithNoTourShowsNoClosingLine() {
        XCTAssertFalse(FirstWorkoutTour.finishSession(for: userID, in: defaults))
        XCTAssertNil(FirstWorkoutTour.state(for: userID, in: defaults))
    }

    func testEndsOnNotNow() {
        FirstWorkoutTour.begin(for: userID, in: defaults)
        FirstWorkoutTour.end(for: userID, in: defaults)
        XCTAssertFalse(FirstWorkoutTour.isActive(for: userID, in: defaults))
    }

    func testStaysEndedAcrossLaunches() {
        FirstWorkoutTour.begin(for: userID, in: defaults)
        FirstWorkoutTour.end(for: userID, in: defaults)

        // A new launch reads the same suite afresh.
        let relaunched = UserDefaults(suiteName: suiteName)!
        XCTAssertFalse(FirstWorkoutTour.isActive(for: userID, in: relaunched))
        XCTAssertEqual(FirstWorkoutTour.state(for: userID, in: relaunched)?.ended, true)
    }

    func testBeginningAgainDoesNotRestartAnEndedTour() {
        FirstWorkoutTour.begin(for: userID, in: defaults)
        FirstWorkoutTour.end(for: userID, in: defaults)

        FirstWorkoutTour.begin(for: userID, in: defaults)

        XCTAssertFalse(FirstWorkoutTour.isActive(for: userID, in: defaults))
    }

    func testAnActiveTourStaysActiveAcrossLaunches() {
        FirstWorkoutTour.begin(for: userID, in: defaults)
        XCTAssertTrue(FirstWorkoutTour.isActive(for: userID, in: UserDefaults(suiteName: suiteName)!))
    }

    // MARK: - Callouts

    func testEachCalloutIsShownOnce() {
        FirstWorkoutTour.begin(for: userID, in: defaults)
        XCTAssertEqual(FirstWorkoutTour.calloutsToShow(for: userID, in: defaults), [.logSet, .rest, .finish])

        FirstWorkoutTour.markSeen(.logSet, for: userID, in: defaults)

        XCTAssertEqual(FirstWorkoutTour.calloutsToShow(for: userID, in: defaults), [.rest, .finish])
        XCTAssertTrue(FirstWorkoutTour.isActive(for: userID, in: defaults), "a callout does not end the tour")
    }

    func testNoCalloutsWithoutAnActiveTour() {
        XCTAssertTrue(FirstWorkoutTour.calloutsToShow(for: userID, in: defaults).isEmpty)
        FirstWorkoutTour.begin(for: userID, in: defaults)
        FirstWorkoutTour.end(for: userID, in: defaults)
        XCTAssertTrue(FirstWorkoutTour.calloutsToShow(for: userID, in: defaults).isEmpty)
    }

    func testOnlyAWholeSoloNewSessionOfASavedWorkoutShowsCallouts() {
        XCTAssertTrue(FirstWorkoutTour.sessionShowsCallouts(isEmbedded: false, isTogether: false, isResumed: false, isFreeForm: false))
        XCTAssertFalse(FirstWorkoutTour.sessionShowsCallouts(isEmbedded: true, isTogether: false, isResumed: false, isFreeForm: false))
        XCTAssertFalse(FirstWorkoutTour.sessionShowsCallouts(isEmbedded: false, isTogether: true, isResumed: false, isFreeForm: false))
        XCTAssertFalse(FirstWorkoutTour.sessionShowsCallouts(isEmbedded: false, isTogether: false, isResumed: true, isFreeForm: false))
        XCTAssertFalse(FirstWorkoutTour.sessionShowsCallouts(isEmbedded: false, isTogether: false, isResumed: false, isFreeForm: true))
    }

    // MARK: - UI test launches

    func testUITestingAloneNeverRunsTheTour() {
        XCTAssertFalse(FirstWorkoutTour.runs(arguments: ["--ui-testing"]))
        XCTAssertFalse(FirstWorkoutTour.runs(arguments: ["--ui-testing-app-leads"]))
        XCTAssertTrue(FirstWorkoutTour.runs(arguments: ["--ui-testing", "--ui-testing-onboarding"]))
        XCTAssertTrue(FirstWorkoutTour.runs(arguments: []))
    }

    // MARK: - The card's workout

    private var wednesday: Date {
        var cal = Calendar(identifier: .gregorian)
        cal.timeZone = .current
        return cal.date(from: DateComponents(year: 2026, month: 12, day: 2, hour: 12))!
    }

    func testNamesTodaysWorkoutFirst() {
        let plan = WeekPlan(
            queued: [queued("q", name: "Queued")],
            scheduled: [scheduled("thu", name: "Thursday", on: "2026-12-03"), scheduled("wed", name: "Today's", on: "2026-12-02")]
        )
        let first = FirstWorkoutTour.firstWorkout(in: plan, now: wednesday)
        XCTAssertEqual(first?.name, "Today's")
        XCTAssertNil(first?.laterDay)
    }

    func testNamesAWorkoutPinnedToTodayBeforeTheQueue() {
        let plan = WeekPlan(queued: [queued("q", name: "Queued"), queued("p", name: "Pinned", weekdays: [3])], scheduled: [])
        XCTAssertEqual(FirstWorkoutTour.firstWorkout(in: plan, now: wednesday)?.name, "Pinned")
    }

    func testAQueuedWorkoutStartsToday() {
        let plan = WeekPlan(queued: [queued("q", name: "Sprint Session")],
                            scheduled: [scheduled("thu", name: "Thursday", on: "2026-12-03")])
        let first = FirstWorkoutTour.firstWorkout(in: plan, now: wednesday)
        XCTAssertEqual(first?.name, "Sprint Session")
        XCTAssertNil(first?.laterDay)
    }

    func testALaterScheduledWorkoutNamesItsDay() {
        let thursday = scheduled("thu", name: "Starter Strength B", on: "2026-12-03")
        let plan = WeekPlan(queued: [], scheduled: [scheduled("fri", name: "Friday", on: "2026-12-04"), thursday])
        let first = FirstWorkoutTour.firstWorkout(in: plan, now: wednesday)
        XCTAssertEqual(first?.name, "Starter Strength B")
        XCTAssertEqual(first?.laterDay, ScheduleWeek.dayLabel(thursday, now: wednesday))
    }

    func testAWorkoutPinnedToALaterDayNamesItsDay() {
        let plan = WeekPlan(queued: [queued("p", name: "Pinned Friday", weekdays: [5])], scheduled: [])
        let first = FirstWorkoutTour.firstWorkout(in: plan, now: wednesday)
        XCTAssertEqual(first?.name, "Pinned Friday")
        XCTAssertNotNil(first?.laterDay)
    }

    func testSkipsWhatIsAlreadyDone() {
        let plan = WeekPlan(
            queued: [queued("done", name: "Done", completed: 1)],
            scheduled: [scheduled("wed", name: "Logged", on: "2026-12-02", done: true)]
        )
        XCTAssertNil(FirstWorkoutTour.firstWorkout(in: plan, now: wednesday))
    }

    func testAnEmptyWeekHasNoFirstWorkout() {
        XCTAssertNil(FirstWorkoutTour.firstWorkout(in: WeekPlan(queued: [], scheduled: []), now: wednesday))
    }

    // MARK: - Helpers

    private func finishOnboarding(finished: Bool) async {
        await finishOnboarding(OnboardingModel(profile: Self.profile()).answers(finished: finished))
    }

    private func finishOnboarding(_ answers: OnboardingAnswers) async {
        let gate = ProfileGateModel(defaults: defaults)
        await gate.load { Self.profile() }
        XCTAssertNil(FirstWorkoutTour.state(for: userID, in: defaults), "begun before onboarding ended")
        await gate.finishOnboarding(answers) { _, _ in Self.profile(onboardedAt: "2026-11-01T00:00:00Z") }
    }

    private func queued(_ id: String, name: String, weekdays: [Int] = [], completed: Int = 0) -> QueuedWorkout {
        let json = """
        {"id": "\(id)", "user_id": "u-1", "workout_id": "w-\(id)", "workout_name": "\(name)",
         "repeat_weekly": false, "week_start": "2026-11-29", "weekdays": \(weekdays),
         "completed_count": \(completed)}
        """
        return try! JSONDecoder().decode(QueuedWorkout.self, from: Data(json.utf8))
    }

    private func scheduled(_ id: String, name: String, on date: String, done: Bool = false) -> ScheduledWorkout {
        let json = """
        {"id": "\(id)", "workout_id": "w-\(id)", "workout_name": "\(name)", "enrollment_id": null,
         "week_number": null, "day_in_week": null, "date": "\(date)T00:00:00Z", "notes": null,
         "flag_reason": null, "flag_note": null, "created_at": "2026-10-01T00:00:00Z",
         "updated_at": "2026-10-01T00:00:00Z", "completed": \(done)}
        """
        return try! JSONDecoder().decode(ScheduledWorkout.self, from: Data(json.utf8))
    }

    private static func profile(onboardedAt: String? = nil) -> UserProfile {
        UserProfile(
            id: UUID(uuidString: "00000000-0000-0000-0000-000000000002")!,
            name: "Test",
            email: "test@example.com",
            role: .user,
            createdAt: "2026-01-01T00:00:00Z",
            termsAcceptedAt: "2026-01-01T00:00:00Z",
            suspendedAt: nil,
            suspensionReason: nil,
            onboardingCompletedAt: onboardedAt
        )
    }

    private enum TestError: Error {
        case failed
    }
}
