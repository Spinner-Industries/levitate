import Foundation

/// Tips in place: a short pointer on a screen the first time it is seen.
/// TipKit keeps each dismissal on this device (Home's is kept here too); this
/// decides whether a screen may show its tip at all, once, when the screen appears.
enum ScreenTips {
    /// The Profile switch for tips, on by default.
    static let enabledKey = "showTips"
    /// Part of every tip's id: bumping it makes every tip one TipKit has never seen.
    static let generationKey = "tipsGeneration"
    /// Brings tips back under a UI test launch.
    static let launchArgument = "--ui-testing-tips"
    /// `UI_TEST_KEEP_TIPS=1` keeps the tip store as an earlier launch left
    /// it, for a test that relaunches.
    static let keepStoreEnvironmentKey = "UI_TEST_KEEP_TIPS"
    /// `UI_TEST_WITHOUT_TIPKIT=1` never sets TipKit up, so it makes no tip
    /// available, as on a fresh install's first launch.
    static let withoutTipKitEnvironmentKey = "UI_TEST_WITHOUT_TIPKIT"
    /// The id of Home's tip once it has been closed or used.
    static let finishedHomeTipKey = "finishedHomeTip"

    enum Screen: String {
        case home, train, workout, progress, library, integrations
    }

    static func isEnabled(in defaults: UserDefaults = .standard) -> Bool {
        defaults.object(forKey: enabledKey) as? Bool ?? true
    }

    // MARK: - The rules

    /// Tips on, no session waiting to be resumed, the first workout tour not
    /// on this screen, and a launch that allows them.
    static func mayShow(enabled: Bool, hasUnfinishedSession: Bool, tourOnScreen: Bool, launchAllows: Bool) -> Bool {
        enabled && !hasUnfinishedSession && !tourOnScreen && launchAllows
    }

    /// Home has the tour's card or empty-week line the whole time it is active.
    static func mayShowOnHome(tour: FirstWorkoutTour.State?, enabled: Bool, hasUnfinishedSession: Bool, launchAllows: Bool) -> Bool {
        mayShow(enabled: enabled, hasUnfinishedSession: hasUnfinishedSession,
                tourOnScreen: FirstWorkoutTour.isActive(tour), launchAllows: launchAllows)
    }

    /// Home's rule as it stands on this device now. `userID` is the user
    /// whose tour Home shows, nil when the tour does not run.
    static func mayShowOnHome(userID: UUID?, in defaults: UserDefaults = .standard,
                              draftStore: WorkoutDraftStore = .shared, launchAllows: Bool = ScreenTips.runs()) -> Bool {
        mayShowOnHome(tour: userID.flatMap { FirstWorkoutTour.state(for: $0, in: defaults) },
                      enabled: isEnabled(in: defaults), hasUnfinishedSession: draftStore.load() != nil,
                      launchAllows: launchAllows)
    }

    /// What can change while a workout's screen is open, as it stands now:
    /// the guide's strip on this workout, a screen opened to start at once,
    /// reordering. The rest is decided as the screen appears
    /// (`mayShow(tourOnScreen:)`). `userID` is nil when the tour does not run.
    static func workoutStandsDown(rootID: String, userID: UUID?, opensToStart: Bool, isReordering: Bool,
                                  in defaults: UserDefaults = .standard) -> Bool {
        let guideShows = userID.map { FirstWorkoutGuide.shows(forRootID: rootID, for: $0, in: defaults) } ?? false
        return guideShows || opensToStart || isReordering
    }

    /// The rules as they stand on this device now.
    static func mayShow(tourOnScreen: Bool, in defaults: UserDefaults = .standard,
                        draftStore: WorkoutDraftStore = .shared, launchAllows: Bool = ScreenTips.runs()) -> Bool {
        mayShow(enabled: isEnabled(in: defaults), hasUnfinishedSession: draftStore.load() != nil,
                tourOnScreen: tourOnScreen, launchAllows: launchAllows)
    }

    /// Waits for `isReady`, but no longer than `limit`: a slow or stuck
    /// request must not cost the visit its tip.
    static func wait(atMost limit: Duration = .seconds(8), until isReady: () -> Bool) async {
        let deadline = ContinuousClock.now + limit
        while !isReady(), !Task.isCancelled, ContinuousClock.now < deadline {
            try? await Task.sleep(for: .milliseconds(100))
        }
    }

