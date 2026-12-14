import AuthKit
import XCTest
@testable import Levitate

/// Invite Friends (ADR 060, #2562): decoding the list, the link and its
/// message, the new-invite body, and the model behind the screen.
@MainActor
final class InviteFriendsTests: XCTestCase {

    @MainActor
    private final class FakeSource: InviteSource {
        var list: [Invite] = []
        var created: [NewInvite] = []
        var deleted: [String] = []
        var error: Error?

        func redeem(code: String) async throws -> RedeemedInvite { throw URLError(.badURL) }

        func invites() async throws -> [Invite] {
            if let error { throw error }
            return list
        }

        func create(_ invite: NewInvite) async throws -> Invite {
            if let error { throw error }
            created.append(invite)
            return InviteFriendsTests.invite("NEWC2345")
        }

        func delete(code: String) async throws {
            if let error { throw error }
            deleted.append(code)
        }
    }

    private static func invite(_ code: String, uses: Int = 0, maxUses: Int = 1,
                               expiresAt: String = "2099-01-01T00:00:00Z") -> Invite {
        Invite(code: code, grants: [], maxUses: maxUses, uses: uses, expiresAt: expiresAt,
               createdAt: "2026-11-15T00:00:00Z", redemptions: [])
    }

    private static let listJSON = """
    [{"code":"ABCD2345","inviter_id":"00000000-0000-0000-0000-000000000004",
      "grants":[{"axis":"features","tier":"plus"}],"max_uses":5,"uses":1,
      "expires_at":"2026-12-15T10:00:00.123456Z","created_at":"2026-11-15T10:00:00Z",
      "redemptions":[{"redeemed_at":"2026-11-16T09:00:00Z",
        "user":{"id":"00000000-0000-0000-0000-000000000002","handle":"persona_basic","display_name":"Bea Basic",
                "bio":null,"follow_approval":true,"avatar_updated_at":null,"follower_count":1,"following_count":1,
                "follow_status":"active"}}]}]
    """

    // MARK: - Decoding and presentation

    func testDecodesTheInviteList() throws {
        let invites = try JSONDecoder().decode([Invite].self, from: Data(Self.listJSON.utf8))
        XCTAssertEqual(invites.count, 1)
        let invite = invites[0]
        XCTAssertEqual(invite.code, "ABCD2345")
        XCTAssertEqual(invite.maxUses, 5)
        XCTAssertEqual(invite.uses, 1)
        XCTAssertEqual(invite.grants, [InviteGrant(axis: "features", tier: "plus")])
        XCTAssertEqual(invite.redemptions.first?.user.displayName, "Bea Basic")
        XCTAssertEqual(invite.usesText, "1 of 5 used")
        XCTAssertNotNil(ServerDate.parse(invite.expiresAt))
    }

    func testLinkFollowsTheBuildsHost() {
        XCTAssertEqual(Invite.link(for: "ABCD2345", host: "levitate.example").absoluteString,
                       "https://levitate.example/i/ABCD2345")
        XCTAssertEqual(Invite.link(for: "ABCD2345").host, WebHost.current)
        // The app reads its own links back.
        XCTAssertEqual(InviteCode.code(from: Invite.link(for: "ABCD2345")), "ABCD2345")
    }

    func testShareMessageCarriesTheCode() {
        XCTAssertTrue(Self.invite("ABCD2345").shareMessage.contains("ABCD2345"))
    }

    func testActiveOnlyWhenUnexpiredWithAUseLeft() {
        let now = ServerDate.parse("2026-11-20T00:00:00Z")!
        XCTAssertTrue(Self.invite("A", uses: 0, maxUses: 1, expiresAt: "2026-12-01T00:00:00Z").isActive(now: now))
        XCTAssertFalse(Self.invite("A", uses: 1, maxUses: 1, expiresAt: "2026-12-01T00:00:00Z").isActive(now: now))
        let expired = Self.invite("A", uses: 0, maxUses: 1, expiresAt: "2026-11-19T00:00:00Z")
        XCTAssertTrue(expired.isExpired(now: now))
        XCTAssertFalse(expired.isActive(now: now))
    }

