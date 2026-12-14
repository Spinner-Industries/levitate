import AuthKit
import XCTest
@testable import Levitate

/// A post's detail and comments (ADR 060, #2557): decoding a comment, the
/// composer's rules and the API's reason for a turned-down comment, and the
/// model behind sending, deleting, reporting and blocking.
@MainActor
final class PostDetailTests: XCTestCase {

    private static let post = ActivityPost(
        id: UUID(uuidString: "00000000-0000-0000-0000-000000000001")!,
        workoutLogID: UUID(uuidString: "00000000-0000-0000-0000-000000000002")!,
        caption: nil, createdAt: "2026-11-15T12:00:00Z",
        author: PostAuthor(id: UUID(uuidString: "00000000-0000-0000-0000-0000000000a1")!,
                           handle: "pat", displayName: "Pat", avatarUpdatedAt: nil),
        summary: PostSummary(workoutName: "Push", durationSeconds: 60, setCount: 1, volumeLb: 0, volumeKg: 0,
                             records: [], muscleGroups: [], muscleRegions: []),
        reactionCount: 0, commentCount: 1, viewerReaction: nil
    )

    private static func comment(_ n: Int, by authorID: UUID? = nil, canDelete: Bool = false) -> PostComment {
        PostComment(
            id: UUID(uuidString: String(format: "00000000-0000-0000-0003-%012d", n))!,
            postID: post.id, body: "Comment \(n)", createdAt: "2026-11-15T12:00:00Z",
            author: PostAuthor(id: authorID ?? UUID(uuidString: String(format: "00000000-0000-0000-0004-%012d", n))!,
                               handle: "user\(n)", displayName: nil, avatarUpdatedAt: nil),
            canDelete: canDelete
        )
    }

    @MainActor
    private final class FakeFeed: FeedSource {
        var refreshed: ActivityPost? = PostDetailTests.post
        var storedComments: [PostComment] = []
        var postError: Error?
        var commentsError: Error?
        var addError: Error?
        var deleteError: Error?
        var bumpError: Error?
        var added: [String] = []
        var deleted: [UUID] = []
        var reported: [(UUID, String)] = []
        var reportedPosts: [(UUID, String)] = []

        func feed(cursor: String?, limit: Int) async throws -> PostPage { PostPage(posts: [], nextCursor: nil) }

        func fistBump(_ postID: UUID) async throws -> ActivityPost {
            if let bumpError { throw bumpError }
            return PostDetailTests.post.settingFistBump(true)
        }

        func removeFistBump(_ postID: UUID) async throws {
            if let bumpError { throw bumpError }
        }

        func post(id: UUID) async throws -> ActivityPost {
            if let postError { throw postError }
            return refreshed!
        }

        func comments(postID: UUID) async throws -> [PostComment] {
            if let commentsError { throw commentsError }
            return storedComments
        }

        func addComment(postID: UUID, body: String) async throws -> PostComment {
            added.append(body)
            if let addError { throw addError }
            var comment = PostDetailTests.comment(99, canDelete: true)
            comment.body = body
            return comment
        }

        func deleteComment(_ id: UUID) async throws {
            deleted.append(id)
            if let deleteError { throw deleteError }
        }

        func reportComment(_ comment: PostComment, reason: String) async throws {
            reported.append((comment.id, reason))
        }

        func reportPost(_ post: ActivityPost, reason: String) async throws {
            reportedPosts.append((post.id, reason))
        }
    }

    @MainActor
    private final class FakeSocial: SocialSource {
        var blocked: [UUID] = []
        var reports: [(UUID, String)] = []
        var error: Error?

        func profile(id: UUID) async throws -> PublicProfile { throw APIError.httpError(404, "") }
        func search(_ query: String) async throws -> [PublicProfile] { [] }
        func follow(_ userID: UUID) async throws -> Follow { throw APIError.httpError(404, "") }
        func unfollow(_ userID: UUID) async throws {}
        func followRequests() async throws -> [FollowRequest] { [] }
        func accept(requestID: UUID) async throws -> Follow { throw APIError.httpError(404, "") }
        func decline(requestID: UUID) async throws {}
        func page(_ kind: FollowListKind, of userID: UUID, limit: Int, offset: Int) async throws -> FollowPage {
            FollowPage(users: [], total: 0)
        }

        func block(_ userID: UUID) async throws {
            if let error { throw error }
            blocked.append(userID)
        }

        func blockedUsers() async throws -> [BlockedUser] { [] }
        func unblock(_ userID: UUID) async throws {}

        func report(_ userID: UUID, surface: ReportSurface, reason: String) async throws {
            reports.append((userID, reason))
        }
    }

    private var changes: [ActivityPost] = []