    /// Waits until `value` has held still for `quiet`, but no longer than
    /// `limit`: a screen that never stops moving must not cost the visit its tip.
    static func settle<Value: Equatable>(for quiet: Duration = .milliseconds(400), atMost limit: Duration = .seconds(3),
                                         _ value: () -> Value) async {
        let deadline = ContinuousClock.now + limit
        var last = value()
        var heldSince = ContinuousClock.now
        while !Task.isCancelled, ContinuousClock.now < deadline, ContinuousClock.now - heldSince < quiet {
            try? await Task.sleep(for: .milliseconds(50))
            let current = value()
            if current != last {
                last = current
                heldSince = ContinuousClock.now
            }
        }
    }

    // MARK: - What the tips say

    /// Names Adaptive Changes only when the workout's screen shows its switch.
    static func workoutTipMessage(showsAdaptiveChanges: Bool) -> String {
        showsAdaptiveChanges
            ? "Start Workout asks who leads, You Lead or App Leads, and the Adaptive Changes switch lets the app adjust this workout as you train."
            : "Start Workout asks who leads: You Lead, where you set the pace, or App Leads, which takes you through it set by set."
    }

    /// Integrations' tip: the Connect it sits on and what it names.
    struct IntegrationsOffer: Equatable {
        let anchorProvider: String
        let message: String
    }

    /// Apple Health's Connect when its row offers one, else the first row's
    /// that does; it names Apple Health when offered, then each other
    /// provider available here and not connected. Nil with nothing to connect.
    static func integrationsOffer(_ providers: [Integration], appleHealth: AppleHealthStatus) -> IntegrationsOffer? {
        let offersConnect = { (p: Integration) in IntegrationCard(p, appleHealth: appleHealth).connect == .enabled }
        let health = providers.first { $0.provider == AppleHealthIntegration.provider && offersConnect($0) }
        let others = providers.filter { $0.provider != AppleHealthIntegration.provider && $0.available && !$0.connected }
        let names = [health?.name].compactMap { $0 } + others.map(\.name)
        guard let anchor = health ?? providers.first(where: offersConnect), !names.isEmpty else { return nil }
        return IntegrationsOffer(anchorProvider: anchor.provider,
                                 message: "Connect \(orList(names)) to bring your training into Levitate.")
    }

    /// "A", "A or B", "A, B or C".
    private static func orList(_ names: [String]) -> String {
        guard let last = names.last, names.count > 1 else { return names.first ?? "" }
        return names.dropLast().joined(separator: ", ") + " or " + last
    }

    // MARK: - Launch arguments

    /// UI test launches leave tips out, as they leave the tour out, unless
    /// `--ui-testing-tips` is given; App Store captures never carry one.
    static func runs(arguments: [String] = ProcessInfo.processInfo.arguments) -> Bool {
        runs(arguments: arguments, isAppStoreCapture: AppStoreCapture.isActive(arguments: arguments))
    }

    static func runs(arguments: [String], isAppStoreCapture: Bool) -> Bool {
        guard !isAppStoreCapture else { return false }
        return !arguments.contains { $0.hasPrefix("--ui-testing") } || arguments.contains(launchArgument)
    }

    /// Under `--ui-testing-tips` each launch starts with every tip unseen.
    static func clearsStoreAtLaunch(arguments: [String] = ProcessInfo.processInfo.arguments,
                                    environment: [String: String] = ProcessInfo.processInfo.environment) -> Bool {
        arguments.contains(launchArgument) && environment[keepStoreEnvironmentKey] != "1"
    }

    static func configuresTipKit(environment: [String: String] = ProcessInfo.processInfo.environment) -> Bool {
        environment[withoutTipKitEnvironmentKey] != "1"
    }

    // MARK: - Showing them all again

    static func generation(in defaults: UserDefaults = .standard) -> Int {
        defaults.integer(forKey: generationKey)
    }

    /// Every tip eligible again in the running app. `Tips.resetDatastore()`
    /// only works before `Tips.configure`, so this gives each tip a new id.
    static func showAgain(in defaults: UserDefaults = .standard) {
        defaults.set(generation(in: defaults) + 1, forKey: generationKey)
    }

    static func tipID(_ screen: Screen, in defaults: UserDefaults = .standard) -> String {
        "\(screen.rawValue)Tip.\(generation(in: defaults))"
    }
}
