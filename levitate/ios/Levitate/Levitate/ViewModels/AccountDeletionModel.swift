import AuthKit
import Combine
import Foundation

@MainActor
final class AccountDeletionModel: ObservableObject {
    @Published private(set) var isDeleting = false
    @Published private(set) var errorMessage: String?
    @Published private(set) var needsAppleReauthentication = false

    private let deleteAccount: () async throws -> Void
    private var teardown: () async -> Void

    init(
        deleteAccount: @escaping () async throws -> Void = {
            try await APIClient.shared.deleteAccount()
        },
        teardown: @escaping () async -> Void = {}
    ) {
        self.deleteAccount = deleteAccount
        self.teardown = teardown
    }

    func configureTeardown(_ teardown: @escaping () async -> Void) {
        self.teardown = teardown
    }

    func delete() async {
        guard !isDeleting else { return }
        isDeleting = true
        errorMessage = nil
        needsAppleReauthentication = false
        defer { isDeleting = false }

        do {
            try await deleteAccount()
            await teardown()
        } catch APIError.conflict(let message) where message.localizedCaseInsensitiveContains("reauthenticate") {
            needsAppleReauthentication = true
        } catch {
            errorMessage = "Your account was not deleted. Please try again."
        }
    }

    func retryAfterAppleReauthentication() async {
        needsAppleReauthentication = false
        await delete()
    }

    func clearError() {
        errorMessage = nil
    }
}
