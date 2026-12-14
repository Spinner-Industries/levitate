import Foundation

/// How a group runs the sides of its one-sided members (#3287): both sides of
/// each exercise in turn, or every left side and then every right side.
enum SupersetSideOrder: String, Codable, CaseIterable, Hashable {
    case perExercise = "per_exercise"
    case perSide = "per_side"

    var title: String {
        switch self {
        case .perExercise: return "Both sides of each exercise"
        case .perSide:     return "All left, then all right"
        }
    }

    init(from decoder: Decoder) throws {
        let rawValue = try decoder.singleValueContainer().decode(String.self)
        self = Self(rawValue: rawValue) ?? .perExercise
    }
}

/// A side order that decodes as `perExercise` when its key is absent.
@propertyWrapper
struct DefaultSideOrder: Codable, Hashable {
    var wrappedValue: SupersetSideOrder = .perExercise

    init() {}
    init(wrappedValue: SupersetSideOrder) { self.wrappedValue = wrappedValue }

    init(from decoder: Decoder) throws {
        wrappedValue = try decoder.singleValueContainer().decode(SupersetSideOrder.self)
    }

    func encode(to encoder: Encoder) throws {
        var container = encoder.singleValueContainer()
        try container.encode(wrappedValue)
    }
}

extension KeyedDecodingContainer {
    func decode(_ type: DefaultSideOrder.Type, forKey key: Key) throws -> DefaultSideOrder {
        try decodeIfPresent(type, forKey: key) ?? DefaultSideOrder()
    }
}

/// The order a superset runs in, step by step (#3288). With `perExercise` a
/// round is every member in turn, each doing both of its sides. With
/// `perSide` a round is two passes: every member's left side (a member with
/// no sides does all of it here, once), then the right side of each member
/// that logs each side. Each pass ends with the rest after round; the last
/// pass of the last round ends the group, as the last round does today.
///
/// Logging keeps its shape: one set per member per round. The left pass
/// writes the set with its right side at 0, as an unentered side is logged,
/// so a session ended between the passes keeps the left; the right pass
/// fills the right side of that same set.
enum GroupSideOrder {
    enum Side: Equatable, Hashable, Sendable {
        /// The whole exercise: both sides in turn, or its only side.
        case both
        case left
        case right

        /// Which pass of a round the step is in: 0 for the left (or only)
        /// pass, 1 for the right.
        var pass: Int { self == .right ? 1 : 0 }

        var title: String? {
            switch self {
            case .both:  return nil
            case .left:  return "Left side"
            case .right: return "Right side"
            }
        }
    }

    struct Step: Equatable, Hashable {
        let memberIndex: Int
        let round: Int
        let side: Side
    }

    enum Rest: Equatable {
        case betweenExercises
        case afterRound
        /// The group is done.
        case none
    }

    /// A member that does its two sides one at a time. A slot not picked yet
    /// counts as one, as the step counter counts it, because its laterality
    /// isn't known until then.
    static func logsEachSide(_ exercise: WorkoutExercise) -> Bool {
        !exercise.needsSlotPick && exercise.logsEachSide
    }

    /// Whether `group` runs a side at a time: it is set to, it is a superset
    /// (a Choose one group does one exercise), and a member has sides to run.
    static func runsPerSide(_ group: Superset, members: [WorkoutExercise]) -> Bool {
        group.groupKind != .choice && group.sideOrder == .perSide && members.contains(where: logsEachSide)
    }

    /// The group editor offers the side order only for a superset with a
    /// member that logs each side; anywhere else it would do nothing.
    static func offersSideOrder(kind: SupersetGroupKind, members: [WorkoutExercise]) -> Bool {
        kind != .choice && members.contains(where: logsEachSide)
    }

    /// The side order an edit saves: a Choose one group does one exercise, so
    /// it runs per exercise (the API refuses `perSide` for one).
    static func savedSideOrder(_ chosen: SupersetSideOrder, kind: SupersetGroupKind) -> SupersetSideOrder {
        kind == .choice ? .perExercise : chosen
    }

    /// Every step of `group`, in order.
    static func steps(_ group: Superset, members: [WorkoutExercise]) -> [Step] {
        let rounds = max(1, group.rounds)
        let perSide = runsPerSide(group, members: members)
        var steps: [Step] = []
        for round in 1...rounds {
            for (i, member) in members.enumerated() {
                steps.append(Step(memberIndex: i, round: round,
                                  side: perSide && logsEachSide(member) ? .left : .both))
            }
            guard perSide else { continue }
            for (i, member) in members.enumerated() where logsEachSide(member) {
                steps.append(Step(memberIndex: i, round: round, side: .right))
            }
        }
        return steps
    }

    /// The step after `step`, or nil when `step` ends the group (or isn't in it).
    static func next(after step: Step, in steps: [Step]) -> Step? {
        guard let i = steps.firstIndex(of: step), i + 1 < steps.count else { return nil }
        return steps[i + 1]
    }

