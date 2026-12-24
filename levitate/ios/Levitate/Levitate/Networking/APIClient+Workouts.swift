import AuthKit
import Foundation

extension APIClient {
    func fetchMarketplaceWorkouts(sportId: String? = nil) async throws -> [Workout] {
        var path = "/workouts"
        if let sportId { path += "?sport_id=\(sportId)" }
        return try await get(path)
    }

    func fetchMarketplaceWorkoutDetail(id: String) async throws -> WorkoutDetail {
        try await get("/workouts/\(id)")
    }

    func fetchMyWorkouts() async throws -> [Workout] {
        try await get("/my-workouts")
    }

    func fetchWorkoutDetail(id: String) async throws -> WorkoutDetail {
        try await get("/my-workouts/\(id)")
    }

    func createWorkout(
        name: String,
        workoutType: String,
        defaultSessionMode: String,
        defaultRestDuration: Int,
        setupDuration: Int,
        notes: String?,
        sportId: String?
    ) async throws -> Workout {
        struct Body: Encodable {
            let name: String
            let workout_type: String
            let default_session_mode: String
            let default_rest_duration: Int
            let setup_duration: Int
            let notes: String?
            let sport_id: String?
        }
        return try await post("/my-workouts", body: Body(
            name: name,
            workout_type: workoutType,
            default_session_mode: defaultSessionMode,
            default_rest_duration: defaultRestDuration,
            setup_duration: setupDuration,
            notes: notes,
            sport_id: sportId
        ))
    }

    func updateWorkout(
        id: String,
        name: String,
        defaultSessionMode: String,
        defaultRestDuration: Int,
        setupDuration: Int,
        notes: String?,
        sportId: String?
    ) async throws -> Workout {
        struct Body: Encodable {
            let name: String
            let default_session_mode: String
            let default_rest_duration: Int
            let setup_duration: Int
            let notes: String?
            let sport_id: String?
        }
        return try await put("/my-workouts/\(id)", body: Body(
            name: name,
            default_session_mode: defaultSessionMode,
            default_rest_duration: defaultRestDuration,
            setup_duration: setupDuration,
            notes: notes,
            sport_id: sportId
        ))
    }

    func deleteWorkout(id: String) async throws {
        try await delete("/my-workouts/\(id)")
    }

    /// Archives one of the user's workouts, every version of it. A workout
    /// still planned is a 409 whose blockers `ArchiveBlocked.from` reads,
    /// unless `unschedule` removes those plans first.
    func archiveWorkout(id: String, unschedule: Bool = false) async throws -> Workout {
        try await post("/my-workouts/\(id)/archive\(unschedule ? "?unschedule=true" : "")")
    }

    func unarchiveWorkout(id: String) async throws -> Workout {
        try await post("/my-workouts/\(id)/unarchive")
    }

    /// The user's archived workouts, newest first.
    func fetchArchivedWorkouts() async throws -> [Workout] {
        try await get("/my-workouts?archived=only")
    }

    func createWorkoutSection(workoutId: String, name: String, isOptional: Bool = false) async throws -> WorkoutSection {
        struct Body: Encodable { let name: String; let is_optional: Bool }
        return try await post("/my-workouts/\(workoutId)/sections", body: Body(name: name, is_optional: isOptional))
    }

    /// `sessionMode` is always sent, nil as JSON null: the API leaves an
    /// omitted mode alone and clears it only on an explicit null.
    func updateWorkoutSection(workoutId: String, sectionId: String, name: String, isOptional: Bool = false,
                              sessionMode: String?) async throws -> WorkoutSection {
        struct Body: Encodable {
            let name: String
            let isOptional: Bool
            let sessionMode: String?

            enum CodingKeys: String, CodingKey {
                case name
                case isOptional = "is_optional"
                case sessionMode = "session_mode"
            }

            func encode(to encoder: Encoder) throws {
                var container = encoder.container(keyedBy: CodingKeys.self)
                try container.encode(name, forKey: .name)
                try container.encode(isOptional, forKey: .isOptional)
                try container.encode(sessionMode, forKey: .sessionMode)
            }
        }
        return try await put("/my-workouts/\(workoutId)/sections/\(sectionId)",
                             body: Body(name: name, isOptional: isOptional, sessionMode: sessionMode))
    }

