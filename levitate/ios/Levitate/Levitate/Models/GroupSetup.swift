import Foundation

/// A group's setup time (#3285): seconds to get set up, counted down once
/// before the group's first exercise — before the chosen one in a Choose one
/// group. It is a rest, not work: it runs on the rest pane and timer as any
/// other rest does, keyed "setup-<group id>", so the session's rest editor
/// can change it before the group starts.
enum GroupSetup {
    static let title = "Set up"

    static func restID(for groupID: String) -> String {
        "setup-\(groupID)"
    }

    static func isSetupRest(_ restID: String?) -> Bool {
        restID?.hasPrefix("setup-") ?? false
    }

    /// Whether a group becoming the row being worked starts its countdown by
    /// itself: only when the session moved on to it from another row. At the
    /// session's open there is none (#3417) — the countdown would run behind
    /// the check-in, so the group's pane waits on its Start button instead.
    static func startsOnItsOwn(previousRowID: String?) -> Bool {
        previousRowID != nil
    }

    /// The countdown `group` still owes, in seconds, or nil when it owes none:
    /// it has no setup time (after this session's edits), it was skipped, its
    /// countdown already ran (`started` holds the group ids that ran), or a
    /// set in it is already logged — the group has started without it.
    static func owedSeconds(
        for group: Superset,
        members: [WorkoutExercise],
        loggedCounts: [String: Int],
        started: Set<String>,
        isSkipped: Bool,
        adjustments: SessionRestAdjustments = SessionRestAdjustments()
    ) -> Int? {
        guard group.setupSec > 0, !isSkipped, !started.contains(restID(for: group.id)),
              !members.contains(where: { (loggedCounts[$0.id] ?? 0) > 0 }) else { return nil }
        let seconds = adjustments.duration(for: restID(for: group.id), planned: group.setupSec)
        return seconds > 0 ? seconds : nil
    }
}
