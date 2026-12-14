import AuthKit
import XCTest
@testable import Levitate

/// The share card's link (ADR 060, #2568): building and reading `/w/<id>`
/// links, the post Share makes behind the link, opening a linked post, and
/// the Public Share Cards setting.
@MainActor
final class PostLinkTests: XCTestCase {

    private static let postID = UUID(uuidString: "20600000-0000-0000-0003-000000000003")!

    private static let samplePost = ActivityPost(
        id: postID, workoutLogID: UUID(uuidString: "20600000-0000-0000-0001-000000000003")!, caption: nil,
        createdAt: "2026-11-15T12:00:00Z",
        author: PostAuthor(id: UUID(), handle: "persona_pro", displayName: "Pat Pro", avatarUpdatedAt: nil),
        summary: PostSummary(workoutName: "Push Day", durationSeconds: 2700, setCount: 10, volumeLb: 2250,
                             volumeKg: 1020.6, records: [], muscleGroups: [], muscleRegions: []),
        reactionCount: 0, commentCount: 0, viewerReaction: nil
    )

    private static let summary = PublicPostSummary(
        id: postID, handle: "persona_pro", displayName: "Pat Pro", workoutName: "Free Form",
        date: "2026-11-15T18:30:00Z", durationSeconds: 2700, volumeLb: 2250, volumeKg: 1020.6
    )

    @MainActor
    private final class FakeShare: WorkoutShareSource {
        var shared: [(logID: String, caption: String?, isPrivate: Bool)] = []
        var error: Error?

        func share(logID: String, caption: String?, isPrivate: Bool) async throws -> ActivityPost {
            shared.append((logID, caption, isPrivate))
            if let error { throw error }
            return PostLinkTests.samplePost
        }
    }

    @MainActor
    private final class FakeFeed: FeedSource {
        var result: Result<ActivityPost, Error> = .failure(APIError.httpError(404, "not found"))

        func post(id: UUID) async throws -> ActivityPost { try result.get() }
        func feed(cursor: String?, limit: Int) async throws -> PostPage { PostPage(posts: [], nextCursor: nil) }
        func fistBump(_ postID: UUID) async throws -> ActivityPost { try result.get() }
        func removeFistBump(_ postID: UUID) async throws {}
        func comments(postID: UUID) async throws -> [PostComment] { [] }
        func addComment(postID: UUID, body: String) async throws -> PostComment { throw APIError.httpError(404, "") }
        func deleteComment(_ id: UUID) async throws {}
        func reportComment(_ comment: PostComment, reason: String) async throws {}
        func reportPost(_ post: ActivityPost, reason: String) async throws {}
    }

    // MARK: - Links

    private static let hosts: Set<String> = ["levitate.example", "staging.levitate.example"]

    func testALinkOnAnyListedHostOpens() {
        // #3379: links shared on a deployment's previous hosts still open the
        // app, so every host the build lists is read back.
        for host in WebHost.linkHosts {
            XCTAssertEqual(PostLink.postID(from: PostLink.url(for: Self.postID, host: host)), Self.postID, host)
        }
    }

    func testLinkUsesTheBuildsHost() {
        XCTAssertEqual(PostLink.url(for: Self.postID, host: "levitate.example").absoluteString,
                       "https://levitate.example/w/20600000-0000-0000-0003-000000000003")
        XCTAssertEqual(PostLink.url(for: Self.postID).host, WebHost.current)
    }

    func testPostIDIsReadFromShareCardLinksOnly() {
        for raw in ["https://levitate.example/w/20600000-0000-0000-0003-000000000003",
                    "https://STAGING.levitate.example/w/20600000-0000-0000-0003-000000000003"] {
            XCTAssertEqual(PostLink.postID(from: URL(string: raw)!, hosts: Self.hosts), Self.postID, raw)
        }
        for raw in ["https://levitate.example/i/ABCD2345",
                    "https://levitate.example/w/not-a-post",
                    "https://example.com/w/20600000-0000-0000-0003-000000000003",
                    "http://levitate.example/w/20600000-0000-0000-0003-000000000003",
                    "https://levitate.example/w/20600000-0000-0000-0003-000000000003/extra"] {
            XCTAssertNil(PostLink.postID(from: URL(string: raw)!, hosts: Self.hosts), raw)
        }
    }

