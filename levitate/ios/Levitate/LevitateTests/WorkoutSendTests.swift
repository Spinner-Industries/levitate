import AuthKit
import XCTest
@testable import Levitate

/// Sending a workout to a friend and the Train inbox (ADR 060, #2567):
/// decoding, who can be picked, and the models behind the send sheet and the
/// inbox banner.
@MainActor
final class WorkoutSendTests: XCTestCase {

    private static let ownID = UUID(uuidString: "00000000-0000-0000-0000-000000000099")!

    private static func person(_ n: Int, name: String, handle: String) -> PublicProfile {
        PublicProfile(
            id: UUID(uuidString: String(format: "00000000-0000-0000-0000-%012d", n))!,
            handle: handle, displayName: name, bio: nil, followApproval: true, avatarUpdatedAt: nil,
            followerCount: 0, followingCount: 0, followStatus: nil
        )
    }

    private static func share(_ n: Int, workout: String = "Push Day") -> WorkoutShare {
        WorkoutShare(
            id: UUID(uuidString: String(format: "00000000-0000-0000-0000-%012d", 500 + n))!,
            workoutID: "w\(n)", workoutName: workout, exerciseCount: 4, toUserID: ownID, message: nil,
            status: "pending", createdAt: "2026-11-15T12:00:00Z",
            from: PostAuthor(id: UUID(), handle: "persona_pro", displayName: "Pat Pro", avatarUpdatedAt: nil)
        )
    }

    private static let copy = Workout(
        id: "copy-1", name: "Push Day", workoutType: "personalized", defaultSessionMode: "youLead",
        defaultRestDuration: 90, setupDuration: 0, editPermission: "full", notes: nil, sportId: nil,
        sportName: nil, exerciseCount: 4, rootId: "copy-1", version: 1,
        createdAt: "2026-11-15T12:00:00Z", updatedAt: "2026-11-15T12:00:00Z"
    )

    @MainActor
    private final class FakeSocial: SocialSource {
        var following: [PublicProfile] = []
        var followers: [PublicProfile] = []
        var pageCalls: [(FollowListKind, Int, Int)] = []
        var error: Error?

        func page(_ kind: FollowListKind, of userID: UUID, limit: Int, offset: Int) async throws -> FollowPage {
            pageCalls.append((kind, limit, offset))
            if let error { throw error }
            let all = kind == .following ? following : followers
            return FollowPage(users: Array(all.dropFirst(offset).prefix(limit)), total: all.count)
        }

        func profile(id: UUID) async throws -> PublicProfile { throw APIError.httpError(404, "") }
        func search(_ query: String) async throws -> [PublicProfile] { [] }
        func follow(_ userID: UUID) async throws -> Follow { throw APIError.httpError(404, "") }
        func unfollow(_ userID: UUID) async throws {}
        func followRequests() async throws -> [FollowRequest] { [] }
        func accept(requestID: UUID) async throws -> Follow { throw APIError.httpError(404, "") }
        func decline(requestID: UUID) async throws {}
        func block(_ userID: UUID) async throws {}
        func blockedUsers() async throws -> [BlockedUser] { [] }
        func unblock(_ userID: UUID) async throws {}
        func report(_ userID: UUID, surface: ReportSurface, reason: String) async throws {}
    }

    @MainActor
    private final class FakeShares: WorkoutSendSource {
        var sent: [(workoutID: String, to: UUID, message: String?)] = []
        var pending: [WorkoutShare] = []
        var accepted: [UUID] = []
        var dismissed: [UUID] = []
        var error: Error?

        func send(workoutID: String, to userID: UUID, message: String?) async throws -> WorkoutShare {
            if let error { throw error }
            sent.append((workoutID, userID, message))
            return WorkoutSendTests.share(1)
        }

        func inbox() async throws -> [WorkoutShare] {
            if let error { throw error }
            return pending
        }

        func accept(_ shareID: UUID) async throws -> Workout {
            if let error { throw error }
            accepted.append(shareID)
            return WorkoutSendTests.copy
        }

        func dismiss(_ shareID: UUID) async throws {
            if let error { throw error }
            dismissed.append(shareID)
        }
    }

