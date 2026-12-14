import SwiftUI

/// Another user's profile (ADR 060, #2550): avatar, name, `@handle`, bio,
/// follower and following counts, the Follow button, and Report and Block.
struct UserProfileView: View {
    @EnvironmentObject var userSession: UserSession
    @Environment(\.dismiss) private var dismiss
    @StateObject private var model: UserProfileModel
    @State private var confirmUnfollow = false
    @State private var confirmBlock = false
    @State private var reportSurface: ReportSurface?

    init(userID: UUID) {
        _model = StateObject(wrappedValue: UserProfileModel(userID: userID))
    }

    private var isOwnProfile: Bool { userSession.profile?.id == model.userID }

    var body: some View {
        Group {
            switch model.state {
            case .loading:
                ProgressView()
            case .notFound:
                ContentUnavailableView("Profile Unavailable", systemImage: "person.slash",
                                       description: Text("This profile isn't available."))
            case .failed:
                ContentUnavailableView {
                    Label("Couldn't Load Profile", systemImage: "wifi.exclamationmark")
                } actions: {
                    Button("Try Again") { Task { await model.load() } }
                }
            case .loaded(let profile):
                content(profile)
            }
        }
        .navigationTitle(model.profile?.title ?? "Profile")
        .bugReportToolbarItem()
        .navigationBarTitleDisplayMode(.inline)
        .toolbar {
            if let profile = model.profile, !isOwnProfile {
                ToolbarItem(placement: .topBarTrailing) {
                    Menu {
                        Button {
                            reportSurface = .profile
                        } label: {
                            Label("Report", systemImage: "exclamationmark.bubble")
                        }
                        if profile.avatarUpdatedAt != nil {
                            Button {
                                reportSurface = .photo
                            } label: {
                                Label("Report Photo", systemImage: "exclamationmark.bubble")
                            }
                        }
                        Button(role: .destructive) {
                            confirmBlock = true
                        } label: {
                            Label("Block", systemImage: "hand.raised")
                        }
                    } label: {
                        Label("More", systemImage: "ellipsis.circle")
                    }
                    .accessibilityIdentifier("profileActionsMenu")
                    .accessibilityLabel("More for \(profile.title)")
                }
            }
        }
        .confirmationDialog("Unfollow \(model.profile?.title ?? "")?", isPresented: $confirmUnfollow, titleVisibility: .visible) {
            Button("Unfollow", role: .destructive) {
                Task { await model.tapFollowButton() }
            }
        }
        .confirmationDialog("Block \(model.profile?.title ?? "")?", isPresented: $confirmBlock, titleVisibility: .visible) {
            Button("Block", role: .destructive) {
                Task {
                    if await model.block() { dismiss() }
                }
            }
        } message: {
            Text("You won't see each other's profiles, and any follows between you are removed.")
        }
        .sheet(item: $reportSurface) { surface in
            let name = model.profile?.title ?? "this user"
            ReportUserSheet(userName: surface == .photo ? "\(name)'s photo" : name) { reason in
                try await model.report(surface, reason: reason)
            }
        }
        .task { await model.load() }
        .refreshable { await model.load() }
        .promptsForSocialHandle()
    }

    private func content(_ profile: PublicProfile) -> some View {
        List {
            Section {
                VStack(spacing: 8) {
                    ProfileAvatarView(userID: profile.id, version: profile.avatarUpdatedAt, size: 88)
                    if let name = profile.displayName {
                        Text(name)
                            .font(.title2.bold())
                            .accessibilityIdentifier("userProfileDisplayName")
                    }
                    if let handle = profile.handle {
                        Text("@\(handle)")
                            .foregroundStyle(.secondary)
                            .accessibilityIdentifier("userProfileHandle")
                    }
                    if let bio = profile.bio, !bio.isEmpty {
                        Text(bio)
                            .multilineTextAlignment(.center)
                            .accessibilityIdentifier("userProfileBio")
                    }
                }
                .frame(maxWidth: .infinity)
                .padding(.vertical, 8)

                if !isOwnProfile {
                    followButton(profile)
                }
                if let errorMessage = model.errorMessage {
                    Text(errorMessage)
                        .font(.caption)
                        .foregroundStyle(Color.Theme.danger)
                }
            }

            Section {
                NavigationLink {
                    FollowListView(userID: profile.id, kind: .followers)
                } label: {
                    LabeledContent("Followers", value: "\(profile.followerCount)")
                }
                .accessibilityIdentifier("followersLink")
                NavigationLink {
                    FollowListView(userID: profile.id, kind: .following)
                } label: {
                    LabeledContent("Following", value: "\(profile.followingCount)")
                }
                .accessibilityIdentifier("followingLink")
            }
        }
    }

    @ViewBuilder
    private func followButton(_ profile: PublicProfile) -> some View {
        let state = profile.followButtonState
        let button = Button {
            if state == .following {
                confirmUnfollow = true
            } else {
                Task { await model.tapFollowButton() }
            }
        } label: {
            Text(state.title)
                .frame(maxWidth: .infinity)
        }
        .disabled(model.isUpdatingFollow)
        .accessibilityIdentifier("followButton")
        .accessibilityHint(state == .follow ? "" : "Tap to \(state == .following ? "unfollow" : "withdraw the request").")

        if state == .follow {
            button.buttonStyle(.borderedProminent)
        } else {
            button.buttonStyle(.bordered)
        }
    }
}

/// One person in a list: avatar, name and `@handle`.
struct PersonRow: View {
    let profile: PublicProfile
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize

    /// Accessibility sizes leave the name a sliver beside the avatar, where a
    /// handle breaks two letters per line, so the avatar goes above it (#2945).
    static func stacks(at size: DynamicTypeSize) -> Bool {
        size.isAccessibilitySize
    }

    var body: some View {
        let layout = Self.stacks(at: dynamicTypeSize)
            ? AnyLayout(VStackLayout(alignment: .leading, spacing: 8))
            : AnyLayout(HStackLayout(spacing: 12))
        layout {
            // The name says who this is; announcing the photo first buries it (#2944).
            ProfileAvatarView(userID: profile.id, version: profile.avatarUpdatedAt, size: 40)
                .accessibilityHidden(true)
            VStack(alignment: .leading, spacing: 2) {
                if let displayName = profile.displayName {
                    Text(displayName)
                    if let handle = profile.handle {
                        handleText("@\(handle)")
                            .font(.subheadline)
                            .foregroundStyle(.secondary)
                    }
                } else if let handle = profile.handle {
                    handleText("@\(handle)")
                } else {
                    Text("Someone")
                }
            }
        }
    }

    /// A handle is one unbreakable word: shrink it onto its line rather than
    /// wrap it mid-word.
    private func handleText(_ handle: String) -> some View {
        Text(handle)
            .lineLimit(1)
            .minimumScaleFactor(0.5)
    }
}
