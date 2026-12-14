import Foundation
import AuthKit

extension APIClient {
    func fetchWorkoutLogs() async throws -> [WorkoutLogSummary] {
        try await get("/workout-logs")
    }

    /// The newest `limit` logs of every version of one workout, newest first (#2355).
    func fetchWorkoutLogs(workoutRootID: String, limit: Int) async throws -> [WorkoutLogSummary] {
        try await get(Self.workoutLogsPath(workoutRootID: workoutRootID, limit: limit))
    }

    nonisolated static func workoutLogsPath(workoutRootID: String, limit: Int) -> String {
        var components = URLComponents()
        components.queryItems = [
            URLQueryItem(name: "workout_root_id", value: workoutRootID),
            URLQueryItem(name: "limit", value: String(limit)),
        ]
        return "/workout-logs?\(components.percentEncodedQuery ?? "")"
    }

    func fetchWorkoutHistory(workoutId: String) async throws -> [WorkoutHistorySummary] {
        try await get("/my-workouts/\(workoutId)/history")
    }

    /// Most recent logged sets per movement. History is per-user across every
    /// workout, so `workoutId` only picks the route: a free-form session has no
    /// workout id and asks the workout-less endpoint.
    func fetchLatestSetsPerExercise(workoutId: String?) async throws -> [SetLog] {
        guard let workoutId, !workoutId.isEmpty else {
            return try await get("/latest-sets")
        }
        return try await get("/my-workouts/\(workoutId)/latest-sets")
    }

    /// Every record per movement (ADR 052), for detecting new ones as sets are
    /// logged. Like the set lookups, `workoutId` only picks the route.
    func fetchRecords(workoutId: String?) async throws -> [ExerciseRecords] {
        guard let workoutId, !workoutId.isEmpty else {
            return try await get("/records")
        }
        return try await get("/my-workouts/\(workoutId)/records")
    }

    func fetchWorkoutLogDetail(id: String) async throws -> WorkoutLogDetail {
        try await get("/workout-logs/\(id)")
    }

    func createWorkoutLog(
        workoutID: String?,
        scheduledWorkoutID: String? = nil,
        gymId: String? = nil,
        durationSeconds: Int,
        sessionMode: String,
        notes: String?,
        sessionRPE: Int? = nil,
        readiness: ReadinessCheckIn = ReadinessCheckIn(),
        sets: [SetLogInput],
        exerciseNotes: [ExerciseNoteInput] = [],
        togetherSessionID: String? = nil,
        clientLogID: String? = nil
    ) async throws -> WorkoutLog {
        struct Body: Encodable {
            let workout_id: String?
            let scheduled_workout_id: String?
            let gym_id: String?
            let duration_seconds: Int
            let session_mode: String
            let notes: String?
            let session_rpe: Int?
            let readiness_sleep: Int?
            let readiness_soreness: Int?
            let readiness_energy: Int?
            let sets: [SetLogInput]
            let exercise_notes: [ExerciseNoteInput]
            /// The together session the log was saved from (ADR 063, #2678).
            let together_session_id: String?
            /// This save's id, the same on every retry of it, so a retry
            /// after a lost response stores no second log (#3102).
            let client_log_id: String?
            /// The device's weekday, so a workout pinned to weekdays settles
            /// the day it was done on (#3464).
            let local_weekday: Int
        }
        let body = Body(
            workout_id: workoutID,
            scheduled_workout_id: scheduledWorkoutID,
            gym_id: gymId,
            duration_seconds: durationSeconds,
            session_mode: sessionMode,
            notes: notes,
            session_rpe: sessionRPE,
            readiness_sleep: readiness.sleep,
            readiness_soreness: readiness.soreness,
            readiness_energy: readiness.energy,
            sets: sets,
            exercise_notes: exerciseNotes,
            together_session_id: togetherSessionID,
            client_log_id: clientLogID,
            local_weekday: ScheduleWeek.weekday(Date())
        )
        return try await post("/workout-logs", body: body)
    }
}
