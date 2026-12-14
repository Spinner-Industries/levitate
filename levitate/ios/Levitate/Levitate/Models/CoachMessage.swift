import Foundation

struct CoachMessage: Identifiable, Codable, Hashable {
    let id: String
    let relationshipId: String
    let senderId: String
    let body: String
    let createdAt: String
    let readAt: String?

    enum CodingKeys: String, CodingKey {
        case id, body
        case relationshipId = "relationship_id"
        case senderId = "sender_id"
        case createdAt = "created_at"
        case readAt = "read_at"
    }
}

struct CoachMessagePage: Codable {
    let messages: [CoachMessage]
    let unreadCount: Int
    let limit: Int
    let offset: Int

    enum CodingKeys: String, CodingKey {
        case messages, limit, offset
        case unreadCount = "unread_count"
    }
}

struct CoachMessageReadResult: Codable {
    let markedRead: Int
    let unreadCount: Int

    enum CodingKeys: String, CodingKey {
        case markedRead = "marked_read"
        case unreadCount = "unread_count"
    }
}

enum CoachConversationDisplay {
    static func ascending(_ newestFirst: [CoachMessage]) -> [CoachMessage] {
        Array(newestFirst.reversed())
    }
}
