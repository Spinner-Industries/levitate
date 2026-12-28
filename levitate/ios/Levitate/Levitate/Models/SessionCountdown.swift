import Foundation

/// A countdown in a guided (App Leads) session — a timed exercise's or the
/// setup's. It runs to an end date, so it keeps time while the app is in the
/// background; paused, it has no end date and keeps the seconds left.
struct SessionCountdown: Equatable {
    /// The seconds left as of the last tick, for the screen.
    private(set) var secondsRemaining = 0
    /// When it runs out, or ran out; nil while paused or never started.
    private(set) var endDate: Date?

    mutating func start(seconds: Int, now: Date, isPaused: Bool) {
        secondsRemaining = seconds
        endDate = isPaused ? nil : now.addingTimeInterval(TimeInterval(seconds))
    }

    mutating func tick(now: Date) {
        guard let endDate else { return }
        secondsRemaining = TogetherClock.remaining(until: endDate, now: now)
    }

    mutating func pause(now: Date) {
        tick(now: now)
        endDate = nil
    }

    mutating func resume(now: Date) {
        guard endDate == nil, secondsRemaining > 0 else { return }
        start(seconds: secondsRemaining, now: now, isPaused: false)
    }

    /// Whether it ran out too long ago to be a tick ending it on time. Ticks
    /// are a second apart, so a running app notices the end within about one.
    func ranOutAway(now: Date) -> Bool {
        guard let endDate else { return false }
        return now.timeIntervalSince(endDate) > 1.5
    }

    /// The whole seconds between two moments that came after it ran out, or
    /// all of them when it has no end date.
    func secondsAfterEnd(from start: Date, to now: Date) -> Int {
        max(0, Int(now.timeIntervalSince(max(start, endDate ?? start))))
    }
}
