import Foundation
import AuthKit

/// This week's queue and scheduled workouts, loaded together by Home. Either fetch failing fails the load (ADR 057).
struct WeekPlan {
    var queued: [QueuedWorkout]
    var scheduled: [ScheduledWorkout]

    static func fetch() async throws -> WeekPlan {
        async let queued = APIClient.shared.listQueuedWorkouts()
        async let scheduled = APIClient.shared.fetchScheduledWorkouts()
        return try await WeekPlan(queued: queued, scheduled: scheduled)
    }

    /// Takes a queued workout out, returning what `restoreQueued` needs to put
    /// it back if the delete fails.
    mutating func removeQueued(id: String) -> (index: Int, item: QueuedWorkout)? {
        guard let index = queued.firstIndex(where: { $0.id == id }) else { return nil }
        return (index, queued.remove(at: index))
    }

    mutating func restoreQueued(_ removed: (index: Int, item: QueuedWorkout)) {
        guard !queued.contains(where: { $0.id == removed.item.id }) else { return }
        queued.insert(removed.item, at: min(removed.index, queued.count))
    }

    mutating func replaceQueued(_ item: QueuedWorkout) {
        guard let index = queued.firstIndex(where: { $0.id == item.id }) else { return }
        queued[index] = item
    }
}
