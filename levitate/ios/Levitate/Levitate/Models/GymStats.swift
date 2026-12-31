import Foundation

/// A gym's totals over its last full weeks (`GET /gyms/{id}/stats`). They
/// name no one. A figure is nil when the API withholds it for too few members
/// (`insufficient`), or reports a state this version doesn't know.
struct GymStats: Decodable, Equatable {
    enum DayPart: String {
        case morning, afternoon, evening
    }

    var members: Int?
    var sessionsPerWeek: Double?
    /// Busiest first.
    var busiestTimes: [DayPart]?
    /// Names, most used first.
    var topExercises: [String]?
    var topMachines: [String]?

    var isInsufficient: Bool { self == GymStats() }
}

extension GymStats {
    private struct Figure: Decodable {
        struct Item: Decodable { let name: String }

        let state: String
        let count: Int?
        let value: Double?
        let dayParts: [String]?
        let items: [Item]?

        enum CodingKeys: String, CodingKey {
            case state, count, value, items
            case dayParts = "day_parts"
        }
    }

    private enum CodingKeys: String, CodingKey {
        case members
        case sessionsPerWeek = "sessions_per_week"
        case busiestTimes = "busiest_times"
        case topExercises = "top_exercises"
        case topMachines = "top_machines"
    }

    init(from decoder: Decoder) throws {
        let container = try decoder.container(keyedBy: CodingKeys.self)
        func figure(_ key: CodingKeys) throws -> Figure? {
            let figure = try container.decode(Figure.self, forKey: key)
            return figure.state == "ok" ? figure : nil
        }
        func names(_ key: CodingKeys) throws -> [String]? {
            guard let items = try figure(key)?.items, !items.isEmpty else { return nil }
            return items.map(\.name)
        }
        members = try figure(.members)?.count
        sessionsPerWeek = try figure(.sessionsPerWeek)?.value
        let dayParts = try figure(.busiestTimes)?.dayParts?.compactMap(DayPart.init(rawValue:)) ?? []
        busiestTimes = dayParts.isEmpty ? nil : dayParts
        topExercises = try names(.topExercises)
        topMachines = try names(.topMachines)
    }
}

/// One line of the Gym Stats section, as shown and as VoiceOver reads it.
struct GymStatsRow: Identifiable, Equatable {
    static let insufficient = "Not enough activity yet"

    enum Value: Equatable {
        case text(String)
        /// Numbered, one per line.
        case list([String])
        case insufficient
    }

    let id: String
    let title: String
    let value: Value

    var lines: [String] {
        switch value {
        case .text(let text): return [text]
        case .list(let names): return names.enumerated().map { "\($0.offset + 1). \($0.element)" }
        case .insufficient: return [Self.insufficient]
        }
    }

    var accessibilityLabel: String {
        let spoken: String
        switch value {
        case .text(let text): spoken = Self.lowercasingFirst(text)
        case .list(let names): spoken = names.enumerated().map { "\($0.offset + 1), \($0.element)" }.joined(separator: "; ")
        case .insufficient: spoken = Self.lowercasingFirst(Self.insufficient)
        }
        return "\(title.prefix(1))\(title.dropFirst().lowercased()): \(spoken)"
    }

    private static func lowercasingFirst(_ text: String) -> String {
        text.prefix(1).lowercased() + text.dropFirst()
    }

    static func rows(for stats: GymStats) -> [GymStatsRow] {
        [
            GymStatsRow(id: "members", title: "Members",
                        value: stats.members.map { .text($0.formatted()) } ?? .insufficient),
            GymStatsRow(id: "sessions", title: "Sessions a Week",
                        value: stats.sessionsPerWeek.map { .text("About \(Int($0.rounded()).formatted())") } ?? .insufficient),
            GymStatsRow(id: "busiestTimes", title: "Busiest Times",
                        value: stats.busiestTimes.map { .text(busiestTimesText($0)) } ?? .insufficient),
            GymStatsRow(id: "topExercises", title: "Top Exercises",
                        value: stats.topExercises.map { .list($0) } ?? .insufficient),
            GymStatsRow(id: "topMachines", title: "Top Machines",
                        value: stats.topMachines.map { .list($0) } ?? .insufficient),
        ]
    }

    private static func busiestTimesText(_ dayParts: [GymStats.DayPart]) -> String {
        let text = dayParts.map(\.rawValue).joined(separator: ", then ")
        return text.prefix(1).uppercased() + text.dropFirst()
    }
}

extension GymStats {
    /// Whether a gym's screen has a Gym Stats section: gyms in the public
    /// catalog only.
    static func isShown(for gym: Gym, arguments: [String] = ProcessInfo.processInfo.arguments) -> Bool {
        gym.catalogStatus == "approved" && runs(arguments: arguments)
    }

    /// UI test launches leave gym stats out, so My Gyms is as before, except
    /// under the gym stats stub, which is how its tests reach them.
    private static func runs(arguments: [String]) -> Bool {
        !arguments.contains { $0.hasPrefix("--ui-testing") } || arguments.contains(GymStatsUITestStub.launchArgument)
    }
}

/// The notice on My Gyms that gym stats exist, shown the first time it opens
/// with a gym that has them. Kept on this device per user, the way
/// `FirstWorkoutTour` keeps its state.
enum GymStatsNotice {
    static let message = "Gym stats are new. Sessions you log at a gym count toward its totals. Totals never show names. You can leave them in Public Profile."

    static func key(for userID: UUID) -> String {
        "gymStatsNotice_v1_\(userID.uuidString)"
    }

    static func shouldShow(gyms: [Gym], userID: UUID, in defaults: UserDefaults = .standard,
                           arguments: [String] = ProcessInfo.processInfo.arguments) -> Bool {
        !defaults.bool(forKey: key(for: userID)) && gyms.contains { GymStats.isShown(for: $0, arguments: arguments) }
    }

    static func markSeen(for userID: UUID, in defaults: UserDefaults = .standard) {
        defaults.set(true, forKey: key(for: userID))
    }
}
