import AuthKit
import Foundation

extension APIClient {
    /// Earned badges and progress toward each family's next tier (ADR 052).
    func fetchBadges() async throws -> BadgesSummary {
        try await get("/badges")
    }
}
