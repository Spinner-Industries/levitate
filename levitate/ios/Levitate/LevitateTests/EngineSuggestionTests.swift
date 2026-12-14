import XCTest
@testable import Levitate

/// ADR 031 Task 21: engine suggestions — decoding, reasons, labels, and what an entry means.
final class EngineSuggestionTests: XCTestCase {
    private func suggestion(field: String = "target_weight", current: Double = 50, suggested: Double = 55,
                            unit: String? = "lb", reason: String = "Raised Dumbbell Row from 50 to 55 lb.") throws -> EngineSuggestion {
        let unitJSON = unit.map { "\"\($0)\"" } ?? "null"
        let json = """
        {"id":"s1","user_id":"u1","rule":"load_progression","workout_id":"w1","workout_exercise_id":"e1",
         "exercise_name":"Dumbbell Row","muscle_group":null,"reason":"\(reason)","field":"\(field)",
         "current_value":\(current),"suggested_value":\(suggested),"unit":\(unitJSON),"sets":[],
         "decision":null,"chosen_value":null,"decided_at":null,"created_at":"2026-10-09T15:00:00Z"}
        """
        return try JSONDecoder().decode(EngineSuggestion.self, from: Data(json.utf8))
    }

    func testNoSuggestionWithoutAReason() throws {
        let shown = try suggestion()
        let blank = try suggestion(reason: "   ")
        XCTAssertTrue(shown.isShowable)
        XCTAssertFalse(blank.isShowable)
        XCTAssertEqual(EngineSuggestion.showable([shown, blank]).map(\.id), ["s1"])
    }

    func testLabelsAndPrefill() throws {
        let load = try suggestion(current: 50, suggested: 52.5)
        XCTAssertEqual(load.label(load.currentValue), "50 lb")
        XCTAssertEqual(load.prefilled, "52.5")
        let sets = try suggestion(field: "working_sets", current: 3, suggested: 4, unit: nil)
        XCTAssertEqual(sets.label(sets.suggestedValue), "4 working sets")
        XCTAssertEqual(sets.label(1), "1 working set")
        XCTAssertEqual(sets.prefilled, "4")
    }

    func testEntryMeaning() throws {
        let load = try suggestion()
        XCTAssertEqual(load.decision(for: "55"), .accept)
        XCTAssertEqual(load.decision(for: "52,5"), .override(52.5))
        XCTAssertNil(load.decision(for: "0"))
        XCTAssertNil(load.decision(for: "heavy"))
        let sets = try suggestion(field: "working_sets", current: 3, suggested: 4, unit: nil)
        XCTAssertEqual(sets.decision(for: "4"), .accept)
        XCTAssertEqual(sets.decision(for: "3"), .override(3))
        XCTAssertNil(sets.decision(for: "3.5"))
    }

    func testDecisionNamesAndValues() {
        XCTAssertEqual(SuggestionDecision.accept.name, "accept")
        XCTAssertEqual(SuggestionDecision.reject.name, "reject")
        XCTAssertEqual(SuggestionDecision.override(52.5).name, "override")
        XCTAssertEqual(SuggestionDecision.override(52.5).chosenValue, 52.5)
        XCTAssertNil(SuggestionDecision.reject.chosenValue)
    }
}
