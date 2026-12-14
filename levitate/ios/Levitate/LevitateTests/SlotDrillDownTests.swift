import XCTest
@testable import Levitate

/// ADR 041 Task 6 and ADR 042: the level-first add flow and tier 1–2 slot editing.
final class SlotDrillDownTests: XCTestCase {
    private func muscles() throws -> [Muscle] {
        try JSONDecoder().decode([Muscle].self, from: Data(#"""
        [{"id": "1", "name": "Biceps Femoris", "muscle_group": "Hamstrings"},
         {"id": "2", "name": "Gluteus Maximus", "muscle_group": "Hips / Glutes"},
         {"id": "3", "name": "Pectoralis Major", "muscle_group": "Chest"},
         {"id": "4", "name": "Semitendinosus", "muscle_group": "Hamstrings"},
         {"id": "5", "name": "Mystery", "muscle_group": ""}]
        """#.utf8))
    }

    private func movement(id: String, name: String, links: [(String, Bool)]) throws -> Movement {
        let linkJSON = links.map { #"{"name": "\#($0.0)", "is_primary": \#($0.1)}"# }.joined(separator: ",")
        return try JSONDecoder().decode(Movement.self, from: Data(#"""
        {"id": "\#(id)", "name": "\#(name)", "category": "Legs", "muscle_targeted": [], "muscle_links": [\#(linkJSON)],
         "icon": "figure.strengthtraining.traditional", "is_custom": false, "catalog_status": "approved",
         "created_at": "2026-10-16T00:00:00Z", "has_photo": false}
        """#.utf8))
    }

    private func movements() throws -> [Movement] {
        [try movement(id: "hinge", name: "Hip Hinge", links: [("Biceps Femoris", true), ("Gluteus Maximus", true)]),
         try movement(id: "press", name: "Horizontal Push", links: [("Pectoralis Major", true)]),
         try movement(id: "squat", name: "Squat", links: [("Gluteus Maximus", true), ("Semitendinosus", false)]),
         try movement(id: "curl", name: "Knee Flexion", links: [("Semitendinosus", true)])]
    }

    private func exercise(id: String, name: String, movementId: String, exerciseType: String = "set",
                          isCustom: Bool = false) throws -> Exercise {
        try JSONDecoder().decode(Exercise.self, from: Data(#"""
        {"id": "\#(id)", "name": "\#(name)", "movement_id": "\#(movementId)", "movement_name": "x",
         "exercise_type": "\#(exerciseType)", "resistance_type": "weight", "weight_type": "barbell", "is_bilateral": true,
         "is_custom": \#(isCustom), "catalog_status": "approved", "created_at": "2026-10-16T00:00:00Z"}
        """#.utf8))
    }

    private let bodyAreaJSON = #"""
    {"id": "slot-1", "workout_id": "workout-1", "movement_id": null,
     "movement_name": "Hamstrings + Hips / Glutes", "exercise_name": "Hamstrings + Hips / Glutes",
     "exercise_type": "set", "section": "main", "section_id": "section-main", "sort_order": 0,
     "is_bilateral": true, "has_photo": false, "slot_kind": "body_area",
     "muscle_groups": ["Hamstrings", "Hips / Glutes"], "excluded_exercise_ids": ["ex-machine"],
     "sets": [{"id": "set-0", "workout_exercise_id": "slot-1", "set_index": 0, "set_type": "working",
               "reps_lo": 8, "reps_hi": 10, "target_rir_lo": 2, "target_rir_hi": 2}]}
    """#

    // MARK: Body area step

    func testMuscleGroupsAreTheDistinctNamedGroupsInOrder() throws {
        XCTAssertEqual(SlotDrillDown.muscleGroups(try muscles()), ["Chest", "Hamstrings", "Hips / Glutes"])
    }

    func testMovementsAreThoseWithAPrimaryMuscleInAGroup() throws {
        let all = try movements()
        let muscles = try muscles()
        // By name: Hip Hinge, Knee Flexion. A secondary link (the squat's) doesn't count.
        XCTAssertEqual(SlotDrillDown.movements(all, muscles: muscles, groups: ["Hamstrings"]).map(\.id), ["hinge", "curl"])
        XCTAssertEqual(SlotDrillDown.movements(all, muscles: muscles, groups: ["Hips / Glutes"]).map(\.id), ["hinge", "squat"])
        XCTAssertEqual(SlotDrillDown.movements(all, muscles: muscles, groups: []).count, 4, "no groups lists every movement")
    }

    func testBodyAreaNameFollowsTheListOrder() {
        let all = ["Chest", "Hamstrings", "Hips / Glutes"]
        XCTAssertEqual(SlotDrillDown.orderedGroups(["Hips / Glutes", "Hamstrings"], in: all), ["Hamstrings", "Hips / Glutes"])
        XCTAssertEqual(MovementSlotCopy.bodyAreaTitle(["Hamstrings", "Hips / Glutes"]), "Any Hamstrings + Hips / Glutes")
    }

    func testBodyAreaExercisesAreSetExercisesOfMatchingMovements() throws {
        let catalog = [try exercise(id: "rdl", name: "Romanian Deadlift", movementId: "hinge"),
                       try exercise(id: "hold", name: "Hinge Hold", movementId: "hinge", exerciseType: "timer"),
                       try exercise(id: "bench", name: "Bench Press", movementId: "press"),
                       try exercise(id: "squat", name: "Back Squat", movementId: "squat")]
        let mine = [try exercise(id: "nordic", name: "My Nordic Curl", movementId: "curl", isCustom: true)]
        let found = SlotDrillDown.bodyAreaExercises(groups: ["Hamstrings"], movements: try movements(),
                                                    muscles: try muscles(), catalog: catalog, mine: mine)
        XCTAssertEqual(found.map(\.id), ["nordic", "rdl"])
        XCTAssertEqual(found.first?.isCustom, true)
    }

    func testFindsTheExerciseForAnEquipmentVersion() throws {
        let catalog = [try exercise(id: "rdl", name: "Romanian Deadlift", movementId: "hinge")]
        let mine = [try exercise(id: "mine", name: "Romanian Deadlift", movementId: "hinge", isCustom: true)]
        XCTAssertEqual(SlotDrillDown.exercise(id: "mine", catalog: catalog, mine: mine)?.isCustom, true)
        XCTAssertNil(SlotDrillDown.exercise(id: "gone", catalog: catalog, mine: mine))
    }

    // MARK: Level-first add sheet (ADR 042)

    private func families() throws -> [ExerciseFamily] {
        try JSONDecoder().decode([ExerciseFamily].self, from: Data(#"""
        [{"id": "f-rdl", "name": "Romanian Deadlift", "movement_id": "hinge", "movement_name": "Hip Hinge",
          "versions": [{"exercise_id": "rdl-bb", "equipment_type": "barbell", "is_custom": false},
                       {"exercise_id": "rdl-db", "equipment_type": "dumbbell", "is_custom": false}]},
         {"id": "f-carry", "name": "Farmer Carry", "movement_id": null, "movement_name": null,
          "versions": [{"exercise_id": "carry", "equipment_type": "", "is_custom": true}]},
         {"id": "f-bench", "name": "bench press", "movement_id": "press", "movement_name": "Horizontal Push",
          "versions": [{"exercise_id": "bench", "equipment_type": "barbell", "is_custom": false}]}]
        """#.utf8))
    }

    func testEveryLevelIsOfferedIncludingIntoAChooseOneGroup() {
        XCTAssertEqual(SlotDrillDown.levels, [.bodyArea, .movement, .family, .exact],
                       "a Choose one group takes body-area, movement and family slots too (#1816)")
    }

    func testOpensOnTheLastLevelUsedOrExactExercise() {
        XCTAssertEqual(SlotDrillDown.initialLevel(stored: nil), .exact, "first run")
        XCTAssertEqual(SlotDrillDown.initialLevel(stored: "movement"), .movement)
        XCTAssertEqual(SlotDrillDown.initialLevel(stored: "family"), .family)
        for level in SlotDrillDown.Level.allCases {
            XCTAssertEqual(SlotDrillDown.initialLevel(stored: level.rawValue), level,
                           "every level reopens, into a Choose one group too (stored \(level.rawValue))")
        }
        XCTAssertEqual(SlotDrillDown.initialLevel(stored: "nonsense"), .exact)
    }

    func testRemembersTheLevelUnderItsKey() {
        let defaults = UserDefaults.standard
        let saved = defaults.string(forKey: SlotDrillDown.lastLevelKey)
        defer { defaults.set(saved, forKey: SlotDrillDown.lastLevelKey) }
        defaults.set(SlotDrillDown.Level.bodyArea.rawValue, forKey: SlotDrillDown.lastLevelKey)
        XCTAssertEqual(SlotDrillDown.initialLevel(stored: defaults.string(forKey: SlotDrillDown.lastLevelKey)), .bodyArea)
    }

    func testBodyAreaSearch() throws {
        let groups = SlotDrillDown.muscleGroups(try muscles())
        XCTAssertEqual(SlotDrillDown.searchGroups(groups, search: "ham"), ["Hamstrings"])
        XCTAssertEqual(SlotDrillDown.searchGroups(groups, search: "  "), groups)
    }

    func testMovementLevelFiltersByChipsAndSearch() throws {
        let all = try movements()
        let muscles = try muscles()
        XCTAssertEqual(SlotDrillDown.listedMovements(all, muscles: muscles, groups: [], search: "").map(\.id),
                       ["hinge", "press", "curl", "squat"])
        XCTAssertEqual(SlotDrillDown.listedMovements(all, muscles: muscles, groups: ["Hamstrings"], search: "").map(\.id),
                       ["hinge", "curl"])
        XCTAssertEqual(SlotDrillDown.listedMovements(all, muscles: muscles, groups: ["Hamstrings"], search: "knee").map(\.id),
                       ["curl"])
        XCTAssertEqual(SlotDrillDown.listedMovements(all, muscles: muscles, groups: [], search: "squat").map(\.id), ["squat"])
    }

    func testExerciseLevelListsMovementlessFamiliesUnderOther() throws {
        let sections = SlotDrillDown.familySections(try families(), search: "")
        XCTAssertEqual(sections.withMovement.map(\.id), ["f-bench", "f-rdl"], "by name, case-insensitively")
        XCTAssertEqual(sections.other.map(\.id), ["f-carry"])
    }

    func testExerciseLevelSearchesNameAndMovement() throws {
        let byMovement = SlotDrillDown.familySections(try families(), search: "hinge")
        XCTAssertEqual(byMovement.withMovement.map(\.id), ["f-rdl"])
        XCTAssertTrue(byMovement.other.isEmpty)
        let byName = SlotDrillDown.familySections(try families(), search: "carry")
        XCTAssertTrue(byName.withMovement.isEmpty)
        XCTAssertEqual(byName.other.map(\.id), ["f-carry"])
    }

    func testFamilySubtitleIsMovementThenEquipment() throws {
        let all = try families()
        XCTAssertEqual(SlotDrillDown.familySubtitle(all[0]), "Hip Hinge · Barbell, Dumbbell")
        XCTAssertEqual(SlotDrillDown.familySubtitle(all[1]), "No Equipment", "a movement-less family shows only equipment")
        XCTAssertNil(all[1].movementName)
    }

    func testCopyListsEveryLevel() {
        for level in SlotDrillDown.Level.allCases {
            XCTAssertTrue(SlotDrillDownCopy.all.contains(level.title), level.title)
        }
        XCTAssertTrue(SlotDrillDownCopy.all.contains(SlotDrillDownCopy.addBy))
        XCTAssertTrue(SlotDrillDownCopy.all.contains(SlotDrillDownCopy.otherHeader))
        XCTAssertFalse(SlotDrillDownCopy.all.contains(""))
    }

    func testCopyListsCreateExercise() {
        XCTAssertTrue(SlotDrillDownCopy.all.contains(SlotDrillDownCopy.createExercise))
    }

    // MARK: Movement-less exercises (ADR 042)

    func testMovementFooterStatesWhatNoMovementCosts() {
        XCTAssertEqual(ExerciseMovementCopy.footer(hasMovement: true), ExerciseMovementCopy.footer)
        let none = ExerciseMovementCopy.footer(hasMovement: false)
        XCTAssertTrue(none.contains("by its name"), none)
        XCTAssertTrue(none.contains("Body area and movement slots never offer it"), none)
    }

    func testMovementCopyNeverSaysAlternativeOrChoice() {
        for copy in ExerciseMovementCopy.all {
            XCTAssertFalse(copy.isEmpty)
            XCTAssertFalse(copy.lowercased().contains("alternative"), copy)
            XCTAssertFalse(copy.lowercased().contains("choice"), copy)
        }
    }

    func testAMovementlessCustomExerciseIsListedUnderOther() throws {
        let family = try JSONDecoder().decode([ExerciseFamily].self, from: Data(#"""
        [{"id": "f-mine", "name": "Odd Carry", "movement_id": null, "movement_name": null,
          "versions": [{"exercise_id": "mine", "equipment_type": "kettlebell", "is_custom": true}]}]
        """#.utf8))
        let sections = SlotDrillDown.familySections(family, search: "odd")
        XCTAssertTrue(sections.withMovement.isEmpty)
        XCTAssertEqual(sections.other.map(\.id), ["f-mine"])
    }

    // MARK: Body-area slots

    func testDecodesABodyAreaSlot() throws {
        let slot = try JSONDecoder().decode(WorkoutExercise.self, from: Data(bodyAreaJSON.utf8))
        XCTAssertTrue(slot.isBodyAreaSlot)
        XCTAssertTrue(slot.isSlot)
        XCTAssertFalse(slot.isMovementSlot)
        XCTAssertEqual(slot.muscleGroups, ["Hamstrings", "Hips / Glutes"])
        XCTAssertEqual(slot.displayName, "Any Hamstrings + Hips / Glutes")
        XCTAssertEqual(slot.slotSubtitle, "Any Hamstrings + Hips / Glutes")
    }

    func testBodyAreaBodyEncodesGroupsAndNoMovementOrLoads() throws {
        var draft = MovementSlotDraft()
        draft.toggleHidden("ex-machine")
        let body = MovementSlotBody(bodyArea: ["Hamstrings", "Hips / Glutes"], section: "main", sectionId: "section-main",
                                    supersetId: nil, isOptional: false, restDuration: nil, notes: nil, videoURL: nil, draft: draft)
        let json = try JSONSerialization.jsonObject(with: JSONEncoder().encode(body)) as? [String: Any]
        XCTAssertEqual(json?["slot_kind"] as? String, "body_area")
        XCTAssertEqual(json?["muscle_groups"] as? [String], ["Hamstrings", "Hips / Glutes"])
        XCTAssertEqual(json?["exercise_name"] as? String, "Hamstrings + Hips / Glutes")
        XCTAssertEqual(json?["movement_name"] as? String, "Hamstrings + Hips / Glutes")
        XCTAssertNil(json?["movement_id"])
        XCTAssertNil(json?["family_id"])
        XCTAssertEqual(json?["excluded_exercise_ids"] as? [String], ["ex-machine"])
        let sets = json?["sets"] as? [[String: Any]]
        XCTAssertEqual(sets?.count, 3)
        XCTAssertEqual((sets?.first?["loads"] as? [Any])?.count, 0)
    }

    func testMovementAndFamilyBodiesCarryNoMuscleGroups() throws {
        let body = MovementSlotBody(movementId: "hinge", movementName: "Hip Hinge", section: "main", sectionId: nil,
                                   supersetId: nil, isOptional: false, restDuration: nil, notes: nil, videoURL: nil,
                                   draft: MovementSlotDraft())
        let json = try JSONSerialization.jsonObject(with: JSONEncoder().encode(body)) as? [String: Any]
        XCTAssertEqual(json?["slot_kind"] as? String, "movement")
        XCTAssertNil(json?["muscle_groups"])
    }

    // MARK: Timed and distance families

    private func family(_ versions: [(id: String, isCustom: Bool)]) throws -> ExerciseFamily {
        let list = versions.map { #"{"exercise_id": "\#($0.id)", "equipment_type": "machine", "is_custom": \#($0.isCustom)}"# }
        return try JSONDecoder().decode(ExerciseFamily.self, from: Data(#"""
        {"id": "family-1", "name": "Stationary Bike", "movement_id": "bike", "movement_name": "Cardio (Bike)",
         "versions": [\#(list.joined(separator: ","))]}
        """#.utf8))
    }

    private func isSlot(_ adding: SlotDrillDownView.Adding) -> Bool {
        if case .slot = adding { return true }
        return false
    }

    func testATimedFamilyAddsItsExerciseNotASetsAndRepsSlot() throws {
        let bike = try exercise(id: "ex-bike", name: "Stationary Bike", movementId: "bike", exerciseType: "timer")
        let family = try family([("ex-bike", false)])
        XCTAssertEqual(SlotDrillDown.exactExercise(for: family, catalog: [bike], mine: [])?.id, "ex-bike")
        let adding = SlotDrillDownView.adding(family, movementName: "Cardio (Bike)", catalog: [bike], mine: [])
        XCTAssertEqual(adding.id, "exercise:ex-bike")
    }

    func testADistanceFamilyPrefersTheCatalogVersion() throws {
        let own = try exercise(id: "ex-own", name: "Sled Push", movementId: "sled", exerciseType: "distance", isCustom: true)
        let catalog = try exercise(id: "ex-sled", name: "Sled Push", movementId: "sled", exerciseType: "distance")
        let family = try family([("ex-own", true), ("ex-sled", false)])
        XCTAssertEqual(SlotDrillDown.exactExercise(for: family, catalog: [catalog], mine: [own])?.id, "ex-sled")
        XCTAssertEqual(SlotDrillDown.exactExercise(for: try self.family([("ex-own", true)]), catalog: [], mine: [own])?.id,
                       "ex-own")
    }

    func testAFamilyWithASetsAndRepsVersionStillAddsAsASlot() throws {
        let deadlift = try exercise(id: "ex-set", name: "Deadlift", movementId: "hinge")
        let hold = try exercise(id: "ex-hold", name: "Deadlift", movementId: "hinge", exerciseType: "timer")
        let family = try family([("ex-set", false), ("ex-hold", false)])
        XCTAssertNil(SlotDrillDown.exactExercise(for: family, catalog: [deadlift, hold], mine: []))
        XCTAssertTrue(isSlot(SlotDrillDownView.adding(family, movementName: "Hip Hinge", catalog: [deadlift, hold], mine: [])))
        // Nothing loaded to tell by: the slot, as before.
        XCTAssertTrue(isSlot(SlotDrillDownView.adding(family, movementName: "Hip Hinge", catalog: [], mine: [])))
    }

    // MARK: Editor

    func testOnlyTierThreeAndAlreadyLoadedMovementSlotsShowLoads() throws {
        let loaded = try JSONDecoder().decode(WorkoutExercise.self, from: Data(#"""
        {"id": "slot-2", "workout_id": "w", "movement_id": "hinge", "movement_name": "Hip Hinge", "exercise_name": "Hip Hinge",
         "exercise_type": "set", "section": "main", "section_id": null, "sort_order": 0, "is_bilateral": true,
         "has_photo": false, "slot_kind": "movement",
         "sets": [{"id": "s", "workout_exercise_id": "slot-2", "set_index": 0, "set_type": "working",
                   "loads": [{"equipment_type": "barbell", "target_weight": 135, "target_weight_unit": "lb"}]}]}
        """#.utf8))
        XCTAssertTrue(MovementSlotDraft(exercise: loaded).showsLoads(slotKind: "movement"),
                      "a movement slot's stored loads stay visible so they can be kept or cleared")
        XCTAssertFalse(MovementSlotDraft().showsLoads(slotKind: "movement"), "a new movement slot takes no loads")
        XCTAssertFalse(MovementSlotDraft().showsLoads(slotKind: "body_area"))
        XCTAssertTrue(MovementSlotDraft().showsLoads(slotKind: "family"))
    }

    func testDrillDownCopyNeverSaysAlternativeOrChoice() {
        for copy in SlotDrillDownCopy.all {
            XCTAssertFalse(copy.lowercased().contains("alternative"), copy)
            XCTAssertFalse(copy.lowercased().contains("choice"), copy)
            XCTAssertFalse(copy.lowercased().contains("choose one"), copy)
        }
    }
}
