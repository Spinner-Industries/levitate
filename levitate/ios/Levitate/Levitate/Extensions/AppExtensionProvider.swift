import SwiftUI
import os

/// Adds tabs to the app without editing `MainTabView`. A fork writes an
/// `NSObject` subclass with a plain `init()` and names it in
/// `EXTENSION_PROVIDER`; see "Forking the iOS app" in `levitate/ios/README.md`.
protocol AppExtensionProvider: NSObject {
    var tabs: [ExtensionTab] { get }
}

/// One tab, shown after Train in a navigation stack of its own.
struct ExtensionTab: Identifiable {
    /// Stable and unique among the provider's tabs: it is what the tab bar selects by.
    let id: String
    /// A literal, because it also names the screen in the diagnostics log,
    /// which never holds anything the user typed.
    let title: StaticString
    let systemImage: String
    let content: () -> AnyView

    init<Content: View>(id: String, title: StaticString, systemImage: String,
                        @ViewBuilder content: @escaping () -> Content) {
        self.id = id
        self.title = title
        self.systemImage = systemImage
        self.content = { AnyView(content()) }
    }
}

enum AppExtensions {
    /// The tabs of the provider this build names, read once.
    static let tabs = load(className: configuredClassName)

    private static let logger = Logger(subsystem: Bundle.main.bundleIdentifier ?? "Levitate", category: "AppExtensions")

    private static var configuredClassName: String {
        if ExtensionUITestStub.isEnabled { return ExtensionUITestStub.className }
        return Bundle.main.object(forInfoDictionaryKey: "LevitateExtensionProvider") as? String ?? ""
    }

    /// The tabs of the provider class with this Objective-C name: none for an
    /// empty name, nor for one that is not a provider's, which is logged.
    static func load(className: String) -> [ExtensionTab] {
        guard !className.isEmpty else { return [] }
        guard let type = NSClassFromString(className) as? NSObject.Type,
              let provider = type.init() as? any AppExtensionProvider else {
            logger.error("No AppExtensionProvider named \(className, privacy: .public); showing no extension tabs")
            return []
        }
        return provider.tabs
    }
}
