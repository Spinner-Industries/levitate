import Foundation

enum WorkoutAdditionDecision: Equatable {
    case allowed
    case duplicate
    case limitReached
}

enum WorkoutAdditionPolicy {
    static func decision(existingWorkoutIDs: [String], candidateWorkoutID: String) -> WorkoutAdditionDecision {
        if existingWorkoutIDs.contains(candidateWorkoutID) { return .duplicate }
        if existingWorkoutIDs.count >= 4 { return .limitReached }
        return .allowed
    }
}

/// Each exercise's laterality, rest and group as the session started, so the
/// edits made during it can be saved to the workout on Finish. Saved with the
/// draft, so a resumed session still knows what changed (#2354).
struct WorkoutExerciseCorrectionBaseline: Codable, Equatable {
    private struct Value: Codable, Equatable {
        var laterality: Laterality
        var restDuration: Int?
        var supersetId: String?
        /// Nil in a draft saved before the group was recorded.
        var recordsGroup: Bool?
    }

    private var values: [String: Value] = [:]

    mutating func register(_ exercises: [WorkoutExercise]) {
        for exercise in exercises {
            values[exercise.id] = Value(laterality: exercise.laterality, restDuration: exercise.restDuration,
                                        supersetId: exercise.supersetId, recordsGroup: true)
        }
    }

    /// The group saved alongside a laterality or rest edit: the one the
    /// exercise started in, since a mid-session regroup is for the session
    /// only (#3282). An older draft's exercise keeps the session's.
    func savedSupersetId(for exercise: WorkoutExercise) -> String? {
        guard let value = values[exercise.id], value.recordsGroup == true else { return exercise.supersetId }
        return value.supersetId
    }

    /// Compares the whole value: left → unilateral leaves `isBilateral` unchanged.
    func lateralityChanged(for exercise: WorkoutExercise) -> Bool {
        values[exercise.id].map { $0.laterality != exercise.laterality } ?? false
    }

    func restDurationChanged(for exercise: WorkoutExercise) -> Bool {
        values[exercise.id].map { $0.restDuration != exercise.restDuration } ?? false
    }
}

/// Everything a workout session is started with, captured when it launches.
/// Presented with `fullScreenCover(item:)` so the session is built from these
/// values rather than from screen state the cover's content closure can read
/// stale — which started a "combined" session holding only the first workout.
struct WorkoutSessionLaunch: Identifiable {
    let id = UUID()
    let mode: String
    let workouts: [WorkoutDetail]
    let scheduledWorkoutIDsByWorkoutID: [String: String]

    private init(mode: String, workouts: [WorkoutDetail], scheduledWorkoutIDsByWorkoutID: [String: String]) {
        self.mode = mode
        self.workouts = workouts
        self.scheduledWorkoutIDsByWorkoutID = scheduledWorkoutIDsByWorkoutID
    }

    static func single(_ detail: WorkoutDetail, mode: String) -> WorkoutSessionLaunch {
        WorkoutSessionLaunch(mode: mode, workouts: [detail], scheduledWorkoutIDsByWorkoutID: [:])
    }

    /// A combined session always runs You Lead; nil unless there are at least two workouts.
    static func combined(
        _ details: [WorkoutDetail],
        scheduledWorkoutIDsByWorkoutID: [String: String] = [:]
    ) -> WorkoutSessionLaunch? {
        guard details.count > 1 else { return nil }
        return WorkoutSessionLaunch(
            mode: "youLead",
            workouts: details,
            scheduledWorkoutIDsByWorkoutID: scheduledWorkoutIDsByWorkoutID
        )
    }

    var isCombined: Bool { workouts.count > 1 }
    var primary: WorkoutDetail { workouts[0] }

    var workout: Workout {
        Workout(
            id: primary.id, name: primary.name, workoutType: primary.workoutType,
            defaultSessionMode: primary.defaultSessionMode,
            defaultRestDuration: primary.defaultRestDuration, setupDuration: primary.setupDuration,
            editPermission: primary.editPermission, notes: primary.notes, sportId: primary.sportId,
            sportName: primary.sportName, exerciseCount: primary.exerciseCount,
            rootId: primary.rootId, version: primary.version, createdAt: "", updatedAt: ""
        )
    }

