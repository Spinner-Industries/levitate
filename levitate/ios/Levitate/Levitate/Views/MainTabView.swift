import SwiftUI
import AuthKit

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
    @State private var navigation = AppNavigation(extensionTabs: AppExtensions.tabs)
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

            ForEach(navigation.extensionTabs) { tab in
                NavigationStack {
                    tab.content()
                        .diagnosticsScreen(tab.title)
                }
                .tabItem { Label(tab.title.description, systemImage: tab.systemImage) }
                .tag(AppNavigation.Tab.extensionTab(tab.id))
            }

            NavigationStack {
                ProgressOverviewView(fetch: Self.progressFetch)
                    .diagnosticsScreen("Progress")
            }
            .tabItem { Label("Progress", systemImage: AppIcon.progress.systemImage) }
            .tag(AppNavigation.Tab.progress)

            if navigation.libraryIsTab {
                NavigationStack {
                    MarketplaceView()
                        .diagnosticsScreen("Library")
                        .navigationTitle("Library")
                        .bugReportToolbarItem()
                        .navigationBarTitleDisplayMode(Theme.TypeScale.screenTitle)
                }
                .tabItem { Label("Library", systemImage: AppIcon.library.systemImage) }
                .tag(AppNavigation.Tab.library)
            }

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

// MARK: - Profile

/// What the user looks at: the header card, the people they know, and their
/// training and coaches. What they set is in `SettingsView`, behind the gear.
private struct ProfileView: View {
    /// A screen opened from the header card, the gear, or another tab.
    private enum Destination: Hashable {
        case settings, editPublicProfile, integrations, library
        case follows(FollowListKind)
    }

    @EnvironmentObject var userSession: UserSession
    @Environment(AppNavigation.self) private var navigation: AppNavigation?
    @StateObject private var header = ProfileHeaderModel()
    @State private var destination: Destination?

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
                if header.showsCard {
                    Section {
                        ProfileHeaderCard(
                            profile: profile,
                            followers: header.count(.followers),
                            following: header.count(.following),
                            onOpenFollows: { destination = .follows($0) },
                            onEdit: { destination = .editPublicProfile }
                        )
                    }
                }

                // The social layer is for everyone.
                Section("Friends") {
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
                }

                Section("Training") {
                    // A button, not a link: `browseLibrary` opens the same
                    // destination, and must not stack a second Library on it.
                    if navigation?.libraryIsTab == false {
                        Button {
                            destination = .library
                        } label: {
                            HStack {
                                Label {
                                    Text("Library")
                                        .foregroundStyle(Color.primary)
                                } icon: {
                                    Image(systemName: AppIcon.library.systemImage)
                                }
                                Spacer()
                                Image(systemName: "chevron.right")
                                    .font(.caption)
                                    .foregroundStyle(.tertiary)
                                    .accessibilityHidden(true)
                            }
                        }
                        .accessibilityIdentifier("libraryLink")
                    }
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
                                PillBadge(text: "\(userSession.pendingCoachInviteCount)", color: Color.Theme.danger, isFilled: true)
                            }
                        }
                    }
                }
            }
        }
        .navigationTitle("Profile")
        .bugReportToolbarItem()
        .navigationBarTitleDisplayMode(Theme.TypeScale.screenTitle)
        .toolbar {
            ToolbarItem(placement: .topBarTrailing) {
                Button {
                    destination = .settings
                } label: {
                    Label("Settings", systemImage: AppIcon.settings.systemImage)
                }
                .accessibilityIdentifier("settingsButton")
            }
        }
        .navigationDestination(item: $destination) { destination in
            switch destination {
            case .settings:
                SettingsView()
                    .diagnosticsScreen("Settings")
            case .editPublicProfile:
                if let profile = userSession.profile {
                    EditPublicProfileView(profile: profile)
                }
            case .follows(let kind):
                if let profile = userSession.profile {
                    FollowListView(userID: profile.id, kind: kind)
                }
            case .integrations:
                IntegrationsView()
            case .library:
                MarketplaceView()
                    .diagnosticsScreen("Library")
                    .navigationTitle("Library")
                    .bugReportToolbarItem()
                    .navigationBarTitleDisplayMode(.inline)
            }
        }
        .onChange(of: navigation?.showsIntegrations, initial: true) { _, _ in
            if navigation?.takeIntegrations() == true { destination = .integrations }
        }
        .onChange(of: navigation?.showsLibrary, initial: true) { _, _ in
            if navigation?.takeLibrary() == true { destination = .library }
        }
        .onAppear { header.refreshWorkoutInProgress() }
        .task { await userSession.loadCoachRelationships() }
        // Again on every return to Profile, since the screens it opens change
        // who follows whom.
        .task(id: userSession.profile?.id) {
            if let userID = userSession.profile?.id { await header.loadCounts(userID: userID) }
        }
    }
}
