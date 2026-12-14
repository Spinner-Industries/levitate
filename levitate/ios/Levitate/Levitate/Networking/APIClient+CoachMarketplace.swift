import Foundation
import AuthKit

extension APIClient {
    func fetchMarketplaceCoaches() async throws -> [CoachProfile] {
        try await get("/marketplace/coaches")
    }

    func fetchMarketplaceCoach(id: String) async throws -> CoachProfile {
        try await get("/marketplace/coaches/\(id)")
    }

    func requestCoachConnection(coachId: String) async throws -> CoachClientRelationship {
        struct Empty: Encodable {}
        return try await post("/marketplace/coaches/\(coachId)/connect", body: Empty())
    }

    func fetchAdminCoachProfiles() async throws -> [CoachProfile] {
        try await get("/admin/coach-profiles")
    }

    func updateAdminCoachProfile(_ profile: CoachProfile, approved: Bool) async throws -> CoachProfile {
        struct Body: Encodable {
            let bio: String
            let specialties: [String]
            let photo_url: String?
            let is_listed: Bool
            let approved: Bool
        }
        return try await put("/admin/coach-profiles/\(profile.id)", body: Body(
            bio: profile.bio,
            specialties: profile.specialties,
            photo_url: profile.photoURL?.absoluteString,
            is_listed: profile.isListed ?? true,
            approved: approved
        ))
    }
}
