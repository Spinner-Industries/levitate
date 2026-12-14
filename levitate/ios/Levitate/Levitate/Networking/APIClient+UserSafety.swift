import AuthKit
import Foundation

extension APIClient {
    func blockUser(blockedUserId: String) async throws {
        struct Body: Encodable { let blocked_user_id: String }
        try await post("/user-blocks", body: Body(blocked_user_id: blockedUserId))
    }

    func fetchBlockedUsers() async throws -> [BlockedUser] {
        try await get("/user-blocks")
    }

    func unblockUser(blockedUserId: String) async throws {
        try await delete("/user-blocks/\(blockedUserId)")
    }

    func reportUser(
        reportedUserId: String,
        relationshipId: String,
        reason: String,
        contentType: String? = nil,
        contentId: String? = nil,
        surface: String? = nil
    ) async throws {
        struct Body: Encodable {
            let reported_user_id: String
            let coach_client_relationship_id: String
            let reason: String
            let content_type: String?
            let content_id: String?
            let surface: String?
        }
        try await post("/user-reports", body: Body(
            reported_user_id: reportedUserId,
            coach_client_relationship_id: relationshipId,
            reason: reason,
            content_type: contentType,
            content_id: contentId,
            surface: surface
        ))
    }
}
