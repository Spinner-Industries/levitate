import Foundation

struct RecurringWorkout: Identifiable, Codable {
    let id: String
    let workoutId: String?
    let workoutName: String
    let timesPerWeek: Int
    let sortOrder: Int
    let createdAt: String

    enum CodingKeys: String, CodingKey {
        case id
        case workoutId    = "workout_id"
        case workoutName  = "workout_name"
        case timesPerWeek = "times_per_week"
        case sortOrder    = "sort_order"
        case createdAt    = "created_at"
    }
}
