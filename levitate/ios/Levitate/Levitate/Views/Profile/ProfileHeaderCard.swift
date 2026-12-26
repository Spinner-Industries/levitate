import SwiftUI

/// The top of the Profile tab: avatar, display name and `@handle` (or a nudge
/// to pick one), the follower and following counts, each opening its list, and
/// Edit Profile.
struct ProfileHeaderCard: View {
    let profile: UserProfile
    /// Nil until loaded.
    let followers: Int?
    let following: Int?
    let onOpenFollows: (FollowListKind) -> Void
    let onEdit: () -> Void
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize

    var body: some View {
        // Side by side, accessibility sizes leave the name and the counts
        // slivers of the row.
        let stacks = PersonRow.stacks(at: dynamicTypeSize)
        let identityLayout = stacks
            ? AnyLayout(VStackLayout(alignment: .leading, spacing: Theme.Spacing.small))
            : AnyLayout(HStackLayout(spacing: Theme.Spacing.large))
        let countsLayout = stacks
            ? AnyLayout(VStackLayout(alignment: .leading, spacing: Theme.Spacing.small))
            : AnyLayout(HStackLayout(spacing: Theme.Spacing.xLarge))
        VStack(alignment: .leading, spacing: Theme.Spacing.large) {
            identityLayout {
                ProfileAvatarView(userID: profile.id, version: profile.avatarUpdatedAt, size: .header)
                VStack(alignment: .leading, spacing: 2) {
                    Text(profile.displayName ?? profile.name)
                        .font(.title3.bold())
                        .accessibilityIdentifier("publicProfileDisplayName")
                    if let handle = profile.handle {
                        Text("@\(handle)")
                            .lineLimit(1)
                            .minimumScaleFactor(0.5)
                            .foregroundStyle(.secondary)
                            .accessibilityIdentifier("publicProfileHandle")
                    } else {
                        Text("No handle yet")
                            .foregroundStyle(.secondary)
                            .accessibilityIdentifier("publicProfileNoHandle")
                    }
                }
            }
            countsLayout {
                countButton(.followers, followers)
                    .accessibilityIdentifier("ownFollowersLink")
                countButton(.following, following)
                    .accessibilityIdentifier("ownFollowingLink")
            }
            Button(action: onEdit) {
                Text(profile.handle == nil ? "Set Up Profile" : "Edit Profile")
                    .frame(maxWidth: .infinity)
            }
            .buttonStyle(.bordered)
            .accessibilityIdentifier("editPublicProfileLink")
        }
        .padding(.vertical, Theme.Spacing.small)
    }

    /// Plain, not the default style: in a list row that one makes the whole
    /// row the button.
    private func countButton(_ kind: FollowListKind, _ count: Int?) -> some View {
        Button {
            onOpenFollows(kind)
        } label: {
            VStack(alignment: .leading, spacing: 2) {
                Text(count.map(String.init) ?? "–")
                    .font(.headline)
                    .monospacedDigit()
                Text(kind.title)
                    .font(.subheadline)
                    .foregroundStyle(.secondary)
            }
            .frame(minHeight: 44)
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .accessibilityLabel(kind.title)
        .accessibilityValue(count.map(String.init) ?? "")
    }
}