    /// The step before `step`, or nil when `step` starts the group.
    static func previous(before step: Step, in steps: [Step]) -> Step? {
        guard let i = steps.firstIndex(of: step), i > 0 else { return nil }
        return steps[i - 1]
    }

    /// The rest that follows `step`: between exercises inside a pass, after
    /// round at the end of one, none once the group is done.
    static func rest(after step: Step, in steps: [Step]) -> Rest {
        guard steps.contains(step), let following = Self.next(after: step, in: steps) else { return .none }
        return following.round == step.round && following.side.pass == step.side.pass ? .betweenExercises : .afterRound
    }

    /// The rest after one side of a member in a You-lead session, where every
    /// pass ends on the after-round rest — the last one too, as every round
    /// does there.
    static func restInRound(afterMember memberIndex: Int, side: Side, group: Superset,
                            members: [WorkoutExercise]) -> Rest {
        let step = Step(memberIndex: memberIndex, round: 1, side: side)
        let round = steps(group, members: members).filter { $0.round == 1 }
        switch rest(after: step, in: round) {
        case .betweenExercises: return .betweenExercises
        case .afterRound, .none: return .afterRound
        }
    }

    /// How many rests of each kind the group runs, for the duration estimate.
    static func restCounts(_ group: Superset, members: [WorkoutExercise]) -> (betweenExercises: Int, afterRound: Int) {
        let all = steps(group, members: members)
        var between = 0
        var afterRound = 0
        for step in all {
            switch rest(after: step, in: all) {
            case .betweenExercises: between += 1
            case .afterRound: afterRound += 1
            case .none: break
            }
        }
        return (between, afterRound)
    }

    /// The side `member` is on in a You-lead session, where the user picks
    /// the card: its left until a left is logged and waits for its right
    /// (`awaitsRight`), then its right.
    static func side(of member: WorkoutExercise, group: Superset, members: [WorkoutExercise],
                     awaitsRight: Bool) -> Side {
        guard runsPerSide(group, members: members), logsEachSide(member) else { return .both }
        return awaitsRight ? .right : .left
    }

    /// The counter's units a group running a side at a time has done before
    /// `step`, one per side as `WorkoutSlot.units` counts them: the left pass
    /// is one unit per member, and the right pass follows all of it.
    static func unitsBefore(_ step: Step, members: [WorkoutExercise]) -> Int {
        let before = members.prefix(max(0, min(step.memberIndex, members.count)))
        guard step.side == .right else { return before.count }
        return members.count + before.filter(logsEachSide).count
    }

    /// `exercise` as one of its sides runs: pinned to that side, so it shows
    /// and logs one side, in the primary fields, as a one-sided exercise does.
    static func exercise(_ exercise: WorkoutExercise, on side: Side) -> WorkoutExercise {
        var pinned = exercise
        switch side {
        case .both:  return exercise
        case .left:  pinned.laterality = .left
        case .right: pinned.laterality = .right
        }
        return pinned
    }

    /// The left pass's set as it is written: its right side unentered (0),
    /// as a unilateral set logs a side not done.
    static func leftSet(_ set: LoggedSet) -> LoggedSet {
        var left = set
        left.rirRight = nil
        left.weightRight = 0
        left.repsRight = 0
        left.durationRight = 0
        left.distanceRight = 0
        return left
    }

    /// `left` with the right side done: `right` is the right pass's set,
    /// logged one-sided, so its values are in the primary fields. `left`
    /// keeps its id and what was snapshotted when it was logged. Without a
    /// left set (it was undone), the right side is logged on its own.
    static func addingRight(_ right: LoggedSet, to left: LoggedSet?) -> LoggedSet {
        var set = left ?? LoggedSet(
            reps: right.reps.map { _ in 0 }, weight: right.weight.map { _ in 0 }, weightUnit: right.weightUnit,
            durationSeconds: right.durationSeconds.map { _ in 0 }, distance: right.distance.map { _ in 0 },
            distanceUnit: right.distanceUnit, bandBrand: right.bandBrand, bandColor: right.bandColor, rir: nil
        )
        set.weightRight = right.weight ?? 0
        set.repsRight = right.reps ?? 0
        set.durationRight = right.durationSeconds ?? 0
        set.distanceRight = right.distance ?? 0
        set.rirRight = right.rir
        if left != nil, set.isWorking, set.terminationReason == left?.repOutcome.automaticReason {
            set.terminationReason = set.repOutcome.automaticReason
        }
        return set
    }

    /// `set` with its right side back to unentered, for undoing a right pass.
    static func removingRight(_ set: LoggedSet) -> LoggedSet {
        var left = leftSet(set)
        if left.isWorking, set.terminationReason == set.repOutcome.automaticReason {
            left.terminationReason = left.repOutcome.automaticReason
        }
        return left
    }
}
