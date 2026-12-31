import Foundation

/// Shared "this calendar week" filtering for scheduled workouts, used by the
/// Home screen's Today and This Week sections. Dates are compared as yyyy-MM-dd strings (the server sends
/// UTC-midnight timestamps) to avoid time-zone drift.
enum ScheduleWeek {
    /// yyyy-MM-dd keys for the current calendar week (Sunday–Saturday), local calendar.
    static func weekKeys(_ now: Date = Date()) -> Set<String> {
        var cal = Calendar(identifier: .gregorian)
        cal.locale = Locale.current
        let wd = cal.component(.weekday, from: now)
        guard let sunday = cal.date(byAdding: .day, value: -(wd - 1), to: now) else { return [] }
        return Set((0..<7).compactMap { cal.date(byAdding: .day, value: $0, to: sunday) }.map(dayKey))
    }

    /// The seven days, Sunday to Saturday, of the week containing `date`,
    /// whatever day the calendar's own week starts on.
    static func days(containing date: Date, calendar: Calendar) -> [Date] {
        var cal = calendar
        cal.firstWeekday = 1
        guard let sunday = cal.dateInterval(of: .weekOfYear, for: date)?.start else { return [] }
        return (0..<7).compactMap { cal.date(byAdding: .day, value: $0, to: sunday) }
    }

    /// yyyy-MM-dd key for a date in the local calendar.
    static func dayKey(_ date: Date) -> String {
        formatter.string(from: date)
    }

    private static let formatter: DateFormatter = {
        let f = DateFormatter()
        f.calendar = Calendar(identifier: .gregorian)
        f.locale = Locale(identifier: "en_US_POSIX")
        f.dateFormat = "yyyy-MM-dd"
        return f
    }()

    /// Scheduled workouts dated today that are still to do, sorted. Powers
    /// Home's Today section: a workout the user has logged is done, not to do.
    static func today(_ workouts: [ScheduledWorkout], now: Date = Date()) -> [ScheduledWorkout] {
        let today = dayKey(now)
        return workouts
            .filter { $0.dayKey == today && !$0.isCompleted }
            .sorted { $0.date < $1.date }
    }

    /// Whether every workout scheduled today has been logged (and there was at
    /// least one), so Today can say so instead of "nothing scheduled".
    static func isTodayDone(_ workouts: [ScheduledWorkout], now: Date = Date()) -> Bool {
        let today = dayKey(now)
        let todays = workouts.filter { $0.dayKey == today }
        return !todays.isEmpty && todays.allSatisfy(\.isCompleted)
    }

    /// Whether anything is scheduled this week from today on, **done or not**.
    /// Home's empty-week state asks this: a week whose workouts are all
    /// logged is finished, not empty.
    static func hasScheduledFromToday(_ workouts: [ScheduledWorkout], now: Date = Date()) -> Bool {
        let keys = weekKeys(now)
        let today = dayKey(now)
        return workouts.contains { keys.contains($0.dayKey) && $0.dayKey >= today }
    }

    /// Home's week is empty when nothing is scheduled from today on (done or
    /// not) and nothing is queued.
    static func isWeekEmpty(scheduled: [ScheduledWorkout], queuedCount: Int, now: Date = Date()) -> Bool {
        !hasScheduledFromToday(scheduled, now: now) && queuedCount == 0
    }

    /// Whether the week has anything left to select or start: a to-do today,
    /// a to-do later this week, or a queued workout.
    static func hasToDos(scheduled: [ScheduledWorkout], queuedCount: Int, now: Date = Date()) -> Bool {
        !today(scheduled, now: now).isEmpty || !upcoming(scheduled, now: now).isEmpty || queuedCount > 0
    }

    /// This week's scheduled workouts from today on, sorted by date: today's,
    /// then `upcoming`. Powers Upcoming's This Week section.
    static func fromToday(_ workouts: [ScheduledWorkout], now: Date = Date()) -> [ScheduledWorkout] {
        today(workouts, now: now) + upcoming(workouts, now: now)
    }

    /// The day a scheduled workout falls on, for Upcoming's This Week rows:
    /// "Today", or e.g. "Thu, Dec 3".
    static func dayLabel(_ workout: ScheduledWorkout, now: Date = Date()) -> String {
        if workout.dayKey == dayKey(now) { return "Today" }
        guard let d = workout.parsedDate else { return workout.formattedDate }
        return d.formatted(.dateTime.weekday(.abbreviated).month(.abbreviated).day())
    }

