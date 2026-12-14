import XCTest
import AuthKit
@testable import Levitate

/// ADR 041 Task 7: the suggestion card, Shuffle, and the drill-down picker in
/// workout mode.
final class SlotSuggestionSessionTests: XCTestCase {
    private func slot(kind: String = "body_area") throws -> WorkoutExercise {
        let groups = kind == "body_area" ? #""muscle_groups": ["Hamstrings", "Hips / Glutes"],"# : ""
        let movement = kind == "movement" ? #""hinge""# : "null"
        let name = kind == "movement" ? "Hip Hinge" : "Hamstrings + Hips / Glutes"
        return try JSONDecoder().decode(WorkoutExercise.self, from: Data(#"""
        {"id": "slot-1", "workout_id": "workout-1", "movement_id": \#(movement), "movement_name": "\#(name)",
         "exercise_name": "\#(name)", "exercise_type": "set", "section": "main", "section_id": null, "sort_order": 0,
         "is_bilateral": true, "has_photo": false, "slot_kind": "\#(kind)", \#(groups)
         "selected_exercise_id": "rdl-db",
         "options": [
           {"exercise_id": "rdl-bb", "name": "Romanian Deadlift", "equipment_type": "barbell", "resistance_type": "weight",
            "weight_type": "barbell", "is_bilateral": true, "is_custom": false,
            "movement_id": "hinge", "movement_name": "Hip Hinge", "family_id": "rdl", "family_name": "Romanian Deadlift"},
           {"exercise_id": "rdl-db", "name": "Romanian Deadlift", "equipment_type": "dumbbell", "resistance_type": "weight",
            "weight_type": "dumbbell", "is_bilateral": true, "is_custom": false,
            "movement_id": "hinge", "movement_name": "Hip Hinge", "family_id": "rdl", "family_name": "Romanian Deadlift"},
           {"exercise_id": "gm-bb", "name": "Good Morning", "equipment_type": "barbell", "resistance_type": "weight",
            "weight_type": "barbell", "is_bilateral": true, "is_custom": false,
            "movement_id": "hinge", "movement_name": "Hip Hinge", "family_id": "gm", "family_name": "Good Morning"},
           {"exercise_id": "curl-m", "name": "Leg Curl", "equipment_type": "machine", "resistance_type": "machine",
            "weight_type": null, "is_bilateral": true, "is_custom": false,
            "movement_id": "flexion", "movement_name": "Knee Flexion", "family_id": null, "family_name": null}
         ]}
        """#.utf8))
    }

    private func setLog(chosen: String?, equipment: String?) throws -> SetLog {
        let chosenJSON = chosen.map { #""\#($0)""# } ?? "null"
        let equipmentJSON = equipment.map { #""\#($0)""# } ?? "null"
        return try JSONDecoder().decode(SetLog.self, from: Data(#"""
        {"id": "\#(UUID().uuidString)", "exercise_id": "slot-1", "movement_name": "Romanian Deadlift", "set_number": 1,
         "weight": 60, "weight_unit": "lb", "reps": 8, "created_at": "2026-10-16T00:00:00Z",
         "chosen_exercise_id": \#(chosenJSON), "equipment_type": \#(equipmentJSON)}
        """#.utf8))
    }

    // MARK: Card

    func testOptionsCarryTheirMovementAndFamily() throws {
        let options = try slot().options ?? []
        XCTAssertEqual(options.first?.movementName, "Hip Hinge")
        XCTAssertEqual(options.first?.familyName, "Romanian Deadlift")
        XCTAssertNil(options.last?.familyId)
    }

    func testCardShowsTheSuggestionWithItsEquipmentAndTheScope() throws {
        let picked = try slot().resolvingSlotSelection()
        XCTAssertEqual(SlotSuggestionCard.title(for: picked), "Romanian Deadlift — Dumbbell")
        XCTAssertEqual(SlotSuggestionCard.subtitle(for: picked), "Any Hamstrings + Hips / Glutes")
        XCTAssertEqual(SlotSuggestionCard.subtitle(for: try slot(kind: "movement").resolvingSlotSelection()), "Any Hip Hinge")
        XCTAssertTrue(SlotSuggestionCard.applies(to: picked))
        XCTAssertTrue(SlotSuggestionCard.applies(to: try slot(kind: "movement")))
        XCTAssertFalse(SlotSuggestionCard.applies(to: try slot(kind: "family")))
    }

    // MARK: Equipment menu

    func testTheEquipmentMenuListsTheShownExercisesOtherVersions() throws {
        let slot = try slot()
        let current = try XCTUnwrap(SlotEquipmentChoices.current(in: slot))
        XCTAssertEqual(current.exerciseId, "rdl-db")  // the server's preselection
        XCTAssertEqual(SlotEquipmentChoices.choices(for: current, in: slot).map(\.exerciseId), ["rdl-bb", "rdl-db"])
    }

    func testTheEquipmentMenuFollowsThePickNotThePreselection() throws {
        var slot = try slot()
        slot.chosenExerciseId = "gm-bb"
        let current = try XCTUnwrap(SlotEquipmentChoices.current(in: slot))
        XCTAssertEqual(current.exerciseId, "gm-bb")
        XCTAssertEqual(SlotEquipmentChoices.choices(for: current, in: slot).map(\.exerciseId), ["gm-bb"])
    }

    func testAnExerciseWithoutAFamilyHasOnlyItsOwnEquipment() throws {
        let slot = try slot()
        let curl = try XCTUnwrap(slot.options?.first { $0.exerciseId == "curl-m" })
        XCTAssertEqual(SlotEquipmentChoices.choices(for: curl, in: slot).map(\.exerciseId), ["curl-m"])
    }

    func testAnAddedVersionJoinsTheShownExercisesFamily() throws {
        let kettlebell = try JSONDecoder().decode(Exercise.self, from: Data(#"""
        {"id": "rdl-kb", "name": "Romanian Deadlift", "movement_id": "hinge", "movement_name": "Hip Hinge",
         "exercise_type": "set", "resistance_type": "weight", "weight_type": "kettlebell", "is_bilateral": true,
         "is_custom": true, "catalog_status": "private", "created_at": "2026-10-20T00:00:00Z",
         "family_id": "rdl", "family_name": "Romanian Deadlift"}
        """#.utf8))
        let (updated, pick) = FamilySlotVersions.apply(.created(kettlebell), to: try slot())
        let added = try XCTUnwrap(pick)
        XCTAssertEqual(added.familyId, "rdl")
        XCTAssertEqual(added.movementName, "Hip Hinge")
        XCTAssertEqual(SlotEquipmentChoices.choices(for: added, in: updated).map(\.exerciseId).sorted(),
                       ["rdl-bb", "rdl-db", "rdl-kb"])
    }

    func testAnExistingVersionIsPickedFromTheShownExercisesFamily() throws {
        var slot = try slot()
        slot.chosenExerciseId = "rdl-db"
        // Good Morning's barbell version ahead of the Romanian Deadlift's.
        var options = slot.options ?? []
        let goodMorning = try XCTUnwrap(options.firstIndex { $0.exerciseId == "gm-bb" })
        options.insert(options.remove(at: goodMorning), at: 0)
        slot.options = options
        let (_, pick) = FamilySlotVersions.apply(.exists(resistanceType: "weight", weightType: "barbell"), to: slot)
        XCTAssertEqual(pick?.exerciseId, "rdl-bb")
    }

    func testAnExistingVersionOfAnExerciseWithoutAFamilyIsOnlyItself() throws {
        var slot = try slot()
        slot.chosenExerciseId = "curl-m"
        let (_, pick) = FamilySlotVersions.apply(.exists(resistanceType: "weight", weightType: "barbell"), to: slot)
        XCTAssertNil(pick)
    }

    func testAnAddedVersionTakesTheServersFamilyAndBringsItsSourceAlong() throws {
        let dumbbell = try JSONDecoder().decode(Exercise.self, from: Data(#"""
        {"id": "curl-db", "name": "Leg Curl", "movement_id": "flexion", "movement_name": "Knee Flexion",
         "exercise_type": "set", "resistance_type": "weight", "weight_type": "dumbbell", "is_bilateral": true,
         "is_custom": true, "catalog_status": "private", "created_at": "2026-10-20T00:00:00Z",
         "family_id": "curl", "family_name": "Leg Curl"}
        """#.utf8))
        var slot = try slot()
        slot.chosenExerciseId = "curl-m"
        let (updated, pick) = FamilySlotVersions.apply(.created(dumbbell), to: slot)
        let added = try XCTUnwrap(pick)
        XCTAssertEqual(added.familyId, "curl")
        XCTAssertEqual(SlotEquipmentChoices.choices(for: added, in: updated).map(\.exerciseId).sorted(),
                       ["curl-db", "curl-m"])
    }

    func testTheAddVersionSheetNamesTheShownExerciseNotTheSlotsScope() throws {
        // App Leads opens the sheet on the suggestion on screen, resolved.
        let shown = try slot().resolvingSlot(choosing: try XCTUnwrap(try slot().options?.first { $0.exerciseId == "gm-bb" }))
        let names = FamilySlotVersions.sheetNames(of: shown)
        XCTAssertEqual(names.exercise, "Good Morning")
        XCTAssertEqual(names.movement, "Hip Hinge")
        // An unresolved slot names its preselection.
        let preselected = FamilySlotVersions.sheetNames(of: try slot())
        XCTAssertEqual(preselected.exercise, "Romanian Deadlift")
        XCTAssertEqual(preselected.movement, "Hip Hinge")
    }

    // MARK: Shuffle

    func testShuffleSendsEverythingShownAndStartsOverWhenTheServerDoes() {
        XCTAssertEqual(SlotShuffle.exclude(shown: [], current: "a"), ["a"])
        XCTAssertEqual(SlotShuffle.exclude(shown: ["a", "b"], current: "b"), ["a", "b"])
        XCTAssertEqual(SlotShuffle.shown(afterExcluding: ["a", "b"], picked: "c"), ["a", "b", "c"])
        XCTAssertEqual(SlotShuffle.shown(afterExcluding: ["a", "b", "c"], picked: "a"), ["a"],
                       "a repeat means every option was shown; start a new round")
    }

    // MARK: Drill-down

    func testABodyAreaSlotDrillsDownFromItsMovements() throws {
        let options = try slot().options ?? []
        let movements = SlotOptionTree.movements(options)
        XCTAssertEqual(movements.map(\.name), ["Hip Hinge", "Knee Flexion"])
        XCTAssertEqual(movements.first?.families.map(\.name), ["Good Morning", "Romanian Deadlift"])
        XCTAssertEqual(movements.first?.families.last?.options.map(\.exerciseId), ["rdl-bb", "rdl-db"])
        XCTAssertTrue(SlotOptionTree.startsAtMovements(try slot()))
        XCTAssertFalse(SlotOptionTree.startsAtMovements(try slot(kind: "movement")))
    }

    func testAnOptionWithoutAFamilyIsItsOwnExercise() throws {
        let families = SlotOptionTree.families(try slot().options ?? [])
        XCTAssertEqual(families.map(\.name), ["Good Morning", "Leg Curl", "Romanian Deadlift"])
        XCTAssertEqual(families.first { $0.name == "Leg Curl" }?.options.map(\.exerciseId), ["curl-m"])
    }

    // MARK: Pre-fill

    func testATierOneOrTwoPickUsesThatExactExercisesHistory() throws {
        let history = [try setLog(chosen: "rdl-bb", equipment: "barbell"),
                       try setLog(chosen: "rdl-db", equipment: "dumbbell"),
                       try setLog(chosen: nil, equipment: nil)]
        let picked = try slot().resolvingSlotSelection()
        XCTAssertEqual(FamilySlotHistory.sets(history, for: picked).map(\.chosenExerciseID), ["rdl-db"])
        XCTAssertEqual(MovementSlotPrefill.weightText(for: picked, setIndex: 0, weightUnit: "lb",
                                                      lastLogged: FamilySlotHistory.sets(history, for: picked).last), "60")
    }

    func testAppLeadsPrefillFindsThePickedExercisesLastSet() throws {
        let history = [try setLog(chosen: "rdl-db", equipment: "dumbbell"), try setLog(chosen: "rdl-bb", equipment: "barbell")]
        let map = RecentSetsMapper.map(history)
        let picked = try slot().resolvingSlotSelection()
        XCTAssertEqual(SlotSuggestionPrefill.lastLogged(for: picked, in: map)?.chosenExerciseID, "rdl-db")
        XCTAssertNil(SlotSuggestionPrefill.lastLogged(for: picked, in: [:]))
    }

    func testAppLeadsOffersTheShuffledThenTheServersSuggestion() throws {
        let unpicked = try slot()
        XCTAssertEqual(SlotSuggestionCard.suggestedOption(for: unpicked, shuffled: nil)?.exerciseId, "rdl-db")
        XCTAssertEqual(SlotSuggestionCard.suggestedOption(for: unpicked, shuffled: "gm-bb")?.exerciseId, "gm-bb")
        XCTAssertEqual(SlotSuggestionCard.title(of: try XCTUnwrap(unpicked.options?.last)), "Leg Curl — Machine")
    }

    func testSuggestionCopyNeverSaysAlternativeOrChoice() {
        for copy in SlotSuggestionCopy.all {
            XCTAssertFalse(copy.lowercased().contains("alternative"), copy)
            XCTAssertFalse(copy.lowercased().contains("choice"), copy)
        }
    }

    // MARK: Local date

    func testLocalDateHeaderIsTheDeviceDate() throws {
        let instant = try XCTUnwrap(ISO8601DateFormatter().date(from: "2026-10-17T02:30:00Z"))
        XCTAssertEqual(APIClient.localDate(instant, timeZone: try XCTUnwrap(TimeZone(identifier: "America/Los_Angeles"))),
                       "2026-10-16")
        XCTAssertEqual(APIClient.localDate(instant, timeZone: try XCTUnwrap(TimeZone(identifier: "UTC"))), "2026-10-17")
    }
}