    var sections: [WorkoutSection] { isCombined ? mergedWorkoutSections(workouts) : primary.sections }
    var exercises: [WorkoutExercise] { isCombined ? mergeWorkouts(workouts) : primary.exercises }
    var supersets: [Superset] { workouts.flatMap(\.supersets) }
}

func mergedWorkoutSections(_ workouts: [WorkoutDetail]) -> [WorkoutSection] {
    workouts
        .flatMap { mergeSections(for: $0) }
        .enumerated()
        .map {
            WorkoutSection(
                id: $0.element.id,
                name: $0.element.name,
                sortOrder: $0.offset,
                isOptional: $0.element.isOptional,
                sessionMode: $0.element.sessionMode
            )
        }
}

func mergeWorkouts(_ workouts: [WorkoutDetail]) -> [WorkoutExercise] {
    var merged: [WorkoutExercise] = []

    for workout in workouts {
        let sections = mergeSections(for: workout)

        for section in sections {
            let exercises = workout.exercises
                .filter { resolvedSectionID(for: $0, in: sections) == section.id }
                .sorted {
                    if $0.sortOrder != $1.sortOrder { return $0.sortOrder < $1.sortOrder }
                    return $0.id < $1.id
                }

            for exercise in exercises {
                merged.append(copy(
                    exercise,
                    section: section.name.lowercased(),
                    sectionID: section.id,
                    sortOrder: merged.count
                ))
            }
        }
    }

    return merged
}

private func mergeSections(for workout: WorkoutDetail) -> [WorkoutSection] {
    workout.sections.isEmpty ? [.freeFormMain] : WorkoutSection.ordered(workout.sections)
}

private func resolvedSectionID(
    for exercise: WorkoutExercise,
    in sections: [WorkoutSection]
) -> String? {
    if let sectionID = exercise.sectionId,
       sections.contains(where: { $0.id == sectionID }) {
        return sectionID
    }
    if !exercise.section.isEmpty,
       let matchingSection = sections.first(where: {
           $0.name.caseInsensitiveCompare(exercise.section) == .orderedSame
       }) {
        return matchingSection.id
    }
    return sections.first?.id
}

private func copy(
    _ exercise: WorkoutExercise,
    section: String,
    sectionID: String,
    sortOrder: Int
) -> WorkoutExercise {
    WorkoutExercise(
        id: exercise.id,
        workoutId: exercise.workoutId,
        movementId: exercise.movementId,
        movementName: exercise.movementName,
        exerciseName: exercise.exerciseName,
        exerciseType: exercise.exerciseType,
        section: section,
        sectionId: sectionID,
        sortOrder: sortOrder,
        suggestedSets: exercise.suggestedSets,
        suggestedReps: exercise.suggestedReps,
        resistanceType: exercise.resistanceType,
        weightType: exercise.weightType,
        laterality: exercise.laterality,
        suggestedDuration: exercise.suggestedDuration,
        suggestedDistance: exercise.suggestedDistance,
        distanceUnit: exercise.distanceUnit,
        restDuration: exercise.restDuration,
        interSideRestSec: exercise.interSideRestSec,
        notes: exercise.notes,
        supersetId: exercise.supersetId,
        isOptional: exercise.isOptional,
        movementNotes: exercise.movementNotes,
        videoURL: exercise.videoURL,
        hasPhoto: exercise.hasPhoto,
        movementInstructions: exercise.movementInstructions,
        exerciseCatalogId: exercise.exerciseCatalogId,
        sets: exercise.sets,
        alternatives: exercise.alternatives,
        interval: exercise.interval,
        cardio: exercise.cardio,
        slotKind: exercise.slotKind,
        familyId: exercise.familyId,
        muscleGroups: exercise.muscleGroups,
        defaultExerciseId: exercise.defaultExerciseId,
        excludedExerciseIds: exercise.excludedExerciseIds,
        options: exercise.options,
        selectedExerciseId: exercise.selectedExerciseId,
        pose: exercise.pose
    )
}
