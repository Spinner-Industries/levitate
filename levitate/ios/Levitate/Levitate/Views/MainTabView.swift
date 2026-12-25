import SwiftUI
import AuthKit
import AuthenticationServices

enum LegalLinks {
    static let privacyPolicy = WebHost.url("/legal/privacy")
    static let terms = WebHost.url("/legal/terms")
    static let support = WebHost.url("/support")
}

struct MainTabView: View {
    @EnvironmentObject var authManager: AuthManager
    @EnvironmentObject var userSession: UserSession
    @EnvironmentObject var invites: InviteRedemptionModel
    @EnvironmentObject var postLinks: PostLinkModel
    @EnvironmentObject var push: PushNotifications
    @Environment(\.scenePhase) private var scenePhase
    @State private var navigation = AppNavigation()
    /// A tapped push's screen that opens in a sheet.
    @State private var notificationSheet: NotificationRoute?

    /// An empty week under --ui-testing-empty-home, for the new-account Home,
    /// and what onboarding's starter step scheduled under the
    /// onboarding stub.
    private static var homeFetchPlan: () async throws -> WeekPlan {
        if OnboardingUITestStub.isEnabled {
            return { OnboardingUITestStub.shared.weekPlan() }
        }
        guard ProcessInfo.processInfo.arguments.contains("--ui-testing-empty-home") else {
            return WeekPlan.fetch
        }
        let emptyWeek: () async throws -> WeekPlan = { WeekPlan(queued: [], scheduled: []) }
        return emptyWeek
    }

    /// Under the onboarding stub, the week's workouts open from the stub with
    /// nothing logged yet, so the first workout tour can start one.
    private static var homeFetchDetail: (String) async throws -> WorkoutDetail {
        if OnboardingUITestStub.isEnabled {
            return { OnboardingUITestStub.shared.workoutDetail(id: $0) }
        }
        return { try await APIClient.shared.fetchWorkoutDetail(id: $0) }
    }

    private static var homeFetchLogs: () async throws -> [WorkoutLogSummary] {
        if OnboardingUITestStub.isEnabled {
            let noLogs: () async throws -> [WorkoutLogSummary] = { [] }
            return noLogs
        }
        return { try await APIClient.shared.fetchWorkoutLogs() }
    }

    /// The getting started checklist from the stub under
    /// --ui-testing-getting-started; none under any other UI test launch, so
    /// their Home is as before, nor in App Store captures.
    private static var homeFetchGettingStarted: (() async throws -> GettingStarted)? {
        if GettingStartedUITestStub.isEnabled {
            return { await GettingStartedUITestStub.shared.fetch() }
        }
        if ProcessInfo.processInfo.arguments.contains(where: { $0.hasPrefix("--ui-testing") }) || AppStoreCapture.isActive() {
            return nil
        }
        return { try await APIClient.shared.fetchGettingStarted() }
    }

    private static var homeDismissGettingStarted: () async throws -> GettingStarted {
        if GettingStartedUITestStub.isEnabled {
            return { await GettingStartedUITestStub.shared.dismiss() }
        }
        return { try await APIClient.shared.dismissGettingStarted() }
    }

    /// The Progress overview from a fixture under --ui-testing-progress, or a
    /// new account's under --ui-testing-empty-progress.
    private static var progressFetch: (String, ReportWeekStart) async throws -> ProgressOverviewData {
        let arguments = ProcessInfo.processInfo.arguments
        if arguments.contains("--ui-testing-empty-progress") {
            return { _, _ in .empty }
        }
        if arguments.contains("--ui-testing-progress") {
            return { _, _ in .uiTestFixture }
        }
        return { try await ProgressOverview.fetch(weightUnit: $0, weekStart: $1) }
    }

    var body: some View {
        tabContent
    }

