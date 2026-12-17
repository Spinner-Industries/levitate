import AuthKit
import Foundation

extension APIClient {
    /// Every provider with the caller's connection to it.
    func fetchIntegrations() async throws -> [Integration] {
        try await get("/integrations")
    }

    /// Disconnects the caller from `provider`; the API revokes it there too.
    func disconnectIntegration(provider: String) async throws {
        try await delete("/integrations/\(provider)")
    }
}
