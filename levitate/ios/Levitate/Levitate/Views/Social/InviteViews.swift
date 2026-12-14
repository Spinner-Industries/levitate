import SwiftUI

/// 'Have an invite code?' (ADR 060): a code typed by hand, for when the App
/// Store install dropped the invite link. The code is handed back on Save
/// and redeemed by `InviteRedemptionModel` once the user is signed in.
struct InviteCodeEntrySheet: View {
    let onSave: (String) -> Void
    @Environment(\.dismiss) private var dismiss
    @State private var text = ""
    @FocusState private var focused: Bool

    private var code: String? { InviteCode.normalize(text) }

    var body: some View {
        NavigationStack {
            Form {
                Section {
                    TextField("Invite code", text: $text)
                        .textInputAutocapitalization(.characters)
                        .autocorrectionDisabled()
                        .font(.title3.monospaced())
                        .focused($focused)
                        .accessibilityIdentifier("inviteCodeField")
                } footer: {
                    Text("Enter the eight-character code from your invite.")
                }
            }
            .navigationTitle("Invite Code")
            .bugReportToolbarItem()
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) {
                    Button("Cancel") { dismiss() }
                }
                ToolbarItem(placement: .confirmationAction) {
                    Button("Redeem") {
                        guard let code else { return }
                        onSave(code)
                        dismiss()
                    }
                    .disabled(code == nil)
                    .accessibilityIdentifier("inviteCodeRedeemButton")
                }
            }
            .onAppear { focused = true }
        }
        .presentationDetents([.medium])
    }
}

/// The confirmation after an invite is redeemed: who invited the user, and
/// that they now follow each other. Nothing is locked, so it names no grants
/// (ADR 069).
struct InviteRedeemedView: View {
    let redeemed: RedeemedInvite
    let onDone: () -> Void

    private var inviterName: String {
        redeemed.inviter.displayName ?? redeemed.inviter.handle.map { "@\($0)" } ?? "Your friend"
    }

    var body: some View {
        NavigationStack {
            VStack(spacing: 16) {
                ProfileAvatarView(userID: redeemed.inviter.id, version: redeemed.inviter.avatarUpdatedAt, size: 96)
                Text("You're connected")
                    .font(.title2.bold())
                    .accessibilityIdentifier("inviteRedeemedTitle")
                VStack(spacing: 4) {
                    Text(inviterName)
                        .font(.headline)
                        .accessibilityIdentifier("inviteRedeemedInviter")
                    if let handle = redeemed.inviter.handle, redeemed.inviter.displayName != nil {
                        Text("@\(handle)")
                            .font(.subheadline)
                            .foregroundStyle(.secondary)
                    }
                }
                Text("You and \(inviterName) now follow each other.")
                    .multilineTextAlignment(.center)
                    .foregroundStyle(.secondary)
                Spacer()
                Button {
                    onDone()
                } label: {
                    Text("Done").frame(maxWidth: .infinity)
                }
                .buttonStyle(.borderedProminent)
                .controlSize(.large)
                .accessibilityIdentifier("inviteRedeemedDone")
            }
            .padding(24)
            .navigationTitle("Invite Accepted")
            .bugReportToolbarItem()
            .navigationBarTitleDisplayMode(.inline)
        }
        .interactiveDismissDisabled()
    }
}
