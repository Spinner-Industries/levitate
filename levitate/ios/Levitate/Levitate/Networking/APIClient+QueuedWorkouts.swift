import AuthKit
import Foundation

extension APIClient {
    func listQueuedWorkouts(weekStart: String? = nil) async throws -> [QueuedWorkout] {
        var path = "/queued-workouts"
        if let weekStart { path += "?week_start=\(weekStart)" }
        return try await get(path)
    }

    func createQueuedWorkout(
        workoutId: String?,
        workoutName: String,
        repeatWeekly: Bool = false,
        timesPerWeek: Int = 1,
        weekdays: [Int] = []
    ) async throws -> QueuedWorkout {
        struct Body: Encodable {
            let workout_id: String?
            let workout_name: String
            let repeat_weekly: Bool
            let times_per_week: Int
            let weekdays: [Int]
        }
        return try await post("/queued-workouts", body: Body(
            workout_id: workoutId,
            workout_name: workoutName,
            repeat_weekly: repeatWeekly,
            times_per_week: timesPerWeek,
            weekdays: weekdays
        ))
    }

    func updateQueuedWorkout(
        id: String,
        repeatWeekly: Bool,
        timesPerWeek: Int,
        sortOrder: Int,
        notes: String?,
        weekdays: [Int]? = nil
    ) async throws -> QueuedWorkout {
        struct Body: Encodable {
            let repeat_weekly: Bool
            let times_per_week: Int
            let sort_order: Int
            let notes: String?
            /// Left out when nil, which keeps the entry's pinned days.
            let weekdays: [Int]?
        }
        return try await put("/queued-workouts/\(id)", body: Body(
            repeat_weekly: repeatWeekly,
            times_per_week: timesPerWeek,
            sort_order: sortOrder,
            notes: notes,
            weekdays: weekdays
        ))
    }

    /// Skips one of this week's pinned days, 0 (Sunday) to 6; the entry's
    /// other pinned days stay to do.
    func skipQueuedWorkoutDay(id: String, weekday: Int) async throws -> QueuedWorkout {
        struct Body: Encodable {
            let weekday: Int
        }
        return try await post("/queued-workouts/\(id)/skip", body: Body(weekday: weekday))
    }

    func deleteQueuedWorkout(id: String) async throws {
        try await delete("/queued-workouts/\(id)")
    }

    func assignQueuedWorkout(id: String, date: String) async throws -> ScheduledWorkout {
        struct Body: Encodable {
            let date: String
        }
        return try await post("/queued-workouts/\(id)/assign", body: Body(date: date))
    }
}
