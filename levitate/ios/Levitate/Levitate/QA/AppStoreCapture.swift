import Foundation

/// Launch flag for App Store screenshot captures (`levitate/scripts/app-store-screenshots.sh`).
/// The captures run the Staging build against the seeded fictional account, and
/// the store must not see the purple staging chrome, so `-appStoreScreenshots`
/// drops it for that launch.
///
/// Like `QALaunchToken`, the flag only exists under the `QA_LOGIN` compilation
/// condition, which `Staging.xcconfig` alone sets: a Release build ignores it.
enum AppStoreCapture {
    static let argument = "-appStoreScreenshots"

    static func isActive(arguments: [String] = ProcessInfo.processInfo.arguments) -> Bool {
        #if QA_LOGIN
        return arguments.contains(argument)
        #else
        return false
        #endif
    }
}
