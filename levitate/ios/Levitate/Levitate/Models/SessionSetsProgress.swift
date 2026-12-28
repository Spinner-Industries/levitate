import Foundation

/// The bar above a workout in progress: the sets logged against the sets planned.
struct SessionSetsProgress {
    let logged: Int
    /// Nil when no exercise has a plan. Sets logged past an exercise's plan, or
    /// with none, count here too, so they never stand in for another
    /// exercise's sets still to do.
    let total: Int?

    init(exercises: [ExerciseExpansion.Candidate.Member]) {
        logged = exercises.reduce(0) { $0 + $1.loggedCount }
        let hasPlan = exercises.contains { ($0.plannedCount ?? 0) > 0 }
        total = hasPlan ? exercises.reduce(0) { $0 + max($1.loggedCount, $1.plannedCount ?? 0) } : nil
    }

    /// "2 of 6 sets", or just "2 sets" with nothing planned.
    var label: String {
        let noun = (total ?? logged) == 1 ? "set" : "sets"
        return total.map { "\(logged) of \($0) \(noun)" } ?? "\(logged) \(noun)"
    }

    /// How full the bar is, 0 to 1. With nothing planned it fills on the first set.
    var fraction: Double {
        Double(logged) / Double(max(1, total ?? logged))
    }
}
