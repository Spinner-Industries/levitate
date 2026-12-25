import XCTest
@testable import Levitate

/// Tips in place: when a screen may show its tip, the launches that leave
/// tips out, the setting, and showing them all again.
final class ScreenTipsTests: XCTestCase {
    private var defaults: UserDefaults!
    private let suiteName = "ScreenTipsTests"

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

    func testNotOnHomeWhileTheTourIsActive() {
        XCTAssertFalse(ScreenTips.mayShowOnHome(tour: FirstWorkoutTour.State(),
                                                enabled: true, hasUnfinishedSession: false, launchAllows: true))
    }

    func testOnHomeOnceTheTourHasEnded() {
        XCTAssertTrue(ScreenTips.mayShowOnHome(tour: FirstWorkoutTour.State(ended: true),
                                               enabled: true, hasUnfinishedSession: false, launchAllows: true))
    }

    func testOnHomeForAUserWhoNeverHadATour() {
        XCTAssertTrue(ScreenTips.mayShowOnHome(tour: nil, enabled: true, hasUnfinishedSession: false, launchAllows: true))
    }

    func testNotOnAWorkoutScreenWhileTheGuideShowsForIt() {
        let guide = FirstWorkoutGuide(workoutRootID: "root-1", done: [.name])
        XCTAssertFalse(ScreenTips.mayShowOnWorkout(rootID: "root-1", guide: guide, tour: FirstWorkoutTour.State(),
                                                   enabled: true, hasUnfinishedSession: false, launchAllows: true))
    }

    func testOnAnotherWorkoutScreenWhileTheGuideShowsElsewhere() {
        let guide = FirstWorkoutGuide(workoutRootID: "root-1", done: [.name])
        XCTAssertTrue(ScreenTips.mayShowOnWorkout(rootID: "root-2", guide: guide, tour: FirstWorkoutTour.State(),
                                                  enabled: true, hasUnfinishedSession: false, launchAllows: true))
    }

    func testOnAWorkoutScreenOnceTheGuideIsClosed() {
        let guide = FirstWorkoutGuide(workoutRootID: "root-1", done: [.name], closed: true)
        XCTAssertTrue(ScreenTips.mayShowOnWorkout(rootID: "root-1", guide: guide, tour: FirstWorkoutTour.State(),
                                                  enabled: true, hasUnfinishedSession: false, launchAllows: true))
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
        let enabled = ScreenTips.isEnabled(in: defaults)
        XCTAssertFalse(ScreenTips.mayShow(tourOnScreen: false, in: defaults), "Train")
        XCTAssertFalse(ScreenTips.mayShowOnHome(tour: nil, enabled: enabled, hasUnfinishedSession: false, launchAllows: true), "Home")
        XCTAssertFalse(ScreenTips.mayShowOnWorkout(rootID: "root-1", guide: nil, tour: nil,
                                                   enabled: enabled, hasUnfinishedSession: false, launchAllows: true), "a workout")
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

    // MARK: - A workout's tip

    private func mayShowOnWorkout(rootID: String = "root-1", guide: FirstWorkoutGuide? = nil,
                                  tour: FirstWorkoutTour.State? = nil, opensToStart: Bool = false,
                                  isReordering: Bool = false) -> Bool {
        ScreenTips.mayShowOnWorkout(rootID: rootID, guide: guide, tour: tour, opensToStart: opensToStart,
                                    isReordering: isReordering, enabled: true, hasUnfinishedSession: false,
                                    launchAllows: true)
    }

    func testAWorkoutMayShowItsTip() {
        XCTAssertTrue(mayShowOnWorkout())
    }

    func testAWorkoutStandsDownWhileTheGuidesStripShowsForIt() {
        let guide = FirstWorkoutGuide(workoutRootID: "root-1", done: [.name])
        XCTAssertFalse(mayShowOnWorkout(guide: guide, tour: FirstWorkoutTour.State()))
        XCTAssertTrue(mayShowOnWorkout(rootID: "root-2", guide: guide, tour: FirstWorkoutTour.State()), "another workout")
    }

    func testAWorkoutOpenedToStartAtOnceStandsDown() {
        XCTAssertFalse(mayShowOnWorkout(opensToStart: true))
    }

    func testAWorkoutStandsDownWhileReordering() {
        XCTAssertFalse(mayShowOnWorkout(isReordering: true))
    }

    func testAWorkoutStandsDownWithTipsOff() {
        XCTAssertFalse(ScreenTips.mayShowOnWorkout(rootID: "root-1", guide: nil, tour: nil, opensToStart: false,
                                                   isReordering: false, enabled: false, hasUnfinishedSession: false,
                                                   launchAllows: true))
    }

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
