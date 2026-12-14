import Foundation

/// A session's share-card link, `https://<host>/w/<post id>` (ADR 060,
/// #2568): the web page for anyone, the post itself in the app.
enum PostLink {
    /// The link for this build's host, which the web page and the app both answer.
    static func url(for postID: UUID, host: String = WebHost.current) -> URL {
        WebHost.url("/w/\(postID.uuidString.lowercased())", host: host)
    }

    /// The post in a share-card link, or nil for any other URL.
    static func postID(from url: URL, hosts: Set<String> = WebHost.linkHosts) -> UUID? {
        guard url.scheme == "https", let host = url.host?.lowercased(), hosts.contains(host) else { return nil }
        let parts = url.pathComponents.filter { $0 != "/" }
        guard parts.count == 2, parts[0] == "w" else { return nil }
        return UUID(uuidString: parts[1])
    }
}

/// `GET /posts/{id}/public`: what anyone may see of a post whose author has
/// public share cards on. The app shows it for a linked post it cannot open.
struct PublicPostSummary: Codable, Sendable, Equatable {
    var id: UUID
    var handle: String?
    var displayName: String?
    var workoutName: String
    var date: String
    var durationSeconds: Int
    var volumeLb: Double
    var volumeKg: Double

    enum CodingKeys: String, CodingKey {
        case id, handle, date
        case displayName = "display_name"
        case workoutName = "workout_name"
        case durationSeconds = "duration_seconds"
        case volumeLb = "volume_lb"
        case volumeKg = "volume_kg"
    }

    /// The display name, else `@handle`.
    var name: String { displayName ?? handle.map { "@\($0)" } ?? "Someone" }

    /// "45 min", "1 h 5 min"; nil for a session with no time recorded.
    var durationText: String? {
        guard durationSeconds > 0 else { return nil }
        let minutes = max(1, Int((Double(durationSeconds) / 60).rounded()))
        let h = minutes / 60, m = minutes % 60
        if h == 0 { return "\(m) min" }
        return m == 0 ? "\(h) h" : "\(h) h \(m) min"
    }

    /// "7,200 lb" or "3,266 kg"; nil for a session with no weight moved.
    func volumeText(unit: String) -> String? {
        let value = unit == "kg" ? volumeKg : volumeLb
        guard value > 0 else { return nil }
        return "\(Int(value.rounded()).formatted(.number.locale(Locale(identifier: "en_US")))) \(unit == "kg" ? "kg" : "lb")"
    }

    /// "Nov 14, 2026", or nil when the date doesn't parse.
    var dateText: String? {
        ServerDate.parse(date)?.formatted(.dateTime.month(.abbreviated).day().year())
    }
}
