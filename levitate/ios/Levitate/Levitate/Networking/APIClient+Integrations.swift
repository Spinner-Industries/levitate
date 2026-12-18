import AuthKit
import Foundation

extension APIClient {
    /// Every provider with the caller's connection to it.
    func fetchIntegrations() async throws -> [Integration] {
        try await get("/integrations")
    }

    /// The authorization page that connects `provider`, to open in the web
    /// authentication session; `includePrivate` also asks for the activities
    /// the user keeps private there.
    func integrationConnectURL(provider: String, includePrivate: Bool) async throws -> URL {
        let answer: IntegrationConnect.Answer = try await get(IntegrationConnect.path(provider: provider, includePrivate: includePrivate))
        return answer.url
    }

    /// Disconnects the caller from `provider`; the API revokes it there too.
    func disconnectIntegration(provider: String) async throws {
        try await delete("/integrations/\(provider)")
    }
}
