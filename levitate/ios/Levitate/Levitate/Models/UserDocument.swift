import Foundation

struct UserDocument: Codable, Identifiable, Sendable {
    var id: UUID
    var userId: String
    var name: String
    var fileName: String
    var contentType: String
    var size: Int
    var createdAt: String

    enum CodingKeys: String, CodingKey {
        case id
        case userId      = "user_id"
        case name
        case fileName    = "file_name"
        case contentType = "content_type"
        case size
        case createdAt   = "created_at"
    }
}
