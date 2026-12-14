import AuthKit
import Foundation

/// A workout one user sent another (ADR 060, #2565), as `GET /shares/inbox`
/// and `POST /workouts/{id}/share` return it. `from` is the sender.
struct WorkoutShare: Codable, Sendable, Identifiable, Hashable {
    var id: UUID
    var workoutID: String
    var workoutName: String
    var exerciseCount: Int
    var toUserID: UUID
    var message: String?
    /// "pending", "accepted" or "dismissed".
    var status: String
    var createdAt: String
    var from: PostAuthor

    enum CodingKeys: String, CodingKey {
        case id, message, status, from
        case workoutID = "workout_id"
        case workoutName = "workout_name"
        case exerciseCount = "exercise_count"
        case toUserID = "to_user_id"
        case createdAt = "created_at"
    }
}

enum WorkoutShareRules {
    /// The API's cap on a share's message.
    static let messageMaxLength = 500

    /// The message to send: trimmed, nil when empty.
    static func message(_ draft: String) -> String? {
        let text = draft.trimmingCharacters(in: .whitespacesAndNewlines)
        return text.isEmpty ? nil : text
    }

    /// The people a workout can go to: those the user follows who follow
    /// them back (the API wants a mutual follow, ADR 064), by name.
    static func connections(following: [PublicProfile], followers: [PublicProfile]) -> [PublicProfile] {
        let followerIDs = Set(followers.map(\.id))
        var seen = Set<UUID>()
        return following
            .filter { followerIDs.contains($0.id) && seen.insert($0.id).inserted }
            .sorted { $0.title.localizedCaseInsensitiveCompare($1.title) == .orderedAscending }
    }

    /// Whether a workout can be sent on: not one that was itself sent to the
    /// user, whose origin is "shared" — the API's `can_send` rule (ADR 064).
    static func canSend(_ detail: WorkoutDetail) -> Bool {
        detail.origin != "shared"
    }

    /// Connections whose name or handle contains `query`; all of them for an
    /// empty query. A leading "@" matches handles.
    static func matching(_ people: [PublicProfile], query: String) -> [PublicProfile] {
        let q = query.trimmingCharacters(in: .whitespaces).lowercased()
        let bare = q.hasPrefix("@") ? String(q.dropFirst()) : q
        guard !bare.isEmpty else { return people }
        return people.filter {
            ($0.displayName?.lowercased().contains(bare) ?? false) || ($0.handle?.lowercased().contains(bare) ?? false)
        }
    }

    /// The inbox banner's line for a share: "Pat Pro sent you Push Day".
    static func headline(_ share: WorkoutShare) -> String {
        "\(share.from.name) sent you \(share.workoutName)"
    }

    /// Why a send, accept or dismiss didn't go through, as a sentence.
    static func failureMessage(for error: Error) -> String {
        if case .conflict(let reason)? = error as? APIError, !reason.isEmpty {
            return reason
        }
        if case .httpError(403, let reason)? = error as? APIError, !reason.isEmpty {
            let sentence = reason.prefix(1).uppercased() + reason.dropFirst()
            return sentence.hasSuffix(".") ? sentence : sentence + "."
        }
        if case .httpError(404, _)? = error as? APIError {
            return "That workout isn't available any more."
        }
        return CommentRules.failureMessage(for: error)
    }
}