    /// Deletes a section. One that still holds exercises is refused with a
    /// conflict unless `deletingContents` is set, which deletes them with it.
    func deleteWorkoutSection(workoutId: String, sectionId: String, deletingContents: Bool = false) async throws {
        try await delete("/my-workouts/\(workoutId)/sections/\(sectionId)\(deletingContents ? "?contents=delete" : "")")
    }

    func reorderWorkoutSections(workoutId: String, sectionIds: [String]) async throws -> [WorkoutSection] {
        struct Body: Encodable { let section_ids: [String] }
        return try await put("/my-workouts/\(workoutId)/sections/reorder",
                             body: Body(section_ids: sectionIds))
    }

    /// Clones any workout (marketplace or personal) into the user's My Routines.
    func cloneWorkout(id: String, fromMarketplace: Bool = false) async throws -> WorkoutDetail {
        struct Empty: Encodable {}
        let path = fromMarketplace ? "/workouts/\(id)/clone" : "/my-workouts/\(id)/clone"
        return try await post(path, body: Empty())
    }

    /// Turns adaptive changes on or off for a workout. Opting in a marketplace or
    /// coach workout needs `confirmDivergence`, and returns the user's own copy
    /// (created on first opt-in) rather than the trainer's workout.
    func setWorkoutAdaptive(id: String, enabled: Bool, confirmDivergence: Bool = false) async throws -> WorkoutDetail {
        struct Body: Encodable { let enabled: Bool; let confirm_divergence: Bool }
        return try await put("/my-workouts/\(id)/adaptive", body: Body(enabled: enabled, confirm_divergence: confirmDivergence))
    }

    /// Every version of a workout the user owns, newest first, with who made
    /// each one, why, and what changed from the version before.
    func fetchWorkoutVersions(workoutId: String) async throws -> [WorkoutVersion] {
        try await get("/my-workouts/\(workoutId)/versions")
    }

    /// The id of the newest version of the workout's lineage. The adaptive
    /// engine writes new versions when a session is logged, and edits aimed at a
    /// superseded version are refused with 409, so resolve before editing.
    func fetchLatestWorkoutVersionID(workoutId: String) async throws -> String {
        struct Latest: Decodable { let id: String }
        let latest: Latest = try await get("/my-workouts/\(workoutId)/latest")
        return latest.id
    }

    /// The newest version of `workoutId` when `error` is the 409 for an edit to
    /// a replaced version (see `WorkoutVersionResolver.replacement`), else nil.
    func replacedWorkoutVersion(of workoutId: String, after error: Error) async -> String? {
        await WorkoutVersionResolver.replacement(of: workoutId, after: error) {
            try await self.fetchLatestWorkoutVersionID(workoutId: $0)
        }
    }

    /// Makes an earlier version current again by appending a copy of it as a new version.
    func revertWorkout(workoutId: String, toVersion version: Int) async throws -> Workout {
        try await post("/my-workouts/\(workoutId)/versions/\(version)/revert")
    }

    func addExerciseToWorkout(
        workoutId: String,
        movementId: String?,
        movementName: String,
        exerciseName: String,
        exerciseType: String,
        section: String,
        sectionId: String? = nil,
        suggestedSets: Int?,
        suggestedReps: Int?,
        resistanceType: String?,
        weightType: String?,
        laterality: Laterality = .bilateral,
        suggestedDuration: Int?,
        suggestedDistance: Double?,
        distanceUnit: String?,
        restDuration: Int? = nil,
        interSideRestSec: Int? = nil,
        notes: String?,
        supersetId: String? = nil,
        photoData: Data? = nil,
        videoURL: String? = nil,
        isOptional: Bool = false
    ) async throws -> WorkoutExercise {
        struct Body: Encodable {
            let movement_id: String?
            let movement_name: String
            let exercise_name: String
            let exercise_type: String
            let section: String
            let section_id: String?
            let suggested_sets: Int?
            let suggested_reps: Int?
            let resistance_type: String?
            let weight_type: String?
            let laterality: Laterality
            let is_bilateral: Bool
            let suggested_duration: Int?
            let suggested_distance: Double?
            let distance_unit: String?
            let rest_duration: Int?
            let inter_side_rest_sec: Int?
            let notes: String?
            let superset_id: String?
            let photo: String?
            let video_url: String?
            let is_optional: Bool
        }
        return try await post("/my-workouts/\(workoutId)/exercises", body: Body(
            movement_id: movementId,
            movement_name: movementName,
            exercise_name: exerciseName,
            exercise_type: exerciseType,
            section: section,
            section_id: sectionId,
            suggested_sets: suggestedSets,
            suggested_reps: suggestedReps,
            resistance_type: resistanceType,
            weight_type: weightType,
            laterality: laterality,
            is_bilateral: laterality.isBilateral,
            suggested_duration: suggestedDuration,
            suggested_distance: suggestedDistance,
            distance_unit: distanceUnit,
            rest_duration: restDuration,
            inter_side_rest_sec: interSideRestSec,
            notes: notes,
            superset_id: supersetId,
            photo: photoData.map { $0.base64EncodedString() },
            video_url: videoURL,
            is_optional: isOptional
        ))
    }

