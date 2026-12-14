import Foundation

/// Scores how much work each body region got in a session, for the
/// "Muscles worked" diagram. Each completed set counts for its movement's
/// primary regions 1 and its secondary regions 0.5 (see `Movement.muscleRegions`).
enum MusclesWorked {
    /// Completed sets of one movement. A nil movement (an exercise without one)
    /// scores nothing.
    struct Work: Equatable {
        let movementId: String?
        let sets: Int
    }

    static let primaryWeight = 1.0
    static let secondaryWeight = 0.5

    /// One entry per movement the exercise's logged sets were done with: a
    /// slot's set counts for the option picked, otherwise the exercise's own
    /// movement.
    static func work(for exercise: WorkoutExercise, sets: [LoggedSet]) -> [Work] {
        var counts: [String?: Int] = [:]
        var order: [String?] = []
        for set in sets {
            let picked = set.chosenExerciseID.flatMap { id in
                exercise.options?.first { $0.exerciseId == id }?.movementId
            }
            let movementId = picked ?? exercise.movementId
            if counts[movementId] == nil { order.append(movementId) }
            counts[movementId, default: 0] += 1
        }
        return order.map { Work(movementId: $0, sets: counts[$0] ?? 0) }
    }

    /// Raw scores by body region.
    static func scores(_ work: [Work], movements: [Movement]) -> [String: Double] {
        let byID = Dictionary(movements.map { ($0.id, $0) }, uniquingKeysWith: { first, _ in first })
        var scores: [String: Double] = [:]
        for item in work where item.sets > 0 {
            guard let id = item.movementId, let movement = byID[id] else { continue }
            let regions = movement.muscleRegions
            for region in regions.primary { scores[region, default: 0] += primaryWeight * Double(item.sets) }
            for region in regions.secondary { scores[region, default: 0] += secondaryWeight * Double(item.sets) }
        }
        return scores
    }

    /// Scores as shares of the highest, so the hardest-worked region is 1.
    static func normalized(_ scores: [String: Double]) -> [String: Double] {
        guard let top = scores.values.max(), top > 0 else { return [:] }
        return scores.mapValues { $0 / top }
    }

    static func intensities(_ work: [Work], movements: [Movement]) -> [String: Double] {
        normalized(scores(work, movements: movements))
    }
}
