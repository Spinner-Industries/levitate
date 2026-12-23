import Foundation

/// One best from `GET /records` (ADR 052): kg for weights, `s` for durations,
/// `m` for distances. Set records name their set; volume names its workout log.
struct PersonalRecordValue: Decodable, Equatable {
    let value: Double
    let unit: String
    var setId: String? = nil
    var workoutLogId: String? = nil
    var achievedAt: String? = nil

    enum CodingKeys: String, CodingKey {
        case value, unit
        case setId = "set_id"
        case workoutLogId = "workout_log_id"
        case achievedAt = "achieved_at"
    }
}

/// The most reps logged on one side at one kg weight.
struct RepLadderEntry: Decodable, Equatable {
    let weightKg: Double
    let reps: Int

    enum CodingKeys: String, CodingKey {
        case weightKg = "weight_kg"
        case reps
    }
}

/// Every record the server recognises for one history key. A record with no
/// history behind it is nil, and nothing fires for that kind.
struct ExerciseRecords: Decodable, Equatable {
    let historyKey: String
    let movementName: String
    var weight: PersonalRecordValue? = nil
    var e1rm: PersonalRecordValue? = nil
    var volume: PersonalRecordValue? = nil
    var duration: PersonalRecordValue? = nil
    var distance: PersonalRecordValue? = nil
    var repLadder: [RepLadderEntry] = []

    enum CodingKeys: String, CodingKey {
        case historyKey = "history_key"
        case movementName = "movement_name"
        case weight, e1rm, volume, duration, distance
        case repLadder = "rep_ladder"
    }

    init(historyKey: String, movementName: String, weight: PersonalRecordValue? = nil,
         e1rm: PersonalRecordValue? = nil, volume: PersonalRecordValue? = nil,
         duration: PersonalRecordValue? = nil, distance: PersonalRecordValue? = nil,
         repLadder: [RepLadderEntry] = []) {
        self.historyKey = historyKey
        self.movementName = movementName
        self.weight = weight
        self.e1rm = e1rm
        self.volume = volume
        self.duration = duration
        self.distance = distance
        self.repLadder = repLadder
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        historyKey = try c.decode(String.self, forKey: .historyKey)
        movementName = try c.decode(String.self, forKey: .movementName)
        weight = try c.decodeIfPresent(PersonalRecordValue.self, forKey: .weight)
        e1rm = try c.decodeIfPresent(PersonalRecordValue.self, forKey: .e1rm)
        volume = try c.decodeIfPresent(PersonalRecordValue.self, forKey: .volume)
        duration = try c.decodeIfPresent(PersonalRecordValue.self, forKey: .duration)
        distance = try c.decodeIfPresent(PersonalRecordValue.self, forKey: .distance)
        repLadder = try c.decodeIfPresent([RepLadderEntry].self, forKey: .repLadder) ?? []
    }
}

/// The kinds of record, in headline priority: when several fire on one set,
/// the first of them leads the card.
enum PersonalRecordKind: Int, CaseIterable, Comparable {
    case weight, e1rm, reps, volume, duration, distance

    static func < (lhs: Self, rhs: Self) -> Bool { lhs.rawValue < rhs.rawValue }

    var headline: String {
        switch self {
        case .weight: return "New max weight"
        case .e1rm: return "New best e1RM"
        case .reps: return "New rep record"
        case .volume: return "New session volume"
        case .duration: return "Longest time"
        case .distance: return "Longest distance"
        }
    }

    /// The spoken name, for VoiceOver.
    var spokenName: String {
        switch self {
        case .weight: return "max weight"
        case .e1rm: return "estimated one-rep max"
        case .reps: return "rep record"
        case .volume: return "session volume"
        case .duration: return "longest time"
        case .distance: return "longest distance"
        }
    }
}

/// The RIR-corrected estimated 1RM, mirroring the server's `db/e1rm.go`
/// exactly so a record always matches the number Progress shows (ADR 031).
enum EstimatedOneRepMax {
    static let maxRIR = 4
    static let maxEffectiveReps = 12

    static func estimate(weight: Double, reps: Int, rir: Int) -> Double {
        weight * (1 + Double(reps + rir) / 30)
    }

    /// One side's estimate, or nil when it doesn't qualify: RIR present and
    /// 0–4, at least one rep, effective reps ≤ 12, and a weight above zero.
    static func qualifying(weight: Double?, reps: Int?, rir: Int?) -> Double? {
        guard let weight, weight > 0, let reps, reps >= 1, let rir, rir >= 0, rir <= maxRIR,
              reps + rir <= maxEffectiveReps else { return nil }
        return estimate(weight: weight, reps: reps, rir: rir)
    }

