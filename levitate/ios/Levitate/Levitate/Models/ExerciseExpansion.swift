import Foundation

/// Which exercise rows in a workout session start expanded. Only the current row —
/// the first one still being worked — is open by default; finished and upcoming
/// rows collapse. A row with no planned count can't be "finished", so it stays
/// open and never holds up the current row. A user's tap overrides either way.
enum ExerciseExpansion {
    /// One row in display order. A superset row lists every member; a choice group
    /// lists only the selected one.
    struct Candidate: Equatable {
        struct Member: Equatable {
            let loggedCount: Int
            let plannedCount: Int?
        }

        let rowID: String
        let isSkipped: Bool
        let members: [Member]

        var hasPlannedCount: Bool {
            members.contains { $0.plannedCount != nil }
        }

        var isFinished: Bool {
            members.allSatisfy { member in
                member.plannedCount.map { member.loggedCount >= $0 } ?? true
            }
        }
    }

    /// The number of sets planned for `exercise`: the superset's rounds inside a
    /// non-choice superset, otherwise the per-set prescription's row count or
    /// `suggestedSets`. Nil when nothing is planned.
    static func plannedSetCount(_ exercise: WorkoutExercise, superset: Superset?) -> Int? {
        if let superset, superset.groupKind != .choice {
            return max(1, superset.rounds)
        }
        if let rows = exercise.sets, !rows.isEmpty {
            return rows.count
        }
        return exercise.suggestedSets
    }

    /// A superset or choice group as one row. A superset counts every member that
    /// isn't skipped against its rounds; a choice group counts only the selected
    /// member, falling back to the first as `selectedChoiceExerciseID` does.
    static func groupCandidate(
        rowID: String,
        superset: Superset,
        members: [WorkoutExercise],
        loggedCounts: [String: Int],
        selectedExerciseID: String?,
        skippedMemberIDs: Set<String> = [],
        isSkipped: Bool
    ) -> Candidate {
        let active: [WorkoutExercise]
        if superset.groupKind == .choice {
            let selected = members.first { $0.id == selectedExerciseID } ?? members.first
            active = selected.map { [$0] } ?? []
        } else {
            active = members.filter { !skippedMemberIDs.contains($0.id) }
        }
        return Candidate(
            rowID: rowID,
            isSkipped: isSkipped || active.isEmpty,
            members: active.map {
                Candidate.Member(
                    loggedCount: loggedCounts[$0.id] ?? 0,
                    plannedCount: plannedSetCount($0, superset: superset)
                )
            }
        )
    }

    /// The first row that isn't skipped, has a planned count, and isn't finished;
    /// nil once everything is done.
    static func currentRowID(in rows: [Candidate]) -> String? {
        rows.first { !$0.isSkipped && $0.hasPlannedCount && !$0.isFinished }?.rowID
    }

    /// A collapsed row's target at a glance, e.g. "4×8 @ 135 lb", from the first
    /// working set of a per-set prescription or else the suggested reps/duration.
    /// Parts that aren't prescribed are left out; nil when nothing is.
    /// `includesWeight` is false for an alternative switched to: the planned
    /// weight is for the original exercise.
    static func targetLabel(_ exercise: WorkoutExercise, plannedCount: Int?, includesWeight: Bool = true) -> String? {
        let rows = exercise.sets ?? []
        let first = rows.first { $0.setType != "warmup" } ?? rows.first
        let amount: String?
        if let first {
            amount = first.prescriptionLabel == "—" ? nil : first.prescriptionLabel
        } else if let reps = exercise.suggestedReps {
            amount = "\(reps)"
        } else {
            amount = exercise.suggestedDuration.map { "\($0)s" }
        }
        let weight = includesWeight ? first?.targetWeightLabel : nil

        let volume: String?
        switch (plannedCount, amount) {
        case let (count?, amount?): volume = "\(count)×\(amount)"
        case let (count?, nil): volume = count == 1 ? "1 set" : "\(count) sets"
        case let (nil, amount?): volume = amount
        default: volume = nil
        }
        switch (volume, weight) {
        case let (volume?, weight?): return "\(volume) @ \(weight)"
        case let (volume?, nil): return volume
        case let (nil, weight?): return weight
        default: return nil
        }
    }

    /// Spoken progress for a collapsed row: "2 of 4 sets", "Finished", or "3 sets logged".
    static func progressDescription(loggedCount: Int, plannedCount: Int?) -> String {
        guard let plannedCount else {
            return loggedCount == 1 ? "1 set logged" : "\(loggedCount) sets logged"
        }
        if loggedCount >= plannedCount { return "Finished" }
        return "\(loggedCount) of \(plannedCount) sets"
    }

    static func isExpanded(
        rowID: String,
        currentRowID: String?,
        hasPlannedCount: Bool,
        overrides: [String: Bool]
    ) -> Bool {
        if let override = overrides[rowID] { return override }
        if !hasPlannedCount { return true }
        return rowID == currentRowID
    }
}
