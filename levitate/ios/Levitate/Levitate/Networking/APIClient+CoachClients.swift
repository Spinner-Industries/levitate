import AuthKit
import Foundation

extension APIClient {
    func fetchCoachClientRelationships() async throws -> [CoachClientRelationship] {
        try await get("/coach-client-relationships")
    }

    func updateCoachClientRelationship(id: String, status: String) async throws -> CoachClientRelationship {
        struct Body: Encodable { let status: String }
        return try await put("/coach-client-relationships/\(id)", body: Body(status: status))
    }
}