    // MARK: - New invite body

    func testNewInviteWithoutGrantsLeavesThemOut() throws {
        let data = try JSONEncoder().encode(NewInvite(maxUses: 3))
        let json = try JSONSerialization.jsonObject(with: data) as? [String: Any]
        XCTAssertEqual(json?["max_uses"] as? Int, 3)
        XCTAssertNil(json?["grants"], "a non-admin sending grants gets a 403")
    }

    func testNewInviteWithGrants() throws {
        let invite = NewInvite(maxUses: 1, featuresTier: "plus", coachingSeats: "4")
        XCTAssertEqual(invite.grants, [InviteGrant(axis: "features", tier: "plus"), InviteGrant(axis: "coaching", tier: "4")])
        let data = try JSONEncoder().encode(invite)
        let json = try JSONSerialization.jsonObject(with: data) as? [String: Any]
        let grants = json?["grants"] as? [[String: String]]
        XCTAssertEqual(grants?.count, 2)
        XCTAssertEqual(grants?.first?["axis"], "features")
        XCTAssertEqual(grants?.first?["tier"], "plus")
    }

    // MARK: - Model

    func testLoadAndCreatePutsTheNewInviteFirst() async {
        let source = FakeSource()
        source.list = [Self.invite("OLDC2345")]
        let model = InviteFriendsModel(source: source)

        await model.load()
        XCTAssertTrue(model.isLoaded)
        let created = await model.create(NewInvite(maxUses: 2))

        XCTAssertEqual(created?.code, "NEWC2345")
        XCTAssertEqual(source.created, [NewInvite(maxUses: 2)])
        XCTAssertEqual(model.invites.map(\.code), ["NEWC2345", "OLDC2345"])
        XCTAssertNil(model.errorMessage)
    }

    func testCreateRefusedExplains() async {
        let source = FakeSource()
        source.error = APIError.httpError(403, "only admins can attach grants to an invite")
        let model = InviteFriendsModel(source: source)

        let created = await model.create(NewInvite(featuresTier: "plus"))

        XCTAssertNil(created)
        XCTAssertTrue(model.invites.isEmpty)
        XCTAssertEqual(model.errorMessage, "Only admins can attach tiers to an invite.")
    }

    func testLoadFailureSaysSo() async {
        let source = FakeSource()
        source.error = URLError(.notConnectedToInternet)
        let model = InviteFriendsModel(source: source)
        await model.load()
        XCTAssertFalse(model.isLoaded)
        XCTAssertEqual(model.errorMessage, "Invites couldn't be loaded.")
    }

    func testDeleteRemovesTheRow() async {
        let source = FakeSource()
        source.list = [Self.invite("ABCD2345"), Self.invite("EFGH2345")]
        let model = InviteFriendsModel(source: source)
        await model.load()

        await model.delete(model.invites[0])

        XCTAssertEqual(source.deleted, ["ABCD2345"])
        XCTAssertEqual(model.invites.map(\.code), ["EFGH2345"])
    }

    func testDeleteOfAnInviteAlreadyGoneStillRemovesIt() async {
        let source = FakeSource()
        source.list = [Self.invite("ABCD2345")]
        let model = InviteFriendsModel(source: source)
        await model.load()
        source.error = APIError.httpError(404, "not found")

        await model.delete(model.invites[0])

        XCTAssertTrue(model.invites.isEmpty)
        XCTAssertNil(model.errorMessage)
    }

    func testDeleteFailureKeepsTheRow() async {
        let source = FakeSource()
        source.list = [Self.invite("ABCD2345")]
        let model = InviteFriendsModel(source: source)
        await model.load()
        source.error = URLError(.timedOut)

        await model.delete(model.invites[0])

        XCTAssertEqual(model.invites.count, 1)
        XCTAssertEqual(model.errorMessage, "That didn't go through. Try again.")
    }
}
