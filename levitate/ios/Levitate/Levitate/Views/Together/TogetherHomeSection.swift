import SwiftUI

/// Home's together block (#2675): together sessions the user was invited to,
/// for anyone who missed the push, each with Join; and "Join a Workout" with a
/// code, which everyone can use.
struct TogetherHomeSection: View {
    @ObservedObject var model: TogetherInvitesModel
    let onJoin: (TogetherJoinTarget) -> Void
    let onJoinWithCode: () -> Void

    var body: some View {
        VStack(alignment: .leading, spacing: 10) {
            ForEach(model.invites) { invite in
                HStack(spacing: 10) {
                    ProfileAvatarView(userID: invite.host.id, version: invite.host.avatarUpdatedAt, size: 36)
                    Text(invite.headline)
                        .font(.subheadline.weight(.semibold))
                        .accessibilityIdentifier("togetherInviteHeadline-\(invite.sessionID.uuidString.lowercased())")
                    Spacer(minLength: 8)
                    Button("Join") { onJoin(.session(invite.sessionID)) }
                        .buttonStyle(.borderedProminent)
                        .accessibilityIdentifier("togetherJoinInvite-\(invite.sessionID.uuidString.lowercased())")
                }
                .padding(12)
                .background(Color.Theme.accent.opacity(0.08), in: RoundedRectangle(cornerRadius: 12, style: .continuous))
            }
            Button(action: onJoinWithCode) {
                Label("Join a Workout", systemImage: "person.2.badge.plus")
                    .font(.subheadline.weight(.semibold))
            }
            .buttonStyle(.bordered)
            .accessibilityIdentifier("togetherJoinWorkout")
        }
    }
}
