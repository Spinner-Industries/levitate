import ActivityKit
import Foundation

/// The active workout as a Live Activity (#2351). Compiled into both the app,
/// which starts and updates it, and the LevitateWidgets extension, which draws
/// it on the Lock Screen and in the Dynamic Island.
nonisolated struct WorkoutActivityAttributes: ActivityAttributes {
    nonisolated struct ContentState: Codable, Hashable, Sendable {
        var exerciseName: String
        /// The set being worked, 1-based.
        var setNumber: Int
        /// Sets planned for the exercise; nil when it is open-ended.
        var setCount: Int?
        /// When the running rest ends; nil when not resting. The widget counts
        /// down to it with `Text(timerInterval:)`, so no update is needed per second.
        var restEndsAt: Date?

        /// "Set 2 of 3", or "Set 4" for an open-ended exercise.
        var setLabel: String {
            setCount.map { "Set \(setNumber) of \($0)" } ?? "Set \(setNumber)"
        }

        /// The Dynamic Island's compact form: "2/3", or "4".
        var compactSetLabel: String {
            setCount.map { "\(setNumber)/\($0)" } ?? "\(setNumber)"
        }
    }

    var workoutName: String
}
