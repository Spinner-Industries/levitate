import XCTest
@testable import Levitate

@MainActor
final class OnboardingModelTests: XCTestCase {
    private var defaults: UserDefaults!
    private let suiteName = "OnboardingModelTests"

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

    // MARK: - Steps

    func testStepsRunWelcomeUnitsExperienceFocusStarter() {
        let model = OnboardingModel(profile: Self.profile())
        XCTAssertEqual(model.step, .welcome)
        XCTAssertTrue(model.isFirstStep)

        model.advance()
        XCTAssertEqual(model.step, .units)
        model.advance()
        XCTAssertEqual(model.step, .experience)
        model.advance()
        XCTAssertEqual(model.step, .focus)
        XCTAssertFalse(model.isLastStep)
        model.advance()
        XCTAssertEqual(model.step, .starter)
        XCTAssertTrue(model.isLastStep)

        model.advance()
        XCTAssertEqual(model.step, .starter)

        model.back()
        XCTAssertEqual(model.step, .focus)
    }

    func testBackStopsAtWelcome() {
        let model = OnboardingModel(profile: Self.profile())
        model.back()
        XCTAssertEqual(model.step, .welcome)
    }

    func testStartsFromTheProfilesAnswers() {
        let model = OnboardingModel(profile: Self.profile(trainingStart: "2021-09-01", focus: "sport"))
        XCTAssertTrue(model.knowsTrainingStart)
        XCTAssertEqual(TrainingStartDate.string(from: model.trainingStart), "2021-09-01")
        XCTAssertEqual(model.focus, .sport)
    }

    func testUnknownProfileFocusStartsUnselected() {
        let model = OnboardingModel(profile: Self.profile(focus: "cardio"))
        XCTAssertNil(model.focus)
    }

    // MARK: - Answers

    func testFinishingSavesFocusAndKnownStart() throws {
        let model = OnboardingModel(profile: Self.profile())
        model.advance(); model.advance()
        model.knowsTrainingStart = true
        model.trainingStart = try XCTUnwrap(TrainingStartDate.date(from: "2023-04-15"))
        model.advance()
        model.focus = .hypertrophy

        let answers = model.answers(finished: true)

        XCTAssertEqual(answers.focus, .hypertrophy)
        XCTAssertTrue(answers.experienceAnswered)
        XCTAssertEqual(answers.trainingStart, "2023-04-15")
        XCTAssertTrue(answers.needsTrainingStartUpdate(current: nil))
    }

    func testNewToLiftingClearsAnEarlierStart() {
        let model = OnboardingModel(profile: Self.profile(trainingStart: "2021-09-01"))
        model.advance(); model.advance()
        model.knowsTrainingStart = false
        model.advance()

        let answers = model.answers(finished: true)

        XCTAssertNil(answers.trainingStart)
        XCTAssertTrue(answers.needsTrainingStartUpdate(current: "2021-09-01"))
    }

    func testUnchangedStartIsNotResent() {
        let model = OnboardingModel(profile: Self.profile(trainingStart: "2021-09-01"))
        model.advance(); model.advance(); model.advance()

        XCTAssertFalse(model.answers(finished: true).needsTrainingStartUpdate(current: "2021-09-01"))
    }

    func testSkipBeforeExperienceLeavesStartAndFocusAlone() {
        let model = OnboardingModel(profile: Self.profile(trainingStart: "2021-09-01", focus: "strength"))
        model.advance()
        model.knowsTrainingStart = false
        model.focus = .sport

        let answers = model.answers(finished: false)

        XCTAssertFalse(answers.experienceAnswered)
        XCTAssertFalse(answers.needsTrainingStartUpdate(current: "2021-09-01"))
        XCTAssertEqual(answers.focus, .strength)
    }

    func testSkipOnFocusKeepsExperienceButNotTheUnconfirmedFocus() {
        let model = OnboardingModel(profile: Self.profile())
        model.advance(); model.advance()
        model.knowsTrainingStart = true
        model.advance()
        model.focus = .general

        let answers = model.answers(finished: false)

        XCTAssertTrue(answers.experienceAnswered)
        XCTAssertNotNil(answers.trainingStart)
        XCTAssertNil(answers.focus)
    }

    func testSkipOnStarterKeepsTheChosenFocus() {
        let model = OnboardingModel(profile: Self.profile(focus: "general"))
        model.advance(); model.advance(); model.advance()
        model.focus = .strength
        model.advance()

        XCTAssertEqual(model.answers(finished: false).focus, .strength)
    }

    // MARK: - Gate

    func testAcceptedProfileWithoutOnboardingRequiresIt() async {
        let gate = ProfileGateModel(defaults: defaults)
        await gate.load { Self.profile() }
        XCTAssertTrue(gate.requiresOnboarding)
        XCTAssertFalse(gate.requiresTerms)
    }

    func testOnboardedProfileDoesNotRequireIt() async {
        let gate = ProfileGateModel(defaults: defaults)
        await gate.load { Self.profile(onboardedAt: "2026-11-01T00:00:00Z") }
        XCTAssertFalse(gate.requiresOnboarding)
    }

