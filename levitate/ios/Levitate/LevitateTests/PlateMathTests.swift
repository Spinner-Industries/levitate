import XCTest
@testable import Levitate

/// The plate calculator (#2359): per-side plates for a target, or the closest
/// weight the bar and plates can make.
final class PlateMathTests: XCTestCase {

    private let lbPlates: [Double] = [45, 35, 25, 10, 5, 2.5]
    private let kgPlates: [Double] = [25, 20, 15, 10, 5, 2.5, 1.25]

    // MARK: - Exact loads

    func testExactPoundLoad() {
        let load = PlateMath.load(target: 225, bar: 45, plates: lbPlates)
        XCTAssertEqual(load.perSide, [45, 45])
        XCTAssertEqual(load.total, 225)
        XCTAssertTrue(load.isExact)
    }

    func testExactPoundLoadUsesSmallPlates() {
        let load = PlateMath.load(target: 140, bar: 45, plates: lbPlates)
        XCTAssertEqual(load.perSide, [45, 2.5])
        XCTAssertTrue(load.isExact)
    }

    func testExactKilogramLoad() {
        let load = PlateMath.load(target: 102.5, bar: 20, plates: kgPlates)
        XCTAssertEqual(load.perSide, [25, 15, 1.25])
        XCTAssertEqual(load.total, 102.5)
        XCTAssertTrue(load.isExact)
    }

    /// Greedy largest-first would strand 15 lb after a 45; the search finds 35 + 25.
    func testFindsLoadsGreedyWouldMiss() {
        let load = PlateMath.load(target: 165, bar: 45, plates: [45, 35, 25])
        XCTAssertEqual(load.perSide, [35, 25])
        XCTAssertTrue(load.isExact)
    }

    func testPrefersFewestPlates() {
        let load = PlateMath.load(target: 95, bar: 45, plates: lbPlates)
        XCTAssertEqual(load.perSide, [25])
    }

    func testOneLoadedSideCountsPlatesOnce() {
        let load = PlateMath.load(target: 90, bar: 45, plates: lbPlates, sides: 1)
        XCTAssertEqual(load.perSide, [45])
        XCTAssertEqual(load.total, 90)
        XCTAssertTrue(load.isExact)
    }

    // MARK: - Unreachable targets

    func testUnreachablePoundTargetRoundsToClosest() {
        let load = PlateMath.load(target: 137, bar: 45, plates: lbPlates)
        XCTAssertEqual(load.total, 135)
        XCTAssertEqual(load.perSide, [45])
        XCTAssertFalse(load.isExact)
    }

    func testUnreachableTargetCanRoundUp() {
        let load = PlateMath.load(target: 139, bar: 45, plates: lbPlates)
        XCTAssertEqual(load.total, 140)
        XCTAssertFalse(load.isExact)
    }

    func testTieBreaksToTheLighterLoad() {
        // 137.5 sits halfway between 135 and 140.
        let load = PlateMath.load(target: 137.5, bar: 45, plates: lbPlates)
        XCTAssertEqual(load.total, 135)
    }

    func testUnreachableKilogramTargetRoundsToClosest() {
        let load = PlateMath.load(target: 61, bar: 20, plates: kgPlates)
        XCTAssertEqual(load.total, 60)
        XCTAssertEqual(load.perSide, [20])
        XCTAssertFalse(load.isExact)
    }

    func testTargetBelowTheBarIsTheEmptyBar() {
        let load = PlateMath.load(target: 30, bar: 45, plates: lbPlates)
        XCTAssertEqual(load.perSide, [])
        XCTAssertEqual(load.total, 45)
        XCTAssertFalse(load.isExact)
    }

    func testTargetEqualToTheBarIsExact() {
        let load = PlateMath.load(target: 20, bar: 20, plates: kgPlates)
        XCTAssertEqual(load.perSide, [])
        XCTAssertTrue(load.isExact)
    }

    func testNoPlatesLeavesTheEmptyBar() {
        let load = PlateMath.load(target: 100, bar: 45, plates: [])
        XCTAssertEqual(load.total, 45)
        XCTAssertFalse(load.isExact)
    }

    // MARK: - Which exercises, defaults and storage

    func testAppliesToBarWeightTypes() {
        for type in ["barbell", "ez_bar", "ezBar", "trap_bar", "landmine"] {
            XCTAssertTrue(PlateMath.applies(to: type), type)
        }
        XCTAssertFalse(PlateMath.applies(to: "dumbbell"))
        XCTAssertFalse(PlateMath.applies(to: nil))
    }

    func testLandmineLoadsOneSide() {
        XCTAssertEqual(PlateMath.loadedSides(weightType: "landmine"), 1)
        XCTAssertEqual(PlateMath.loadedSides(weightType: "barbell"), 2)
    }

    func testDefaults() {
        XCTAssertEqual(PlateMath.defaultBar(unit: "lb"), 45)
        XCTAssertEqual(PlateMath.defaultBar(unit: "kg"), 20)
        XCTAssertEqual(PlateMath.defaultPlates(unit: "lb"), [45, 35, 25, 10, 5, 2.5])
        XCTAssertEqual(PlateMath.defaultPlates(unit: "kg"), [25, 20, 15, 10, 5, 2.5, 1.25])
    }

    func testStoredPlatesRoundTrip() {
        let stored = PlateMath.storedPlates([2.5, 45, 10])
        XCTAssertEqual(stored, "45,10,2.5")
        XCTAssertEqual(PlateMath.plates(stored: stored, unit: "lb"), [45, 10, 2.5])
    }

    func testEmptyStoredPlatesAreTheDefaults() {
        XCTAssertEqual(PlateMath.plates(stored: "", unit: "kg"), PlateMath.defaultPlates(unit: "kg"))
    }

    func testStoredBarFallsBackToTheDefault() {
        XCTAssertEqual(PlateMath.bar(stored: 0, unit: "kg"), 20)
        XCTAssertEqual(PlateMath.bar(stored: 35, unit: "lb"), 35)
    }
}
