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
    /// a disabled Connect. Google Calendar's is IntegrationConnectFlow.
    static let providers: Set<String> = ["strava", "google_calendar", "wahoo"]

    /// Providers that import activities, whose row shows the first import's
    /// progress.
    static let importers: Set<String> = ["strava", "wahoo"]

    static let callbackScheme = "levitate"

    /// `includePrivate` asks Strava for private activities too; no other
    /// provider has such a choice.
    static func path(provider: String, includePrivate: Bool) -> String {
        "/integrations/\(provider)/connect?client=app" + (includePrivate && provider == "strava" ? "&include_private=true" : "")
    }

    /// Disconnecting `provider`: `deleteCalendar` also deletes the calendar
    /// it made (Google Calendar's Levitate calendar), `deleteActivities` the
    /// activities imported from it.
    static func disconnectPath(provider: String, deleteCalendar: Bool = false, deleteActivities: Bool = false) -> String {
        let query = deleteCalendar ? "?delete_calendar=true" : (deleteActivities ? "?delete_activities=true" : "")
        return "/integrations/\(provider)\(query)"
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

    /// The providers that connect this way; Strava connects through
    /// IntegrationConnect.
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

    /// Whether disconnecting asks to delete the activities it brought:
    /// Apple Health's, and an importer's (Strava's, Wahoo's).
    static func asksToDeleteActivities(_ provider: String) -> Bool {
        provider == AppleHealthIntegration.provider || IntegrationConnect.importers.contains(provider)
    }

    /// What Apple Health's row says when its syncs have found no workouts:
    /// HealthKit never says whether read access was denied.
    static let appleHealthFoundNothing =
        "No workouts came from Apple Health. If you have some, check that Levitate may read them: Settings → Health → Data Access → Levitate."
}

/// Apple Health is connected on the device, not through a consent page: the
/// app asks HealthKit for access and sends what it reads (AppleHealthSync).
enum AppleHealthIntegration {
    static let provider = "apple_health"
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
    /// Apple Health's "Sync now", once this device is connected.
    var canSyncNow = false

    /// `appleHealth` is this device's side of Apple Health, which only its
    /// row reads.
    init(_ p: Integration, appleHealth: AppleHealthStatus = AppleHealthStatus()) {
        if p.provider == AppleHealthIntegration.provider {
            self.init(appleHealth: p, here: appleHealth)
        } else {
            self.init(connectedAccount: p)
        }
    }

    /// A provider connected through its consent page.
    private init(connectedAccount p: Integration) {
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
            if p.importing && IntegrationConnect.importers.contains(p.provider) {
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

    /// Connected here, it syncs; connected only on another device (or this
    /// one's connection forgotten), it can be connected here too.
    private init(appleHealth p: Integration, here: AppleHealthStatus) {
        let connected = p.connected || here.connectedHere
        if !here.available {
            state = "Not available on this device"
            connect = .hidden
        } else {
            state = connected ? "Connected" : "Not connected"
            connect = here.connectedHere ? .hidden : .enabled
        }
        reason = p.lastError ?? (here.foundNothing ? IntegrationCopy.appleHealthFoundNothing : nil)
        importing = nil
        canDisconnect = connected
        canSyncNow = here.available && here.connectedHere
    }
}