    // MARK: - Decoding

    func testShareDecodesFromTheInbox() throws {
        let json = Data("""
        [{"id":"00000000-0000-0000-0000-0000000000a1","workout_id":"00000000-0000-0000-0000-0000000000b3",
          "workout_name":"Pat's Push Day","exercise_count":4,"to_user_id":"00000000-0000-0000-0000-000000000002",
          "message":"Try this one!","status":"pending","created_at":"2026-11-15T12:00:00Z",
          "from":{"id":"00000000-0000-0000-0000-000000000003","handle":"persona_pro","display_name":"Pat Pro",
                  "avatar_updated_at":null}}]
        """.utf8)
        let shares = try JSONDecoder().decode([WorkoutShare].self, from: json)
        XCTAssertEqual(shares.count, 1)
        XCTAssertEqual(shares[0].workoutName, "Pat's Push Day")
        XCTAssertEqual(shares[0].message, "Try this one!")
        XCTAssertEqual(shares[0].from.name, "Pat Pro")
        XCTAssertEqual(WorkoutShareRules.headline(shares[0]), "Pat Pro sent you Pat's Push Day")
    }

    /// Accept answers a workout detail; its workout fields are what the app
    /// opens.
    func testAcceptedWorkoutDecodesFromAWorkoutDetail() throws {
        let json = Data("""
        {"id":"c1","name":"Push Day","workout_type":"personalized","default_session_mode":"youLead",
         "default_rest_duration":90,"setup_duration":0,"notes":null,"sport_id":null,"sport_name":null,
         "exercise_count":2,"created_by":"u1","root_id":"c1","version":1,"created_at":"2026-11-15T12:00:00Z",
         "updated_at":"2026-11-15T12:00:00Z","edit_permission":"full","catalog_status":"","catalog_note":null,
         "origin":"user","adaptive_enabled":false,"source_root_id":null,"version_author":"user","version_reason":null,
         "exercises":[],"supersets":[],"sections":[]}
        """.utf8)
        let workout = try JSONDecoder().decode(Workout.self, from: json)
        XCTAssertEqual(workout.id, "c1")
        XCTAssertEqual(workout.name, "Push Day")
        XCTAssertEqual(workout.exerciseCount, 2)
    }

    // MARK: - Who can be picked

    /// A workout goes only to a mutual follow (ADR 064): one-way either
    /// way is left out.
    func testConnectionsAreMutualFollowsOnceEachByName() {
        let pat = Self.person(3, name: "Pat Pro", handle: "persona_pro")
        let ada = Self.person(4, name: "Ada Admin", handle: "persona_admin")
        let bea = Self.person(2, name: "bea basic", handle: "persona_basic")
        let fran = Self.person(1, name: "Fran Free", handle: "persona_free")
        let mutual = WorkoutShareRules.connections(following: [pat, ada, fran, pat], followers: [pat, bea, fran])
        XCTAssertEqual(mutual.map(\.id), [fran.id, pat.id])
    }

