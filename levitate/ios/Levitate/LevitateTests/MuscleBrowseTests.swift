import XCTest
@testable import Levitate

/// #2260: tapping a muscle on the map filters the add flow and the movement
/// browser to movements that work it, primary first.
final class MuscleBrowseTests: XCTestCase {
    private func movement(id: String, name: String, links: [(name: String, primary: Bool, region: String?)]) throws -> Movement {
        let linkJSON = links.map { link in
            let region = link.region.map { #""\#($0)""# } ?? "null"
            return #"{"name": "\#(link.name)", "is_primary": \#(link.primary), "body_region": \#(region)}"#
        }.joined(separator: ",")
        return try JSONDecoder().decode(Movement.self, from: Data(#"""
        {"id": "\#(id)", "name": "\#(name)", "category": "Legs", "muscle_targeted": [], "muscle_links": [\#(linkJSON)],
         "icon": "figure.strengthtraining.traditional", "is_custom": false, "catalog_status": "approved",
         "created_at": "2026-10-16T00:00:00Z", "has_photo": false}
        """#.utf8))
    }

    private func movements() throws -> [Movement] {
        [try movement(id: "squat", name: "Squat", links: [("Rectus Femoris", true, "quadriceps"),
                                                         ("Semitendinosus", false, "hamstring")]),
         try movement(id: "hinge", name: "Hip Hinge", links: [("Biceps Femoris", true, "hamstring"),
                                                              ("Gluteus Maximus", true, "gluteal")]),
         try movement(id: "press", name: "Horizontal Push", links: [("Pectoralis Major", true, "chest")]),
         try movement(id: "curl", name: "Knee Flexion", links: [("Semitendinosus", true, "hamstring")]),
         try movement(id: "lunge", name: "Lunge", links: [("Vastus Lateralis", true, "outerQuad"),
                                                          ("Mystery", false, nil)])]
    }

    private func family(id: String, name: String, movementId: String?) throws -> ExerciseFamily {
        let movementJSON = movementId.map { #""\#($0)""# } ?? "null"
        return try JSONDecoder().decode(ExerciseFamily.self, from: Data(#"""
        {"id": "\#(id)", "name": "\#(name)", "movement_id": \#(movementJSON), "movement_name": null, "versions": []}
        """#.utf8))
    }

    // MARK: Regions

    func testATappedRegionCoversTheSubRegionsDrawnInsideIt() {
        XCTAssertEqual(BodyRegion.covered(by: "quadriceps"), ["quadriceps", "innerQuad", "outerQuad", "hipFlexors"])
        XCTAssertEqual(BodyRegion.covered(by: "biceps"), ["biceps"])
    }

    func testRegionNamesRoundTripThroughTheMap() throws {
        let muscle = try XCTUnwrap(BodyRegion.muscle(for: "lowerBack"))
        XCTAssertEqual(BodyRegion.name(for: muscle), "lowerBack")
        XCTAssertNil(BodyRegion.muscle(for: "wings"))
    }

    func testRegionTitleIsTheMapsName() {
        XCTAssertEqual(BodyRegion.title(for: "hamstring"), "Hamstring")
        XCTAssertEqual(BodyRegion.title(for: "wings"), "wings")
    }

    // MARK: Movements

    func testMovementsWorkingTheRegionListPrimaryFirstThenByName() throws {
        let listed = SlotDrillDown.movements(try movements(), workingRegion: "hamstring")
        // Hinge and Knee Flexion work the hamstring as primary; the squat only as secondary.
        XCTAssertEqual(listed.map(\.id), ["hinge", "curl", "squat"])
    }

    /// #2428: on staging a hamstring tap led with Explosive Hinge and Hip
    /// Adduction (the adductors drawn inside the hamstring) ahead of Hip Hinge,
    /// by name alone. #2445: Explosive Hinge's links are staging's — all three
    /// hamstring muscles primary, like Hip Hinge's, so the two tie on them.
    private func hamstringCatalog() throws -> [Movement] {
        [try movement(id: "adduction", name: "Hip Adduction", links: [("Adductor Longus", true, "adductors"),
                                                                      ("Adductor Magnus", true, "adductors")]),
         try movement(id: "explosive", name: "Explosive Hinge", links: [("Biceps Femoris", true, "hamstring"),
                                                                        ("Gluteus Maximus", true, "gluteal"),
                                                                        ("Semimembranosus", true, "hamstring"),
                                                                        ("Semitendinosus", true, "hamstring"),
                                                                        ("Erector Spinae", false, "lowerBack"),
                                                                        ("Rectus Abdominis", false, "abs"),
                                                                        ("Transversus Abdominis", false, "abs")]),
         try movement(id: "hinge", name: "Hip Hinge", links: [("Gluteus Maximus", true, "gluteal"),
                                                              ("Biceps Femoris", true, "hamstring"),
                                                              ("Semitendinosus", true, "hamstring"),
                                                              ("Semimembranosus", true, "hamstring"),
                                                              ("Adductor Magnus", false, "adductors")]),
         try movement(id: "curl", name: "Knee Flexion", links: [("Biceps Femoris", true, "hamstring"),
                                                                ("Semitendinosus", true, "hamstring"),
                                                                ("Semimembranosus", true, "hamstring")]),
         try movement(id: "extension", name: "Hip Extension", links: [("Gluteus Maximus", true, "gluteal"),
                                                                      ("Biceps Femoris", false, "hamstring")]),
         try movement(id: "squeeze", name: "Adductor Squeeze", links: [("Gracilis", false, "adductors")])]
    }

    func testMovementsWorkingMoreOfTheTappedMuscleLeadTheirRank() throws {
        let nordic = try movement(id: "nordic", name: "Nordic", links: [("Biceps Femoris", true, "hamstring"),
                                                                       ("Semitendinosus", true, "hamstring")])
        let listed = SlotDrillDown.movements(try movements() + [nordic], workingRegion: "hamstring")
        // Two hamstring muscles before one; the hinge and the curl tie, so by name.
        XCTAssertEqual(listed.map(\.id), ["nordic", "hinge", "curl", "squat"])
    }

    /// #2445: tied on primary hamstring links, Hip Hinge also works the
    /// adductors drawn inside the hamstring, so it leads Explosive Hinge and
    /// Knee Flexion, which only work the hamstring.
    func testATieOnTheTappedMuscleGoesToTheMovementWorkingMoreOfItsArea() throws {
        let listed = SlotDrillDown.movements(try hamstringCatalog(), workingRegion: "hamstring")
        XCTAssertEqual(listed.first?.id, "hinge")
        // Explosive Hinge and Knee Flexion tie on that too; Knee Flexion is a pattern (#2448).
        XCTAssertEqual(listed.prefix(3).map(\.id), ["hinge", "curl", "explosive"])
    }

    func testASubRegionRanksBehindTheTappedRegionItself() throws {
        let listed = SlotDrillDown.movements(try hamstringCatalog(), workingRegion: "hamstring")
        // The adductors are drawn inside the hamstring, so they still match, but after it:
        // primary on the hamstring, primary on the adductors, secondary on each in turn.
        XCTAssertEqual(listed.map(\.id), ["hinge", "curl", "explosive", "adduction", "extension", "squeeze"])
    }

    func testTappingTheSubRegionItselfLeadsWithIt() throws {
        let listed = SlotDrillDown.movements(try hamstringCatalog(), workingRegion: "adductors")
        // The squeeze and the hinge tie on one secondary link; the hinge is a pattern.
        XCTAssertEqual(listed.map(\.id), ["adduction", "hinge", "squeeze"])
    }

    func testHamstringFamiliesLeadWithTheHinge() throws {
        let families = [try family(id: "f-swing", name: "Kettlebell Swing", movementId: "explosive"),
                        try family(id: "f-copenhagen", name: "Copenhagen Plank", movementId: "adduction"),
                        try family(id: "f-rdl", name: "Romanian Deadlift", movementId: "hinge"),
                        try family(id: "f-dl", name: "Conventional Deadlift", movementId: "hinge"),
                        try family(id: "f-nordic", name: "Nordic Curl", movementId: "curl")]
        let sections = SlotDrillDown.familySections(families, search: "", movements: try hamstringCatalog(),
                                                    region: "hamstring")
        XCTAssertEqual(sections.withMovement.map(\.id), ["f-dl", "f-rdl", "f-nordic", "f-swing", "f-copenhagen"])
    }

    /// #2442: staging's Explosive Hinge links the same three hamstring muscles
    /// as primary as Hip Hinge and its variants, so link count ties and the
    /// name put the swings ahead of the deadlifts.
    private func hingeVariantCatalog() throws -> [Movement] {
        let hamstrings: [(name: String, primary: Bool, region: String?)] = [
            ("Gluteus Maximus", true, "gluteal"), ("Biceps Femoris", true, "hamstring"),
            ("Semitendinosus", true, "hamstring"), ("Semimembranosus", true, "hamstring")]
        return [try movement(id: "explosive", name: "Explosive Hinge", links: hamstrings),
                try movement(id: "hinge", name: "Hip Hinge", links: hamstrings),
                try movement(id: "romanian", name: "Hip Hinge (Romanian)", links: hamstrings)]
    }

    private func hingeVariantFamilies() throws -> [ExerciseFamily] {
        [try family(id: "f-swing", name: "Kettlebell Swing", movementId: "explosive"),
         try family(id: "f-single-swing", name: "Single-Arm Swing", movementId: "explosive"),
         try family(id: "f-dl", name: "Conventional Deadlift", movementId: "hinge"),
         try family(id: "f-deficit", name: "Deficit Deadlift", movementId: "hinge"),
         try family(id: "f-gm", name: "Good Morning", movementId: "hinge"),
         try family(id: "f-rdl", name: "Romanian Deadlift", movementId: "hinge"),
         try family(id: "f-bstance", name: "B-Stance RDL", movementId: "romanian"),
         try family(id: "f-db-rdl", name: "Dumbbell RDL", movementId: "romanian"),
         try family(id: "f-sl-rdl", name: "Single-Leg RDL", movementId: "romanian")]
    }

    func testFamilyCountsCountEachMovementsFamilies() throws {
        var families = try hingeVariantFamilies()
        families.append(try family(id: "f-odd", name: "Odd Thing", movementId: nil))
        XCTAssertEqual(SlotDrillDown.familyCounts(families), ["explosive": 2, "hinge": 4, "romanian": 3])
    }

    func testTiedVariantsLeadWithTheOneWithMoreFamilies() throws {
        let catalog = try hingeVariantCatalog()
        let counts = SlotDrillDown.familyCounts(try hingeVariantFamilies())
        // The pattern leads the tie, then the variant with more families.
        XCTAssertEqual(SlotDrillDown.movements(catalog, workingRegion: "hamstring", familyCounts: counts).map(\.id),
                       ["hinge", "romanian", "explosive"])
        // Without counts the variants fall to the name.
        XCTAssertEqual(SlotDrillDown.movements(catalog, workingRegion: "hamstring").map(\.id),
                       ["hinge", "explosive", "romanian"])
    }

    func testStagingHamstringFamiliesLeadWithTheDeadlifts() throws {
        let sections = SlotDrillDown.familySections(try hingeVariantFamilies(), search: "",
                                                    movements: try hingeVariantCatalog(), region: "hamstring")
        XCTAssertEqual(sections.withMovement.map(\.id),
                       ["f-dl", "f-deficit", "f-gm", "f-rdl", "f-bstance", "f-db-rdl", "f-sl-rdl",
                        "f-swing", "f-single-swing"])
    }

    func testAParentRegionMatchesItsSubRegions() throws {
        let listed = SlotDrillDown.movements(try movements(), workingRegion: "quadriceps")
        // The lunge works only the outer quad, drawn inside the quadriceps, so it follows the squat.
        XCTAssertEqual(listed.map(\.id), ["squat", "lunge"])
    }

    func testNoRegionKeepsTheList() throws {
        let all = try movements()
        XCTAssertEqual(SlotDrillDown.movements(all, workingRegion: nil).map(\.id), all.map(\.id))
    }

    func testARegionNoMovementWorksListsNothing() throws {
        XCTAssertEqual(SlotDrillDown.movements(try movements(), workingRegion: "calves"), [])
    }

    // MARK: Families

    func testFamiliesFollowTheirMovementsRankAndDropTheMovementless() throws {
        let families = [try family(id: "f-squat", name: "Back Squat", movementId: "squat"),
                        try family(id: "f-rdl", name: "Romanian Deadlift", movementId: "hinge"),
                        try family(id: "f-dl", name: "Deadlift", movementId: "hinge"),
                        try family(id: "f-bench", name: "Bench Press", movementId: "press"),
                        try family(id: "f-nordic", name: "Nordic Curl", movementId: "curl"),
                        try family(id: "f-odd", name: "Odd Thing", movementId: nil)]
        let sections = SlotDrillDown.familySections(families, search: "", movements: try movements(), region: "hamstring")
        // Hinge families first (by name), then Knee Flexion's, then the squat's (secondary).
        XCTAssertEqual(sections.withMovement.map(\.id), ["f-dl", "f-rdl", "f-nordic", "f-squat"])
        XCTAssertEqual(sections.other.map(\.id), [])
    }

    func testFamiliesWithoutARegionAreUnchanged() throws {
        let families = [try family(id: "f-squat", name: "Back Squat", movementId: "squat"),
                        try family(id: "f-odd", name: "Odd Thing", movementId: nil)]
        let sections = SlotDrillDown.familySections(families, search: "", movements: try movements(), region: nil)
        XCTAssertEqual(sections.withMovement.map(\.id), ["f-squat"])
        XCTAssertEqual(sections.other.map(\.id), ["f-odd"])
    }

    func testFamilySearchStillAppliesUnderARegion() throws {
        let families = [try family(id: "f-rdl", name: "Romanian Deadlift", movementId: "hinge"),
                        try family(id: "f-nordic", name: "Nordic Curl", movementId: "curl")]
        let sections = SlotDrillDown.familySections(families, search: "nordic", movements: try movements(), region: "hamstring")
        XCTAssertEqual(sections.withMovement.map(\.id), ["f-nordic"])
    }

    /// #2429: the Movement level runs its list (by name) through the region
    /// ranking, as `SlotDrillDownView.listedMovements` does; on staging a
    /// hamstring tap listed Hip Hinge third, after Explosive Hinge and Hip Adduction.
    func testMovementLevelByMuscleHamstringListsHipHingeFirst() throws {
        let listed = SlotDrillDown.movements(
            SlotDrillDown.listedMovements(try hamstringCatalog(), muscles: [], groups: [], search: ""),
            workingRegion: "hamstring")
        XCTAssertEqual(listed.first?.name, "Hip Hinge")
        XCTAssertEqual(listed.prefix(4).map(\.name), ["Hip Hinge", "Knee Flexion", "Explosive Hinge", "Hip Adduction"])
    }

    /// #2448: staging's catalog links the same three hamstring muscles as
    /// primary on Explosive Hinge, Hip Hinge, its variants and Knee Flexion, so
    /// they tie on tier and links, and by name alone Hip Hinge listed second.
    private func stagingHamstringCatalog() throws -> [Movement] {
        let hamstrings: [(name: String, primary: Bool, region: String?)] = [("Biceps Femoris", true, "hamstring"),
                                                                           ("Semimembranosus", true, "hamstring"),
                                                                           ("Semitendinosus", true, "hamstring")]
        let glutes: [(name: String, primary: Bool, region: String?)] = [("Gluteus Maximus", true, "gluteal")]
        return [try movement(id: "explosive", name: "Explosive Hinge", links: glutes + hamstrings),
                try movement(id: "hinge", name: "Hip Hinge", links: glutes + hamstrings),
                try movement(id: "conventional", name: "Hip Hinge (Conventional)", links: glutes + hamstrings),
                try movement(id: "romanian", name: "Hip Hinge (Romanian)", links: glutes + hamstrings),
                try movement(id: "single", name: "Hip Hinge (Single Leg)", links: glutes + hamstrings),
                try movement(id: "curl", name: "Knee Flexion", links: hamstrings)]
    }

    func testStagingHamstringTieListsHipHingeFirst() throws {
        let listed = SlotDrillDown.movements(
            SlotDrillDown.listedMovements(try stagingHamstringCatalog(), muscles: [], groups: [], search: ""),
            workingRegion: "hamstring")
        // The patterns lead the tie, then the rest by name.
        XCTAssertEqual(listed.map(\.name), ["Hip Hinge", "Knee Flexion", "Explosive Hinge", "Hip Hinge (Conventional)",
                                            "Hip Hinge (Romanian)", "Hip Hinge (Single Leg)"])
    }

    func testPatternsMatchByNameInAnyCase() {
        XCTAssertTrue(SlotDrillDown.isPattern("hip hinge"))
        XCTAssertTrue(SlotDrillDown.isPattern("Knee Flexion"))
        XCTAssertFalse(SlotDrillDown.isPattern("Explosive Hinge"))
        XCTAssertFalse(SlotDrillDown.isPattern("Hip Hinge (Romanian)"))
    }

    /// #2453: staging linked one hamstring muscle to each hinge and to Knee
    /// Flexion, so they tied and Explosive Hinge led by name. The migration
    /// links Hip Hinge's three hamstring heads as primary, which puts it first.
    func testHipHingeWithItsHamstringHeadsLeadsStagingsHinges() throws {
        let oneHead: [(name: String, primary: Bool, region: String?)] = [("Biceps Femoris", true, "hamstring")]
        let catalog = [try movement(id: "explosive", name: "Explosive Hinge", links: oneHead),
                       try movement(id: "hinge", name: "Hip Hinge",
                                    links: [("Biceps Femoris", true, "hamstring"),
                                            ("Semitendinosus", true, "hamstring"),
                                            ("Semimembranosus", true, "hamstring")]),
                       try movement(id: "conventional", name: "Hip Hinge (Conventional)", links: oneHead),
                       try movement(id: "romanian", name: "Hip Hinge (Romanian)", links: oneHead),
                       try movement(id: "curl", name: "Knee Flexion", links: oneHead)]
        let listed = SlotDrillDown.movements(
            SlotDrillDown.listedMovements(catalog, muscles: [], groups: [], search: ""),
            workingRegion: "hamstring")
        // The one-head tie goes to the pattern, Knee Flexion, then by name (#2448).
        XCTAssertEqual(listed.map(\.id), ["hinge", "curl", "explosive", "conventional", "romanian"])
    }

    func testByMuscleCopyIsInTheCopyList() {
        XCTAssertTrue(SlotDrillDownCopy.all.contains(SlotDrillDownCopy.byMuscle))
        XCTAssertEqual(SlotDrillDownCopy.clearMuscle("Hamstring"), "Clear Hamstring filter")
    }
}
