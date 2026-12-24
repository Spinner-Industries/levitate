import XCTest
@testable import Levitate

/// #156: an alternative linked to an exercise brings that exercise's
/// equipment, sides, weight steps, load picture, form cues, video and pose; an
/// unlinked one behaves as it did after #154.
@MainActor
final class LinkedAlternativeTests: XCTestCase {
    /// A two-dumbbell figure that survives the server's JSON: every frame
    /// carries the body's joints and both dumbbells, as `Pose` requires.
    private let dumbbells: Pose = {
        let frame = Pose.Frame(points: Dictionary(
            uniqueKeysWithValues: (Pose.Joint.body + Pose.Load.dumbbells.joints).map { ($0, SIMD3<Double>(0, 0, 0)) }))
        return Pose(a: frame, b: frame, load: .dumbbells, trace: [])
    }()

    // MARK: - Decoding

    func testALinkedAlternativeDecodesItsExercise() throws {
        let alternatives = try XCTUnwrap(try benchPress().alternatives)
        let linked = try XCTUnwrap(alternatives.first { $0.movementName == "Dumbbell Bench Press" })
        XCTAssertEqual(linked.exerciseId, "db-bench")
        let exercise = try XCTUnwrap(linked.exercise)
        XCTAssertEqual(exercise.option.exerciseId, "db-bench")
        XCTAssertEqual(exercise.option.equipmentType, "dumbbell")
        XCTAssertEqual(exercise.option.laterality, .unilateral)
        XCTAssertEqual(exercise.option.pose, dumbbells)
        XCTAssertEqual(exercise.videoURL, "https://example.com/db-bench.mp4")
        XCTAssertEqual(exercise.movementInstructions, ["Wrists stacked", "Press up and in"])
        XCTAssertEqual(exercise.movementNotes, "Control the bottom.")
    }

    func testAnAlternativeSavedBeforeLinksDecodesUnlinked() throws {
        let alternatives = try XCTUnwrap(try benchPress().alternatives)
        let old = try XCTUnwrap(alternatives.first { $0.movementName == "Floor Press" })
        XCTAssertNil(old.exerciseId)
        XCTAssertNil(old.exercise)
    }

