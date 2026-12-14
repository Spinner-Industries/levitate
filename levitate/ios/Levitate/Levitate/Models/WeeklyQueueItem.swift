import Foundation

struct WeeklyQueueItem: Identifiable, Codable {
    let id: String
    let workoutId: String?
    let workoutName: String
    let weekStart: String
    let recurringId: String?
    let isMissed: Bool
    let createdAt: String

    enum CodingKeys: String, CodingKey {
        case id
        case workoutId   = "workout_id"
        case workoutName = "workout_name"
        case weekStart   = "week_start"
        case recurringId = "recurring_id"
        case isMissed    = "is_missed"
        case createdAt   = "created_at"
    }
}
