import TipKit
import XCTest
@testable import Levitate

/// Tips in place: when a screen may show its tip, the launches that leave
/// tips out, the setting, and showing them all again.
final class ScreenTipsTests: XCTestCase {
    private var defaults: UserDefaults!
    private let suiteName = "ScreenTipsTests"
    private let userID = UUID(uuidString: "00000000-0000-0000-0000-000000000005")!
    /// Where an unfinished session waits, empty unless a test saves one.
    private var drafts: WorkoutDraftStore!

    override func setUp() {
        super.setUp()
        defaults = UserDefaults(suiteName: suiteName)
        defaults.removePersistentDomain(forName: suiteName)
        drafts = WorkoutDraftStore(fileURL: FileManager.default.temporaryDirectory.appendingPathComponent("ScreenTipsTests-draft.json"))
        drafts.remove()
    }

    override func tearDown() {
        drafts.remove()
        drafts = nil
        defaults.removePersistentDomain(forName: suiteName)
        defaults = nil
        super.tearDown()
    }

    /// Home's rule as `HomeView` asks it, against this test's defaults and drafts.
    private func mayShowOnHome(userID: UUID?, launchAllows: Bool = true) -> Bool {
        ScreenTips.mayShowOnHome(userID: userID, in: defaults, draftStore: drafts, launchAllows: launchAllows)
    }

    /// What `WorkoutDetailView` asks while the screen is open.
    private func workoutStandsDown(rootID: String = "root-1", userID: UUID?, opensToStart: Bool = false,
                                   isReordering: Bool = false) -> Bool {
        ScreenTips.workoutStandsDown(rootID: rootID, userID: userID, opensToStart: opensToStart,
                                     isReordering: isReordering, in: defaults)
    }

    // MARK: - The rules

    func testMayShowWithTipsOnNoSessionNoDraftAndNoTour() {
        XCTAssertTrue(ScreenTips.mayShow(enabled: true, hasUnfinishedSession: false, tourOnScreen: false, launchAllows: true))
    }

    func testNotWithTipsSwitchedOff() {
        XCTAssertFalse(ScreenTips.mayShow(enabled: false, hasUnfinishedSession: false, tourOnScreen: false, launchAllows: true))
    }

    func testNotWithAnUnfinishedDraft() {
        XCTAssertFalse(ScreenTips.mayShow(enabled: true, hasUnfinishedSession: true, tourOnScreen: false, launchAllows: true))
    }

    func testNotWhenTheLaunchLeavesTipsOut() {
        XCTAssertFalse(ScreenTips.mayShow(enabled: true, hasUnfinishedSession: false, tourOnScreen: false, launchAllows: false))
    }

    func testTheLiveRulesAllowATipWithTipsOnNoDraftAndNoTour() {
        XCTAssertTrue(ScreenTips.mayShow(tourOnScreen: false, in: defaults, draftStore: drafts, launchAllows: true))
        XCTAssertTrue(mayShowOnHome(userID: userID))
    }

    func testNotWhileAnUnfinishedSessionWaits() {
        drafts.save(WorkoutDraftUITestStub.fixture)
        XCTAssertFalse(ScreenTips.mayShow(tourOnScreen: false, in: defaults, draftStore: drafts, launchAllows: true))
        XCTAssertFalse(mayShowOnHome(userID: userID))
    }

    func testNotWhenTheLaunchLeavesThemOut() {
        XCTAssertFalse(ScreenTips.mayShow(tourOnScreen: false, in: defaults, draftStore: drafts, launchAllows: false))
        XCTAssertFalse(mayShowOnHome(userID: userID, launchAllows: false))
    }

    // MARK: - Home

    func testNotOnHomeWhileTheTourIsActive() {
        FirstWorkoutTour.begin(for: userID, in: defaults)
        XCTAssertFalse(mayShowOnHome(userID: userID))
    }

    func testOnHomeOnceTheTourHasEnded() {
        FirstWorkoutTour.begin(for: userID, in: defaults)
        FirstWorkoutTour.end(for: userID, in: defaults)
        XCTAssertTrue(mayShowOnHome(userID: userID))
    }

