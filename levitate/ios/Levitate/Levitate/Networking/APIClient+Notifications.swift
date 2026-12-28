import AuthKit
import Foundation

// MARK: - Push notifications

extension APIClient {
    /// `PUT /devices/{token}`: this device gets the signed-in user's pushes,
    /// moving the token from any account that had it, sent to the app with
    /// `bundleID`.
    func registerDevice(token: String, environment: String, bundleID: String?) async throws {
        struct Body: Encodable {
            let environment: String
            let bundleID: String?

            enum CodingKeys: String, CodingKey {
                case environment
                case bundleID = "bundle_id"
            }
        }
        struct Device: Decodable { let token: String }
        let _: Device = try await put("/devices/\(token)", body: Body(environment: environment, bundleID: bundleID))
    }

    func unregisterDevice(token: String) async throws {
        try await delete("/devices/\(token)")
    }

    func fetchNotificationPrefs() async throws -> NotificationPrefs {
        try await get("/me/notification-prefs")
    }

    /// `PATCH /me/notification-prefs` with one group; answers them all.
    func updateNotificationPrefs(_ change: [String: Bool]) async throws -> NotificationPrefs {
        let data = try await sendRaw("PATCH", "/me/notification-prefs", contentType: "application/json",
                                     body: JSONEncoder().encode(change))
        return try JSONDecoder().decode(NotificationPrefs.self, from: data)
    }
}

/// Where `PushNotifications` sends the device token.
protocol PushDeviceSource {
    func register(token: String, environment: String, bundleID: String?) async throws
    func unregister(token: String) async throws
}

struct APIPushDeviceSource: PushDeviceSource {
    func register(token: String, environment: String, bundleID: String?) async throws {
        try await APIClient.shared.registerDevice(token: token, environment: environment, bundleID: bundleID)
    }

    func unregister(token: String) async throws {
        try await APIClient.shared.unregisterDevice(token: token)
    }
}

/// What Settings → Notifications reads and writes, so UI tests can run it
/// against `NotificationPrefsUITestStub`.
protocol NotificationPrefsSource {
    func fetch() async throws -> NotificationPrefs
    func set(_ group: NotificationPrefs.Group, _ on: Bool) async throws -> NotificationPrefs
}

struct APINotificationPrefsSource: NotificationPrefsSource {
    func fetch() async throws -> NotificationPrefs {
        try await APIClient.shared.fetchNotificationPrefs()
    }

    func set(_ group: NotificationPrefs.Group, _ on: Bool) async throws -> NotificationPrefs {
        try await APIClient.shared.updateNotificationPrefs(group.change(on))
    }
}

/// The preferences in memory for the launch, under `--ui-testing-social`.
final class NotificationPrefsUITestStub: NotificationPrefsSource {
    static let shared = NotificationPrefsUITestStub()

    private var prefs = NotificationPrefs.allOn

    func fetch() async throws -> NotificationPrefs { prefs }

    func set(_ group: NotificationPrefs.Group, _ on: Bool) async throws -> NotificationPrefs {
        prefs[group] = on
        return prefs
    }
}

enum NotificationPrefsSources {
    /// The API, unless a UI test launched with `--ui-testing-social`.
    static var current: NotificationPrefsSource {
        SocialUITestStub.isEnabled ? NotificationPrefsUITestStub.shared : APINotificationPrefsSource()
    }
}