    /// The set's best qualifying side, in its weight unit. Only working sets
    /// (or sets with no recorded type) count; a unilateral set is estimated
    /// per side.
    static func best(of set: LoggedSet) -> Double? {
        if let type = set.setType, type != "working" { return nil }
        if set.weightRight == nil && set.repsRight == nil && set.rirRight == nil {
            return qualifying(weight: set.weight, reps: set.reps, rir: set.rir)
        }
        let sides = [qualifying(weight: set.weight, reps: set.reps, rir: set.rir),
                     qualifying(weight: set.weightRight, reps: set.repsRight, rir: set.rirRight)]
        return sides.compactMap { $0 }.max()
    }
}

/// What the session has already logged per history key, so a set only beats
/// what came before it — history or earlier sets alike.
struct PersonalRecordSessionState {
    fileprivate var maximums: [String: [PersonalRecordKind: Double]] = [:]
    fileprivate var ladders: [String: [RepLadderEntry]] = [:]
    fileprivate var volumes: [String: Double] = [:]
    fileprivate var volumeAwarded: Set<String> = []
}

enum PersonalRecordDetector {
    /// Weight, e1RM, rep and volume records are for weighted set exercises
    /// (anything in a free-form session) — never bands.
    static func isEligible(exerciseType: String, resistanceType: String?, isFreeForm: Bool) -> Bool {
        (exerciseType == "set" || isFreeForm) && resistanceType != "band"
    }

    static func kilograms(_ weight: Double, unit: String) -> Double {
        unit.lowercased() == "lb" ? weight * 0.45359237 : weight
    }

    /// Metres per distance unit, as the server converts them; anything else
    /// can't be compared.
    static func metres(_ distance: Double, unit: String?) -> Double? {
        switch unit?.lowercased() {
        case "m": return distance
        case "km": return distance * 1000
        case "mi": return distance * 1609.344
        case "yd": return distance * 0.9144
        case "ft": return distance * 0.3048
        default: return nil
        }
    }

    /// Weights within this of each other count as the same rung of the rep
    /// ladder, so a 100 kg set and a 220 lb set compare.
    static let repTolerance = 0.25

    /// The records `set` beats, each with its value: kg for weight, e1RM and
    /// volume (the session's running total), reps for a rep record, seconds
    /// and metres. A kind fires only when the snapshot has history for it.
    /// The session state advances whether or not anything fires. A
    /// two-dumbbell set logged each side at the same reps is judged as its
    /// total, as the server counts it (`DumbbellTotal`).
    static func detect(
        _ logged: LoggedSet,
        exerciseType: String,
        resistanceType: String?,
        isFreeForm: Bool,
        twoDumbbells: Bool = false,
        records: ExerciseRecords,
        state: inout PersonalRecordSessionState
    ) -> [PersonalRecordKind: Double] {
        let set = twoDumbbells ? logged.joiningDumbbells() : logged
        let key = records.historyKey
        var hits: [PersonalRecordKind: Double] = [:]
        var maximums = state.maximums[key] ?? [:]

        func beat(_ kind: PersonalRecordKind, _ current: Double?, history: PersonalRecordValue?) {
            guard let current, current > 0, let history else { return }
            let previous = max(history.value, maximums[kind] ?? -.infinity)
            maximums[kind] = max(previous, current)
            if current > previous { hits[kind] = current }
        }

        if isEligible(exerciseType: exerciseType, resistanceType: resistanceType, isFreeForm: isFreeForm) {
            let left = set.weight.map { kilograms($0, unit: set.weightUnit) }
            let right = set.weightRight.map { kilograms($0, unit: set.weightUnit) }
            beat(.weight, [left, right].compactMap { $0 }.max(), history: records.weight)
            beat(.e1rm, EstimatedOneRepMax.best(of: set).map { kilograms($0, unit: set.weightUnit) }, history: records.e1rm)

            var ladder = state.ladders[key] ?? []
            if !records.repLadder.isEmpty {
                var bestReps: Int?
                for (weight, reps) in [(left, set.reps), (right, set.repsRight)] {
                    guard let weight, weight >= 0, let reps, reps >= 1 else { continue }
                    let comparable = (records.repLadder + ladder).filter { $0.weightKg >= weight - repTolerance }
                    if let most = comparable.map(\.reps).max(), reps > most {
                        bestReps = max(bestReps ?? 0, reps)
                    }
                }
                if let bestReps { hits[.reps] = Double(bestReps) }
            }
            for (weight, reps) in [(left, set.reps), (right, set.repsRight)] {
                if let weight, weight >= 0, let reps, reps >= 1 {
                    ladder.append(RepLadderEntry(weightKg: weight, reps: reps))
                }
            }
            state.ladders[key] = ladder

            let volume = (left ?? 0) * Double(set.reps ?? 0) + (right ?? 0) * Double(set.repsRight ?? 0)
            let total = (state.volumes[key] ?? 0) + volume
            state.volumes[key] = total
            if let history = records.volume, !state.volumeAwarded.contains(key), total > history.value {
                state.volumeAwarded.insert(key)
                hits[.volume] = total
            }
        }
        if exerciseType == "timer" {
            let seconds = [set.durationSeconds, set.durationRight].compactMap { $0 }.max()
            beat(.duration, seconds.map { Double($0) }, history: records.duration)
        }
        let distances = [set.distance, set.distanceRight].compactMap { $0 }
            .compactMap { metres($0, unit: set.distanceUnit) }
        beat(.distance, distances.max(), history: records.distance)

        state.maximums[key] = maximums
        return hits
    }
}

