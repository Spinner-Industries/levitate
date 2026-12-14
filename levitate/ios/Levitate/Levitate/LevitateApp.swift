import SwiftUI
import AuthKit
import Security

@main
struct LevitateApp: App {
    /// The device token and tapped pushes arrive through the app delegate (#2571).
    @UIApplicationDelegateAdaptor(AppDelegate.self) private var appDelegate

    init() {
        let apiBaseURL = (Bundle.main.object(forInfoDictionaryKey: "LevitateAPIBaseURL") as? String)
            .flatMap { $0.isEmpty ? nil : $0 }
            ?? "http://localhost:8080/levitate/v1"
        let keychainKey = (Bundle.main.object(forInfoDictionaryKey: "LevitateKeychainService") as? String)
            .flatMap { $0.isEmpty ? nil : $0 }
            ?? "ScotSpinner.Levitate.jwt"

        // One-time migration: the keychain key was renamed from the placeholder
        // "com.yourcompany.levitate.jwt" to the real bundle-based name. Copy any
        // existing token to the new key so users are not silently signed out on upgrade.
        let legacyKey = "com.yourcompany.levitate.jwt"
        if legacyKey != keychainKey {
            let readQuery: [String: Any] = [
                kSecClass as String: kSecClassGenericPassword,
                kSecAttrAccount as String: legacyKey,
                kSecReturnData as String: true,
                kSecMatchLimit as String: kSecMatchLimitOne
            ]
            var item: AnyObject?
            if SecItemCopyMatching(readQuery as CFDictionary, &item) == errSecSuccess,
               let data = item as? Data {
                let writeQuery: [String: Any] = [
                    kSecClass as String: kSecClassGenericPassword,
                    kSecAttrAccount as String: keychainKey,
                    kSecValueData as String: data
                ]
                let addStatus = SecItemAdd(writeQuery as CFDictionary, nil)
                if addStatus == errSecSuccess || addStatus == errSecDuplicateItem {
                    let deleteQuery: [String: Any] = [
                        kSecClass as String: kSecClassGenericPassword,
                        kSecAttrAccount as String: legacyKey
                    ]
                    SecItemDelete(deleteQuery as CFDictionary)
                }
            }
        }

        AuthKit.configure(apiBaseURL: apiBaseURL, keychainKey: keychainKey, additionalHeaders: Pose.requestHeaders)

        // Failed requests go to the diagnostics log a bug report carries (ADR 045).
        AuthKit.requestFailureObserver = { failure in
            Task { @MainActor in DiagnosticsLog.shared.record(failure) }
        }

        // MetricKit crash, hang and exit reports (ADR 048); subscribe early so
        // the last launch's diagnostics arrive promptly.
        CrashReporter.shared.start()

        // UI tests start from a known draft, or none (#2354).
        WorkoutDraftUITestStub.prepare()

        // Staging QA agent: start signed in with a token passed at launch.
        // Always nil outside the Staging build (see QALaunchToken).
        if let qaToken = QALaunchToken.resolve() {
            AuthManager.shared.storeJWT(qaToken)
        }

        // Tint the app chrome on staging builds so it's obvious at a glance
        // which backend this binary is talking to. No-op in production.
        AppEnvironment.applyChromeAppearance()
    }

    @StateObject private var authManager = AuthManager.shared
    @StateObject private var userSession = UserSession()
    @StateObject private var invites = InviteRedemptionModel.live()
    @StateObject private var postLinks = PostLinkModel.live()
    @StateObject private var push = PushNotifications.shared

    var body: some Scene {
        WindowGroup {
            RootView()
                .environmentObject(authManager)
                .environmentObject(userSession)
                .environmentObject(invites)
                .environmentObject(postLinks)
                .environmentObject(push)
        }
    }
}
