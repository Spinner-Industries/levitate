import Foundation

/// Tips in place: a short pointer on a screen the first time it is seen.
/// TipKit keeps each dismissal on this device; this decides whether a screen
/// may show its tip at all, once, when the screen appears.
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

    enum Screen: String {
        case home, train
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

    /// A workout's screen has the tour only while its guide shows there.
    static func mayShowOnWorkout(rootID: String?, guide: FirstWorkoutGuide?, tour: FirstWorkoutTour.State?,
                                 enabled: Bool, hasUnfinishedSession: Bool, launchAllows: Bool) -> Bool {
        mayShow(enabled: enabled, hasUnfinishedSession: hasUnfinishedSession,
                tourOnScreen: FirstWorkoutGuide.shows(forRootID: rootID, guide: guide, tour: tour),
                launchAllows: launchAllows)
    }

    /// The rules as they stand on this device now.
    static func mayShow(tourOnScreen: Bool, in defaults: UserDefaults = .standard) -> Bool {
        mayShow(enabled: isEnabled(in: defaults), hasUnfinishedSession: WorkoutDraftStore.shared.load() != nil,
                tourOnScreen: tourOnScreen, launchAllows: runs())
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