    func testOnHomeForAUserWhoNeverHadATour() {
        XCTAssertTrue(mayShowOnHome(userID: userID))
    }

    func testOnHomeWhenTheLaunchLeavesTheTourOut() {
        FirstWorkoutTour.begin(for: userID, in: defaults)
        XCTAssertTrue(mayShowOnHome(userID: nil), "no tour runs, so none is on Home")
    }

    // MARK: - A workout's screen

    func testAWorkoutDoesNotStandDownByItself() {
        XCTAssertFalse(workoutStandsDown(userID: userID))
    }

    func testAWorkoutStandsDownWhileTheGuidesStripShowsForIt() {
        FirstWorkoutTour.begin(for: userID, in: defaults)
        FirstWorkoutGuide.workoutCreated(rootID: "root-1", for: userID, in: defaults)
        XCTAssertTrue(workoutStandsDown(userID: userID))
        XCTAssertFalse(workoutStandsDown(rootID: "root-2", userID: userID), "another workout")
    }

    func testAWorkoutOnceTheGuideIsClosed() {
        FirstWorkoutTour.begin(for: userID, in: defaults)
        FirstWorkoutGuide.workoutCreated(rootID: "root-1", for: userID, in: defaults)
        FirstWorkoutGuide.close(for: userID, in: defaults)
        XCTAssertFalse(workoutStandsDown(userID: userID))
    }

    func testAWorkoutOpenedToStartAtOnceStandsDown() {
        XCTAssertTrue(workoutStandsDown(userID: userID, opensToStart: true))
    }

    func testAWorkoutStandsDownWhileReordering() {
        XCTAssertTrue(workoutStandsDown(userID: userID, isReordering: true))
    }

    // MARK: - Launch arguments

    func testAnOrdinaryLaunchRunsTips() {
        XCTAssertTrue(ScreenTips.runs(arguments: ["Levitate"], isAppStoreCapture: false))
    }

    func testUITestLaunchesLeaveTipsOut() {
        XCTAssertFalse(ScreenTips.runs(arguments: ["Levitate", "--ui-testing"], isAppStoreCapture: false))
        XCTAssertFalse(ScreenTips.runs(arguments: ["Levitate", "--ui-testing-home-plan"], isAppStoreCapture: false))
        XCTAssertFalse(ScreenTips.runs(arguments: ["Levitate", "--ui-testing", "--ui-testing-onboarding"], isAppStoreCapture: false))
    }

    func testTheTipsArgumentBringsThemBack() {
        XCTAssertTrue(ScreenTips.runs(arguments: ["Levitate", "--ui-testing", ScreenTips.launchArgument], isAppStoreCapture: false))
        XCTAssertTrue(ScreenTips.runs(arguments: ["Levitate", "--ui-testing", "--ui-testing-onboarding", ScreenTips.launchArgument],
                                      isAppStoreCapture: false))
    }

    func testAppStoreCaptureLeavesTipsOut() {
        XCTAssertFalse(ScreenTips.runs(arguments: ["Levitate"], isAppStoreCapture: true))
        XCTAssertFalse(ScreenTips.runs(arguments: ["Levitate", "--ui-testing", ScreenTips.launchArgument], isAppStoreCapture: true))
    }

    func testTheCaptureFlagLeavesTipsOutInTheStagingBuild() throws {
        try XCTSkipUnless(QALaunchToken.isCompiledIn, "only the Staging build honours the flag")
        XCTAssertFalse(ScreenTips.runs(arguments: ["Levitate", AppStoreCapture.argument]))
    }

    func testTheStoreIsClearedUnderTheTipsArgumentUnlessKept() {
        let arguments = ["Levitate", "--ui-testing", ScreenTips.launchArgument]
        XCTAssertTrue(ScreenTips.clearsStoreAtLaunch(arguments: arguments, environment: [:]))
        XCTAssertFalse(ScreenTips.clearsStoreAtLaunch(arguments: arguments, environment: [ScreenTips.keepStoreEnvironmentKey: "1"]))
        XCTAssertFalse(ScreenTips.clearsStoreAtLaunch(arguments: ["Levitate"], environment: [:]))
        XCTAssertFalse(ScreenTips.clearsStoreAtLaunch(arguments: ["Levitate", "--ui-testing"], environment: [:]))
    }

