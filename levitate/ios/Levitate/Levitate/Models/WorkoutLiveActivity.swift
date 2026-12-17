import ActivityKit
import Foundation

extension WorkoutActivityAttributes.ContentState {
    /// The session as the Live Activity shows it: the set being worked is the
    /// one after those logged, held at the planned count once they are all done.
    nonisolated static func session(exerciseName: String, setsLogged: Int, plannedSets: Int?,
                                    restEndsAt: Date?, now: Date = Date()) -> Self {
        let setCount = plannedSets.flatMap { $0 > 0 ? $0 : nil }
        let next = setsLogged + 1
        return Self(
            exerciseName: exerciseName,
            setNumber: setCount.map { min(next, $0) } ?? next,
            setCount: setCount,
            restEndsAt: restEndsAt.flatMap { $0 > now ? $0 : nil }
        )
    }
}

/// Starts, updates and ends the active workout's Live Activity. Every
/// call tolerates Live Activities being off or unavailable: nothing is shown
/// and the workout carries on.
final class WorkoutLiveActivity {
    static let shared = WorkoutLiveActivity()

    // Qualified: the app's own `Activity` (a ride, a day of climbing) shadows
    // ActivityKit's in this module.
    private var activity: ActivityKit.Activity<WorkoutActivityAttributes>?

    func start(workoutName: String, state: WorkoutActivityAttributes.ContentState) {
        end()
        // One left by a session the app never finished (it was killed mid-workout).
        let leftovers = ActivityKit.Activity<WorkoutActivityAttributes>.activities
        Task {
            for leftover in leftovers { await leftover.end(nil, dismissalPolicy: .immediate) }
        }
        guard ActivityAuthorizationInfo().areActivitiesEnabled else { return }
        activity = try? ActivityKit.Activity.request(
            attributes: WorkoutActivityAttributes(workoutName: workoutName),
            content: ActivityContent(state: state, staleDate: nil)
        )
    }

    func update(_ state: WorkoutActivityAttributes.ContentState) {
        guard let activity else { return }
        Task { await activity.update(ActivityContent(state: state, staleDate: nil)) }
    }

    func end() {
        guard let activity else { return }
        self.activity = nil
        Task { await activity.end(nil, dismissalPolicy: .immediate) }
    }
}
