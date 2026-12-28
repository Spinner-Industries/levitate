import AuthKit
import UIKit
import XCTest
@testable import Levitate

/// The public profile: handle rules, the PATCH /me body, the
/// avatar resize, decoding, and the edit form's model.
@MainActor
final class PublicProfileTests: XCTestCase {

    // MARK: - Handle rules

    func testNormalizeTrimsDropsAtAndLowercases() {
        XCTAssertEqual(HandleRules.normalize("  @Lift_Queen "), "lift_queen")
        XCTAssertEqual(HandleRules.normalize("coach9"), "coach9")
    }

    func testHandleProblems() {
        XCTAssertNil(HandleRules.problem(with: "abc"))
        XCTAssertNil(HandleRules.problem(with: "@Lift_Queen"))
        XCTAssertNil(HandleRules.problem(with: String(repeating: "a", count: 30)))
        XCTAssertNotNil(HandleRules.problem(with: "ab"))
        XCTAssertNotNil(HandleRules.problem(with: String(repeating: "a", count: 31)))
        XCTAssertNotNil(HandleRules.problem(with: "lift.queen"))
        XCTAssertNotNil(HandleRules.problem(with: "lift queen"))
        XCTAssertNotNil(HandleRules.problem(with: "ünïcode"))
        XCTAssertNotNil(HandleRules.problem(with: ""))
    }

    // MARK: - Wire formats

    func testUpdateEncodesOnlyChangedFields() throws {
        let update = PublicProfileUpdate(handle: "lift_queen", displayName: "", followApproval: false)
        let json = try XCTUnwrap(JSONSerialization.jsonObject(with: JSONEncoder().encode(update)) as? [String: Any])
        XCTAssertEqual(Set(json.keys), ["handle", "display_name", "follow_approval"])
        XCTAssertEqual(json["display_name"] as? String, "", "an empty display name clears it")
        XCTAssertEqual(json["follow_approval"] as? Bool, false)
        XCTAssertTrue(PublicProfileUpdate().isEmpty)
        XCTAssertFalse(update.isEmpty)
    }

    func testUserProfileDecodesIdentityFields() throws {
        let json = """
        {"id":"00000000-0000-0000-0000-000000000002","name":"Bea","email":"b@example.com","role":"user",
         "created_at":"2026-01-01T00:00:00Z","handle":"persona_basic","display_name":"Bea Basic","bio":"Hi",
         "follow_approval":false,"activity_visibility":"private","avatar_updated_at":"2026-11-13T00:00:00Z"}
        """
        let profile = try JSONDecoder().decode(UserProfile.self, from: Data(json.utf8))
        XCTAssertEqual(profile.handle, "persona_basic")
        XCTAssertEqual(profile.displayName, "Bea Basic")
        XCTAssertEqual(profile.bio, "Hi")
        XCTAssertEqual(profile.followApproval, false)
        XCTAssertEqual(profile.activityVisibility, "private")
        XCTAssertNotNil(profile.avatarUpdatedAt)
    }

    func testUserProfileCachedWithoutIdentityFieldsStillDecodes() throws {
        let json = """
        {"id":"00000000-0000-0000-0000-000000000002","name":"Bea","email":"b@example.com","role":"user",
         "created_at":"2026-01-01T00:00:00Z"}
        """
        let profile = try JSONDecoder().decode(UserProfile.self, from: Data(json.utf8))
        XCTAssertNil(profile.handle)
        XCTAssertNil(profile.followApproval)
    }

    func testPublicProfileDecodes() throws {
        let json = """
        {"id":"00000000-0000-0000-0000-000000000003","handle":"persona_pro","display_name":"Pat Pro","bio":null,
         "follow_approval":false,"avatar_updated_at":null,"follower_count":2,"following_count":1,"follow_status":"active"}
        """
        let profile = try JSONDecoder().decode(PublicProfile.self, from: Data(json.utf8))
        XCTAssertEqual(profile.handle, "persona_pro")
        XCTAssertEqual(profile.followerCount, 2)
        XCTAssertEqual(profile.followingCount, 1)
        XCTAssertEqual(profile.followStatus, "active")
        XCTAssertFalse(profile.followApproval)
    }

    // MARK: - Avatar resize

    private func image(width: CGFloat, height: CGFloat, noisy: Bool = false) -> UIImage {
        let format = UIGraphicsImageRendererFormat()
        format.scale = 1
        return UIGraphicsImageRenderer(size: CGSize(width: width, height: height), format: format).image { context in
            UIColor.systemBlue.setFill()
            context.fill(CGRect(x: 0, y: 0, width: width, height: height))
            guard noisy else { return }
            // Random speckle compresses badly: the worst case for the size cap.
            for x in stride(from: 0, to: Int(width), by: 3) {
                for y in stride(from: 0, to: Int(height), by: 3) {
                    UIColor(white: CGFloat.random(in: 0...1), alpha: 1).setFill()
                    context.fill(CGRect(x: x, y: y, width: 3, height: 3))
                }
            }
        }
    }

