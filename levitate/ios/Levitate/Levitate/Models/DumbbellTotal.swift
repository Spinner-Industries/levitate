import Foundation

/// Lifts done with two dumbbells (#155): those whose pose holds `dumbbells`.
/// The card logs one total by default, and a set logged each side at the same
/// reps is the same set as its total — 40 and 40 counts as 80, records
/// included — mirroring the server's `E1RMSet.Joined`.
enum DumbbellTotal {
    /// The one set two sides make: the weights added, at the reps both sides
    /// did, with the RIR of the side nearer failure. Nil when the sides don't
    /// both carry a weight, or did different reps, which keep their own figures.
    static func joined(weight: Double?, reps: Int?, rir: Int?,
                       weightRight: Double?, repsRight: Int?, rirRight: Int?) -> (weight: Double, rir: Int?)? {
        guard let weight, let weightRight, let reps, reps == repsRight else { return nil }
        let rirs = [rir, rirRight].compactMap { $0 }
        return (weight + weightRight, rirs.min())
    }
}

extension WorkoutExercise {
    /// Done with two dumbbells, by its pose: a slot's chosen exercise's when
    /// one is picked, as the server reads a set's `chosen_exercise_id` first,
    /// else its own. A lift with no pose, or one holding a single dumbbell, isn't.
    var usesTwoDumbbells: Bool {
        let chosen = chosenExerciseId.flatMap { id in options?.first { $0.exerciseId == id } }
        return (chosen.map(\.pose) ?? pose)?.load == .dumbbells
    }

    /// The card shows one weight, the pair's total: two dumbbells with both
    /// sides logged together.
    var showsDumbbellTotal: Bool { usesTwoDumbbells && laterality == .bilateral }

    /// `set` as the card reads it: a pair's total when the card shows one, so
    /// Last time, the target and the inputs it seeds all hold the total.
    func shown(_ set: SetLog) -> SetLog {
        showsDumbbellTotal ? set.joiningDumbbells() : set
    }
}

extension SetLog {
    /// This set as one set at its total, when its sides join; else as it is.
    func joiningDumbbells() -> SetLog {
        guard let total = DumbbellTotal.joined(weight: weight, reps: reps, rir: rir,
                                               weightRight: weightRight, repsRight: repsRight, rirRight: rirRight)
        else { return self }
        var set = self
        set.weight = total.weight
        set.rir = total.rir
        set.weightRight = nil
        set.repsRight = nil
        set.rirRight = nil
        return set
    }
}

extension LoggedSet {
    /// This set as one set at its total, when its sides join; else as it is.
    func joiningDumbbells() -> LoggedSet {
        guard let total = DumbbellTotal.joined(weight: weight, reps: reps, rir: rir,
                                               weightRight: weightRight, repsRight: repsRight, rirRight: rirRight)
        else { return self }
        var set = self
        set.weight = total.weight
        set.rir = total.rir
        set.weightRight = nil
        set.repsRight = nil
        set.rirRight = nil
        return set
    }
}