    func testCaptureKeepsAPostLinkAndIgnoresInvites() {
        let model = PostLinkModel()
        model.capture(WebHost.url("/i/ABCD2345"))
        XCTAssertNil(model.pending)
        model.capture(PostLink.url(for: Self.postID))
        XCTAssertEqual(model.pending, LinkedPost(id: Self.postID))
    }

    // MARK: - The post behind the link

    func testLinkWithSharingOffMakesAPrivatePostWithoutTheCaption() async {
        let source = FakeShare()
        let model = WorkoutShareModel(source: source)
        model.caption = "Not for followers"

        let post = await model.linkPost(logID: "log-1")

        XCTAssertEqual(post?.id, Self.postID)
        XCTAssertEqual(source.shared.count, 1)
        XCTAssertEqual(source.shared.first?.isPrivate, true)
        XCTAssertNil(source.shared.first?.caption)

        let done = await model.finish(logIDs: ["log-1"])
        XCTAssertTrue(done)
        XCTAssertEqual(source.shared.count, 1, "Done with sharing off posts nothing more")
    }

    func testLinkWithSharingOnPostsToFollowersOnce() async {
        let source = FakeShare()
        let model = WorkoutShareModel(source: source)
        model.applyDefault(true)
        model.caption = "  Heavy day "

        _ = await model.linkPost(logID: "log-1")
        XCTAssertEqual(source.shared.first?.isPrivate, false)
        XCTAssertEqual(source.shared.first?.caption, "Heavy day")

        let done = await model.finish(logIDs: ["log-1"])
        XCTAssertTrue(done)
        XCTAssertEqual(source.shared.count, 1, "Done doesn't post the log again")
    }

    func testPrivateLinkThenSharingOnPublishesAtDone() async {
        let source = FakeShare()
        let model = WorkoutShareModel(source: source)
        _ = await model.linkPost(logID: "log-1")
        model.isOn = true

        _ = await model.finish(logIDs: ["log-1"])

        XCTAssertEqual(source.shared.map { $0.isPrivate }, [true, false])
    }

    func testLinkFailureSaysWhyAndAnswersNil() async {
        let source = FakeShare()
        source.error = APIError.httpError(500, "")
        let model = WorkoutShareModel(source: source)

        let post = await model.linkPost(logID: "log-1")

        XCTAssertNil(post)
        XCTAssertTrue(model.failure?.hasPrefix("Couldn't add the link: ") == true, model.failure ?? "")
    }

    func testLinkWithSharingOnAndALongCaptionPostsNothing() async {
        let source = FakeShare()
        let model = WorkoutShareModel(source: source)
        model.applyDefault(true)
        model.caption = String(repeating: "a", count: WorkoutShareModel.captionMaxLength + 1)

        let post = await model.linkPost(logID: "log-1")

        XCTAssertNil(post)
        XCTAssertTrue(source.shared.isEmpty)
        XCTAssertNotNil(model.failure)
    }

    func testShareSheetGetsTheImageAndTheLink() {
        let image = UIImage()
        let link = PostLink.url(for: Self.postID)
        let items = ShareSheetItems(image: image, link: link).activityItems
        XCTAssertEqual(items.count, 2)
        XCTAssertTrue(items.first is UIImage)
        XCTAssertEqual(items.last as? URL, link)
        XCTAssertEqual(ShareSheetItems(image: image, link: nil).activityItems.count, 1)
    }

    func testStubKeepsAPrivatePostOutOfTheFeedUntilItIsShared() async throws {
        let stub = FeedUITestStub()
        let before = try await stub.feed(cursor: nil, limit: 50).posts.count
        let link = try await stub.share(logID: FeedUITestStub.finishLogID, caption: nil, isPrivate: true)
        let hidden = try await stub.feed(cursor: nil, limit: 50).posts
        XCTAssertEqual(hidden.count, before)
        XCTAssertFalse(hidden.contains { $0.id == link.id })

        let published = try await stub.share(logID: FeedUITestStub.finishLogID, caption: "Done!", isPrivate: false)
        XCTAssertEqual(published.id, link.id)
        let feed = try await stub.feed(cursor: nil, limit: 50).posts
        XCTAssertEqual(feed.first?.id, link.id)
        XCTAssertEqual(feed.first?.caption, "Done!")
    }

