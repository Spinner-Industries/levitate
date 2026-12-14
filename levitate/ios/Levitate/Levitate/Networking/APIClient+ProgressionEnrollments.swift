import AuthKit
import Foundation

extension APIClient {
    func fetchProgressionEnrollments() async throws -> [ProgressionEnrollment] {
        try await get("/progression-enrollments")
    }

    func createProgressionEnrollment(progressionId: String, startDate: String) async throws -> ProgressionEnrollment {
        struct Body: Encodable {
            let progression_id: String
            let start_date: String
        }
        return try await post("/progression-enrollments", body: Body(
            progression_id: progressionId,
            start_date: startDate
        ))
    }

    func updateProgressionEnrollment(id: String, status: String, lastScheduledWeek: Int) async throws -> ProgressionEnrollment {
        struct Body: Encodable {
            let status: String
            let last_scheduled_week: Int
        }
        return try await put("/progression-enrollments/\(id)", body: Body(
            status: status,
            last_scheduled_week: lastScheduledWeek
        ))
    }

    func deleteProgressionEnrollment(id: String) async throws {
        try await delete("/progression-enrollments/\(id)")
    }

    func fetchEnrollmentScheduledWorkouts(enrollmentId: String) async throws -> [ScheduledWorkout] {
        try await get("/scheduled-workouts?enrollment_id=\(enrollmentId)")
    }

    func scheduleWeek(
        enrollmentId: String,
        weekNumber: Int,
        assignments: [(workoutRootId: String, version: Int, dayInWeek: Int, date: String)]
    ) async throws -> ScheduleWeekResult {
        try await post(
            "/progression-enrollments/\(enrollmentId)/schedule-week",
            body: ScheduleWeekBody(weekNumber: weekNumber, assignments: assignments)
        )
    }
}

/// The schedule-week request for one of the user's own enrollments.
struct ScheduleWeekBody: Encodable {
    struct Assignment: Encodable {
        let workout_root_id: String
        let version: Int
        let day_in_week: Int
        let date: String
    }

    let week_number: Int
    let assignments: [Assignment]

    init(weekNumber: Int, assignments: [(workoutRootId: String, version: Int, dayInWeek: Int, date: String)]) {
        week_number = weekNumber
        self.assignments = assignments.map {
            Assignment(workout_root_id: $0.workoutRootId, version: $0.version, day_in_week: $0.dayInWeek, date: $0.date)
        }
    }
}

struct ScheduleWeekResult: Decodable {
    let scheduledWorkouts: [ScheduledWorkout]
    let enrollment: ProgressionEnrollment

    enum CodingKeys: String, CodingKey {
        case scheduledWorkouts = "scheduled_workouts"
        case enrollment
    }
}
