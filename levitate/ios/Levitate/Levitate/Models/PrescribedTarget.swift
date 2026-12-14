import Foundation

/// The prescription shown for a set at the moment it was logged (ADR 031 Task 5).
/// Snapshotted onto the set log rather than joined back later, because editing a
/// workout creates a new version and a join would rewrite history.
struct PrescribedTarget: Equatable, Codable {
    /// In the logged set's weight unit.
    var weight: Double?
    var repsLo: Int?
    var repsHi: Int?
    var rirLo: Int?
    var rirHi: Int?

    /// The target for the 0-based `setIndex`-th set of `exercise`, or nil when nothing
    /// numeric was prescribed for it. Mirrors what the logging views display: the
    /// per-set row at that index when the exercise has a per-set prescription (no
    /// row means an extra set past the plan), otherwise `suggestedReps` for each of
    /// the suggested sets. A single value is both bounds; AMRAP rows have no rep
    /// target. Free-form exercises (no workout) never carry a target.
    static func resolve(for exercise: WorkoutExercise, setIndex: Int, weightUnit: String) -> PrescribedTarget? {
        guard !exercise.workoutId.isEmpty else { return nil }
        var target = PrescribedTarget()
        if let rows = exercise.sets, !rows.isEmpty {
            guard rows.indices.contains(setIndex) else { return nil }
            let row = rows[setIndex]
            if row.setType != "amrap" && row.setType != "max_unbroken" {
                target.repsLo = row.repsLo ?? row.repsHi
                target.repsHi = row.repsHi ?? row.repsLo
            }
            target.rirLo = row.targetRirLo ?? row.targetRirHi
            target.rirHi = row.targetRirHi ?? row.targetRirLo
            target.weight = row.targetWeight.map {
                convert($0, from: row.targetWeightUnit ?? "lb", to: weightUnit)
            }
        } else {
            guard ["set", "interval"].contains(exercise.exerciseType),
                  setIndex < (exercise.suggestedSets ?? Int.max) else { return nil }
            target.repsLo = exercise.suggestedReps
            target.repsHi = exercise.suggestedReps
        }
        return target == PrescribedTarget() ? nil : target
    }

    static func convert(_ weight: Double, from: String, to: String) -> Double {
        let from = from.lowercased(), to = to.lowercased()
        guard from != to else { return weight }
        let kgPerLb = 0.45359237
        let converted = from == "lb" ? weight * kgPerLb : weight / kgPerLb
        return (converted * 100).rounded() / 100
    }
}