    // MARK: - The setting

    func testTipsAreOnByDefault() {
        XCTAssertTrue(ScreenTips.isEnabled(in: defaults))
    }

    func testTheSettingSwitchesThemOff() {
        defaults.set(false, forKey: ScreenTips.enabledKey)
        XCTAssertFalse(ScreenTips.isEnabled(in: defaults))
    }

    func testWithTheSettingOffNoScreenMayShowItsTip() {
        defaults.set(false, forKey: ScreenTips.enabledKey)
        // Train, a workout, Progress, Library and Integrations decide with `mayShow(tourOnScreen:)`.
        XCTAssertFalse(ScreenTips.mayShow(tourOnScreen: false, in: defaults, draftStore: drafts, launchAllows: true),
                       "every other screen")
        XCTAssertFalse(mayShowOnHome(userID: userID), "Home")
    }

    func testSwitchingTipsBackOnKeepsADismissedTipDismissed() {
        let dismissed = HomeThisWeekTip(defaults: defaults)
        defaults.set(false, forKey: ScreenTips.enabledKey)
        defaults.set(true, forKey: ScreenTips.enabledKey)

        XCTAssertTrue(ScreenTips.isEnabled(in: defaults))
        // The same id: TipKit still holds its dismissal.
        XCTAssertEqual(HomeThisWeekTip(defaults: defaults).id, dismissed.id)

        ScreenTips.showAgain(in: defaults)
        XCTAssertNotEqual(HomeThisWeekTip(defaults: defaults).id, dismissed.id, "Show Tips Again brings it back")
    }

    // MARK: - Showing them all again

    func testShowAgainMakesADismissedTipEligibleInTheSameLaunch() {
        let dismissed = HomeThisWeekTip(defaults: defaults)
        ScreenTips.showAgain(in: defaults)
        let again = HomeThisWeekTip(defaults: defaults)

        // TipKit keeps a dismissal under the tip's id: a new id is a tip it has never seen.
        XCTAssertNotEqual(again.id, dismissed.id)
        XCTAssertEqual(HomeThisWeekTip(defaults: defaults).id, again.id, "the id holds until the next show-again")
        XCTAssertNotEqual(TrainAddWorkoutTip(defaults: defaults).id, again.id, "each screen's tip has its own id")
    }

    func testEachShowAgainGivesNewIDs() {
        var seen: Set<String> = [TrainAddWorkoutTip(defaults: defaults).id]
        for _ in 0..<3 {
            ScreenTips.showAgain(in: defaults)
            XCTAssertTrue(seen.insert(TrainAddWorkoutTip(defaults: defaults).id).inserted)
        }
    }

    func testHomesTipIsDueUnlessTipKitSettlesOnUsed() async {
        let available = await HomeThisWeekTip.isDue(in: defaults) { .available }
        XCTAssertTrue(available)
        let used = await HomeThisWeekTip.isDue(in: defaults) { .invalidated(.actionPerformed) }
        XCTAssertFalse(used)
        let pending = await HomeThisWeekTip.isDue(in: defaults) { .pending }
        XCTAssertTrue(pending, "a fresh install's tip can stay pending")
    }

    func testHomesTipWaitsForAPendingStatusToSettle() async {
        // A dismissed tip early in a relaunch.
        var reads = 0
        let isDue = await HomeThisWeekTip.isDue(in: defaults) {
            reads += 1
            return reads < 5 ? .pending : .invalidated(.tipClosed)
        }
        XCTAssertFalse(isDue, "Home would scroll for a dismissed tip")
        XCTAssertEqual(reads, 5)
    }

