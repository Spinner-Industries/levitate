import Foundation

struct Progression: Identifiable, Codable, Hashable {
    let id: String
    let rootId: String
    let version: Int
    let name: String
    let description: String?
    let goal: String?
    let category: String
    let difficulty: String
    let totalWeeks: Int
    let workoutsPerWeek: Int
    let source: String
    let structure: String   // JSON: {"week1": [...], "week2": [...]}
    let icon: String?
    let isMarketplace: Bool
    let createdAt: String
    let updatedAt: String

    enum CodingKeys: String, CodingKey {
        case id, name, description, goal, category, difficulty, structure, icon, source, version
        case rootId          = "root_id"
        case totalWeeks      = "total_weeks"
        case workoutsPerWeek = "workouts_per_week"
        case isMarketplace   = "is_marketplace"
        case createdAt       = "created_at"
        case updatedAt       = "updated_at"
    }

    var categoryLabel: String {
        switch category {
        case "upper body":  return "Upper Body"
        case "lower body":  return "Lower Body"
        case "full body":   return "Full Body"
        case "cardio":      return "Cardio"
        case "flexibility": return "Flexibility"
        default:            return "Other"
        }
    }

    /// A list row's secondary line: "Full Body · Beginner · " and the `pace`,
    /// the length or progress the list shows.
    func listDetail(pace: String) -> String {
        ListRowLayout.secondary([categoryLabel, difficulty, pace])
    }

    var weeklyWorkouts: [String: [ProgressionWorkoutEntry]] {
        guard let data = structure.data(using: .utf8),
              let dict = try? JSONDecoder().decode([String: [ProgressionWorkoutEntry]].self, from: data) else {
            return [:]
        }
        return dict
    }

    func entriesForWeek(_ weekNumber: Int) -> [ProgressionWorkoutEntry] {
        weeklyWorkouts["week\(weekNumber)"] ?? []
    }
}

struct ProgressionWorkoutEntry: Codable, Identifiable {
    var id: String { workoutRootId }
    let workoutRootId: String
    let version: Int
    let name: String

    enum CodingKeys: String, CodingKey {
        case workoutRootId = "workoutRootId"
        case version, name
    }
}

// MARK: - Structure helpers

func encodeProgressionStructure(_ structure: [String: [ProgressionWorkoutEntry]]) -> String {
    guard let data = try? JSONEncoder().encode(structure),
          let str = String(data: data, encoding: .utf8) else {
        return "{}"
    }
    return str
}
