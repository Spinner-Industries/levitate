import Foundation

/// One section of a You Lead session run in App Leads. The list
/// owns the session: its clock, draft, Live Activity and workout log. The
/// embedded run only logs sets and hands them back.
struct AppLeadsEmbedding {
    /// The session's sets so far, keyed by exercise ID.
    var logs: [String: [LoggedSet]]
    /// The session clock, so the header carries on from the list's.
    var elapsedSeconds = 0
    /// The sets whose left side a group run a side at a time logged and
    /// whose right is still to come. One set of IDs, handed in and
    /// back out with the logs, so neither view loses a right side.
    var awaitingRightSetIDs: Set<UUID> = []
    /// Called on every change to the run's sets, so the list's draft keeps
    /// them if the app dies before the run closes.
    var onLogsChanged: (_ logs: [String: [LoggedSet]], _ awaitingRightSetIDs: Set<UUID>) -> Void = { _, _ in }
    /// Called once as the run closes, with every set logged in the session,
    /// the sets still waiting for a right side, the rest still running, if
    /// any, and the run's session clock.
    var onReturn: (_ logs: [String: [LoggedSet]], _ awaitingRightSetIDs: Set<UUID>, _ rest: ReturnedRest?,
                   _ elapsedSeconds: Int) -> Void

    /// A rest handed back to the list, which shows it on the pane with the
    /// same ID (`SessionRest.afterSet` names them alike in both views).
    struct ReturnedRest: Equatable {
        let id: String
        let endsAt: Date
        let total: Int
    }
}

/// What App Leads does on its own account, by whether it runs the whole
/// workout or one section embedded in a You Lead session.
struct AppLeadsSessionPolicy: Equatable {
    let runsSetup: Bool
    let asksReadiness: Bool
    let startsAndEndsLiveActivity: Bool
    let writesDraft: Bool
    let savesWorkoutLog: Bool
    let finishTitle: String
    /// The all-done screen's line above the finish button.
    let allDoneMessage: String

    init(embedded: Bool) {
        runsSetup = !embedded
        asksReadiness = !embedded
        startsAndEndsLiveActivity = !embedded
        writesDraft = !embedded
        savesWorkoutLog = !embedded
        finishTitle = embedded ? "Back to list" : "Finish"
        allDoneMessage = embedded ? "Your sets are ready to go back to the list." : "Your workout is ready to save."
    }
}

enum AppLeadsSectionRun {
    struct Position: Equatable {
        var slotIndex: Int
        var memberIndex = 0
        var round = 1
        /// On the right pass of a group run a side at a time.
        var isRightPass = false
    }

    /// The first set not yet logged, walking slots in order and a superset
    /// round by round. Past the last slot when every set is logged. In a
    /// group run a side at a time, a round's left pass comes first, then
    /// its right: a set in `awaitingRight` has only its left side done.
    static func startPosition(slots: [WorkoutSlot], logs: [String: [LoggedSet]],
                              awaitingRight: Set<UUID> = []) -> Position {
        func logged(_ exercise: WorkoutExercise) -> Int { logs[exercise.id]?.count ?? 0 }
        func awaitsRight(_ exercise: WorkoutExercise, round: Int) -> Bool {
            guard let sets = logs[exercise.id], sets.indices.contains(round - 1) else { return false }
            return awaitingRight.contains(sets[round - 1].id)
        }
        for (index, slot) in slots.enumerated() {
            switch slot {
            case .single(let exercise):
                if logged(exercise) < plannedSets(exercise, in: nil) { return Position(slotIndex: index) }
            case .superset(let group, let members):
                let perSide = GroupSideOrder.runsPerSide(group, members: members)
                for round in 1...max(1, group.rounds) {
                    if let member = members.firstIndex(where: { logged($0) < round }) {
                        return Position(slotIndex: index, memberIndex: member, round: round)
                    }
                    if perSide, let member = members.firstIndex(where: {
                        GroupSideOrder.logsEachSide($0) && awaitsRight($0, round: round)
                    }) {
                        return Position(slotIndex: index, memberIndex: member, round: round, isRightPass: true)
                    }
                }
            case .choice(let group, let options):
                guard let picked = options.first(where: { logged($0) > 0 }) else {
                    return Position(slotIndex: index)
                }
                if logged(picked) < plannedSets(picked, in: group) { return Position(slotIndex: index) }
            }
        }
        return Position(slotIndex: slots.count)
    }