    func updateWorkoutExercise(
        workoutId: String,
        exerciseId: String,
        movementId: String?,
        movementName: String,
        exerciseName: String,
        exerciseType: String,
        section: String,
        sectionId: String? = nil,
        suggestedSets: Int?,
        suggestedReps: Int?,
        resistanceType: String?,
        weightType: String?,
        laterality: Laterality = .bilateral,
        suggestedDuration: Int?,
        suggestedDistance: Double?,
        distanceUnit: String?,
        restDuration: Int? = nil,
        interSideRestSec: Int? = nil,
        notes: String?,
        supersetId: String? = nil,
        photoData: Data? = nil,
        clearPhoto: Bool = false,
        videoURL: String? = nil,
        isOptional: Bool = false,
        alternatives: [WorkoutExerciseAlternativeBody]? = nil
    ) async throws -> WorkoutExercise {
        struct Body: Encodable {
            let movement_id: String?
            let movement_name: String
            let exercise_name: String
            let exercise_type: String
            let section: String
            let section_id: String?
            let suggested_sets: Int?
            let suggested_reps: Int?
            let resistance_type: String?
            let weight_type: String?
            let laterality: Laterality
            let is_bilateral: Bool
            let suggested_duration: Int?
            let suggested_distance: Double?
            let distance_unit: String?
            let rest_duration: Int?
            let inter_side_rest_sec: Int?
            let notes: String?
            let superset_id: String?
            let photo: String?
            let video_url: String?
            let is_optional: Bool
            /// Replaces the whole list; nil (omitted) leaves it as it is.
            let alternatives: [WorkoutExerciseAlternativeBody]?
        }
        // photo field: nil = no change, "" = clear, base64 = new photo
        // New photo data takes priority over the clear flag (replace = delete + upload).
        let photoField: String?
        if let data = photoData { photoField = data.base64EncodedString() }
        else if clearPhoto { photoField = "" }
        else { photoField = nil }

        return try await put("/my-workouts/\(workoutId)/exercises/\(exerciseId)", body: Body(
            movement_id: movementId,
            movement_name: movementName,
            exercise_name: exerciseName,
            exercise_type: exerciseType,
            section: section,
            section_id: sectionId,
            suggested_sets: suggestedSets,
            suggested_reps: suggestedReps,
            resistance_type: resistanceType,
            weight_type: weightType,
            laterality: laterality,
            is_bilateral: laterality.isBilateral,
            suggested_duration: suggestedDuration,
            suggested_distance: suggestedDistance,
            distance_unit: distanceUnit,
            rest_duration: restDuration,
            inter_side_rest_sec: interSideRestSec,
            notes: notes,
            superset_id: supersetId,
            photo: photoField,
            video_url: videoURL,
            is_optional: isOptional,
            alternatives: alternatives
        ))
    }

    /// Shuffle: the next suggestion for a movement or body-area
    /// slot, leaving out every id in `exclude` until none are left.
    func suggestSlotExercise(exerciseId: String, exclude: [String]) async throws -> String? {
        struct Suggestion: Decodable {
            let selectedExerciseId: String?
            enum CodingKeys: String, CodingKey { case selectedExerciseId = "selected_exercise_id" }
        }
        let query = exclude.isEmpty ? "" : "?exclude=" + exclude.joined(separator: ",")
        let suggestion: Suggestion = try await get("/workout-exercises/\(exerciseId)/suggest" + query)
        return suggestion.selectedExerciseId
    }

