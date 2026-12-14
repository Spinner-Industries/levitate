import XCTest
import Foundation
import AuthKit
@testable import Levitate

/// ADR 057 (#2370): My Coaches' split of relationships into the user's coaches
/// and their pending invites. Since ADR 069 it is the client's side only.
final class MyCoachesTests: XCTestCase {

    private let me = UUID()
    private let someoneElse = UUID()

    private func relationship(
        _ id: String,
        client: UUID,
        status: String,
        initiatedByClient: Bool = false,
        coach: String = UUID().uuidString
    ) -> CoachClientRelationship {
        let initiatedBy = initiatedByClient ? client.uuidString : coach
        let json = """
        {"id": "\(id)", "coach_user_id": "\(coach)", "client_user_id": "\(client.uuidString)",
         "initiated_by": "\(initiatedBy)", "status": "\(status)", "invited_at": "2026-10-01T00:00:00Z",
         "updated_at": "2026-10-01T00:00:00Z", "coach_name": "Coach \(id)", "coach_email": "",
         "client_name": "", "client_email": ""}
        """
        return try! JSONDecoder().decode(CoachClientRelationship.self, from: Data(json.utf8))
    }

    func testActiveRelationshipsWhereIAmTheClientAreMyCoaches() {
        let coaches = MyCoaches(relationships: [
            relationship("a", client: me, status: "active"),
            relationship("b", client: someoneElse, status: "active"),
            relationship("c", client: me, status: "removed"),
        ], userId: me)
        XCTAssertEqual(coaches.coaches.map(\.id), ["a"])
        XCTAssertTrue(coaches.invites.isEmpty)
    }

    func testPendingInvitesFromACoachAreInvites() {
        let coaches = MyCoaches(relationships: [
            relationship("a", client: me, status: "pending"),
            relationship("b", client: me, status: "pending", initiatedByClient: true),
            relationship("c", client: someoneElse, status: "pending"),
        ], userId: me)
        XCTAssertEqual(coaches.invites.map(\.id), ["a"])
        XCTAssertTrue(coaches.coaches.isEmpty)
    }

    func testNoProfileMatchesNothing() {
        let coaches = MyCoaches(relationships: [relationship("a", client: me, status: "active")], userId: nil)
        XCTAssertTrue(coaches.coaches.isEmpty)
        XCTAssertTrue(coaches.invites.isEmpty)
    }

    /// Being a coach is the paid app's (ADR 069): a relationship where the
    /// user is the coach is neither a coach nor an invite here.
    func testRelationshipsWhereIAmTheCoachAreLeftOut() {
        let coaches = MyCoaches(relationships: [
            relationship("a", client: someoneElse, status: "active", coach: me.uuidString),
            relationship("b", client: someoneElse, status: "pending", initiatedByClient: true, coach: me.uuidString),
            relationship("c", client: someoneElse, status: "pending", coach: me.uuidString),
        ], userId: me)
        XCTAssertTrue(coaches.coaches.isEmpty)
        XCTAssertTrue(coaches.invites.isEmpty)
    }

    func testAcceptingWhenTheCoachIsFullOrTheInviteExpiredSaysSo() {
        XCTAssertEqual(CoachRelationshipError.responseMessage(for: APIError.conflict("coaching capacity reached\n")),
                       "This coach has no room for another client right now.")
        XCTAssertEqual(CoachRelationshipError.responseMessage(for: APIError.conflict("invite expired\n")),
                       "This invite has expired.")
        XCTAssertEqual(CoachRelationshipError.responseMessage(for: APIError.httpError(500, "")),
                       "The invitation could not be updated. Please try again.")
    }
}
