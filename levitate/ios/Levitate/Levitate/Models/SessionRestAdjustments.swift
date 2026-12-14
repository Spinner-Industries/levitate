import Foundation

/// The −15 s / +15 s buttons on a running rest (#2349). A tap moves the
/// running rest's end and becomes that rest's length for the remaining sets of
/// this session; the saved workout is untouched.
///
/// Rests are keyed by the rest pane's id: an exercise's id, or
/// "afterround-<superset id>" for a superset's between-rounds rest.
struct SessionRestAdjustments: Equatable, Codable {
    static let step = 15

    private(set) var durations: [String: Int] = [:]

    /// The rest to run for `restID`: this session's adjusted length, else `planned`.
    func duration(for restID: String, planned: Int) -> Int {
        durations[restID] ?? planned
    }

    /// Records a `delta`-second adjustment to `restID`'s rest, never below 0.
    mutating func adjust(_ restID: String, planned: Int, by delta: Int) {
        durations[restID] = max(0, duration(for: restID, planned: planned) + delta)
    }

    /// Sets `restID`'s rest for the session outright, as the in-workout
    /// editor for a superset's rests does. Never below 0.
    mutating func set(_ restID: String, to seconds: Int) {
        durations[restID] = max(0, seconds)
    }

    /// Forgets the session's adjustment, so `restID` runs its saved rest again.
    mutating func reset(_ restID: String) {
        durations[restID] = nil
    }

    /// A running rest's end moved by `delta` seconds, never before `now`.
    static func endDate(_ endDate: Date, movedBy delta: Int, now: Date) -> Date {
        max(now, endDate.addingTimeInterval(TimeInterval(delta)))
    }

    /// A running rest's seconds left moved by `delta`, never below 0.
    static func remaining(_ remaining: Int, movedBy delta: Int) -> Int {
        max(0, remaining + delta)
    }

    /// The ring's full length after the adjustment, so it never reads more than full.
    static func ringTotal(_ total: Int, movedBy delta: Int, remaining: Int) -> Int {
        max(total + delta, remaining)
    }
}
