import AuthKit
import Combine
import Foundation

/// Profile → Invite Friends (#2562): the user's invites with their uses, a new
/// one on demand, and removing one so its code stops working.
@MainActor
final class InviteFriendsModel: ObservableObject {
    @Published private(set) var invites: [Invite] = []
    @Published private(set) var isLoaded = false
    @Published var errorMessage: String?

    private let source: InviteSource

    init(source: InviteSource = InviteSources.current) {
        self.source = source
    }

    func load() async {
        do {
            invites = try await source.invites()
            isLoaded = true
        } catch {
            errorMessage = "Invites couldn't be loaded."
        }
    }

    /// Makes an invite and puts it at the top of the list; nil when the API
    /// refused it.
    @discardableResult
    func create(_ invite: NewInvite) async -> Invite? {
        errorMessage = nil
        do {
            let created = try await source.create(invite)
            invites.insert(created, at: 0)
            return created
        } catch APIError.httpError(403, _) {
            errorMessage = "Only admins can attach tiers to an invite."
        } catch {
            errorMessage = "The invite couldn't be made. Try again."
        }
        return nil
    }

    /// The row goes once the API has answered; one already gone goes too.
    func delete(_ invite: Invite) async {
        errorMessage = nil
        do {
            try await source.delete(code: invite.code)
        } catch APIError.httpError(404, _) {
        } catch {
            errorMessage = "That didn't go through. Try again."
            return
        }
        invites.removeAll { $0.code == invite.code }
    }
}
