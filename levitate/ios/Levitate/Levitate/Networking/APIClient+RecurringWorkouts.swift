import AuthKit
import Foundation

extension APIClient {
    func fetchRecurringWorkouts() async throws -> [RecurringWorkout] {
        try await get("/recurring-workouts")
    }

    func createRecurringWorkout(workoutId: String?, timesPerWeek: Int) async throws -> RecurringWorkout {
        struct Body: Encodable {
            let workout_id: String?
            let times_per_week: Int
        }
        return try await post("/recurring-workouts", body: Body(workout_id: workoutId, times_per_week: timesPerWeek))
    }

    func updateRecurringWorkout(id: String, workoutId: String?, timesPerWeek: Int, sortOrder: Int) async throws -> RecurringWorkout {
        struct Body: Encodable {
            let workout_id: String?
            let times_per_week: Int
            let sort_order: Int
        }
        return try await put("/recurring-workouts/\(id)", body: Body(workout_id: workoutId, times_per_week: timesPerWeek, sort_order: sortOrder))
    }

    func deleteRecurringWorkout(id: String) async throws {
        try await delete("/recurring-workouts/\(id)")
    }
}
