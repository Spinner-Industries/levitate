import XCTest
@testable import Levitate

/// #2253: the figure reaches the workout cards — on the API's workout rows,
/// and on the rows built mid-session — and the detail screens add nothing
/// without one.
@MainActor
final class ExercisePoseTests: XCTestCase {
    private let squat = Pose.uiTestBackSquat
    private let hinge = Pose.uiTestHipHinge

    private func json(_ pose: Pose) throws -> String {
        String(decoding: try JSONEncoder().encode(pose), as: UTF8.self)
    }

    private func workoutExercise(pose: String?) throws -> WorkoutExercise {
        let field = pose.map { #""pose": \#($0),"# } ?? ""
        return try JSONDecoder().decode(WorkoutExercise.self, from: Data(#"""
        {"id": "we-1", "workout_id": "w-1", "movement_id": "hinge", "movement_name": "Hip Hinge",
         "exercise_name": "Romanian Deadlift", "exercise_type": "set", "section": "main", "section_id": null,
         "sort_order": 0, "is_bilateral": true, \#(field) "has_photo": false}
        """#.utf8))
    }

    private func movement(id: String, pose: Pose?) throws -> Movement {
        let field = try pose.map { #""pose": \#(try json($0)),"# } ?? ""
        return try JSONDecoder().decode(Movement.self, from: Data(#"""
        {"id": "\#(id)", "name": "Hip Hinge", "category": "Legs", "muscle_targeted": [], \#(field)
         "icon": "figure.strengthtraining.traditional", "is_custom": false, "catalog_status": "approved",
         "created_at": "2026-10-16T00:00:00Z", "has_photo": false}
        """#.utf8))
    }

    private func exercise(id: String, familyId: String?, pose: Pose?) throws -> Exercise {
        let family = familyId.map { #""family_id": "\#($0)", "family_name": "Romanian Deadlift","# } ?? ""
        var exercise = try JSONDecoder().decode(Exercise.self, from: Data(#"""
        {"id": "\#(id)", "name": "Romanian Deadlift", "movement_id": "hinge", "movement_name": "Hip Hinge",
         "exercise_type": "set", "resistance_type": "weight", "weight_type": "barbell", "laterality": "bilateral", \#(family)
         "is_custom": false, "catalog_status": "approved", "created_at": "2026-10-16T00:00:00Z"}
        """#.utf8))
        exercise.pose = pose
        return exercise
    }

    func testWorkoutExerciseDecodesItsPose() throws {
        XCTAssertEqual(try workoutExercise(pose: try json(squat)).pose, squat)
        XCTAssertNil(try workoutExercise(pose: nil).pose)
        XCTAssertNil(try workoutExercise(pose: "null").pose)
        // A pose this build can't draw leaves the row, without a figure.
        XCTAssertNil(try workoutExercise(pose: #"{"v": 2, "frames": []}"#).pose)
    }

    func testAnExerciseAddedMidSessionCarriesItsPose() throws {
        let session = SessionAdd(workoutId: "w-1", sectionId: nil, sortOrder: 0)
        XCTAssertEqual(session.exercise(try exercise(id: "rdl-bb", familyId: "rdl", pose: squat)).pose, squat)
    }

    func testASlotAddedMidSessionTakesItsLevelsPose() throws {
        let session = SessionAdd(workoutId: "w-1", sectionId: nil, sortOrder: 0)
        let catalog = [try exercise(id: "rdl-bb", familyId: "rdl", pose: squat),
                       try exercise(id: "other", familyId: nil, pose: hinge)]
        let movements = [try movement(id: "hinge", pose: hinge)]
        func slot(_ target: MovementSlotTarget) -> WorkoutExercise {
            session.slot(target, catalog: catalog, mine: [], movements: movements, muscles: [])
        }
        XCTAssertEqual(slot(.family(id: "rdl", name: "Romanian Deadlift", movementId: "hinge", movementName: "Hip Hinge")).pose, squat)
        XCTAssertEqual(slot(.movement(id: "hinge", name: "Hip Hinge")).pose, hinge)
        XCTAssertNil(slot(.movement(id: "press", name: "Horizontal Push")).pose)
        XCTAssertNil(slot(.bodyArea(["Hamstrings"])).pose)
    }

    func testPickingASlotsExerciseKeepsTheSlotsFigure() throws {
        // One figure per family: every equipment version shows it.
        var slot = try workoutExercise(pose: try json(squat))
        slot.slotKind = "family"
        let option = MovementSlotOption(exerciseId: "rdl-db", name: "Romanian Deadlift", equipmentType: "dumbbell",
                                        resistanceType: "weight", weightType: "dumbbell", laterality: .bilateral, isCustom: false)
        XCTAssertEqual(slot.resolvingSlot(choosing: option).pose, squat)
    }

    func testDetailPreviewIsCappedAt220Points() {
        XCTAssertEqual(PoseFigureCopy.previewHeight, 220)
        XCTAssertEqual(PoseFigureCopy.figureLabel("Romanian Deadlift"), "Romanian Deadlift figure")
        XCTAssertEqual(PoseFigureCopy.showPreviewLabel("Romanian Deadlift"), "Show how Romanian Deadlift moves")
    }

    // MARK: #2254 — list and picker rows

    private func option(id: String, familyId: String?, pose: Pose?, movementPose: Pose? = nil) -> MovementSlotOption {
        MovementSlotOption(exerciseId: id, name: "Romanian Deadlift", equipmentType: "barbell", resistanceType: "weight",
                           weightType: "barbell", laterality: .bilateral, isCustom: false, movementId: "hinge",
                           movementName: "Hip Hinge", familyId: familyId, familyName: familyId.map { _ in "Romanian Deadlift" },
                           pose: pose, movementPose: movementPose)
    }

    func testSlotOptionDecodesItsPoseAndTheMovementsPose() throws {
        func decode(_ extra: String) throws -> MovementSlotOption {
            try JSONDecoder().decode(MovementSlotOption.self, from: Data(#"""
            {"exercise_id": "rdl-bb", "name": "Romanian Deadlift", "equipment_type": "barbell", "is_bilateral": true,
             "is_custom": false \#(extra)}
            """#.utf8))
        }
        let both = try decode(#", "pose": \#(try json(squat)), "movement_pose": \#(try json(hinge))"#)
        XCTAssertEqual(both.pose, squat)
        XCTAssertEqual(both.movementPose, hinge)
        let none = try decode("")
        XCTAssertNil(none.pose)
        XCTAssertNil(none.movementPose)
        XCTAssertNil(try decode(#", "pose": {"v": 2}"#).pose)
    }

    func testOptionTreeRowsTakeTheirLevelsFigure() {
        let options = [option(id: "rdl-bb", familyId: "rdl", pose: squat, movementPose: hinge),
                       option(id: "rdl-db", familyId: "rdl", pose: squat, movementPose: hinge),
                       option(id: "loose", familyId: nil, pose: nil)]
        let families = SlotOptionTree.families(options)
        XCTAssertEqual(families.first { $0.id == "rdl" }?.pose, squat)
        // An exercise with no figure keeps its text row.
        XCTAssertNil(families.first { $0.id == "loose" }?.pose)
        XCTAssertEqual(SlotOptionTree.movements(options).first?.pose, hinge)
        XCTAssertNil(SlotOptionTree.movements([option(id: "loose", familyId: nil, pose: nil)]).first?.pose)
    }

    func testSlotEditorExercisesCarryTheirFigure() throws {
        let catalog = [try exercise(id: "rdl-bb", familyId: "rdl", pose: squat),
                       try exercise(id: "plain", familyId: nil, pose: nil)]
        XCTAssertEqual(MovementSlotExercise.of(familyId: "rdl", catalog: catalog, mine: []).map(\.pose), [squat])
        XCTAssertEqual(Set(MovementSlotExercise.of(movementId: "hinge", catalog: catalog, mine: []).map(\.pose)), [squat, nil])
    }

    func testSessionOptionsCarryTheExercisesAndMovementsFigures() throws {
        let catalog = [try exercise(id: "rdl-bb", familyId: "rdl", pose: squat)]
        XCTAssertEqual(MovementSlotOption(exercise: catalog[0]).pose, squat)
        let options = SessionAdd.options(for: .movement(id: "hinge", name: "Hip Hinge"), catalog: catalog, mine: [],
                                         movements: [try movement(id: "hinge", pose: hinge)], muscles: [])
        XCTAssertEqual(options.map(\.pose), [squat])
        XCTAssertEqual(options.map(\.movementPose), [hinge])
    }
}
