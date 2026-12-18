import Foundation

/// The side of a unilateral exercise a You Lead timer is running for.
enum TimedSide: Equatable {
    case left, right

    var label: String { self == .left ? "L" : "R" }
}

/// A unilateral timed set in You Lead mode, timed one side at a time.
///
/// Each side has its own timer. Timing a side fills that side's duration;
/// once both sides have been timed the set is logged with each side's own
/// seconds. The sides can be timed in either order, and a side timed twice
/// keeps its latest time.
struct SideTimedSet: Equatable {
    var left: Int?
    var right: Int?

    /// Records `seconds` for `side`. Returns the set to log once both sides
    /// have a time, or nil while one is still to be timed.
    mutating func record(_ seconds: Int, for side: TimedSide, input: ExerciseInput) -> LoggedSet? {
        switch side {
        case .left: left = seconds
        case .right: right = seconds
        }
        guard let left, let right else { return nil }
        return LoggedSet(
            reps: nil, weight: nil, weightUnit: "lb",
            durationSeconds: left,
            distance: nil, distanceUnit: nil,
            bandBrand: input.bandBrand, bandColor: input.bandColor,
            rir: input.rir,
            rirRight: input.rirRight,
            weightRight: 0,
            repsRight: 0,
            durationRight: right,
            distanceRight: 0
        )
    }
}

extension ExerciseInput {
    /// The seconds a You Lead timer counts down from: the number in the field
    /// beside the timer (the R row for the right side, the L or only row
    /// otherwise), or the exercise's target when that field holds no positive
    /// number. Nil when the exercise has no target, so its timer counts up.
    /// A length the user typed carries over to later sets, as does one that
    /// ran to time; a countdown stopped short does not (`recordTimedSide`).
    func countdownSeconds(for exercise: WorkoutExercise, side: TimedSide?) -> Int? {
        guard let target = exercise.timedTarget else { return nil }
        let text = side == .right ? durationRightText : durationText
        guard let typed = Int(text.trimmingCharacters(in: .whitespaces)), typed > 0 else { return target }
        return typed
    }

    /// Fills `side`'s field with the seconds just timed, so its row shows
    /// them. A countdown stopped short leaves the field as it was: the field
    /// sets the next countdown's length, and a short side is not one the user
    /// chose. Its seconds are still logged through `SideTimedSet`.
    mutating func recordTimedSide(_ side: TimedSide, seconds: Int, endedEarly: Bool, for exercise: WorkoutExercise) {
        if endedEarly, exercise.timedTarget != nil { return }
        switch side {
        case .left: durationText = String(seconds)
        case .right: durationRightText = String(seconds)
        }
    }
}
