import Foundation
import Combine
import AuthKit

/// One workout of a scheduled week, as `APIClient.scheduleWeek` sends it.
struct ScheduleAssignment: Equatable {
    let workoutRootId: String
    let version: Int
    let dayInWeek: Int
    let date: String
}

/// The starter program step of onboarding (ADR 057, #2366): which Marketplace
/// programs fit the user's focus, and how week one goes on the calendar.
enum StarterPrograms {
    enum Choices: Equatable {
        case progressions([Progression])
        /// No progression fits, so single workouts are offered instead.
        case workouts([Workout])

        var isEmpty: Bool {
            switch self {
            case .progressions(let list): return list.isEmpty
            case .workouts(let list): return list.isEmpty
            }
        }
    }

    /// Progressions carry no focus of their own, so the focus is matched
    /// against the words their authors used.
    private static func keywords(for focus: TrainingFocus) -> [String] {
        switch focus {
        case .strength: return ["strength", "strong", "power", "5x5"]
        case .hypertrophy: return ["hypertrophy", "muscle", "bodybuilding", "size", "mass"]
        case .general: return ["general", "fitness", "health", "everyday", "beginner"]
        case .sport: return ["sport", "athlet", "performance", "conditioning"]
        }
    }

    static func matches(_ progression: Progression, focus: TrainingFocus) -> Bool {
        let text = [progression.name, progression.goal ?? "", progression.description ?? ""]
            .joined(separator: " ")
            .lowercased()
        return keywords(for: focus).contains { text.contains($0) }
    }

    /// Every progression with no focus; those matching the focus otherwise;
    /// the workouts when none do.
    static func choices(progressions: [Progression], workouts: [Workout], focus: TrainingFocus?) -> Choices {
        let matching = focus.map { focus in progressions.filter { matches($0, focus: focus) } } ?? progressions
        return matching.isEmpty ? .workouts(workouts) : .progressions(matching)
    }

    /// Week one's workouts from the start date, two days apart, as
    /// `ScheduleWeekSheet` defaults them.
    static func weekOneAssignments(
        for progression: Progression,
        startingOn start: Date,
        calendar: Calendar = .current
    ) -> [ScheduleAssignment] {
        let formatter = DateFormatter()
        formatter.calendar = calendar
        formatter.timeZone = calendar.timeZone
        formatter.locale = Locale(identifier: "en_US_POSIX")
        formatter.dateFormat = "yyyy-MM-dd"
        let first = calendar.startOfDay(for: start)
        return progression.entriesForWeek(1).enumerated().map { i, entry in
            let date = calendar.date(byAdding: .day, value: i * 2, to: first) ?? first
            return ScheduleAssignment(
                workoutRootId: entry.workoutRootId,
                version: entry.version,
                dayInWeek: i + 1,
                date: formatter.string(from: date)
            )
        }
    }
}

@MainActor
final class StarterProgramModel: ObservableObject {
    @Published private(set) var state = LoadState<StarterPrograms.Choices>()

    /// Workouts are fetched only when no progression fits.
    func load(
        focus: TrainingFocus?,
        fetchProgressions: () async throws -> [Progression],
        fetchWorkouts: () async throws -> [Workout]
    ) async {
        state.begin()
        let result: Result<StarterPrograms.Choices, Error>
        do {
            let progressions = try await fetchProgressions()
            var choices = StarterPrograms.choices(progressions: progressions, workouts: [], focus: focus)
            if case .workouts = choices {
                let workouts = try await fetchWorkouts()
                choices = .workouts(workouts)
            }
            result = .success(choices)
        } catch {
            result = .failure(error)
        }
        state.finish(result, isEmpty: \.isEmpty)
    }
}

/// What the starter step reads and writes, so UI tests can serve it without
/// the network.
struct StarterProgramService {
    var fetchProgressions: () async throws -> [Progression]
    var fetchWorkouts: () async throws -> [Workout]
    var enroll: (_ progressionId: String, _ startDate: String) async throws -> ProgressionEnrollment
    var scheduleWeek: (_ enrollmentId: String, _ weekNumber: Int, _ assignments: [ScheduleAssignment]) async throws -> Void
    /// Adds a Marketplace workout to the library and to this week's queue.
    var addWorkout: (Workout) async throws -> Void

    static let live = StarterProgramService(
        fetchProgressions: { try await APIClient.shared.fetchMarketplaceProgressions() },
        fetchWorkouts: { try await APIClient.shared.fetchMarketplaceWorkouts() },
        enroll: { try await APIClient.shared.createProgressionEnrollment(progressionId: $0, startDate: $1) },
        scheduleWeek: { enrollmentId, weekNumber, assignments in
            _ = try await APIClient.shared.scheduleWeek(
                enrollmentId: enrollmentId,
                weekNumber: weekNumber,
                assignments: assignments.map {
                    (workoutRootId: $0.workoutRootId, version: $0.version, dayInWeek: $0.dayInWeek, date: $0.date)
                }
            )
        },
        addWorkout: { workout in
            _ = try await APIClient.shared.addToWorkoutLibrary(workoutId: workout.id)
            _ = try await APIClient.shared.createQueuedWorkout(workoutId: workout.id, workoutName: workout.name)
        }
    )
}
