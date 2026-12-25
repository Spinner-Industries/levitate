import AuthKit
import Foundation

extension APIClient {
    /// The sides the user chose for each exercise.
    func fetchExerciseSides() async throws -> [ExerciseSides] {
        try await get("/exercise-sides")
    }

    func setExerciseSides(_ sides: ExerciseSides) async throws {
        let _: ExerciseSides = try await put("/exercise-sides", body: sides)
    }
}
