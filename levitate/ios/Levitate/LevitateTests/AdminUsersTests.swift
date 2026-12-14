import XCTest
import Foundation
@testable import Levitate

@MainActor
final class AdminUsersTests: XCTestCase {
    // MARK: - Decoding

    private static let userJSON = #"""
    {"id":"u1","name":"Ada","email":"ada@example.com","role":"user","sign_in_method":"password",
     "created_at":"2026-10-01T00:00:00Z","terms_accepted_at":null,"suspended_at":null,"suspension_reason":null,
     "effective_entitlements":[
       {"id":"e2","user_id":"u1","axis":"features","tier":"pro","expires_at":"2099-01-31T23:59:59Z","source":"admin",
        "created_at":"2026-11-01T00:00:00Z","updated_at":"2026-11-01T00:00:00Z"}]
    """#

    func testListPageDecodesTheAPIPayload() throws {
        let page = try JSONDecoder().decode(AdminUserPage.self, from: Data((#"{"users":["# + Self.userJSON + "}], \"total\": 7}").utf8))
        XCTAssertEqual(page.total, 7)
        XCTAssertEqual(page.users.first?.id, "u1")
        XCTAssertEqual(page.users.first?.role, .user)
        XCTAssertEqual(page.users.first?.effectiveEntitlements.first?.expiresAt, "2099-01-31T23:59:59Z")
    }

    func testDetailDecodesTheUserAndItsRows() throws {
        let json = Self.userJSON + #"""
        ,"is_self":false,"actions":[],"entitlement_rows":[
          {"id":"e1","user_id":"u1","axis":"features","tier":"plus","expires_at":null,"source":"purchase",
           "created_at":"2026-11-01T00:00:00Z","updated_at":"2026-11-01T00:00:00Z"},
          {"id":"e2","user_id":"u1","axis":"features","tier":"pro","expires_at":"2099-01-31T23:59:59Z","source":"admin",
           "created_at":"2026-11-01T00:00:00Z","updated_at":"2026-11-01T00:00:00Z"}]}
        """#
        let detail = try JSONDecoder().decode(AdminUserDetail.self, from: Data(json.utf8))
        XCTAssertEqual(detail.user.name, "Ada")
        XCTAssertEqual(detail.entitlementRows.count, 2)
        XCTAssertEqual(detail.effective("features")?.tier, "pro")
        XCTAssertEqual(detail.adminGrant("features")?.tier, "pro")
        XCTAssertNil(detail.adminGrant("ai"))
        XCTAssertNil(detail.effective("ai"))
    }

    // MARK: - Tiers

    private func user(_ entitlements: [(String, String)]) -> AdminUser {
        AdminUser(id: "u", name: "", email: "", role: .user, signInMethod: "password", suspendedAt: nil,
                  suspensionReason: nil,
                  effectiveEntitlements: entitlements.map { AdminEntitlement(axis: $0.0, tier: $0.1, expiresAt: nil, source: "admin") })
    }

    func testTierSummaryListsAxesInOrderOrNoGrants() {
        XCTAssertEqual(user([]).tierSummary, "No grants")
        XCTAssertEqual(user([("coaching", "10"), ("features", "plus")]).tierSummary, "Features plus · Coaching seats 10")
        XCTAssertEqual(user([("ai", "full")]).tierSummary, "AI full")
    }

    /// The API still sends a level beside the rows; the app ignores it
    /// (ADR 069).
    func testDecodingIgnoresTheAPIsLevel() throws {
        let decoded = try JSONDecoder().decode(AdminUser.self, from: Data((Self.userJSON + #","level":"plus"}"#).utf8))
        XCTAssertEqual(decoded.id, "u1")
        XCTAssertEqual(decoded.tierSummary, "Features pro")
    }

    func testAxesMatchTheAPIAllowList() {
        XCTAssertEqual(EntitlementAxis.all.map(\.id), ["features", "ai", "coaching"])
        XCTAssertEqual(EntitlementAxis.all.map(\.tiers), [["plus"], ["limited", "full"], ["4", "10", "25"]])
    }

    // MARK: - Grants

    func testGrantEncodingOmitsAnEmptyExpiry() throws {
        let encoder = JSONEncoder()
        encoder.outputFormatting = .sortedKeys
        let bare = String(decoding: try encoder.encode([AdminEntitlementGrant(axis: "ai", tier: "full", expiresAt: nil)]), as: UTF8.self)
        XCTAssertEqual(bare, #"[{"axis":"ai","tier":"full"}]"#)
        let dated = String(decoding: try encoder.encode(AdminEntitlementGrant(axis: "coaching", tier: "10", expiresAt: "2027-01-31T23:59:59Z")), as: UTF8.self)
        XCTAssertEqual(dated, #"{"axis":"coaching","expires_at":"2027-01-31T23:59:59Z","tier":"10"}"#)
    }

    func testExpiryIsTheEndOfTheChosenDayAndRoundTrips() throws {
        var calendar = Calendar(identifier: .gregorian)
        calendar.timeZone = TimeZone(identifier: "America/Los_Angeles")!
        // 23:30 local on Jan 31 is already Feb 1 in UTC; the day chosen is what counts.
        let lateEvening = try XCTUnwrap(calendar.date(from: DateComponents(year: 2027, month: 1, day: 31, hour: 23, minute: 30)))
        XCTAssertEqual(AdminEntitlementGrant.expiry(endOf: lateEvening, calendar: calendar), "2027-01-31T23:59:59Z")

        let day = try XCTUnwrap(AdminEntitlementGrant.day(of: "2027-01-31T23:59:59Z", calendar: calendar))
        XCTAssertEqual(AdminEntitlementGrant.expiry(endOf: day, calendar: calendar), "2027-01-31T23:59:59Z")
        XCTAssertNil(AdminEntitlementGrant.day(of: "not a date", calendar: calendar))
    }

    // MARK: - UI-test stub

    func testStubGrantAndRemoveUpdateTheListLikeTheAPI() async throws {
        let stub = AdminUsersUITestStub()
        let found = try await stub.listUsers(query: "ADA@")
        XCTAssertEqual(found.users.map(\.id), ["ui-ada"])

        let granted = try await stub.setEntitlements(id: "ui-ben", grants: [AdminEntitlementGrant(axis: "ai", tier: "full")])
        XCTAssertEqual(granted.effective("ai")?.source, "admin")
        XCTAssertEqual(granted.entitlementRows.count, 2)
        let listed = try await stub.listUsers(query: "ben")
        XCTAssertEqual(listed.users.first?.tierSummary, "AI full")

        let removed = try await stub.removeEntitlement(id: "ui-ben", axis: "ai")
        XCTAssertEqual(removed.effective("ai")?.tier, "limited")
        XCTAssertEqual(removed.effective("ai")?.source, "purchase")
    }

    func testStubRecordsTheGrants() async throws {
        let stub = AdminUsersUITestStub()
        let coach = try await stub.setEntitlements(id: "ui-ada", grants: [AdminEntitlementGrant(axis: "coaching", tier: "10")])
        XCTAssertEqual(stub.sentGrants, [[AdminEntitlementGrant(axis: "coaching", tier: "10")]])
        XCTAssertEqual(coach.user.tierSummary, "Coaching seats 10")
        let removed = try await stub.removeEntitlement(id: "ui-ada", axis: "coaching")
        XCTAssertTrue(removed.user.effectiveEntitlements.isEmpty)
        let listed = try await stub.listUsers(query: "ada")
        XCTAssertEqual(listed.users.first?.tierSummary, "No grants")
    }
}
