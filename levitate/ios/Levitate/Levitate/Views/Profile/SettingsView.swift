import AuthenticationServices
import AuthKit
import SwiftUI

/// Profile → the gear: everything the user sets rather than looks at — the
/// account, the public profile, preferences, equipment, documents — with the
/// admin tools, About, and signing out. The public profile's rows repeat what
/// Profile's header card offers, since a workout in progress hides the card.
struct SettingsView: View {
    @EnvironmentObject var authManager: AuthManager
    @EnvironmentObject var userSession: UserSession
    @EnvironmentObject var invites: InviteRedemptionModel
    @State private var showEditAccount = false
    @State private var showInviteCodeEntry = false
    /// Handed to `invites` once the entry sheet has gone, so the confirmation
    /// it leads to is not presented over a sheet that is still dismissing.
    @State private var enteredInviteCode: String?
    @State private var stagingIsLoading = false
    @State private var stagingError: String?
    @State private var stagingDebugSecret = ""
    @StateObject private var accountDeletion = AccountDeletionModel()
    @State private var showDeleteConfirmation = false
    @State private var showAppleReauthentication = false
    // Global weight-unit preference, set once here instead of on every logging
    // screen. Read by the workout modes via the same @AppStorage key.
    @AppStorage("weightUnit") private var weightUnit = "lb"
    @AppStorage(ReadinessCheckIn.enabledKey) private var readinessCheckInEnabled = true
    @AppStorage(RestNotifications.enabledKey) private var restNotificationsEnabled = true
    @AppStorage(BugReporter.showButtonKey) private var showBugButton = true
    @AppStorage(ScreenTips.enabledKey) private var showTips = true
    /// Show Tips Again was tapped on this visit to Settings.
    @State private var tipsShownAgain = false
    @AppStorage(MuscleMapView.Gender.storageKey) private var muscleMapBody: MuscleMapView.Gender = .male

    var body: some View {
        List {
            if let profile = userSession.profile {
                accountSection(profile)
                publicProfileSection(profile)
                preferencesSection
                integrationsSection
                documentsSection
                equipmentSection
                adminSection
                aboutSection
            }
            stagingSection
            signOutSection
        }
        .navigationTitle("Settings")
        .bugReportToolbarItem()
        .navigationBarTitleDisplayMode(.inline)
        .onDisappear { tipsShownAgain = false }
        .sheet(isPresented: $showInviteCodeEntry, onDismiss: {
            if let code = enteredInviteCode {
                enteredInviteCode = nil
                invites.setPending(code)
            }
        }) {
            InviteCodeEntrySheet { enteredInviteCode = $0 }
        }
        .sheet(isPresented: $showEditAccount) {
            if let profile = userSession.profile {
                EditAccountView(
                    initialName: profile.name,
                    initialEmail: profile.email,
                    initialTrainingStart: profile.resistanceTrainingStartedOn
                )
            }
        }
        .confirmationDialog(
            "Delete Account?",
            isPresented: $showDeleteConfirmation,
            titleVisibility: .visible
        ) {
            Button("Delete Account", role: .destructive) {
                Task {
                    await accountDeletion.delete()
                    showAppleReauthentication = accountDeletion.needsAppleReauthentication
                }
            }
            Button("Cancel", role: .cancel) {}
        } message: {
            Text("This permanently deletes your account and private data. This action cannot be undone.")
        }
        .alert(
            "Account Not Deleted",
            isPresented: Binding(
                get: { accountDeletion.errorMessage != nil },
                set: { if !$0 { accountDeletion.clearError() } }
            )
        ) {
            Button("Try Again") {
                Task {
                    await accountDeletion.delete()
                    showAppleReauthentication = accountDeletion.needsAppleReauthentication
                }
            }
            Button("Cancel", role: .cancel) { accountDeletion.clearError() }
        } message: {
            Text(accountDeletion.errorMessage ?? "")
        }
        .sheet(isPresented: $showAppleReauthentication) {
            AppleDeletionReauthenticationView {
                showAppleReauthentication = false
                await accountDeletion.retryAfterAppleReauthentication()
            }
            .environmentObject(authManager)
        }
        .task {
            accountDeletion.configureTeardown {
                await userSession.signOut(authManager: authManager, keepingWorkoutDraft: false)
            }
        }
    }

    private func accountSection(_ profile: UserProfile) -> some View {
        Section("Account") {
            LabeledContent("Name", value: profile.name)
            LabeledContent("Email", value: profile.email)
            Button {
                showEditAccount = true
            } label: {
                Label("Edit Account", systemImage: "pencil")
            }
            .accessibilityIdentifier("editAccountButton")
            Button {
                showInviteCodeEntry = true
            } label: {
                Label("Have an Invite Code?", systemImage: "ticket")
            }
            .accessibilityIdentifier("profileInviteCodeButton")
        }
    }