    func testAvatarIsA512SquareJPEG() throws {
        let data = try XCTUnwrap(AvatarImage.jpegData(from: image(width: 1200, height: 800)))
        XCTAssertEqual(Array(data.prefix(3)), [0xFF, 0xD8, 0xFF], "JPEG signature")
        let decoded = try XCTUnwrap(UIImage(data: data))
        XCTAssertEqual(decoded.size.width * decoded.scale, 512)
        XCTAssertEqual(decoded.size.height * decoded.scale, 512)
        XCTAssertLessThanOrEqual(data.count, AvatarImage.maxBytes)
    }

    func testNoisyPhotoStillFitsTheSizeCap() throws {
        let data = try XCTUnwrap(AvatarImage.jpegData(from: image(width: 2000, height: 2000, noisy: true)))
        XCTAssertLessThanOrEqual(data.count, AvatarImage.maxBytes)
    }

    func testEmptyImageIsRejected() {
        XCTAssertNil(AvatarImage.jpegData(from: UIImage()))
    }

    // MARK: - Edit model

    @MainActor
    private final class FakeSource: PublicProfileSource {
        var taken: Set<String> = []
        var availabilityError: Error?
        var updates: [PublicProfileUpdate] = []
        var uploads: [Data] = []
        var deletes = 0
        var profile: UserProfile

        init(profile: UserProfile) { self.profile = profile }

        func update(_ update: PublicProfileUpdate) async throws -> UserProfile {
            if let handle = update.handle, taken.contains(handle) {
                throw APIError.conflict("handle is taken")
            }
            updates.append(update)
            if let handle = update.handle { profile.handle = handle }
            if let name = update.displayName { profile.displayName = name.isEmpty ? nil : name }
            return profile
        }

        func uploadAvatar(jpeg: Data) async throws {
            uploads.append(jpeg)
            profile.avatarUpdatedAt = "2026-11-13T00:00:00Z"
        }

        func deleteAvatar() async throws {
            deletes += 1
            profile.avatarUpdatedAt = nil
        }

        func fetchOwnProfile() async throws -> UserProfile { profile }

        func isHandleAvailable(_ handle: String, ownID: UUID) async throws -> Bool {
            if let availabilityError { throw availabilityError }
            return !taken.contains(handle)
        }

        func avatar(userID: UUID) async throws -> Data { Data() }
    }

    private static func profile(handle: String? = nil, avatar: String? = nil) -> UserProfile {
        UserProfile(
            id: UUID(uuidString: "00000000-0000-0000-0000-000000000002")!,
            name: "Test",
            email: "test@example.com",
            role: .user,
            createdAt: "2026-01-01T00:00:00Z",
            termsAcceptedAt: "2026-01-01T00:00:00Z",
            suspendedAt: nil,
            suspensionReason: nil,
            handle: handle,
            followApproval: true,
            activityVisibility: "followers",
            avatarUpdatedAt: avatar
        )
    }

    func testUnchangedFormHasNothingToSave() {
        let model = EditPublicProfileModel(profile: Self.profile(handle: "bea"), source: FakeSource(profile: Self.profile()))
        XCTAssertTrue(model.update.isEmpty)
        XCTAssertFalse(model.canSave)
    }

    func testUpdateCarriesOnlyEditedFieldsNormalized() {
        let model = EditPublicProfileModel(profile: Self.profile(handle: "bea"), source: FakeSource(profile: Self.profile()))
        model.handle = " @Bea_Lifts "
        model.bio = "  Squats. "
        model.followApproval = false
        model.activityVisibility = .private
        XCTAssertEqual(model.update, PublicProfileUpdate(
            handle: "bea_lifts", bio: "Squats.", followApproval: false, activityVisibility: "private"
        ))
        XCTAssertTrue(model.canSave)
    }

    func testInvalidHandleBlocksSaving() async {
        let model = EditPublicProfileModel(profile: Self.profile(), source: FakeSource(profile: Self.profile()))
        model.handle = "a!"
        XCTAssertNotNil(model.validationMessage)
        XCTAssertFalse(model.canSave)
        await model.checkHandle()
        if case .invalid = model.availability {} else {
            XCTFail("availability: got \(model.availability), want invalid")
        }
    }

    /// The handle problem shows under the field, not again at the bottom.
    func testHandleProblemIsNotRepeatedAtTheBottom() async {
        let model = EditPublicProfileModel(profile: Self.profile(handle: "bea"), source: FakeSource(profile: Self.profile()))
        model.handle = "bad handle!"
        await model.checkHandle()
        XCTAssertEqual(model.availability, .invalid("Use only letters, numbers and underscores."))
        XCTAssertNil(model.formMessage)
        XCTAssertFalse(model.canSave)
    }

