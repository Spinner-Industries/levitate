import AuthKit
import XCTest
@testable import Levitate

/// Invites on iOS (ADR 060, #2561): codes and links, decoding the
/// redemption, and when a pending code is kept or dropped.
@MainActor
final class InviteTests: XCTestCase {

    @MainActor
    private final class MemoryStore: PendingInviteStore {
        var code: String?
        func load() -> String? { code }
        func save(_ code: String) { self.code = code }
        func clear() { code = nil }
    }

    @MainActor
    private final class FakeSource: InviteSource {
        var result: Result<RedeemedInvite, Error>
        var redeemed: [String] = []
        init(_ result: Result<RedeemedInvite, Error>) { self.result = result }
        func redeem(code: String) async throws -> RedeemedInvite {
            redeemed.append(code)
            return try result.get()
        }
        func invites() async throws -> [Invite] { [] }
        func create(_ invite: NewInvite) async throws -> Invite { throw URLError(.badURL) }
        func delete(code: String) async throws {}
    }

    private static let redemptionJSON = """
    {"code":"ABCD2345",
     "inviter":{"id":"00000000-0000-0000-0000-000000000004","handle":"persona_admin","display_name":"Ada Admin",
                "bio":null,"follow_approval":true,"avatar_updated_at":null,"follower_count":2,"following_count":3,
                "follow_status":"active"},
     "grants":[{"axis":"features","tier":"plus"},{"axis":"coaching","tier":"4"}]}
    """

    private static func redemption() throws -> RedeemedInvite {
        try JSONDecoder().decode(RedeemedInvite.self, from: Data(redemptionJSON.utf8))
    }

    // MARK: - Codes and links

    func testNormalizeAcceptsATypedCode() {
        XCTAssertEqual(InviteCode.normalize(" abcd2345\n"), "ABCD2345")
    }

    func testNormalizeRejectsWhatCannotBeACode() {
        for raw in ["", "ABCD234", "ABCD23456", "ABCD0345", "ABCDO345", "ABCD1345", "ABCDI345", "ABCD-345"] {
            XCTAssertNil(InviteCode.normalize(raw), raw)
        }
    }

    private static let hosts: Set<String> = ["levitate.example", "staging.levitate.example"]

    func testCodeFromInviteLinks() {
        XCTAssertEqual(InviteCode.code(from: URL(string: "https://levitate.example/i/abcd2345")!, hosts: Self.hosts), "ABCD2345")
        XCTAssertEqual(InviteCode.code(from: URL(string: "https://staging.levitate.example/i/ABCD2345/")!, hosts: Self.hosts), "ABCD2345")
    }

    func testCodeFromOtherURLsIsNil() {
        for raw in ["https://example.com/i/ABCD2345", "http://levitate.example/i/ABCD2345",
                    "https://levitate.example/w/ABCD2345", "https://levitate.example/i/",
                    "https://levitate.example/i/ABCD2345/extra", "https://levitate.example/i/nope"] {
            XCTAssertNil(InviteCode.code(from: URL(string: raw)!, hosts: Self.hosts), raw)
        }
    }

    func testTheBuildsOwnHostIsALinkHost() {
        XCTAssertTrue(WebHost.linkHosts.contains(WebHost.current.lowercased()))
        XCTAssertEqual(InviteCode.code(from: WebHost.url("/i/abcd2345")), "ABCD2345")
    }

    // MARK: - Decoding

    func testDecodesARedemption() throws {
        let redeemed = try Self.redemption()
        XCTAssertEqual(redeemed.code, "ABCD2345")
        XCTAssertEqual(redeemed.inviter.displayName, "Ada Admin")
        XCTAssertEqual(redeemed.inviter.followStatus, "active")
        XCTAssertEqual(redeemed.grants, [InviteGrant(axis: "features", tier: "plus"), InviteGrant(axis: "coaching", tier: "4")])
    }

    func testGrantTitles() {
        XCTAssertEqual(InviteGrant(axis: "features", tier: "plus").title, "Levitate Plus")
        XCTAssertEqual(InviteGrant(axis: "features", tier: "pro").title, "Levitate Plus", "a retired pro reads as Plus")
        XCTAssertEqual(InviteGrant(axis: "ai", tier: "full").title, "AI Coach (Full)")
        XCTAssertEqual(InviteGrant(axis: "coaching", tier: "10").title, "Coaching (10 clients)")
    }

    // MARK: - Redemption

    func testStartsWithTheStoredCode() {
        let store = MemoryStore()
        store.code = "ABCD2345"
        let model = InviteRedemptionModel(store: store) { FakeSource(.failure(URLError(.notConnectedToInternet))) }
        XCTAssertEqual(model.pendingCode, "ABCD2345")
    }

    func testCaptureKeepsOnlyInviteLinks() {
        let store = MemoryStore()
        let model = InviteRedemptionModel(store: store) { FakeSource(.failure(URLError(.badURL))) }
        model.capture(URL(string: "https://example.com/i/ABCD2345")!)
        XCTAssertNil(model.pendingCode)
        model.capture(WebHost.url("/i/abcd2345"))
        XCTAssertEqual(model.pendingCode, "ABCD2345")
        XCTAssertEqual(store.code, "ABCD2345")
    }

    func testRedeemingClearsThePendingCode() async throws {
        let store = MemoryStore()
        let redeemed = try Self.redemption()
        let source = FakeSource(.success(redeemed))
        let model = InviteRedemptionModel(store: store) { source }
        model.setPending("ABCD2345")

        await model.redeemPending()

        XCTAssertEqual(source.redeemed, ["ABCD2345"])
        XCTAssertEqual(model.state, .redeemed(redeemed))
        XCTAssertNil(model.pendingCode)
        XCTAssertNil(store.code)
        model.dismiss()
        XCTAssertEqual(model.state, .idle)
    }

    func testNothingPendingRedeemsNothing() async {
        let source = FakeSource(.failure(URLError(.badURL)))
        let model = InviteRedemptionModel(store: MemoryStore()) { source }
        await model.redeemPending()
        XCTAssertTrue(source.redeemed.isEmpty)
        XCTAssertEqual(model.state, .idle)
    }

    func testARefusedCodeIsDropped() async {
        let cases: [(Error, String)] = [
            (APIError.httpError(404, "invite not found"), "That invite code wasn't found. Check it and try again."),
            (APIError.httpError(410, "invite has expired"), "That invite has expired or has no uses left. Ask for a new one."),
            (APIError.httpError(400, "cannot redeem your own invite"), "That's your own invite. Share it with a friend instead."),
            (APIError.conflict("invite already redeemed"), "You've already used this invite."),
        ]
        for (error, message) in cases {
            let store = MemoryStore()
            let model = InviteRedemptionModel(store: store) { FakeSource(.failure(error)) }
            model.setPending("ABCD2345")
            await model.redeemPending()
            XCTAssertEqual(model.state, .failed(message))
            XCTAssertNil(model.pendingCode, "\(error)")
            XCTAssertNil(store.code, "\(error)")
        }
    }

    func testATransientFailureKeepsTheCode() async {
        let store = MemoryStore()
        let model = InviteRedemptionModel(store: store) { FakeSource(.failure(URLError(.notConnectedToInternet))) }
        model.setPending("ABCD2345")
        await model.redeemPending()
        guard case .failed = model.state else { return XCTFail("want failed, got \(model.state)") }
        XCTAssertEqual(model.pendingCode, "ABCD2345")
        XCTAssertEqual(store.code, "ABCD2345")
    }
}
