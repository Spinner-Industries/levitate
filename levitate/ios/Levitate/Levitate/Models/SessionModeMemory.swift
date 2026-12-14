import Foundation

/// The session mode last started for each workout, so Start on Home opens
/// straight into it (ADR 057, #2361). Keyed by the workout's root id, so a new
/// version of the workout keeps the mode.
enum SessionModeMemory {
    static let keyPrefix = "lastSessionMode."

    /// The mode last started for this workout, or nil if none was recorded.
    static func lastUsed(rootId: String, defaults: UserDefaults = .standard) -> WorkoutDetailView.StartChoice? {
        guard !rootId.isEmpty else { return nil }
        return defaults.string(forKey: keyPrefix + rootId).flatMap(WorkoutDetailView.StartChoice.init(rawValue:))
    }

    /// The mode Start opens: the last used one, else the workout's default.
    static func choice(rootId: String, defaultMode: String,
                       defaults: UserDefaults = .standard) -> WorkoutDetailView.StartChoice {
        lastUsed(rootId: rootId, defaults: defaults) ?? (defaultMode == "appLeads" ? .appLeads : .youLead)
    }

    /// Whether Start on Home may open a session for `scheduled` directly. Not
    /// once a session was logged for it that day: that would log a second
    /// completion, so Home opens the detail screen, which shows the first.
    static func startsDirectly(_ scheduled: ScheduledWorkout, logs: [WorkoutLogSummary],
                               calendar: Calendar = .current) -> Bool {
        scheduled.completionLog(in: logs, calendar: calendar) == nil
    }

    static func record(_ choice: WorkoutDetailView.StartChoice, rootId: String,
                       defaults: UserDefaults = .standard) {
        guard !rootId.isEmpty else { return }
        defaults.set(choice.rawValue, forKey: keyPrefix + rootId)
    }
}
