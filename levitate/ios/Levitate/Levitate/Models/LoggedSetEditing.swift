import Foundation

/// Editing a set already in the session log (#2347). The editor works on the
/// same `ExerciseInput` the logging row uses, so an edited set is parsed exactly
/// as a freshly logged one.
enum LoggedSetEditing {
    /// The set's values as editor inputs.
    static func input(for set: LoggedSet) -> ExerciseInput {
        var input = ExerciseInput(
            weightText: set.weight.map(SetQuickFill.format) ?? "",
            repsText: set.reps.map(String.init) ?? "",
            weightUnit: set.weightUnit,
            durationText: set.durationSeconds.map(String.init) ?? "",
            distanceText: set.distance.map(SetQuickFill.format) ?? "",
            bandBrand: set.bandBrand,
            bandColor: set.bandColor,
            rir: set.rir
        )
        input.rirRight = set.rirRight
        // A unilateral set logs an unentered side as 0; it opens empty, as it was.
        input.weightRightText = set.weightRight.flatMap { $0 == 0 ? nil : SetQuickFill.format($0) } ?? ""
        input.repsRightText = set.repsRight.flatMap { $0 == 0 ? nil : String($0) } ?? ""
        input.durationRightText = set.durationRight.flatMap { $0 == 0 ? nil : String($0) } ?? ""
        input.distanceRightText = set.distanceRight.flatMap { $0 == 0 ? nil : SetQuickFill.format($0) } ?? ""
        return input
    }

    /// `original` with the edited values. It keeps its id, so its place in the
    /// log, and what was snapshotted when it was logged (target, working flag,
    /// set type, chosen exercise). A termination reason the app recorded on its
    /// own follows the new reps; one the user picked stays.
    static func applying(_ input: ExerciseInput, to original: LoggedSet,
                         exerciseType: String, laterality: Laterality) -> LoggedSet {
        let values = input.loggedSet(for: exerciseType, laterality: laterality,
                                     weightUnit: input.weightUnit, distanceUnit: original.distanceUnit)
        var edited = original
        edited.reps = values.reps
        edited.weight = values.weight
        edited.weightUnit = values.weightUnit
        edited.durationSeconds = values.durationSeconds
        edited.distance = values.distance
        edited.bandBrand = values.bandBrand
        edited.bandColor = values.bandColor
        edited.rir = values.rir
        edited.rirRight = values.rirRight
        edited.weightRight = values.weightRight
        edited.repsRight = values.repsRight
        edited.durationRight = values.durationRight
        edited.distanceRight = values.distanceRight
        if original.isWorking, original.terminationReason == original.repOutcome.automaticReason {
            edited.terminationReason = edited.repOutcome.automaticReason
        }
        return edited
    }

    /// `sets` with the set sharing `edited`'s id swapped for it, in place.
    static func replacing(_ edited: LoggedSet, in sets: [LoggedSet]) -> [LoggedSet] {
        sets.map { $0.id == edited.id ? edited : $0 }
    }
}
