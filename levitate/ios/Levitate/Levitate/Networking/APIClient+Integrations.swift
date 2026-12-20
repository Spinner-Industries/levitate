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
    /// With deleteCalendar it also deletes the calendar the integration made
    /// (Google Calendar's Levitate calendar); with deleteActivities, the
    /// activities that came from it (Apple Health's workouts).
    func disconnectIntegration(provider: String, deleteCalendar: Bool = false, deleteActivities: Bool = false) async throws {
        let query = deleteCalendar ? "?delete_calendar=true" : (deleteActivities ? "?delete_activities=true" : "")
        try await delete("/integrations/\(provider)\(query)")
    }

    /// `POST /activities/import/apple-health`: one batch of Health's changes.
    /// The first marks Apple Health connected.
    func importAppleHealth(_ batch: AppleHealthBatch) async throws -> AppleHealthImportResult {
        try await post("/activities/import/apple-health", body: batch)
    }

    /// The provider's consent page, for flow's connect.
    func integrationConsentURL(_ flow: IntegrationConnectFlow) async throws -> URL {
        struct Consent: Decodable { let url: URL }
        let consent: Consent = try await get(flow.connectPath)
        return consent.url
    }

    /// Finishes a connect with the provider's answer (a path from
    /// IntegrationConnectFlow.callbackRequestPath); the connection it made.
    func finishIntegrationConnect(_ path: String) async throws -> Integration {
        try await get(path)
    }
}