    /// Adds a movement slot ("Any <movement>") with its sets and loads.
    func addMovementSlot(workoutId: String, body: MovementSlotBody) async throws -> WorkoutExercise {
        try await post("/my-workouts/\(workoutId)/exercises", body: body)
    }

    /// Replaces a movement slot's fields, sets, loads and hidden exercises.
    func updateMovementSlot(workoutId: String, exerciseId: String, body: MovementSlotBody) async throws -> WorkoutExercise {
        try await put("/my-workouts/\(workoutId)/exercises/\(exerciseId)", body: body)
    }

    func deleteWorkoutExercise(workoutId: String, exerciseId: String) async throws {
        try await delete("/my-workouts/\(workoutId)/exercises/\(exerciseId)")
    }

    /// Replaces all per-set prescription rows for a workout exercise.
    /// Passing an empty array clears the prescription.
    func setExerciseSets(workoutId: String, exerciseId: String, sets: [WorkoutExerciseSetBody]) async throws -> [WorkoutExerciseSet] {
        struct Body: Encodable {
            let sets: [WorkoutExerciseSetBody]
        }
        return try await put(
            "/my-workouts/\(workoutId)/exercises/\(exerciseId)/sets",
            body: Body(sets: sets)
        )
    }

    /// Replaces all alternative movements for a workout exercise.
    /// Passing an empty array clears the alternatives.
    func setExerciseAlternatives(workoutId: String, exerciseId: String, alternatives: [WorkoutExerciseAlternativeBody]) async throws -> [WorkoutExerciseAlternative] {
        struct Body: Encodable {
            let alternatives: [WorkoutExerciseAlternativeBody]
        }
        return try await put(
            "/my-workouts/\(workoutId)/exercises/\(exerciseId)/alternatives",
            body: Body(alternatives: alternatives)
        )
    }

    /// Sets (or replaces) the interval prescription for a workout exercise.
    func setExerciseInterval(workoutId: String, exerciseId: String, body: WorkoutExerciseIntervalBody) async throws -> WorkoutExerciseInterval {
        try await put(
            "/my-workouts/\(workoutId)/exercises/\(exerciseId)/interval",
            body: body
        )
    }

    /// Sets (or replaces) the cardio-of-choice prescription for a workout exercise.
    func setExerciseCardio(workoutId: String, exerciseId: String, body: WorkoutExerciseCardioBody) async throws -> WorkoutExerciseCardio {
        try await put(
            "/my-workouts/\(workoutId)/exercises/\(exerciseId)/cardio",
            body: body
        )
    }

    func reorderExercises(workoutId: String, exerciseIds: [String]) async throws -> [WorkoutExercise] {
        struct Body: Encodable { let exercise_ids: [String] }
        return try await put("/my-workouts/\(workoutId)/exercises/reorder",
                             body: Body(exercise_ids: exerciseIds))
    }

    func createSuperset(
        workoutId: String,
        name: String,
        section: String,
        sectionId: String? = nil,
        groupKind: SupersetGroupKind = .superset,
        rounds: Int = 1,
        isOptional: Bool = false,
        restBetweenExercisesSec: Int = 0,
        restAfterRoundSec: Int = 0,
        setupSec: Int = 0
    ) async throws -> Superset {
        struct Body: Encodable {
            let name: String
            let section: String
            let section_id: String?
            let group_kind: SupersetGroupKind
            let rounds: Int
            let is_optional: Bool
            let rest_between_exercises_sec: Int
            let rest_after_round_sec: Int
            let setup_sec: Int
        }
        return try await post("/my-workouts/\(workoutId)/supersets", body: Body(
            name: name,
            section: section,
            section_id: sectionId,
            group_kind: groupKind,
            rounds: rounds,
            is_optional: isOptional,
            rest_between_exercises_sec: restBetweenExercisesSec,
            rest_after_round_sec: restAfterRoundSec,
            setup_sec: setupSec
        ))
    }

    func deleteSuperset(workoutId: String, supersetId: String) async throws {
        try await delete("/my-workouts/\(workoutId)/supersets/\(supersetId)")
    }