    func testTermsComeBeforeOnboarding() async {
        let gate = ProfileGateModel(defaults: defaults)
        await gate.load { Self.profile(termsAcceptedAt: nil) }
        XCTAssertTrue(gate.requiresTerms)
        XCTAssertFalse(gate.requiresOnboarding)
    }

    func testSuspendedProfileDoesNotRequireOnboarding() async {
        var suspended = Self.profile()
        suspended.suspendedAt = "2026-11-01T00:00:00Z"
        let gate = ProfileGateModel(defaults: defaults)
        await gate.load { suspended }
        XCTAssertFalse(gate.requiresOnboarding)
    }

    func testFinishSubmitsAndStoresTheUpdatedProfile() async {
        let gate = ProfileGateModel(defaults: defaults)
        let profile = Self.profile()
        await gate.load { profile }
        let answers = OnboardingAnswers(experienceAnswered: true, trainingStart: nil, focus: .strength)
        var submitted: OnboardingAnswers?

        await gate.finishOnboarding(answers) { sent, current in
            submitted = sent
            XCTAssertEqual(current.id, profile.id)
            return Self.profile(onboardedAt: "2026-11-01T00:00:00Z", focus: "strength")
        }

        XCTAssertEqual(submitted, answers)
        XCTAssertFalse(gate.requiresOnboarding)
        XCTAssertNil(OnboardingCompletion.pending(for: profile.id, in: defaults))
        guard case .loaded(let loaded) = gate.state else { return XCTFail("expected loaded") }
        XCTAssertEqual(loaded.trainingFocus, "strength")
    }

    func testFailedFinishStaysDismissedAndRetriesOnNextLoad() async {
        let gate = ProfileGateModel(defaults: defaults)
        let profile = Self.profile()
        await gate.load { profile }
        let answers = OnboardingAnswers(experienceAnswered: false, trainingStart: nil, focus: .sport)

        await gate.finishOnboarding(answers) { _, _ in throw TestError.failed }

        XCTAssertFalse(gate.requiresOnboarding)
        XCTAssertEqual(OnboardingCompletion.pending(for: profile.id, in: defaults), answers)

        // The next load still sees no completion on the server, so it retries.
        await gate.load { profile }
        XCTAssertFalse(gate.requiresOnboarding)
        var retried: OnboardingAnswers?
        await gate.retryPendingOnboarding { sent, _ in
            retried = sent
            return Self.profile(onboardedAt: "2026-11-01T00:00:00Z", focus: "sport")
        }

        XCTAssertEqual(retried, answers)
        XCTAssertNil(OnboardingCompletion.pending(for: profile.id, in: defaults))
        XCTAssertFalse(gate.requiresOnboarding)
    }

    func testRetryFailureKeepsThePendingAnswers() async {
        let gate = ProfileGateModel(defaults: defaults)
        let profile = Self.profile()
        let answers = OnboardingAnswers(experienceAnswered: false, trainingStart: nil, focus: nil)
        OnboardingCompletion.setPending(answers, for: profile.id, in: defaults)
        await gate.load { profile }

        await gate.retryPendingOnboarding { _, _ in throw TestError.failed }

        XCTAssertEqual(OnboardingCompletion.pending(for: profile.id, in: defaults), answers)
        XCTAssertFalse(gate.requiresOnboarding)
    }

    func testRetryClearsPendingOnceTheServerHasCompletion() async {
        let gate = ProfileGateModel(defaults: defaults)
        let profile = Self.profile(onboardedAt: "2026-11-01T00:00:00Z")
        OnboardingCompletion.setPending(
            OnboardingAnswers(experienceAnswered: false, trainingStart: nil, focus: nil),
            for: profile.id, in: defaults
        )
        await gate.load { profile }

        await gate.retryPendingOnboarding { _, _ in
            XCTFail("should not resubmit")
            return profile
        }

        XCTAssertNil(OnboardingCompletion.pending(for: profile.id, in: defaults))
    }

    func testPendingIsPerUser() {
        let answers = OnboardingAnswers(experienceAnswered: false, trainingStart: nil, focus: nil)
        let one = UUID(), other = UUID()
        OnboardingCompletion.setPending(answers, for: one, in: defaults)
        XCTAssertNotNil(OnboardingCompletion.pending(for: one, in: defaults))
        XCTAssertNil(OnboardingCompletion.pending(for: other, in: defaults))
    }

    func testTrainingFocusTitles() {
        XCTAssertEqual(TrainingFocus.allCases.map(\.title), ["Strength", "Muscle Size", "General Fitness", "Sport"])
    }

    // MARK: - Helpers

    private static func profile(
        termsAcceptedAt: String? = "2026-01-01T00:00:00Z",
        onboardedAt: String? = nil,
        trainingStart: String? = nil,
        focus: String? = nil
    ) -> UserProfile {
        UserProfile(
            id: UUID(uuidString: "00000000-0000-0000-0000-000000000002")!,
            name: "Test",
            email: "test@example.com",
            role: .user,
            createdAt: "2026-01-01T00:00:00Z",
            termsAcceptedAt: termsAcceptedAt,
            suspendedAt: nil,
            suspensionReason: nil,
            resistanceTrainingStartedOn: trainingStart,
            onboardingCompletedAt: onboardedAt,
            trainingFocus: focus
        )
    }

    private enum TestError: Error {
        case failed
    }
}
