import AuthKit
import Foundation

extension APIClient {
    func listBodyweight() async throws -> [BodyweightEntry] {
        try await get("/bodyweight")
    }

    func createBodyweight(weight: Double, unit: String, measuredAt: Date) async throws -> BodyweightEntry {
        try await post("/bodyweight", body: BodyweightRequest(weight: weight, unit: unit, measuredAt: measuredAt))
    }

    func updateBodyweight(id: String, weight: Double, unit: String, measuredAt: Date) async throws -> BodyweightEntry {
        try await put("/bodyweight/\(id)", body: BodyweightRequest(weight: weight, unit: unit, measuredAt: measuredAt))
    }

    func deleteBodyweight(id: String) async throws {
        try await delete("/bodyweight/\(id)")
    }
}
