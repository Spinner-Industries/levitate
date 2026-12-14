import PhotosUI
import SwiftUI

/// Profile → Public Profile (ADR 060, #2549): the handle, display name, bio and
/// avatar other users see, and who may follow and see activity. For every
/// level (ADR 064).
struct EditPublicProfileView: View {
    @EnvironmentObject var userSession: UserSession
    @Environment(\.dismiss) private var dismiss
    @StateObject private var model: EditPublicProfileModel
    @State private var photoItem: PhotosPickerItem?
    /// Shown as the first-time prompt (`promptsForSocialHandle()`): it explains
    /// why, and can be put off.
    private let isPrompt: Bool

    /// Explains every control in the Privacy section, in the order they appear.
    static let privacyFooter = "With Approve Followers on, someone who follows you waits until you accept. Turn it off to let anyone follow you. Who Can See My Activity decides who sees the workouts you share: Followers shows them in your followers' feeds; Only Me keeps them to yourself. Share Workouts by Default turns on 'Share to Followers' when you finish a workout. With Public Share Cards on, anyone with the link on a workout you share sees its summary on the web; off, the link shows only how to get Levitate. Weekly Board shows your sessions, volume and streak to friends who follow you back and have joined it too."

    init(profile: UserProfile, isPrompt: Bool = false) {
        _model = StateObject(wrappedValue: EditPublicProfileModel(profile: profile))
        self.isPrompt = isPrompt
    }

    private var pendingAvatar: Data? {
        if case .replace(let jpeg) = model.avatarChange { return jpeg }
        return nil
    }

    var body: some View {
        Form {
            if isPrompt {
                Section {
                    Text("Pick a handle so friends can find and follow you. You can change it later in Profile.")
                        .foregroundStyle(.secondary)
                }
            }

            Section("Photo") {
                HStack(spacing: 16) {
                    ProfileAvatarView(
                        userID: model.original.id,
                        version: model.avatarChange == .remove ? nil : model.original.avatarUpdatedAt,
                        size: 72,
                        pending: pendingAvatar
                    )
                    VStack(alignment: .leading, spacing: 8) {
                        PhotosPicker(selection: $photoItem, matching: .images) {
                            Text(model.hasAvatar ? "Change Photo" : "Choose Photo")
                        }
                        .accessibilityIdentifier("choosePhotoButton")
                        if model.hasAvatar {
                            Button("Remove Photo", role: .destructive) {
                                model.avatarChange = .remove
                            }
                            .buttonStyle(.borderless)
                            .accessibilityIdentifier("removePhotoButton")
                        }
                    }
                }
            }

            Section {
                HStack(spacing: 2) {
                    Text("@").foregroundStyle(.secondary)
                    TextField("handle", text: $model.handle)
                        .textInputAutocapitalization(.never)
                        .autocorrectionDisabled()
                        .textContentType(.username)
                        .accessibilityIdentifier("handleField")
                }
                if model.availability == .checking {
                    ProgressView()
                        .accessibilityIdentifier("handleChecking")
                } else if let message = model.availability.message {
                    Text(message)
                        .font(.caption)
                        .foregroundStyle(model.availability == .available ? Color.Theme.success : Color.Theme.danger)
                        .accessibilityIdentifier("handleAvailability")
                }
            } header: {
                Text("Handle")
            } footer: {
                Text("\(HandleRules.minLength)–\(HandleRules.maxLength) letters, numbers or underscores.")
            }

            Section {
                TextField("Display Name", text: $model.displayName)
                    .textContentType(.name)
                    .accessibilityIdentifier("displayNameField")
                TextField("Bio", text: $model.bio, axis: .vertical)
                    .lineLimit(2...5)
                    .accessibilityIdentifier("bioField")
            } header: {
                Text("About")
            } footer: {
                Text("\(model.bio.trimmingCharacters(in: .whitespacesAndNewlines).count)/\(HandleRules.bioMaxLength)")
            }

            Section {
                Toggle("Approve Followers", isOn: $model.followApproval)
                    .accessibilityIdentifier("approveFollowersToggle")
                Picker("Who Can See My Activity", selection: $model.activityVisibility) {
                    ForEach(ActivityVisibility.allCases, id: \.self) { visibility in
                        Text(visibility.title).tag(visibility)
                    }
                }
                .accessibilityIdentifier("activityVisibilityPicker")
                Toggle("Share Workouts by Default", isOn: $model.shareWorkoutsByDefault)
                    .accessibilityIdentifier("shareByDefaultToggle")
                Toggle("Public Share Cards", isOn: $model.publicCards)
                    .accessibilityIdentifier("publicCardsToggle")
                Toggle("Weekly Board", isOn: $model.boardOptIn)
                    .accessibilityIdentifier("boardOptInToggle")
            } header: {
                Text("Privacy")
            } footer: {
                Text(Self.privacyFooter)
            }

            if let message = model.formMessage {
                Section {
                    Text(message)
                        .font(.caption)
                        .foregroundStyle(Color.Theme.danger)
                        .accessibilityIdentifier("publicProfileError")
                }
            }
        }
        .navigationTitle("Public Profile")
        .bugReportToolbarItem()
        .navigationBarTitleDisplayMode(.inline)
        .toolbar {
            if isPrompt {
                ToolbarItem(placement: .cancellationAction) {
                    Button("Not Now") { dismiss() }
                }
            }
            ToolbarItem(placement: .confirmationAction) {
                if model.isSaving {
                    ProgressView()
                } else {
                    Button("Save") {
                        Task {
                            if let saved = await model.save() {
                                userSession.applyProfile(saved)
                                dismiss()
                            }
                        }
                    }
                    .disabled(!model.canSave)
                    .accessibilityIdentifier("savePublicProfile")
                }
            }
        }
        .task(id: model.handle) {
            try? await Task.sleep(for: .milliseconds(400))
            guard !Task.isCancelled else { return }
            await model.checkHandle()
        }
        .onChange(of: photoItem) { _, item in
            guard let item else { return }
            Task {
                guard let data = try? await item.loadTransferable(type: Data.self),
                      let image = UIImage(data: data) else {
                    model.errorMessage = "That photo couldn't be loaded. Try another."
                    return
                }
                model.setAvatar(from: image)
            }
        }
    }
}

