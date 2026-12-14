import Foundation
import AuthKit

extension APIClient {
    func fetchScheduledWorkouts() async throws -> [ScheduledWorkout] {
        try await get("/scheduled-workouts")
    }

    func createScheduledWorkout(workoutId: String, date: String, notes: String?) async throws -> ScheduledWorkout {
        struct Body: Encodable {
            let workout_id: String
            let date: String
            let notes: String?
        }
        return try await post("/scheduled-workouts", body: Body(
            workout_id: workoutId,
            date: date,
            notes: notes
        ))
    }

    func updateScheduledWorkout(id: String, date: String, notes: String?) async throws -> ScheduledWorkout {
        struct Body: Encodable {
            let date: String
            let notes: String?
        }
        return try await put("/scheduled-workouts/\(id)", body: Body(date: date, notes: notes))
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
