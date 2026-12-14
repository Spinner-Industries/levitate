import AuthKit
import Foundation

extension APIClient {
    /// The open engine suggestions on a workout version.
    func engineSuggestions(workoutId: String) async throws -> [EngineSuggestion] {
        try await get("/my-workouts/\(workoutId)/suggestions")
    }

    func decideSuggestion(id: String, _ decision: SuggestionDecision) async throws -> EngineSuggestion {
        struct Body: Encodable {
            let decision: String
            let chosen_value: Double?
        }
        return try await post("/suggestions/\(id)/decision",
                              body: Body(decision: decision.name, chosen_value: decision.chosenValue))
    }

    /// Records the answer to a suggestion that lives only on the device (the
    /// schedule suggestion), for the rule's accept and reject rates.
    func recordSuggestionDecision(rule: String, _ decision: SuggestionDecision, reason: String) async throws {
        struct Body: Encodable {
            let rule: String
            let decision: String
            let reason: String
        }
        try await post("/suggestion-decisions", body: Body(rule: rule, decision: decision.name, reason: reason))
    }

    func acceptPainSuggestion(id: String) async throws -> PainSuggestion {
        try await post("/pain-suggestions/\(id)/accept")
    }
}