    func testAnExerciseThisBuildCannotReadLeavesTheAlternativeUnlinked() throws {
        let alternative = try JSONDecoder().decode(WorkoutExerciseAlternative.self, from: Data(#"""
        {"workout_exercise_id": "we-1", "movement_id": "push", "movement_name": "Cable Press",
         "sort_order": 0, "notes": null, "exercise_id": "cable", "exercise": {"name": "Cable Press"}}
        """#.utf8))
        XCTAssertEqual(alternative.movementName, "Cable Press")
        XCTAssertNil(alternative.exercise)
    }

    func testALinkedAlternativeSurvivesADraftRoundTrip() throws {
        let alternative = try XCTUnwrap(try benchPress().linkedAlternative(named: "Dumbbell Bench Press"))
        let decoded = try JSONDecoder().decode(WorkoutExerciseAlternative.self,
                                               from: try JSONEncoder().encode(alternative))
        XCTAssertEqual(decoded.exerciseId, alternative.exerciseId)
        XCTAssertEqual(decoded.exercise, alternative.exercise)
    }

    // MARK: - Switching

    func testSwitchingToALinkedDumbbellAlternativeShowsDumbbellsNotPlates() throws {
        let original = try benchPress()
        XCTAssertEqual(LoadVisualKind(weightType: original.weightType), .bar)

        let switched = original.switched(to: "Dumbbell Bench Press")
        XCTAssertEqual(switched.weightType, "dumbbell")
        XCTAssertEqual(switched.resistanceType, "weight")
        XCTAssertEqual(LoadVisualKind(weightType: switched.weightType), .dumbbells)
        XCTAssertEqual(SetQuickFill.weightStep(unit: "lb", weightType: switched.weightType), 2.5,
                       "a dumbbell's weight steps, not a barbell's 5 lb")
        XCTAssertEqual(SetQuickFill.weightStep(unit: "lb", weightType: original.weightType), 5)
    }

    func testSwitchingToALinkedAlternativeTakesItsSidesAndName() throws {
        let switched = try benchPress().switched(to: "Dumbbell Bench Press")
        XCTAssertEqual(switched.laterality, .unilateral)
        XCTAssertTrue(switched.logsEachSide)
        XCTAssertEqual(switched.exerciseName, "Dumbbell Bench Press")
        XCTAssertEqual(switched.exerciseCatalogId, "db-bench")
        XCTAssertEqual(switched.pose, dumbbells)
        XCTAssertTrue(switched.usesTwoDumbbells)
    }

    func testSwitchingKeepsWhatLogsAndSwitchesBack() throws {
        let original = try benchPress()
        let switched = original.switched(to: "Dumbbell Bench Press")
        XCTAssertEqual(switched.id, original.id, "sets log against the planned exercise")
        XCTAssertEqual(switched.movementId, original.movementId)
        XCTAssertEqual(switched.movementName, original.movementName)
        XCTAssertEqual(switched.alternatives?.count, 2, "the trainee can switch again")
        XCTAssertNil(switched.chosenExerciseId, "not a slot pick")
    }

    func testThePlannedRepsStayAndThePlannedWeightIsLeftOut() throws {
        let original = try benchPress()
        XCTAssertEqual(original.sets?.first?.targetWeight, 185)
        let set = try XCTUnwrap(original.switched(to: "Dumbbell Bench Press").sets?.first)
        XCTAssertEqual(set.repsLo, 8)
        XCTAssertEqual(set.repsHi, 10)
        XCTAssertNil(set.targetWeight, "185 lb is the barbell's load")
        XCTAssertNil(PrescribedTarget.resolve(for: original.switched(to: "Dumbbell Bench Press"),
                                              setIndex: 0, weightUnit: "lb")?.weight)
    }

    func testAnUnlinkedAlternativeKeepsTheOriginalsEquipment() throws {
        let original = try benchPress()
        let switched = original.switched(to: "Floor Press")
        XCTAssertEqual(switched.weightType, "barbell")
        XCTAssertEqual(switched.laterality, original.laterality)
        XCTAssertEqual(switched.exerciseName, original.exerciseName)
        XCTAssertNil(original.linkedAlternative(named: "Floor Press"))
        XCTAssertNil(original.linkedAlternative(named: nil))
    }

    // MARK: - Form cues, video and pose

    func testALinkedAlternativeShowsItsOwnReference() throws {
        let reference = ExerciseReference(exercise: try benchPress(), selectedAlternative: "Dumbbell Bench Press")
        XCTAssertEqual(reference.videoURL, URL(string: "https://example.com/db-bench.mp4"))
        XCTAssertEqual(reference.instructions, ["Wrists stacked", "Press up and in"])
        XCTAssertEqual(reference.movementNotes, "Control the bottom.")
        XCTAssertEqual(reference.pose, dumbbells)
        XCTAssertEqual(reference.alternativeNotes, "Neutral grip")
    }

    func testTheCardsAlreadySwitchedExerciseShowsTheSameReference() throws {
        // The workout screen hands the card the switched exercise.
        let original = try benchPress()
        XCTAssertEqual(
            ExerciseReference(exercise: original.switched(to: "Dumbbell Bench Press"), selectedAlternative: "Dumbbell Bench Press"),
            ExerciseReference(exercise: original, selectedAlternative: "Dumbbell Bench Press")
        )
    }

    func testSwitchingBackRestoresTheOriginalsReference() throws {
        let original = try benchPress()
        let reference = ExerciseReference(exercise: original, selectedAlternative: nil)
        XCTAssertEqual(reference.videoURL, URL(string: "https://example.com/bench.mp4"))
        XCTAssertEqual(reference.instructions, ["Feet flat", "Lower to the chest"])
        XCTAssertEqual(reference.pose, Pose.uiTestBackSquat)
        XCTAssertNotEqual(ExerciseReference(exercise: original, selectedAlternative: "Dumbbell Bench Press"), reference)
    }

    func testAnUnlinkedAlternativeStillShowsNothingOfTheOriginals() throws {
        let reference = ExerciseReference(exercise: try benchPress(), selectedAlternative: "Floor Press")
        XCTAssertNil(reference.videoURL)
        XCTAssertEqual(reference.instructions, [])
        XCTAssertNil(reference.pose)
    }

    // MARK: - The card's title and Switch menu (#197)

    /// A barbell Back Squat whose alternative is the catalog's dumbbell
    /// "Bench Press", named without its implement, as the API serves it.
    private func backSquat() throws -> WorkoutExercise {
        try JSONDecoder().decode(WorkoutExercise.self, from: Data(#"""
        {"id": "we-2", "workout_id": "w-1", "movement_id": null, "movement_name": "Back Squat",
         "exercise_name": "Back Squat", "exercise_type": "set", "section": "main", "section_id": null,
         "sort_order": 0, "is_bilateral": true, "laterality": "bilateral", "has_photo": false,
         "resistance_type": "weight", "weight_type": "barbell", "movement_notes": null, "video_url": null,
         "movement_instructions": null, "catalog_exercise_id": null, "pose": null, "slot_kind": "exercise",
         "sets": [],
         "alternatives": [
           {"workout_exercise_id": "we-2", "movement_id": "press", "movement_name": "Bench Press",
            "sort_order": 0, "notes": null, "exercise_id": "db-bench",
            "exercise": {"exercise_id": "db-bench", "name": "Bench Press", "equipment_type": "dumbbell",
                         "resistance_type": "weight", "weight_type": "dumbbell", "is_bilateral": true,
                         "laterality": "bilateral", "is_custom": false, "movement_notes": null,
                         "video_url": null, "movement_instructions": null}},
           {"workout_exercise_id": "we-2", "movement_id": "floor", "movement_name": "Floor Press",
            "sort_order": 1, "notes": null}
         ]}
        """#.utf8))
    }

    func testSwitchingToALinkedDumbbellAlternativeTitlesTheCardWithItsEquipment() throws {
        let squat = try backSquat()
        XCTAssertEqual(squat.title(switchedTo: "Bench Press"), "Bench Press (Dumbbell)")
        // The workout screen hands the card the switched exercise.
        XCTAssertEqual(squat.switched(to: "Bench Press").title(switchedTo: "Bench Press"), "Bench Press (Dumbbell)")
    }

    func testSwitchingToALinkedDumbbellAlternativeLoadsDumbbells() throws {
        let switched = try backSquat().switched(to: "Bench Press")
        XCTAssertEqual(switched.weightType, "dumbbell")
        XCTAssertEqual(LoadVisualKind(weightType: switched.weightType), .dumbbells)
    }

    func testTheCardTitleUnswitchedOrOnAnUnlinkedAlternative() throws {
        let squat = try backSquat()
        XCTAssertEqual(squat.title(switchedTo: nil), "Back Squat (Barbell)")
        XCTAssertEqual(squat.title(switchedTo: "Floor Press"), "Floor Press")
    }

    func testTheSwitchMenuNamesEachAlternativeWithItsEquipment() throws {
        XCTAssertEqual(try backSquat().switchOptions(plannedTitle: "Back Squat"), [
            WorkoutExercise.SwitchOption(title: "Back Squat", name: nil),
            WorkoutExercise.SwitchOption(title: "Bench Press (Dumbbell)", name: "Bench Press"),
            WorkoutExercise.SwitchOption(title: "Floor Press", name: "Floor Press"),
        ])
    }

    /// Barbell and dumbbell versions share a name, so a dumbbell alternative
    /// of a barbell lift is told apart by its equipment, and picking it
    /// switches rather than reading as the planned lift.
    func testTheSwitchMenuTellsADumbbellAlternativeFromTheBarbellLiftItReplaces() throws {
        let lift = try backSquat()
        let options = lift.switchOptions(plannedTitle: "Bench Press")
        XCTAssertEqual(options.first, WorkoutExercise.SwitchOption(title: "Bench Press", name: nil))
        let dumbbell = try XCTUnwrap(options.first { $0.title == "Bench Press (Dumbbell)" })
        XCTAssertEqual(dumbbell.name, "Bench Press")
        XCTAssertEqual(lift.switched(to: dumbbell.name).weightType, "dumbbell")
    }

    // MARK: - Fixtures

    private func benchPress() throws -> WorkoutExercise {
        let squat = String(decoding: try JSONEncoder().encode(Pose.uiTestBackSquat), as: UTF8.self)
        let pair = String(decoding: try JSONEncoder().encode(dumbbells), as: UTF8.self)
        return try JSONDecoder().decode(WorkoutExercise.self, from: Data(#"""
        {"id": "we-1", "workout_id": "w-1", "movement_id": "push", "movement_name": "Bench Press",
         "exercise_name": "Bench Press", "exercise_type": "set", "section": "main", "section_id": null,
         "sort_order": 0, "is_bilateral": true, "laterality": "bilateral", "has_photo": false,
         "resistance_type": "weight", "weight_type": "barbell",
         "movement_notes": "Keep the shoulder blades pinned.",
         "video_url": "https://example.com/bench.mp4",
         "movement_instructions": ["Feet flat", "Lower to the chest"],
         "pose": \#(squat),
         "sets": [
           {"id": "s-1", "workout_exercise_id": "we-1", "set_index": 0, "set_type": "working",
            "reps_lo": 8, "reps_hi": 10, "target_weight": 185, "target_weight_unit": "lb", "created_at": ""}
         ],
         "alternatives": [
           {"workout_exercise_id": "we-1", "movement_id": "push", "movement_name": "Dumbbell Bench Press",
            "sort_order": 0, "notes": "Neutral grip", "exercise_id": "db-bench",
            "exercise": {"exercise_id": "db-bench", "name": "Dumbbell Bench Press", "equipment_type": "dumbbell",
                         "resistance_type": "weight", "weight_type": "dumbbell", "is_bilateral": false,
                         "laterality": "unilateral", "is_custom": false, "pose": \#(pair),
                         "movement_notes": "Control the bottom.", "video_url": "https://example.com/db-bench.mp4",
                         "movement_instructions": ["Wrists stacked", "Press up and in"]}},
           {"workout_exercise_id": "we-1", "movement_id": "floor", "movement_name": "Floor Press",
            "sort_order": 1, "notes": null}
         ]}
        """#.utf8))
    }
}