    func testAReceivedWorkoutCannotBeSentOn() throws {
        func detail(origin: String?) throws -> WorkoutDetail {
            let originField = origin.map { #""origin":"\#($0)","# } ?? ""
            let json = """
            {"id":"w1","name":"Push","workout_type":"personalized","default_session_mode":"youLead",
             "default_rest_duration":60,"edit_permission":"full","notes":null,"sport_id":null,"sport_name":null,
             "setup_duration":0,"exercise_count":0,"root_id":"w1","version":1,"created_by":null,\(originField)
             "sections":[],"exercises":[],"supersets":[]}
            """
            return try JSONDecoder().decode(WorkoutDetail.self, from: Data(json.utf8))
        }
        XCTAssertFalse(WorkoutShareRules.canSend(try detail(origin: "shared")))
        XCTAssertTrue(WorkoutShareRules.canSend(try detail(origin: "user")))
        XCTAssertTrue(WorkoutShareRules.canSend(try detail(origin: "marketplace")))
        XCTAssertTrue(WorkoutShareRules.canSend(try detail(origin: nil)))
    }

    func testMatchingSearchesNamesAndHandles() {
        let pat = Self.person(3, name: "Pat Pro", handle: "persona_pro")
        let ada = Self.person(4, name: "Ada Admin", handle: "persona_admin")
        XCTAssertEqual(WorkoutShareRules.matching([pat, ada], query: "").map(\.id), [pat.id, ada.id])
        XCTAssertEqual(WorkoutShareRules.matching([pat, ada], query: " pat ").map(\.id), [pat.id])
        XCTAssertEqual(WorkoutShareRules.matching([pat, ada], query: "@persona_ad").map(\.id), [ada.id])
        XCTAssertEqual(WorkoutShareRules.matching([pat, ada], query: "zed"), [])
    }

    func testMessageIsTrimmedAndEmptyIsNone() {
        XCTAssertEqual(WorkoutShareRules.message("  Try it \n"), "Try it")
        XCTAssertNil(WorkoutShareRules.message("   "))
    }

    func testFailureMessages() {
        XCTAssertEqual(
            WorkoutShareRules.failureMessage(for: APIError.httpError(403, "workouts can only be sent to people you follow or who follow you")),
            "Workouts can only be sent to people you follow or who follow you."
        )
        XCTAssertEqual(WorkoutShareRules.failureMessage(for: APIError.conflict("You already have a workout with that name in your routines.")),
                       "You already have a workout with that name in your routines.")
        XCTAssertEqual(WorkoutShareRules.failureMessage(for: APIError.httpError(404, "not found")),
                       "That workout isn't available any more.")
        XCTAssertEqual(WorkoutShareRules.failureMessage(for: APIError.httpError(422, "text contains prohibited content")),
                       "Text contains prohibited content.")
    }

    // MARK: - Send sheet

    func testLoadReadsEveryPageOfBothLists() async {
        let social = FakeSocial()
        social.following = (1...(SendWorkoutModel.pageSize + 5)).map { Self.person($0, name: "User \($0)", handle: "u\($0)") }
        // User 1 is on the first page of following, the last user on the
        // second; Zed only follows the user.
        social.followers = [Self.person(1, name: "User 1", handle: "u1"),
                            Self.person(SendWorkoutModel.pageSize + 5, name: "User \(SendWorkoutModel.pageSize + 5)",
                                        handle: "u\(SendWorkoutModel.pageSize + 5)"),
                            Self.person(900, name: "Zed", handle: "zed")]
        let model = SendWorkoutModel(workoutID: "w1", ownID: Self.ownID, social: social, shares: FakeShares())

        await model.load()

        XCTAssertEqual(model.state, .loaded)
        XCTAssertEqual(model.connections.map(\.handle), ["u1", "u\(SendWorkoutModel.pageSize + 5)"],
                       "only mutual follows, from every page of both lists (ADR 064)")
        XCTAssertEqual(social.pageCalls.filter { $0.0 == .following }.map { $0.2 }, [0, SendWorkoutModel.pageSize])
    }

    func testLoadFailureShowsFailed() async {
        let social = FakeSocial()
        social.error = APIError.httpError(500, "")
        let model = SendWorkoutModel(workoutID: "w1", ownID: Self.ownID, social: social, shares: FakeShares())
        await model.load()
        XCTAssertEqual(model.state, .failed)
    }

    func testSendNeedsARecipientAndAShortEnoughMessage() async {
        let shares = FakeShares()
        let model = SendWorkoutModel(workoutID: "w1", ownID: Self.ownID, social: FakeSocial(), shares: shares)
        XCTAssertFalse(model.canSend)
        await model.send()
        XCTAssertTrue(shares.sent.isEmpty)

        let pat = Self.person(3, name: "Pat Pro", handle: "persona_pro")
        model.toggle(pat)
        XCTAssertTrue(model.canSend)
        model.message = String(repeating: "a", count: WorkoutShareRules.messageMaxLength + 1)
        XCTAssertTrue(model.messageTooLong)
        XCTAssertFalse(model.canSend)

        model.toggle(pat)
        XCTAssertNil(model.recipient, "tapping the picked person again clears the pick")
    }

    func testSendSendsTheTrimmedMessageAndSaysToWhom() async {
        let shares = FakeShares()
        let model = SendWorkoutModel(workoutID: "w1", ownID: Self.ownID, social: FakeSocial(), shares: shares)
        let pat = Self.person(3, name: "Pat Pro", handle: "persona_pro")
        model.toggle(pat)
        model.message = "  Try this one!  "

        await model.send()

        XCTAssertEqual(shares.sent.count, 1)
        XCTAssertEqual(shares.sent.first?.workoutID, "w1")
        XCTAssertEqual(shares.sent.first?.to, pat.id)
        XCTAssertEqual(shares.sent.first?.message, "Try this one!")
        XCTAssertEqual(model.sentTo?.id, pat.id)
        XCTAssertNil(model.failure)
    }

    func testSendFailureSaysWhyAndStays() async {
        let shares = FakeShares()
        shares.error = APIError.httpError(403, "workouts can only be sent to people you follow or who follow you")
        let model = SendWorkoutModel(workoutID: "w1", ownID: Self.ownID, social: FakeSocial(), shares: shares)
        model.toggle(Self.person(3, name: "Pat Pro", handle: "persona_pro"))

        await model.send()

        XCTAssertNil(model.sentTo)
        XCTAssertEqual(model.failure, "Couldn't send: Workouts can only be sent to people you follow or who follow you.")
        XCTAssertTrue(model.canSend, "the user can try again")
    }

    // MARK: - Inbox

    func testInboxLoadsAndAFailedReloadKeepsIt() async {
        let shares = FakeShares()
        shares.pending = [Self.share(1), Self.share(2)]
        let model = ShareInboxModel(source: shares)
        await model.load()
        XCTAssertEqual(model.shares.count, 2)

        shares.error = APIError.httpError(500, "")
        await model.load()
        XCTAssertEqual(model.shares.count, 2)
    }

    func testAcceptAnswersTheCopyAndLeavesTheBanner() async {
        let shares = FakeShares()
        shares.pending = [Self.share(1), Self.share(2)]
        let model = ShareInboxModel(source: shares)
        await model.load()

        let workout = await model.accept(Self.share(1))

        XCTAssertEqual(workout, Self.copy)
        XCTAssertEqual(shares.accepted, [Self.share(1).id])
        XCTAssertEqual(model.shares.map(\.id), [Self.share(2).id])
        XCTAssertTrue(model.busy.isEmpty)
    }

    func testAcceptConflictKeepsTheShareAndSaysWhy() async {
        let shares = FakeShares()
        shares.pending = [Self.share(1)]
        let model = ShareInboxModel(source: shares)
        await model.load()
        shares.error = APIError.conflict("You already have a workout with that name in your routines.")

        let workout = await model.accept(Self.share(1))

        XCTAssertNil(workout)
        XCTAssertEqual(model.shares.count, 1)
        XCTAssertEqual(model.failure, "Couldn't add Push Day: You already have a workout with that name in your routines.")
    }

    func testAcceptOfAGoneShareRemovesIt() async {
        let shares = FakeShares()
        shares.pending = [Self.share(1)]
        let model = ShareInboxModel(source: shares)
        await model.load()
        shares.error = APIError.httpError(404, "not found")

        let workout = await model.accept(Self.share(1))

        XCTAssertNil(workout)
        XCTAssertTrue(model.shares.isEmpty)
        XCTAssertEqual(model.failure, "Couldn't add Push Day: That workout isn't available any more.")
    }

    func testDismissRemovesTheShare() async {
        let shares = FakeShares()
        shares.pending = [Self.share(1)]
        let model = ShareInboxModel(source: shares)
        await model.load()

        await model.dismiss(Self.share(1))

        XCTAssertEqual(shares.dismissed, [Self.share(1).id])
        XCTAssertTrue(model.shares.isEmpty)
        XCTAssertNil(model.failure)
    }

    func testDismissFailureKeepsTheShare() async {
        let shares = FakeShares()
        shares.pending = [Self.share(1)]
        let model = ShareInboxModel(source: shares)
        await model.load()
        shares.error = APIError.httpError(500, "")

        await model.dismiss(Self.share(1))

        XCTAssertEqual(model.shares.count, 1)
        XCTAssertNotNil(model.failure)
    }
}
