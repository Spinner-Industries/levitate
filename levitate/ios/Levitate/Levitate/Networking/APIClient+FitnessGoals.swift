import Foundation
import AuthKit

extension APIClient {
    func listFitnessGoals() async throws -> [FitnessGoal] {
        try await get("/fitness-goals")
    }

    func createFitnessGoal(
        title: String,
        category: String,
        targetDate: Date,
        notes: String?
    ) async throws -> FitnessGoal {
        struct Body: Encodable {
            let title: String
            let category: String
            let target_date: String
            let notes: String?
        }
        return try await post("/fitness-goals", body: Body(
            title: title,
            category: category,
            target_date: FitnessGoal.ymdFormatter().string(from: targetDate),
            notes: notes
        ))
    }

    func updateFitnessGoal(
        id: String,
        title: String,
        category: String,
        targetDate: Date,
        notes: String?
    ) async throws -> FitnessGoal {
        struct Body: Encodable {
            let title: String
            let category: String
            let target_date: String
            let notes: String?
        }
        return try await put("/fitness-goals/\(id)", body: Body(
            title: title,
            category: category,
            target_date: FitnessGoal.ymdFormatter().string(from: targetDate),
            notes: notes
        ))
    }

    func deleteFitnessGoal(id: String) async throws {
        try await delete("/fitness-goals/\(id)")
    }

    func completeFitnessGoal(id: String) async throws -> FitnessGoal {
        struct Empty: Encodable {}
        return try await put("/fitness-goals/\(id)/complete", body: Empty())
    }

    func abandonFitnessGoal(id: String) async throws -> FitnessGoal {
        struct Empty: Encodable {}
        return try await put("/fitness-goals/\(id)/abandon", body: Empty())
    }

}
