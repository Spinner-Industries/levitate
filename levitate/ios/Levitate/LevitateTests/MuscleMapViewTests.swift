import XCTest
@testable import Levitate

@MainActor
final class MuscleMapViewTests: XCTestCase {
    /// The 36 names the API's muscles.body_region CHECK allows.
    private let regionNames = [
        "abs", "adductors", "ankles", "biceps", "calves", "chest", "deltoids", "feet",
        "forearm", "frontDeltoid", "gluteal", "hamstring", "hands", "head", "hipFlexors",
        "innerQuad", "knees", "lowerAbs", "lowerBack", "lowerChest", "lowerTrapezius",
        "neck", "obliques", "outerQuad", "quadriceps", "rearDeltoid", "rhomboids",
        "rotatorCuff", "serratus", "tibialis", "trapezius", "triceps", "upperAbs",
        "upperBack", "upperChest", "upperTrapezius",
    ]

    // Expected values come from the adapter itself, so the tests never name
    // MuscleMap types (only MuscleMapView.swift imports it).

    func testEveryRegionNameMapsToADistinctMuscle() {
        XCTAssertEqual(regionNames.count, 36)
        for name in regionNames {
            XCTAssertNotNil(BodyRegion.muscle(for: name), name)
        }
        XCTAssertEqual(Set(regionNames.compactMap(BodyRegion.muscle(for:))).count, 36)
    }

    func testUnknownRegionIsNil() {
        XCTAssertNil(BodyRegion.muscle(for: "lats"))
        XCTAssertNil(BodyRegion.muscle(for: "upper-back"))
        XCTAssertNil(BodyRegion.muscle(for: ""))
    }

    func testPrimaryWinsWhenARegionIsInBothLists() {
        let highlights = MuscleMapView.highlights(primary: ["gluteal", "hamstring"], secondary: ["hamstring", "lowerBack"])
        XCTAssertEqual(highlights.primary, ["gluteal", "hamstring"].compactMap(BodyRegion.muscle(for:)))
        XCTAssertEqual(highlights.secondary, ["lowerBack"].compactMap(BodyRegion.muscle(for:)))
    }

    func testRepeatedAndUnknownRegionsAreDropped() {
        // Several muscles share a region (Biceps Brachii and Brachialis are both biceps).
        let highlights = MuscleMapView.highlights(primary: ["biceps", "biceps", "wings"], secondary: ["forearm", "forearm"])
        XCTAssertEqual(highlights.primary, ["biceps"].compactMap(BodyRegion.muscle(for:)))
        XCTAssertEqual(highlights.secondary, ["forearm"].compactMap(BodyRegion.muscle(for:)))
    }

    func testEmptyInputDrawsNothing() {
        XCTAssertTrue(MuscleMapView(primary: [], secondary: []).isHidden)
        XCTAssertTrue(MuscleMapView(primary: ["wings"], secondary: []).isHidden)
        XCTAssertFalse(MuscleMapView(primary: [], secondary: ["calves"]).isHidden)
    }

    func testMuscleLinkDecodesBodyRegionLeniently() throws {
        let links = try JSONDecoder().decode([MuscleLink].self, from: Data("""
        [{"name": "Vastus Medialis", "is_primary": true, "body_region": "innerQuad"},
         {"name": "Soleus", "is_primary": false}]
        """.utf8))
        XCTAssertEqual(links.map(\.bodyRegion), ["innerQuad", nil])
    }
}
