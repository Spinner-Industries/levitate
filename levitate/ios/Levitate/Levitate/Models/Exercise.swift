import Foundation

struct Exercise: Identifiable, Codable, Hashable {
    let id: String
    let name: String
    let movementId: String?
    let movementName: String
    let exerciseType: String       // "set" | "timer" | "distance"
    // Set fields
    let suggestedSets: Int?
    let suggestedReps: Int?
    let resistanceType: String?    // "weight" | "machine" | "band" | "bodyweight"
    let weightType: String?        // "barbell" | "dumbbell" | "kettlebell" | etc.
    let bandTypeId: String?
    let machineTypeId: String?
    let equipmentId: String?       // bodyweight equipment (TRX, rings, etc.)
    let laterality: Laterality
    // Timer fields
    let suggestedDuration: Int?    // seconds
    // Distance fields
    let suggestedDistance: Double?
    let distanceUnit: String?      // "m" | "km" | "miles"
    // Common
    // Legacy compatibility for older API payloads and saved drafts. Section is
    // assigned when the exercise is placed into a workout, not in the catalog.
    let section: String?
    let notes: String?
    let isCustom: Bool
    let catalogStatus: String      // "private" | "pending" | "approved" | "rejected"
    let catalogNote: String?
    let createdBy: String?
    let createdAt: String
    let movementNotes: String?
    var movementCategory: String? = nil
    let equipmentName: String?     // resolved name for equipmentId (e.g. "TRX")
    /// The exercise family this row is one equipment version of.
    /// Nil from older servers.
    var familyId: String? = nil
    var familyName: String? = nil
    /// The resolved figure: the family's pose, else its movement's.
    var pose: Pose? = nil
    /// The family's other names; none from older servers.
    var aliases: [String] = []

    enum CodingKeys: String, CodingKey {
        case id, name, section, notes
        case movementId        = "movement_id"
        case movementName      = "movement_name"
        case exerciseType      = "exercise_type"
        case suggestedSets     = "suggested_sets"
        case suggestedReps     = "suggested_reps"
        case resistanceType    = "resistance_type"
        case weightType        = "weight_type"
        case bandTypeId        = "band_type_id"
        case machineTypeId     = "machine_type_id"
        case equipmentId       = "equipment_id"
        case laterality
        case suggestedDuration = "suggested_duration"
        case suggestedDistance = "suggested_distance"
        case distanceUnit      = "distance_unit"
        case isCustom          = "is_custom"
        case catalogStatus     = "catalog_status"
        case catalogNote       = "catalog_note"
        case createdBy         = "created_by"
        case createdAt         = "created_at"
        case movementNotes     = "movement_notes"
        case movementCategory  = "movement_category"
        case equipmentName     = "equipment_name"
        case familyId          = "family_id"
        case familyName        = "family_name"
        case pose, aliases
    }

    var isBilateral: Bool { laterality.isBilateral }

    var exerciseTypeLabel: String {
        switch exerciseType {
        case "set":      return "Sets & Reps"
        case "timer":    return "Timer"
        case "distance": return "Distance"
        default:         return exerciseType.capitalized
        }
    }

    /// The most specific equipment label available.
    /// Uses weightType when set (e.g. "Cable Pulley"), otherwise falls back to resistanceType (e.g. "Machine").
    var equipmentLabel: String? {
        if let wt = weightType { return weightTypeLabel(wt) }
        if let eq = equipmentName, !eq.isEmpty { return eq }
        return resistanceType?.capitalized
    }

    private func weightTypeLabel(_ wt: String) -> String {
        switch wt {
        case "barbell":      return "Barbell"
        case "dumbbell":     return "Dumbbell"
        case "kettlebell":   return "Kettlebell"
        case "landmine":     return "Landmine"
        case "ez_bar":       return "EZ Bar"
        case "cable_pulley": return "Cable Pulley"
        case "trap_bar":     return "Trap Bar"
        case "plate":        return "Plate"
        case "sandbag":      return "Sandbag"
        default:             return wt.replacingOccurrences(of: "_", with: " ").capitalized
        }
    }

    /// The movement this exercise works, found in `movements`. Nil when the
    /// exercise has no movement, so it draws no muscle diagram.
    func movement(in movements: [Movement]) -> Movement? {
        guard let movementId else { return nil }
        return movements.first { $0.id == movementId }
    }

    var youtubeSearchURL: URL? {
        var components = URLComponents(string: "https://www.youtube.com/results")
        components?.queryItems = [URLQueryItem(name: "search_query", value: displayName)]
        return components?.url
    }

    var summaryLine: String {
        switch exerciseType {
        case "set":
            var parts: [String] = []
            if let sets = suggestedSets { parts.append("\(sets) sets") }
            if let reps = suggestedReps { parts.append("\(reps) reps") }
            if let label = equipmentLabel { parts.append(label) }
            return parts.joined(separator: " · ")
        case "timer":
            var parts: [String] = []
            if let sets = suggestedSets { parts.append("\(sets) sets") }
            if let dur = suggestedDuration { parts.append("\(dur)s") }
            return parts.joined(separator: " · ")
        case "distance":
            var parts: [String] = []
            if let sets = suggestedSets { parts.append("\(sets) sets") }
            if let dist = suggestedDistance, let unit = distanceUnit {
                parts.append("\(dist) \(unit)")
            }
            return parts.joined(separator: " · ")
        default:
            return ""
        }
    }
}

extension Exercise {
    /// A list row's secondary line. The alias a search matched leads, so the
    /// line never cuts off why the row is there.
    func listDetail(matchedAlias: String?) -> String {
        ListRowLayout.secondary([matchedAlias.map(ExerciseAliasCopy.alsoCalled), movementName, summaryLine])
    }

