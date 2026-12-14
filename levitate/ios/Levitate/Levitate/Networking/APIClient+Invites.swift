import AuthKit
import Foundation

extension APIClient {
    func redeemInvite(code: String) async throws -> RedeemedInvite {
        struct Body: Encodable { let code: String }
        return try await post("/invites/redeem", body: Body(code: code))
    }

    func fetchInvites() async throws -> [Invite] {
        try await get("/invites")
    }

    func createInvite(_ invite: NewInvite) async throws -> Invite {
        try await post("/invites", body: invite)
    }

    func deleteInvite(code: String) async throws {
        try await delete("/invites/\(code)")
    }
}

/// Where invites are made, listed and redeemed, so UI tests can run the
/// flows against `SocialUITestStub` (`--ui-testing-social`).
protocol InviteSource {
    func redeem(code: String) async throws -> RedeemedInvite
    func invites() async throws -> [Invite]
    func create(_ invite: NewInvite) async throws -> Invite
    func delete(code: String) async throws
}

struct APIInviteSource: InviteSource {
    func redeem(code: String) async throws -> RedeemedInvite {
        try await APIClient.shared.redeemInvite(code: code)
    }

    func invites() async throws -> [Invite] {
        try await APIClient.shared.fetchInvites()
    }

    func create(_ invite: NewInvite) async throws -> Invite {
        try await APIClient.shared.createInvite(invite)
    }

    func delete(code: String) async throws {
        try await APIClient.shared.deleteInvite(code: code)
    }
}

enum InviteSources {
    /// The API, unless a UI test launched with `--ui-testing-social`.
    static var current: InviteSource {
        SocialUITestStub.isEnabled ? SocialUITestStub.shared : APIInviteSource()
    }
}
