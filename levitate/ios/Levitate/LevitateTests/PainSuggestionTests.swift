import XCTest
@testable import Levitate

/// ADR 031 Task 19: decoding a pain-substitution suggestion and hiding dismissed ones.
final class PainSuggestionTests: XCTestCase {
    private func suggestion(id: String, substitute: String?) throws -> PainSuggestion {
        let sub = substitute.map { "\"\($0)\"" } ?? "null"
        let json = """
        {"id":"\(id)","user_id":"u1","movement_key":"name:back squat","exercise_name":"Back Squat",
         "substitute_movement_id":null,"substitute_name":\(sub),
         "message":"You reported pain during Back Squat in 2 sessions within 14 days. If you'd like, you could swap it for Goblet Squat, a similar movement. If the pain persists, consider talking to a qualified health professional.",
         "created_at":"2026-10-09T15:00:00Z","dismissed_at":null}
        """
        return try JSONDecoder().decode(PainSuggestion.self, from: Data(json.utf8))
    }

    func testDecodes() throws {
        let s = try suggestion(id: "a", substitute: "Goblet Squat")
        XCTAssertEqual(s.exerciseName, "Back Squat")
        XCTAssertEqual(s.substituteName, "Goblet Squat")
        XCTAssertEqual(s.title, "Consider swapping Back Squat")
        XCTAssertTrue(s.message.contains("professional"))
        XCTAssertNil(try suggestion(id: "b", substitute: nil).substituteName)
    }

    func testVisibleHidesDismissed() throws {
        let all = [try suggestion(id: "a", substitute: nil), try suggestion(id: "b", substitute: nil)]
        XCTAssertEqual(PainSuggestion.visible(all, dismissed: ["a"]).map(\.id), ["b"])
        XCTAssertEqual(PainSuggestion.visible(all, dismissed: []).count, 2)
    }
}
