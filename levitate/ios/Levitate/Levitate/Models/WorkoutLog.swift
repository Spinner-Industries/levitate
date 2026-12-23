import Foundation

// Used as the create-response type (minimal fields)
struct WorkoutLog: Identifiable, Codable {
    let id: String
    let workoutID: String?
    let scheduledWorkoutID: String?
    let gymId: String?
    let date: String
    let durationSeconds: Int
    let sessionMode: String
    let notes: String?
    let createdAt: String
    /// The whole-session effort rating, and the load the API derives from it;
    /// both nil when the rating was skipped.
    var sessionRPE: Int? = nil
    var sessionLoad: Double? = nil
    /// The workout's newest version once the log is saved. The adaptive engine
    /// may write new versions while logging, so later edits must target this id.
    var latestWorkoutID: String? = nil
    /// Badge tiers this log newly earned (ADR 052); nil from a server that
    /// predates badges.
    var badgesEarned: [EarnedBadge]? = nil
    /// The together session the log was saved from (ADR 063, #2678).
    var togetherSessionID: String? = nil

    enum CodingKeys: String, CodingKey {
        case id
        case workoutID          = "workout_id"
        case scheduledWorkoutID = "scheduled_workout_id"
        case gymId              = "gym_id"
        case date
        case durationSeconds    = "duration_seconds"
        case sessionMode        = "session_mode"
        case notes
        case createdAt          = "created_at"
        case sessionRPE         = "session_rpe"
        case sessionLoad        = "session_load"
        case latestWorkoutID    = "latest_workout_id"
        case badgesEarned       = "badges_earned"
        case togetherSessionID  = "together_session_id"
    }
}

struct WorkoutLogSummary: Identifiable, Codable {
    let id: String
    let workoutID: String?
    let workoutName: String
    let date: String        // ISO8601 string — use parsedDate for display
    let durationSeconds: Int
    let sessionMode: String
    let notes: String?
    let setCount: Int
    /// Weight × reps over every set, each converted from its own unit; nil from
    /// an older server (#2355).
    var totalVolumeLb: Double? = nil
    var totalVolumeKg: Double? = nil
    let createdAt: String

    enum CodingKeys: String, CodingKey {
        case id
        case workoutID = "workout_id"
        case workoutName = "workout_name"
        case date
        case durationSeconds = "duration_seconds"
        case sessionMode = "session_mode"
        case notes
        case setCount = "set_count"
        case totalVolumeLb = "total_volume_lb"
        case totalVolumeKg = "total_volume_kg"
        case createdAt = "created_at"
    }

    var parsedDate: Date? { ServerDate.parse(date) }
}

struct SetLog: Identifiable, Codable {
    let id: String
    let exerciseID: String?
    let historyKey: String?
    let movementName: String
    let setNumber: Int
    let weight: Double?
    let weightUnit: String
    let reps: Int?
    let durationSeconds: Int?
    let distance: Double?
    let distanceUnit: String?
    let bandBrand: String?
    let bandColor: String?
    let rir: Int?
    let rirRight: Int?
    let weightRight: Double?
    let repsRight: Int?
    let durationRight: Int?
    let distanceRight: Double?
    /// The name picked for the workout ("Air Squat"); the detail endpoint sends it,
    /// other set-log endpoints don't. Falls back to `movementName` for display.
    var exerciseName: String? = nil
    /// The exercise picked for a slot and its equipment (ADRs 039, 040); nil
    /// for any other set.
    var chosenExerciseID: String? = nil
    var equipmentType: String? = nil
    /// The workout exercise's laterality; the log detail endpoint sends it,
    /// nil for a free-form set. Kept raw so an unknown value doesn't fail the log.
    var laterality: String? = nil

    /// "(L)" or "(R)" for a set of a left- or right-only exercise.
    var sideTag: String? {
        laterality.flatMap(Laterality.init(rawValue:))?.sideTag
    }

    /// The name, with the equipment it was done on when the name doesn't say,
    /// so a family slot's versions ("Deadlift") show under their own
    /// equipment: "Deadlift (Barbell)".
    var displayName: String {
        let name = exerciseName.flatMap { $0.isEmpty ? nil : $0 } ?? movementName
        guard let equipmentType, !equipmentType.isEmpty else { return name }
        return ExerciseNaming.displayName(name, resistanceType: "weight", weightType: equipmentType)
    }

    var isUnilateral: Bool {
        weightRight.map { $0 != 0 } ?? false
            || (repsRight.map { $0 != 0 } ?? false)
            || (durationRight.map { $0 != 0 } ?? false)
            || (distanceRight.map { $0 != 0 } ?? false)
    }

    var hasRecordedRightSide: Bool {
        weightRight != nil || repsRight != nil || durationRight != nil
            || distanceRight != nil || rirRight != nil
    }

    enum CodingKeys: String, CodingKey {
        case id
        case exerciseID = "exercise_id"
        case historyKey = "history_key"
        case movementName = "movement_name"
        case setNumber = "set_number"
        case weight
        case weightUnit = "weight_unit"
        case reps
        case durationSeconds = "duration_seconds"
        case distance
        case distanceUnit = "distance_unit"
        case bandBrand = "band_brand"
        case bandColor = "band_color"
        case rir
        case rirRight = "rir_right"
        case weightRight = "weight_right"
        case repsRight = "reps_right"
        case durationRight = "duration_seconds_right"
        case distanceRight = "distance_right"
        case exerciseName = "exercise_name"
        case chosenExerciseID = "chosen_exercise_id"
        case equipmentType = "equipment_type"
        case laterality
    }
}

struct ExerciseNote: Identifiable, Codable {
    let id: String
    let exerciseID: String?
    let movementName: String
    let notes: String

