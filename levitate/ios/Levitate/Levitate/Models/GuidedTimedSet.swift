import Foundation

/// What ending a timed side does in a guided (App Leads) session.
enum GuidedTimedSet {
    enum Outcome {
        /// The left side of a unilateral exercise is done: rest between sides,
        /// then time the right side.
        case switchSides(leftElapsed: Int)
        /// The set is done and is logged as given.
        case log(LoggedSet)
    }

    /// The seconds to log when a set's timer is stopped: the time run so far
    /// on a countdown of `target` seconds, or the time `counted` by a
    /// stopwatch when there is no target. Never less than one second.
    static func elapsed(target: Int?, remaining: Int, counted: Int) -> Int {
        guard let target else { return max(1, counted) }
        return max(1, target - remaining)
    }

    /// What Log Time puts in the duration field before it logs the set: the
    /// stopwatch's whole seconds, never less than one, because `elapsed`
    /// never logs less than one.
    static func durationText(counted: Int) -> String {
        String(max(1, counted))
    }

    /// Whether the user typed a duration while the stopwatch ran. A typed time
    /// is logged in place of the stopwatch's; blank or whitespace is not typed.
    static func hasTypedDuration(_ text: String) -> Bool {
        !text.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
    }

    /// `elapsed` is the side just timed; `leftSideElapsed` the left side's time
    /// when this is a unilateral exercise's right side. Only a unilateral
    /// exercise times two sides: bilateral and left- or right-only exercises
    /// log one duration with every right-side field nil.
    static func outcome(for exercise: WorkoutExercise, isTimingLeftSide: Bool,
                        elapsed: Int, leftSideElapsed: Int) -> Outcome {
        guard exercise.logsEachSide else {
            return .log(LoggedSet(
                reps: nil, weight: nil, weightUnit: "lb",
                durationSeconds: elapsed,
                distance: nil, distanceUnit: nil,
                bandBrand: "", bandColor: "", rir: nil
            ))
        }
        if isTimingLeftSide { return .switchSides(leftElapsed: elapsed) }
        return .log(LoggedSet(
            reps: nil, weight: nil, weightUnit: "lb",
            durationSeconds: leftSideElapsed,
            distance: nil, distanceUnit: nil,
            bandBrand: "", bandColor: "", rir: nil,
            rirRight: nil,
            weightRight: 0,
            repsRight: 0,
            durationRight: elapsed,
            distanceRight: 0
        ))
    }
}
