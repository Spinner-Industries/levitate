import AuthKit
import XCTest
@testable import Levitate

/// The finish screen's 'Share to Followers' and the Share Workouts by Default
/// setting (ADR 060, #2558).
@MainActor
final class WorkoutShareTests: XCTestCase {

    @MainActor
    private final class FakeShare: WorkoutShareSource {
        var shared: [(logID: String, caption: String?, isPrivate: Bool)] = []
        /// Errors to throw, one per call, before succeeding.
        var errors: [Error] = []

        func share(logID: String, caption: String?, isPrivate: Bool) async throws -> ActivityPost {
            shared.append((logID, caption, isPrivate))
            if !errors.isEmpty { throw errors.removeFirst() }
            return ActivityPost(
                id: UUID(), workoutLogID: UUID(), caption: caption, createdAt: "2026-11-15T12:00:00Z",
                author: PostAuthor(id: UUID(), handle: nil, displayName: nil, avatarUpdatedAt: nil),
                summary: PostSummary(workoutName: "W", durationSeconds: 0, setCount: 0, volumeLb: 0, volumeKg: 0,
                                     records: [], muscleGroups: [], muscleRegions: []),
                reactionCount: 0, commentCount: 0, viewerReaction: nil
            )
        }
    }

    // MARK: - The toggle's default

    func testDefaultAppliesOnce() {
        let model = WorkoutShareModel(source: FakeShare())
        XCTAssertFalse(model.isOn)
        model.applyDefault(true)
        XCTAssertTrue(model.isOn)
        model.isOn = false
        model.applyDefault(true)
        XCTAssertFalse(model.isOn, "a later appearance keeps what the user chose")
    }

    // MARK: - Finishing

    func testOffFinishesWithoutPosting() async {
        let source = FakeShare()
        let model = WorkoutShareModel(source: source)
        let done = await model.finish(logIDs: ["log-1"])
        XCTAssertTrue(done)
        XCTAssertTrue(source.shared.isEmpty)
    }

    func testOnPostsEveryLogWithTheTrimmedCaption() async {
        let source = FakeShare()
        let model = WorkoutShareModel(source: source)
        model.applyDefault(true)
        model.caption = "  Heavy day  "
        let done = await model.finish(logIDs: ["log-1", "log-2"])
        XCTAssertTrue(done)
        XCTAssertEqual(source.shared.map { $0.logID }, ["log-1", "log-2"])
        XCTAssertEqual(source.shared.map { $0.caption }, ["Heavy day", "Heavy day"])
    }

    func testBlankCaptionIsSentAsNone() async {
        let source = FakeShare()
        let model = WorkoutShareModel(source: source)
        model.isOn = true
        model.caption = "   "
        _ = await model.finish(logIDs: ["log-1"])
        XCTAssertEqual(source.shared.count, 1)
        XCTAssertNil(source.shared[0].caption)
    }

    func testFailureStaysWithTheReasonAndRetryPostsWhatsLeft() async {
        let source = FakeShare()
        source.errors = [URLError(.notConnectedToInternet)]
        let model = WorkoutShareModel(source: source)
        model.isOn = true

        var done = await model.finish(logIDs: ["log-1", "log-2"])
        XCTAssertFalse(done, "the screen stays so the user can try again")
        XCTAssertEqual(model.failure, "Couldn't share: \(LoadFailure.offlineMessage)")
        XCTAssertFalse(model.isPosting)

        done = await model.finish(logIDs: ["log-1", "log-2"])
        XCTAssertTrue(done)
        XCTAssertNil(model.failure)
        XCTAssertEqual(source.shared.map { $0.logID }, ["log-1", "log-1", "log-2"])
    }

