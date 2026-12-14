import AuthKit
import Foundation

extension APIClient {
    func fetchWeeklyQueue(weekStart: String? = nil) async throws -> [WeeklyQueueItem] {
        var path = "/weekly-queue"
        if let weekStart { path += "?week_start=\(weekStart)" }
        return try await get(path)
    }

    func addToWeeklyQueue(workoutId: String? = nil) async throws -> WeeklyQueueItem {
        struct Body: Encodable { let workout_id: String? }
        return try await post("/weekly-queue", body: Body(workout_id: workoutId))
    }

    func removeFromWeeklyQueue(id: String) async throws {
        try await delete("/weekly-queue/\(id)")
    }

    func assignWeeklyQueueDate(id: String, date: String) async throws -> ScheduledWorkout {
        struct Body: Encodable { let date: String }
        return try await post("/weekly-queue/\(id)/assign", body: Body(date: date))
    }
}
