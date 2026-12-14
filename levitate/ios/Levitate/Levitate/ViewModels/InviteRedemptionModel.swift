import AuthKit
import Combine
import Foundation

/// Carries an invite code from a link or the code field to its redemption
/// (ADR 060, #2561). A code is captured whenever it arrives and kept in the
/// keychain; `redeemPending()` runs once the tabs are showing — signed in,
/// Terms accepted, onboarding done — so the API will take it.
@MainActor
final class InviteRedemptionModel: ObservableObject {
    static let pendingCodeArgumentPrefix = "--ui-testing-pending-invite="

    enum State: Equatable {
        case idle
        case redeeming
        case redeemed(RedeemedInvite)
        case failed(String)
    }

    @Published private(set) var pendingCode: String?
    @Published private(set) var state: State = .idle

    private let store: PendingInviteStore
    private let source: () -> InviteSource

    init(store: PendingInviteStore, source: @escaping () -> InviteSource) {
        self.store = store
        self.source = source
        pendingCode = store.load()
    }

    /// The keychain and the API. UI tests get their own keychain entry,
    /// cleared at launch, and start with the code from
    /// `--ui-testing-pending-invite=<code>` in memory: CI's unsigned
    /// simulator build may not be allowed the keychain at all.
    static func live() -> InviteRedemptionModel {
        let arguments = ProcessInfo.processInfo.arguments
        guard arguments.contains("--ui-testing") else {
            return InviteRedemptionModel(store: KeychainPendingInviteStore(account: KeychainPendingInviteStore.liveAccount)) {
                InviteSources.current
            }
        }
        let store = KeychainPendingInviteStore(account: KeychainPendingInviteStore.uiTestingAccount)
        store.clear()
        let model = InviteRedemptionModel(store: store) { InviteSources.current }
        if let raw = arguments.first(where: { $0.hasPrefix(pendingCodeArgumentPrefix) }),
           let code = InviteCode.normalize(String(raw.dropFirst(pendingCodeArgumentPrefix.count))) {
            model.setPending(code)
        }
        return model
    }

    /// Keeps the code in an invite link; any other URL is ignored.
    func capture(_ url: URL) {
        guard let code = InviteCode.code(from: url) else { return }
        setPending(code)
    }

    /// Keeps a code to redeem once someone is signed in.
    func setPending(_ code: String) {
        store.save(code)
        pendingCode = code
    }

    /// Redeems the pending code, if any. A code the API refuses for good
    /// (unknown, expired, used up, already redeemed, the user's own) is
    /// dropped; one that failed for any other reason is kept for next time.
    func redeemPending() async {
        guard let code = pendingCode, state != .redeeming else { return }
        state = .redeeming
        do {
            let redeemed = try await source().redeem(code: code)
            discardPending()
            state = .redeemed(redeemed)
        } catch {
            if Self.isFinal(error) { discardPending() }
            state = .failed(Self.message(for: error))
        }
    }

    func dismiss() {
        state = .idle
    }

    private func discardPending() {
        store.clear()
        pendingCode = nil
    }

    private static func isFinal(_ error: Error) -> Bool {
        switch error {
        case APIError.conflict: return true
        case APIError.httpError(let status, _): return [400, 404, 409, 410].contains(status)
        default: return false
        }
    }

    static func message(for error: Error) -> String {
        switch error {
        case APIError.conflict:
            return "You've already used this invite."
        case APIError.httpError(400, _):
            return "That's your own invite. Share it with a friend instead."
        case APIError.httpError(404, _):
            return "That invite code wasn't found. Check it and try again."
        case APIError.httpError(410, _):
            return "That invite has expired or has no uses left. Ask for a new one."
        default:
            return "Couldn't redeem your invite right now. We'll try again next time you open Levitate."
        }
    }
}