    /// Updates name, rounds, isOptional, and rest timer values for a superset.
    func updateSuperset(
        workoutId: String,
        supersetId: String,
        name: String,
        section: String,
        sectionId: String?,
        groupKind: SupersetGroupKind = .superset,
        rounds: Int,
        isOptional: Bool,
        restBetweenExercisesSec: Int,
        restAfterRoundSec: Int,
        setupSec: Int,
        sideOrder: SupersetSideOrder? = nil
    ) async throws -> Superset {
        struct Body: Encodable {
            let name: String
            let section: String
            let section_id: String?
            let group_kind: SupersetGroupKind
            let rounds: Int
            let is_optional: Bool
            let rest_between_exercises_sec: Int
            let rest_after_round_sec: Int
            let setup_sec: Int
            /// Left out when nil, so the stored order is kept.
            let side_order: SupersetSideOrder?
        }
        return try await put(
            "/my-workouts/\(workoutId)/supersets/\(supersetId)",
            body: Body(
                name: name,
                section: section,
                section_id: sectionId,
                group_kind: groupKind,
                rounds: rounds,
                is_optional: isOptional,
                rest_between_exercises_sec: restBetweenExercisesSec,
                rest_after_round_sec: restAfterRoundSec,
                setup_sec: setupSec,
                side_order: sideOrder
            )
        )
    }

    /// Creates a superset and assigns the given exercises to it in a single server-side
    /// transaction. Returns the full updated WorkoutDetail.
    func createSupersetWithExercises(
        workoutId: String,
        name: String,
        section: String,
        sectionId: String? = nil,
        groupKind: SupersetGroupKind = .superset,
        rounds: Int = 1,
        isOptional: Bool = false,
        restBetweenExercisesSec: Int = 0,
        restAfterRoundSec: Int = 0,
        setupSec: Int = 0,
        exerciseIds: [String]
    ) async throws -> WorkoutDetail {
        struct Body: Encodable {
            let name: String
            let section: String
            let section_id: String?
            let group_kind: SupersetGroupKind
            let rounds: Int
            let is_optional: Bool
            let rest_between_exercises_sec: Int
            let rest_after_round_sec: Int
            let setup_sec: Int
            let exercise_ids: [String]
        }
        return try await post(
            "/my-workouts/\(workoutId)/supersets/with-exercises",
            body: Body(
                name: name,
                section: section,
                section_id: sectionId,
                group_kind: groupKind,
                rounds: rounds,
                is_optional: isOptional,
                rest_between_exercises_sec: restBetweenExercisesSec,
                rest_after_round_sec: restAfterRoundSec,
                setup_sec: setupSec,
                exercise_ids: exerciseIds
            )
        )
    }

    /// Assigns an existing workout exercise to a superset, or removes it by passing nil.
    /// Preserves all other exercise fields unchanged.
    func assignExerciseToSuperset(workoutId: String, exercise: WorkoutExercise, supersetId: String?) async throws -> WorkoutExercise {
        try await updateWorkoutExercise(
            workoutId: workoutId,
            exerciseId: exercise.id,
            movementId: exercise.movementId,
            movementName: exercise.movementName,
            exerciseName: exercise.exerciseName,
            exerciseType: exercise.exerciseType,
            section: exercise.section ?? "main",
            sectionId: exercise.sectionId,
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
            supersetId: supersetId,
            videoURL: exercise.videoURL,
            isOptional: exercise.isOptional
        )
    }

    /// Prepends the built-in Rotator Cuff Warm-Up template (External Rotation × 15,
    /// Internal Rotation × 15, Scapular Wall Slide × 12, Bird Dog × 10) to the start
    /// of the workout's warmup section. Returns the full updated WorkoutDetail.
    func prependRotatorCuffWarmup(workoutId: String) async throws -> WorkoutDetail {
        struct Empty: Encodable {}
        return try await post("/my-workouts/\(workoutId)/prepend-warmup-template", body: Empty())
    }

    // ── Professional workout library ─────────────────────────────────────────

    /// Returns all professional workouts in the user's library (trainer-assigned or added from marketplace).
    func fetchMyProfessionalWorkouts() async throws -> [Workout] {
        try await get("/my-professional-workouts")
    }

    /// Adds a professional workout to the user's library. Returns the added workout.
    func addToWorkoutLibrary(workoutId: String) async throws -> Workout {
        struct Body: Encodable { let workout_id: String }
        return try await post("/my-professional-workouts", body: Body(workout_id: workoutId))
    }

    /// Removes a workout from the user's library.
    func removeFromWorkoutLibrary(workoutId: String) async throws {
        try await delete("/my-professional-workouts/\(workoutId)")
    }
}
