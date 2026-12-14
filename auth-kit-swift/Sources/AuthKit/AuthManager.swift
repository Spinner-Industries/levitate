import Foundation
import AuthenticationServices
import Security

/// Manages authentication state, persisting the JWT in the Keychain.
///
/// Access via `AuthManager.shared`. Inject it as an `@EnvironmentObject`
/// from your root view so child views can read `isSignedIn` and call `signOut()`.
@MainActor
public class AuthManager: NSObject, ObservableObject {

    public static let shared = AuthManager()

    @Published public var isSignedIn: Bool = false

    // Resolved once at init time from AuthKit.config — set config before first access.
    private let keychainKey: String

    override init() {
        self.keychainKey = AuthKit.config.keychainKey
        super.init()
        isSignedIn = loadFromKeychain() != nil
    }

    public var currentJWT: String? { loadFromKeychain() }

    /// The name Apple shared at sign-in, waiting for the app to save it to the profile.
    ///
    /// Apple sends the user's name only on their first sign-in to an app, so it is
    /// persisted until the app calls `clearAppleProvidedName()` — the profile may not be
    /// writable yet (e.g. before terms are accepted), and the app may be killed meanwhile.
    public var appleProvidedName: String? {
        UserDefaults.standard.string(forKey: appleNameKey)
    }

    public func clearAppleProvidedName() {
        UserDefaults.standard.removeObject(forKey: appleNameKey)
        UserDefaults.standard.removeObject(forKey: appleNameUserIdentifierKey)
    }

    private var appleNameKey: String { keychainKey + ".appleProvidedName" }
    private var appleNameUserIdentifierKey: String { keychainKey + ".appleProvidedNameUserIdentifier" }

    /// Signs the user out and clears the stored JWT.
    public func signOut() {
        deleteFromKeychain()
        isSignedIn = false
    }

    /// Called by `SignInView` after a successful Sign in with Apple.
    /// Exchanges the Apple identity token for a backend JWT and stores it.
    public func authenticate(
        identityToken: String,
        authorizationCode: String,
        fullName: String? = nil,
        appleUserIdentifier: String? = nil
    ) async throws {
        let jwt = try await APIClient.shared.exchangeAppleToken(identityToken, authorizationCode: authorizationCode)
        saveToKeychain(jwt)
        if let appleUserIdentifier {
            let defaults = UserDefaults.standard
            let pendingUserIdentifier = defaults.string(forKey: appleNameUserIdentifierKey)
            if appleProvidedName != nil, pendingUserIdentifier != appleUserIdentifier {
                clearAppleProvidedName()
            }
            if let fullName, !fullName.isEmpty {
                defaults.set(fullName, forKey: appleNameKey)
                defaults.set(appleUserIdentifier, forKey: appleNameUserIdentifierKey)
            }
        }
        isSignedIn = true
    }

    /// Stores a pre-issued JWT directly (e.g. from a staging debug impersonation endpoint).
    /// Behaves identically to the token-storage step inside `authenticate(identityToken:)`.
    public func storeJWT(_ jwt: String) {
        saveToKeychain(jwt)
        isSignedIn = true
    }

    // MARK: - Keychain

    private func saveToKeychain(_ token: String) {
        guard let data = token.data(using: .utf8) else { return }
        let query: [String: Any] = [
            kSecClass as String: kSecClassGenericPassword,
            kSecAttrAccount as String: keychainKey,
            kSecValueData as String: data
        ]
        SecItemDelete(query as CFDictionary)
        SecItemAdd(query as CFDictionary, nil)
    }

    private func loadFromKeychain() -> String? {
        let query: [String: Any] = [
            kSecClass as String: kSecClassGenericPassword,
            kSecAttrAccount as String: keychainKey,
            kSecReturnData as String: true,
            kSecMatchLimit as String: kSecMatchLimitOne
        ]
        var result: AnyObject?
        guard SecItemCopyMatching(query as CFDictionary, &result) == errSecSuccess,
              let data = result as? Data else { return nil }
        return String(data: data, encoding: .utf8)
    }

    private func deleteFromKeychain() {
        let query: [String: Any] = [
            kSecClass as String: kSecClassGenericPassword,
            kSecAttrAccount as String: keychainKey
        ]
        SecItemDelete(query as CFDictionary)
    }
}