    /// This week's scheduled workouts after today, sorted by date (today and past
    /// days are excluded). Powers Home's This Week section.
    static func upcoming(_ workouts: [ScheduledWorkout], now: Date = Date()) -> [ScheduledWorkout] {
        let keys = weekKeys(now)
        let today = dayKey(now)
        return workouts
            .filter {
                let k = $0.dayKey
                return keys.contains(k) && k > today && !$0.isCompleted
            }
            .sorted { $0.date < $1.date }
    }
}

// MARK: - Pinned weekdays

/// A later day of this week and the workouts pinned to it that are still to
/// do there.
struct PinnedDay: Identifiable {
    /// 0 (Sunday) to 6.
    let weekday: Int
    let date: Date
    let items: [QueuedWorkout]
    var id: Int { weekday }
}

extension ScheduleWeek {
    /// The local weekday of `date`, 0 (Sunday) to 6, as This Week pins and
    /// the API count them.
    static func weekday(_ date: Date) -> Int {
        Calendar(identifier: .gregorian).component(.weekday, from: date) - 1
    }

    /// The Mondays ("yyyy-MM-dd") of the API week plans that hold today's
    /// workouts. This Week starts on Sunday and the week plan on Monday, so on
    /// a Sunday today's scheduled workouts end one plan and its queued ones
    /// begin the next.
    static func weekPlanStarts(_ now: Date) -> [String] {
        let today = weekday(now)
        let offsets = today == 0 ? [-6, 1] : [1 - today]
        return offsets.compactMap { Calendar(identifier: .gregorian).date(byAdding: .day, value: $0, to: now) }.map(dayKey)
    }

    /// Queued workouts pinned to today and neither done nor skipped today:
    /// what Home's Today offers beside the scheduled ones.
    static func pinnedToday(_ queued: [QueuedWorkout], now: Date = Date()) -> [QueuedWorkout] {
        let today = weekday(now)
        return queued.filter { $0.isOpen(onWeekday: today) }
    }

    /// Each remaining day of this week with the workouts pinned to it, still
    /// to do there, in week order; days with none are left out. Starts after
    /// today unless `includesToday`.
    static func pinnedDays(_ queued: [QueuedWorkout], includesToday: Bool, now: Date = Date()) -> [PinnedDay] {
        let cal = Calendar(identifier: .gregorian)
        let start = cal.startOfDay(for: now)
        let today = weekday(now)
        return ((includesToday ? today : today + 1)..<7).compactMap { day in
            let items = queued.filter { $0.isOpen(onWeekday: day) }
            guard !items.isEmpty, let date = cal.date(byAdding: .day, value: day - today, to: start) else { return nil }
            return PinnedDay(weekday: day, date: date, items: items)
        }
    }

    /// A pinned day's label, as `dayLabel` gives a scheduled one: "Today", or
    /// e.g. "Thu, Dec 3".
    static func dayLabel(_ day: PinnedDay, now: Date = Date()) -> String {
        if dayKey(day.date) == dayKey(now) { return "Today" }
        return day.date.formatted(.dateTime.weekday(.abbreviated).month(.abbreviated).day())
    }
}

/// The indicator dots under a calendar day.
enum CalendarDayDot: Equatable {
    case done, todo

    /// A scheduled workout is done or still to do, and nothing else decides
    /// its dot: not who assigned it, and not whether its day has passed. A
    /// day with a log that no scheduled workout accounts for (free form, or
    /// a workout that was never scheduled) keeps one done dot of its own.
    /// At most three dots, done ones first.
    static func dots(scheduled: [ScheduledWorkout], dayHasLog: Bool) -> [CalendarDayDot] {
        var dots: [CalendarDayDot] = []
        if dayHasLog && !scheduled.contains(where: \.isCompleted) { dots.append(.done) }
        dots += scheduled.filter(\.isCompleted).map { _ in .done }
        dots += scheduled.filter { !$0.isCompleted }.map { _ in .todo }
        return Array(dots.prefix(3))
    }
}

extension ScheduledWorkout {
    /// The scheduled calendar date as a yyyy-MM-dd key (prefix of the server's
    /// UTC-midnight timestamp), compared as a string to avoid time-zone drift.
    var dayKey: String { String(date.prefix(10)) }
}
