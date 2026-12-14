import XCTest
@testable import Levitate

// ADR 068: every name an exercise goes by finds it, and a row found only
// through an alias says which.
final class ExerciseAliasSearchTests: XCTestCase {
    private func exercise(aliases: String?) throws -> Exercise {
        let field = aliases.map { #""aliases": \#($0),"# } ?? ""
        return try JSONDecoder().decode(Exercise.self, from: Data(#"""
        {"id": "ex-rdl", "name": "Romanian Deadlift", "movement_id": "movement-hinge", "movement_name": "Hip Hinge",
         "exercise_type": "set", \#(field) "resistance_type": "weight", "weight_type": "barbell", "is_bilateral": true,
         "is_custom": false, "catalog_status": "approved", "created_at": "2026-11-25T00:00:00Z"}
        """#.utf8))
    }

    private func family(aliases: String?) throws -> ExerciseFamily {
        let field = aliases.map { #""aliases": \#($0),"# } ?? ""
        return try JSONDecoder().decode(ExerciseFamily.self, from: Data(#"""
        {"id": "family-rdl", "name": "Romanian Deadlift", "movement_id": "movement-hinge", "movement_name": "Hip Hinge",
         \#(field) "versions": [{"exercise_id": "ex-rdl", "equipment_type": "barbell", "is_custom": false}]}
        """#.utf8))
    }

    func testDecodesAliasesOrNoneFromAnOlderServer() throws {
        XCTAssertEqual(try exercise(aliases: #"["RDL", "Stiff-Leg Deadlift"]"#).aliases, ["RDL", "Stiff-Leg Deadlift"])
        XCTAssertEqual(try exercise(aliases: nil).aliases, [])
        XCTAssertEqual(try exercise(aliases: "null").aliases, [])
        XCTAssertEqual(try family(aliases: #"["RDL"]"#).aliases, ["RDL"])
        XCTAssertEqual(try family(aliases: nil).aliases, [])
    }

    func testMatchesNameMovementAndAliases() {
        let aliases = ["RDL", "Stiff-Leg Deadlift"]
        for search in ["", "  ", "romanian", "hinge", "rdl", "stiff", " RDL "] {
            XCTAssertTrue(ExerciseNameSearch.matches(search, name: "Romanian Deadlift (Barbell)",
                                                     movementName: "Hip Hinge", aliases: aliases), search)
        }
        XCTAssertFalse(ExerciseNameSearch.matches("squat", name: "Romanian Deadlift (Barbell)",
                                                  movementName: "Hip Hinge", aliases: aliases))
        XCTAssertFalse(ExerciseNameSearch.matches("hinge", name: "Romanian Deadlift", movementName: nil, aliases: []),
                       "without a movement name the movement isn't searched")
    }

    func testAliasPunctuationDoesNotMatter() {
        XCTAssertTrue(ExerciseNameSearch.matches("R.D.L.", name: "Romanian Deadlift", movementName: nil, aliases: ["RDL"]))
        XCTAssertTrue(ExerciseNameSearch.matches("rdl", name: "Romanian Deadlift", movementName: nil, aliases: ["R.D.L."]))
        XCTAssertFalse(ExerciseNameSearch.matches("...", name: "Romanian Deadlift", movementName: nil, aliases: ["RDL"]))
    }

    func testMatchedAliasOnlyWhenTheNameAndMovementDoNotMatch() {
        let aliases = ["RDL", "Stiff-Leg Deadlift"]
        XCTAssertEqual(ExerciseNameSearch.matchedAlias("stiff", name: "Romanian Deadlift",
                                                       movementName: "Hip Hinge", aliases: aliases), "Stiff-Leg Deadlift")
        XCTAssertNil(ExerciseNameSearch.matchedAlias("deadlift", name: "Romanian Deadlift",
                                                     movementName: "Hip Hinge", aliases: aliases))
        XCTAssertNil(ExerciseNameSearch.matchedAlias("hinge", name: "Romanian Deadlift",
                                                     movementName: "Hip Hinge", aliases: aliases))
        XCTAssertNil(ExerciseNameSearch.matchedAlias("", name: "Romanian Deadlift", movementName: nil, aliases: aliases))
        XCTAssertNil(ExerciseNameSearch.matchedAlias("squat", name: "Romanian Deadlift", movementName: nil, aliases: aliases))
    }

    func testAlsoCalledCopy() {
        XCTAssertEqual(ExerciseAliasCopy.alsoCalled("RDL"), "Also called RDL")
        XCTAssertEqual(ExerciseAliasCopy.alsoCalledList(["RDL", "Stiff-Leg Deadlift"]), "RDL, Stiff-Leg Deadlift")
    }

    func testExerciseAndFamilySearchUseAliases() throws {
        let rdl = try exercise(aliases: #"["RDL"]"#)
        XCTAssertTrue(rdl.matchesSearch("rdl"))
        XCTAssertEqual(rdl.matchedAlias("rdl"), "RDL")
        XCTAssertNil(rdl.matchedAlias("barbell"), "the display name carries the implement")
        let fam = try family(aliases: #"["RDL"]"#)
        XCTAssertTrue(fam.matchesSearch("rdl"))
        XCTAssertEqual(fam.matchedAlias("rdl"), "RDL")
    }

    func testEveryExerciseSearchFindsAnAlias() throws {
        let rdl = try exercise(aliases: #"["RDL"]"#)
        XCTAssertEqual(ExercisePickerFilter.filter([rdl], searchText: "rdl", category: nil, movement: nil).map(\.id), ["ex-rdl"])
        let sections = SlotDrillDown.familySections([try family(aliases: #"["RDL"]"#)], search: "rdl")
        XCTAssertEqual(sections.withMovement.map(\.id), ["family-rdl"])
        XCTAssertTrue(SlotDrillDown.familySections([try family(aliases: nil)], search: "rdl").withMovement.isEmpty)
    }
}
