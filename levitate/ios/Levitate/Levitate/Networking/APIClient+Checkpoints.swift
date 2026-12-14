import AuthKit
import Foundation

extension APIClient {
    func listCheckpoints() async throws -> [CheckpointSlot] {
        try await get("/checkpoints")
    }

    func scheduleCheckpoint(_ request: CheckpointScheduleRequest) async throws -> AMRAPCheckpoint {
        try await post("/checkpoints", body: request)
    }

    /// Throws `CheckpointConditionsNotMet` when the server declined to record
    /// an unacknowledged result whose standardisation conditions were unmet.
    func recordCheckpoint(id: String, _ result: CheckpointResultRequest) async throws -> AMRAPCheckpoint {
        do {
            return try await post("/checkpoints/\(id)/result", body: result)
        } catch {
            if let notMet = Checkpoints.conditionsNotMet(from: error) {
                throw notMet
            }
            throw error
        }
    }

    func cancelCheckpoint(id: String) async throws {
        try await delete("/checkpoints/\(id)")
    }
}
