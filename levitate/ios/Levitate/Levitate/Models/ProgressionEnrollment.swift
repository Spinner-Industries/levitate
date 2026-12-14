import Foundation

struct ProgressionEnrollment: Identifiable, Codable, Hashable {
    let id: String
    let progressionId: String
    let assignedByUserId: String?
    let startDate: String   // "YYYY-MM-DD" date from server
    let status: String      // "active" | "completed" | "paused"
    let lastScheduledWeek: Int
    let createdAt: String
    let updatedAt: String

    enum CodingKeys: String, CodingKey {
        case id, status
        case progressionId     = "progression_id"
        case assignedByUserId  = "assigned_by_user_id"
        case startDate         = "start_date"
        case lastScheduledWeek = "last_scheduled_week"
        case createdAt         = "created_at"
        case updatedAt         = "updated_at"
    }

    var isActive: Bool { status == "active" }

    var formattedStartDate: String {
        let f = DateFormatter()
        f.dateFormat = "yyyy-MM-dd"
        // The API sends the DATE column as a UTC-midnight timestamp; keep the y-M-d.
        if let date = f.date(from: String(startDate.prefix(10))) {
            let display = DateFormatter()
            display.dateStyle = .medium
            display.timeStyle = .none
            return display.string(from: date)
        }
        return startDate
    }
}
