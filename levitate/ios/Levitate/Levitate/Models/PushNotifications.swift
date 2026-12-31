import AuthKit
import Combine
import Foundation
import UIKit
import UserNotifications

/// Where a tapped push opens, from the kind and ids the API's worker
/// puts beside the alert.
enum NotificationRoute: Identifiable, Equatable {
    case post(UUID)
    case profile(UUID)
    case followRequests
    case shareInbox
    case coachConversation(String)
    /// A together-session invite: the session to join.
    case together(UUID)
    /// An admin's push about a new user report, or an account blocked by
    /// more than one person: the User Reports queue.
    case userReports

    var id: String {
        switch self {
        case .post(let id): "post-\(id)"
        case .profile(let id): "profile-\(id)"
        case .followRequests: "followRequests"
        case .shareInbox: "shareInbox"
        case .coachConversation(let id): "coach-\(id)"
        case .together(let id): "together-\(id)"
        case .userReports: "userReports"
        }
    }

    /// Nil for a payload that is not a push from the API, or lacks the id
    /// its kind needs.
    init?(payload: [String: String]) {
        func uuid(_ key: String) -> UUID? { payload[key].flatMap(UUID.init(uuidString:)) }
        switch payload["kind"] {
        case "fist_bump", "comment":
            guard let id = uuid("post_id") else { return nil }
            self = .post(id)
        case "follow_request":
            self = .followRequests
        case "new_follower", "follow_accepted":
            guard let id = uuid("actor_id") else { return nil }
            self = .profile(id)
        case "workout_share":
            self = .shareInbox
        case "coach_message":
            guard let id = payload["relationship_id"], !id.isEmpty else { return nil }
            self = .coachConversation(id)
        case "together_invite":
            guard let id = uuid("session_id") else { return nil }
            self = .together(id)
        case "user_report", "user_blocked":
            self = .userReports
        default:
            return nil
        }
    }
}

enum PushTokens {
    /// APNs hands the token over as bytes; the API takes it as hex.
    static func hex(_ token: Data) -> String {
        token.map { String(format: "%02x", $0) }.joined()
    }

    /// A development build's token only works against the APNs sandbox;
    /// TestFlight and the App Store use production.
    static var environment: String {
        #if DEBUG
        "sandbox"
        #else
        "production"
        #endif
    }
}

/// The parts of `UNUserNotificationCenter` push permission uses, so tests can
/// stand in for it.
protocol PushNotificationCenter: AnyObject {
    func authorizationStatus() async -> UNAuthorizationStatus
    func requestAuthorization(options: UNAuthorizationOptions) async throws -> Bool
}

extension UNUserNotificationCenter: PushNotificationCenter {}

/// Push notifications: permission asked once, after the user's
/// first social action; the device token uploaded whenever iOS hands one over
/// while someone is signed in, and removed on sign-out; and a tapped push
/// turned into `pendingRoute` for the tabs to open.
@MainActor
final class PushNotifications: ObservableObject {
    /// UI tests deliver a push payload at launch with
    /// `--ui-testing-push-payload=<json>`, as `xcrun simctl push` would.
    static let payloadArgumentPrefix = "--ui-testing-push-payload="
    static let askedKey = "pushPermissionAsked"

    static let shared = PushNotifications.live()

    @Published var pendingRoute: NotificationRoute?
    private(set) var token: String?

    /// Nil when push is off: under tests, where a system prompt would cover
    /// the app.
    private let center: PushNotificationCenter?
    private let devices: PushDeviceSource
    private let registerForRemote: () -> Void
    private let isSignedIn: () -> Bool
    private let defaults: UserDefaults

    init(center: PushNotificationCenter?, devices: PushDeviceSource, registerForRemote: @escaping () -> Void,
         isSignedIn: @escaping () -> Bool, defaults: UserDefaults = .standard) {
        self.center = center
        self.devices = devices
        self.registerForRemote = registerForRemote
        self.isSignedIn = isSignedIn
        self.defaults = defaults
    }

