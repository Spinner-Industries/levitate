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

/// How a provider connects: the API route that answers with the provider's
/// consent page, opened in an in-app web authentication session, and the
/// route that finishes the connect with what the session comes back with.
/// The provider sends the browser to Levitate's web page, which, with no web
/// session (the sheet keeps no cookies), hands its answer back on
/// `levitate://`.
struct IntegrationConnectFlow: Equatable {
    let connectPath: String
    let callbackPath: String
    var callbackScheme = "levitate"

    static let googleCalendar = IntegrationConnectFlow(
        connectPath: "/integrations/google-calendar/connect",
        callbackPath: "/integrations/google-calendar/callback"
    )

    /// Each integration's own task adds its flow here; until then its Connect
    /// is disabled.
    private static let flows: [String: IntegrationConnectFlow] = ["google_calendar": .googleCalendar]

    static func flow(for provider: String) -> IntegrationConnectFlow? {
        flows[provider]
    }

    /// The finishing request's path for the URL the session ended on: only
    /// the provider's code, state and error ride along. Nil for a URL that is
    /// not this flow's.
    func callbackRequestPath(for url: URL) -> String? {
        guard url.scheme == callbackScheme,
              let items = URLComponents(url: url, resolvingAgainstBaseURL: false)?.queryItems else { return nil }
        var query = URLComponents()
        query.queryItems = ["code", "state", "error"].compactMap { name in
            items.first { $0.name == name && !($0.value ?? "").isEmpty }
        }
        guard query.queryItems?.contains(where: { $0.name == "state" }) == true,
              let encoded = query.percentEncodedQuery else { return nil }
        // A query's "+" reads as a space on the server.
        return "\(callbackPath)?\(encoded.replacingOccurrences(of: "+", with: "%2B"))"
    }
}

/// What a provider's row explains beyond its state, and what disconnecting
/// asks.
enum IntegrationCopy {
    /// The lines under a provider's state: once connected, where things go,
    /// and what changes made there do.
    static func notes(for p: Integration) -> [String] {
        guard p.provider == "google_calendar", p.available || p.connected else { return [] }
        let always = [
            "Moving a workout's event to another day or time moves the workout here; deleting the event unschedules it. Other edits (its title, description or length) are put back.",
        ]
        return p.connected
            ? ["Your scheduled workouts go on a calendar named Levitate in your Google Calendar."] + always
            : always
    }

    /// Whether disconnecting asks to delete what the integration made there.
    static func asksToDeleteCalendar(_ provider: String) -> Bool {
        provider == "google_calendar"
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