    func testAPostedLogIsNotPostedAgain() async {
        let source = FakeShare()
        source.errors = []
        let model = WorkoutShareModel(source: source)
        model.isOn = true
        // log-1 goes through, log-2 fails; trying again posts only log-2.
        _ = await model.finish(logIDs: ["log-1"])
        source.errors = [URLError(.timedOut)]
        let first = await model.finish(logIDs: ["log-1", "log-2"])
        XCTAssertFalse(first)
        let second = await model.finish(logIDs: ["log-1", "log-2"])
        XCTAssertTrue(second)
        XCTAssertEqual(source.shared.map { $0.logID }, ["log-1", "log-2", "log-2"])
    }

    func testFilteredCaptionShowsTheAPIReason() async {
        let source = FakeShare()
        source.errors = [APIError.httpError(422, "text contains prohibited content")]
        let model = WorkoutShareModel(source: source)
        model.isOn = true
        model.caption = "objectionable"
        let done = await model.finish(logIDs: ["log-1"])
        XCTAssertFalse(done)
        XCTAssertEqual(model.failure, "Couldn't share: Text contains prohibited content.")
    }

    func testOverlongCaptionIsCaughtBeforeARoundTrip() async {
        let source = FakeShare()
        let model = WorkoutShareModel(source: source)
        model.isOn = true
        model.caption = String(repeating: "a", count: WorkoutShareModel.captionMaxLength + 1)
        XCTAssertTrue(model.captionTooLong)
        let done = await model.finish(logIDs: ["log-1"])
        XCTAssertFalse(done)
        XCTAssertTrue(source.shared.isEmpty)
        XCTAssertNotNil(model.failure)
    }

    func testNoLogsFinishesEvenWhenOn() async {
        let model = WorkoutShareModel(source: FakeShare())
        model.isOn = true
        let done = await model.finish(logIDs: [])
        XCTAssertTrue(done)
    }

    // MARK: - The setting

    func testProfileDecodesTheShareDefault() throws {
        let json = #"""
        {"id":"00000000-0000-0000-0000-000000000001","name":"A","email":"a@example.com","role":"user",
         "created_at":"2026-01-01T00:00:00Z","share_workouts_by_default":true}
        """#
        let profile = try JSONDecoder().decode(UserProfile.self, from: Data(json.utf8))
        XCTAssertEqual(profile.shareWorkoutsByDefault, true)

        let older = #"{"id":"00000000-0000-0000-0000-000000000001","name":"A","email":"a@example.com","role":"user","created_at":"2026-01-01T00:00:00Z"}"#
        XCTAssertNil(try JSONDecoder().decode(UserProfile.self, from: Data(older.utf8)).shareWorkoutsByDefault)
    }

    func testEditFormSendsTheShareDefaultOnlyWhenChanged() throws {
        var profile = SocialUITestStub.shared.signedInProfile
        profile.handle = "bea"
        let model = EditPublicProfileModel(profile: profile, source: SocialUITestStub.shared)
        XCTAssertFalse(model.shareWorkoutsByDefault, "off unless the profile says otherwise")
        XCTAssertNil(model.update.shareWorkoutsByDefault)

        model.shareWorkoutsByDefault = true
        XCTAssertEqual(model.update.shareWorkoutsByDefault, true)
        let body = try JSONSerialization.jsonObject(with: JSONEncoder().encode(model.update)) as? [String: Any]
        XCTAssertEqual(body?["share_workouts_by_default"] as? Bool, true)
    }

    // MARK: - UI test stub

    func testStubPostsALogOnceAndTheFeedShowsIt() async throws {
        let stub = FeedUITestStub()
        let post = try await stub.share(logID: FeedUITestStub.finishLogID, caption: "Done!", isPrivate: false)
        let again = try await stub.share(logID: FeedUITestStub.finishLogID, caption: "Again", isPrivate: false)
        XCTAssertEqual(again.id, post.id)
        let page = try await stub.feed(cursor: nil, limit: 1)
        XCTAssertEqual(page.posts.first?.id, post.id)
        XCTAssertEqual(page.posts.first?.caption, "Done!")
    }
}