    /// The option already logged in each Choose one group, so the run opens
    /// on it rather than on the picker.
    static func loggedChoices(slots: [WorkoutSlot], logs: [String: [LoggedSet]]) -> [String: String] {
        var choices: [String: String] = [:]
        for case .choice(let group, let options) in slots {
            if let picked = options.first(where: { !(logs[$0.id] ?? []).isEmpty }) {
                choices[group.id] = picked.id
            }
        }
        return choices
    }

    static func isComplete(slots: [WorkoutSlot], logs: [String: [LoggedSet]], awaitingRight: Set<UUID> = []) -> Bool {
        startPosition(slots: slots, logs: logs, awaitingRight: awaitingRight).slotIndex >= slots.count
    }

    /// Whether a section is meant to be guided: more than half of its
    /// exercises, by count, are timer or interval exercises.
    static func prefersGuided(_ exercises: [WorkoutExercise]) -> Bool {
        let timed = exercises.filter { ["timer", "interval"].contains($0.exerciseType) }.count
        return timed * 2 > exercises.count
    }

    /// The list's logs with a run's taken for the section's exercises: the run
    /// started from them, so its sets, edits and removals all stand.
    static func merging(
        _ returned: [String: [LoggedSet]], into logs: [String: [LoggedSet]], sectionExerciseIDs: Set<String>
    ) -> [String: [LoggedSet]] {
        var merged = logs
        for id in sectionExerciseIDs { merged[id] = returned[id] }
        return merged
    }

    /// The list's waiting right sides with a run's taken for the section's
    /// exercises: the run started from the list's, so a right it did
    /// is no longer waiting, and a left it did is.
    static func mergingAwaitingRight(
        _ returned: Set<UUID>, into awaiting: Set<UUID>, logs: [String: [LoggedSet]], sectionExerciseIDs: Set<String>
    ) -> Set<UUID> {
        let sectionSetIDs = Set(sectionExerciseIDs.flatMap { logs[$0] ?? [] }.map(\.id))
        return awaiting.subtracting(sectionSetIDs).union(returned)
    }

    /// The session clock once a run returns: one clock, so whichever kept
    /// counting while the other was off screen.
    static func sessionClock(list: Int, run: Int) -> Int {
        max(list, run)
    }

    /// The rest pane in the list a returned rest belongs on. App Leads rests
    /// between the sides of a unilateral exercise too; the list shows that on
    /// the exercise's own pane.
    static func listRestID(_ restID: String) -> String {
        restID.hasPrefix("interside-") ? String(restID.dropFirst("interside-".count)) : restID
    }

    /// The first section after `sectionID` that still has sets to log,
    /// wrapping round to the top.
    static func nextSectionID(after sectionID: String, in orderedIDs: [String], hasUnloggedSets: (String) -> Bool) -> String? {
        guard let index = orderedIDs.firstIndex(of: sectionID) else { return orderedIDs.first(where: hasUnloggedSets) }
        let rest = orderedIDs[(index + 1)...] + orderedIDs[..<index]
        return rest.first(where: hasUnloggedSets)
    }

    /// How a section header's play button is drawn, or nil for none: the
    /// coach's choice of mode wins over the timer-heavy hint.
    enum PlayButtonStyle: Equatable {
        case outlined, filled, guided
    }

    static func playButtonStyle(sessionMode: String?, exercises: [WorkoutExercise]) -> PlayButtonStyle? {
        switch sessionMode {
        case WorkoutSection.selfPaced: return nil
        case WorkoutSection.guided: return .guided
        default: return prefersGuided(exercises) ? .filled : .outlined
        }
    }

    /// What the list knows of a section when deciding whether a Guided one
    /// has been reached.
    struct SectionState: Equatable {
        let id: String
        var sessionMode: String? = nil
        var isOptional = false
        var isSkipped = false
        var hasUnloggedSets = true
    }

    /// The Guided section to offer now, in order: the first one with sets
    /// left, not skipped and not offered before, once every section ahead of
    /// it is done, skipped or optional.
    static func guidedSectionToOffer(_ sections: [SectionState], offered: Set<String>) -> String? {
        for section in sections {
            if section.sessionMode == WorkoutSection.guided, !section.isSkipped, section.hasUnloggedSets,
               !offered.contains(section.id) {
                return section.id
            }
            if !section.isSkipped && !section.isOptional && section.hasUnloggedSets { return nil }
        }
        return nil
    }

    /// An exercise with no prescribed sets counts as done after one.
    private static func plannedSets(_ exercise: WorkoutExercise, in group: Superset?) -> Int {
        max(1, ExerciseExpansion.plannedSetCount(exercise, superset: group) ?? 1)
    }
}
