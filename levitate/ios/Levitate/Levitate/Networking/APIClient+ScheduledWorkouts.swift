import Foundation
import AuthKit

extension APIClient {
    func fetchScheduledWorkouts() async throws -> [ScheduledWorkout] {
        try await get("/scheduled-workouts")
    }

    /// Schedules workoutId on date ("yyyy-MM-dd"), at startTime ("HH:mm") or
    /// for the day as a whole.
    func createScheduledWorkout(workoutId: String, date: String, startTime: String? = nil, notes: String?) async throws -> ScheduledWorkout {
        struct Body: Encodable {
            let workout_id: String
            let date: String
            let start_time: String?
            let notes: String?
        }
        return try await post("/scheduled-workouts", body: Body(
            workout_id: workoutId,
            date: date,
            start_time: startTime,
            notes: notes
        ))
    }

    /// Moves a scheduled workout to date, keeping its notes; startTime sets
    /// (or, as .some(nil), clears) its start time, and nil leaves it.
    func updateScheduledWorkout(id: String, date: String, notes: String?, startTime: String?? = nil) async throws -> ScheduledWorkout {
        try await put("/scheduled-workouts/\(id)", body: ScheduledWorkoutUpdate(date: date, notes: notes, startTime: startTime))
    }

    func flagScheduledWorkout(id: String, date: String, notes: String?, flagReason: String, flagNote: String?) async throws -> ScheduledWorkout {
        struct Body: Encodable {
            let date: String
            let notes: String?
            let flag_reason: String
            let flag_note: String?
        }
        return try await put("/scheduled-workouts/\(id)", body: Body(date: date, notes: notes, flag_reason: flagReason, flag_note: flagNote))
    }

    func deleteScheduledWorkout(id: String) async throws {
        try await delete("/scheduled-workouts/\(id)")
    }
}