    enum CodingKeys: String, CodingKey {
        case id
        case exerciseID = "exercise_id"
        case movementName = "movement_name"
        case notes
    }
}

struct ExerciseNoteInput: Encodable {
    let exerciseID: String
    let movementName: String
    let notes: String

    enum CodingKeys: String, CodingKey {
        case exerciseID = "exercise_id"
        case movementName = "movement_name"
        case notes
    }
}

struct WorkoutLogDetail: Identifiable, Codable {
    let id: String
    let workoutID: String?
    let workoutName: String
    let date: String        // ISO8601 string — use parsedDate for display
    let durationSeconds: Int
    let sessionMode: String
    let notes: String?
    let sets: [SetLog]
    let exerciseNotes: [ExerciseNote]
    let createdAt: String
    /// Nil when the session was not rated; the load is derived by the API.
    var sessionRPE: Int? = nil
    var sessionLoad: Double? = nil
    /// The pre-session readiness check-in; each nil when skipped or turned off.
    var readinessSleep: Int? = nil
    var readinessSoreness: Int? = nil
    var readinessEnergy: Int? = nil
    /// The gym the session was logged at; nil when none was picked.
    var gymID: String? = nil
    var gymName: String? = nil

    enum CodingKeys: String, CodingKey {
        case id
        case workoutID = "workout_id"
        case workoutName = "workout_name"
        case date
        case durationSeconds = "duration_seconds"
        case sessionMode = "session_mode"
        case notes
        case sets
        case exerciseNotes = "exercise_notes"
        case createdAt = "created_at"
        case sessionRPE = "session_rpe"
        case sessionLoad = "session_load"
        case readinessSleep = "readiness_sleep"
        case readinessSoreness = "readiness_soreness"
        case readinessEnergy = "readiness_energy"
        case gymID = "gym_id"
        case gymName = "gym_name"
    }

    var parsedDate: Date? { ServerDate.parse(date) }

    var readiness: ReadinessCheckIn {
        ReadinessCheckIn(sleep: readinessSleep, soreness: readinessSoreness, energy: readinessEnergy)
    }

    /// Sets grouped by movement name, in order of first appearance
    var setsByMovement: [(String, [SetLog])] {
        var seen: [String] = []
        var grouped: [String: [SetLog]] = [:]
        for s in sets {
            if grouped[s.displayName] == nil { seen.append(s.displayName) }
            grouped[s.displayName, default: []].append(s)
        }
        return seen.map { ($0, grouped[$0]!) }
    }
}

// A single completed session for a specific workout, enriched with the workout
// version number and the exercise names that were in the workout at that time.
struct WorkoutHistorySummary: Identifiable, Codable {
    let id: String
    let workoutID: String
    let workoutName: String
    let workoutVersion: Int
    let exerciseNames: [String]
    let date: String
    let durationSeconds: Int
    let sessionMode: String
    let notes: String?
    let setCount: Int
    let createdAt: String

    enum CodingKeys: String, CodingKey {
        case id
        case workoutID      = "workout_id"
        case workoutName    = "workout_name"
        case workoutVersion = "workout_version"
        case exerciseNames  = "exercise_names"
        case date
        case durationSeconds = "duration_seconds"
        case sessionMode    = "session_mode"
        case notes
        case setCount       = "set_count"
        case createdAt      = "created_at"
    }

    var parsedDate: Date? { ServerDate.parse(date) }
}

struct SetLogInput: Encodable {
    let exerciseID: String
    let movementName: String
    let setNumber: Int
    let weight: Double?
    let weightUnit: String
    let reps: Int?
    let durationSeconds: Int?
    let distance: Double?
    let distanceUnit: String?
    let bandBrand: String?
    let bandColor: String?
    let rir: Int?
    let rirRight: Int?
    let weightRight: Double?
    let repsRight: Int?
    let durationRight: Int?
    let distanceRight: Double?
    // The prescription shown when the set was logged (see PrescribedTarget);
    // targetWeight is in weightUnit. Omitted from the payload when nil.
    var targetWeight: Double? = nil
    var targetRepsLo: Int? = nil
    var targetRepsHi: Int? = nil
    var targetRirLo: Int? = nil
    var targetRirHi: Int? = nil
    var terminationReason: String? = nil
    /// The kind of set it was (see WorkoutExercise.loggedSetType).
    var setType: String? = nil
    /// The exercise picked for a movement slot (ADR 039); nil for any other set.
    var chosenExerciseID: String? = nil
    /// The exercise's name when it has no workout exercise row to carry it,
    /// or the alternative a set was logged as (see loggedExerciseName).
    var exerciseName: String? = nil

    enum CodingKeys: String, CodingKey {
        case exerciseID = "exercise_id"
        case movementName = "movement_name"
        case setNumber = "set_number"
        case weight
        case weightUnit = "weight_unit"
        case reps
        case durationSeconds = "duration_seconds"
        case distance
        case distanceUnit = "distance_unit"
        case bandBrand = "band_brand"
        case bandColor = "band_color"
        case rir
        case rirRight = "rir_right"
        case weightRight = "weight_right"
        case repsRight = "reps_right"
        case durationRight = "duration_seconds_right"
        case distanceRight = "distance_right"
        case targetWeight = "target_weight"
        case targetRepsLo = "target_reps_lo"
        case targetRepsHi = "target_reps_hi"
        case targetRirLo = "target_rir_lo"
        case targetRirHi = "target_rir_hi"
        case terminationReason = "termination_reason"
        case setType = "set_type"
        case chosenExerciseID = "chosen_exercise_id"
        case exerciseName = "exercise_name"
    }
}
