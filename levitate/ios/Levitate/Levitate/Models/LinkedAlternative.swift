import Foundation

// Linked alternatives (#156): an alternative that names the exercise it is,
// so switching to it brings that exercise's equipment, sides, form cues,
// video and pose. An unlinked one keeps the original's equipment (#154).

extension WorkoutExercise {
    /// The alternative switched to by `name`, when it links an exercise.
    func linkedAlternative(named name: String?) -> WorkoutExerciseAlternative? {
        guard let name else { return nil }
        return alternatives?.first { $0.movementName == name && $0.exercise != nil }
    }

    /// This exercise running as its linked `alternative`: that exercise's name,
    /// equipment, sides, form cues, video and pose. The id, movement and
    /// alternatives stay the original's, so sets log against it and the
    /// trainee can switch back. The planned reps stay; the planned weight is
    /// for the original lift, so it is left out. An unlinked alternative
    /// returns the exercise as is.
    func resolvingAlternative(_ alternative: WorkoutExerciseAlternative) -> WorkoutExercise {
        guard let linked = alternative.exercise else { return self }
        let option = linked.option
        let resolvedSets = sets?.map { set in
            WorkoutExerciseSet(
                id: set.id, workoutExerciseId: set.workoutExerciseId, setIndex: set.setIndex, setType: set.setType,
                repsLo: set.repsLo, repsHi: set.repsHi, durationSec: set.durationSec, tempo: set.tempo,
                targetRirLo: set.targetRirLo, targetRirHi: set.targetRirHi,
                targetWeight: nil, targetWeightUnit: nil,
                weightHint: set.weightHint, restAfterSec: set.restAfterSec, notes: set.notes, loads: set.loads
            )
        }
        return WorkoutExercise(
            id: id, workoutId: workoutId, movementId: movementId, movementName: movementName,
            exerciseName: alternative.movementName, exerciseType: exerciseType, section: section, sectionId: sectionId,
            sortOrder: sortOrder, suggestedSets: suggestedSets, suggestedReps: suggestedReps,
            resistanceType: option.resistanceType, weightType: option.weightType, laterality: option.laterality,
            suggestedDuration: suggestedDuration, suggestedDistance: suggestedDistance, distanceUnit: distanceUnit,
            restDuration: restDuration, interSideRestSec: interSideRestSec, notes: notes, supersetId: supersetId,
            isOptional: isOptional, movementNotes: linked.movementNotes, videoURL: linked.videoURL, hasPhoto: false,
            movementInstructions: linked.movementInstructions, exerciseCatalogId: option.exerciseId,
            sets: resolvedSets, alternatives: alternatives, interval: interval, cardio: cardio,
            slotKind: slotKind, familyId: familyId, muscleGroups: muscleGroups,
            defaultExerciseId: defaultExerciseId, excludedExerciseIds: excludedExerciseIds,
            options: options, selectedExerciseId: selectedExerciseId, pose: option.pose
        )
    }

    /// This exercise as switched to `name`: the linked alternative's exercise,
    /// else as planned (an unlinked alternative, or none).
    func switched(to name: String?) -> WorkoutExercise {
        linkedAlternative(named: name).map(resolvingAlternative) ?? self
    }

    /// The card's title when switched to `name` (#197): a linked alternative's
    /// exercise with its equipment, e.g. "Bench Press (Dumbbell)"; an unlinked
    /// one as it was saved; none, this exercise's own.
    func title(switchedTo name: String?) -> String {
        guard let name else { return displayName }
        return linkedAlternative(named: name)?.displayName ?? name
    }

    /// One entry of the card's Switch exercise menu.
    struct SwitchOption: Hashable {
        let title: String
        /// What the card switches to; nil for the exercise as planned.
        let name: String?
    }

    /// The Switch exercise menu: the exercise as planned, then each
    /// alternative by its title. Barbell and dumbbell versions share a name,
    /// so an entry is told from the planned one by `name`, not its title.
    func switchOptions(plannedTitle: String) -> [SwitchOption] {
        [SwitchOption(title: plannedTitle, name: nil)]
            + (alternatives ?? []).sorted { $0.sortOrder < $1.sortOrder }.map {
                SwitchOption(title: title(switchedTo: $0.movementName), name: $0.movementName)
            }
    }
}
