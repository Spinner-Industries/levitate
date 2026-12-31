import AuthKit
import XCTest
@testable import Levitate

/// Follows on iOS: decoding, the Follow button's states, and
/// the models behind someone's profile, the Requests inbox, the follow lists
/// and Find People.
@MainActor
final class SocialTests: XCTestCase {

    private static func person(_ n: Int, handle: String? = nil, approval: Bool = true,
                               followers: Int = 0, status: String? = nil) -> PublicProfile {
        PublicProfile(
            id: UUID(uuidString: String(format: "00000000-0000-0000-0000-%012d", n))!,
            handle: handle ?? "user\(n)", displayName: "User \(n)", bio: nil,
            followApproval: approval, avatarUpdatedAt: nil,
            followerCount: followers, followingCount: 0, followStatus: status
        )
    }

    @MainActor
    private final class FakeSource: SocialSource {
        var profiles: [UUID: PublicProfile] = [:]
        var requests: [FollowRequest] = []
        var pages: [FollowPage] = []
        var pageCalls: [(limit: Int, offset: Int)] = []
        var searchResults: [PublicProfile] = []
        var searches: [String] = []
        var error: Error?
        var blocked: [UUID] = []
        var blockList: [BlockedUser] = []
        var unblocked: [UUID] = []
        var reports: [(UUID, ReportSurface, String)] = []

        func profile(id: UUID) async throws -> PublicProfile {
            if let error { throw error }
            guard let profile = profiles[id] else { throw APIError.httpError(404, "not found") }
            return profile
        }

        func search(_ query: String) async throws -> [PublicProfile] {
            searches.append(query)
            if let error { throw error }
            return searchResults
        }

        func follow(_ userID: UUID) async throws -> Follow {
            if let error { throw error }
            let approval = profiles[userID]?.followApproval ?? true
            return Follow(id: UUID(), followerID: UUID(), followeeID: userID, status: approval ? "pending" : "active")
        }

        func unfollow(_ userID: UUID) async throws {
            if let error { throw error }
        }

        func followRequests() async throws -> [FollowRequest] {
            if let error { throw error }
            return requests
        }

        func accept(requestID: UUID) async throws -> Follow {
            if let error { throw error }
            return Follow(id: requestID, followerID: UUID(), followeeID: UUID(), status: "active")
        }

        func decline(requestID: UUID) async throws {
            if let error { throw error }
        }

        func page(_ kind: FollowListKind, of userID: UUID, limit: Int, offset: Int) async throws -> FollowPage {
            pageCalls.append((limit, offset))
            if let error { throw error }
            return pages.isEmpty ? FollowPage(users: [], total: 0) : pages.removeFirst()
        }

        func block(_ userID: UUID) async throws {
            if let error { throw error }
            blocked.append(userID)
        }

        func blockedUsers() async throws -> [BlockedUser] {
            if let error { throw error }
            return blockList
        }

        func unblock(_ userID: UUID) async throws {
            if let error { throw error }
            unblocked.append(userID)
        }

        func report(_ userID: UUID, surface: ReportSurface, reason: String) async throws {
            reports.append((userID, surface, reason))
        }
    }

    // MARK: - Decoding

