import Foundation

/// A service the user can connect, from `GET /integrations`, with their
/// connection to it. It never carries a token.
struct Integration: Identifiable, Codable, Equatable {
    let provider: String
    let name: String
    let available: Bool
    let connected: Bool
    let status: String?
    let accountName: String?
    let lastSyncAt: String?
    let lastError: String?

    var id: String { provider }

    var lastSyncDate: Date? { lastSyncAt.flatMap(ServerDate.parse) }

    enum CodingKeys: String, CodingKey {
        case provider, name, available, connected, status
        case accountName = "account_name"
        case lastSyncAt = "last_sync_at"
        case lastError = "last_error"
    }
}

/// Where a provider's Connect goes: its connect page, opened in an in-app web
/// authentication session, and the scheme its redirect comes back on.
struct IntegrationConnectFlow: Equatable {
    let url: URL
    let callbackScheme: String

    /// Each integration's own task adds its flow here; until then its Connect
    /// is disabled.
    private static let flows: [String: IntegrationConnectFlow] = [:]

    static func flow(for provider: String) -> IntegrationConnectFlow? {
        flows[provider]
    }
}

/// What a provider's row says and offers.
struct IntegrationCard: Equatable {
    enum Connect: Equatable {
        case hidden
        case disabled
        case enabled(IntegrationConnectFlow)
    }

    let state: String
    /// Why a connection needs reconnecting.
    let reason: String?
    let connect: Connect
    let canDisconnect: Bool

    init(_ p: Integration, connectFlow: IntegrationConnectFlow? = nil) {
        let offer: Connect = p.available ? (connectFlow.map(Connect.enabled) ?? .disabled) : .hidden
        if p.connected && p.status == "needs_reconnect" {
            state = "Needs reconnecting"
            reason = p.lastError
            connect = offer
            canDisconnect = true
        } else if p.connected {
            state = p.accountName.map { "Connected as \($0)" } ?? "Connected"
            reason = nil
            connect = .hidden
            canDisconnect = true
        } else {
            state = p.available ? "Not connected" : "Not available here"
            reason = nil
            connect = offer
            canDisconnect = false
        }
    }
}
