import Foundation

struct Muscle: Identifiable, Codable, Hashable {
    let id: String
    let name: String
    let muscleGroup: String

    enum CodingKeys: String, CodingKey {
        case id, name
        case muscleGroup = "muscle_group"
    }
}

struct MuscleLink: Codable, Hashable {
    let name: String
    let isPrimary: Bool
    /// The MuscleMap region the muscle is drawn as (`innerQuad`); see `MuscleMapView`.
    let bodyRegion: String?

    enum CodingKeys: String, CodingKey {
        case name
        case isPrimary  = "is_primary"
        case bodyRegion = "body_region"
    }

    init(name: String, isPrimary: Bool, bodyRegion: String? = nil) {
        self.name = name
        self.isPrimary = isPrimary
        self.bodyRegion = bodyRegion
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        name       = try c.decode(String.self, forKey: .name)
        isPrimary  = try c.decode(Bool.self, forKey: .isPrimary)
        // Lenient: older API builds omit it.
        bodyRegion = try? c.decodeIfPresent(String.self, forKey: .bodyRegion)
    }
}

struct Movement: Identifiable, Codable, Hashable {
    let id: String
    let name: String
    let category: String
    let muscleTargeted: [String]
    let muscleLinks: [MuscleLink]
    let icon: String
    let videoURL: String?
    let notes: String?
    let isCustom: Bool
    let catalogStatus: String
    let catalogNote: String?
    let createdBy: String?
    let createdAt: String
    let hasPhoto: Bool
    let instructions: [String]?
    /// Short things to think about while moving, separated by semicolons.
    let cues: String?
    /// The usual faults, separated by semicolons.
    let commonMistakes: String?
    /// The movement's figure (ADR 055); nil draws today's icon.
    let pose: Pose?

    enum CodingKeys: String, CodingKey {
        case id, name, category, icon, notes, instructions, cues, pose
        case commonMistakes = "common_mistakes"
        case muscleTargeted = "muscle_targeted"
        case muscleLinks    = "muscle_links"
        case videoURL       = "video_url"
        case isCustom       = "is_custom"
        case catalogStatus  = "catalog_status"
        case catalogNote    = "catalog_note"
        case createdBy      = "created_by"
        case createdAt      = "created_at"
        case hasPhoto       = "has_photo"
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        id             = try c.decode(String.self, forKey: .id)
        name           = try c.decode(String.self, forKey: .name)
        category       = try c.decode(String.self, forKey: .category)
        muscleTargeted = try c.decode([String].self, forKey: .muscleTargeted)
        muscleLinks    = (try? c.decode([MuscleLink].self, forKey: .muscleLinks)) ?? []
        icon           = try c.decode(String.self, forKey: .icon)
        videoURL       = try c.decodeIfPresent(String.self, forKey: .videoURL)
        notes          = try c.decodeIfPresent(String.self, forKey: .notes)
        isCustom       = try c.decode(Bool.self, forKey: .isCustom)
        catalogStatus  = try c.decode(String.self, forKey: .catalogStatus)
        catalogNote    = try c.decodeIfPresent(String.self, forKey: .catalogNote)
        createdBy      = try c.decodeIfPresent(String.self, forKey: .createdBy)
        createdAt      = try c.decode(String.self, forKey: .createdAt)
        hasPhoto       = try c.decode(Bool.self, forKey: .hasPhoto)
        instructions   = try c.decodeIfPresent([String].self, forKey: .instructions)
        // Lenient: older API builds omit these.
        cues           = try? c.decodeIfPresent(String.self, forKey: .cues)
        commonMistakes = try? c.decodeIfPresent(String.self, forKey: .commonMistakes)
        // Lenient: a pose this build can't draw is no pose.
        pose           = try? c.decodeIfPresent(Pose.self, forKey: .pose)
    }

    /// The body regions of the primary and secondary muscle links, each once and
    /// in link order, for `MuscleMapView`. Several muscles share a region (three
    /// hamstrings are all `hamstring`); a region that is primary for one link is
    /// not repeated as secondary. Links without a region are skipped.
    var muscleRegions: (primary: [String], secondary: [String]) {
        Self.muscleRegions(muscleLinks)
    }

    static func muscleRegions(_ links: [MuscleLink]) -> (primary: [String], secondary: [String]) {
        var seen: Set<String> = []
        func regions(_ links: [MuscleLink]) -> [String] {
            links.compactMap(\.bodyRegion).filter { seen.insert($0).inserted }
        }
        let primary = regions(links.filter(\.isPrimary))
        return (primary, regions(links.filter { !$0.isPrimary }))
    }

    /// The VoiceOver label for the muscle diagram, naming the linked muscles.
    var muscleDiagramLabel: String {
        Self.muscleDiagramLabel(muscleLinks)
    }

    static func muscleDiagramLabel(_ links: [MuscleLink]) -> String {
        let primary = links.filter(\.isPrimary).map(\.name)
        let secondary = links.filter { !$0.isPrimary }.map(\.name)
        var parts = ["Muscle diagram"]
        if !primary.isEmpty { parts.append("Primary: " + primary.joined(separator: ", ")) }
        if !secondary.isEmpty { parts.append("Secondary: " + secondary.joined(separator: ", ")) }
        return parts.joined(separator: ". ")
    }

    /// The union of several movements' muscle links, for a workout's diagram:
    /// every primary muscle, then the secondary muscles no movement works as
    /// primary, each once and in movement order.
    static func combinedMuscleLinks(_ movements: [Movement]) -> [MuscleLink] {
        let links = movements.flatMap(\.muscleLinks)
        let primaryNames = Set(links.filter(\.isPrimary).map(\.name))
        var seen: Set<String> = []
        let primary = links.filter { $0.isPrimary && seen.insert($0.name).inserted }
        let secondary = links.filter { !primaryNames.contains($0.name) && seen.insert($0.name).inserted }
        return primary + secondary
    }

    /// The movements a workout's exercises are done with, each once and in
    /// workout order. Exercises without a movement are skipped.
    static func workoutMovementIDs(_ exercises: [WorkoutExercise]) -> [String] {
        var seen: Set<String> = []
        return exercises.compactMap(\.movementId).filter { seen.insert($0).inserted }
    }

    /// `movements` sorted into the order of `ids`.
    static func ordered(_ movements: [Movement], by ids: [String]) -> [Movement] {
        let position = Dictionary(ids.enumerated().map { ($1, $0) }, uniquingKeysWith: { first, _ in first })
        return movements.sorted { (position[$0.id] ?? .max) < (position[$1.id] ?? .max) }
    }

    /// Splits a semicolon-separated field ("Elbows up; stay tall") into
    /// display items with a capital first letter.
    static func listItems(_ text: String?) -> [String] {
        (text ?? "")
            .split(separator: ";")
            .map { $0.trimmingCharacters(in: .whitespacesAndNewlines) }
            .filter { !$0.isEmpty }
            .map { $0.prefix(1).uppercased() + $0.dropFirst() }
    }

    /// A YouTube search for this movement's name — the fallback shown when no
    /// curated `videoURL` is attached (#440). Mirrors `Exercise.youtubeSearchURL`.
    var youtubeSearchURL: URL? {
        var components = URLComponents(string: "https://www.youtube.com/results")
        components?.queryItems = [URLQueryItem(name: "search_query", value: name)]
        return components?.url
    }
}
