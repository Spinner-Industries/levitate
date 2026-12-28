import Foundation
import UIKit

/// Another user's profile as `GET /users/{id}` and `/users/search` return it.
struct PublicProfile: Codable, Sendable, Identifiable, Equatable {
    var id: UUID
    var handle: String?
    var displayName: String?
    var bio: String?
    var followApproval: Bool
    var avatarUpdatedAt: String?
    var followerCount: Int
    var followingCount: Int
    /// The signed-in user's follow of this profile: "pending", "active", or nil.
    var followStatus: String?

    enum CodingKeys: String, CodingKey {
        case id, handle, bio
        case displayName = "display_name"
        case followApproval = "follow_approval"
        case avatarUpdatedAt = "avatar_updated_at"
        case followerCount = "follower_count"
        case followingCount = "following_count"
        case followStatus = "follow_status"
    }
}

/// Who can see the user's activity; the API accepts only these.
enum ActivityVisibility: String, CaseIterable, Sendable {
    case followers
    case `private`

    var title: String {
        switch self {
        case .followers: return "Followers"
        case .private: return "Only Me"
        }
    }
}

/// The API's handle rules, so the form can say what is wrong before a round trip.
enum HandleRules {
    static let minLength = 3
    static let maxLength = 30
    static let displayNameMaxLength = 50
    static let bioMaxLength = 160

    /// Trimmed, without a leading "@", lower-cased — what the API stores.
    static func normalize(_ raw: String) -> String {
        var handle = raw.trimmingCharacters(in: .whitespacesAndNewlines)
        if handle.hasPrefix("@") { handle.removeFirst() }
        return handle.lowercased()
    }

    /// Why `raw` cannot be a handle, or nil when it can.
    static func problem(with raw: String) -> String? {
        let handle = normalize(raw)
        if handle.count < minLength || handle.count > maxLength {
            return "Use \(minLength)–\(maxLength) characters."
        }
        let allowed = Set("abcdefghijklmnopqrstuvwxyz0123456789_")
        if !handle.allSatisfy(allowed.contains) {
            return "Use only letters, numbers and underscores."
        }
        return nil
    }
}

/// The live handle check the edit form shows beside the field.
enum HandleAvailability: Equatable {
    /// Nothing typed, or the user's own current handle.
    case idle
    case invalid(String)
    case checking
    case available
    case taken
    /// The check failed; saving still finds out.
    case unknown

    var message: String? {
        switch self {
        case .idle, .checking: return nil
        case .invalid(let reason): return reason
        case .available: return "Available"
        case .taken: return "That handle is taken."
        case .unknown: return "Couldn't check right now."
        }
    }
}

/// The body of `PATCH /me`. A nil field is left out of the JSON and so left
/// as it is; an empty display name or bio clears it.
struct PublicProfileUpdate: Encodable, Equatable {
    var handle: String?
    var displayName: String?
    var bio: String?
    var followApproval: Bool?
    var activityVisibility: String?
    var shareWorkoutsByDefault: Bool?
    var publicCards: Bool?
    var boardOptIn: Bool?
    var includeInGymStats: Bool?

    var isEmpty: Bool { self == PublicProfileUpdate() }

    enum CodingKeys: String, CodingKey {
        case handle, bio
        case displayName = "display_name"
        case followApproval = "follow_approval"
        case activityVisibility = "activity_visibility"
        case shareWorkoutsByDefault = "share_workouts_by_default"
        case publicCards = "public_cards"
        case boardOptIn = "board_opt_in"
        case includeInGymStats = "include_in_gym_stats"
    }
}

/// Avatars are resized on the device: a centred square, 512 px, as
/// a JPEG under the API's 200 KB limit.
enum AvatarImage {
    static let pixelSize: CGFloat = 512
    static let maxBytes = 200 * 1024

    static func jpegData(from image: UIImage) -> Data? {
        let side = min(image.size.width, image.size.height)
        guard side > 0 else { return nil }
        let target = CGSize(width: pixelSize, height: pixelSize)
        let format = UIGraphicsImageRendererFormat()
        format.scale = 1
        format.opaque = true
        let scale = pixelSize / side
        let drawn = CGSize(width: image.size.width * scale, height: image.size.height * scale)
        let square = UIGraphicsImageRenderer(size: target, format: format).image { _ in
            image.draw(in: CGRect(
                x: (pixelSize - drawn.width) / 2,
                y: (pixelSize - drawn.height) / 2,
                width: drawn.width,
                height: drawn.height
            ))
        }
        for quality: CGFloat in [0.8, 0.65, 0.5, 0.35, 0.2] {
            if let data = square.jpegData(compressionQuality: quality), data.count <= maxBytes {
                return data
            }
        }
        return nil
    }
}
