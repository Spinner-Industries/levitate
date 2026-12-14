import AuthKit
import XCTest
@testable import Levitate

/// The 'This Week' board card (ADR 060, #2574): decoding `GET /board/weekly`,
/// a row's text, loading in the device's time zone, joining, and the
/// `board_opt_in` setting.
@MainActor
final class WeeklyBoardTests: XCTestCase {

    private static let userID = UUID(uuidString: "00000000-0000-0000-0000-000000000001")!

    private static func entry(_ sessions: Int, name: String? = "Pat", handle: String? = "pat", streak: Int = 3) -> BoardEntry {
        BoardEntry(userID: userID, handle: handle, displayName: name, avatarUpdatedAt: nil,
                   sessions: sessions, volumeLb: 12_450.4, volumeKg: 5647.2, streakWeeks: streak)
    }

    @MainActor
    private final class FakeBoard: BoardSource {
        var board = WeeklyBoard(weekStart: "2026-11-16", tz: "UTC", optedIn: false, entries: [])
        var error: Error?
        var timeZones: [String] = []

        func weeklyBoard(timeZone: String) async throws -> WeeklyBoard {
            timeZones.append(timeZone)
            if let error { throw error }
            return board
        }
    }

    @MainActor
    private final class FakeProfiles: PublicProfileSource {
        var updates: [PublicProfileUpdate] = []
        var error: Error?
        var onUpdate: (() -> Void)?
        var profile = UserProfile(id: WeeklyBoardTests.userID, name: "Pat", email: "pat@example.com", role: .user,
                                  createdAt: "2026-01-01T00:00:00Z", termsAcceptedAt: nil, suspendedAt: nil,
                                  suspensionReason: nil)

        func update(_ update: PublicProfileUpdate) async throws -> UserProfile {
            updates.append(update)
            if let error { throw error }
            if let board = update.boardOptIn { profile.boardOptIn = board }
            onUpdate?()
            return profile
        }

        func uploadAvatar(jpeg: Data) async throws {}
        func deleteAvatar() async throws {}
        func fetchOwnProfile() async throws -> UserProfile { profile }
        func isHandleAvailable(_ handle: String, ownID: UUID) async throws -> Bool { true }
        func avatar(userID: UUID) async throws -> Data { Data() }
    }

    // MARK: - Decoding and text

