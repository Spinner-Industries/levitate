import Foundation

struct CoachProfile: Identifiable, Codable, Hashable {
    let id: String
    let name: String
    let bio: String
    let specialties: [String]
    let photoURL: URL?
    let isListed: Bool?
    let approvedAt: String?

    enum CodingKeys: String, CodingKey {
        case id, name, bio, specialties
        case photoURL = "photo_url"
        case isListed = "is_listed"
        case approvedAt = "approved_at"
    }
}