    func testFollowRequestAndPageDecode() throws {
        let request = """
        {"id":"00000000-0000-0000-0000-0000000000f1","created_at":"2026-11-13T00:00:00Z",
         "user":{"id":"00000000-0000-0000-0000-000000000002","handle":"persona_basic","display_name":"Bea Basic",
                 "bio":null,"follow_approval":true,"avatar_updated_at":null,"follower_count":1,"following_count":2,
                 "follow_status":null}}
        """
        let decoded = try JSONDecoder().decode(FollowRequest.self, from: Data(request.utf8))
        XCTAssertEqual(decoded.user.handle, "persona_basic")

        let page = try JSONDecoder().decode(FollowPage.self, from: Data(#"{"users":[],"total":3}"#.utf8))
        XCTAssertEqual(page.total, 3)

        let follow = """
        {"id":"00000000-0000-0000-0000-0000000000f1","follower_id":"00000000-0000-0000-0000-000000000003",
         "followee_id":"00000000-0000-0000-0000-000000000004","status":"pending","created_at":"2026-11-13T00:00:00Z",
         "accepted_at":null}
        """
        XCTAssertEqual(try JSONDecoder().decode(Follow.self, from: Data(follow.utf8)).status, "pending")
    }

    // MARK: - Follow button

    func testFollowButtonStates() {
        XCTAssertEqual(FollowButtonState(followStatus: nil), .follow)
        XCTAssertEqual(FollowButtonState(followStatus: "pending"), .requested)
        XCTAssertEqual(FollowButtonState(followStatus: "active"), .following)
        XCTAssertEqual(FollowButtonState.requested.title, "Requested")
    }

    func testApplyingFollowKeepsTheFollowerCountInStep() {
        let stranger = Self.person(1, followers: 3)
        XCTAssertEqual(stranger.applyingFollow(status: "pending").followerCount, 3, "a request isn't a follower yet")
        XCTAssertEqual(stranger.applyingFollow(status: "active").followerCount, 4)
        let followed = Self.person(1, followers: 4, status: "active")
        XCTAssertEqual(followed.applyingFollow(status: nil).followerCount, 3)
        XCTAssertNil(followed.applyingFollow(status: nil).followStatus)
        XCTAssertEqual(Self.person(1, followers: 0, status: "active").applyingFollow(status: nil).followerCount, 0)
    }

    // MARK: - Profile's header card

    private func makeDraftStore() -> WorkoutDraftStore {
        let directory = FileManager.default.temporaryDirectory
            .appendingPathComponent("profile-header-\(UUID().uuidString)")
        addTeardownBlock { try? FileManager.default.removeItem(at: directory) }
        return WorkoutDraftStore(fileURL: directory.appendingPathComponent("workout-draft.json"))
    }

    func testHeaderCardShowsWithNoWorkoutInProgress() {
        let model = ProfileHeaderModel(source: FakeSource(), draftStore: makeDraftStore())
        XCTAssertTrue(model.showsCard)
    }

    func testHeaderCardIsHiddenForAWorkoutLeftUnfinishedBeforeLaunch() {
        let store = makeDraftStore()
        store.save(WorkoutDraftUITestStub.fixture)
        let model = ProfileHeaderModel(source: FakeSource(), draftStore: store)
        XCTAssertFalse(model.showsCard)
    }

    /// A session writes the draft as it goes, and finishing or cancelling it
    /// removes the draft; the card follows without Profile appearing again.
    func testHeaderCardFollowsAWorkoutStartingAndEnding() {
        let store = makeDraftStore()
        let model = ProfileHeaderModel(source: FakeSource(), draftStore: store)

        store.save(WorkoutDraftUITestStub.fixture)
        XCTAssertFalse(model.showsCard, "a workout started")
        store.save(WorkoutDraftUITestStub.fixture)
        XCTAssertFalse(model.showsCard, "another set logged")
        store.remove()
        XCTAssertTrue(model.showsCard, "finished or cancelled")
    }

    func testHeaderCardIgnoresADraftHomeWouldNotOffer() {
        let store = makeDraftStore()
        var old = WorkoutDraftUITestStub.fixture
        old.version = WorkoutDraft.currentVersion + 1
        store.save(old)
        XCTAssertTrue(ProfileHeaderModel(source: FakeSource(), draftStore: store).showsCard)
    }

    func testHeaderCountsLoadAndSurviveAFailedReload() async {
        let source = FakeSource()
        let me = Self.person(1, followers: 3)
        source.profiles = [me.id: me]
        let model = ProfileHeaderModel(source: source, draftStore: makeDraftStore())
        XCTAssertNil(model.count(.followers))

        await model.loadCounts(userID: me.id)
        XCTAssertEqual(model.count(.followers), 3)
        XCTAssertEqual(model.count(.following), 0)

        source.error = URLError(.notConnectedToInternet)
        await model.loadCounts(userID: me.id)
        XCTAssertEqual(model.count(.followers), 3)
    }

    func testHeaderCountsNeverCarryOverToAnotherAccount() async {
        let source = FakeSource()
        let me = Self.person(1, followers: 3)
        source.profiles = [me.id: me]
        let model = ProfileHeaderModel(source: source, draftStore: makeDraftStore())
        await model.loadCounts(userID: me.id)

        source.error = URLError(.notConnectedToInternet)
        await model.loadCounts(userID: Self.person(2).id)
        XCTAssertNil(model.count(.followers))
    }

    // MARK: - Someone's profile

    func testFollowWithApprovalOnShowsRequested() async {
        let source = FakeSource()
        let target = Self.person(4, approval: true, followers: 1)
        source.profiles[target.id] = target
        let model = UserProfileModel(userID: target.id, source: source)
        await model.load()
        XCTAssertEqual(model.profile?.followButtonState, .follow)

        await model.tapFollowButton()
        XCTAssertEqual(model.profile?.followButtonState, .requested)
        XCTAssertEqual(model.profile?.followerCount, 1)

        await model.tapFollowButton()
        XCTAssertEqual(model.profile?.followButtonState, .follow, "tapping Requested withdraws it")
    }

    func testFollowWithApprovalOffShowsFollowingAndCounts() async {
        let source = FakeSource()
        let target = Self.person(3, approval: false, followers: 2)
        source.profiles[target.id] = target
        let model = UserProfileModel(userID: target.id, source: source)
        await model.load()

        await model.tapFollowButton()
        XCTAssertEqual(model.profile?.followButtonState, .following)
        XCTAssertEqual(model.profile?.followerCount, 3)

        await model.tapFollowButton()
        XCTAssertEqual(model.profile?.followButtonState, .follow)
        XCTAssertEqual(model.profile?.followerCount, 2)
    }

    func testMissingOrBlockedProfileIsNotFound() async {
        let model = UserProfileModel(userID: UUID(), source: FakeSource())
        await model.load()
        XCTAssertEqual(model.state, .notFound)
    }

    func testFailedFollowKeepsTheStateAndSaysSo() async {
        let source = FakeSource()
        let target = Self.person(4)
        source.profiles[target.id] = target
        let model = UserProfileModel(userID: target.id, source: source)
        await model.load()
        source.error = URLError(.notConnectedToInternet)

        await model.tapFollowButton()
        XCTAssertEqual(model.profile?.followButtonState, .follow)
        XCTAssertNotNil(model.errorMessage)
    }

    func testBlockAndReport() async throws {
        let source = FakeSource()
        let target = Self.person(4)
        source.profiles[target.id] = target
        let model = UserProfileModel(userID: target.id, source: source)

        let blocked = await model.block()
        XCTAssertTrue(blocked)
        XCTAssertEqual(source.blocked, [target.id])
        try await model.report(reason: "spam")
        XCTAssertEqual(source.reports.first?.1, .profile)
        XCTAssertEqual(source.reports.first?.2, "spam")
        try await model.report(.photo, reason: "explicit")
        XCTAssertEqual(source.reports.last?.1, .photo)

        source.error = URLError(.timedOut)
        let failed = await model.block()
        XCTAssertFalse(failed)
        XCTAssertNotNil(model.errorMessage)
    }

    // MARK: - Requests

    func testAcceptAndDeclineRemoveTheRequest() async {
        let source = FakeSource()
        source.requests = [
            FollowRequest(id: UUID(), user: Self.person(2)),
            FollowRequest(id: UUID(), user: Self.person(3)),
            FollowRequest(id: UUID(), user: Self.person(5)),
        ]
        let model = FollowRequestsModel(source: source)
        await model.load()
        XCTAssertEqual(model.requests.count, 3)

        await model.accept(model.requests[0])
        await model.decline(model.requests[0])
        XCTAssertEqual(model.requests.map(\.user.handle), ["user5"])

        source.error = APIError.httpError(404, "not found")
        await model.accept(model.requests[0])
        XCTAssertTrue(model.requests.isEmpty, "a request the other user withdrew goes too")
        XCTAssertNil(model.errorMessage)
    }

    func testFailedAnswerKeepsTheRequest() async {
        let source = FakeSource()
        source.requests = [FollowRequest(id: UUID(), user: Self.person(2))]
        let model = FollowRequestsModel(source: source)
        await model.load()
        source.error = URLError(.notConnectedToInternet)

        await model.accept(model.requests[0])
        XCTAssertEqual(model.requests.count, 1)
        XCTAssertNotNil(model.errorMessage)
    }

    // MARK: - Blocked

    func testBlockedUserDecodes() throws {
        let json = """
        [{"created_at":"2026-12-10T00:00:00Z",
          "user":{"id":"00000000-0000-0000-0000-000000000002","handle":"persona_basic","display_name":"Bea Basic",
                  "bio":null,"follow_approval":true,"avatar_updated_at":null,"follower_count":0,"following_count":0,
                  "follow_status":null}}]
        """
        let decoded = try JSONDecoder().decode([BlockedUser].self, from: Data(json.utf8))
        XCTAssertEqual(decoded.map(\.user.handle), ["persona_basic"])
        XCTAssertEqual(decoded.first?.id, decoded.first?.user.id)
    }

    func testUnblockRemovesTheRow() async {
        let source = FakeSource()
        source.blockList = [BlockedUser(user: Self.person(2)), BlockedUser(user: Self.person(3))]
        let model = BlockedUsersModel(source: source)
        XCTAssertFalse(model.isLoaded)
        await model.load()
        XCTAssertTrue(model.isLoaded)
        XCTAssertEqual(model.blocked.count, 2)

        await model.unblock(model.blocked[0])
        XCTAssertEqual(source.unblocked, [Self.person(2).id])
        XCTAssertEqual(model.blocked.map(\.user.handle), ["user3"])

        source.error = APIError.httpError(404, "not found")
        await model.unblock(model.blocked[0])
        XCTAssertTrue(model.blocked.isEmpty, "a block already gone goes from the list too")
        XCTAssertNil(model.errorMessage)
    }

    func testFailedUnblockKeepsTheRow() async {
        let source = FakeSource()
        source.blockList = [BlockedUser(user: Self.person(2))]
        let model = BlockedUsersModel(source: source)
        await model.load()
        source.error = URLError(.notConnectedToInternet)

        await model.unblock(model.blocked[0])
        XCTAssertEqual(model.blocked.count, 1)
        XCTAssertNotNil(model.errorMessage)
    }

    func testBlockedListLoadFailure() async {
        let source = FakeSource()
        source.error = URLError(.notConnectedToInternet)
        let model = BlockedUsersModel(source: source)
        await model.load()
        XCTAssertFalse(model.isLoaded)
        XCTAssertNotNil(model.errorMessage)
    }

    // MARK: - Lists

    func testFollowListPagesOnLastRow() async {
        let source = FakeSource()
        source.pages = [
            FollowPage(users: [Self.person(1), Self.person(2)], total: 3),
            FollowPage(users: [Self.person(3)], total: 3),
        ]
        let model = FollowListModel(userID: UUID(), kind: .followers, source: source)
        await model.loadFirstPage()
        XCTAssertEqual(model.state, .loaded)
        XCTAssertTrue(model.hasMore)

        await model.loadMore()
        XCTAssertEqual(model.users.count, 3)
        XCTAssertFalse(model.hasMore)
        XCTAssertEqual(source.pageCalls.map { $0.offset }, [0, 2])

        await model.loadMore()
        XCTAssertEqual(source.pageCalls.count, 2, "no request past the end")
    }

    func testPrivateFollowList() async {
        let source = FakeSource()
        source.error = APIError.httpError(403, "follow lists are private")
        let model = FollowListModel(userID: UUID(), kind: .following, source: source)
        await model.loadFirstPage()
        XCTAssertEqual(model.state, .isPrivate)
    }

    // MARK: - Find People

    func testFindPeopleSearchesOnlyARealQuery() async {
        let source = FakeSource()
        source.searchResults = [Self.person(2, handle: "persona_basic")]
        let model = FindPeopleModel(source: source)

        model.query = "  @ "
        await model.search()
        XCTAssertTrue(source.searches.isEmpty)
        XCTAssertFalse(model.hasSearched)

        model.query = " persona "
        await model.search()
        XCTAssertEqual(source.searches, ["persona"])
        XCTAssertEqual(model.results.map(\.handle), ["persona_basic"])
        XCTAssertTrue(model.hasSearched)
    }

    // MARK: - The UI-test stub mirrors the staging seed

    func testStubGraphMatchesTheSeed() async throws {
        let stub = SocialUITestStub()
        let basic = SocialUITestStub.personas[0].id
        let pro = SocialUITestStub.personas[1].id
        let admin = SocialUITestStub.personas[2].id

        let proProfile = try await stub.profile(id: pro)
        XCTAssertEqual(proProfile.followerCount, 2, "Bea and Ada follow Pat")
        XCTAssertFalse(proProfile.followApproval)
        let adminProfile = try await stub.profile(id: admin)
        XCTAssertEqual(adminProfile.followerCount, 0, "Bea's request is still pending")

        let found = try await stub.search("persona")
        XCTAssertEqual(Set(found.map(\.id)), [basic, pro, admin])

        // The default user (no handle) follows Pat at once, Ada by request.
        let toPro = try await stub.follow(pro)
        XCTAssertEqual(toPro.status, "active")
        let toAdmin = try await stub.follow(admin)
        XCTAssertEqual(toAdmin.status, "pending")
        do {
            _ = try await stub.page(.followers, of: admin, limit: 50, offset: 0)
            XCTFail("Ada's lists are private to a pending follower")
        } catch APIError.httpError(403, _) {}

        try await stub.block(pro)
        do {
            _ = try await stub.profile(id: pro)
            XCTFail("a blocked profile is not found")
        } catch APIError.httpError(404, _) {}
    }
}