    private var tabContent: some View {
        TabView(selection: $navigation.selectedTab) {
            NavigationStack {
                HomeView(fetchPlan: Self.homeFetchPlan, fetchDetail: Self.homeFetchDetail, fetchLogs: Self.homeFetchLogs,
                         fetchGettingStarted: Self.homeFetchGettingStarted,
                         dismissGettingStarted: Self.homeDismissGettingStarted)
                    .diagnosticsScreen("Home")
            }
            .tabItem { Label("Home", systemImage: AppIcon.home.systemImage) }
            .tag(AppNavigation.Tab.home)

            NavigationStack {
                TrainView()
                    .diagnosticsScreen("Train")
                    .navigationTitle("Train")
                    .bugReportToolbarItem()
                    .navigationBarTitleDisplayMode(Theme.TypeScale.screenTitle)
            }
            .tabItem { Label("Train", systemImage: AppIcon.train.systemImage) }
            .tag(AppNavigation.Tab.train)

            NavigationStack {
                ProgressOverviewView(fetch: Self.progressFetch)
                    .diagnosticsScreen("Progress")
            }
            .tabItem { Label("Progress", systemImage: AppIcon.progress.systemImage) }
            .tag(AppNavigation.Tab.progress)

            NavigationStack {
                MarketplaceView()
                    .diagnosticsScreen("Library")
                    .navigationTitle("Library")
                    .bugReportToolbarItem()
                    .navigationBarTitleDisplayMode(Theme.TypeScale.screenTitle)
            }
            .tabItem { Label("Library", systemImage: AppIcon.library.systemImage) }
            .tag(AppNavigation.Tab.library)

            NavigationStack {
                ProfileView()
                    .diagnosticsScreen("Profile")
            }
            .tabItem { Label("Profile", systemImage: AppIcon.profile.systemImage) }
            .tag(AppNavigation.Tab.profile)
            .badge(userSession.pendingFollowRequestCount)
        }
        .environment(navigation)
        .task { await userSession.loadPendingFollowRequestCount() }
        // The tabs show only once the user is signed in with Terms accepted
        // and onboarding done, so this is when the API takes an invite.
        .task(id: invites.pendingCode) { await redeemPendingInvite() }
        .onChange(of: scenePhase) { _, newPhase in
            if newPhase == .active {
                Task { await redeemPendingInvite() }
            }
        }
        .sheet(isPresented: redeemedBinding) {
            if case .redeemed(let redeemed) = invites.state {
                InviteRedeemedView(redeemed: redeemed) { invites.dismiss() }
            }
        }
        .alert("Invite", isPresented: failedBinding, presenting: inviteFailure) { _ in
            Button("OK") { invites.dismiss() }
        } message: { message in
            Text(message)
        }
        // A share-card link opens its post over whatever tab is showing.
        .sheet(item: $postLinks.pending) { link in
            LinkedPostView(postID: link.id)
        }
        // A together join link or invite push opens the lobby.
        .sheet(item: $postLinks.pendingTogether) { target in
            TogetherFlowView(target: target)
        }
        // Push: the tabs show only once someone is signed in, so this
        // is when a token reaches the API, and when a tapped push can open.
        .task { await push.registerIfAuthorized() }
        .onChange(of: push.pendingRoute, initial: true) { _, route in
            guard let route else { return }
            push.pendingRoute = nil
            open(route)
        }
        .sheet(item: $notificationSheet) { route in
            NotificationDestinationView(route: route)
        }
    }

    /// A post opens as a share-card link does; a sent workout on Train, where
    /// the inbox is; a together invite in its lobby; anything else in a sheet
    /// over the tabs.
    private func open(_ route: NotificationRoute) {
        switch route {
        case .post(let id):
            postLinks.pending = LinkedPost(id: id)
        case .shareInbox:
            navigation.selectedTab = .train
            navigation.trainTab = .workouts
        case .together(let id):
            postLinks.pendingTogether = .session(id)
        case .profile, .followRequests, .coachConversation, .userReports:
            notificationSheet = route
        }
    }

    private func redeemPendingInvite() async {
        await invites.redeemPending()
    }

    private var redeemedBinding: Binding<Bool> {
        Binding(
            get: { if case .redeemed = invites.state { return true } else { return false } },
            set: { if !$0 { invites.dismiss() } }
        )
    }

    private var inviteFailure: String? {
        if case .failed(let message) = invites.state { return message }
        return nil
    }

    private var failedBinding: Binding<Bool> {
        Binding(
            get: { inviteFailure != nil },
            set: { if !$0 { invites.dismiss() } }
        )
    }

}

// MARK: - Profile sheet

private struct ProfileView: View {
    @EnvironmentObject var authManager: AuthManager
    @EnvironmentObject var userSession: UserSession
    @EnvironmentObject var invites: InviteRedemptionModel
    @State private var showEditProfile = false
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
    @Environment(AppNavigation.self) private var navigation: AppNavigation?
    /// Integrations pushed on request from another tab.
    @State private var showIntegrations = false
    // Global weight-unit preference, set once here instead of on every logging
    // screen. Read by the workout modes via the same @AppStorage key.
    @AppStorage("weightUnit") private var weightUnit = "lb"
    @AppStorage(ReadinessCheckIn.enabledKey) private var readinessCheckInEnabled = true
    @AppStorage(RestNotifications.enabledKey) private var restNotificationsEnabled = true
    @AppStorage(BugReporter.showButtonKey) private var showBugButton = true
    @AppStorage(ScreenTips.enabledKey) private var showTips = true
    /// Show Tips Again was tapped on this visit to Profile.
    @State private var tipsShownAgain = false
    @AppStorage(MuscleMapView.Gender.storageKey) private var muscleMapBody: MuscleMapView.Gender = .male

    /// My Coaches' first load fails under --ui-testing-coach-load-failure
    /// and its retry succeeds, reached through this row.
    private static var coachFetch: (UUID?) async throws -> MyCoaches {
        guard ProcessInfo.processInfo.arguments.contains("--ui-testing-coach-load-failure") else {
            return MyCoaches.fetch
        }
        return { _ in
            try await LoadFailureUITestStub.failOnce(then: MyCoaches(relationships: [], userId: nil))
        }
    }

