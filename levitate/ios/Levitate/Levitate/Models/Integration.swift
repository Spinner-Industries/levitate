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
    /// A new connection's first import is still running.
    let importing: Bool
    /// How many activities came from the provider.
    let importedCount: Int

    var id: String { provider }

    var lastSyncDate: Date? { lastSyncAt.flatMap(ServerDate.parse) }

    enum CodingKeys: String, CodingKey {
        case provider, name, available, connected, status, importing
        case accountName = "account_name"
        case lastSyncAt = "last_sync_at"
        case lastError = "last_error"
        case importedCount = "imported_count"
    }
}

/// Connecting a provider from the app: the API is asked for the provider's
/// authorization page (`client=app` answers its URL rather than redirecting,
/// which the in-app web authentication session could not follow with the
/// user's token), and the flow ends on `levitate://integrations` with its
/// result.
enum IntegrationConnect {
    /// Providers whose connect flow is wired; any other available one offers
    /// a disabled Connect.
    static let providers: Set<String> = ["strava"]

    static let callbackScheme = "levitate"

    static func path(provider: String, includePrivate: Bool) -> String {
        "/integrations/\(provider)/connect?client=app" + (includePrivate ? "&include_private=true" : "")
    }

    /// The API's answer: the authorization page to open.
    struct Answer: Decodable {
        let url: URL
    }
}

/// How a connect flow went, from the `?provider=…&result=…` it came back
/// with: who was connected, or why not.
struct IntegrationConnectResult: Equatable {
    let ok: Bool
    let message: String

    init(ok: Bool, message: String) {
        self.ok = ok
        self.message = message
    }

    private static let failures = [
        "denied": "you did not allow Levitate access.",
        "missing_scope": "Levitate needs permission to read your activities. Connect again and leave that box ticked.",
        "invalid_state": "the sign-in took too long or was already used. Try again.",
        "expired": "the sign-in took too long or was already used. Try again.",
        "unavailable": "it is not set up on this server.",
    ]

    /// Nil when `callback` carries no result for a provider in `providers`.
    init?(callback: URL, providers: [Integration]) {
        let items = URLComponents(url: callback, resolvingAgainstBaseURL: false)?.queryItems ?? []
        let value = { (name: String) in items.first { $0.name == name }?.value }
        guard let result = value("result"), let p = providers.first(where: { $0.provider == value("provider") }) else {
            return nil
        }
        if result == "connected" {
            self.init(ok: true, message: p.accountName.map { "Connected \(p.name) as \($0)." } ?? "Connected \(p.name).")
        } else {
            self.init(ok: false, message: "\(p.name) was not connected: \(Self.failures[result] ?? "something went wrong. Try again.")")
        }
    }
}

/// What a provider's row says and offers.
struct IntegrationCard: Equatable {
    enum Connect: Equatable {
        case hidden
        case disabled
        case enabled
    }

    let state: String
    /// Why a connection needs reconnecting, or why its last sync stopped.
    let reason: String?
    /// The first import's progress while it runs.
    let importing: String?
    let connect: Connect
    let canDisconnect: Bool

    init(_ p: Integration) {
        let offer: Connect = !p.available ? .hidden : (IntegrationConnect.providers.contains(p.provider) ? .enabled : .disabled)
        var progress: String?
        if p.connected && p.status == "needs_reconnect" {
            state = "Needs reconnecting"
            reason = p.lastError
            connect = offer
            canDisconnect = true
        } else if p.connected {
            state = p.accountName.map { "Connected as \($0)" } ?? "Connected"
            reason = p.lastError
            connect = .hidden
            canDisconnect = true
            if p.importing {
                let count = p.importedCount
                progress = "Importing your last 90 days from \(p.name)… \(count) \(count == 1 ? "activity" : "activities") so far."
            }
        } else {
            state = p.available ? "Not connected" : "Not set up here"
            reason = nil
            connect = offer
            canDisconnect = false
        }
        importing = progress
    }
}
