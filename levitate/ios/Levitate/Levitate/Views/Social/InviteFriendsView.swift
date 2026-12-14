import SwiftUI

/// Profile → Invite Friends (ADR 060, #2562): the user's invites with how
/// many have used each, a new one, and the link to share. Whoever redeems an
/// invite and its inviter end up following each other.
struct InviteFriendsView: View {
    @EnvironmentObject var userSession: UserSession
    @StateObject private var model = InviteFriendsModel()
    @State private var showNewInvite = false

    var body: some View {
        List {
            Section {
                Button {
                    showNewInvite = true
                } label: {
                    Label("New Invite", systemImage: "plus.circle")
                }
                .accessibilityIdentifier("newInviteButton")
            } footer: {
                Text("Share the link with a friend. When they join with it, you follow each other.")
            }

            Section("Your Invites") {
                if model.isLoaded && model.invites.isEmpty {
                    Text("No invites yet.")
                        .foregroundStyle(.secondary)
                }
                ForEach(model.invites) { invite in
                    InviteRow(invite: invite)
                }
                .onDelete { offsets in
                    let removed = offsets.map { model.invites[$0] }
                    Task {
                        for invite in removed { await model.delete(invite) }
                    }
                }
            }

            if let errorMessage = model.errorMessage {
                Text(errorMessage)
                    .font(.caption)
                    .foregroundStyle(Color.Theme.danger)
            }
        }
        .navigationTitle("Invite Friends")
        .bugReportToolbarItem()
        .navigationBarTitleDisplayMode(.inline)
        .task { await model.load() }
        .refreshable { await model.load() }
        .sheet(isPresented: $showNewInvite) {
            NewInviteSheet(isAdmin: userSession.isAdmin) { invite in
                await model.create(invite) != nil
            }
        }
    }
}

private struct InviteRow: View {
    let invite: Invite

    private var expiryText: String {
        if invite.isExpired() { return "Expired" }
        guard let date = ServerDate.parse(invite.expiresAt) else { return "" }
        return "Expires \(date.formatted(date: .abbreviated, time: .omitted))"
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            HStack {
                Text(invite.code)
                    .font(.title3.monospaced().weight(.semibold))
                    .foregroundStyle(invite.isActive() ? .primary : .secondary)
                    .accessibilityIdentifier("inviteCode-\(invite.code)")
                Spacer()
                ShareLink(
                    item: invite.link,
                    subject: Text("Join me on Levitate"),
                    message: Text(invite.shareMessage)
                ) {
                    Label("Share", systemImage: "square.and.arrow.up")
                }
                .buttonStyle(.bordered)
                .accessibilityIdentifier("shareInvite-\(invite.code)")
            }
            Text("\(invite.usesText) · \(expiryText)")
                .font(.subheadline)
                .foregroundStyle(.secondary)
                .accessibilityIdentifier("inviteUses-\(invite.code)")
            if !invite.grants.isEmpty {
                Label(invite.grants.map(\.title).joined(separator: ", "), systemImage: "checkmark.seal")
                    .font(.subheadline)
            }
            ForEach(invite.redemptions, id: \.user.id) { redemption in
                PersonRow(profile: redemption.user)
            }
        }
        .padding(.vertical, 4)
    }
}

/// A new invite: how many people may use it, and — for admins — the tiers it
/// gives them.
private struct NewInviteSheet: View {
    let isAdmin: Bool
    let onCreate: (NewInvite) async -> Bool
    @Environment(\.dismiss) private var dismiss
    @State private var draft = NewInvite()
    @State private var isSaving = false
    @State private var failed = false

    var body: some View {
        NavigationStack {
            Form {
                if failed {
                    Text("The invite couldn't be made. Try again.")
                        .foregroundStyle(Color.Theme.danger)
                }
                Section {
                    Stepper("Uses: \(draft.maxUses)", value: $draft.maxUses, in: 1...100)
                        .accessibilityIdentifier("inviteUsesStepper")
                } footer: {
                    Text("How many people can join with this invite. It expires in 30 days.")
                }
                if isAdmin {
                    Section {
                        Picker("Features", selection: $draft.featuresTier) {
                            Text("None").tag(String?.none)
                            Text("Plus").tag(String?.some("plus"))
                        }
                        .accessibilityIdentifier("inviteFeaturesPicker")
                        Picker("Coaching Seats", selection: $draft.coachingSeats) {
                            Text("None").tag(String?.none)
                            ForEach(["4", "10", "25"], id: \.self) { seats in
                                Text(seats).tag(String?.some(seats))
                            }
                        }
                        .accessibilityIdentifier("inviteCoachingPicker")
                    } header: {
                        Text("Grants")
                    } footer: {
                        Text("Whoever redeems the invite gets these tiers.")
                    }
                }
            }
            .navigationTitle("New Invite")
            .bugReportToolbarItem()
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) {
                    Button("Cancel") { dismiss() }
                }
                ToolbarItem(placement: .confirmationAction) {
                    Button("Create") {
                        Task {
                            isSaving = true
                            failed = false
                            if await onCreate(draft) {
                                dismiss()
                            } else {
                                failed = true
                            }
                            isSaving = false
                        }
                    }
                    .disabled(isSaving)
                    .accessibilityIdentifier("createInviteButton")
                }
            }
        }
    }
}