/// One record card: the headline record with its value in the user's unit,
/// and the other kinds the same set beat.
struct PersonalRecordEvent: Identifiable, Equatable {
    let id = UUID()
    let identity: String
    let exerciseName: String
    let headline: PersonalRecordKind
    /// In `unit`: the display weight unit for weight, e1RM and volume; "reps",
    /// "s", or the set's distance unit otherwise.
    let value: Double
    let unit: String
    let otherKinds: [PersonalRecordKind]

    /// Nil when nothing fired. `hits` is the detector's output; weights are
    /// shown in `weightUnit` and distances in `distanceUnit` (metres if nil).
    init?(hits: [PersonalRecordKind: Double], identity: String, exerciseName: String,
          weightUnit: String, distanceUnit: String?) {
        let kinds = hits.keys.sorted()
        guard let headline = kinds.first, let raw = hits[headline] else { return nil }
        self.identity = identity
        self.exerciseName = exerciseName
        self.headline = headline
        self.otherKinds = Array(kinds.dropFirst())
        switch headline {
        case .weight, .e1rm, .volume:
            value = PrescribedTarget.convert(raw, from: "kg", to: weightUnit)
            unit = weightUnit
        case .reps:
            value = raw
            unit = "reps"
        case .duration:
            value = raw
            unit = "s"
        case .distance:
            let factor = PersonalRecordDetector.metres(1, unit: distanceUnit)
            value = factor.map { raw / $0 } ?? raw
            unit = factor == nil ? "m" : (distanceUnit ?? "m")
        }
    }

    static func == (lhs: Self, rhs: Self) -> Bool { lhs.id == rhs.id }

    /// "140 kg", "8 reps", "2:30", "5.2 km".
    var valueText: String {
        switch headline {
        case .reps:
            return "\(Int(value)) reps"
        case .duration:
            let seconds = Int(value)
            return String(format: "%d:%02d", seconds / 60, seconds % 60)
        case .volume:
            let formatter = NumberFormatter()
            formatter.numberStyle = .decimal
            formatter.maximumFractionDigits = 0
            return "\(formatter.string(from: NSNumber(value: value)) ?? String(Int(value))) \(unit)"
        default:
            return "\(Bodyweight.formatted(value)) \(unit)"
        }
    }

    /// The card's first line: "New max weight · 185 lb".
    var title: String { "\(headline.headline) · \(valueText)" }

    /// `valueText` as VoiceOver should say it: "1:15" reads as "1 colon 15".
    private var spokenValueText: String {
        guard headline == .duration else { return valueText }
        let formatter = DateComponentsFormatter()
        formatter.allowedUnits = [.hour, .minute, .second]
        formatter.unitsStyle = .full
        return formatter.string(from: value) ?? valueText
    }

    /// "+2 more records", or nil when only the headline fired.
    var moreText: String? {
        switch otherKinds.count {
        case 0: return nil
        case 1: return "+1 more record"
        default: return "+\(otherKinds.count) more records"
        }
    }

    var accessibilityLabel: String {
        var label = "\(headline.headline) for \(exerciseName), \(spokenValueText)"
        if !otherKinds.isEmpty {
            label += ". Also: " + otherKinds.map(\.spokenName).joined(separator: ", ")
        }
        return label
    }
}