    /// `social` is built here, not as a default argument: default arguments
    /// are evaluated outside the main actor, and FakeSocial's init is on it.
    private func makeModel(_ feed: FakeFeed, _ social: FakeSocial? = nil) -> PostDetailModel {
        PostDetailModel(post: Self.post, source: feed, social: social ?? FakeSocial()) { [unowned self] in self.changes.append($0) }
    }

    // MARK: - Decoding and rules

    func testDecodesAComment() throws {
        let json = #"""
        {"id":"00000000-0000-0000-0000-000000000009","post_id":"00000000-0000-0000-0000-000000000001",
         "body":"Strong","created_at":"2026-11-15T12:00:00.5Z",
         "author":{"id":"00000000-0000-0000-0000-0000000000a2","handle":"bea","display_name":"Bea","avatar_updated_at":null},
         "can_delete":true}
        """#
        let comment = try JSONDecoder().decode(PostComment.self, from: Data(json.utf8))
        XCTAssertEqual(comment.body, "Strong")
        XCTAssertEqual(comment.author.name, "Bea")
        XCTAssertTrue(comment.canDelete)
    }

    func testSendableTrimsAndChecksLength() {
        XCTAssertEqual(CommentRules.sendable("  Nice  "), "Nice")
        XCTAssertNil(CommentRules.sendable("   \n"))
        XCTAssertNotNil(CommentRules.sendable(String(repeating: "a", count: CommentRules.maxLength)))
        XCTAssertNil(CommentRules.sendable(String(repeating: "a", count: CommentRules.maxLength + 1)))
    }

    func testFailureMessageShowsTheAPIReasonForA400() {
        XCTAssertEqual(CommentRules.failureMessage(for: APIError.httpError(400, "comment contains prohibited content")),
                       "Comment contains prohibited content.")
        XCTAssertEqual(CommentRules.failureMessage(for: APIError.httpError(400, "Too long.")), "Too long.")
        XCTAssertEqual(CommentRules.failureMessage(for: APIError.httpError(500, "{\"oops\":1}")), LoadFailure.genericMessage)
        XCTAssertEqual(CommentRules.failureMessage(for: URLError(.notConnectedToInternet)), LoadFailure.offlineMessage)
    }

    // MARK: - Loading

    func testLoadRefreshesThePostAndLoadsComments() async {
        let feed = FakeFeed()
        var fresher = Self.post
        fresher.reactionCount = 7
        feed.refreshed = fresher
        feed.storedComments = [Self.comment(1)]
        let model = makeModel(feed)

        await model.load()
        XCTAssertEqual(model.post.reactionCount, 7)
        XCTAssertEqual(changes.last?.reactionCount, 7, "the feed hears about fresher counts")
        XCTAssertEqual(model.comments.value?.map(\.id), [Self.comment(1).id])
        XCTAssertFalse(model.isUnavailable)
    }

    func testLoadOfAGonePostIsUnavailable() async {
        let feed = FakeFeed()
        feed.postError = APIError.httpError(404, "not found")
        let model = makeModel(feed)
        await model.load()
        XCTAssertTrue(model.isUnavailable)
    }

    func testCommentsFailureIsFailedNotEmpty() async {
        let feed = FakeFeed()
        feed.commentsError = URLError(.timedOut)
        let model = makeModel(feed)
        await model.load()
        guard case .failed = model.comments else { return XCTFail("got \(model.comments)") }
    }

    // MARK: - Sending

    func testSendAppendsClearsAndCounts() async {
        let feed = FakeFeed()
        let model = makeModel(feed)
        await model.load()
        model.draft = "  Strong session  "
        XCTAssertTrue(model.canSend)

        await model.send()
        XCTAssertEqual(feed.added, ["Strong session"])
        XCTAssertEqual(model.comments.value?.last?.body, "Strong session")
        XCTAssertEqual(model.draft, "")
        XCTAssertEqual(model.post.commentCount, 2)
        XCTAssertEqual(changes.last?.commentCount, 2)
        XCTAssertNil(model.sendError)
    }

    func testFilteredCommentKeepsTheDraftAndShowsTheReason() async {
        let feed = FakeFeed()
        feed.addError = APIError.httpError(400, "comment contains prohibited content")
        let model = makeModel(feed)
        await model.load()
        model.draft = "objectionable"

        await model.send()
        XCTAssertEqual(model.sendError, "Comment contains prohibited content.")
        XCTAssertEqual(model.draft, "objectionable")
        XCTAssertEqual(model.post.commentCount, 1)
        guard case .empty = model.comments else { return XCTFail("nothing was added, got \(model.comments)") }
    }

    func testBlankOrLongDraftCannotSend() async {
        let feed = FakeFeed()
        let model = makeModel(feed)
        model.draft = "   "
        XCTAssertFalse(model.canSend)
        await model.send()
        XCTAssertTrue(feed.added.isEmpty)

        model.draft = String(repeating: "a", count: CommentRules.maxLength + 3)
        XCTAssertFalse(model.canSend)
        XCTAssertEqual(model.charactersLeft, -3)
        model.draft = String(repeating: "a", count: 10)
        XCTAssertNil(model.charactersLeft)
    }

    // MARK: - Deleting

    func testDeleteRemovesAndCounts() async {
        let feed = FakeFeed()
        feed.storedComments = [Self.comment(1, canDelete: true), Self.comment(2)]
        let model = makeModel(feed)
        await model.load()

        await model.delete(Self.comment(1, canDelete: true))
        XCTAssertEqual(feed.deleted, [Self.comment(1).id])
        XCTAssertEqual(model.comments.value?.map(\.id), [Self.comment(2).id])
        XCTAssertEqual(model.post.commentCount, 0)
    }

    func testDeleteOfAGoneCommentStillRemovesIt() async {
        let feed = FakeFeed()
        feed.storedComments = [Self.comment(1, canDelete: true)]
        feed.deleteError = APIError.httpError(404, "not found")
        let model = makeModel(feed)
        await model.load()
        await model.delete(Self.comment(1, canDelete: true))
        guard case .empty = model.comments else { return XCTFail("got \(model.comments)") }
        XCTAssertNil(model.actionError)
    }

    func testFailedDeleteKeepsTheComment() async {
        let feed = FakeFeed()
        feed.storedComments = [Self.comment(1, canDelete: true)]
        feed.deleteError = URLError(.timedOut)
        let model = makeModel(feed)
        await model.load()
        await model.delete(Self.comment(1, canDelete: true))
        XCTAssertEqual(model.comments.value?.count, 1)
        XCTAssertEqual(model.post.commentCount, 1)
        XCTAssertNotNil(model.actionError)
    }

    // MARK: - Fist bump, report, block

    func testFistBumpRollsBackOnFailure() async {
        let feed = FakeFeed()
        feed.bumpError = URLError(.timedOut)
        let model = makeModel(feed)
        await model.toggleFistBump()
        XCTAssertEqual(model.post, Self.post)
        XCTAssertNotNil(model.actionError)
    }

    func testReportsGoToTheRightPlace() async throws {
        let feed = FakeFeed()
        let social = FakeSocial()
        let model = makeModel(feed, social)
        try await model.reportComment(Self.comment(1), reason: "rude")
        try await model.reportPost(reason: "spam")
        XCTAssertEqual(feed.reported.first?.0, Self.comment(1).id)
        XCTAssertEqual(feed.reported.first?.1, "rude")
        // A post report names the post, not only its author (#3404).
        XCTAssertEqual(feed.reportedPosts.first?.0, Self.post.id)
        XCTAssertEqual(feed.reportedPosts.first?.1, "spam")
        XCTAssertTrue(social.reports.isEmpty)
    }

    func testBlockingACommenterHidesTheirComments() async {
        let feed = FakeFeed()
        let troll = UUID()
        feed.storedComments = [Self.comment(1, by: troll), Self.comment(2), Self.comment(3, by: troll)]
        let social = FakeSocial()
        let model = makeModel(feed, social)
        await model.load()

        let done = await model.block(troll)
        XCTAssertTrue(done)
        XCTAssertEqual(social.blocked, [troll])
        XCTAssertEqual(model.comments.value?.map(\.id), [Self.comment(2).id])
    }

    func testFailedBlockReportsAndKeepsComments() async {
        let feed = FakeFeed()
        feed.storedComments = [Self.comment(1)]
        let social = FakeSocial()
        social.error = URLError(.timedOut)
        let model = makeModel(feed, social)
        await model.load()
        let done = await model.block(Self.comment(1).author.id)
        XCTAssertFalse(done)
        XCTAssertEqual(model.comments.value?.count, 1)
        XCTAssertNotNil(model.actionError)
    }

    // MARK: - UI test stub

    func testStubTurnsDownTheFilteredWordAndCountsComments() async throws {
        let stub = FeedUITestStub()
        let page = try await stub.feed(cursor: nil, limit: 1)
        let first = try XCTUnwrap(page.posts.first)
        do {
            _ = try await stub.addComment(postID: first.id, body: "So OBJECTIONABLE")
            XCTFail("the filtered word should be turned down")
        } catch {
            XCTAssertEqual(CommentRules.failureMessage(for: error), "Comment contains prohibited content.")
        }
        let added = try await stub.addComment(postID: first.id, body: "Nice")
        XCTAssertTrue(added.canDelete)
        let afterAdd = try await stub.post(id: first.id)
        XCTAssertEqual(afterAdd.commentCount, first.commentCount + 1)
        try await stub.deleteComment(added.id)
        let remaining = try await stub.comments(postID: first.id)
        XCTAssertEqual(remaining.count, first.commentCount)
    }
}
