import AuthKit

extension APIClient {
    func deleteAccount() async throws {
        try await delete("/users/me")
    }
}
