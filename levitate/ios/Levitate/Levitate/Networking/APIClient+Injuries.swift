import AuthKit
import Foundation

extension APIClient {
    func listInjuries() async throws -> [Injury] {
        try await get("/injuries")
    }

    func createInjury(
        name: String,
        bodyPart: String,
        injuryType: String,
        notes: String?
    ) async throws -> Injury {
        struct Body: Encodable {
            let name: String
            let body_part: String
            let injury_type: String
            let notes: String?
        }
        return try await post("/injuries", body: Body(
            name: name,
            body_part: bodyPart,
            injury_type: injuryType,
            notes: notes
        ))
    }

    func updateInjury(
        id: String,
        name: String,
        bodyPart: String,
        injuryType: String,
        notes: String?
    ) async throws -> Injury {
        struct Body: Encodable {
            let name: String
            let body_part: String
            let injury_type: String
            let notes: String?
        }
        return try await put("/injuries/\(id)", body: Body(
            name: name,
            body_part: bodyPart,
            injury_type: injuryType,
            notes: notes
        ))
    }

    func deleteInjury(id: String) async throws {
        try await delete("/injuries/\(id)")
    }

    func logPain(
        injuryId: String,
        exerciseId: String,
        workoutLogId: String?,
        painLevel: Int,
        notes: String?
    ) async throws -> ExercisePainLog {
        struct Body: Encodable {
            let injury_id: String
            let exercise_id: String
            let workout_log_id: String?
            let pain_level: Int
            let notes: String?
        }
        return try await post("/exercise-pain-logs", body: Body(
            injury_id: injuryId,
            exercise_id: exerciseId,
            workout_log_id: workoutLogId,
            pain_level: painLevel,
            notes: notes
        ))
    }

    func injuryPainHistory(id: String, limit: Int = 20) async throws -> [ExercisePainLogWithExercise] {
        try await get("/injuries/\(id)/pain-history?limit=\(limit)")
    }

    func exercisePainHistory(exerciseId: String) async throws -> [ExercisePainLogWithInjury] {
        try await get("/exercises/\(exerciseId)/pain-history")
    }

    func listBodyParts() async throws -> [String] {
        try await get("/reference/body-parts")
    }

    func listInjuryTypes() async throws -> [String] {
        try await get("/reference/injury-types")
    }
}
