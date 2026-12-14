import Foundation

struct UserReport: Decodable, Identifiable {
    let id: String
    let reporterUserId: String
    let reportedUserId: String
    let coachClientRelationshipId: String?
    /// Where the report was made: profile, photo, post, comment or coaching
    /// (#3404); nil from an API that predates it.
    let surface: String?
    let contentType: String?
    let contentId: String?
    /// The reported comment's text or post's caption, while it exists (ADR 060).
    let contentText: String?
    /// The reported user's bio and photo version as they stand now (#3404).
    let reportedBio: String?
    let reportedAvatarUpdatedAt: String?
    let reason: String
    let status: String
    let resolutionAction: String?
    let createdAt: String
    let resolvedAt: String?
    /// How many people have blocked the reported account (#3403).
    let reportedUserBlockCount: Int?

    enum CodingKeys: String, CodingKey {
        case id, reason, status
        case surface
        case reporterUserId = "reporter_user_id"
        case reportedUserId = "reported_user_id"
        case coachClientRelationshipId = "coach_client_relationship_id"
        case contentType = "content_type"
        case contentId = "content_id"
        case contentText = "content_text"
        case reportedBio = "reported_bio"
        case reportedAvatarUpdatedAt = "reported_avatar_updated_at"
        case resolutionAction = "resolution_action"
        case createdAt = "created_at"
        case resolvedAt = "resolved_at"
        case reportedUserBlockCount = "reported_user_block_count"
    }
}

/// An account and the blocks against it, newest first (#3403): listed in the
/// admin queue once more than one person has blocked it, and beside its
/// reports.
struct BlockedAccount: Decodable, Identifiable {
    struct Block: Decodable, Identifiable {
        let blockerUserId: String
        let createdAt: String

        var id: String { blockerUserId }

        enum CodingKeys: String, CodingKey {
            case blockerUserId = "blocker_user_id"
            case createdAt = "created_at"
        }
    }

    let userId: String
    let blockCount: Int
    let blocks: [Block]

    var id: String { userId }

    enum CodingKeys: String, CodingKey {
        case userId = "user_id"
        case blockCount = "block_count"
        case blocks
    }
}

/// What a report without a content target is about: the whole profile, or
/// only its photo (#3404).
enum ReportSurface: String, Identifiable {
    case profile
    case photo

    var id: String { rawValue }
}

struct ContentReportContext {
    let reportedUserId: String
    let relationshipId: String
    let contentType: String
    let contentId: String
    let userName: String
}