    func testFormMessageStillShowsOtherFieldProblems() {
        let model = EditPublicProfileModel(profile: Self.profile(handle: "bea"), source: FakeSource(profile: Self.profile()))
        model.handle = "bad handle!"
        model.bio = String(repeating: "a", count: HandleRules.bioMaxLength + 1)
        XCTAssertEqual(model.formMessage, "Bio: use at most \(HandleRules.bioMaxLength) characters.")
    }

    func testClearedHandleIsReportedAtTheBottom() {
        let model = EditPublicProfileModel(profile: Self.profile(handle: "bea"), source: FakeSource(profile: Self.profile()))
        model.handle = ""
        XCTAssertEqual(model.formMessage, "Handle: Use \(HandleRules.minLength)–\(HandleRules.maxLength) characters.")
    }

    func testAvailabilityCheck() async {
        let source = FakeSource(profile: Self.profile())
        source.taken = ["taken_one"]
        let model = EditPublicProfileModel(profile: Self.profile(handle: "mine"), source: source)

        model.handle = "free_one"
        await model.checkHandle()
        XCTAssertEqual(model.availability, .available)

        model.handle = "Taken_One"
        await model.checkHandle()
        XCTAssertEqual(model.availability, .taken)
        XCTAssertFalse(model.canSave, "a taken handle can't be saved")

        model.handle = "@MINE"
        await model.checkHandle()
        XCTAssertEqual(model.availability, .idle, "the user's own handle isn't checked")

        source.availabilityError = URLError(.notConnectedToInternet)
        model.handle = "another"
        await model.checkHandle()
        XCTAssertEqual(model.availability, .unknown)
        XCTAssertTrue(model.canSave, "a failed check doesn't block saving; the API decides")
    }

    func testSaveSendsUpdateThenAvatarAndReturnsFreshProfile() async throws {
        let source = FakeSource(profile: Self.profile())
        let model = EditPublicProfileModel(profile: Self.profile(), source: source)
        model.handle = "bea"
        model.displayName = "Bea"
        model.avatarChange = .replace(Data([0xFF, 0xD8, 0xFF]))

        let result = await model.save()
        let saved = try XCTUnwrap(result)
        XCTAssertEqual(source.updates, [PublicProfileUpdate(handle: "bea", displayName: "Bea")])
        XCTAssertEqual(source.uploads.count, 1)
        XCTAssertEqual(saved.handle, "bea")
        XCTAssertNotNil(saved.avatarUpdatedAt)
        XCTAssertNil(model.errorMessage)
    }

    func testRemovingTheAvatarAloneSkipsThePatch() async throws {
        let source = FakeSource(profile: Self.profile(handle: "bea", avatar: "2026-01-01T00:00:00Z"))
        let model = EditPublicProfileModel(profile: Self.profile(handle: "bea", avatar: "2026-01-01T00:00:00Z"), source: source)
        XCTAssertTrue(model.hasAvatar)
        model.avatarChange = .remove
        XCTAssertFalse(model.hasAvatar)
        XCTAssertTrue(model.canSave)

        let result = await model.save()
        let saved = try XCTUnwrap(result)
        XCTAssertTrue(source.updates.isEmpty)
        XCTAssertEqual(source.deletes, 1)
        XCTAssertNil(saved.avatarUpdatedAt)
    }

    func testTakenHandleOnSaveShowsTaken() async {
        let source = FakeSource(profile: Self.profile())
        source.taken = ["bea"]
        let model = EditPublicProfileModel(profile: Self.profile(), source: source)
        model.handle = "bea"

        let saved = await model.save()
        XCTAssertNil(saved)
        XCTAssertEqual(model.availability, .taken)
        XCTAssertEqual(model.errorMessage, HandleAvailability.taken.message)
    }

    /// Social is for every level, so anyone without a handle is asked.
    func testHandlePromptForAnyoneWithoutAHandle() {
        XCTAssertTrue(EditPublicProfileModel.needsHandlePrompt(profile: Self.profile()))
        XCTAssertFalse(EditPublicProfileModel.needsHandlePrompt(profile: Self.profile(handle: "bea")))
        XCTAssertFalse(EditPublicProfileModel.needsHandlePrompt(profile: nil))
    }

    // MARK: - Privacy footer

    func testPrivacyFooterExplainsEveryControl() {
        let footer = EditPublicProfileView.privacyFooter
        for control in ["Approve Followers", "Who Can See My Activity", "Share Workouts by Default", "Public Share Cards", "Weekly Board",
                        "Include My Activity in Gym Stats"] {
            XCTAssertTrue(footer.contains(control), "the footer explains \(control)")
        }
        for visibility in ActivityVisibility.allCases {
            XCTAssertTrue(footer.contains(visibility.title), "the footer explains \(visibility.title)")
        }
    }
}