    // MARK: - Opening a linked post

    func testLinkedPostOpensThePostWhenTheUserMaySeeIt() async {
        let feed = FakeFeed()
        feed.result = .success(Self.samplePost)
        let model = LinkedPostModel(postID: Self.postID, canOpenPosts: true, source: feed) { _ in Self.summary }
        await model.load()
        XCTAssertEqual(model.state, .post(Self.samplePost))
    }

    func testLinkedPostFallsBackToThePublicSummary() async {
        let model = LinkedPostModel(postID: Self.postID, canOpenPosts: true, source: FakeFeed()) { _ in Self.summary }
        await model.load()
        XCTAssertEqual(model.state, .summary(Self.summary))
    }

    func testLinkedPostWithoutSocialShowsTheSummaryOnly() async {
        let feed = FakeFeed()
        feed.result = .success(Self.samplePost)
        let model = LinkedPostModel(postID: Self.postID, canOpenPosts: false, source: feed) { _ in Self.summary }
        await model.load()
        XCTAssertEqual(model.state, .summary(Self.summary))
    }

    func testLinkedPostIsUnavailableWhenNeitherAnswers() async {
        let model = LinkedPostModel(postID: Self.postID, canOpenPosts: true, source: FakeFeed()) { _ in
            throw APIError.httpError(404, "not found")
        }
        await model.load()
        XCTAssertEqual(model.state, .unavailable)
    }

    func testLinkedPostFailsOnAnotherError() async {
        let feed = FakeFeed()
        feed.result = .failure(URLError(.notConnectedToInternet))
        let model = LinkedPostModel(postID: Self.postID, canOpenPosts: true, source: feed) { _ in Self.summary }
        await model.load()
        XCTAssertEqual(model.state, .failed)
    }

    // MARK: - Public summary

    func testPublicSummaryDecodesAndFormats() throws {
        let json = Data("""
        {"id":"20600000-0000-0000-0003-000000000003","handle":"persona_pro","display_name":null,
         "workout_name":"Free Form","date":"2026-11-15T18:30:00Z","duration_seconds":3900,
         "volume_lb":2250,"volume_kg":1020.6}
        """.utf8)
        let summary = try JSONDecoder().decode(PublicPostSummary.self, from: json)
        XCTAssertEqual(summary.name, "@persona_pro")
        XCTAssertEqual(summary.durationText, "1 h 5 min")
        XCTAssertEqual(summary.volumeText(unit: "lb"), "2,250 lb")
        XCTAssertEqual(summary.volumeText(unit: "kg"), "1,021 kg")
        XCTAssertNotNil(summary.dateText)
        XCTAssertEqual(Self.summary.durationText, "45 min")
    }

    // MARK: - Public Share Cards

    func testPublicCardsToggleIsSentWhenChanged() throws {
        var profile = SocialUITestStub.shared.signedInProfile
        profile.handle = "bea"
        profile.publicCards = nil
        let model = EditPublicProfileModel(profile: profile, source: SocialUITestStub.shared)
        XCTAssertFalse(model.publicCards, "off unless the profile says otherwise")
        XCTAssertNil(model.update.publicCards)

        model.publicCards = true
        let body = try JSONSerialization.jsonObject(with: JSONEncoder().encode(model.update)) as? [String: Any]
        XCTAssertEqual(body?["public_cards"] as? Bool, true)
    }

    func testProfileDecodesPublicCards() throws {
        let json = Data("""
        {"id":"00000000-0000-0000-0000-000000000003","name":"Pat","email":"pat@example.com","role":"user",
         "created_at":"2026-01-01T00:00:00Z","public_cards":true}
        """.utf8)
        XCTAssertEqual(try JSONDecoder().decode(UserProfile.self, from: json).publicCards, true)
    }
}
