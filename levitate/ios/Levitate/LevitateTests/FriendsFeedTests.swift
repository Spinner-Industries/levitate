import AuthKit
import XCTest
@testable import Levitate

/// The Friends feed (ADR 060, #2556): decoding a feed page, the post cell's
/// text, paging, and fist bumps with their rollback.
@MainActor
final class FriendsFeedTests: XCTestCase {

    private static func post(_ n: Int, reactions: Int = 0, reacted: Bool = false) -> ActivityPost {
        ActivityPost(
            id: UUID(uuidString: String(format: "00000000-0000-0000-0000-%012d", n))!,
            workoutLogID: UUID(uuidString: String(format: "00000000-0000-0000-0001-%012d", n))!,
            caption: nil,
            createdAt: "2026-11-15T12:00:00Z",
            author: PostAuthor(id: UUID(uuidString: String(format: "00000000-0000-0000-0002-%012d", n))!,
                               handle: "user\(n)", displayName: "User \(n)", avatarUpdatedAt: nil),
            summary: PostSummary(workoutName: "Workout \(n)", durationSeconds: 1800, setCount: 10,
                                 volumeLb: 1000, volumeKg: 453.6, records: [], muscleGroups: [], muscleRegions: []),
            reactionCount: reactions,
            commentCount: 0,
            viewerReaction: reacted ? ActivityPost.fistBump : nil
        )
    }

    @MainActor
    private final class FakeSource: FeedSource {
        var pages: [String?: PostPage] = [:]
        var feedCalls: [(cursor: String?, limit: Int)] = []
        var error: Error?
        var bumped: [UUID] = []
        var removed: [UUID] = []
        /// What the API says the post looks like after a fist bump.
        var bumpResult: ((UUID) -> ActivityPost)?

        func feed(cursor: String?, limit: Int) async throws -> PostPage {
            feedCalls.append((cursor, limit))
            if let error { throw error }
            return pages[cursor] ?? PostPage(posts: [], nextCursor: nil)
        }

        func fistBump(_ postID: UUID) async throws -> ActivityPost {
            bumped.append(postID)
            if let error { throw error }
            return bumpResult!(postID)
        }

        func removeFistBump(_ postID: UUID) async throws {
            removed.append(postID)
            if let error { throw error }
        }

        // The detail screen's calls; PostDetailTests covers them.
        func post(id: UUID) async throws -> ActivityPost { throw APIError.httpError(404, "not found") }
        func comments(postID: UUID) async throws -> [PostComment] { [] }
        func addComment(postID: UUID, body: String) async throws -> PostComment { throw APIError.httpError(500, "") }
        func deleteComment(_ id: UUID) async throws {}
        func reportComment(_ comment: PostComment, reason: String) async throws {}
        func reportPost(_ post: ActivityPost, reason: String) async throws {}
    }

    // MARK: - Decoding