    func testDecodesTheBoard() throws {
        let json = #"""
        {"week_start":"2026-11-16","tz":"America/Los_Angeles","opted_in":true,
         "entries":[{"user_id":"00000000-0000-0000-0000-000000000003","handle":"persona_pro","display_name":"Pat Pro",
           "avatar_updated_at":"2026-01-01T00:00:00Z","sessions":4,"volume_lb":12450.5,"volume_kg":5647.2,"streak_weeks":6},
          {"user_id":"00000000-0000-0000-0000-000000000002","handle":"persona_basic","display_name":null,
           "avatar_updated_at":null,"sessions":3,"volume_lb":9800,"volume_kg":4445.2,"streak_weeks":0}]}
        """#
        let board = try JSONDecoder().decode(WeeklyBoard.self, from: Data(json.utf8))
        XCTAssertEqual(board.weekStart, "2026-11-16")
        XCTAssertEqual(board.tz, "America/Los_Angeles")
        XCTAssertTrue(board.optedIn)
        XCTAssertEqual(board.entries.map(\.name), ["Pat Pro", "@persona_basic"])
        XCTAssertEqual(board.entries[0].id, UUID(uuidString: "00000000-0000-0000-0000-000000000003"))
        XCTAssertEqual(board.entries[0].sessions, 4)
        XCTAssertEqual(board.entries[0].streakWeeks, 6)
        XCTAssertEqual(board.entries[1].volumeKg, 4445.2)
    }

    func testDecodesAnOptedOutBoard() throws {
        let json = #"{"week_start":"2026-11-16","tz":"UTC","opted_in":false,"entries":[]}"#
        let board = try JSONDecoder().decode(WeeklyBoard.self, from: Data(json.utf8))
        XCTAssertFalse(board.optedIn)
        XCTAssertTrue(board.entries.isEmpty)
    }

    func testRowText() {
        let pat = Self.entry(4)
        XCTAssertEqual(pat.sessionsText, "4 sessions")
        XCTAssertEqual(Self.entry(1).sessionsText, "1 session")
        XCTAssertEqual(pat.volumeText(weightUnit: "lb"), 12_450.formatted(.number) + " lb")
        XCTAssertEqual(pat.volumeText(weightUnit: "kg"), 5647.formatted(.number) + " kg")
        XCTAssertEqual(pat.streakText, "3-week streak")
        XCTAssertEqual(Self.entry(0, name: nil, handle: nil).name, "Someone")
        XCTAssertEqual(BoardRow.accessibilityLabel(rank: 1, entry: pat, weightUnit: "lb"),
                       "1. Pat, 4 sessions, \(12_450.formatted(.number)) lb, 3-week streak")
    }

    // MARK: - The model

    func testRefreshAsksForTheDeviceTimeZone() async {
        let source = FakeBoard()
        source.board = WeeklyBoard(weekStart: "2026-11-16", tz: "Europe/London", optedIn: true, entries: [Self.entry(2)])
        let model = WeeklyBoardModel(source: source, profiles: FakeProfiles(),
                                     timeZone: TimeZone(identifier: "Europe/London")!)
        await model.refresh()
        XCTAssertEqual(source.timeZones, ["Europe/London"])
        XCTAssertEqual(model.state.value, source.board)
    }

    func testAnOptedOutBoardIsLoadedNotEmpty() async {
        let model = WeeklyBoardModel(source: FakeBoard(), profiles: FakeProfiles(), timeZone: TimeZone(identifier: "UTC")!)
        await model.refresh()
        XCTAssertEqual(model.state.value?.optedIn, false, "opted out, the card is the prompt to join")
    }

    func testRefreshFailureShowsAsFailed() async {
        let source = FakeBoard()
        source.error = URLError(.notConnectedToInternet)
        let model = WeeklyBoardModel(source: source, profiles: FakeProfiles(), timeZone: TimeZone(identifier: "UTC")!)
        await model.refresh()
        guard case .failed = model.state else { return XCTFail("want failed, got \(model.state)") }
    }

    func testJoinTurnsOnTheSettingAndReloads() async {
        let source = FakeBoard()
        let profiles = FakeProfiles()
        profiles.onUpdate = { source.board = WeeklyBoard(weekStart: "2026-11-16", tz: "UTC", optedIn: true, entries: [Self.entry(1)]) }
        let model = WeeklyBoardModel(source: source, profiles: profiles, timeZone: TimeZone(identifier: "UTC")!)
        await model.refresh()

        let saved = await model.join()
        XCTAssertEqual(profiles.updates, [PublicProfileUpdate(boardOptIn: true)])
        XCTAssertEqual(saved?.boardOptIn, true, "the session takes the saved profile")
        XCTAssertEqual(model.state.value?.optedIn, true)
        XCTAssertEqual(model.state.value?.entries.count, 1)
        XCTAssertFalse(model.isJoining)
        XCTAssertNil(model.actionError)
    }

    func testJoinFailureKeepsThePromptAndRaisesAnError() async {
        let source = FakeBoard()
        let profiles = FakeProfiles()
        profiles.error = URLError(.timedOut)
        let model = WeeklyBoardModel(source: source, profiles: profiles, timeZone: TimeZone(identifier: "UTC")!)
        await model.refresh()

        let saved = await model.join()
        XCTAssertNil(saved)
        XCTAssertNotNil(model.actionError)
        XCTAssertEqual(model.state.value?.optedIn, false)
        XCTAssertEqual(source.timeZones.count, 1, "no reload after a failed join")
    }

    // MARK: - The setting

    func testProfileDecodesTheBoardOptIn() throws {
        let json = #"""
        {"id":"00000000-0000-0000-0000-000000000001","name":"A","email":"a@example.com","role":"user",
         "created_at":"2026-01-01T00:00:00Z","board_opt_in":true}
        """#
        XCTAssertEqual(try JSONDecoder().decode(UserProfile.self, from: Data(json.utf8)).boardOptIn, true)
        let older = #"{"id":"00000000-0000-0000-0000-000000000001","name":"A","email":"a@example.com","role":"user","created_at":"2026-01-01T00:00:00Z"}"#
        XCTAssertNil(try JSONDecoder().decode(UserProfile.self, from: Data(older.utf8)).boardOptIn)
    }

    func testEditFormSendsTheBoardOptInOnlyWhenChanged() throws {
        var profile = FakeProfiles().profile
        profile.handle = "pat"
        let model = EditPublicProfileModel(profile: profile, source: FakeProfiles())
        XCTAssertFalse(model.boardOptIn, "off unless the profile says otherwise")
        XCTAssertNil(model.update.boardOptIn)

        model.boardOptIn = true
        XCTAssertEqual(model.update.boardOptIn, true)
        let body = try JSONSerialization.jsonObject(with: JSONEncoder().encode(model.update)) as? [String: Any]
        XCTAssertEqual(body?["board_opt_in"] as? Bool, true)
    }
}
