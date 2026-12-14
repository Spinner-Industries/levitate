import XCTest
@testable import Levitate

/// #2711 (ADR 065): turning an exercise figure by dragging it, by VoiceOver,
/// and back to its default view.
final class PoseTurnTests: XCTestCase {
    func testADragTurnsOneFullTurnPerFigureWidth() {
        XCTAssertEqual(PoseTurn.degrees(forDrag: 300, width: 300), 360)
        XCTAssertEqual(PoseTurn.degrees(forDrag: 75, width: 300), 90)
        XCTAssertEqual(PoseTurn.degrees(forDrag: -150, width: 300), -180)
        XCTAssertEqual(PoseTurn.degrees(forDrag: 40, width: 0), 0, "a figure with no width doesn't turn")
    }

    func testOnlyASidewaysDragTurnsSoTheScreenStillScrolls() {
        XCTAssertTrue(PoseTurn.isSideways(CGSize(width: 30, height: 5)))
        XCTAssertTrue(PoseTurn.isSideways(CGSize(width: -30, height: 20)))
        XCTAssertFalse(PoseTurn.isSideways(CGSize(width: 5, height: 30)))
        XCTAssertFalse(PoseTurn.isSideways(CGSize(width: 10, height: -10)))
    }

    func testTheTurnAddsToTheDefaultViewAndWraps() {
        XCTAssertEqual(PoseTurn.yaw(default: 0, turn: 90), 90)
        XCTAssertEqual(PoseTurn.yaw(default: 90, turn: 135), -135, "180 + 45 is −135")
        XCTAssertEqual(PoseTurn.yaw(default: -170, turn: -45), 145)
        XCTAssertEqual(PoseTurn.yaw(default: 35, turn: 720), 35, "two full turns")
        XCTAssertEqual(PoseTurn.normalized(180), -180)
        XCTAssertEqual(PoseTurn.normalized(-180), -180)
    }

    func testAResetReturnsToThePosesDefault() {
        // A double tap, and every new appearance, set the turn back to 0.
        for base in [0, 35, 90, -120] {
            XCTAssertEqual(PoseTurn.yaw(default: base, turn: 0), Double(base))
        }
    }

    func testVoiceOverStepsAnEighthOfATurn() {
        XCTAssertEqual(PoseTurn.step, 45)
        var turn = 0.0
        for _ in 0..<8 { turn += PoseTurn.step }
        XCTAssertEqual(PoseTurn.yaw(default: 0, turn: turn), 0, "eight steps come round to the start")
    }

    func testViewNamesByAngle() {
        XCTAssertEqual(PoseTurn.viewName(yaw: 0), "side")
        XCTAssertEqual(PoseTurn.viewName(yaw: 20), "side")
        XCTAssertEqual(PoseTurn.viewName(yaw: 35), "front three-quarter")
        XCTAssertEqual(PoseTurn.viewName(yaw: 45), "front three-quarter")
        XCTAssertEqual(PoseTurn.viewName(yaw: 90), "front")
        XCTAssertEqual(PoseTurn.viewName(yaw: 135), "front three-quarter, other side")
        XCTAssertEqual(PoseTurn.viewName(yaw: 180), "other side")
        XCTAssertEqual(PoseTurn.viewName(yaw: -180), "other side")
        XCTAssertEqual(PoseTurn.viewName(yaw: -135), "back three-quarter, other side")
        XCTAssertEqual(PoseTurn.viewName(yaw: -90), "back")
        XCTAssertEqual(PoseTurn.viewName(yaw: -45), "back three-quarter")
        XCTAssertEqual(PoseTurn.viewName(yaw: 450), "front", "past a full turn")
        XCTAssertEqual(Set(PoseTurn.viewNames).count, 8)
    }

    func testTheFigureIsLabelledWithTheExerciseName() {
        XCTAssertEqual(PoseFigureCopy.figureLabel("Back Squat"), "Back Squat figure")
    }
}
