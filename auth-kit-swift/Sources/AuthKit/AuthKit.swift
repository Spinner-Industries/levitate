import Foundation

/// Central configuration for AuthKit.
///
/// Call `AuthKit.configure(...)` once at app launch — before `AuthManager` or
/// `APIClient` are first accessed — to set your API URL and Keychain key.
///
/// Example (in your `App.init()`):
/// ```swift
/// AuthKit.configure(
///     apiBaseURL: "https://api.myapp.com",
///     keychainKey: "com.mycompany.myapp.jwt"
/// )
/// ```
public enum AuthKit {

    public struct Config {
        /// Base URL of your API backend (no trailing slash).
        public var apiBaseURL: String
        /// Keychain account key used to store the JWT. Use your bundle identifier.
        public var keychainKey: String
        /// Headers `APIClient` sends on every request, e.g. a payload version
        /// the app reads.
        public var additionalHeaders: [String: String]

        public init(apiBaseURL: String, keychainKey: String, additionalHeaders: [String: String] = [:]) {
            self.apiBaseURL = apiBaseURL
            self.keychainKey = keychainKey
            self.additionalHeaders = additionalHeaders
        }
    }

    /// Active configuration. Set via `configure(...)` before first use.
    public private(set) static var config = Config(
        apiBaseURL: "http://localhost:8080",
        keychainKey: "com.yourcompany.app.jwt"
    )

    /// Called for every request `APIClient` could not complete (see
    /// `APIRequestFailure`), from the client's actor. Set it once at launch,
    /// alongside `configure(...)`. Cancelled requests are not reported.
    public static var requestFailureObserver: (@Sendable (APIRequestFailure) -> Void)?

    /// Configure AuthKit. Must be called before `AuthManager.shared` or
    /// `APIClient.shared` are first accessed (typically in `App.init()`).
    public static func configure(apiBaseURL: String, keychainKey: String, additionalHeaders: [String: String] = [:]) {
        config = Config(apiBaseURL: apiBaseURL, keychainKey: keychainKey, additionalHeaders: additionalHeaders)
    }
}