    static func live(arguments: [String] = ProcessInfo.processInfo.arguments,
                     environment: [String: String] = ProcessInfo.processInfo.environment) -> PushNotifications {
        let testing = arguments.contains(where: { $0.hasPrefix("--ui-testing") })
            || environment["XCTestConfigurationFilePath"] != nil
        let push = PushNotifications(
            center: testing ? nil : UNUserNotificationCenter.current(),
            devices: APIPushDeviceSource(),
            registerForRemote: { UIApplication.shared.registerForRemoteNotifications() },
            isSignedIn: { AuthManager.shared.isSignedIn }
        )
        if let payload = launchPayload(arguments: arguments) {
            push.handle(payload: payload)
        }
        return push
    }

    static func launchPayload(arguments: [String]) -> [String: String]? {
        guard let raw = arguments.first(where: { $0.hasPrefix(payloadArgumentPrefix) }),
              let object = try? JSONSerialization.jsonObject(with: Data(raw.dropFirst(payloadArgumentPrefix.count).utf8)),
              let dictionary = object as? [String: Any] else { return nil }
        return stringPayload(dictionary)
    }

    /// The payload's top-level string values: the kind and its ids.
    nonisolated static func stringPayload(_ userInfo: [AnyHashable: Any]) -> [String: String] {
        var payload: [String: String] = [:]
        for (key, value) in userInfo {
            if let key = key as? String, let value = value as? String {
                payload[key] = value
            }
        }
        return payload
    }

    /// After a follow, fist bump, comment, sent workout or coach message:
    /// asks for permission the first time, and registers once it is given.
    func askAfterSocialAction() async {
        guard let center, !defaults.bool(forKey: Self.askedKey) else { return }
        defaults.set(true, forKey: Self.askedKey)
        switch await center.authorizationStatus() {
        case .notDetermined:
            if (try? await center.requestAuthorization(options: [.alert, .sound, .badge])) == true {
                registerForRemote()
            }
        case .authorized, .provisional, .ephemeral:
            registerForRemote()
        default:
            break
        }
    }

    /// Once signed in: asks iOS for the token again when permission is
    /// already given, so a new or changed token reaches the API.
    func registerIfAuthorized() async {
        guard let center else { return }
        switch await center.authorizationStatus() {
        case .authorized, .provisional, .ephemeral:
            registerForRemote()
        default:
            break
        }
    }

    func didRegister(deviceToken: Data) async {
        let hex = PushTokens.hex(deviceToken)
        token = hex
        guard isSignedIn() else { return }
        try? await devices.register(token: hex, environment: PushTokens.environment, bundleID: Bundle.main.bundleIdentifier)
    }

    /// On sign-out, before the session goes: this device stops getting the
    /// account's pushes.
    func unregister() async {
        guard let token else { return }
        try? await devices.unregister(token: token)
    }

    func handle(payload: [String: String]) {
        if let route = NotificationRoute(payload: payload) {
            pendingRoute = route
        }
    }
}

/// Opens the app's push callbacks to `PushNotifications`: the device token,
/// a tapped push, and a push that arrives while the app is open, which shows
/// as a banner. Local notifications (rest over, checkpoints) keep not showing
/// while the app is open. At launch it also registers Apple Health's observer.
final class AppDelegate: NSObject, UIApplicationDelegate, UNUserNotificationCenterDelegate {
    func application(_ application: UIApplication,
                     didFinishLaunchingWithOptions launchOptions: [UIApplication.LaunchOptionsKey: Any]?) -> Bool {
        UNUserNotificationCenter.current().delegate = self
        // Health wakes the app in the background to sync only if its observer
        // is registered at launch.
        AppleHealthSync.shared.resumeObserving()
        return true
    }

    func application(_ application: UIApplication, didRegisterForRemoteNotificationsWithDeviceToken deviceToken: Data) {
        Task { await PushNotifications.shared.didRegister(deviceToken: deviceToken) }
    }

    nonisolated func userNotificationCenter(_ center: UNUserNotificationCenter,
                                            willPresent notification: UNNotification) async -> UNNotificationPresentationOptions {
        notification.request.content.userInfo["kind"] == nil ? [] : [.banner, .list, .sound]
    }

    nonisolated func userNotificationCenter(_ center: UNUserNotificationCenter,
                                            didReceive response: UNNotificationResponse) async {
        let payload = PushNotifications.stringPayload(response.notification.request.content.userInfo)
        await MainActor.run { PushNotifications.shared.handle(payload: payload) }
    }
}
