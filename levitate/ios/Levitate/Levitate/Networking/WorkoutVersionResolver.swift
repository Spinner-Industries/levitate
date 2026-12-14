import AuthKit
import Foundation

/// Keeps edits on the newest version of a workout. The adaptive engine writes a
/// new version when a session is logged, and the API refuses edits to a
/// superseded version with 409, so a screen holding the pre-session id would
/// otherwise fail every edit until it was reopened.
enum WorkoutVersionResolver {
    /// Runs `operation` against `workoutId`. On a 409 it resolves the newest
    /// version once, moves `workoutId` there and retries, so later calls in the
    /// same flow go straight to it.
    static func onLatest<T>(
        _ workoutId: inout String,
        resolve: (String) async throws -> String,
        operation: (String) async throws -> T
    ) async throws -> T {
        do {
            return try await operation(workoutId)
        } catch let conflict as APIError {
            guard case .conflict = conflict else { throw conflict }
            let latest = try await resolve(workoutId)
            guard latest != workoutId else { throw conflict }
            workoutId = latest
            return try await operation(latest)
        }
    }

    /// The newest version of `workoutId` when `error` is the 409 an edit gets
    /// because a newer version replaced it, otherwise nil. Any other 409 (a
    /// duplicate name, a section that isn't empty) is the caller's to report.
    /// For edits that can't simply be retried on the newest version, because
    /// they name exercises, sections or supersets of the replaced one.
    static func replacement(
        of workoutId: String,
        after error: Error,
        resolve: (String) async throws -> String
    ) async -> String? {
        guard let apiError = error as? APIError, case .conflict = apiError,
              let latest = try? await resolve(workoutId), latest != workoutId else { return nil }
        return latest
    }

    /// What the user is told after an edit hit a replaced version and the
    /// newest one was loaded in its place.
    static let replacedMessage = "This workout was updated while you were editing it, so the latest version has been loaded. Please make your change again."

    /// The newest version of `workoutId`, or `workoutId` itself when it can't be
    /// resolved — a failed lookup should not stop a reload.
    static func latestOrSame(_ workoutId: String, resolve: (String) async throws -> String) async -> String {
        guard !workoutId.isEmpty, let latest = try? await resolve(workoutId) else { return workoutId }
        return latest
    }
}
