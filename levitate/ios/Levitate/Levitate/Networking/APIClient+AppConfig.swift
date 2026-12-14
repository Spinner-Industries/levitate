import AuthKit

extension APIClient {
    func fetchAppConfig() async throws -> AppConfig {
        try await get("/app-config")
    }
}
