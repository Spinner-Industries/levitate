import Foundation

/// A row of `user_follows` as the follow endpoints return it (ADR 060).
struct Follow: Codable, Sendable, Equatable {
    var id: UUID
    var followerID: UUID
    var followeeID: UUID
    /// "pending" or "active".
    var status: String

    enum CodingKeys: String, CodingKey {
        case id, status
        case followerID = "follower_id"
        case followeeID = "followee_id"
    }
}

/// An incoming request in `GET /follow-requests`.
struct FollowRequest: Codable, Sendable, Identifiable, Equatable {
    var id: UUID
    var user: PublicProfile
}

/// Someone the user has blocked, in `GET /user-blocks` (#3406).
struct BlockedUser: Codable, Sendable, Identifiable, Equatable {
    var user: PublicProfile

    var id: UUID { user.id }
}

/// A page of `GET /users/{id}/followers` or `/following`.
struct FollowPage: Codable, Sendable, Equatable {
    var users: [PublicProfile]
    var total: Int
}

/// What the Follow button on someone's profile says and does next.
enum FollowButtonState: Equatable {
    case follow
    case requested
    case following

    init(followStatus: String?) {
        switch followStatus {
        case "active": self = .following
        case "pending": self = .requested
        default: self = .follow
        }
    }

    var title: String {
        switch self {
        case .follow: return "Follow"
        case .requested: return "Requested"
        case .following: return "Following"
        }
    }
}

extension PublicProfile {
    var followButtonState: FollowButtonState { FollowButtonState(followStatus: followStatus) }

    /// The display name, else `@handle`, for titles and rows.
    var title: String { displayName ?? handle.map { "@\($0)" } ?? "Someone" }

    /// The profile after the viewer's follow became `status` (nil: removed),
    /// keeping the follower count in step without a reload.
    func applyingFollow(status: String?) -> PublicProfile {
        var updated = self
        if followStatus == "active" { updated.followerCount -= 1 }
        if status == "active" { updated.followerCount += 1 }
        updated.followerCount = max(updated.followerCount, 0)
        updated.followStatus = status
        return updated
    }
}
