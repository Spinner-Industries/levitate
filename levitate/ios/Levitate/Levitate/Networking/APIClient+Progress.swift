import AuthKit
import Foundation

extension APIClient {
    func listProgress(unit: String) async throws -> [MovementTrend] {
        try await get("/progress?unit=\(unit)")
    }
}
