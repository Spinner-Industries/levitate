import XCTest
@testable import Levitate

final class ExerciseNamingTests: XCTestCase {
    private func name(_ n: String, _ rt: String?, _ wt: String? = nil) -> String {
        ExerciseNaming.displayName(n, resistanceType: rt, weightType: wt)
    }

    func testWeightShowsImplementInBrackets() {
        XCTAssertEqual(name("Bench Press", "weight", "dumbbell"), "Bench Press (Dumbbell)")
        XCTAssertEqual(name("Row", "weight", "cable_pulley"), "Row (Cable)")
        XCTAssertEqual(name("Curl", "weight", "ez_bar"), "Curl (EZ Bar)")
        XCTAssertEqual(name("Squat", "weight", "smith_machine"), "Squat (Smith Machine)")
    }

    func testBandBodyweightAndMachine() {
        XCTAssertEqual(name("Hip Abduction", "band"), "Hip Abduction (Band)")
        XCTAssertEqual(name("Push-Up", "bodyweight"), "Push-Up")
        XCTAssertEqual(name("Leg Press", "machine"), "Leg Press")
        XCTAssertEqual(name("Plank", nil), "Plank")
    }

    func testNameAlreadyContainingImplementIsNotRepeated() {
        XCTAssertEqual(name("Kettlebell Swing", "weight", "kettlebell"), "Kettlebell Swing")
    }

    func testRetiredResistanceTypesStillShowTheImplement() {
        XCTAssertEqual(name("Row", "dumbbell"), "Row (Dumbbell)")
        XCTAssertEqual(name("Woodchopper", "cable"), "Woodchopper (Cable)")
    }
}
