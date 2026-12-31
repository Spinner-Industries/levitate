import Foundation

/// One route climbed on a day of climbing, in the order the day's ticks came.
/// Imported from Mountain Project on the web; the app only shows them. `grade`
/// is as the source wrote it ("5.10b", "V4").
struct ActivityClimb: Identifiable, Codable, Equatable {
    let id: String
    let position: Int
    let routeName: String
    let grade: String?
    let routeType: String
    let style: String?
    let leadStyle: String?
    let pitches: Int
    let lengthMeters: Double?
    let location: String?
    let notes: String?
    let stars: Int?
    let externalURL: String?

    enum CodingKeys: String, CodingKey {
        case id, position, grade, style, pitches, location, notes, stars
        case routeName = "route_name"
        case routeType = "route_type"
        case leadStyle = "lead_style"
        case lengthMeters = "length_meters"
        case externalURL = "external_url"
    }

    /// Sent: it has a style, and is neither an attempt nor a fall.
    var isSent: Bool {
        style != nil && style != "attempt" && leadStyle != "fell_hung"
    }

    /// The route's page, when its link is a web address.
    var routeURL: URL? {
        guard let externalURL, let url = URL(string: externalURL),
              let scheme = url.scheme?.lowercased(), scheme == "https" || scheme == "http" else { return nil }
        return url
    }
}

/// How climbs read: each one's line, and a day's count and hardest send.
enum ClimbFormat {
    enum Scale: Equatable { case yds, v }

    struct Grade: Equatable {
        let scale: Scale
        let rank: Double
    }

    private static let letters: [String: Double] = ["a": 1, "b": 2, "c": 3, "d": 4]

    /// Where a grade as written sits on its scale: YDS ("5.10b", "5.9+",
    /// "5.11a R") or V ("V4", "V3-4", "VB"). A bare "5.10" sits between b and
    /// c, "5.10-" and "5.10+" between a and b, c and d; a range sits between
    /// its ends. Nil for a grade on neither scale (ice, aid).
    static func gradeRank(_ grade: String?) -> Grade? {
        let text = Substring((grade ?? "").trimmingCharacters(in: .whitespaces))
        if text.hasPrefix("5.") {
            let rest = text.dropFirst(2)
            let digits = rest.prefix(while: { $0.isASCII && $0.isNumber })
            guard let number = Double(digits) else { return nil }
            var after = rest.dropFirst(digits.count).drop(while: { $0 == " " })
            var letter: Double?
            if let first = after.first, let rank = letters[first.lowercased()] {
                letter = rank
                after = after.dropFirst()
            }
            let sign: Double = after.first == "+" ? 1 : after.first == "-" ? -1 : 0
            let within = letter.map { $0 + sign * 0.25 } ?? 2.5 + sign
            return Grade(scale: .yds, rank: number * 10 + within)
        }
        if let first = text.first, first == "V" || first == "v" {
            var rest = text.dropFirst()
            let base: Double
            if let b = rest.first, b == "B" || b == "b" {
                base = -1
                rest = rest.dropFirst()
            } else {
                let digits = rest.prefix(while: { $0.isASCII && $0.isNumber })
                guard let n = Double(digits) else { return nil }
                base = n
                rest = rest.dropFirst(digits.count)
            }
            var range: Double = 0
            if rest.first == "-", let next = rest.dropFirst().first, next.isASCII, next.isNumber {
                range = 0.5
                rest = rest.dropFirst().drop(while: { $0.isASCII && $0.isNumber })
            }
            let sign = rest.first == "+" ? 0.25 : rest.first == "-" ? -0.25 : 0
            return Grade(scale: .v, rank: base + range + sign)
        }
        return nil
    }

    /// "5.11a, V4": the hardest route and the hardest boulder sent, as
    /// written; nil for none.
    static func hardestSent(_ climbs: [ActivityClimb]) -> String? {
        var best: [Scale: (rank: Double, grade: String)] = [:]
        for climb in climbs where climb.isSent {
            guard let grade = climb.grade, let ranked = gradeRank(grade) else { continue }
            if let current = best[ranked.scale], current.rank >= ranked.rank { continue }
            best[ranked.scale] = (ranked.rank, grade.trimmingCharacters(in: .whitespaces))
        }
        let grades = [best[.yds]?.grade, best[.v]?.grade].compactMap { $0 }
        return grades.isEmpty ? nil : grades.joined(separator: ", ")
    }

    /// "4 climbs · hardest 5.11c, V4" for a history row; nil for none.
    static func summary(_ climbs: [ActivityClimb]) -> String? {
        guard !climbs.isEmpty else { return nil }
        let count = climbs.count == 1 ? "1 climb" : "\(climbs.count) climbs"
        return hardestSent(climbs).map { "\(count) · hardest \($0)" } ?? count
    }

    private static let styles = ["lead": "Lead", "follow": "Follow", "top_rope": "Top rope", "solo": "Solo",
                                 "send": "Send", "attempt": "Attempt"]
    private static let leadStyles = ["onsight": "onsight", "flash": "flash", "redpoint": "redpoint",
                                     "pinkpoint": "pinkpoint", "fell_hung": "fell/hung"]
    private static let routeTypes = ["sport": "Sport", "trad": "Trad", "boulder": "Boulder", "top_rope": "Top rope",
                                     "alpine": "Alpine"]

    /// "Lead, onsight", "Top rope", "Send, flash"; nil for no style.
    static func style(_ climb: ActivityClimb) -> String? {
        let style = climb.style.flatMap { styles[$0] }
        let lead = climb.leadStyle.flatMap { leadStyles[$0] }
        switch (style, lead) {
        case let (style?, lead?): return "\(style), \(lead)"
        case let (style?, nil): return style
        case let (nil, lead?): return lead.prefix(1).uppercased() + lead.dropFirst()
        case (nil, nil): return nil
        }
    }

    /// "Sport", "Top rope"; "Other" for a type it does not know.
    static func routeType(_ type: String) -> String {
        routeTypes[type] ?? "Other"
    }

    /// "5.8 · Trad · Lead, onsight · 9 pitches", leaving out what it lacks; a
    /// boulder has no pitches.
    static func line(_ climb: ActivityClimb) -> String {
        var parts = [climb.grade, routeType(climb.routeType), style(climb)].compactMap { $0 }
        if climb.routeType != "boulder" {
            parts.append(climb.pitches == 1 ? "1 pitch" : "\(climb.pitches) pitches")
        }
        return parts.joined(separator: " · ")
    }
}

/// Settings → Integrations' Mountain Project row: it has no connection to
/// make, as its tick export is imported on the website.
enum MountainProjectImport {
    static let websiteURL = WebHost.url("/settings/integrations")

    static var explanation: String {
        "Import your Mountain Project ticks on the website, at \(WebHost.current)/settings/integrations. "
            + "Each day of climbing then shows here with its climbs. Import a newer export there to update."
    }
}
