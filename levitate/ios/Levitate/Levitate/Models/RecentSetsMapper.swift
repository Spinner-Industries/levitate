import Foundation

enum RecentSetsMapper {
    static func map(_ sets: [SetLog]) -> [String: [SetLog]] {
        var result: [String: [SetLog]] = [:]
        for set in sets {
            let keys = [set.historyKey, set.exerciseID, nonBlank(set.movementName)]
                .compactMap { $0 }
            for key in Set(keys) {
                result[key, default: []].append(set)
            }
        }
        return result
    }

    /// The server's name-based history key: `name:` plus the trimmed, lowercased
    /// movement name. Looking a name up in this form as well as verbatim means
    /// history still matches when the exercise is titled "Back Squat" and the
    /// logged set says "back squat". Returns nil for a blank name.
    static func nameKey(_ name: String) -> String? {
        let trimmed = name.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        return trimmed.isEmpty ? nil : "name:\(trimmed)"
    }

    static func bestMap(_ sets: [SetLog]) -> [String: SetLog] {
        var result: [String: SetLog] = [:]
        for set in sets {
            let keys = [set.historyKey, set.exerciseID, nonBlank(set.movementName)]
                .compactMap { $0 }
            for key in keys {
                result[key] = set
            }
        }
        return result
    }

    static func lookupKeys(for exercise: WorkoutExercise, loggedMovementName: String,
                           isAlternative: Bool = false) -> [String] {
        // An alternative's history is under its own name: the exercise's
        // movement, name and id are the original's.
        if isAlternative {
            return [nameKey(loggedMovementName), nonBlank(loggedMovementName)].compactMap { $0 }
        }
        // A movement slot's history is the picked exercise's alone: the slot's id
        // and movement would match whatever was last done in it, on any equipment.
        if exercise.chosenExerciseId != nil {
            let names = [nameKey(loggedMovementName), nameKey(exercise.exerciseName),
                         nonBlank(loggedMovementName), nonBlank(exercise.exerciseName)].compactMap { $0 }
            var seen = Set<String>()
            return names.filter { seen.insert($0).inserted }
        }
        let candidates = [
            nameKey(loggedMovementName),
            exercise.movementId.map { "movement:\($0)" },
            nameKey(exercise.exerciseName),
            nameKey(exercise.movementName),
            "exercise:\(exercise.id)",
            exercise.id,
            nonBlank(loggedMovementName),
            nonBlank(exercise.exerciseName),
            nonBlank(exercise.movementName)
        ].compactMap { $0 }
        var seen = Set<String>()
        return candidates.filter { seen.insert($0).inserted }
    }

    /// The last session of an alternative switched to, found by its name alone.
    /// The keys in `lookupKeys` fall back to the planned exercise, whose sets
    /// say nothing about the alternative.
    static func sets(forAlternative name: String, in map: [String: [SetLog]]) -> [SetLog] {
        [nameKey(name), nonBlank(name)].compactMap { $0 }.lazy.compactMap { map[$0] }.first ?? []
    }

    static func bestMatch(
        for exercise: WorkoutExercise,
        loggedMovementName: String,
        in map: [String: SetLog]
    ) -> (set: SetLog, identity: String)? {
        bestMatch(for: exercise, loggedMovementName: loggedMovementName, in: map) { $0.historyKey }
            .map { (set: $0.value, identity: $0.identity) }
    }

    /// The record snapshot for the exercise, found by the same keys, in the same
    /// order, as its best set.
    static func bestMatch(
        for exercise: WorkoutExercise,
        loggedMovementName: String,
        isAlternative: Bool = false,
        in records: [String: ExerciseRecords]
    ) -> (records: ExerciseRecords, identity: String)? {
        bestMatch(for: exercise, loggedMovementName: loggedMovementName, isAlternative: isAlternative,
                  in: records) { $0.historyKey }
            .map { (records: $0.value, identity: $0.identity) }
    }

    static func recordsMap(_ records: [ExerciseRecords]) -> [String: ExerciseRecords] {
        Dictionary(records.map { ($0.historyKey, $0) }, uniquingKeysWith: { first, _ in first })
    }

    private static func bestMatch<Value>(
        for exercise: WorkoutExercise,
        loggedMovementName: String,
        isAlternative: Bool = false,
        in map: [String: Value],
        historyKey: (Value) -> String?
    ) -> (value: Value, identity: String)? {
        for key in lookupKeys(for: exercise, loggedMovementName: loggedMovementName, isAlternative: isAlternative) {
            if let value = map[key] {
                return (value, historyKey(value) ?? key)
            }
        }
        return nil
    }

    private static func nonBlank(_ value: String) -> String? {
        value.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty ? nil : value
    }
}

/// Caps record cards per session; a card counts once however many records it
/// carries.
struct PersonalBestAwardLimiter {
    static let maximumAwardsPerSession = 3

    private(set) var surfacedCount = 0

    mutating func shouldSurface(isPersonalBest: Bool) -> Bool {
        guard isPersonalBest, surfacedCount < Self.maximumAwardsPerSession else { return false }
        surfacedCount += 1
        return true
    }
}
