import AuthKit
import Foundation

extension APIClient {
    func scheduleSuggestion(previousDismissal: Date?) async throws -> ScheduleSuggestion {
        try await get(ScheduleSuggestion.path(previousDismissal: previousDismissal))
    }
}