    var body: some View {
        List {
                if let profile = userSession.profile {
                    // The social layer is for everyone.
                    Section("Public Profile") {
                        PublicProfileHeader(profile: profile)
                        NavigationLink {
                            EditPublicProfileView(profile: profile)
                        } label: {
                            Label(profile.handle == nil ? "Set Up Public Profile" : "Edit Public Profile",
                                  systemImage: "person.crop.circle")
                        }
                        .accessibilityIdentifier("editPublicProfileLink")
                        NavigationLink {
                            FindPeopleView()
                        } label: {
                            Label("Find People", systemImage: "magnifyingglass")
                        }
                        .accessibilityIdentifier("findPeopleLink")
                        NavigationLink {
                            InviteFriendsView()
                        } label: {
                            Label("Invite Friends", systemImage: "envelope.open")
                        }
                        .accessibilityIdentifier("inviteFriendsLink")
                        NavigationLink {
                            FollowRequestsView()
                        } label: {
                            LabeledContent {
                                if userSession.pendingFollowRequestCount > 0 {
                                    Text("\(userSession.pendingFollowRequestCount)")
                                }
                            } label: {
                                Label("Follow Requests", systemImage: "person.badge.clock")
                            }
                        }
                        .accessibilityIdentifier("followRequestsLink")
                        NavigationLink {
                            FollowListView(userID: profile.id, kind: .followers)
                        } label: {
                            Label("Followers", systemImage: "person.2")
                        }
                        .accessibilityIdentifier("ownFollowersLink")
                        NavigationLink {
                            FollowListView(userID: profile.id, kind: .following)
                        } label: {
                            Label("Following", systemImage: "person.2.wave.2")
                        }
                        .accessibilityIdentifier("ownFollowingLink")
                        NavigationLink {
                            BlockedUsersView()
                        } label: {
                            Label("Blocked", systemImage: "hand.raised")
                        }
                        .accessibilityIdentifier("blockedUsersLink")
                    }

                    Section("Account") {
                        LabeledContent("Name", value: profile.name)
                        LabeledContent("Email", value: profile.email)
                        Button {
                            showInviteCodeEntry = true
                        } label: {
                            Label("Have an Invite Code?", systemImage: "ticket")
                        }
                        .accessibilityIdentifier("profileInviteCodeButton")
                    }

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

                    Section("Training") {
                        NavigationLink {
                            FitnessGoalsView()
                        } label: {
                            Label("Goals", systemImage: AppIcon.goals.systemImage)
                        }
                        NavigationLink {
                            MyInjuriesView()
                        } label: {
                            Label("Injuries", systemImage: AppIcon.injuries.systemImage)
                        }
                        NavigationLink {
                            IntegrationsView()
                        } label: {
                            Label("Integrations", systemImage: AppIcon.integrations.systemImage)
                        }
                        .accessibilityIdentifier("integrationsLink")
                    }

                    Section("Health Documents") {
                        NavigationLink {
                            UserDocumentsView()
                        } label: {
                            Label("My Documents", systemImage: "doc.text.fill")
                        }
                    }

                    // Anyone can have a coach; being one is the paid app's.
                    Section("Coaching") {
                        NavigationLink {
                            MyCoachesView(fetchCoaches: Self.coachFetch)
                        } label: {
                            HStack {
                                Label("My Coaches", systemImage: "person.2")
                                Spacer()
                                if userSession.pendingCoachInviteCount > 0 {
                                    Text("\(userSession.pendingCoachInviteCount)")
                                        .font(.caption.bold())
                                        .foregroundStyle(Color.Theme.onTint)
                                        .padding(.horizontal, 7)
                                        .padding(.vertical, 3)
                                        .background(Color.Theme.danger)
                                        .clipShape(Capsule())
                                }
                            }
                        }
                    }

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
                        // While the bug button is hidden, reporting stays one tap away here.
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
            .navigationTitle("Profile")
            .onDisappear { tipsShownAgain = false }
            .bugReportToolbarItem()
            .navigationBarTitleDisplayMode(Theme.TypeScale.screenTitle)
            .toolbar {
                ToolbarItem(placement: .topBarTrailing) {
                    Button("Edit") { showEditProfile = true }
                        .disabled(userSession.profile == nil)
                }
            }
            .sheet(isPresented: $showInviteCodeEntry, onDismiss: {
                if let code = enteredInviteCode {
                    enteredInviteCode = nil
                    invites.setPending(code)
                }
            }) {
                InviteCodeEntrySheet { enteredInviteCode = $0 }
            }
            .sheet(isPresented: $showEditProfile) {
                if let profile = userSession.profile {
                    EditProfileView(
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
            .navigationDestination(isPresented: $showIntegrations) {
                IntegrationsView()
            }
            .onChange(of: navigation?.showsIntegrations, initial: true) { _, _ in
                if navigation?.takeIntegrations() == true { showIntegrations = true }
            }
            .task {
                accountDeletion.configureTeardown {
                    await userSession.signOut(authManager: authManager, keepingWorkoutDraft: false)
                }
                await userSession.loadCoachRelationships()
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

// MARK: - Edit profile sheet

private struct EditProfileView: View {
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
            .navigationTitle("Edit Profile")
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
