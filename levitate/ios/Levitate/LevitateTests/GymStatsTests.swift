import XCTest
@testable import Levitate

/// A gym's stats: what the API's response becomes, how each row reads, who
/// sees the section, the My Gyms notice and the setting to leave them.
@MainActor
final class GymStatsTests: XCTestCase {
    private let userID = UUID(uuidString: "00000000-0000-0000-0000-0000000000b1")!

    private func decode(_ json: String) throws -> GymStats {
        try JSONDecoder().decode(GymStats.self, from: Data(json.utf8))
    }

    private func response(members: String = #"{"state":"insufficient"}"#,
                          sessions: String = #"{"state":"insufficient"}"#,
                          times: String = #"{"state":"insufficient"}"#,
                          exercises: String = #"{"state":"insufficient"}"#,
                          machines: String = #"{"state":"insufficient"}"#) -> String {
        """
        {"gym_id":"00000000-0000-0000-0000-0000000000a1","minimum_members":5,
         "window":{"weeks":8,"from":"2026-10-26","to":"2026-12-20"},
         "members":\(members),"sessions_per_week":\(sessions),"busiest_times":\(times),
         "top_exercises":\(exercises),"top_machines":\(machines)}
        """
    }

    private var full: String {
        response(members: #"{"state":"ok","count":23}"#,
                 sessions: #"{"state":"ok","value":41.5}"#,
                 times: #"{"state":"ok","day_parts":["evening","morning"]}"#,
                 exercises: #"{"state":"ok","items":[{"id":"e1","name":"Back Squat"},{"id":"e2","name":"Bench Press"}]}"#,
                 machines: #"{"state":"ok","items":[{"id":"m1","name":"Leg Press"}]}"#)
    }

    private func gym(_ status: String?) -> Gym {
        Gym(id: "g", name: "Harbor Strength", address: nil, notes: nil, city: nil, region: nil, country: nil,
            catalogStatus: status, catalogNote: nil, userID: nil, createdAt: "2026-01-01T00:00:00Z", updatedAt: "2026-01-01T00:00:00Z")
    }

    private func makeDefaults() throws -> UserDefaults {
        let suite = "GymStatsTests-\(UUID().uuidString)"
        let defaults = try XCTUnwrap(UserDefaults(suiteName: suite))
        addTeardownBlock { defaults.removePersistentDomain(forName: suite) }
        return defaults
    }

    // MARK: - Decoding

    func testDecodesAFullResponse() throws {
        let stats = try decode(full)
        XCTAssertEqual(stats, GymStats(members: 23, sessionsPerWeek: 41.5, busiestTimes: [.evening, .morning],
                                       topExercises: ["Back Squat", "Bench Press"], topMachines: ["Leg Press"]))
        XCTAssertFalse(stats.isInsufficient)
    }

    func testDecodesEveryFigureInsufficient() throws {
        let stats = try decode(response())
        XCTAssertEqual(stats, GymStats())
        XCTAssertTrue(stats.isInsufficient)
    }

    func testAnUnknownStateIsInsufficient() throws {
        let stats = try decode(response(members: #"{"state":"estimated","count":23}"#, sessions: #"{"state":"ok","value":12}"#))
        XCTAssertNil(stats.members, "the value of a state this version doesn't know isn't shown")
        XCTAssertEqual(stats.sessionsPerWeek, 12)
        XCTAssertFalse(stats.isInsufficient)
    }

    func testAFigureWithNothingToShowIsInsufficient() throws {
        let stats = try decode(response(times: #"{"state":"ok","day_parts":["midnight"]}"#,
                                        exercises: #"{"state":"ok","items":[]}"#))
        XCTAssertTrue(stats.isInsufficient)
        let mixed = try decode(response(times: #"{"state":"ok","day_parts":["midnight","afternoon"]}"#))
        XCTAssertEqual(mixed.busiestTimes, [.afternoon], "an unknown time of day is left out")
    }

    // MARK: - Rows

    func testRowsOfAFullResponse() throws {
        let rows = GymStatsRow.rows(for: try decode(full))
        XCTAssertEqual(rows.map(\.title), ["Members", "Sessions a Week", "Busiest Times", "Top Exercises", "Top Machines"])
        XCTAssertEqual(rows.map(\.lines), [["23"], ["About 42"], ["Evening, then morning"],
                                           ["1. Back Squat", "2. Bench Press"], ["1. Leg Press"]])
        XCTAssertEqual(rows.map(\.accessibilityLabel), [
            "Members: 23",
            "Sessions a week: about 42",
            "Busiest times: evening, then morning",
            "Top exercises: 1, Back Squat; 2, Bench Press",
            "Top machines: 1, Leg Press",
        ])
    }

    func testInsufficientRowsSaySoInWords() {
        let rows = GymStatsRow.rows(for: GymStats(members: 5))
        XCTAssertEqual(rows.map(\.lines), [["5"]] + Array(repeating: ["Not enough activity yet"], count: 4))
        XCTAssertEqual(rows.last?.accessibilityLabel, "Top machines: not enough activity yet")
    }

    func testOneBusiestTime() {
        let row = GymStatsRow.rows(for: GymStats(busiestTimes: [.afternoon]))[2]
        XCTAssertEqual(row.lines, ["Afternoon"])
        XCTAssertEqual(row.accessibilityLabel, "Busiest times: afternoon")
    }

    // MARK: - Where they show

    func testOnlyAnApprovedGymShowsStats() {
        XCTAssertTrue(GymStats.isShown(for: gym("approved"), arguments: []))
        for status in ["private", "pending", "rejected", nil] {
            XCTAssertFalse(GymStats.isShown(for: gym(status), arguments: []), status ?? "no status")
        }
    }

    func testUITestLaunchesLeaveStatsOutExceptUnderTheirStub() {
        XCTAssertFalse(GymStats.isShown(for: gym("approved"), arguments: ["--ui-testing"]))
        XCTAssertFalse(GymStats.isShown(for: gym("approved"), arguments: ["--ui-testing", "--ui-testing-social"]))
        XCTAssertTrue(GymStats.isShown(for: gym("approved"), arguments: ["--ui-testing", "--ui-testing-gym-stats"]))
    }

    // MARK: - The notice

    func testNoticeShowsOncePerUserWithAnApprovedGym() throws {
        let defaults = try makeDefaults()
        let gyms = [gym("private"), gym("approved")]
        XCTAssertFalse(GymStatsNotice.shouldShow(gyms: [], userID: userID, in: defaults, arguments: []))
        XCTAssertFalse(GymStatsNotice.shouldShow(gyms: [gym("private")], userID: userID, in: defaults, arguments: []))
        XCTAssertFalse(GymStatsNotice.shouldShow(gyms: gyms, userID: userID, in: defaults, arguments: ["--ui-testing"]))
        XCTAssertTrue(GymStatsNotice.shouldShow(gyms: gyms, userID: userID, in: defaults, arguments: []))

        GymStatsNotice.markSeen(for: userID, in: defaults)
        XCTAssertFalse(GymStatsNotice.shouldShow(gyms: gyms, userID: userID, in: defaults, arguments: []))
        XCTAssertTrue(GymStatsNotice.shouldShow(gyms: gyms, userID: UUID(), in: defaults, arguments: []), "another user on this device")
    }

    // MARK: - The stub

    func testStubServesTheModeAskedFor() throws {
        func stub(_ mode: String?) throws -> GymStatsUITestStub {
            GymStatsUITestStub(environment: mode.map { ["UI_TEST_GYM_STATS": $0] } ?? [:], defaults: try makeDefaults())
        }
        let full = try stub(nil).fetchStats()
        XCTAssertFalse(GymStatsRow.rows(for: full).contains { $0.value == .insufficient })
        XCTAssertEqual(GymStatsRow.rows(for: try stub("partial").fetchStats()).map { $0.value == .insufficient },
                       [false, false, true, true, true])
        XCTAssertTrue(try stub("none").fetchStats().isInsufficient)

        let failing = try stub("failure")
        XCTAssertThrowsError(try failing.fetchStats())
        XCTAssertEqual(try failing.fetchStats(), full)
    }

    // MARK: - The setting

    private func profile(_ field: String = "") throws -> UserProfile {
        let json = #"""
        {"id":"00000000-0000-0000-0000-0000000000b1","name":"Bea","email":"bea@example.com","role":"user",
         "handle":"bea","created_at":"2026-01-01T00:00:00Z"\#(field)}
        """#
        return try JSONDecoder().decode(UserProfile.self, from: Data(json.utf8))
    }

    func testTheSwitchStartsOnForAProfileWithoutTheField() throws {
        let model = EditPublicProfileModel(profile: try profile())
        XCTAssertTrue(model.includeInGymStats)
        XCTAssertTrue(model.update.isEmpty)
    }

    func testTurningTheSwitchOffSendsOnlyThat() throws {
        let model = EditPublicProfileModel(profile: try profile())
        model.includeInGymStats = false
        XCTAssertTrue(model.canSave)
        let body = try JSONSerialization.jsonObject(with: JSONEncoder().encode(model.update)) as? [String: Any]
        XCTAssertEqual(body?.count, 1)
        XCTAssertEqual(body?["include_in_gym_stats"] as? Bool, false)
    }

    /// Leaving gym stats doesn't take a public handle.
    func testTheSwitchCanBeTurnedOffWithoutAHandle() throws {
        var profile = try self.profile()
        profile.handle = nil
        let model = EditPublicProfileModel(profile: profile)
        model.includeInGymStats = false
        XCTAssertTrue(model.canSave)
        XCTAssertNil(model.formMessage)
        XCTAssertEqual(model.update, PublicProfileUpdate(includeInGymStats: false))

        model.handle = "a!"
        XCTAssertFalse(model.canSave, "a handle typed in still has to be a valid one")
    }

    func testTheSwitchFollowsTheSavedProfile() throws {
        let model = EditPublicProfileModel(profile: try profile(#","include_in_gym_stats":false"#))
        XCTAssertFalse(model.includeInGymStats)
        XCTAssertTrue(model.update.isEmpty)
        model.includeInGymStats = true
        XCTAssertEqual(model.update, PublicProfileUpdate(includeInGymStats: true))
    }
}
