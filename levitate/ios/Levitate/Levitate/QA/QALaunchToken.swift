import Foundation

/// Lets automated QA on staging start the app already signed in, past Sign in with
/// Apple. The QA workflow mints a JWT for the fixed QA user from the API's
/// staging-only `POST /auth/qa` and launches the simulator build with
/// `-qaToken <jwt>` or `LEVITATE_QA_TOKEN=<jwt>`; the app never sees the secret.
///
/// The reader only exists under the `QA_LOGIN` compilation condition, which
/// `Staging.xcconfig` alone sets — Debug and Release don't compile it at all,
/// and there `resolve` always answers `nil`.
enum QALaunchToken {
    static let argument = "-qaToken"
    static let environmentKey = "LEVITATE_QA_TOKEN"

    /// Whether this binary was built with QA login. Exposed so tests, which
    /// compile with their own target's flags, can tell which build they're in.
    #if QA_LOGIN
    static let isCompiledIn = true
    #else
    static let isCompiledIn = false
    #endif

    /// Whether this launch was signed in through QA login, so the session is
    /// automated QA's. Always false outside the Staging build.
    static let isQASession = resolve() != nil

    /// The token from the launch argument (preferred) or the environment, or
    /// `nil` when there is none or the build doesn't carry QA login.
    static func resolve(
        arguments: [String] = ProcessInfo.processInfo.arguments,
        environment: [String: String] = ProcessInfo.processInfo.environment
    ) -> String? {
        #if QA_LOGIN
        if let index = arguments.firstIndex(of: argument), index + 1 < arguments.count {
            let token = arguments[index + 1].trimmingCharacters(in: .whitespacesAndNewlines)
            if !token.isEmpty { return token }
        }
        if let token = environment[environmentKey]?.trimmingCharacters(in: .whitespacesAndNewlines),
           !token.isEmpty {
            return token
        }
        #endif
        return nil
    }
}
