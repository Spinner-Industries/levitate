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
    /// The time of day it starts, "HH:mm" in the user's time zone; nil for
    /// the day as a whole.
    var startTime: String? = nil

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
        case startTime       = "start_time"
    }

    /// The start time in the user's clock ("7:30 AM"), nil for the day as a whole.
    var startTimeText: String? { startTime.flatMap { ScheduledTime.display($0) } }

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

/// A scheduled workout's start time: "HH:mm" as the API sends it, read into
/// and out of a time picker, and shown in the user's own clock.
enum ScheduledTime {
    /// "07:30" for date's hour and minute in calendar.
    static func string(from date: Date, calendar: Calendar = .current) -> String {
        let parts = calendar.dateComponents([.hour, .minute], from: date)
        return String(format: "%02d:%02d", parts.hour ?? 0, parts.minute ?? 0)
    }

    /// hhmm on day, for a time picker; nil when hhmm is not a time of day.
    static func date(_ hhmm: String, on day: Date, calendar: Calendar = .current) -> Date? {
        let parts = hhmm.split(separator: ":")
        guard parts.count == 2, let hour = Int(parts[0]), let minute = Int(parts[1]),
              (0..<24).contains(hour), (0..<60).contains(minute) else { return nil }
        return calendar.date(bySettingHour: hour, minute: minute, second: 0, of: day)
    }

    /// hhmm in locale's short time style: "7:30 AM", or "07:30".
    static func display(_ hhmm: String, locale: Locale = .current) -> String? {
        var utc = Calendar(identifier: .gregorian)
        utc.timeZone = TimeZone(identifier: "UTC")!
        guard let at = date(hhmm, on: Date(timeIntervalSince1970: 0), calendar: utc) else { return nil }
        let formatter = DateFormatter()
        formatter.locale = locale
        formatter.timeZone = utc.timeZone
        formatter.dateStyle = .none
        formatter.timeStyle = .short
        return formatter.string(from: at)
    }

    /// The time a picker starts at when there is none yet: the next full hour.
    static func suggested(now: Date = Date(), calendar: Calendar = .current) -> Date {
        let hour = calendar.dateInterval(of: .hour, for: now)?.start ?? now
        return calendar.date(byAdding: .hour, value: 1, to: hour) ?? now
    }
}

/// The body of PUT /scheduled-workouts/{id}. A nil startTime leaves the start
/// time as it is; .some(nil) clears it.
struct ScheduledWorkoutUpdate: Encodable {
    let date: String
    let notes: String?
    var startTime: String?? = nil

    enum CodingKeys: String, CodingKey {
        case date, notes
        case startTime = "start_time"
    }

    func encode(to encoder: Encoder) throws {
        var container = encoder.container(keyedBy: CodingKeys.self)
        try container.encode(date, forKey: .date)
        try container.encodeIfPresent(notes, forKey: .notes)
        if let startTime {
            try container.encode(startTime, forKey: .startTime)
        }
    }
}
