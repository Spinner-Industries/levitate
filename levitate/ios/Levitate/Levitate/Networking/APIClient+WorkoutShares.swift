import AuthKit
import Foundation

// MARK: - Workout shares (#2565, #2567)

extension APIClient {
    /// `POST /workouts/{id}/share`: 201 with the share, or 200 with the one
    /// still pending to that person.
    func shareWorkout(id: String, toUserID: UUID, message: String?) async throws -> WorkoutShare {
        struct Body: Encodable {
            let toUserID: String
            let message: String?

            enum CodingKeys: String, CodingKey {
                case message
                case toUserID = "to_user_id"
            }
        }
        return try await post("/workouts/\(id.lowercased())/share",
                              body: Body(toUserID: toUserID.uuidString.lowercased(), message: message))
    }

    func fetchShareInbox() async throws -> [WorkoutShare] {
        try await get("/shares/inbox")
    }

    /// Answers the copy now in the user's routines (a workout detail, which
    /// decodes as its `Workout`).
    func acceptShare(id: UUID) async throws -> Workout {
        try await post("/shares/\(id.uuidString.lowercased())/accept")
    }

    func dismissShare(id: UUID) async throws {
        struct Empty: Encodable {}
        try await post("/shares/\(id.uuidString.lowercased())/dismiss", body: Empty())
    }
}

/// What sending a workout and the Train inbox read and write, so UI tests can
/// run them against `WorkoutShareUITestStub`.
protocol WorkoutSendSource {
    func send(workoutID: String, to userID: UUID, message: String?) async throws -> WorkoutShare
    func inbox() async throws -> [WorkoutShare]
    func accept(_ shareID: UUID) async throws -> Workout
    func dismiss(_ shareID: UUID) async throws
}

struct APIWorkoutSendSource: WorkoutSendSource {
    func send(workoutID: String, to userID: UUID, message: String?) async throws -> WorkoutShare {
        try await APIClient.shared.shareWorkout(id: workoutID, toUserID: userID, message: message)
    }

    func inbox() async throws -> [WorkoutShare] {
        try await APIClient.shared.fetchShareInbox()
    }

    func accept(_ shareID: UUID) async throws -> Workout {
        try await APIClient.shared.acceptShare(id: shareID)
    }

    func dismiss(_ shareID: UUID) async throws {
        try await APIClient.shared.dismissShare(id: shareID)
    }
}

enum WorkoutSendSources {
    /// The API, unless a UI test launched with `--ui-testing-social`.
    static var current: WorkoutSendSource {
        SocialUITestStub.isEnabled ? WorkoutShareUITestStub.shared : APIWorkoutSendSource()
    }
}
