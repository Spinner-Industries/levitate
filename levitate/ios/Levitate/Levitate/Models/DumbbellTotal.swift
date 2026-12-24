import Foundation

/// Lifts done with two dumbbells (#155): every dumbbell exercise but the few
/// that use one, by name or by a pose whose load is `single`.
/// The card logs one total by default, and a set logged each side at the same
/// reps is the same set as its total — 40 and 40 counts as 80, records
/// included — mirroring the server's `E1RMSet.Joined`.
enum DumbbellTotal {
    /// Each starts a word of an exercise's name, as `words` writes it. The
    /// server keeps the same lists (`singleDumbbellNames` and `legByLegNames`
    /// in `workout_logs.go`), and a Go test compares them.
    static let singleDumbbellNames = [
        "single arm", "one arm", "single dumbbell", "one dumbbell", "goblet", "suitcase", "waiter",
        "concentration curl", "wrist curl", "pronation", "supination", "side lying", "side bend",
        "windmill", "chainsaw row", "bird dog", "overhead tricep", "overhead extension", "pullover",
        "pull over", "sumo", "hip thrust", "single leg glute bridge", "pull up", "pullup", "chin up",
        "chinup", "dip", "russian twist", "turkish get up"
    ]

    /// Lifts whose two logged sides are two legs, each its own set, rather
    /// than the two dumbbells of one set. They never join.
    static let legByLegNames = [
        "lunge", "split squat", "step up", "single leg", "one leg", "kickstand"
    ]

    static func names(_ list: [String], match name: String) -> Bool {
        let spaced = words(name)
        return list.contains { spaced.contains(" " + $0) }
    }

    /// `name` lowercased with a space before every word and nothing else
    /// between them: "Single-Arm Row" is " single arm row".
    private static func words(_ name: String) -> String {
        name.lowercased()
            .split { !($0.isASCII && ($0.isLetter || $0.isNumber)) }
            .map { " " + $0 }
            .joined()
    }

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
    /// A dumbbell in each hand: every dumbbell exercise but one named in
    /// `singleDumbbellNames` or whose pose holds a single one. A slot reads its
    /// chosen exercise when one is picked, as the server reads a set's
    /// `chosen_exercise_id` first.
    var usesTwoDumbbells: Bool {
        let chosen = chosenExerciseId.flatMap { id in options?.first { $0.exerciseId == id } }
        guard (chosen.map(\.weightType) ?? weightType) == "dumbbell",
              (chosen.map(\.pose) ?? pose)?.load != .single else { return false }
        return !DumbbellTotal.names(DumbbellTotal.singleDumbbellNames, match: chosen?.name ?? exerciseName)
    }

    /// A set logged each side is one set at its total: the sides are the two
    /// dumbbells, not two legs trained in turn.
    var joinsSides: Bool {
        let chosen = chosenExerciseId.flatMap { id in options?.first { $0.exerciseId == id } }
        return usesTwoDumbbells
            && !DumbbellTotal.names(DumbbellTotal.legByLegNames, match: chosen?.name ?? exerciseName)
    }

    /// The card shows one weight, the pair's total: two dumbbells with both
    /// sides logged together.
    var showsDumbbellTotal: Bool { usesTwoDumbbells && laterality == .bilateral }

    /// `set` as the card reads it: a pair's total when the card shows one, so
    /// Last time, the target and the inputs it seeds all hold the total.
    func shown(_ set: SetLog) -> SetLog {
        showsDumbbellTotal && joinsSides ? set.joiningDumbbells() : set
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
