import XCTest
@testable import Levitate

/// #158: the workout exercise editor's Alternatives section adds, reorders,
/// annotates and removes an exercise's alternatives, and saves them with the
/// editor's other changes.
@MainActor
final class AlternativesEditingTests: XCTestCase {

    // MARK: - Listing

    func testListsTheAlternativesInOrderByNameWithEquipment() throws {
        let editing = AlternativesEditing(exercise: try benchPress())
        XCTAssertEqual(editing.rows.map(\.name), ["Bench Press (Dumbbell)", "Floor Press"])
        XCTAssertEqual(editing.rows.map(\.notes), ["Neutral grip", ""])
    }

    func testAnAlternativeSavedBeforeLinksIsNotLinked() throws {
        let editing = AlternativesEditing(exercise: try benchPress())
        XCTAssertTrue(editing.rows[0].isLinked)
        XCTAssertFalse(editing.rows[1].isLinked)
    }

    func testALinkWhoseExerciseWasDeletedIsNotLinked() throws {
        let exercise = try benchPress(alternatives: #"""
        [{"workout_exercise_id": "we-1", "movement_id": "push", "movement_name": "Cable Press",
          "sort_order": 0, "notes": null, "exercise_id": "gone"}]
        """#)
        let row = try XCTUnwrap(AlternativesEditing(exercise: exercise).rows.first)
        XCTAssertFalse(row.isLinked)
        XCTAssertEqual(row.name, "Cable Press")
    }

    func testTheWorkoutPageNamesALinkedAlternativeByItsExercise() throws {
        let alternatives = try XCTUnwrap(try benchPress().alternatives)
        XCTAssertEqual(alternatives.sorted { $0.sortOrder < $1.sortOrder }.map(\.displayName),
                       ["Bench Press (Dumbbell)", "Floor Press"])
    }

    /// #196: the workout page's tag, from the exercise as GET /my-workouts/{id}
    /// serves it: the linked exercise carries its pose and form cues too.
    func testTheWorkoutPageTagNamesALinkedAlternativeWithItsEquipment() throws {
        let exercise = try benchPress(alternatives: #"""
        [{"workout_exercise_id": "we-1", "movement_id": "push", "movement_name": "Bench Press",
          "sort_order": 0, "notes": null, "exercise_id": "db-bench",
          "exercise": {"exercise_id": "db-bench", "name": "Bench Press", "equipment_type": "dumbbell",
                       "resistance_type": "weight", "weight_type": "dumbbell", "is_bilateral": true,
                       "laterality": "bilateral", "is_custom": false,
                       "pose": {"frames": [{}, {}], "load": true, "trace": []},
                       "movement_notes": "Elbows tucked", "video_url": null,
                       "movement_instructions": ["Lie back", "Press up"]}}]
        """#)
        XCTAssertEqual(exercise.alternativesTag, "or Bench Press (Dumbbell)")
    }

    func testTheWorkoutPageTagListsTheAlternativesInOrder() throws {
        XCTAssertEqual(try benchPress().alternativesTag, "or Bench Press (Dumbbell) or Floor Press")
    }

    /// An alternative saved without its link is named as it was saved.
    func testTheWorkoutPageTagNamesAnUnlinkedAlternativeAsSaved() throws {
        let exercise = try benchPress(alternatives: #"""
        [{"workout_exercise_id": "we-1", "movement_id": "push", "movement_name": "Bench Press",
          "sort_order": 0, "notes": null}]
        """#)
        XCTAssertEqual(exercise.alternativesTag, "or Bench Press")
    }

    func testTheWorkoutPageShowsNoTagWithoutAlternatives() throws {
        XCTAssertNil(try benchPress(alternatives: "[]").alternativesTag)
    }

    // MARK: - Adding

    func testAddingAPickLinksItAtTheEnd() throws {
        var editing = AlternativesEditing(exercise: try benchPress())
        XCTAssertNil(editing.add(try pick(id: "kb-press", name: "Floor Press", weightType: "kettlebell"), exerciseType: "set"))
        let row = try XCTUnwrap(editing.rows.last)
        XCTAssertEqual(row.name, "Floor Press (Kettlebell)")
        XCTAssertEqual(row.exerciseId, "kb-press")
        XCTAssertTrue(row.isLinked)

        let body = try XCTUnwrap(editing.body)
        XCTAssertEqual(body.map(\.sort_order), [0, 1, 2])
        XCTAssertEqual(body.last?.exercise_id, "kb-press")
        XCTAssertEqual(body.last?.movement_id, "push")
        XCTAssertNil(body.last?.notes)
    }

    func testAPersonsOwnExerciseCanBeAdded() throws {
        var editing = AlternativesEditing(exercise: try benchPress())
        XCTAssertNil(editing.add(try pick(id: "mine", name: "Resisted Press", resistanceType: "band", isCustom: true),
                                 exerciseType: "set"))
        XCTAssertEqual(editing.rows.last?.name, "Resisted Press (Band)")
    }

    func testTheExerciseItselfCannotBeAdded() throws {
        var editing = AlternativesEditing(exercise: try benchPress())
        let rejection = editing.add(try pick(id: "bb-bench", name: "Bench Press"), exerciseType: "set")
        XCTAssertEqual(rejection, "Bench Press (Barbell) is this exercise.")
        XCTAssertEqual(editing.rows.count, 2)
    }

    func testAnAlternativeAlreadyOnTheListCannotBeAddedAgain() throws {
        var editing = AlternativesEditing(exercise: try benchPress())
        let rejection = editing.add(try pick(id: "db-bench", name: "Bench Press", weightType: "dumbbell"),
                                    exerciseType: "set")
        XCTAssertEqual(rejection, "Bench Press (Dumbbell) is already an alternative.")
        XCTAssertEqual(editing.rows.count, 2)
    }

    func testATimedHoldCannotStandInForASetsAndRepsLift() throws {
        var editing = AlternativesEditing(exercise: try benchPress())
        let rejection = editing.add(try pick(id: "plank", name: "Plank", exerciseType: "timer", resistanceType: "bodyweight"),
                                    exerciseType: "set")
        XCTAssertEqual(rejection, "Plank is logged as Timer, not Sets & Reps. An alternative shares this exercise's planned sets.")
        XCTAssertEqual(editing.rows.count, 2)
    }

    func testATimedHoldCanStandInForATimedHold() throws {
        var editing = AlternativesEditing(exercise: try benchPress())
        XCTAssertNil(editing.add(try pick(id: "plank", name: "Plank", exerciseType: "timer", resistanceType: "bodyweight"),
                                 exerciseType: "timer"))
    }

    func testAnExerciseWithoutAMovementCannotBeAdded() throws {
        var editing = AlternativesEditing(exercise: try benchPress())
        let rejection = editing.add(try pick(id: "loose", name: "Loose Press", movementId: nil), exerciseType: "set")
        XCTAssertEqual(rejection, "Loose Press (Barbell) has no movement, so it can't be an alternative.")
    }

    // MARK: - Replacing an unlinked alternative

    func testAnUnlinkedAlternativeCanBeReplacedWithARealExerciseInPlace() throws {
        var editing = AlternativesEditing(exercise: try benchPress(notes: "Pause on the chest"))
        let unlinked = editing.rows[1].id
        XCTAssertNil(editing.add(try pick(id: "floor", name: "Floor Press"), exerciseType: "set", replacing: unlinked))
        XCTAssertEqual(editing.rows.map(\.name), ["Bench Press (Dumbbell)", "Floor Press (Barbell)"])
        XCTAssertTrue(editing.rows[1].isLinked)
        XCTAssertEqual(editing.rows[1].notes, "Pause on the chest", "the note stays")
        XCTAssertEqual(editing.body?[1].exercise_id, "floor")
    }

    func testAReplacementFollowsTheSameRules() throws {
        var editing = AlternativesEditing(exercise: try benchPress())
        let unlinked = editing.rows[1].id
        XCTAssertNotNil(editing.add(try pick(id: "db-bench", name: "Bench Press", weightType: "dumbbell"),
                                    exerciseType: "set", replacing: unlinked))
        XCTAssertFalse(editing.rows[1].isLinked)
    }

    // MARK: - Reordering, notes and deleting

    func testReorderingRenumbersTheSortOrder() throws {
        var editing = AlternativesEditing(exercise: try benchPress())
        editing.move(fromOffsets: IndexSet(integer: 1), toOffset: 0)
        XCTAssertEqual(editing.rows.map(\.name), ["Floor Press", "Bench Press (Dumbbell)"])
        let body = try XCTUnwrap(editing.body)
        XCTAssertEqual(body.map(\.movement_name), ["Floor Press", "Bench Press"])
        XCTAssertEqual(body.map(\.sort_order), [0, 1])
        XCTAssertEqual(body.map(\.exercise_id), [nil, "db-bench"])
    }

    func testMovingUpAndDownForVoiceOver() throws {
        var editing = AlternativesEditing(exercise: try benchPress())
        let floor = editing.rows[1].id
        XCTAssertFalse(editing.canMove(floor, by: 1))
        XCTAssertTrue(editing.canMove(floor, by: -1))
        editing.move(floor, by: -1)
        XCTAssertEqual(editing.rows.first?.id, floor)
        editing.move(floor, by: -1)
        XCTAssertEqual(editing.rows.first?.id, floor, "already first")
    }

    func testNotesAreTrimmedAndABlankNoteIsNone() throws {
        var editing = AlternativesEditing(exercise: try benchPress())
        editing.rows[0].notes = "   "
        editing.rows[1].notes = " Elbows tucked \n"
        XCTAssertEqual(editing.body?.map(\.notes), [nil, "Elbows tucked"])
    }

    func testDeletingRemovesTheAlternative() throws {
        var editing = AlternativesEditing(exercise: try benchPress())
        editing.remove(atOffsets: IndexSet(integer: 0))
        let body = try XCTUnwrap(editing.body)
        XCTAssertEqual(body.map(\.movement_name), ["Floor Press"])
        XCTAssertEqual(body.map(\.sort_order), [0])
    }

    func testDeletingEveryAlternativeClearsThem() throws {
        var editing = AlternativesEditing(exercise: try benchPress())
        editing.remove(atOffsets: IndexSet(integersIn: 0..<2))
        XCTAssertEqual(editing.body?.count, 0, "an empty list, not nil, so the save clears them")
    }

    // MARK: - Saving

    func testUnchangedAlternativesAreNotSent() throws {
        let editing = AlternativesEditing(exercise: try benchPress())
        XCTAssertNil(editing.body, "the save leaves them as they are")
    }

    func testUndoingAChangeSendsNothing() throws {
        var editing = AlternativesEditing(exercise: try benchPress())
        editing.move(fromOffsets: IndexSet(integer: 1), toOffset: 0)
        editing.move(fromOffsets: IndexSet(integer: 1), toOffset: 0)
        XCTAssertNil(editing.body)
    }

    func testAnUnlinkedAlternativeIsSentByItsMovement() throws {
        var editing = AlternativesEditing(exercise: try benchPress())
        editing.rows[1].notes = "Hands narrow"
        let floor = try XCTUnwrap(editing.body?[1])
        XCTAssertEqual(floor.movement_id, "floor")
        XCTAssertEqual(floor.movement_name, "Floor Press")
        XCTAssertNil(floor.exercise_id)
        XCTAssertEqual(floor.notes, "Hands narrow")
    }

    func testTheRequestCarriesTheExerciseLink() throws {
        var editing = AlternativesEditing(exercise: try benchPress())
        editing.remove(atOffsets: IndexSet(integer: 1))
        let json = try JSONSerialization.jsonObject(with: try JSONEncoder().encode(XCTUnwrap(editing.body)))
        let first = try XCTUnwrap((json as? [[String: Any]])?.first)
        XCTAssertEqual(first["exercise_id"] as? String, "db-bench")
        XCTAssertEqual(first["movement_id"] as? String, "push")
        XCTAssertEqual(first["sort_order"] as? Int, 0)
        XCTAssertEqual(first["notes"] as? String, "Neutral grip")
    }

    /// #195: the exercise as the API returns it from the editor's save, field
    /// for field. Reopened, the editor lists the pick by its exercise, linked,
    /// and saving again leaves the link alone.
    func testASavedPickReopensLinked() throws {
        let saved = try JSONDecoder().decode(WorkoutExercise.self, from: Data(#"""
        {"id":"33da47cc-7b72-4f42-a9f0-d96352c8addd","workout_id":"5fceb4e9-aa45-458d-8a01-4e563d91aa41",
         "movement_id":null,"movement_name":"Back Squat","exercise_name":"Back Squat","exercise_type":"set",
         "section":"main","section_id":"b5b947af-087e-4b8e-add4-075997f4571f","sort_order":0,
         "suggested_sets":3,"suggested_reps":5,"resistance_type":"weight","weight_type":"barbell",
         "is_bilateral":true,"laterality":"bilateral","suggested_duration":null,"suggested_distance":null,
         "distance_unit":null,"rest_duration":null,"inter_side_rest_sec":null,"notes":null,"superset_id":null,
         "is_optional":false,"created_at":"2026-12-24T08:22:22.382856Z","movement_notes":null,"video_url":null,
         "has_photo":false,"movement_instructions":null,"catalog_exercise_id":null,"pose":null,
         "slot_kind":"exercise","family_id":null,"muscle_groups":null,"default_exercise_id":null,
         "excluded_exercise_ids":[],"sets":[],
         "alternatives":[{"workout_exercise_id":"33da47cc-7b72-4f42-a9f0-d96352c8addd",
           "movement_id":"4cfe943b-5a27-4fab-99e0-79a39091a498","movement_name":"Bench Press","sort_order":0,
           "notes":null,"exercise_id":"e043d861-321a-404d-aaab-b0e14032ff6e",
           "exercise":{"exercise_id":"e043d861-321a-404d-aaab-b0e14032ff6e","name":"Bench Press",
             "equipment_type":"dumbbell","resistance_type":"weight","weight_type":"dumbbell","is_bilateral":true,
             "laterality":"bilateral","is_custom":false,"movement_notes":"n","video_url":null,
             "movement_instructions":["a","b"]}}],
         "interval":null,"cardio":null}
        """#.utf8))
        let editing = AlternativesEditing(exercise: saved)
        let row = try XCTUnwrap(editing.rows.first)
        XCTAssertEqual(row.name, "Bench Press (Dumbbell)")
        XCTAssertEqual(row.exerciseId, "e043d861-321a-404d-aaab-b0e14032ff6e")
        XCTAssertTrue(row.isLinked)
        XCTAssertNil(editing.body, "saving again leaves the link as it is")
    }

    func testAnAlternativeAddedForAnotherLoggingTypeBlocksTheSave() throws {
        var editing = AlternativesEditing(exercise: try benchPress())
        XCTAssertNil(editing.add(try pick(id: "kb-press", name: "Floor Press", weightType: "kettlebell"), exerciseType: "set"))
        XCTAssertNil(editing.mismatch(exerciseType: "set"))
        // The type is then changed to Timer before saving.
        XCTAssertEqual(editing.mismatch(exerciseType: "timer"),
                       "Floor Press (Kettlebell) is logged as Sets & Reps, not Timer. An alternative shares this exercise's planned sets.")
    }

    // MARK: - Slots

    func testAMovementEquipmentOrBodyAreaSlotHasNoAlternatives() throws {
        XCTAssertTrue(AlternativesEditing.isOffered(for: try benchPress()))
        for kind in ["movement", "family", "body_area"] {
            XCTAssertFalse(AlternativesEditing.isOffered(for: try benchPress(slotKind: kind)), kind)
        }
    }

    // MARK: - Fixtures

    private func pick(id: String, name: String, movementId: String? = "push", exerciseType: String = "set",
                      resistanceType: String = "weight", weightType: String = "barbell",
                      isCustom: Bool = false) throws -> Exercise {
        let movement = movementId.map { #""\#($0)""# } ?? "null"
        return try JSONDecoder().decode(Exercise.self, from: Data(#"""
        {"id": "\#(id)", "name": "\#(name)", "movement_id": \#(movement), "movement_name": "Horizontal Push",
         "exercise_type": "\#(exerciseType)", "resistance_type": "\#(resistanceType)", "weight_type": "\#(weightType)",
         "is_bilateral": true, "is_custom": \#(isCustom), "catalog_status": "approved", "created_at": "2026-12-24T00:00:00Z"}
        """#.utf8))
    }

    private func benchPress(slotKind: String = "exercise", notes: String? = nil, alternatives: String? = nil) throws -> WorkoutExercise {
        let floorNotes = notes.map { #""\#($0)""# } ?? "null"
        let alternatives = alternatives ?? #"""
        [{"workout_exercise_id": "we-1", "movement_id": "floor", "movement_name": "Floor Press",
          "sort_order": 1, "notes": \#(floorNotes)},
         {"workout_exercise_id": "we-1", "movement_id": "push", "movement_name": "Bench Press",
          "sort_order": 0, "notes": "Neutral grip", "exercise_id": "db-bench",
          "exercise": {"exercise_id": "db-bench", "name": "Bench Press", "equipment_type": "dumbbell",
                       "resistance_type": "weight", "weight_type": "dumbbell", "is_bilateral": true,
                       "laterality": "bilateral", "is_custom": false}}]
        """#
        return try JSONDecoder().decode(WorkoutExercise.self, from: Data(#"""
        {"id": "we-1", "workout_id": "w-1", "movement_id": "push", "movement_name": "Bench Press",
         "exercise_name": "Bench Press", "exercise_type": "set", "section": "main", "section_id": null,
         "sort_order": 0, "is_bilateral": true, "has_photo": false, "slot_kind": "\#(slotKind)",
         "resistance_type": "weight", "weight_type": "barbell", "catalog_exercise_id": "bb-bench",
         "alternatives": \#(alternatives)}
        """#.utf8))
    }
}