    /// On a fresh install's first launch TipKit may call the tip pending for
    /// as long as the app runs, closed or not.
    func testHomesTipIsNotDueOnceClosedOrUsedWhateverTipKitSays() async {
        for closes in [true, false] {
            // Ids TipKit's store on this simulator has never seen.
            defaults.set(Int.random(in: 1_000_000..<1_000_000_000), forKey: ScreenTips.generationKey)
            let before = await HomeThisWeekTip.isDue(in: defaults) { .available }
            XCTAssertTrue(before)

            if closes {
                HomeThisWeekTip.closed(in: defaults)
            } else {
                HomeThisWeekTip.used(in: defaults)
            }
            for status in [Tips.Status.pending, .available] {
                let after = await HomeThisWeekTip.isDue(in: defaults) { status }
                XCTAssertFalse(after, "a finished tip is due while TipKit says \(status)")
            }

            ScreenTips.showAgain(in: defaults)
            let again = await HomeThisWeekTip.isDue(in: defaults) { .available }
            XCTAssertTrue(again, "Show Tips Again does not bring it back")
        }
    }

    func testTipKitIsSetUpUnlessATestLeavesItOut() {
        XCTAssertTrue(ScreenTips.configuresTipKit(environment: [:]))
        XCTAssertFalse(ScreenTips.configuresTipKit(environment: [ScreenTips.withoutTipKitEnvironmentKey: "1"]))
    }

    func testHomesTipWaitsForItsCards() async {
        var reads = 0
        await ScreenTips.wait(atMost: .seconds(60)) {
            reads += 1
            return reads == 3
        }
        XCTAssertEqual(reads, 3)
    }

    func testHomesTipStopsWaitingForACardThatNeverLoads() async {
        let started = ContinuousClock.now
        await ScreenTips.wait(atMost: .milliseconds(300)) { false }
        XCTAssertGreaterThanOrEqual(ContinuousClock.now - started, .milliseconds(300))
    }

    func testHomesTipStopsWaitingWhenTheVisitEnds() async {
        let started = ContinuousClock.now
        let visit = Task { await ScreenTips.wait(atMost: .seconds(60)) { false } }
        visit.cancel()
        await visit.value
        XCTAssertLessThan(ContinuousClock.now - started, .seconds(30))
    }

    func testHomesScrollWaitsForTheTipToHoldStill() async {
        var reads = 0
        // Moves for its first five reads, then stays put.
        await ScreenTips.settle(for: .milliseconds(200), atMost: .seconds(60)) {
            reads += 1
            return min(reads, 5)
        }
        XCTAssertGreaterThan(reads, 5, "it did not wait for the tip to stop")
    }

    /// A tip that never stops moving would otherwise hold the scroll off for good.
    func testHomesScrollStopsWaitingForATipThatNeverHoldsStill() async {
        var reads = 0
        let started = ContinuousClock.now
        await ScreenTips.settle(for: .seconds(30), atMost: .milliseconds(300)) {
            reads += 1
            return reads
        }
        XCTAssertGreaterThanOrEqual(ContinuousClock.now - started, .milliseconds(300))
        XCTAssertLessThan(ContinuousClock.now - started, .seconds(20))
    }

    func testHomesScrollStopsWaitingWhenTheVisitEnds() async {
        let started = ContinuousClock.now
        let visit = Task { await ScreenTips.settle(for: .seconds(60), atMost: .seconds(60)) { 0 } }
        visit.cancel()
        await visit.value
        XCTAssertLessThan(ContinuousClock.now - started, .seconds(30))
    }

    func testTrainsTipIsOfferedUntilUsedAndAgainAfterShowAgain() async {
        // Ids TipKit's store on this simulator has never seen.
        defaults.set(Int.random(in: 1_000_000..<1_000_000_000), forKey: ScreenTips.generationKey)
        let tip = TrainAddWorkoutTip.unlessUsed(defaults: defaults)
        XCTAssertNotNil(tip)

        tip?.invalidate(reason: .actionPerformed)
        // TipKit may take a moment to record it.
        for _ in 0..<50 where TrainAddWorkoutTip.unlessUsed(defaults: defaults) != nil {
            try? await Task.sleep(for: .milliseconds(100))
        }
        XCTAssertNil(TrainAddWorkoutTip.unlessUsed(defaults: defaults), "a used tip is offered")

        ScreenTips.showAgain(in: defaults)
        XCTAssertNotNil(TrainAddWorkoutTip.unlessUsed(defaults: defaults), "Show Tips Again does not bring it back")
    }

    // MARK: - A workout's tip

