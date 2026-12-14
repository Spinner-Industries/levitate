import SwiftUI

struct TermsAcceptanceView: View {
    let onAccept: () async throws -> Void
    let onDecline: () async -> Void

    @State private var isAccepting = false
    @State private var errorMessage: String?

    var body: some View {
        VStack(spacing: 24) {
            Spacer()

            Image(systemName: "doc.text")
                .font(.system(size: 52))
                .foregroundStyle(Color.Theme.accent)

            Text("Terms of Use")
                .font(.largeTitle.bold())

            Text("Please review and accept the Terms of Use to continue using Levitate.")
                .multilineTextAlignment(.center)
                .foregroundStyle(.secondary)

            Link("Terms of Use", destination: LegalLinks.terms)

            if let errorMessage {
                Text(errorMessage)
                    .font(.footnote)
                    .foregroundStyle(Color.Theme.danger)
                    .multilineTextAlignment(.center)
            }

            Spacer()

            Button("Accept") {
                Task {
                    isAccepting = true
                    errorMessage = nil
                    do {
                        try await onAccept()
                    } catch {
                        errorMessage = "Terms could not be accepted. Please try again."
                    }
                    isAccepting = false
                }
            }
            .buttonStyle(.borderedProminent)
            .controlSize(.large)
            .disabled(isAccepting)

            Button("Decline", role: .destructive) {
                Task { await onDecline() }
            }
            .disabled(isAccepting)
        }
        .padding(32)
        .interactiveDismissDisabled()
    }
}
