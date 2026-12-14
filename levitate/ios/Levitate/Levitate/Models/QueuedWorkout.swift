import Foundation

struct QueuedWorkout: Identifiable, Codable, Hashable {
    let id: String
    let userId: String
    let workoutId: String?
    let workoutName: String
    // var so Home can flip it optimistically and roll it back.
    var repeatWeekly: Bool
    let timesPerWeek: Int
    let completedCount: Int
    /// The weekdays the entry is pinned to, 0 (Sunday) to 6; empty when it is
    /// not pinned (#3464). `doneWeekdays` and `skippedWeekdays` are this
    /// week's pinned days already done or skipped.
    let weekdays: [Int]
    let doneWeekdays: [Int]
    let skippedWeekdays: [Int]
    let weekStart: String
    let sortOrder: Int
    let notes: String?
    let createdAt: Date

    enum CodingKeys: String, CodingKey {
        case id
        case userId         = "user_id"
        case workoutId      = "workout_id"
        case workoutName    = "workout_name"
        case repeatWeekly   = "repeat_weekly"
        case timesPerWeek   = "times_per_week"
        case completedCount = "completed_count"
        case weekdays
        case doneWeekdays   = "done_weekdays"
        case skippedWeekdays = "skipped_weekdays"
        case weekStart      = "week_start"
        case sortOrder      = "sort_order"
        case notes
        case createdAt      = "created_at"
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        id             = try c.decode(String.self, forKey: .id)
        userId         = try c.decode(String.self, forKey: .userId)
        workoutId      = try c.decodeIfPresent(String.self, forKey: .workoutId)
        workoutName    = try c.decode(String.self, forKey: .workoutName)
        repeatWeekly   = try c.decodeIfPresent(Bool.self, forKey: .repeatWeekly) ?? false
        timesPerWeek   = try c.decodeIfPresent(Int.self, forKey: .timesPerWeek) ?? 1
        completedCount = try c.decodeIfPresent(Int.self, forKey: .completedCount) ?? 0
        weekdays       = try c.decodeIfPresent([Int].self, forKey: .weekdays) ?? []
        doneWeekdays   = try c.decodeIfPresent([Int].self, forKey: .doneWeekdays) ?? []
        skippedWeekdays = try c.decodeIfPresent([Int].self, forKey: .skippedWeekdays) ?? []
        weekStart      = try c.decode(String.self, forKey: .weekStart)
        sortOrder      = try c.decodeIfPresent(Int.self, forKey: .sortOrder) ?? 0
        notes          = try c.decodeIfPresent(String.self, forKey: .notes)
        if let s = try c.decodeIfPresent(String.self, forKey: .createdAt) {
            createdAt = ServerDate.parse(s) ?? Date()
        } else {
            createdAt = Date()
        }
    }

    var isComplete: Bool { completedCount >= timesPerWeek }

    var isMissed: Bool { isMissed(asOf: Date(), timeZone: .current) }

    /// `weekStart` is a calendar day, so it is read in the same time zone as
    /// "this Sunday". Read as UTC midnight it lands on the previous day anywhere
    /// west of UTC, and every item in the current week showed as Missed.
    func isMissed(asOf now: Date, timeZone: TimeZone) -> Bool {
        guard !isComplete else { return false }
        var cal = Calendar(identifier: .gregorian)
        cal.firstWeekday = 1
        cal.timeZone = timeZone
        let formatter = DateFormatter()
        formatter.calendar = cal
        formatter.timeZone = timeZone
        formatter.locale = Locale(identifier: "en_US_POSIX")
        formatter.dateFormat = "yyyy-MM-dd"
        guard let weekDate = formatter.date(from: weekStart) else { return false }
        let wd = cal.component(.weekday, from: now)
        guard let thisSunday = cal.date(byAdding: .day, value: -(wd - 1), to: cal.startOfDay(for: now)) else { return false }
        return weekDate < thisSunday
    }

    var progressLabel: String {
        guard timesPerWeek > 1 || completedCount > 0 else { return "" }
        return "\(completedCount)/\(timesPerWeek) done"
    }

    var isPinned: Bool { !weekdays.isEmpty }

    /// Pinned to `weekday` (0 is Sunday) and neither done nor skipped there
    /// this week.
    func isOpen(onWeekday weekday: Int) -> Bool {
        weekdays.contains(weekday) && !doneWeekdays.contains(weekday) && !skippedWeekdays.contains(weekday)
    }

    /// The pinned days in week order, e.g. "Mon, Thu"; empty when unpinned.
    func pinnedDaysLabel(calendar: Calendar = .current) -> String {
        let symbols = calendar.shortWeekdaySymbols
        return weekdays.sorted().filter { symbols.indices.contains($0) }.map { symbols[$0] }.joined(separator: ", ")
    }

    /// The row's caption when there is no progress to show: its pinned days,
    /// or how many times a week it runs.
    func scheduleCaption(calendar: Calendar = .current) -> String {
        if isPinned { return pinnedDaysLabel(calendar: calendar) }
        return timesPerWeek > 1 ? "\(timesPerWeek)× per week" : ""
    }
}
