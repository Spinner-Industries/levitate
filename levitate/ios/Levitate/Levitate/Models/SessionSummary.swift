import Foundation

/// The finish screen's totals (ADR 057, #2356): volume in the user's unit,
/// sets logged against the plan, and each exercise's volume.
struct SessionSummary {
    struct ExerciseVolume: Identifiable, Equatable {
        let id: String
        let name: String
        let volume: Double
    }

    /// Weight × reps over every set, both sides, in the user's unit.
    let volume: Double
    let setsLogged: Int
    /// Nil for a session with nothing planned (free form).
    let setsPlanned: Int?
    /// The exercises that moved any weight, in session order.
    let exercises: [ExerciseVolume]

    private static let kgPerLb = 0.45359237

    /// `exercises` is the whole session in order; `planned` the ones that came
    /// from the workout, which the plan is counted over.
    static func make(exercises: [WorkoutExercise], planned: [WorkoutExercise], supersets: [Superset],
                     logs: [String: [LoggedSet]], weightUnit: String) -> SessionSummary {
        let perExercise = exercises.flatMap { exercise -> [ExerciseVolume] in
            // Sets logged as an alternative get a row of their own, in the
            // order each name was first logged.
            var alternatives: [String?] = []
            var volumes: [String?: Double] = [:]
            for set in logs[exercise.id] ?? [] {
                let alternative = set.chosenName == exercise.slotLoggedName ? nil : set.chosenName
                if volumes[alternative] == nil { alternatives.append(alternative) }
                volumes[alternative, default: 0] += Self.volume(of: set, in: weightUnit)
            }
            return alternatives.compactMap { alternative -> ExerciseVolume? in
                guard let volume = volumes[alternative], volume > 0 else { return nil }
                guard let alternative else {
                    return ExerciseVolume(id: exercise.id, name: exercise.displayName, volume: volume)
                }
                return ExerciseVolume(id: "\(exercise.id)/\(alternative)", name: alternative, volume: volume)
            }
        }
        return SessionSummary(
            volume: perExercise.reduce(0) { $0 + $1.volume },
            setsLogged: exercises.reduce(0) { $0 + (logs[$1.id]?.count ?? 0) },
            setsPlanned: plannedSets(planned, supersets: supersets, logs: logs),
            exercises: perExercise
        )
    }

    /// One set's weight × reps, both sides, converted from its own unit. The
    /// same sum as the API's total_volume, so the comparison lines up; a set
    /// without a weight (bodyweight) or reps (timed) adds nothing.
    static func volume(of set: LoggedSet, in unit: String) -> Double {
        let left = (set.weight ?? 0) * Double(set.reps ?? 0)
        let right = (set.weightRight ?? 0) * Double(set.repsRight ?? 0)
        return convert(left + right, from: set.weightUnit, to: unit)
    }

    private static func convert(_ weight: Double, from: String, to: String) -> Double {
        switch (from.lowercased(), to.lowercased()) {
        case ("lb", "kg"): return weight * kgPerLb
        case ("kg", "lb"): return weight / kgPerLb
        default: return weight
        }
    }

    /// Each exercise's prescribed sets. A Choose one group counts the option
    /// done (else its first), and an optional exercise counts only when done.
    private static func plannedSets(_ planned: [WorkoutExercise], supersets: [Superset],
                                    logs: [String: [LoggedSet]]) -> Int? {
        let choiceGroupIDs = Set(supersets.filter { $0.groupKind == .choice }.map(\.id))
        let done: (WorkoutExercise) -> Bool = { !(logs[$0.id] ?? []).isEmpty }
        var counted: [WorkoutExercise] = []
        var seenGroups = Set<String>()
        for exercise in planned {
            if let group = exercise.supersetId, choiceGroupIDs.contains(group) {
                guard !seenGroups.contains(group) else { continue }
                seenGroups.insert(group)
                let options = planned.filter { $0.supersetId == group }
                if let pick = options.first(where: done) ?? options.first { counted.append(pick) }
            } else if !exercise.isOptional || done(exercise) {
                counted.append(exercise)
            }
        }
        let total = counted.reduce(0) { total, exercise in
            if let rows = exercise.sets, !rows.isEmpty { return total + rows.count }
            return total + (exercise.suggestedSets ?? 0)
        }
        return total > 0 ? total : nil
    }

    /// "3 of 4", or just "3" with nothing planned.
    var setsLabel: String {
        setsPlanned.map { "\(setsLogged) of \($0)" } ?? "\(setsLogged)"
    }

    static func volumeLabel(_ volume: Double, unit: String, locale: Locale = .current) -> String {
        "\(Int(volume.rounded()).formatted(.number.locale(locale))) \(unit)"
    }
}

/// This run against the last run of the same workout (#2356): volume,
/// duration and sets, each with which way it moved.
struct SessionComparison {
    struct Delta: Equatable {
        enum Direction: Equatable { case up, down, same }

        let difference: Double

        /// Under half a unit is no change: the labels round, and the API
        /// rounds its volume to a tenth.
        var direction: Direction {
            if abs(difference) < 0.5 { return .same }
            return difference > 0 ? .up : .down
        }

        private var sign: String { difference > 0 ? "+" : "−" }

        func volumeLabel(unit: String, locale: Locale = .current) -> String {
            guard direction != .same else { return "Same" }
            return sign + SessionSummary.volumeLabel(abs(difference), unit: unit, locale: locale)
        }

        var durationLabel: String {
            guard direction != .same else { return "Same" }
            let seconds = Int(abs(difference).rounded())
            let h = seconds / 3600, m = (seconds % 3600) / 60, s = seconds % 60
            let time = h > 0 ? String(format: "%d:%02d:%02d", h, m, s) : String(format: "%d:%02d", m, s)
            return sign + time
        }

        var setsLabel: String {
            guard direction != .same else { return "Same" }
            return sign + "\(Int(abs(difference).rounded()))"
        }
    }

    /// Nil when the previous log carries no volume (an older server).
    let volume: Delta?
    let duration: Delta
    let sets: Delta
    let previous: WorkoutLogSummary

    /// Nil with no previous run, so the screen hides the comparison.
    init?(volume: Double, durationSeconds: Int, sets: Int, previous: WorkoutLogSummary?, weightUnit: String) {
        guard let previous else { return nil }
        let previousVolume = weightUnit.lowercased() == "kg" ? previous.totalVolumeKg : previous.totalVolumeLb
        self.volume = previousVolume.map { Delta(difference: volume - $0) }
        self.duration = Delta(difference: Double(durationSeconds - previous.durationSeconds))
        self.sets = Delta(difference: Double(sets - previous.setCount))
        self.previous = previous
    }

    /// The newest log that isn't one this session just saved; `logs` come newest first.
    static func previousRun(in logs: [WorkoutLogSummary], excluding savedIDs: Set<String>) -> WorkoutLogSummary? {
        logs.first { !savedIDs.contains($0.id) }
    }
}