    func testTheWorkoutTipNamesBothLeadsAndAdaptiveChangesOnlyWhenShown() {
        let plain = ScreenTips.workoutTipMessage(showsAdaptiveChanges: false)
        let adaptive = ScreenTips.workoutTipMessage(showsAdaptiveChanges: true)
        for message in [plain, adaptive] {
            XCTAssertTrue(message.contains("You Lead"), message)
            XCTAssertTrue(message.contains("App Leads"), message)
        }
        XCTAssertFalse(plain.contains("Adaptive Changes"), plain)
        XCTAssertTrue(adaptive.contains("Adaptive Changes"), adaptive)
    }

    // MARK: - Integrations' tip

    private func provider(_ key: String, _ name: String, available: Bool = true, connected: Bool = false,
                          status: String? = nil) -> Integration {
        Integration(provider: key, name: name, available: available, connected: connected, status: status,
                    accountName: nil, lastSyncAt: nil, lastError: nil, importing: false, importedCount: 0)
    }

    private var appleHealth: Integration { provider("apple_health", "Apple Health") }

    func testAppleHealthWithTwoOtherProviders() {
        let offer = ScreenTips.integrationsOffer(
            [appleHealth, provider("strava", "Strava"), provider("wahoo", "Wahoo")],
            appleHealth: AppleHealthStatus())
        XCTAssertEqual(offer?.anchorProvider, "apple_health")
        XCTAssertEqual(offer?.message, "Connect Apple Health, Strava or Wahoo to bring your training into Levitate.")
    }

    func testAppleHealthNotAvailableOnTheDevice() {
        let offer = ScreenTips.integrationsOffer(
            [appleHealth, provider("strava", "Strava"), provider("wahoo", "Wahoo")],
            appleHealth: AppleHealthStatus(available: false))
        XCTAssertEqual(offer?.anchorProvider, "strava", "the first row that offers Connect")
        XCTAssertEqual(offer?.message, "Connect Strava or Wahoo to bring your training into Levitate.")
    }

    func testAppleHealthConnectedHereIsNotNamed() {
        let offer = ScreenTips.integrationsOffer([appleHealth, provider("strava", "Strava")],
                                                 appleHealth: AppleHealthStatus(connectedHere: true))
        XCTAssertEqual(offer?.anchorProvider, "strava")
        XCTAssertEqual(offer?.message, "Connect Strava to bring your training into Levitate.")
    }

    func testEverythingAlreadyConnectedHasNoTip() {
        let offer = ScreenTips.integrationsOffer(
            [appleHealth, provider("strava", "Strava", connected: true), provider("wahoo", "Wahoo", connected: true)],
            appleHealth: AppleHealthStatus(connectedHere: true))
        XCTAssertNil(offer)
    }

    func testAProviderNotAvailableHereIsNeverNamed() {
        let offer = ScreenTips.integrationsOffer(
            [appleHealth, provider("google_calendar", "Google Calendar", available: false), provider("strava", "Strava")],
            appleHealth: AppleHealthStatus())
        XCTAssertEqual(offer?.message, "Connect Apple Health or Strava to bring your training into Levitate.")
        XCTAssertFalse(offer?.message.contains("Google Calendar") ?? true)
    }

    func testNothingOffersConnectHasNoTip() {
        let offer = ScreenTips.integrationsOffer(
            [appleHealth, provider("google_calendar", "Google Calendar", available: false)],
            appleHealth: AppleHealthStatus(available: false))
        XCTAssertNil(offer)
    }

    func testTheNewTipsHaveTheirOwnIDs() {
        let ids = [HomeThisWeekTip(defaults: defaults).id, TrainAddWorkoutTip(defaults: defaults).id,
                   WorkoutStartTip(showsAdaptiveChanges: false, defaults: defaults).id,
                   ProgressStrengthTip(defaults: defaults).id, LibraryProgressionsTip(defaults: defaults).id,
                   IntegrationsConnectTip(message: "", defaults: defaults).id]
        XCTAssertEqual(Set(ids).count, ids.count)
        XCTAssertEqual(WorkoutStartTip(showsAdaptiveChanges: true, defaults: defaults).id,
                       WorkoutStartTip(showsAdaptiveChanges: false, defaults: defaults).id,
                       "the wording may change; the tip is the same one")
    }
}
