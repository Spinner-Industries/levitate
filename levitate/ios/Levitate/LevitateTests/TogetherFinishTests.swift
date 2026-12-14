import XCTest
@testable import Levitate

/// Finishing together (ADR 063, #2678): `trained_with` on posts, the "with"
/// line, the group summary, and the log's session.
final class TogetherFinishTests: XCTestCase {

    private static func postJSON(trainedWith: String?) -> Data {
        let field = trainedWith.map { #","trained_with":\#($0)"# } ?? ""
        return Data("""
        {"id":"00000000-0000-0000-0000-0000000000f1","workout_log_id":"00000000-0000-0000-0000-0000000000e1",
         "caption":null,"private":false,"created_at":"2026-11-19T12:00:00Z",
         "author":{"id":"00000000-0000-0000-0000-000000000002","handle":"persona_basic","display_name":"Bea Basic","avatar_updated_at":null},
         "summary":{"workout_name":"Push Day","date":"2026-11-19T12:00:00Z","duration_seconds":3000,"set_count":12,
                    "volume_lb":8000,"volume_kg":3628.7,"records":[],"muscle_groups":[],"muscle_regions":[]},
         "reaction_count":0,"comment_count":0,"viewer_reaction":null\(field)}
        """.utf8)
    }

    func testTrainedWithDecodes() throws {
        let post = try JSONDecoder().decode(ActivityPost.self, from: Self.postJSON(trainedWith: """
        [{"id":"00000000-0000-0000-0000-000000000003","handle":"persona_pro","display_name":"Pat Pro","avatar_updated_at":null}]
        """))
        XCTAssertEqual(post.partners.map(\.handle), ["persona_pro"])
        XCTAssertEqual(post.partners.first?.id, UUID(uuidString: "00000000-0000-0000-0000-000000000003"))
    }

    func testAPostWithoutTrainedWithHasNoPartners() throws {
        XCTAssertTrue(try JSONDecoder().decode(ActivityPost.self, from: Self.postJSON(trainedWith: nil)).partners.isEmpty,
                      "an older server")
        XCTAssertTrue(try JSONDecoder().decode(ActivityPost.self, from: Self.postJSON(trainedWith: "[]")).partners.isEmpty,
                      "a solo session")
    }

    func testTheWithLineForOneTwoAndFourPartners() {
        XCTAssertNil(TrainedWith.line([]))
        XCTAssertEqual(TrainedWith.line(["@sam"]), "with @sam")
        XCTAssertEqual(TrainedWith.line(["@sam", "@bea"]), "with @sam and @bea")
        XCTAssertEqual(TrainedWith.line(["@sam", "@bea", "@cody"]), "with @sam, @bea and @cody")
        XCTAssertEqual(TrainedWith.line(["@sam", "@bea", "@cody", "@ada"]), "with @sam, @bea and 2 others")
    }

    func testPostsNameByHandle() {
        let id = UUID()
        XCTAssertEqual(TrainedWith.handle(PostAuthor(id: id, handle: "sam", displayName: "Sam Strong", avatarUpdatedAt: nil)), "@sam")
        XCTAssertEqual(TrainedWith.handle(PostAuthor(id: id, handle: nil, displayName: "Sam Strong", avatarUpdatedAt: nil)), "Sam Strong")
    }

    func testTheGroupSummaryDecodesAndReads() throws {
        let summary = try JSONDecoder().decode(TogetherSummary.self, from: Data("""
        {"session_id":"00000000-0000-0000-0000-0000000007a1","workout_name":"Push Day","status":"finished",
         "participants":[
          {"user":{"id":"00000000-0000-0000-0000-000000000002","handle":"persona_basic","display_name":"Bea Basic","avatar_updated_at":null},
           "status":"finished","workout_log_id":"00000000-0000-0000-0000-0000000000e1","duration_seconds":3000,
           "set_count":12,"volume_lb":8000,"volume_kg":3628.7,"pr_count":2},
          {"user":{"id":"00000000-0000-0000-0000-000000000003","handle":"persona_pro","display_name":"Pat Pro","avatar_updated_at":null},
           "status":"joined","workout_log_id":null,"duration_seconds":null,
           "set_count":0,"volume_lb":0,"volume_kg":0,"pr_count":0}]}
        """.utf8))
        let bea = summary.participants[0], pat = summary.participants[1]
        XCTAssertEqual(bea.detail(weightUnit: "lb"), "50 min · 8,000 lb · 12 sets · 2 records")
        XCTAssertEqual(bea.detail(weightUnit: "kg"), "50 min · 3,629 kg · 12 sets · 2 records")
        XCTAssertEqual(pat.detail(weightUnit: "lb"), "Still training")
        XCTAssertTrue(summary.isWaiting, "Pat is still to save a log")
        XCTAssertEqual(summary.partnerNames(excluding: bea.id), ["Pat"], "the share card's first names")
    }

    func testTheSavedLogNamesItsSession() throws {
        let log = try JSONDecoder().decode(WorkoutLog.self, from: Data("""
        {"id":"l1","workout_id":"w","scheduled_workout_id":null,"gym_id":null,"date":"2026-11-19T12:00:00Z",
         "duration_seconds":3000,"session_mode":"appLeads","notes":null,"created_at":"2026-11-19T12:00:00Z",
         "together_session_id":"00000000-0000-0000-0000-0000000007a1"}
        """.utf8))
        XCTAssertEqual(log.togetherSessionID, "00000000-0000-0000-0000-0000000007a1")
    }
}
