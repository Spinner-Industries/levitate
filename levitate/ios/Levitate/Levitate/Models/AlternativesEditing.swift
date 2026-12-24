import Foundation
import SwiftUI

// The workout exercise editor's Alternatives section (#158): the exercise's
// alternatives as edited, saved with the editor's Save button. A pick is
// saved as a link to that exercise (#156).

extension WorkoutExerciseAlternative {
    /// The name as shown, e.g. "Bench Press (Dumbbell)": a linked one's
    /// exercise with its equipment, else the name it was saved with.
    var displayName: String {
        guard let option = exercise?.option else { return movementName }
        return ExerciseNaming.displayName(option.name, resistanceType: option.resistanceType, weightType: option.weightType)
    }
}

extension WorkoutExercise {
    /// The workout page's tag for the alternatives, e.g. "or Bench Press
    /// (Dumbbell) or Floor Press"; nil when there are none.
    var alternativesTag: String? {
        guard let alternatives, !alternatives.isEmpty else { return nil }
        return "or " + alternatives.sorted { $0.sortOrder < $1.sortOrder }.map(\.displayName).joined(separator: " or ")
    }
}

struct AlternativesEditing {
    struct Row: Identifiable, Equatable {
        let id = UUID()
        var name: String
        var movementId: String
        var movementName: String
        /// The linked exercise; nil for one saved before links, or whose
        /// exercise was deleted.
        var exerciseId: String?
        /// How the linked exercise is logged; known only for a pick made in
        /// this editor.
        var exerciseType: String?
        var notes: String

        var isLinked: Bool { exerciseId != nil }
    }

    var rows: [Row]
    private let catalogExerciseId: String?
    private let saved: [WorkoutExerciseAlternativeBody]

    /// A movement, equipment or body-area slot takes no alternatives; the API
    /// rejects them.
    static func isOffered(for exercise: WorkoutExercise) -> Bool {
        !exercise.isSlot
    }

    init(exercise: WorkoutExercise) {
        catalogExerciseId = exercise.exerciseCatalogId
        rows = (exercise.alternatives ?? []).sorted { $0.sortOrder < $1.sortOrder }.map { alternative in
            Row(name: alternative.displayName, movementId: alternative.movementId,
                movementName: alternative.movementName, exerciseId: alternative.exercise?.option.exerciseId,
                exerciseType: nil, notes: alternative.notes ?? "")
        }
        saved = Self.body(rows)
    }

    /// Adds `pick` as a linked alternative, or links the unlinked row
    /// `replacing` to it in place. Returns why it was refused, if it was.
    mutating func add(_ pick: Exercise, exerciseType: String, replacing: Row.ID? = nil) -> String? {
        let name = pick.displayName
        if pick.id == catalogExerciseId { return "\(name) is this exercise." }
        if rows.contains(where: { $0.exerciseId == pick.id }) { return "\(name) is already an alternative." }
        if let reason = Self.typeMismatch(name, pickType: pick.exerciseType, exerciseType: exerciseType) { return reason }
        guard let movementId = pick.movementId else { return "\(name) has no movement, so it can't be an alternative." }
        let row = Row(name: name, movementId: movementId, movementName: pick.name, exerciseId: pick.id,
                      exerciseType: pick.exerciseType, notes: "")
        if let replacing, let index = rows.firstIndex(where: { $0.id == replacing }) {
            var replaced = row
            replaced.notes = rows[index].notes
            rows[index] = replaced
        } else {
            rows.append(row)
        }
        return nil
    }

    mutating func move(fromOffsets source: IndexSet, toOffset destination: Int) {
        rows.move(fromOffsets: source, toOffset: destination)
    }

    func canMove(_ id: Row.ID, by offset: Int) -> Bool {
        guard let index = rows.firstIndex(where: { $0.id == id }) else { return false }
        return rows.indices.contains(index + offset)
    }

    /// Moves one row up (-1) or down (1), for VoiceOver's actions.
    mutating func move(_ id: Row.ID, by offset: Int) {
        guard canMove(id, by: offset), let index = rows.firstIndex(where: { $0.id == id }) else { return }
        rows.swapAt(index, index + offset)
    }

    mutating func remove(atOffsets offsets: IndexSet) {
        rows.remove(atOffsets: offsets)
    }

    /// Why the save is refused: an alternative picked here is logged another
    /// way than `exerciseType`, the type it was then changed to.
    func mismatch(exerciseType: String) -> String? {
        rows.lazy.compactMap { row in
            row.exerciseType.flatMap { Self.typeMismatch(row.name, pickType: $0, exerciseType: exerciseType) }
        }.first
    }

    /// The list to save, replacing the stored one; nil when it is unchanged,
    /// so the save leaves it alone.
    var body: [WorkoutExerciseAlternativeBody]? {
        let current = Self.body(rows)
        return current == saved ? nil : current
    }

    private static func body(_ rows: [Row]) -> [WorkoutExerciseAlternativeBody] {
        rows.enumerated().map { index, row in
            let notes = row.notes.trimmingCharacters(in: .whitespacesAndNewlines)
            return WorkoutExerciseAlternativeBody(movement_id: row.movementId, movement_name: row.movementName,
                                                  sort_order: index, notes: notes.isEmpty ? nil : notes,
                                                  exercise_id: row.exerciseId)
        }
    }

    /// An alternative shares the original's planned sets, so it must be
    /// logged the same way: a timed hold can't stand in for a lift.
    private static func typeMismatch(_ name: String, pickType: String, exerciseType: String) -> String? {
        guard pickType != exerciseType else { return nil }
        return "\(name) is logged as \(WorkoutExercise.exerciseTypeLabel(pickType)), "
            + "not \(WorkoutExercise.exerciseTypeLabel(exerciseType)). An alternative shares this exercise's planned sets."
    }
}
