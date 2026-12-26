import AuthKit
import Foundation

/// Home's today: what the hero card shows, and the workouts listed under it.
struct HomeToday {
    /// A workout to do today: scheduled for the day, or pinned to its weekday.
    enum Item: Identifiable, Equatable {
        case scheduled(ScheduledWorkout)
        case pinned(QueuedWorkout)

        /// The scheduled or queued row's id.
        var id: String {
            switch self {
            case .scheduled(let workout): return workout.id
            case .pinned(let item): return item.id
            }
        }
    }

    enum Hero: Equatable {
        /// An unfinished session, to resume.
        case inProgress
        case workout(Item)
        /// Everything planned for today has been logged.
        case done
        case nothingToday
        /// Nothing scheduled this week from today on, done or not, and nothing queued.
        case emptyWeek
    }

    let hero: Hero
    /// Today's workouts the hero does not show.
    let rows: [Item]

    init(_ plan: WeekPlan, isResuming: Bool, now: Date = Date()) {
        // Derive today from the client's scheduled workouts in the device's local
        // time zone — same source/definition as the This Week section — instead
        // of the server's feed, which computes it in UTC (they disagree near
        // midnight for non-UTC users).
        let items = ScheduleWeek.today(plan.scheduled, now: now).map(Item.scheduled)
            + ScheduleWeek.pinnedToday(plan.queued, now: now).map(Item.pinned)
        if isResuming {
            hero = .inProgress
            rows = items
        } else if let first = items.first {
            hero = .workout(first)
            rows = Array(items.dropFirst())
        } else {
            rows = []
            if ScheduleWeek.isWeekEmpty(scheduled: plan.scheduled, queuedCount: plan.queued.count, now: now) {
                hero = .emptyWeek
            } else if ScheduleWeek.isTodayDone(plan.scheduled, now: now)
                        || plan.queued.contains(where: { $0.doneWeekdays.contains(ScheduleWeek.weekday(now)) }) {
                hero = .done
            } else {
                hero = .nothingToday
            }
        }
    }
}

/// The hero card's line under a workout's name, from the API's week plan.
struct PlannedWorkoutSummary: Equatable {
    let exerciseCount: Int
    /// The API's estimate without optional work; 0 when nothing could be timed.
    let estimatedSeconds: Int

    /// "6 exercises · about 45 min", without a part the plan does not have.
    var text: String? {
        var parts: [String] = []
        if exerciseCount > 0 {
            parts.append(exerciseCount == 1 ? "1 exercise" : "\(exerciseCount) exercises")
        }
        if estimatedSeconds >= 60, let time = ActivityFormat.duration(estimatedSeconds) {
            parts.append("about \(time)")
        }
        return parts.isEmpty ? nil : parts.joined(separator: " · ")
    }

    /// The summaries of today's workouts, by scheduled or queued row id.
    static func fetchToday() async throws -> [String: PlannedWorkoutSummary] {
        var summaries: [String: PlannedWorkoutSummary] = [:]
        for weekStart in ScheduleWeek.weekPlanStarts(Date()) {
            let week = try await APIClient.shared.fetchWeekPlanSummaries(weekStart: weekStart)
            summaries.merge(week.byRowID) { first, _ in first }
        }
        return summaries
    }
}

/// The part of `GET /week-plan` Home reads: each workout's exercise count and
/// estimate, by the ids of the scheduled and queued rows it is planned on.
struct WeekPlanSummaries: Decodable {
    let byRowID: [String: PlannedWorkoutSummary]

    private enum CodingKeys: String, CodingKey {
        case entries
    }

    private struct Entry: Decodable {
        struct Day: Decodable {
            let scheduled_workout_id: String
        }
        struct Workout: Decodable {
            let exercise_count: Int
        }
        struct Estimate: Decodable {
            let required_sec: Int
        }
        let days: [Day]
        let queued_workout_ids: [String]
        let workout: Workout
        let estimate: Estimate
    }

    init(from decoder: Decoder) throws {
        let container = try decoder.container(keyedBy: CodingKeys.self)
        var byRowID: [String: PlannedWorkoutSummary] = [:]
        for entry in try container.decode([Entry].self, forKey: .entries) {
            let summary = PlannedWorkoutSummary(exerciseCount: entry.workout.exercise_count,
                                                estimatedSeconds: entry.estimate.required_sec)
            for id in entry.days.map(\.scheduled_workout_id) + entry.queued_workout_ids {
                byRowID[id] = summary
            }
        }
        self.byRowID = byRowID
    }
}
