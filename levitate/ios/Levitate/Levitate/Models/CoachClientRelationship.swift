import Foundation
import AuthKit

struct CoachClientRelationship: Identifiable, Codable, Hashable {
    let id: String
    let coachUserId: String
    let clientUserId: String
    let initiatedBy: String?
    let status: String      // "pending" | "active" | "declined" | "removed"
    let invitedAt: String
    let acceptedAt: String?
    let updatedAt: String
    let coachName: String
    let coachEmail: String
    let clientName: String
    let clientEmail: String

    enum CodingKeys: String, CodingKey {
        case id, status
        case coachUserId  = "coach_user_id"
        case clientUserId = "client_user_id"
        case initiatedBy  = "initiated_by"
        case invitedAt    = "invited_at"
        case acceptedAt   = "accepted_at"
        case updatedAt    = "updated_at"
        case coachName    = "coach_name"
        case coachEmail   = "coach_email"
        case clientName   = "client_name"
        case clientEmail  = "client_email"
    }

    var isPending: Bool { status == "pending" }
    var isActive:  Bool { status == "active" }
    var isClientInitiated: Bool { initiatedBy == clientUserId }

    // The server sends ids lowercase; UserProfile.id is a UUID whose .uuidString
    // is uppercase, so comparing raw strings never matches. Compare these UUIDs
    // against UserProfile.id instead.
    var coachUUID:  UUID? { UUID(uuidString: coachUserId) }
    var clientUUID: UUID? { UUID(uuidString: clientUserId) }

    /// The viewer's own open request to, or link with, this coach. A coach
    /// viewing their own listing also gets their clients' rows, which are
    /// not the viewer's connection.
    static func viewerConnection(
        toCoach coachId: String,
        in relationships: [CoachClientRelationship],
        userId: UUID?
    ) -> CoachClientRelationship? {
        guard let userId else { return nil }
        return relationships.first {
            $0.coachUserId == coachId && $0.clientUUID == userId && ($0.isPending || $0.isActive)
        }
    }
}

enum CoachConnectionState: Equatable {
    case available
    case pending
    case active

    static func relationshipStatus(_ status: String?) -> CoachConnectionState {
        switch status {
        case "pending": return .pending
        case "active": return .active
        default: return .available
        }
    }
}

/// What to tell a client whose answer to an invite failed. The API's 409
/// says which conflict it was.
enum CoachRelationshipError {
    static func responseMessage(
        for error: Error,
        fallback: String = "The invitation could not be updated. Please try again."
    ) -> String {
        switch error as? APIError {
        case .conflict(let body)? where body.contains("capacity"):
            return "This coach has no room for another client right now."
        case .conflict(let body)? where body.contains("expired"):
            return "This invite has expired."
        default:
            return fallback
        }
    }
}
