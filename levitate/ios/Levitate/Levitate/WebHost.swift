import Foundation

/// The web site this build links to and the hosts whose links it answers.
///
/// Driven by `WEB_HOST`, `PRODUCTION_WEB_HOST` and `STAGING_WEB_HOST` in the
/// `.xcconfig` files, surfaced through the `LevitateWebHost` and
/// `LevitateLinkHosts` Info.plist keys. The public defaults point at a local
/// stack; a deployment's real hosts come from `Configurations/Owner.xcconfig`.
enum WebHost {
    /// This build's own site: invite, share-card and join links, and the
    /// legal and support pages.
    static let current: String = infoString("LevitateWebHost") ?? "localhost"

    /// Hosts whose links the app reads back: both environments' sites, and
    /// the hosts they replaced, so a link from any of them opens in either
    /// build.
    static let linkHosts: Set<String> = {
        let listed = (infoString("LevitateLinkHosts") ?? "")
            .split(separator: " ")
            .map { $0.lowercased() }
        return Set(listed).union([current.lowercased()])
    }()

    /// `https://<host><path>`; `path` starts with "/".
    static func url(_ path: String, host: String = current) -> URL {
        URL(string: "https://\(host)\(path)")!
    }

    private static func infoString(_ key: String) -> String? {
        (Bundle.main.object(forInfoDictionaryKey: key) as? String)
            .map { $0.trimmingCharacters(in: .whitespacesAndNewlines) }
            .flatMap { $0.isEmpty ? nil : $0 }
    }
}
