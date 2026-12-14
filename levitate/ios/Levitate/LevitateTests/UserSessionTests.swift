import XCTest
import AuthKit
@testable import Levitate

@MainActor
final class UserSessionTests: XCTestCase {
    func testReviewPersonasAreTheSeededAccounts() {
        XCTAssertEqual(UserSession.reviewPersonas, ["free", "plus", "coach"])
    }

    func testStagingDebugPersonasIncludeAdmin() {
        XCTAssertEqual(UserSession.stagingDebugPersonas, ["free", "plus", "coach", "pro", "admin"])
    }

    func testReviewPersonaLoginIsAvailableOnlyInStaging() {
        XCTAssertTrue(UserSession.canUseReviewPersonaLogin(in: .staging))
        XCTAssertFalse(UserSession.canUseReviewPersonaLogin(in: .production))
    }

    func testAppleProvidedNameIsPreservedWhileImpersonating() async {
        let authManager = AuthManager.shared
        let appleNameKey = AuthKit.config.keychainKey + ".appleProvidedName"
        UserDefaults.standard.set("Real User", forKey: appleNameKey)
        defer { authManager.clearAppleProvidedName() }

        let session = UserSession()
        session.profile = UserProfile(
            id: UUID(),
            name: "Impersonated User",
            email: "impersonated@example.com",
            role: .user,
            createdAt: "2026-01-01T00:00:00Z",
            termsAcceptedAt: "2026-01-01T00:00:00Z",
            suspendedAt: nil,
            suspensionReason: nil
        )
        session.isImpersonating = true

        await session.saveAppleProvidedNameIfNeeded()

        XCTAssertEqual(authManager.appleProvidedName, "Real User")
    }

    func testProfileDecodesOnboardingFields() throws {
        let json = """
        {"id":"\(UUID().uuidString)","name":"A","email":"a@b.c","role":"user","created_at":"2026-01-01T00:00:00Z",
         "onboarding_completed_at":"2026-11-01T12:00:00Z","training_focus":"hypertrophy"}
        """
        let profile = try JSONDecoder().decode(UserProfile.self, from: Data(json.utf8))
        XCTAssertEqual(profile.onboardingCompletedAt, "2026-11-01T12:00:00Z")
        XCTAssertEqual(profile.trainingFocus, TrainingFocus.hypertrophy.rawValue)

        let without = """
        {"id":"\(UUID().uuidString)","name":"A","email":"a@b.c","role":"user","created_at":"2026-01-01T00:00:00Z",
         "onboarding_completed_at":null,"training_focus":null}
        """
        let fresh = try JSONDecoder().decode(UserProfile.self, from: Data(without.utf8))
        XCTAssertNil(fresh.onboardingCompletedAt)
        XCTAssertNil(fresh.trainingFocus)
    }

    func testTrainingFocusMatchesAPIValues() {
        XCTAssertEqual(TrainingFocus.allCases.map(\.rawValue), ["strength", "hypertrophy", "general", "sport"])
    }

    // MARK: - No levels (ADR 069)

    /// Signing out leaves no level behind to gate the next account: the
    /// session keeps only the profile, and drops it.
    func testSignOutClearsTheProfile() async {
        let session = UserSession()
        session.profile = UserProfile(
            id: UUID(), name: "Any User", email: "any@example.com", role: .user,
            createdAt: "2026-01-01T00:00:00Z", termsAcceptedAt: "2026-01-01T00:00:00Z",
            suspendedAt: nil, suspensionReason: nil
        )
        session.pendingCoachInviteCount = 2

        await session.signOut(authManager: AuthManager.shared)

        XCTAssertNil(session.profile)
        XCTAssertEqual(session.pendingCoachInviteCount, 0)
        XCTAssertFalse(session.isAdmin)
    }

    func testOnlyAnAdminProfileIsAdmin() {
        let session = UserSession()
        session.profile = UserProfile(
            id: UUID(), name: "Admin", email: "admin@example.com", role: .admin,
            createdAt: "2026-01-01T00:00:00Z", termsAcceptedAt: "2026-01-01T00:00:00Z",
            suspendedAt: nil, suspensionReason: nil
        )
        XCTAssertTrue(session.isAdmin)
        session.profile?.role = .user
        XCTAssertFalse(session.isAdmin)
    }
}
