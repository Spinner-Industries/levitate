import AuthKit

extension APIClient {
    func fetchCoachMessages(relationshipId: String, limit: Int = 50, offset: Int = 0) async throws -> CoachMessagePage {
        try await get("/coach-client-relationships/\(relationshipId)/messages?limit=\(limit)&offset=\(offset)")
    }

    func sendCoachMessage(relationshipId: String, body: String) async throws -> CoachMessage {
        struct Body: Encodable { let body: String }
        return try await post("/coach-client-relationships/\(relationshipId)/messages", body: Body(body: body))
    }

    func markCoachMessagesRead(relationshipId: String) async throws -> CoachMessageReadResult {
        struct Empty: Encodable {}
        return try await put("/coach-client-relationships/\(relationshipId)/messages/read", body: Empty())
    }
}