/// The top of the Profile tab: avatar, display name and
/// `@handle`, or a nudge to pick one.
struct PublicProfileHeader: View {
    let profile: UserProfile

    var body: some View {
        HStack(spacing: 14) {
            ProfileAvatarView(userID: profile.id, version: profile.avatarUpdatedAt)
            VStack(alignment: .leading, spacing: 2) {
                Text(profile.displayName ?? profile.name)
                    .font(.headline)
                    .accessibilityIdentifier("publicProfileDisplayName")
                if let handle = profile.handle {
                    Text("@\(handle)")
                        .foregroundStyle(.secondary)
                        .accessibilityIdentifier("publicProfileHandle")
                } else {
                    Text("No handle yet")
                        .foregroundStyle(.secondary)
                        .accessibilityIdentifier("publicProfileNoHandle")
                }
            }
        }
        .padding(.vertical, 4)
    }
}

extension View {
    /// For the social screens (feed, follows, public profiles): a user
    /// with no handle is asked to pick one, once per launch, before using them.
    func promptsForSocialHandle() -> some View {
        modifier(SocialHandlePrompt())
    }
}

private struct SocialHandlePrompt: ViewModifier {
    @EnvironmentObject var userSession: UserSession
    @State private var isPresented = false

    func body(content: Content) -> some View {
        content
            .onAppear {
                guard !userSession.hasPromptedForHandle,
                      EditPublicProfileModel.needsHandlePrompt(profile: userSession.profile)
                else { return }
                userSession.hasPromptedForHandle = true
                isPresented = true
            }
            .sheet(isPresented: $isPresented) {
                if let profile = userSession.profile {
                    NavigationStack {
                        EditPublicProfileView(profile: profile, isPrompt: true)
                    }
                    .environmentObject(userSession)
                }
            }
    }
}