    private func publicProfileSection(_ profile: UserProfile) -> some View {
        Section("Public Profile") {
            NavigationLink {
                EditPublicProfileView(profile: profile)
            } label: {
                Label(profile.handle == nil ? "Set Up Public Profile" : "Edit Public Profile",
                      systemImage: "person.crop.circle")
            }
            .accessibilityIdentifier("settingsPublicProfileLink")
            NavigationLink {
                FollowListView(userID: profile.id, kind: .followers)
            } label: {
                Label("Followers", systemImage: "person.2")
            }
            .accessibilityIdentifier("settingsFollowersLink")
            NavigationLink {
                FollowListView(userID: profile.id, kind: .following)
            } label: {
                Label("Following", systemImage: "person.2.wave.2")
            }
            .accessibilityIdentifier("settingsFollowingLink")
            NavigationLink {
                BlockedUsersView()
            } label: {
                Label("Blocked", systemImage: "hand.raised")
            }
            .accessibilityIdentifier("blockedUsersLink")
        }
    }

    private var preferencesSection: some View {
        Section {
            Picker("Weight Units", selection: $weightUnit) {
                Text("lb").tag("lb")
                Text("kg").tag("kg")
            }
            Picker("Body Shown on Muscle Maps", selection: $muscleMapBody) {
                ForEach(MuscleMapView.Gender.allCases, id: \.self) { body in
                    Text(body.title).tag(body)
                }
            }
            Toggle("Pre-Workout Check-In", isOn: $readinessCheckInEnabled)
            Toggle("Rest Notifications", isOn: $restNotificationsEnabled)
                .accessibilityIdentifier("restNotificationsToggle")
            // Social pushes are for everyone.
            NavigationLink {
                NotificationSettingsView()
            } label: {
                Label("Notifications", systemImage: "bell.badge")
            }
            .accessibilityIdentifier("notificationSettingsLink")
            Toggle("Show Bug Button", isOn: $showBugButton)
            Toggle("Show Tips", isOn: $showTips)
                .accessibilityIdentifier("showTipsToggle")
            Button(tipsShownAgain ? "Tips will show again" : "Show Tips Again") {
                ScreenTips.showAgain()
                tipsShownAgain = true
                UIAccessibility.post(notification: .announcement, argument: "Tips will show again")
            }
            .disabled(!showTips)
            .accessibilityIdentifier("showTipsAgainButton")
        } header: {
            Text("Preferences")
        } footer: {
            Text("Pre-Workout Check-In asks about sleep, soreness and energy when a workout starts; every question is optional. Rest Notifications tell you when a rest is over while the app is in the background. The bug button in the top bar of every screen reports a problem. Tips point out a screen's controls the first time you see it, and Show Tips Again brings back the ones you've already seen.")
        }
    }

    private var integrationsSection: some View {
        Section {
            NavigationLink {
                IntegrationsView()
            } label: {
                Label("Integrations", systemImage: AppIcon.integrations.systemImage)
            }
            .accessibilityIdentifier("integrationsLink")
        }
    }

    private var documentsSection: some View {
        Section("Health Documents") {
            NavigationLink {
                UserDocumentsView()
            } label: {
                Label("My Documents", systemImage: "doc.text.fill")
            }
        }
    }

    private var equipmentSection: some View {
        Section("Equipment") {
            NavigationLink {
                GymManagementView()
            } label: {
                Label("My Gyms", systemImage: AppIcon.gym.systemImage)
            }
            NavigationLink {
                BandTypeManagementView()
            } label: {
                Label("My Bands", systemImage: AppIcon.band.systemImage)
            }
            NavigationLink {
                MachineTypeManagementView()
            } label: {
                Label("My Machines", systemImage: AppIcon.machine.systemImage)
            }
            NavigationLink {
                PlateSettingsView()
            } label: {
                Label("Bar & Plates", systemImage: AppIcon.weightType.systemImage)
            }
        }
    }

