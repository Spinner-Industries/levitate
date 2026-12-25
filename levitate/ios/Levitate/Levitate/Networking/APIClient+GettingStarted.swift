import AuthKit

extension APIClient {
    func fetchGettingStarted() async throws -> GettingStarted {
        try await get("/user-profile/getting-started")
    }

    /// Records that the user dismissed the card; a second call keeps the first time.
    func dismissGettingStarted() async throws -> GettingStarted {
        try await post("/user-profile/getting-started/dismiss")
    }
}
