import SwiftUI
import UIKit

/// Which backend / build flavor this binary was compiled against.
///
/// Driven by `APP_ENVIRONMENT` in the per-configuration `.xcconfig` files
/// (Debug/Staging point at "staging", Release at "production"), surfaced into
/// the bundle via the `LevitateEnvironment` Info.plist key — the same plumbing
/// `LevitateApp` already uses for `LevitateAPIBaseURL`.
enum AppEnvironment {
    case production
    case staging

    /// Resolved once from the Info.plist. Defaults to `.production` so a missing
    /// or empty value can never accidentally tint a real production build.
    static let current: AppEnvironment = {
        let raw = (Bundle.main.object(forInfoDictionaryKey: "LevitateEnvironment") as? String)?
            .trimmingCharacters(in: .whitespacesAndNewlines)
            .lowercased()
        return raw == "staging" ? .staging : .production
    }()

    var isStaging: Bool { self == .staging }

    /// Tint blended into the app chrome (nav bars + tab bar) so a staging build
    /// is unmistakable at a glance. `nil` in production leaves the system look
    /// untouched. Kept translucent so bar contents stay legible and no layout
    /// shifts — only the background color changes.
    private var chromeTint: UIColor? {
        switch self {
        case .staging: return UIColor.systemPurple.withAlphaComponent(0.22)
        case .production: return nil
        }
    }

    /// Applies the staging chrome tint via the UIKit appearance proxies.
    /// No-op in production. Call once, early, on the main thread (e.g. app init).
    static func applyChromeAppearance() {
        // App Store captures run the Staging build and must look like production.
        guard !AppStoreCapture.isActive(), let tint = current.chromeTint else { return }

        let navAppearance = UINavigationBarAppearance()
        navAppearance.configureWithDefaultBackground()
        navAppearance.backgroundColor = tint
        UINavigationBar.appearance().standardAppearance = navAppearance
        UINavigationBar.appearance().compactAppearance = navAppearance
        UINavigationBar.appearance().scrollEdgeAppearance = navAppearance

        let tabAppearance = UITabBarAppearance()
        tabAppearance.configureWithDefaultBackground()
        tabAppearance.backgroundColor = tint
        UITabBar.appearance().standardAppearance = tabAppearance
        UITabBar.appearance().scrollEdgeAppearance = tabAppearance
    }
}