    @ViewBuilder
    private var adminSection: some View {
        if userSession.isAdmin {
            Section("Admin") {
                NavigationLink {
                    CatalogReviewQueueView()
                } label: {
                    HStack {
                        Label("Review Queue", systemImage: AppIcon.reviewQueue.systemImage)
                        Spacer()
                        if userSession.pendingAdminReviewCount > 0 {
                            Text("\(userSession.pendingAdminReviewCount)")
                                .font(.caption.bold())
                                .foregroundStyle(Color.Theme.onTint)
                                .padding(.horizontal, 7)
                                .padding(.vertical, 3)
                                .background(Color.Theme.danger)
                                .clipShape(Capsule())
                        }
                    }
                }
                NavigationLink {
                    CatalogFlagReviewView()
                } label: {
                    Label("Flag Review", systemImage: "flag")
                }
                NavigationLink {
                    AdminUsersView()
                } label: {
                    Label("Users", systemImage: "person.2")
                }
                .accessibilityIdentifier("admin-users-link")
                NavigationLink {
                    UserReportReviewView()
                } label: {
                    Label("User Reports", systemImage: "person.crop.circle.badge.exclamationmark")
                }
                NavigationLink {
                    CoachProfileReviewView()
                } label: {
                    Label("Coach Listings", systemImage: "person.crop.rectangle.stack")
                }
                NavigationLink {
                    CatalogMovementAdminView()
                } label: {
                    Label("Movements", systemImage: AppIcon.movement.systemImage)
                }
                NavigationLink {
                    CatalogMachineAdminView()
                } label: {
                    Label("Machines", systemImage: AppIcon.machine.systemImage)
                }
                NavigationLink {
                    CatalogBandAdminView()
                } label: {
                    Label("Bands", systemImage: AppIcon.band.systemImage)
                }
                NavigationLink {
                    WeightTypeAdminView()
                } label: {
                    Label("Weight Types", systemImage: AppIcon.weightType.systemImage)
                }
            }
        }
    }

    private var aboutSection: some View {
        Section("About") {
            Link(destination: LegalLinks.privacyPolicy) {
                Label("Privacy Policy", systemImage: "hand.raised")
            }
            Link(destination: LegalLinks.terms) {
                Label("Terms", systemImage: "doc.text")
            }
            Link(destination: LegalLinks.support) {
                Label("Support", systemImage: "questionmark.circle")
            }
            // While the bug button is hidden, this is the way to report.
            if !showBugButton {
                Button {
                    BugReporter.shared.present()
                } label: {
                    Label("Report a Problem", systemImage: "ladybug")
                }
                .accessibilityIdentifier("reportProblemRow")
            }
        }
    }

    @ViewBuilder
    private var stagingSection: some View {
        if AppEnvironment.current.isStaging {
            Section("Impersonate (staging)") {
                SecureField("Staging access secret", text: $stagingDebugSecret)
                    .textContentType(.password)
                    .textInputAutocapitalization(.never)
                    .autocorrectionDisabled()
                if userSession.isImpersonating {
                    Button("Return to My Account", role: .destructive) {
                        Task { await userSession.stopImpersonating() }
                    }
                    .disabled(stagingIsLoading)
                }
                ForEach(UserSession.stagingDebugPersonas, id: \.self) { persona in
                    Button {
                        stagingIsLoading = true
                        stagingError = nil
                        Task {
                            do {
                                try await userSession.impersonate(persona: persona, debugSecret: stagingDebugSecret)
                            } catch {
                                stagingError = error.localizedDescription
                            }
                            stagingIsLoading = false
                        }
                    } label: {
                        HStack {
                            Text(persona.capitalized).foregroundStyle(.primary)
                            Spacer()
                            if userSession.profile?.email == "persona.\(persona)@staging.internal" {
                                Image(systemName: "checkmark").foregroundStyle(.secondary)
                            }
                        }
                    }
                    .disabled(stagingDebugSecret.isEmpty || stagingIsLoading || userSession.profile?.email == "persona.\(persona)@staging.internal")
                }
                NavigationLink {
                    ImpersonateUserPickerView(debugSecret: stagingDebugSecret)
                } label: {
                    Text("All Users…").foregroundStyle(.primary)
                }
                .disabled(stagingDebugSecret.isEmpty || stagingIsLoading)
                if let stagingError {
                    Text(stagingError)
                        .font(.caption)
                        .foregroundStyle(Color.Theme.danger)
                }
            }
        }
    }

    private var signOutSection: some View {
        Section {
            Button("Sign Out", role: .destructive) {
                Task { await userSession.signOut(authManager: authManager) }
            }
            Button("Delete Account", role: .destructive) {
                showDeleteConfirmation = true
            }
            .disabled(accountDeletion.isDeleting)
        }
    }
}

private struct AppleDeletionReauthenticationView: View {
    @EnvironmentObject var authManager: AuthManager
    @Environment(\.dismiss) private var dismiss
    @State private var errorMessage: String?
    @State private var isWorking = false

    let onSuccess: () async -> Void