    func testDecodesAFeedPage() throws {
        let json = #"""
        {"posts":[{"id":"00000000-0000-0000-0000-000000000001","workout_log_id":"00000000-0000-0000-0000-000000000002",
          "caption":"Heavy day","created_at":"2026-11-15T12:00:00.123456Z",
          "author":{"id":"00000000-0000-0000-0000-000000000003","handle":"pat","display_name":"Pat","avatar_updated_at":null},
          "summary":{"workout_name":"Push Day","date":"2026-11-15T11:00:00Z","duration_seconds":3900,"set_count":18,
            "volume_lb":12450.5,"volume_kg":5647.2,
            "records":[{"history_key":"name:bench","movement_name":"Bench","kind":"weight","value":102.5,"unit":"kg"}],
            "muscle_groups":["Chest"],"muscle_regions":["chest"]},
          "reaction_count":2,"comment_count":1,"viewer_reaction":"fist_bump"}],
         "next_cursor":"abc"}
        """#
        let page = try JSONDecoder().decode(PostPage.self, from: Data(json.utf8))
        XCTAssertEqual(page.nextCursor, "abc")
        let post = try XCTUnwrap(page.posts.first)
        XCTAssertEqual(post.caption, "Heavy day")
        XCTAssertEqual(post.author.name, "Pat")
        XCTAssertEqual(post.summary.workoutName, "Push Day")
        XCTAssertEqual(post.summary.records.first?.kind, "weight")
        XCTAssertEqual(post.summary.muscleRegions, ["chest"])
        XCTAssertEqual(post.reactionCount, 2)
        XCTAssertTrue(post.hasFistBumped)
    }

    func testDecodesASummaryWithoutMuscleRegions() throws {
        let json = #"{"workout_name":"Legs","duration_seconds":60,"set_count":1,"volume_lb":0,"volume_kg":0,"records":[],"muscle_groups":["Thighs"]}"#
        let summary = try JSONDecoder().decode(PostSummary.self, from: Data(json.utf8))
        XCTAssertEqual(summary.muscleGroups, ["Thighs"])
        XCTAssertEqual(summary.muscleRegions, [])
    }

    func testAuthorNameFallsBackToTheHandle() {
        XCTAssertEqual(PostAuthor(id: UUID(), handle: "pat", displayName: nil, avatarUpdatedAt: nil).name, "@pat")
        XCTAssertEqual(PostAuthor(id: UUID(), handle: nil, displayName: nil, avatarUpdatedAt: nil).name, "Someone")
    }

    // MARK: - Formatting

    func testTimeText() {
        let now = ServerDate.parse("2026-11-15T12:00:00Z")!
        XCTAssertEqual(PostFormat.timeText("2026-11-15T11:59:30Z", now: now), "now")
        XCTAssertEqual(PostFormat.timeText("2026-11-15T11:55:00Z", now: now), "5m")
        XCTAssertEqual(PostFormat.timeText("2026-11-15T09:00:00.5Z", now: now), "2h")
        XCTAssertEqual(PostFormat.timeText("2026-11-13T12:00:00Z", now: now), "2d")
        XCTAssertEqual(PostFormat.timeText("2026-11-01T12:00:00Z", now: now),
                       RecordsAndBadgesModel.dateText(ServerDate.parse("2026-11-01T12:00:00Z")!, now: now))
        XCTAssertEqual(PostFormat.timeText("not a date", now: now), "")
    }

    func testDurationText() {
        XCTAssertEqual(PostFormat.durationText(45 * 60 + 30), "45 min")
        XCTAssertEqual(PostFormat.durationText(65 * 60), "1 h 5 min")
        XCTAssertEqual(PostFormat.durationText(120 * 60), "2 h")
        XCTAssertEqual(PostFormat.durationText(-5), "0 min")
    }

    func testVolumeTextUsesTheDisplayUnit() {
        let summary = Self.post(1).summary
        XCTAssertEqual(PostFormat.volumeText(summary, weightUnit: "lb"), "1,000 lb")
        XCTAssertEqual(PostFormat.volumeText(summary, weightUnit: "kg"), "454 kg")
    }

    func testRecordTitlesAndValues() {
        let weight = PostRecord(historyKey: "k", movementName: "Bench", kind: "weight", value: 100, unit: "kg")
        XCTAssertEqual(PostFormat.recordTitle("weight"), "Max weight")
        XCTAssertEqual(PostFormat.recordTitle("e1rm"), "Est. 1RM")
        XCTAssertEqual(PostFormat.recordTitle("unknown"), "Record")
        XCTAssertEqual(PostFormat.recordValue(weight, weightUnit: "kg"), "100 kg")
        let duration = PostRecord(historyKey: "k", movementName: "Plank", kind: "duration", value: 90, unit: "s")
        XCTAssertEqual(PostFormat.recordValue(duration, weightUnit: "kg"), "1:30")
    }

    // MARK: - Fist bump state

    func testSettingFistBumpMovesTheCountOnce() {
        let post = Self.post(1, reactions: 2)
        let bumped = post.settingFistBump(true)
        XCTAssertTrue(bumped.hasFistBumped)
        XCTAssertEqual(bumped.reactionCount, 3)
        XCTAssertEqual(bumped.settingFistBump(true), bumped, "bumping twice counts once")
        let removed = bumped.settingFistBump(false)
        XCTAssertFalse(removed.hasFistBumped)
        XCTAssertEqual(removed.reactionCount, 2)
    }

    // MARK: - Model

    func testRefreshLoadsTheFirstPageOrEmpty() async {
        let source = FakeSource()
        let model = FriendsFeedModel(source: source)
        await model.refresh()
        guard case .empty = model.state else { return XCTFail("an empty feed is .empty, got \(model.state)") }
        XCTAssertEqual(source.feedCalls.first?.limit, FriendsFeedModel.pageSize)

        source.pages[nil] = PostPage(posts: [Self.post(1)], nextCursor: nil)
        await model.refresh()
        XCTAssertEqual(model.state.value?.map(\.id), [Self.post(1).id])
        XCTAssertFalse(model.hasMore)
    }

    func testRefreshFailureIsFailedNotEmpty() async {
        let source = FakeSource()
        source.error = URLError(.notConnectedToInternet)
        let model = FriendsFeedModel(source: source)
        await model.refresh()
        guard case .failed = model.state else { return XCTFail("a failed load is .failed, got \(model.state)") }
    }

    func testLoadMoreFollowsTheCursorAndSkipsRepeats() async {
        let source = FakeSource()
        source.pages[nil] = PostPage(posts: [Self.post(1), Self.post(2)], nextCursor: "c1")
        source.pages["c1"] = PostPage(posts: [Self.post(2), Self.post(3)], nextCursor: nil)
        let model = FriendsFeedModel(source: source)
        await model.refresh()
        XCTAssertTrue(model.hasMore)

        await model.loadMore()
        XCTAssertEqual(source.feedCalls.last?.cursor, "c1")
        XCTAssertEqual(model.state.value?.map(\.id), [1, 2, 3].map { Self.post($0).id })
        XCTAssertFalse(model.hasMore)

        await model.loadMore()
        XCTAssertEqual(source.feedCalls.count, 2, "no request once there is no cursor")
    }

    func testLoadMoreFailureKeepsTheCursor() async {
        let source = FakeSource()
        source.pages[nil] = PostPage(posts: [Self.post(1)], nextCursor: "c1")
        let model = FriendsFeedModel(source: source)
        await model.refresh()
        source.error = URLError(.timedOut)
        await model.loadMore()
        XCTAssertEqual(model.nextCursor, "c1")
        XCTAssertEqual(model.state.value?.count, 1)
    }

    func testToggleFistBumpAddsThenRemoves() async {
        let source = FakeSource()
        let original = Self.post(1, reactions: 1)
        source.pages[nil] = PostPage(posts: [original], nextCursor: nil)
        // The server counts someone else's bump too.
        source.bumpResult = { _ in var p = original.settingFistBump(true); p.reactionCount = 3; return p }
        let model = FriendsFeedModel(source: source)
        await model.refresh()

        await model.toggleFistBump(original)
        XCTAssertEqual(source.bumped, [original.id])
        XCTAssertEqual(model.state.value?.first?.reactionCount, 3, "the server's count wins")
        XCTAssertEqual(model.state.value?.first?.hasFistBumped, true)

        await model.toggleFistBump(model.state.value!.first!)
        XCTAssertEqual(source.removed, [original.id])
        XCTAssertEqual(model.state.value?.first?.reactionCount, 2)
        XCTAssertEqual(model.state.value?.first?.hasFistBumped, false)
    }

    func testToggleFistBumpRollsBackOnFailure() async {
        let source = FakeSource()
        let original = Self.post(1, reactions: 4)
        source.pages[nil] = PostPage(posts: [original], nextCursor: nil)
        let model = FriendsFeedModel(source: source)
        await model.refresh()
        source.error = APIError.httpError(500, "boom")

        await model.toggleFistBump(original)
        XCTAssertEqual(model.state.value?.first, original)
        XCTAssertNotNil(model.actionError)
    }

    // MARK: - Home card

    func testHomeCardTakesTheThreeNewestOrNothing() async {
        let source = FakeSource()
        source.pages[nil] = PostPage(posts: (1...3).map { Self.post($0) }, nextCursor: "c")
        let posts = await HomeFriendsSection.load(from: source)
        XCTAssertEqual(posts.count, 3)
        XCTAssertEqual(source.feedCalls.first?.limit, HomeFriendsSection.limit)

        source.error = URLError(.timedOut)
        let none = await HomeFriendsSection.load(from: source)
        XCTAssertTrue(none.isEmpty)
    }

    func testUpdateAndRemovePostsBy() async {
        let source = FakeSource()
        let blockedAuthor = Self.post(2)
        source.pages[nil] = PostPage(posts: [Self.post(1), blockedAuthor], nextCursor: nil)
        let model = FriendsFeedModel(source: source)
        await model.refresh()

        var commented = Self.post(1)
        commented.commentCount = 5
        model.update(commented)
        XCTAssertEqual(model.state.value?.first?.commentCount, 5)

        model.removePosts(by: blockedAuthor.author.id)
        XCTAssertEqual(model.state.value?.map(\.id), [Self.post(1).id])
        model.removePosts(by: Self.post(1).author.id)
        guard case .empty = model.state else { return XCTFail("removing the last post shows the empty state") }
    }

    // MARK: - Navigation

    func testShowFriendsFeedOpensProgressOnFriends() {
        let navigation = AppNavigation()
        navigation.showFriendsFeed()
        XCTAssertEqual(navigation.selectedTab, .progress)
        XCTAssertEqual(navigation.progressSegment, .friends)
    }

    func testStubPagesByOffset() async throws {
        let stub = FeedUITestStub()
        let first = try await stub.feed(cursor: nil, limit: 2)
        XCTAssertEqual(first.posts.count, 2)
        XCTAssertEqual(first.nextCursor, "2")
        let rest = try await stub.feed(cursor: first.nextCursor, limit: 2)
        XCTAssertEqual(rest.posts.count, 1)
        XCTAssertNil(rest.nextCursor)
    }
}
