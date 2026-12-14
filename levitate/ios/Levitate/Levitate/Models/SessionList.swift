import Foundation

/// A You Lead session's list, derived from the session's own exercises and
/// groups (not the saved workout's), so a mid-session regroup (#3224, #3282)
/// changes what is shown and what is worked next.
struct SessionList {
    var sections: [WorkoutSection]
    var exercises: [WorkoutExercise]
    var supersets: [Superset]
    var defaultRest: Int

    enum Row {
        case exerciseCard(WorkoutExercise)
        case restPane(duration: Int, restID: String)
        case supersetGroup(Superset, [WorkoutExercise])

        var rowID: String {
            switch self {
            case .exerciseCard(let ex): return "card-\(ex.id)"
            case .restPane(_, let id): return "rest-\(id)"
            case .supersetGroup(let ss, _): return "ss-\(ss.id)"
            }
        }
    }

    /// The sections with anything in them, in order.
    var shownSections: [WorkoutSection] {
        let ordered = WorkoutSection.ordered(sections)
        return ordered.filter { section in
            exercises.contains {
                WorkoutSection.selectedID(in: ordered, sectionId: $0.sectionId, legacyName: $0.section) == section.id
            } || supersets.contains {
                WorkoutSection.selectedID(in: ordered, sectionId: $0.sectionId, legacyName: $0.section) == section.id
            }
        }
    }

    /// A section's rows: each group where its first member sits, every other
    /// exercise as a card and its rest pane.
    func rows(for section: WorkoutSection) -> [Row] {
        let ordered = WorkoutSection.ordered(sections)
        let sectionExercises = exercises.filter {
            WorkoutSection.selectedID(in: ordered, sectionId: $0.sectionId, legacyName: $0.section) == section.id
        }
        let sectionSupersets = supersets.filter {
            WorkoutSection.selectedID(in: ordered, sectionId: $0.sectionId, legacyName: $0.section) == section.id
        }
        let supersetMap = Dictionary(uniqueKeysWithValues: sectionSupersets.map { ($0.id, $0) })
        let sorted = sectionExercises.sorted { $0.sortOrder < $1.sortOrder }

        var rows: [Row] = []
        var visitedSupersets = Set<String>()

        for ex in sorted {
            if let ssId = ex.supersetId {
                guard !visitedSupersets.contains(ssId) else { continue }
                visitedSupersets.insert(ssId)
                let members = sorted.filter { $0.supersetId == ssId }
                if let ss = supersetMap[ssId], !members.isEmpty {
                    rows.append(.supersetGroup(ss, members))
                } else {
                    for m in members {
                        rows.append(.exerciseCard(m))
                        rows.append(.restPane(duration: m.restDuration ?? defaultRest, restID: m.id))
                    }
                }
            } else {
                rows.append(.exerciseCard(ex))
                rows.append(.restPane(duration: ex.restDuration ?? defaultRest, restID: ex.id))
            }
        }
        return rows
    }

    /// The row being worked: the first one, in display order, with planned
    /// sets still to log.
    func currentRowID(
        loggedCounts: [String: Int],
        selectedChoices: [String: String],
        skippedExerciseIDs: Set<String>,
        skippedSupersetIDs: Set<String>,
        skippedSectionIDs: Set<String>
    ) -> String? {
        let candidates = shownSections.flatMap { section -> [ExerciseExpansion.Candidate] in
            let sectionSkipped = skippedSectionIDs.contains(section.id)
            return rows(for: section).compactMap { row -> ExerciseExpansion.Candidate? in
                switch row {
                case .restPane:
                    return nil
                case .exerciseCard(let exercise):
                    return ExerciseExpansion.Candidate(
                        rowID: row.rowID,
                        isSkipped: sectionSkipped || skippedExerciseIDs.contains(exercise.id),
                        members: [ExerciseExpansion.Candidate.Member(
                            loggedCount: loggedCounts[exercise.id] ?? 0,
                            plannedCount: ExerciseExpansion.plannedSetCount(exercise, superset: nil)
                        )]
                    )
                case .supersetGroup(let superset, let members):
                    return ExerciseExpansion.groupCandidate(
                        rowID: row.rowID,
                        superset: superset,
                        members: members,
                        loggedCounts: loggedCounts,
                        selectedExerciseID: selectedChoices[superset.id],
                        skippedMemberIDs: skippedExerciseIDs,
                        isSkipped: sectionSkipped || skippedSupersetIDs.contains(superset.id)
                    )
                }
            }
        }
        return ExerciseExpansion.currentRowID(in: candidates)
    }
}
