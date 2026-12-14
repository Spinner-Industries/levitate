import AuthKit
import Foundation

extension APIClient {
    /// The user's deloads, newest first.
    func listDeloads() async throws -> [Deload] {
        try await get("/deloads")
    }

    func acceptDeload(id: String) async throws -> Deload {
        try await post("/deloads/\(id)/accept")
    }

    func dismissDeload(id: String) async throws -> Deload {
        try await post("/deloads/\(id)/dismiss")
    }
}
