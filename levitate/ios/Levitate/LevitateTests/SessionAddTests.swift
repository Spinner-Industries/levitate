import XCTest
@testable import Levitate

/// #2205: adding mid-session uses the edit-workout drill-down (ADR 042), but
/// each level builds a session-only row instead of saving to the workout.
final class SessionAddTests: XCTestCase {
    private let session = SessionAdd(workoutId: "workout-1", sectionId: "section-main", sortOrder: 7)

    private func muscles() throws -> [Muscle] {
        try JSONDecoder().decode([Muscle].self, from: Data(#"""
        [{"id": "1", "name": "Biceps Femoris", "muscle_group": "Hamstrings"},
         {"id": "2", "name": "Pectoralis Major", "muscle_group": "Chest"}]
        """#.utf8))
    }

    private func movement(id: String, name: String, primary: String) throws -> Movement {
        try JSONDecoder().decode(Movement.self, from: Data(#"""
        {"id": "\#(id)", "name": "\#(name)", "category": "Legs", "muscle_targeted": [],
         "muscle_links": [{"name": "\#(primary)", "is_primary": true}],
         "icon": "figure.strengthtraining.traditional", "is_custom": false, "catalog_status": "approved",
         "created_at": "2026-10-16T00:00:00Z", "has_photo": false}
        """#.utf8))
    }

    private func movements() throws -> [Movement] {
        [try movement(id: "hinge", name: "Hip Hinge", primary: "Biceps Femoris"),
         try movement(id: "press", name: "Horizontal Push", primary: "Pectoralis Major")]
    }

    private func exercise(id: String, name: String, movementId: String, movementName: String = "Hip Hinge",
                          exerciseType: String = "set", weightType: String = "barbell",
                          familyId: String? = nil, familyName: String? = nil, isCustom: Bool = false,
                          laterality: String = "bilateral") throws -> Exercise {
        let family = familyId.map { #""family_id": "\#($0)", "family_name": "\#(familyName ?? name)","# } ?? ""
        return try JSONDecoder().decode(Exercise.self, from: Data(#"""
        {"id": "\#(id)", "name": "\#(name)", "movement_id": "\#(movementId)", "movement_name": "\#(movementName)",
         "exercise_type": "\#(exerciseType)", "suggested_sets": 4, "suggested_reps": 6,
         "resistance_type": "weight", "weight_type": "\#(weightType)", "laterality": "\#(laterality)", \#(family)
         "is_custom": \#(isCustom), "catalog_status": "approved", "created_at": "2026-10-16T00:00:00Z"}
        """#.utf8))
    }

    private func catalog() throws -> [Exercise] {
        [try exercise(id: "rdl-bb", name: "Romanian Deadlift", movementId: "hinge", familyId: "rdl"),
         try exercise(id: "rdl-db", name: "Romanian Deadlift", movementId: "hinge", weightType: "dumbbell", familyId: "rdl"),
         try exercise(id: "hold", name: "Hinge Hold", movementId: "hinge", exerciseType: "timer"),
         try exercise(id: "bench", name: "Bench Press", movementId: "press", movementName: "Horizontal Push")]
    }

    private func mine() throws -> [Exercise] {
        [try exercise(id: "good-morning", name: "Good Morning", movementId: "hinge", isCustom: true)]
    }

    private func slot(_ target: MovementSlotTarget) throws -> WorkoutExercise {
        session.slot(target, catalog: try catalog(), mine: try mine(), movements: try movements(), muscles: try muscles(),
                     id: "added-1")
    }

    // MARK: Exact exercise

    func testExactExerciseIsAPlainSessionRowAtTheEnd() throws {
        let added = session.exercise(try exercise(id: "bench", name: "Bench Press", movementId: "press",
                                                  movementName: "Horizontal Push"), id: "added-1")
        XCTAssertEqual(added.id, "added-1")
        XCTAssertEqual(added.workoutId, "workout-1")
        XCTAssertFalse(added.isSlot)
        XCTAssertEqual(added.exerciseName, "Bench Press")
        XCTAssertEqual(added.movementName, "Horizontal Push")
        XCTAssertEqual(added.exerciseCatalogId, "bench")
        XCTAssertEqual(added.section, "main")
        XCTAssertEqual(added.sectionId, "section-main")
        XCTAssertEqual(added.sortOrder, 7)
        XCTAssertEqual(added.suggestedSets, 4)
        XCTAssertEqual(added.suggestedReps, 6)
        XCTAssertNil(added.supersetId)
    }

    // #3360: a hold like Plank was split into L and R sides once added.
    func testExactExerciseKeepsItsLaterality() throws {
        let plank = session.exercise(try exercise(id: "plank", name: "Plank", movementId: "anti-ext",
                                                  movementName: "Anti-Extension", exerciseType: "timer"))
        XCTAssertEqual(plank.laterality, .bilateral)
        XCTAssertTrue(plank.isBilateral)

        let lunge = session.exercise(try exercise(id: "lunge", name: "Split Squat", movementId: "lunge",
                                                  laterality: "unilateral"))
        XCTAssertEqual(lunge.laterality, .unilateral)
    }

    // #3361: an added exercise logs as the catalog says, so a bilateral
    // Push-Up takes one reps field, not L and R rows.
    func testAddedBodyweightExerciseKeepsOneSide() throws {
        let pushUp = session.exercise(try exercise(id: "push-up", name: "Push-Up", movementId: "press",
                                                   movementName: "Horizontal Press", weightType: "bodyweight"))
        XCTAssertEqual(pushUp.laterality, .bilateral)

        let split = session.exercise(try exercise(id: "bss", name: "Bulgarian Split Squat", movementId: "lunge",
                                                  movementName: "Lunge", weightType: "dumbbell",
                                                  laterality: "unilateral"))
        XCTAssertEqual(split.laterality, .unilateral)
    }

    // MARK: Slots

    func testMovementSlotOffersEveryExerciseOfTheMovement() throws {
        let added = try slot(.movement(id: "hinge", name: "Hip Hinge"))
        XCTAssertTrue(added.isMovementSlot)
        XCTAssertTrue(added.needsSlotPick)
        XCTAssertEqual(added.id, "added-1")
        XCTAssertEqual(added.movementId, "hinge")
        XCTAssertEqual(added.movementName, "Hip Hinge")
        XCTAssertEqual(added.exerciseName, "Hip Hinge")
        XCTAssertEqual(added.exerciseType, "set")
        XCTAssertEqual(added.section, "main")
        XCTAssertEqual(added.sortOrder, 7)
        // By name, as the server orders them; the user's own included, the timer too.
        XCTAssertEqual(added.options?.map(\.exerciseId), ["good-morning", "hold", "rdl-bb", "rdl-db"])
        let rdl = try XCTUnwrap(added.options?.first { $0.exerciseId == "rdl-db" })
        XCTAssertEqual(rdl.movementId, "hinge")
        XCTAssertEqual(rdl.familyId, "rdl")
        XCTAssertEqual(rdl.familyName, "Romanian Deadlift")
        XCTAssertEqual(rdl.equipmentType, "dumbbell")
        XCTAssertTrue(added.options?.first?.isCustom ?? false)
    }

    func testFamilySlotOffersTheFamilysEquipmentVersions() throws {
        let added = try slot(.family(id: "rdl", name: "Romanian Deadlift", movementId: "hinge", movementName: "Hip Hinge"))
        XCTAssertTrue(added.isFamilySlot)
        XCTAssertEqual(added.familyId, "rdl")
        XCTAssertEqual(added.exerciseName, "Romanian Deadlift")
        XCTAssertEqual(added.movementId, "hinge")
        XCTAssertEqual(added.movementName, "Hip Hinge")
        XCTAssertEqual(added.options?.map(\.exerciseId), ["rdl-bb", "rdl-db"])
        XCTAssertEqual(added.displayName, "Romanian Deadlift — any equipment")
    }

    func testBodyAreaSlotOffersSetExercisesOfItsMovements() throws {
        let added = try slot(.bodyArea(["Hamstrings"]))
        XCTAssertTrue(added.isBodyAreaSlot)
        XCTAssertNil(added.movementId)
        XCTAssertEqual(added.muscleGroups, ["Hamstrings"])
        XCTAssertEqual(added.movementName, "Hamstrings")
        // The timer and the other movement's bench press are left out.
        XCTAssertEqual(added.options?.map(\.exerciseId), ["good-morning", "rdl-bb", "rdl-db"])
        XCTAssertEqual(added.options?.first?.movementName, "Hip Hinge")
    }

    func testASessionSlotResolvesAndChangesLikeAPlannedOne() throws {
        let added = try slot(.movement(id: "hinge", name: "Hip Hinge")).resolvingSlotSelection()
        XCTAssertEqual(added.chosenExerciseId, "good-morning", "opens on the first option")
        XCTAssertEqual(added.slotLoggedName, "Good Morning")
        let changed = added.resolvingSlot(choosing: try XCTUnwrap(added.options?.last))
        XCTAssertEqual(changed.id, "added-1", "sets keep logging against the session row")
        XCTAssertEqual(changed.chosenExerciseId, "rdl-db")
        XCTAssertEqual(changed.weightType, "dumbbell")
        XCTAssertEqual(changed.slotSubtitle, "Any Hip Hinge")
    }

    func testEachAddGetsItsOwnId() throws {
        let bench = try exercise(id: "bench", name: "Bench Press", movementId: "press")
        XCTAssertNotEqual(session.exercise(bench).id, session.exercise(bench).id)
        let hinge = MovementSlotTarget.movement(id: "hinge", name: "Hip Hinge")
        XCTAssertNotEqual(session.slot(hinge, catalog: [], mine: [], movements: [], muscles: []).id,
                          session.slot(hinge, catalog: [], mine: [], movements: [], muscles: []).id)
    }

    // MARK: Keeping at finish

    func testKeepingAMovementSlotSavesTheSlotNotThePick() throws {
        let added = try slot(.movement(id: "hinge", name: "Hip Hinge")).resolvingSlotSelection()
        let json = try JSONSerialization.jsonObject(with: JSONEncoder().encode(SessionAdd.keepBody(for: added))) as? [String: Any]
        XCTAssertEqual(json?["slot_kind"] as? String, "movement")
        XCTAssertEqual(json?["movement_id"] as? String, "hinge")
        XCTAssertEqual(json?["exercise_name"] as? String, "Hip Hinge")
        XCTAssertEqual(json?["section"] as? String, "main")
        XCTAssertNil(json?["section_id"])
        XCTAssertEqual((json?["sets"] as? [Any])?.count, 3)
    }

    func testKeepingAFamilySlotKeepsTheFamilysName() throws {
        let added = try slot(.family(id: "rdl", name: "Romanian Deadlift", movementId: "hinge", movementName: "Hip Hinge"))
            .resolvingSlotSelection()
        let json = try JSONSerialization.jsonObject(with: JSONEncoder().encode(SessionAdd.keepBody(for: added))) as? [String: Any]
        XCTAssertEqual(json?["slot_kind"] as? String, "family")
        XCTAssertEqual(json?["family_id"] as? String, "rdl")
        XCTAssertEqual(json?["exercise_name"] as? String, "Romanian Deadlift")
        XCTAssertEqual(json?["movement_name"] as? String, "Hip Hinge")
    }

    func testKeepingABodyAreaSlotKeepsItsGroups() throws {
        let added = try slot(.bodyArea(["Hamstrings"])).resolvingSlotSelection()
        let json = try JSONSerialization.jsonObject(with: JSONEncoder().encode(SessionAdd.keepBody(for: added))) as? [String: Any]
        XCTAssertEqual(json?["slot_kind"] as? String, "body_area")
        XCTAssertEqual(json?["muscle_groups"] as? [String], ["Hamstrings"])
        XCTAssertNil(json?["movement_id"])
    }

    // MARK: Shuffle

    func testShuffleOfASessionSlotPicksTheNextUnshownOption() throws {
        let options = try XCTUnwrap(try slot(.movement(id: "hinge", name: "Hip Hinge")).options)
        XCTAssertEqual(SlotShuffle.localPick(options, exclude: ["good-morning"]), "hold")
        XCTAssertEqual(SlotShuffle.localPick(options, exclude: ["good-morning", "hold"]), "rdl-bb")
        XCTAssertEqual(SlotShuffle.localPick(options, exclude: options.map(\.exerciseId)), "good-morning",
                       "starts over once every option has been shown")
        XCTAssertNil(SlotShuffle.localPick([], exclude: []))
    }
}