    /// Decodes `laterality` with its `is_bilateral` fallback; the rest as
    /// synthesized decoding would.
    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        id = try c.decode(String.self, forKey: .id)
        name = try c.decode(String.self, forKey: .name)
        movementId = try c.decodeIfPresent(String.self, forKey: .movementId)
        movementName = try c.decode(String.self, forKey: .movementName)
        exerciseType = try c.decode(String.self, forKey: .exerciseType)
        suggestedSets = try c.decodeIfPresent(Int.self, forKey: .suggestedSets)
        suggestedReps = try c.decodeIfPresent(Int.self, forKey: .suggestedReps)
        resistanceType = try c.decodeIfPresent(String.self, forKey: .resistanceType)
        weightType = try c.decodeIfPresent(String.self, forKey: .weightType)
        bandTypeId = try c.decodeIfPresent(String.self, forKey: .bandTypeId)
        machineTypeId = try c.decodeIfPresent(String.self, forKey: .machineTypeId)
        equipmentId = try c.decodeIfPresent(String.self, forKey: .equipmentId)
        laterality = try Laterality.decode(from: decoder)
        suggestedDuration = try c.decodeIfPresent(Int.self, forKey: .suggestedDuration)
        suggestedDistance = try c.decodeIfPresent(Double.self, forKey: .suggestedDistance)
        distanceUnit = try c.decodeIfPresent(String.self, forKey: .distanceUnit)
        section = try c.decodeIfPresent(String.self, forKey: .section)
        notes = try c.decodeIfPresent(String.self, forKey: .notes)
        isCustom = try c.decode(Bool.self, forKey: .isCustom)
        catalogStatus = try c.decode(String.self, forKey: .catalogStatus)
        catalogNote = try c.decodeIfPresent(String.self, forKey: .catalogNote)
        createdBy = try c.decodeIfPresent(String.self, forKey: .createdBy)
        createdAt = try c.decode(String.self, forKey: .createdAt)
        movementNotes = try c.decodeIfPresent(String.self, forKey: .movementNotes)
        movementCategory = try c.decodeIfPresent(String.self, forKey: .movementCategory)
        equipmentName = try c.decodeIfPresent(String.self, forKey: .equipmentName)
        familyId = try c.decodeIfPresent(String.self, forKey: .familyId)
        familyName = try c.decodeIfPresent(String.self, forKey: .familyName)
        // Lenient: a pose this build can't draw is no pose.
        pose = try? c.decodeIfPresent(Pose.self, forKey: .pose)
        aliases = try c.decodeIfPresent([String].self, forKey: .aliases) ?? []
    }
}

enum ExercisePickerFilter {
    static func categories(in exercises: [Exercise]) -> [String] {
        uniqueSorted(exercises.compactMap(\.movementCategory))
    }

    static func movements(in exercises: [Exercise], category: String?) -> [String] {
        uniqueSorted(exercises.filter { exercise in
            guard let category else { return true }
            return exercise.movementCategory?.caseInsensitiveCompare(category) == .orderedSame
        }.map(\.movementName).filter { !$0.isEmpty })
    }

    static func filter(
        _ exercises: [Exercise],
        searchText: String,
        category: String?,
        movement: String?
    ) -> [Exercise] {
        exercises.filter { exercise in
            let matchesCategory = category.map {
                exercise.movementCategory?.caseInsensitiveCompare($0) == .orderedSame
            } ?? true
            let matchesMovement = movement.map {
                exercise.movementName.caseInsensitiveCompare($0) == .orderedSame
            } ?? true
            return matchesCategory && matchesMovement && exercise.matchesSearch(searchText)
        }
    }

    private static func uniqueSorted(_ values: [String]) -> [String] {
        Dictionary(grouping: values.filter { !$0.isEmpty }, by: { $0.lowercased() })
            .compactMap { $0.value.first }
            .sorted { $0.localizedCaseInsensitiveCompare($1) == .orderedAscending }
    }
}

/// How exercise names are shown (docs/catalog-standards.md, rule N2). Stored
/// names carry no implement; the implement comes from the resistance fields and
/// is shown in brackets, so "Row" with dumbbells reads "Row (Dumbbell)" and
/// "Row" with a barbell reads "Row (Barbell)". Bodyweight and machine exercises
/// show the name alone.
enum ExerciseNaming {
    static func displayName(_ name: String, resistanceType: String?, weightType: String?) -> String {
        guard let label = implementLabel(resistanceType: resistanceType, weightType: weightType),
              !name.localizedCaseInsensitiveContains(label) else { return name }
        return "\(name) (\(label))"
    }

    static func implementLabel(resistanceType: String?, weightType: String?) -> String? {
        switch resistanceType {
        case "weight":
            return weightType.map(label(forWeightType:))
        case "band":
            return "Band"
        // Retired style that put the implement straight in resistance_type.
        case "barbell", "dumbbell", "kettlebell":
            return resistanceType.map(label(forWeightType:))
        case "cable":
            return "Cable"
        default:
            return nil
        }
    }

    private static func label(forWeightType weightType: String) -> String {
        switch weightType {
        case "cable_pulley":  return "Cable"
        case "ez_bar":        return "EZ Bar"
        case "trap_bar":      return "Trap Bar"
        case "medicine_ball": return "Medicine Ball"
        case "smith_machine": return "Smith Machine"
        default:              return weightType.replacingOccurrences(of: "_", with: " ").capitalized
        }
    }
}

extension Exercise {
    /// The name as shown in lists and search, e.g. "Bench Press (Dumbbell)".
    var displayName: String {
        ExerciseNaming.displayName(name, resistanceType: resistanceType, weightType: weightType)
    }
}
