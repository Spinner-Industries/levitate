import AuthKit
import Foundation

extension APIClient {
    /// The user's open pain-substitution suggestions, newest first.
    func listPainSuggestions() async throws -> [PainSuggestion] {
        try await get("/pain-suggestions")
    }

    func dismissPainSuggestion(id: String) async throws -> PainSuggestion {
        try await post("/pain-suggestions/\(id)/dismiss")
    }
}