/// A session's record detection, shared by both workout modes: the snapshot
/// lookup and equipment guard, the detector, the card, and undo. It keeps the
/// sets it has judged so undoing one rebuilds the running bests without it —
/// App Leads' Back can undo a set that isn't the last one logged.
struct PersonalRecordTracker {
    private struct Entry {
        var set: LoggedSet
        let identity: String
        let exerciseName: String
        let exerciseType: String
        let resistanceType: String?
        let isFreeForm: Bool
        let twoDumbbells: Bool
        let records: ExerciseRecords
    }

    private(set) var state = PersonalRecordSessionState()
    private var entries: [Entry] = []

    /// Judges a set just committed to the session log and returns its card, if
    /// it beat anything. `recentSets` (latest-sets history) stands in for the
    /// equipment the records were set on: a family's versions share a name, so
    /// a slot whose last session wasn't all on the picked equipment is skipped.
    /// A set of an alternative is judged against its own records only (#153).
    mutating func commit(
        _ set: LoggedSet,
        for exercise: WorkoutExercise,
        loggedMovementName: String,
        exerciseName: String,
        isFreeForm: Bool,
        isAlternative: Bool = false,
        records: [String: ExerciseRecords],
        recentSets: [String: [SetLog]]
    ) -> PersonalRecordEvent? {
        guard let match = RecentSetsMapper.bestMatch(
            for: exercise, loggedMovementName: loggedMovementName, isAlternative: isAlternative, in: records
        ) else { return nil }
        if exercise.isSlot, exercise.chosenExerciseId != nil {
            let recent = recentSets[match.identity] ?? []
            if recent.isEmpty || FamilySlotHistory.sets(recent, for: exercise).count != recent.count { return nil }
        }
        let entry = Entry(set: set, identity: match.identity, exerciseName: exerciseName,
                          exerciseType: exercise.exerciseType, resistanceType: exercise.resistanceType,
                          isFreeForm: isFreeForm, twoDumbbells: exercise.usesTwoDumbbells, records: match.records)
        entries.append(entry)
        return PersonalRecordEvent(
            hits: Self.detect(entry, &state),
            identity: match.identity,
            exerciseName: exerciseName,
            weightUnit: set.weightUnit,
            distanceUnit: set.distanceUnit
        )
    }

    /// Forgets an undone set: the running bests are rebuilt from the sets that
    /// remain, so logging it again can fire again.
    mutating func undo(setID: UUID) {
        guard let index = entries.firstIndex(where: { $0.set.id == setID }) else { return }
        entries.remove(at: index)
        _ = rebuild(hitsFor: nil)
    }

    /// Re-judges a set edited in place (#2347): its entry takes the new values
    /// and the running bests are rebuilt in log order. Returns a card only for
    /// what the edit beat that the set hadn't already.
    mutating func revise(_ set: LoggedSet) -> PersonalRecordEvent? {
        guard let index = entries.firstIndex(where: { $0.set.id == set.id }) else { return nil }
        let before = rebuild(hitsFor: index)
        entries[index].set = set
        let after = rebuild(hitsFor: index)
        let gained = after.filter { kind, value in before[kind].map { value > $0 } ?? true }
        let entry = entries[index]
        return PersonalRecordEvent(hits: gained, identity: entry.identity, exerciseName: entry.exerciseName,
                                   weightUnit: set.weightUnit, distanceUnit: set.distanceUnit)
    }

    /// The exercises a record fell on this session, each once, in the order
    /// their first record fell; for the finish screen's share card (#2357).
    var recordExerciseNames: [String] {
        var state = PersonalRecordSessionState()
        var names: [String] = []
        for entry in entries {
            // Every entry is replayed, so the running bests match the session's.
            let hits = Self.detect(entry, &state)
            if !hits.isEmpty && !names.contains(entry.exerciseName) { names.append(entry.exerciseName) }
        }
        return names
    }

    /// Replays every entry from fresh session state; returns what the entry at `index` beat.
    private mutating func rebuild(hitsFor index: Int?) -> [PersonalRecordKind: Double] {
        state = PersonalRecordSessionState()
        var hits: [PersonalRecordKind: Double] = [:]
        for (i, entry) in entries.enumerated() {
            let entryHits = Self.detect(entry, &state)
            if i == index { hits = entryHits }
        }
        return hits
    }

    private static func detect(_ entry: Entry, _ state: inout PersonalRecordSessionState) -> [PersonalRecordKind: Double] {
        PersonalRecordDetector.detect(entry.set, exerciseType: entry.exerciseType, resistanceType: entry.resistanceType,
                                      isFreeForm: entry.isFreeForm, twoDumbbells: entry.twoDumbbells,
                                      records: entry.records, state: &state)
    }
}