    var body: some View {
        VStack(spacing: 20) {
            Text("Reauthenticate with Apple")
                .font(.title2.bold())
            Text("Apple requires a fresh sign-in before your account can be deleted.")
                .multilineTextAlignment(.center)
                .foregroundStyle(.secondary)
            if let errorMessage {
                Text(errorMessage)
                    .font(.caption)
                    .foregroundStyle(Color.Theme.danger)
            }
            SignInWithAppleButton(.continue) { request in
                request.requestedScopes = []
            } onCompletion: { result in
                handle(result)
            }
            .signInWithAppleButtonStyle(.black) // theme: exempt — Apple's button style, not a colour
            .frame(height: 50)
            .disabled(isWorking)
            Button("Cancel", role: .cancel) { dismiss() }
        }
        .padding()
    }

    private func handle(_ result: Result<ASAuthorization, Error>) {
        switch result {
        case .success(let authorization):
            guard let credential = authorization.credential as? ASAuthorizationAppleIDCredential,
                  let identityData = credential.identityToken,
                  let identityToken = String(data: identityData, encoding: .utf8),
                  let codeData = credential.authorizationCode,
                  let authorizationCode = String(data: codeData, encoding: .utf8),
                  !authorizationCode.isEmpty else {
                errorMessage = "Apple did not return complete authorization credentials."
                return
            }
            isWorking = true
            Task {
                do {
                    try await authManager.authenticate(
                        identityToken: identityToken,
                        authorizationCode: authorizationCode,
                        appleUserIdentifier: credential.user
                    )
                    dismiss()
                    await onSuccess()
                } catch {
                    errorMessage = "Reauthentication failed. Please try again."
                }
                isWorking = false
            }
        case .failure:
            errorMessage = "Reauthentication failed. Please try again."
        }
    }
}

// MARK: - Edit account sheet

private struct EditAccountView: View {
    @EnvironmentObject var userSession: UserSession
    @Environment(\.dismiss) private var dismiss

    @State private var name: String
    @State private var email: String
    @State private var isSubmitting = false
    @State private var errorMessage: String?
    @State private var knowsTrainingStart: Bool
    @State private var trainingStart: Date
    private let initialTrainingStart: String?

    init(initialName: String, initialEmail: String, initialTrainingStart: String? = nil) {
        _name = State(initialValue: initialName)
        _email = State(initialValue: initialEmail)
        let start = initialTrainingStart.flatMap(TrainingStartDate.date(from:))
        _knowsTrainingStart = State(initialValue: start != nil)
        _trainingStart = State(initialValue: start ?? Date())
        self.initialTrainingStart = initialTrainingStart
    }

    /// The training start to save, as the API's "yyyy-MM-dd", or nil to clear it.
    private var trainingStartValue: String? {
        knowsTrainingStart ? TrainingStartDate.string(from: trainingStart) : nil
    }

    private var isValid: Bool {
        !name.trimmingCharacters(in: .whitespaces).isEmpty &&
        !email.trimmingCharacters(in: .whitespaces).isEmpty
    }

    var body: some View {
        NavigationStack {
            Form {
                Section("Account") {
                    TextField("Name", text: $name)
                        .textContentType(.name)
                    TextField("Email", text: $email)
                        .textContentType(.emailAddress)
                        .keyboardType(.emailAddress)
                        .autocapitalization(.none)
                }

                Section {
                    Toggle("I know when I started lifting", isOn: $knowsTrainingStart)
                    if knowsTrainingStart {
                        DatePicker("Started resistance training", selection: $trainingStart,
                                   in: ...Date(), displayedComponents: .date)
                    }
                } header: {
                    Text("Training")
                } footer: {
                    Text("Adaptive workouts change your loads more cautiously in your first year of training. Without a date, the app assumes you are new to lifting.")
                }

                if let errorMessage {
                    Section { Text(errorMessage).foregroundStyle(Color.Theme.danger) }
                }
            }
            .navigationTitle("Edit Account")
            .bugReportToolbarItem()
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .topBarLeading) {
                    Button("Cancel") { dismiss() }
                }
                ToolbarItem(placement: .topBarTrailing) {
                    Button("Save") { submit() }
                        .disabled(!isValid || isSubmitting)
                }
            }
        }
    }

    private func submit() {
        isSubmitting = true
        errorMessage = nil
        let trimmedName = name.trimmingCharacters(in: .whitespaces)
        let trimmedEmail = email.trimmingCharacters(in: .whitespaces)

        Task {
            do {
                try await userSession.updateProfile(name: trimmedName, email: trimmedEmail)
                if trainingStartValue != initialTrainingStart {
                    try await userSession.updateTrainingStart(trainingStartValue)
                }
                await MainActor.run { dismiss() }
            } catch {
                await MainActor.run {
                    errorMessage = "Failed to save. Please try again."
                    isSubmitting = false
                }
            }
        }
    }
}
