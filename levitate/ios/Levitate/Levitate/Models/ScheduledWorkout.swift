import Foundation

struct ScheduledWorkout: Identifiable, Codable, Hashable {
    let id: String
    let workoutId: String?
    let workoutName: String
    let enrollmentId: String?
    let weekNumber: Int?
    let dayInWeek: Int?
    let date: String        // ISO8601 timestamp from server — use parsedDate for display
    let notes: String?
    let flagReason: String?
    let flagNote: String?
    let createdAt: String
    let updatedAt: String
    // Set by the schedule list endpoint: true when the underlying workout is
    // owned by a coach (not this user); coachName is that coach's name. Optional
    // so responses from mutating endpoints that omit them still decode.
    let assignedByCoach: Bool?
    let coachName: String?
    let coachUserId: String?
    let coachClientRelationshipId: String?
    // Set by the schedule list endpoint: whether the user has logged a session
    // against this scheduled workout, and that log's id. `var` with a default
    // so the memberwise initialiser and older responses need not supply them.
    var completed: Bool? = nil
    var completedLogId: String? = nil

    enum CodingKeys: String, CodingKey {
        case id, date, notes
        case workoutId       = "workout_id"
        case workoutName     = "workout_name"
        case enrollmentId    = "enrollment_id"
        case weekNumber      = "week_number"
        case dayInWeek       = "day_in_week"
        case flagReason      = "flag_reason"
        case flagNote        = "flag_note"
        case createdAt       = "created_at"
        case updatedAt       = "updated_at"
        case assignedByCoach = "assigned_by_coach"
        case coachName       = "coach_name"
        case coachUserId     = "coach_user_id"
        case coachClientRelationshipId = "coach_client_relationship_id"
        case completed
        case completedLogId  = "completed_log_id"
    }

    /// Whether this scheduled workout was assigned by a coach (vs self-scheduled).
    var isAssignedByCoach: Bool { assignedByCoach ?? false }

    /// Whether the user has logged this scheduled workout. A done workout
    /// leaves the to-do lists and draws green on the calendar.
    var isCompleted: Bool { completed ?? false }

    /// The session logged for this workout on its scheduled calendar day, if any.
    func completionLog(in logs: [WorkoutLogSummary], calendar: Calendar = .current) -> WorkoutLogSummary? {
        guard let workoutId, let swDate = parsedDate else { return nil }
        return logs.first { log in
            guard log.workoutID == workoutId, let logDate = log.parsedDate else { return false }
            return calendar.isDate(logDate, inSameDayAs: swDate)
        }
    }

    // The server serializes the DATE column as a UTC-midnight timestamp, e.g.
    // "2026-06-15T00:00:00Z". It is a calendar date with no real time-of-day, so
    // parsing it as an instant and rendering it in the device's local time zone
    // shifts it to the previous day for users west of UTC (Mon Jun 15 shown as
    // Sun Jun 14). Take just the y-M-d and interpret it in the local calendar so
    // the scheduled day is preserved regardless of time zone.
    var parsedDate: Date? {
        ScheduledWorkout.dayParser.date(from: String(date.prefix(10)))
    }

    private static let dayParser: DateFormatter = {
        let f = DateFormatter()
        f.calendar = Calendar(identifier: .gregorian)
        f.locale = Locale(identifier: "en_US_POSIX")
        f.timeZone = .current
        f.dateFormat = "yyyy-MM-dd"
        return f
    }()

    /// The scheduled calendar date formatted for display (e.g. "Apr 20, 2026").
    var formattedDate: String {
        guard let d = parsedDate else { return date }
        return ScheduledWorkout.displayFormatter.string(from: d)
    }

    private static let displayFormatter: DateFormatter = {
        let f = DateFormatter()
        f.dateStyle = .medium
        f.timeStyle = .none
        return f
    }()
}
