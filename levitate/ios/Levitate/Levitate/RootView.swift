import SwiftUI
import AuthKit

struct RootView: View {
    @EnvironmentObject var authManager: AuthManager
    @EnvironmentObject var userSession: UserSession
    @EnvironmentObject var invites: InviteRedemptionModel
    @EnvironmentObject var postLinks: PostLinkModel
    @State private var showInviteCodeEntry = false
    @Environment(\.scenePhase) private var scenePhase
    @StateObject private var profileGate = ProfileGateModel()
    @StateObject private var appUpdateGate = AppUpdateGateModel()
    private let onboardingStub = OnboardingUITestStub.shared
    // Onboarding UI tests start signed in and never touch the keychain.
    @State private var onboardingStubSignedIn = true

    private var isSignedIn: Bool {
        OnboardingUITestStub.isEnabled ? onboardingStubSignedIn : authManager.isSignedIn
    }

    private var isUITesting: Bool {
        ProcessInfo.processInfo.arguments.contains("--ui-testing")
    }

    private var isUITestingAppLeads: Bool {
        ProcessInfo.processInfo.arguments.contains("--ui-testing-app-leads")
            && !ProcessInfo.processInfo.arguments.contains("--ui-testing-app-leads-superset")
            && !ProcessInfo.processInfo.arguments.contains("--ui-testing-app-leads-stopwatch")
    }

    private var isUITestingAppLeadsSuperset: Bool {
        ProcessInfo.processInfo.arguments.contains("--ui-testing-app-leads-superset")
    }

    private var isUITestingAppLeadsStopwatch: Bool {
        ProcessInfo.processInfo.arguments.contains("--ui-testing-app-leads-stopwatch")
    }

    private var isUITestingYouLead: Bool {
        ProcessInfo.processInfo.arguments.contains("--ui-testing-you-lead")
            && !ProcessInfo.processInfo.arguments.contains("--ui-testing-you-lead-superset")
    }

    private var isUITestingYouLeadSuperset: Bool {
        ProcessInfo.processInfo.arguments.contains("--ui-testing-you-lead-superset")
    }

    private var isUITestingYouLeadGuided: Bool {
        ProcessInfo.processInfo.arguments.contains("--ui-testing-you-lead-guided")
    }

    private var isUITestingSectionSettings: Bool {
        ProcessInfo.processInfo.arguments.contains("--ui-testing-section-settings")
    }

    private var isUITestingExerciseList: Bool {
        ProcessInfo.processInfo.arguments.contains("--ui-testing-exercise-list")
    }

    private var isUITestingProfileHistory: Bool {
        ProcessInfo.processInfo.arguments.contains("--ui-testing-profile-history")
    }

    private var isUITestingMuscleDiagram: Bool {
        ProcessInfo.processInfo.arguments.contains("--ui-testing-muscle-diagram")
    }

    private var isUITestingPoseFigure: Bool {
        ProcessInfo.processInfo.arguments.contains("--ui-testing-pose-figure")
    }

    private var isUITestingLaterality: Bool {
        ProcessInfo.processInfo.arguments.contains("--ui-testing-laterality")
    }

    private var isUITestingBugReport: Bool {
        ProcessInfo.processInfo.arguments.contains("--ui-testing-bug-report")
    }

    /// The finish screen with 'Share to Followers', then the Friends feed it
    /// posted to; needs `--ui-testing-social` for the feed stub.
    private var isUITestingFinishShare: Bool {
        ProcessInfo.processInfo.arguments.contains("--ui-testing-finish-share")
    }

    /// 'Send to a Friend' for the signed-in persona's first workout;
    /// needs `--ui-testing-social` for the follow and share stubs.
    private var isUITestingSendWorkout: Bool {
        ProcessInfo.processInfo.arguments.contains("--ui-testing-send-workout")
    }

    private var isUITestingHomePlan: Bool {
        ProcessInfo.processInfo.arguments.contains("--ui-testing-home-plan")
    }

    private var isUITestingMovementCatalog: Bool {
        ProcessInfo.processInfo.arguments.contains("--ui-testing-movement-catalog")
    }

    /// The exercise editor for an exercise with a linked and an unlinked
    /// alternative (#158).
    private var isUITestingExerciseAlternatives: Bool {
        ProcessInfo.processInfo.arguments.contains("--ui-testing-exercise-alternatives")
    }

    var body: some View {
        Group {
            // Replace the app rather than overlay it: drawn on top, the TabView
            // underneath stayed in the accessibility tree, so VoiceOver could
            // still reach the tabs behind a "blocking" screen.
            // .accessibilityHidden doesn't reach TabView's UIKit tab bar.
            if let appStoreURL = appUpdateGate.appStoreURL {
                UpdateRequiredView(appStoreURL: appStoreURL)
            } else {
                appContent
            }
        }
        // The bug reporter screenshots and presents over this window.
        .background(AppWindowReader { BugReporter.shared.attach(to: $0) })
        // Invite and share-card links: a universal link arrives as
        // a browsing activity; onOpenURL covers a link handed over any other
        // way. An invite code waits in the keychain until MainTabView can
        // redeem it; a post waits in memory until MainTabView can open it.
        .onOpenURL { capture($0) }
        .onContinueUserActivity(NSUserActivityTypeBrowsingWeb) { activity in
            if let url = activity.webpageURL { capture(url) }
        }
        .task {
            await appUpdateGate.refresh()
            await retryQueuedReports()
        }
        .onChange(of: scenePhase) { _, newPhase in
            if newPhase == .active {
                Task {
                    await appUpdateGate.refresh()
                    await retryQueuedReports()
                }
            }
        }
    }

    private func capture(_ url: URL) {
        invites.capture(url)
        postLinks.capture(url)
    }

    /// Sends any bug or crash report, or activity made offline, that couldn't
    /// be sent when it was made, and what changed in Apple Health. Crash
    /// reports from before sign-in wait here until someone signs in.
    private func retryQueuedReports() async {
        guard authManager.isSignedIn else { return }
        await BugReportQueue.shared.retryPending()
        await CrashReportQueue.shared.retryPending()
        await ActivityQueue.shared.retryPending()
        await AppleHealthSync.shared.syncIfConnected()
    }

    private var appContent: some View {
        Group {
            if isUITestingLaterality {
                LateralityRowUITestHost()
            } else if isUITestingFinishShare {
                FinishShareUITestHost()
            } else if isUITestingSendWorkout, let workout = WorkoutShareUITestStub.shared.library().personalized.first {
                Color.clear.sheet(isPresented: .constant(true)) {
                    SendWorkoutSheet(workoutID: workout.id, workoutName: workout.name,
                                     ownID: SocialUITestStub.shared.signedInProfile.id)
                }
            } else if isUITestingBugReport {
                Color.clear.sheet(isPresented: .constant(true)) {
                    BugReportSheet(
                        screenshot: .uiTestScreenshot,
                        screenshotJPEG: BugReportScreenshot.encode(.uiTestScreenshot),
                        onClose: {}
                    )
                }
            } else if isUITestingExerciseAlternatives {
                EditWorkoutExerciseView(workoutId: "fixture-workout", exercise: .uiTestWithAlternatives,
                                        sections: [.uiTestMain], onSaved: { _ in })
            } else if isUITestingMovementCatalog {
                Color.clear.sheet(isPresented: .constant(true)) {
                    CatalogBrowserSheet(title: "Movement Catalog") {
                        MovementsView(fetchMovements: { [.uiTestHipHinge, .uiTestBenchPress] })
                    }
                }
            } else if isUITestingPoseFigure {
                PoseFigureUITestHost()
            } else if isUITestingMuscleDiagram {
                List {
                    MuscleDiagramSection(movement: .uiTestHipHinge)
                }
            } else if isUITestingProfileHistory {
                NavigationStack {
                    WorkoutHistoryView(logs: WorkoutLogSummary.uiTestFixtures)
                        .navigationTitle("History")
                        .bugReportToolbarItem()
                }
            } else if isUITestingHomePlan {
                HomePlanUITestHost()
            } else if let screen = LoadFailureUITestStub.screen {
                LoadFailureUITestHost(screen: screen)
            } else if isUITestingYouLeadGuided {
                WorkoutModeView(
                    workout: .uiTestFixture,
                    sections: [.uiTestMain, .uiTestGuidedFinisher],
                    initialExercises: WorkoutExercise.uiTestGuidedFixtures,
                    onFinished: {}
                )
            } else if isUITestingSectionSettings {
                // Section Settings saves locally, as the API would answer.
                EditWorkoutView(
                    workoutId: "fixture-workout", initialName: "Fixture Workout", initialSessionMode: "youLead",
                    initialRestDuration: 60, initialSetupDuration: 0, initialSportId: nil, initialNotes: nil,
                    initialSections: [.uiTestMain, .uiTestFinisher],
                    onSectionsChanged: { _ in },
                    updateSection: { _, sectionId, name, isOptional, sessionMode in
                        let sortOrder = [WorkoutSection.uiTestMain, .uiTestFinisher]
                            .first { $0.id == sectionId }?.sortOrder ?? 0
                        return WorkoutSection(id: sectionId, name: name, sortOrder: sortOrder,
                                              isOptional: isOptional, sessionMode: sessionMode)
                    },
                    onSaved: { _ in }
                )
            } else if isUITestingExerciseList {
                ExercisePickerView(publicExercises: Exercise.uiTestFixtures, onSelected: { _ in })
            } else if isUITestingYouLeadSuperset {
                WorkoutModeView(
                    workout: .uiTestFixture,
                    sections: [.uiTestMain],
                    initialExercises: WorkoutExercise.uiTestSupersetFixtures,
                    initialSupersets: [.uiTestSupersetFixture],
                    onFinished: {}
                )
            } else if isUITestingAppLeadsSuperset {
                AppLeadsModeView(
                    workout: .uiTestFixture,
                    sections: [.uiTestMain],
                    initialExercises: WorkoutExercise.uiTestSupersetFixtures,
                    initialSupersets: [.uiTestSupersetFixture],
                    onFinished: {}
                )
            } else if isUITestingAppLeadsStopwatch {
                AppLeadsModeView(
                    workout: .uiTestFixture,
                    sections: [.uiTestMain],
                    initialExercises: WorkoutExercise.uiTestStopwatchFixtures,
                    initialSupersets: [],
                    onFinished: {}
                )
            } else if isUITestingAppLeads {
                AppLeadsModeView(
                    workout: .uiTestFixture,
                    sections: [.uiTestMain],
                    initialExercises: WorkoutExercise.uiTestFixtures,
                    initialSupersets: [],
                    onFinished: {}
                )
            } else if isUITestingYouLead {
                WorkoutModeView(
                    workout: .uiTestFixture,
                    sections: [.uiTestMain],
                    initialExercises: WorkoutExercise.uiTestFixtures,
                    onFinished: {}
                )
            } else if isUITesting && !OnboardingUITestStub.isEnabled {
                MainTabView()
            } else if isSignedIn {
                profileGateContent
                    .task(id: isSignedIn) {
                        await validateAuth()
                    }
                    .onChange(of: scenePhase) { _, newPhase in
                        if newPhase == .active {
                            Task { await validateAuth() }
                        }
                    }
            } else {
                VStack(spacing: 20) {
                    SignInView(
                        appName: "Levitate",
                        tagline: "Lift. Grow. Repeat.",
                        iconName: "figure.strengthtraining.traditional"
                    )
                    if UserSession.canUseReviewPersonaLogin(in: AppEnvironment.current) {
                        ReviewPersonaLoginView()
                    }
                    if let code = invites.pendingCode {
                        Text("Invite \(code) will be redeemed after you sign in.")
                            .font(.footnote)
                            .foregroundStyle(.secondary)
                            .multilineTextAlignment(.center)
                            .accessibilityIdentifier("pendingInviteNote")
                    } else {
                        Button("Have an invite code?") { showInviteCodeEntry = true }
                            .font(.footnote)
                            .accessibilityIdentifier("haveInviteCodeButton")
                    }
                }
                .sheet(isPresented: $showInviteCodeEntry) {
                    InviteCodeEntrySheet { invites.setPending($0) }
                }
            }
        }
    }

    @ViewBuilder
    private var profileGateContent: some View {
        switch profileGate.state {
        case .loading:
            ProgressView("Loading your profile…")
                .frame(maxWidth: .infinity, maxHeight: .infinity)
        case .failed:
            VStack(spacing: 20) {
                Image(systemName: "exclamationmark.triangle")
                    .font(.largeTitle)
                    .foregroundStyle(Color.Theme.warning)
                Text("We couldn't load your profile.")
                    .font(.headline)
                Button("Retry") {
                    Task { await validateAuth() }
                }
                .buttonStyle(.borderedProminent)
                Button("Sign Out", role: .destructive) {
                    Task { await signOut() }
                }
            }
            .frame(maxWidth: .infinity, maxHeight: .infinity)
            .padding()
        case .loaded(let profile):
            if profile.suspendedAt != nil {
                VStack(spacing: 20) {
                    Image(systemName: "person.crop.circle.badge.exclamationmark")
                        .font(.largeTitle)
                        .foregroundStyle(Color.Theme.warning)
                    Text("Account Suspended")
                        .font(.headline)
                    Text(profile.suspensionReason ?? "Your account has been suspended.")
                        .multilineTextAlignment(.center)
                    Link("Contact Support to Appeal", destination: LegalLinks.support)
                        .buttonStyle(.borderedProminent)
                    Button("Sign Out", role: .destructive) {
                        Task { await signOut() }
                    }
                }
                .frame(maxWidth: .infinity, maxHeight: .infinity)
                .padding()
            } else {
                // One cover for Terms and then onboarding, so accepting Terms
                // swaps its content rather than dismissing one cover and
                // presenting another. The tabs mount once onboarding ends, so
                // Home's first load sees the week the starter step scheduled.
                Group {
                    if profile.termsAcceptedAt != nil && !profileGate.requiresOnboarding {
                        MainTabView()
                    } else {
                        Color(.systemBackground)
                            .ignoresSafeArea()
                    }
                }
                .fullScreenCover(isPresented: gateCoverBinding) {
                    if profileGate.requiresTerms {
                        TermsAcceptanceView(
                            onAccept: {
                                let updated = OnboardingUITestStub.isEnabled
                                    ? try await onboardingStub.acceptTerms()
                                    : try await userSession.acceptTerms()
                                profileGate.setLoaded(updated)
                            },
                            onDecline: { await signOut() }
                        )
                    } else {
                        OnboardingView(
                            profile: profile,
                            starter: OnboardingUITestStub.isEnabled ? onboardingStub.starterService : .live
                        ) { answers in
                            await profileGate.finishOnboarding(answers, submit: submitOnboarding)
                        }
                    }
                }
            }
        }
    }

    private var gateCoverBinding: Binding<Bool> {
        Binding(
            get: { profileGate.requiresTerms || profileGate.requiresOnboarding },
            set: { _ in }
        )
    }

    /// Saves onboarding answers: the training start when it changed, then the
    /// focus and completion.
    private func submitOnboarding(_ answers: OnboardingAnswers, current: UserProfile) async throws -> UserProfile {
        if OnboardingUITestStub.isEnabled {
            if answers.needsTrainingStartUpdate(current: current.resistanceTrainingStartedOn) {
                _ = try await onboardingStub.setTrainingStart(answers.trainingStart)
            }
            let updated = try await onboardingStub.setOnboarding(trainingFocus: answers.focus, completed: true)
            userSession.profile = updated
            return updated
        }
        if answers.needsTrainingStartUpdate(current: current.resistanceTrainingStartedOn) {
            try await userSession.updateTrainingStart(answers.trainingStart)
        }
        return try await userSession.updateOnboarding(trainingFocus: answers.focus, completed: true)
    }

    private func validateAuth() async {
        if OnboardingUITestStub.isEnabled {
            await profileGate.load {
                let profile = try await onboardingStub.fetchProfile()
                userSession.profile = profile
                return profile
            }
            await profileGate.retryPendingOnboarding(submit: submitOnboarding)
            return
        }
        await profileGate.load {
            do {
                try await userSession.loadFromAPI()
            } catch APIError.httpError(let statusCode, _) where statusCode == 401 {
                await userSession.signOut(authManager: authManager, sessionExpired: true)
                throw APIError.httpError(401, "Unauthorized")
            }
            guard let profile = userSession.profile else {
                throw ProfileLoadError.missingProfile
            }
            return profile
        }
        // Reports held through a 401 were released by loadFromAPI.
        await retryQueuedReports()
        await profileGate.retryPendingOnboarding(submit: submitOnboarding)
    }

    private func signOut() async {
        if OnboardingUITestStub.isEnabled {
            await profileGate.signOut { onboardingStubSignedIn = false }
            return
        }
        await profileGate.signOut {
            await userSession.signOut(authManager: authManager)
        }
    }
}

private enum ProfileLoadError: Error {
    case missingProfile
}

// MARK: - UI Test Fixtures

/// A form with one laterality row that can pin a side, as in Edit Workout Exercise.
private struct LateralityRowUITestHost: View {
    @State private var laterality = Laterality.bilateral

    var body: some View {
        Form {
            LateralityRow(laterality: $laterality, allowsSingleSide: true)
        }
    }
}

/// A session's finish screen for a log the feed stub knows; Done leads to the
/// Friends feed, where a shared session shows up.
private struct FinishShareUITestHost: View {
    @State private var finished = false
    @StateObject private var feed = FriendsFeedModel()
    @StateObject private var board = WeeklyBoardModel()

    var body: some View {
        NavigationStack {
            if finished {
                FriendsFeedView(model: feed, board: board)
                    .navigationTitle("Friends")
                    .bugReportToolbarItem()
            } else {
                WorkoutCompletionView(
                    workoutName: "UI Test Workout",
                    durationSeconds: 3000,
                    setCount: 12,
                    savedLogIDs: [FeedUITestStub.finishLogID],
                    // With the together stub, a session trained with Pat.
                    togetherSessionID: TogetherUITestStub.isEnabled ? TogetherUITestStub.patSessionID : nil
                ) {
                    finished = true
                }
            }
        }
    }
}

/// Home with one You Lead workout scheduled today (reported as wrong), its
/// detail served from the fixture, and one queued workout whose repeat
/// and remove calls succeed. A mode remembered by an earlier run is
/// cleared first. `UI_TEST_HOME_TODAY` changes today: `none` schedules nothing,
/// `done` has the workout logged, and `two` adds a second one.
private struct HomePlanUITestHost: View {
    init() {
        UserDefaults.standard.removeObject(forKey: SessionModeMemory.keyPrefix + WorkoutDetail.uiTestYouLead.rootId)
    }

    var body: some View {
        NavigationStack {
            HomeView(
                fetchPlan: { WeekPlan(queued: [.uiTestMobilityFlow], scheduled: Self.scheduled) },
                fetchSummaries: {
                    [ScheduledWorkout.uiTestToday.id: PlannedWorkoutSummary(exerciseCount: 2, estimatedSeconds: 45 * 60)]
                },
                fetchDetail: { _ in .uiTestYouLead },
                fetchLogs: { [] },
                deleteQueued: { _ in },
                updateQueued: { $0 },
                fetchGettingStarted: nil
            )
        }
    }

    private static var scheduled: [ScheduledWorkout] {
        let today = ScheduledWorkout.uiTestToday
        switch ProcessInfo.processInfo.environment["UI_TEST_HOME_TODAY"] {
        case "none":
            return []
        case "done":
            var done = today
            done.completed = true
            return [done]
        case "two":
            return [today, .uiTestTodaySecond]
        default:
            return [today]
        }
    }
}

extension ScheduledWorkout {
    static var uiTestTodaySecond: ScheduledWorkout {
        ScheduledWorkout(
            id: "fixture-scheduled-second", workoutId: "fixture-workout", workoutName: "Evening Session",
            enrollmentId: nil, weekNumber: nil, dayInWeek: nil, date: uiTestToday.date,
            notes: nil, flagReason: nil, flagNote: nil,
            createdAt: "2026-01-01T00:00:00Z", updatedAt: "2026-01-01T00:00:00Z",
            assignedByCoach: nil, coachName: nil, coachUserId: nil, coachClientRelationshipId: nil
        )
    }

    static var uiTestToday: ScheduledWorkout {
        let today = ScheduleWeek.dayKey(Date())
        return ScheduledWorkout(
            id: "fixture-scheduled", workoutId: "fixture-workout", workoutName: "Test Workout",
            enrollmentId: nil, weekNumber: nil, dayInWeek: nil, date: "\(today)T00:00:00Z",
            notes: nil, flagReason: "wrong_sets_reps", flagNote: nil,
            createdAt: "2026-01-01T00:00:00Z", updatedAt: "2026-01-01T00:00:00Z",
            assignedByCoach: nil, coachName: nil, coachUserId: nil, coachClientRelationshipId: nil
        )
    }
}

extension QueuedWorkout {
    static var uiTestMobilityFlow: QueuedWorkout {
        let json = """
        {"id": "fixture-queued", "user_id": "fixture-user", "workout_id": "fixture-workout",
         "workout_name": "Mobility Flow", "repeat_weekly": false,
         "week_start": "\(ScheduleWeek.dayKey(Date()))"}
        """
        // A fixed literal; a failure here is a broken fixture, not a test result.
        return try! JSONDecoder().decode(QueuedWorkout.self, from: Data(json.utf8))
    }
}

extension WorkoutDetail {
    static let uiTestYouLead = WorkoutDetail(
        id: "fixture-workout", name: "Test Workout", workoutType: "personal",
        defaultSessionMode: "youLead", defaultRestDuration: 60, editPermission: "full",
        notes: nil, sportId: nil, sportName: nil, setupDuration: 0, exerciseCount: 2,
        rootId: "fixture-root", version: 1, createdBy: nil,
        sections: [.uiTestMain], exercises: WorkoutExercise.uiTestFixtures, supersets: []
    )
}

extension UIImage {
    static let uiTestScreenshot = UIGraphicsImageRenderer(size: CGSize(width: 390, height: 844)).image { context in
        UIColor.systemTeal.setFill()
        context.fill(CGRect(x: 0, y: 0, width: 390, height: 844))
    }
}

extension Workout {
    static let uiTestFixture = Workout(
        id: "fixture-workout",
        name: "Test Workout",
        workoutType: "personal",
        defaultSessionMode: "appLeads",
        defaultRestDuration: 60,
        setupDuration: 0,
        editPermission: "full",
        notes: nil,
        sportId: nil,
        sportName: nil,
        exerciseCount: 2,
        rootId: "fixture-root",
        version: 1,
        createdAt: "2026-01-01T00:00:00Z",
        updatedAt: "2026-01-01T00:00:00Z"
    )
}

extension Progression {
    static let uiTestFixture = Progression(
        id: "fixture-progression",
        rootId: "fixture-progression",
        version: 1,
        name: "Test Progression",
        description: nil,
        goal: nil,
        category: "full body",
        difficulty: "beginner",
        totalWeeks: 4,
        workoutsPerWeek: 3,
        source: "marketplace",
        structure: "{}",
        icon: nil,
        isMarketplace: true,
        createdAt: "2026-01-01T00:00:00Z",
        updatedAt: "2026-01-01T00:00:00Z"
    )
}

extension Sport {
    static let uiTestFixtures = [
        Sport(id: "fixture-cycling", name: "cycling", label: "Cycling", sortOrder: 0, isActive: true),
        Sport(id: "fixture-running", name: "running", label: "Running", sortOrder: 1, isActive: true),
    ]
}

extension Superset {
    static let uiTestSupersetFixture = Superset(
        id: "fx-ss-1",
        workoutId: "fixture-workout",
        name: "Leg Circuit",
        section: "main",
        sectionId: "fixture-section-main",
        sortOrder: 0,
        rounds: 2,
        isOptional: true,
        restBetweenExercisesSec: 15,
        restAfterRoundSec: 30
    )
}

extension WorkoutSection {
    static let uiTestMain = WorkoutSection(id: "fixture-section-main", name: "Main", sortOrder: 0)
    static let uiTestFinisher = WorkoutSection(id: "fixture-section-finisher", name: "Finisher", sortOrder: 1)
    static let uiTestGuidedFinisher = WorkoutSection(id: "fixture-section-finisher", name: "Finisher", sortOrder: 1,
                                                     sessionMode: WorkoutSection.guided)
}

extension WorkoutExercise {
    /// `--ui-testing-you-lead-guided`: one set of Push-Up in Main, then a
    /// Guided Finisher of Burpees.
    static let uiTestGuidedFixtures: [WorkoutExercise] = [
        uiTestBodyweight(id: "fx-guided-push-up", name: "Push-Up", sectionId: "fixture-section-main", sets: 1),
        uiTestBodyweight(id: "fx-guided-burpee", name: "Burpee", sectionId: "fixture-section-finisher", sets: 2),
    ]

    private static func uiTestBodyweight(id: String, name: String, sectionId: String, sets: Int) -> WorkoutExercise {
        WorkoutExercise(
            id: id,
            workoutId: "fixture-workout",
            movementId: nil,
            movementName: name,
            exerciseName: name,
            exerciseType: "set",
            section: sectionId == "fixture-section-main" ? "main" : "finisher",
            sectionId: sectionId,
            sortOrder: 0,
            suggestedSets: sets,
            suggestedReps: 10,
            resistanceType: "bodyweight",
            weightType: nil,
            laterality: .bilateral,
            suggestedDuration: nil,
            suggestedDistance: nil,
            distanceUnit: nil,
            restDuration: nil,
            interSideRestSec: nil,
            notes: nil,
            supersetId: nil,
            movementNotes: nil,
            videoURL: nil,
            hasPhoto: false,
            movementInstructions: nil,
            exerciseCatalogId: nil,
            sets: nil,
            alternatives: nil,
            interval: nil,
            cardio: nil
        )
    }
}

extension WorkoutExercise {
    static let uiTestSupersetFixtures: [WorkoutExercise] = [
        WorkoutExercise(
            id: "fx-squat",
            workoutId: "fixture-workout",
            movementId: nil,
            movementName: "Squat",
            exerciseName: "Squat",
            exerciseType: "set",
            section: "main",
            sectionId: "fixture-section-main",
            sortOrder: 0,
            suggestedSets: 2,
            suggestedReps: 10,
            resistanceType: "bodyweight",
            weightType: nil,
            laterality: .unilateral,
            suggestedDuration: nil,
            suggestedDistance: nil,
            distanceUnit: nil,
            restDuration: nil,
            interSideRestSec: nil,
            notes: nil,
            supersetId: "fx-ss-1",
            movementNotes: nil,
            videoURL: nil,
            hasPhoto: false,
            movementInstructions: nil,
            exerciseCatalogId: nil,
            sets: nil,
            alternatives: nil,
            interval: nil,
            cardio: nil
        ),
        WorkoutExercise(
            id: "fx-lunge",
            workoutId: "fixture-workout",
            movementId: nil,
            movementName: "Lunge",
            exerciseName: "Lunge",
            exerciseType: "set",
            section: "main",
            sectionId: "fixture-section-main",
            sortOrder: 1,
            suggestedSets: 2,
            suggestedReps: 10,
            resistanceType: "bodyweight",
            weightType: nil,
            laterality: .unilateral,
            suggestedDuration: nil,
            suggestedDistance: nil,
            distanceUnit: nil,
            restDuration: nil,
            interSideRestSec: nil,
            notes: nil,
            supersetId: "fx-ss-1",
            movementNotes: nil,
            videoURL: nil,
            hasPhoto: false,
            movementInstructions: nil,
            exerciseCatalogId: nil,
            sets: nil,
            alternatives: nil,
            interval: nil,
            cardio: nil
        ),
    ]
}

extension WorkoutExercise {
    /// One timed exercise with no target time, so App Leads runs a stopwatch
    /// instead of a countdown (`--ui-testing-app-leads-stopwatch`).
    static let uiTestStopwatchFixtures: [WorkoutExercise] = [
        WorkoutExercise(
            id: "fx-dead-hang",
            workoutId: "fixture-workout",
            movementId: nil,
            movementName: "Dead Hang",
            exerciseName: "Dead Hang",
            exerciseType: "timer",
            section: "main",
            sectionId: "fixture-section-main",
            sortOrder: 0,
            suggestedSets: 2,
            suggestedReps: nil,
            resistanceType: nil,
            weightType: nil,
            laterality: .bilateral,
            suggestedDuration: nil,
            suggestedDistance: nil,
            distanceUnit: nil,
            restDuration: nil,
            interSideRestSec: nil,
            notes: nil,
            supersetId: nil,
            movementNotes: nil,
            videoURL: nil,
            hasPhoto: false,
            movementInstructions: nil,
            exerciseCatalogId: nil,
            sets: nil,
            alternatives: nil,
            interval: nil,
            cardio: nil
        ),
    ]

    /// The push-up with a linked dumbbell bench press alternative and one
    /// saved before links.
    static var uiTestWithAlternatives: WorkoutExercise {
        var exercise = uiTestFixtures[0]
        exercise.alternatives = [
            WorkoutExerciseAlternative(
                workoutExerciseId: exercise.id, movementId: "fixture-push", movementName: "Bench Press",
                sortOrder: 0, notes: "Neutral grip", exerciseId: "fixture-db-bench",
                exercise: AlternativeExercise(option: MovementSlotOption(
                    exerciseId: "fixture-db-bench", name: "Bench Press", equipmentType: "dumbbell",
                    resistanceType: "weight", weightType: "dumbbell", laterality: .bilateral, isCustom: false))
            ),
            WorkoutExerciseAlternative(
                workoutExerciseId: exercise.id, movementId: "fixture-floor", movementName: "Floor Press",
                sortOrder: 1, notes: nil
            ),
        ]
        return exercise
    }

    static let uiTestFixtures: [WorkoutExercise] = [
        WorkoutExercise(
            id: "fx-push-up",
            workoutId: "fixture-workout",
            movementId: nil,
            movementName: "Push-Up",
            exerciseName: "Push-Up",
            exerciseType: "set",
            section: "main",
            sectionId: "fixture-section-main",
            sortOrder: 0,
            suggestedSets: 3,
            suggestedReps: 10,
            resistanceType: "bodyweight",
            weightType: nil,
            laterality: .unilateral,
            suggestedDuration: nil,
            suggestedDistance: nil,
            distanceUnit: nil,
            restDuration: nil,
            interSideRestSec: nil,
            notes: nil,
            supersetId: nil,
            movementNotes: nil,
            videoURL: nil,
            hasPhoto: false,
            movementInstructions: nil,
            exerciseCatalogId: nil,
            sets: nil,
            alternatives: nil,
            interval: nil,
            cardio: nil,
            // Any figure will do: the harness checks the card's preview sheet.
            pose: .uiTestBackSquat
        ),
        WorkoutExercise(
            id: "fx-plank",
            workoutId: "fixture-workout",
            movementId: nil,
            movementName: "Plank Hold",
            exerciseName: "Plank Hold",
            exerciseType: "timer",
            section: "main",
            sectionId: "fixture-section-main",
            sortOrder: 1,
            suggestedSets: 2,
            suggestedReps: nil,
            resistanceType: nil,
            weightType: nil,
            laterality: .unilateral,
            suggestedDuration: 30,
            suggestedDistance: nil,
            distanceUnit: nil,
            restDuration: nil,
            interSideRestSec: nil,
            notes: nil,
            supersetId: nil,
            movementNotes: nil,
            videoURL: nil,
            hasPhoto: false,
            movementInstructions: nil,
            exerciseCatalogId: nil,
            sets: nil,
            alternatives: nil,
            interval: nil,
            cardio: nil
        ),
    ]
}

extension Exercise {
    static let uiTestFixtures: [Exercise] = [
        Exercise(id: "ex-01", name: "Push-Up", movementId: nil, movementName: "Push-Up", exerciseType: "set", suggestedSets: 3, suggestedReps: 12, resistanceType: "bodyweight", weightType: nil, bandTypeId: nil, machineTypeId: nil, equipmentId: nil, laterality: .unilateral, suggestedDuration: nil, suggestedDistance: nil, distanceUnit: nil, section: "main", notes: nil, isCustom: false, catalogStatus: "approved", catalogNote: nil, createdBy: nil, createdAt: "2026-01-01T00:00:00Z", movementNotes: nil, equipmentName: nil),
        Exercise(id: "ex-02", name: "Squat", movementId: nil, movementName: "Squat", exerciseType: "set", suggestedSets: 4, suggestedReps: 8, resistanceType: "weight", weightType: "barbell", bandTypeId: nil, machineTypeId: nil, equipmentId: nil, laterality: .bilateral, suggestedDuration: nil, suggestedDistance: nil, distanceUnit: nil, section: "main", notes: nil, isCustom: false, catalogStatus: "approved", catalogNote: nil, createdBy: nil, createdAt: "2026-01-01T00:00:00Z", movementNotes: nil, equipmentName: nil),
        Exercise(id: "ex-03", name: "Deadlift", movementId: nil, movementName: "Deadlift", exerciseType: "set", suggestedSets: 4, suggestedReps: 5, resistanceType: "weight", weightType: "barbell", bandTypeId: nil, machineTypeId: nil, equipmentId: nil, laterality: .bilateral, suggestedDuration: nil, suggestedDistance: nil, distanceUnit: nil, section: "main", notes: nil, isCustom: false, catalogStatus: "approved", catalogNote: nil, createdBy: nil, createdAt: "2026-01-01T00:00:00Z", movementNotes: nil, equipmentName: nil),
        Exercise(id: "ex-04", name: "Bench Press", movementId: nil, movementName: "Bench Press", exerciseType: "set", suggestedSets: 4, suggestedReps: 8, resistanceType: "weight", weightType: "barbell", bandTypeId: nil, machineTypeId: nil, equipmentId: nil, laterality: .bilateral, suggestedDuration: nil, suggestedDistance: nil, distanceUnit: nil, section: "main", notes: nil, isCustom: false, catalogStatus: "approved", catalogNote: nil, createdBy: nil, createdAt: "2026-01-01T00:00:00Z", movementNotes: nil, equipmentName: nil),
        Exercise(id: "ex-05", name: "Overhead Press", movementId: nil, movementName: "Overhead Press", exerciseType: "set", suggestedSets: 3, suggestedReps: 10, resistanceType: "weight", weightType: "dumbbell", bandTypeId: nil, machineTypeId: nil, equipmentId: nil, laterality: .bilateral, suggestedDuration: nil, suggestedDistance: nil, distanceUnit: nil, section: "main", notes: nil, isCustom: false, catalogStatus: "approved", catalogNote: nil, createdBy: nil, createdAt: "2026-01-01T00:00:00Z", movementNotes: nil, equipmentName: nil),
        Exercise(id: "ex-06", name: "Pull-Up", movementId: nil, movementName: "Pull-Up", exerciseType: "set", suggestedSets: 3, suggestedReps: 8, resistanceType: "bodyweight", weightType: nil, bandTypeId: nil, machineTypeId: nil, equipmentId: nil, laterality: .bilateral, suggestedDuration: nil, suggestedDistance: nil, distanceUnit: nil, section: "main", notes: nil, isCustom: false, catalogStatus: "approved", catalogNote: nil, createdBy: nil, createdAt: "2026-01-01T00:00:00Z", movementNotes: nil, equipmentName: nil),
        Exercise(id: "ex-07", name: "Dumbbell Row", movementId: nil, movementName: "Dumbbell Row", exerciseType: "set", suggestedSets: 3, suggestedReps: 12, resistanceType: "weight", weightType: "dumbbell", bandTypeId: nil, machineTypeId: nil, equipmentId: nil, laterality: .unilateral, suggestedDuration: nil, suggestedDistance: nil, distanceUnit: nil, section: "main", notes: nil, isCustom: false, catalogStatus: "approved", catalogNote: nil, createdBy: nil, createdAt: "2026-01-01T00:00:00Z", movementNotes: nil, equipmentName: nil),
        Exercise(id: "ex-08", name: "Lunge", movementId: nil, movementName: "Lunge", exerciseType: "set", suggestedSets: 3, suggestedReps: 10, resistanceType: "bodyweight", weightType: nil, bandTypeId: nil, machineTypeId: nil, equipmentId: nil, laterality: .unilateral, suggestedDuration: nil, suggestedDistance: nil, distanceUnit: nil, section: "main", notes: nil, isCustom: false, catalogStatus: "approved", catalogNote: nil, createdBy: nil, createdAt: "2026-01-01T00:00:00Z", movementNotes: nil, equipmentName: nil),
        Exercise(id: "ex-09", name: "Bicep Curl", movementId: nil, movementName: "Bicep Curl", exerciseType: "set", suggestedSets: 3, suggestedReps: 12, resistanceType: "weight", weightType: "dumbbell", bandTypeId: nil, machineTypeId: nil, equipmentId: nil, laterality: .unilateral, suggestedDuration: nil, suggestedDistance: nil, distanceUnit: nil, section: "main", notes: nil, isCustom: false, catalogStatus: "approved", catalogNote: nil, createdBy: nil, createdAt: "2026-01-01T00:00:00Z", movementNotes: nil, equipmentName: nil),
        Exercise(id: "ex-10", name: "Tricep Dip", movementId: nil, movementName: "Tricep Dip", exerciseType: "set", suggestedSets: 3, suggestedReps: 12, resistanceType: "bodyweight", weightType: nil, bandTypeId: nil, machineTypeId: nil, equipmentId: nil, laterality: .bilateral, suggestedDuration: nil, suggestedDistance: nil, distanceUnit: nil, section: "main", notes: nil, isCustom: false, catalogStatus: "approved", catalogNote: nil, createdBy: nil, createdAt: "2026-01-01T00:00:00Z", movementNotes: nil, equipmentName: nil),
        Exercise(id: "ex-11", name: "Romanian Deadlift", movementId: nil, movementName: "Romanian Deadlift", exerciseType: "set", suggestedSets: 3, suggestedReps: 10, resistanceType: "weight", weightType: "barbell", bandTypeId: nil, machineTypeId: nil, equipmentId: nil, laterality: .bilateral, suggestedDuration: nil, suggestedDistance: nil, distanceUnit: nil, section: "main", notes: nil, isCustom: false, catalogStatus: "approved", catalogNote: nil, createdBy: nil, createdAt: "2026-01-01T00:00:00Z", movementNotes: nil, equipmentName: nil),
        Exercise(id: "ex-12", name: "Lateral Raise", movementId: nil, movementName: "Lateral Raise", exerciseType: "set", suggestedSets: 3, suggestedReps: 15, resistanceType: "weight", weightType: "dumbbell", bandTypeId: nil, machineTypeId: nil, equipmentId: nil, laterality: .unilateral, suggestedDuration: nil, suggestedDistance: nil, distanceUnit: nil, section: "main", notes: nil, isCustom: false, catalogStatus: "approved", catalogNote: nil, createdBy: nil, createdAt: "2026-01-01T00:00:00Z", movementNotes: nil, equipmentName: nil),
        Exercise(id: "ex-13", name: "Hip Thrust", movementId: nil, movementName: "Hip Thrust", exerciseType: "set", suggestedSets: 4, suggestedReps: 10, resistanceType: "weight", weightType: "barbell", bandTypeId: nil, machineTypeId: nil, equipmentId: nil, laterality: .bilateral, suggestedDuration: nil, suggestedDistance: nil, distanceUnit: nil, section: "main", notes: nil, isCustom: false, catalogStatus: "approved", catalogNote: nil, createdBy: nil, createdAt: "2026-01-01T00:00:00Z", movementNotes: nil, equipmentName: nil),
        Exercise(id: "ex-14", name: "Cable Row", movementId: nil, movementName: "Cable Row", exerciseType: "set", suggestedSets: 3, suggestedReps: 12, resistanceType: "weight", weightType: "cable_pulley", bandTypeId: nil, machineTypeId: nil, equipmentId: nil, laterality: .bilateral, suggestedDuration: nil, suggestedDistance: nil, distanceUnit: nil, section: "main", notes: nil, isCustom: false, catalogStatus: "approved", catalogNote: nil, createdBy: nil, createdAt: "2026-01-01T00:00:00Z", movementNotes: nil, equipmentName: nil),
        Exercise(id: "ex-15", name: "Leg Press", movementId: nil, movementName: "Leg Press", exerciseType: "set", suggestedSets: 4, suggestedReps: 10, resistanceType: "machine", weightType: nil, bandTypeId: nil, machineTypeId: "leg-press", equipmentId: nil, laterality: .bilateral, suggestedDuration: nil, suggestedDistance: nil, distanceUnit: nil, section: "main", notes: nil, isCustom: false, catalogStatus: "approved", catalogNote: nil, createdBy: nil, createdAt: "2026-01-01T00:00:00Z", movementNotes: nil, equipmentName: nil),
        Exercise(id: "ex-16", name: "Face Pull", movementId: nil, movementName: "Face Pull", exerciseType: "set", suggestedSets: 3, suggestedReps: 15, resistanceType: "weight", weightType: "cable_pulley", bandTypeId: nil, machineTypeId: nil, equipmentId: nil, laterality: .bilateral, suggestedDuration: nil, suggestedDistance: nil, distanceUnit: nil, section: "main", notes: nil, isCustom: false, catalogStatus: "approved", catalogNote: nil, createdBy: nil, createdAt: "2026-01-01T00:00:00Z", movementNotes: nil, equipmentName: nil),
        Exercise(id: "ex-17", name: "Kettlebell Swing", movementId: nil, movementName: "Kettlebell Swing", exerciseType: "set", suggestedSets: 4, suggestedReps: 15, resistanceType: "weight", weightType: "kettlebell", bandTypeId: nil, machineTypeId: nil, equipmentId: nil, laterality: .bilateral, suggestedDuration: nil, suggestedDistance: nil, distanceUnit: nil, section: "main", notes: nil, isCustom: false, catalogStatus: "approved", catalogNote: nil, createdBy: nil, createdAt: "2026-01-01T00:00:00Z", movementNotes: nil, equipmentName: nil),
        Exercise(id: "ex-18", name: "Step-Up", movementId: nil, movementName: "Step-Up", exerciseType: "set", suggestedSets: 3, suggestedReps: 10, resistanceType: "bodyweight", weightType: nil, bandTypeId: nil, machineTypeId: nil, equipmentId: nil, laterality: .unilateral, suggestedDuration: nil, suggestedDistance: nil, distanceUnit: nil, section: "main", notes: nil, isCustom: false, catalogStatus: "approved", catalogNote: nil, createdBy: nil, createdAt: "2026-01-01T00:00:00Z", movementNotes: nil, equipmentName: nil),
        Exercise(id: "ex-19", name: "Plank Hold", movementId: nil, movementName: "Plank Hold", exerciseType: "timer", suggestedSets: 3, suggestedReps: nil, resistanceType: nil, weightType: nil, bandTypeId: nil, machineTypeId: nil, equipmentId: nil, laterality: .unilateral, suggestedDuration: 45, suggestedDistance: nil, distanceUnit: nil, section: "main", notes: nil, isCustom: false, catalogStatus: "approved", catalogNote: nil, createdBy: nil, createdAt: "2026-01-01T00:00:00Z", movementNotes: nil, equipmentName: nil),
        Exercise(id: "ex-20", name: "Hollow Hold", movementId: nil, movementName: "Hollow Hold", exerciseType: "timer", suggestedSets: 3, suggestedReps: nil, resistanceType: nil, weightType: nil, bandTypeId: nil, machineTypeId: nil, equipmentId: nil, laterality: .unilateral, suggestedDuration: 30, suggestedDistance: nil, distanceUnit: nil, section: "main", notes: nil, isCustom: false, catalogStatus: "approved", catalogNote: nil, createdBy: nil, createdAt: "2026-01-01T00:00:00Z", movementNotes: nil, equipmentName: nil),
        Exercise(id: "ex-21", name: "Wall Sit", movementId: nil, movementName: "Wall Sit", exerciseType: "timer", suggestedSets: 3, suggestedReps: nil, resistanceType: nil, weightType: nil, bandTypeId: nil, machineTypeId: nil, equipmentId: nil, laterality: .unilateral, suggestedDuration: 60, suggestedDistance: nil, distanceUnit: nil, section: "main", notes: nil, isCustom: false, catalogStatus: "approved", catalogNote: nil, createdBy: nil, createdAt: "2026-01-01T00:00:00Z", movementNotes: nil, equipmentName: nil),
        Exercise(id: "ex-22", name: "Dead Hang", movementId: nil, movementName: "Dead Hang", exerciseType: "timer", suggestedSets: 3, suggestedReps: nil, resistanceType: nil, weightType: nil, bandTypeId: nil, machineTypeId: nil, equipmentId: nil, laterality: .unilateral, suggestedDuration: 30, suggestedDistance: nil, distanceUnit: nil, section: "main", notes: nil, isCustom: false, catalogStatus: "approved", catalogNote: nil, createdBy: nil, createdAt: "2026-01-01T00:00:00Z", movementNotes: nil, equipmentName: nil),
        Exercise(id: "ex-23", name: "Farmers Carry", movementId: nil, movementName: "Farmers Carry", exerciseType: "distance", suggestedSets: 3, suggestedReps: nil, resistanceType: "weight", weightType: "dumbbell", bandTypeId: nil, machineTypeId: nil, equipmentId: nil, laterality: .unilateral, suggestedDuration: nil, suggestedDistance: 30, distanceUnit: "m", section: "main", notes: nil, isCustom: false, catalogStatus: "approved", catalogNote: nil, createdBy: nil, createdAt: "2026-01-01T00:00:00Z", movementNotes: nil, equipmentName: nil),
        Exercise(id: "ex-24", name: "Sled Push", movementId: nil, movementName: "Sled Push", exerciseType: "distance", suggestedSets: 4, suggestedReps: nil, resistanceType: "machine", weightType: nil, bandTypeId: nil, machineTypeId: "sled", equipmentId: nil, laterality: .bilateral, suggestedDuration: nil, suggestedDistance: 20, distanceUnit: "m", section: "main", notes: nil, isCustom: false, catalogStatus: "approved", catalogNote: nil, createdBy: nil, createdAt: "2026-01-01T00:00:00Z", movementNotes: nil, equipmentName: nil),
        Exercise(id: "ex-25", name: "Row Ergometer", movementId: nil, movementName: "Row Ergometer", exerciseType: "distance", suggestedSets: 3, suggestedReps: nil, resistanceType: "machine", weightType: nil, bandTypeId: nil, machineTypeId: "rower", equipmentId: nil, laterality: .bilateral, suggestedDuration: nil, suggestedDistance: 500, distanceUnit: "m", section: "main", notes: nil, isCustom: false, catalogStatus: "approved", catalogNote: nil, createdBy: nil, createdAt: "2026-01-01T00:00:00Z", movementNotes: nil, equipmentName: nil),
    ]
}

extension Movement {
    static let uiTestHipHinge = try! JSONDecoder().decode(Movement.self, from: Data(#"""
    {"id": "hinge-conventional", "name": "Hip Hinge (Conventional)", "category": "Legs", "muscle_targeted": [],
     "muscle_links": [
       {"name": "Biceps Femoris", "is_primary": true, "body_region": "hamstring"},
       {"name": "Gluteus Maximus", "is_primary": true, "body_region": "gluteal"},
       {"name": "Adductor Magnus", "is_primary": false, "body_region": "adductors"},
       {"name": "Erector Spinae", "is_primary": false, "body_region": "lowerBack"}
     ],
     "icon": "figure.strengthtraining.traditional", "is_custom": false, "catalog_status": "approved",
     "created_at": "2026-01-01T00:00:00Z", "has_photo": false}
    """#.utf8))

    static let uiTestBenchPress = try! JSONDecoder().decode(Movement.self, from: Data(#"""
    {"id": "bench-press", "name": "Bench Press", "category": "Push", "muscle_targeted": [],
     "muscle_links": [
       {"name": "Pectoralis Major", "is_primary": true, "body_region": "chest"},
       {"name": "Triceps Brachii", "is_primary": false, "body_region": "triceps"}
     ],
     "icon": "figure.strengthtraining.traditional", "is_custom": false, "catalog_status": "approved",
     "created_at": "2026-01-01T00:00:00Z", "has_photo": false}
    """#.utf8))
}

extension WorkoutLogSummary {
    static let uiTestFixtures: [WorkoutLogSummary] = [
        WorkoutLogSummary(id: "log-01", workoutID: "w-01", workoutName: "Push Day A", date: "2025-12-01T09:00:00.000Z", durationSeconds: 3600, sessionMode: "appLeads", notes: nil, setCount: 24, createdAt: "2025-12-01T10:00:00.000Z"),
        WorkoutLogSummary(id: "log-02", workoutID: "w-02", workoutName: "Pull Day A", date: "2025-12-03T08:30:00.000Z", durationSeconds: 3420, sessionMode: "appLeads", notes: nil, setCount: 20, createdAt: "2025-12-03T09:27:00.000Z"),
        WorkoutLogSummary(id: "log-03", workoutID: "w-03", workoutName: "Leg Day A", date: "2025-12-05T07:45:00.000Z", durationSeconds: 4200, sessionMode: "appLeads", notes: "Heavy squats felt great", setCount: 28, createdAt: "2025-12-05T08:55:00.000Z"),
        WorkoutLogSummary(id: "log-04", workoutID: "w-01", workoutName: "Push Day A", date: "2025-12-08T09:10:00.000Z", durationSeconds: 3540, sessionMode: "youLead", notes: nil, setCount: 22, createdAt: "2025-12-08T10:09:00.000Z"),
        WorkoutLogSummary(id: "log-05", workoutID: "w-02", workoutName: "Pull Day A", date: "2025-12-10T08:00:00.000Z", durationSeconds: 3300, sessionMode: "youLead", notes: nil, setCount: 19, createdAt: "2025-12-10T08:55:00.000Z"),
        WorkoutLogSummary(id: "log-06", workoutID: "w-04", workoutName: "Upper Body", date: "2025-12-12T10:00:00.000Z", durationSeconds: 2700, sessionMode: "appLeads", notes: nil, setCount: 16, createdAt: "2025-12-12T10:45:00.000Z"),
        WorkoutLogSummary(id: "log-07", workoutID: "w-03", workoutName: "Leg Day A", date: "2025-12-15T07:30:00.000Z", durationSeconds: 4500, sessionMode: "appLeads", notes: "New PR on deadlift", setCount: 30, createdAt: "2025-12-15T08:45:00.000Z"),
        WorkoutLogSummary(id: "log-08", workoutID: "w-05", workoutName: "Cardio + Core", date: "2025-12-17T06:45:00.000Z", durationSeconds: 2100, sessionMode: "youLead", notes: nil, setCount: 12, createdAt: "2025-12-17T07:20:00.000Z"),
        WorkoutLogSummary(id: "log-09", workoutID: "w-01", workoutName: "Push Day B", date: "2025-12-19T09:00:00.000Z", durationSeconds: 3660, sessionMode: "appLeads", notes: nil, setCount: 24, createdAt: "2025-12-19T10:01:00.000Z"),
        WorkoutLogSummary(id: "log-10", workoutID: "w-02", workoutName: "Pull Day B", date: "2025-12-21T08:15:00.000Z", durationSeconds: 3480, sessionMode: "appLeads", notes: "Dropped weight on rows", setCount: 21, createdAt: "2025-12-21T09:13:00.000Z"),
        WorkoutLogSummary(id: "log-11", workoutID: "w-03", workoutName: "Leg Day B", date: "2025-12-23T07:00:00.000Z", durationSeconds: 4320, sessionMode: "youLead", notes: nil, setCount: 26, createdAt: "2025-12-23T08:12:00.000Z"),
        WorkoutLogSummary(id: "log-12", workoutID: "w-06", workoutName: "Full Body", date: "2025-12-26T10:30:00.000Z", durationSeconds: 5400, sessionMode: "appLeads", notes: "Holiday session", setCount: 35, createdAt: "2025-12-26T12:00:00.000Z"),
        WorkoutLogSummary(id: "log-13", workoutID: "w-01", workoutName: "Push Day A", date: "2025-12-28T09:00:00.000Z", durationSeconds: 3600, sessionMode: "appLeads", notes: nil, setCount: 23, createdAt: "2025-12-28T10:00:00.000Z"),
        WorkoutLogSummary(id: "log-14", workoutID: "w-05", workoutName: "Cardio + Core", date: "2025-12-30T07:00:00.000Z", durationSeconds: 1980, sessionMode: "youLead", notes: "Quick end-of-year session", setCount: 10, createdAt: "2025-12-30T07:33:00.000Z"),
        WorkoutLogSummary(id: "log-15", workoutID: "w-04", workoutName: "Upper Body", date: "2026-01-02T09:30:00.000Z", durationSeconds: 3000, sessionMode: "appLeads", notes: nil, setCount: 18, createdAt: "2026-01-02T10:20:00.000Z"),
    ]
}

/// One screen whose first load fails, for the honest-error UI tests.
private struct LoadFailureUITestHost: View {
    let screen: LoadFailureUITestStub.Screen

    var body: some View {
        switch screen {
        case .history:
            NavigationStack {
                WorkoutHistoryView(fetch: { try await LoadFailureUITestStub.failOnce(then: WorkoutLogSummary.uiTestFixtures) },
                                   fetchActivities: { [] })
                    .navigationTitle("History")
                    .bugReportToolbarItem()
            }
        case .home:
            NavigationStack {
                HomeView(fetchPlan: { try await LoadFailureUITestStub.failOnce(then: WeekPlan(queued: [], scheduled: [])) },
                         fetchGettingStarted: nil)
            }
        case .calendar:
            NavigationStack {
                CalendarView(fetchMonth: { try await LoadFailureUITestStub.failOnce(then: CalendarMonth(scheduled: [], completedKeys: [])) })
            }
        case .logDetail:
            WorkoutLogDetailView(logID: "log-01", title: "Push Day A", fetch: {
                try await LoadFailureUITestStub.failOnce(then: WorkoutLogDetail.uiTestFixture)
            })
        case .scheduleSheet:
            ScheduleWorkoutSheet(fetchWorkouts: { try await LoadFailureUITestStub.failOnce(then: [Workout]()) })
        case .myWorkouts:
            NavigationStack {
                MyWorkoutsView(
                    fetchLibrary: { try await LoadFailureUITestStub.failOnce(then: MyWorkoutsLibrary(personalized: [.uiTestFixture])) },
                    deleteWorkout: { _ in try await LoadFailureUITestStub.alwaysFail() }
                )
            }
        case .myProgressions:
            NavigationStack {
                MyProgressionsView(fetchLibrary: { try await LoadFailureUITestStub.failOnce(then: MyProgressionsLibrary()) })
            }
        case .myExercises:
            // Nested in a VStack under Train's sub-tab bar, as Train hosts it.
            NavigationStack {
                VStack(spacing: 0) {
                    SubTabBar(selection: .constant(TrainView.Tab.exercises))
                    MyExercisesView(fetchExercises: { try await LoadFailureUITestStub.failOnce(then: [Exercise]()) })
                }
                .navigationTitle("Train")
                .bugReportToolbarItem()
                .navigationBarTitleDisplayMode(.inline)
            }
        case .myMovements:
            // Nested in a VStack under Train's sub-tab bar, as Train hosts it.
            NavigationStack {
                VStack(spacing: 0) {
                    SubTabBar(selection: .constant(TrainView.Tab.movements))
                    MyMovementsView(fetchMovements: { try await LoadFailureUITestStub.failOnce(then: [Movement]()) })
                }
                .navigationTitle("Train")
                .bugReportToolbarItem()
                .navigationBarTitleDisplayMode(.inline)
            }
        case .myExercisesList:
            NavigationStack {
                MyExercisesView(fetchExercises: { try await LoadFailureUITestStub.failOnce(then: [Exercise.uiTestFixtures[8]]) })
            }
        case .myMovementsList:
            NavigationStack {
                MyMovementsView(fetchMovements: { try await LoadFailureUITestStub.failOnce(then: [Movement.uiTestBenchPress]) })
            }
        case .sessionHistory:
            NavigationStack {
                WorkoutSessionHistoryView(workoutId: "fixture-workout", workoutName: "Test Workout", fetch: {
                    try await LoadFailureUITestStub.failOnce(then: [WorkoutHistorySummary]())
                })
            }
        case .sessionHistoryList:
            NavigationStack {
                WorkoutSessionHistoryView(workoutId: "fixture-workout", workoutName: "Upper Body", fetch: {
                    try await LoadFailureUITestStub.failOnce(then: [WorkoutHistorySummary.uiTestFixture])
                })
            }
        case .marketplaceWorkouts:
            NavigationStack {
                MarketplaceWorkoutsView(
                    fetchSports: { [] },
                    fetchWorkouts: { _ in try await LoadFailureUITestStub.failOnce(then: [Workout]()) }
                )
            }
        case .marketplaceDetail:
            NavigationStack {
                MarketplaceWorkoutDetailView(workout: .uiTestFixture, fetch: {
                    try await LoadFailureUITestStub.failOnce(then: WorkoutDetail.uiTestFixture)
                })
            }
        case .exercisePicker:
            ExercisePickerView(fetchLibrary: { try await LoadFailureUITestStub.failOnce(then: ExercisePickerLibrary()) }, onSelected: { _ in })
        case .movementPicker:
            MovementPickerView(fetchLibrary: { try await LoadFailureUITestStub.failOnce(then: MovementPickerLibrary()) }, onSelected: { _ in })
        case .gymPicker:
            GymPickerSheet(
                selectedGymId: .constant(nil),
                fetchMyGyms: { try await LoadFailureUITestStub.failOnce(then: [Gym.uiTestFixture]) },
                searchCatalog: { _ in [] }
            )
        case .goals:
            NavigationStack {
                FitnessGoalsView(
                    fetchGoals: { try await LoadFailureUITestStub.failOnce(then: [FitnessGoal.uiTestFixture]) },
                    completeGoal: { _ in
                        try await LoadFailureUITestStub.alwaysFail()
                        return .uiTestFixture
                    }
                )
            }
        case .gyms:
            NavigationStack {
                GymManagementView(fetchGyms: { try await LoadFailureUITestStub.failOnce(then: [Gym]()) })
            }
        case .bandTypes:
            NavigationStack {
                BandTypeManagementView(fetchLibrary: {
                    try await LoadFailureUITestStub.failOnce(then: BandTypeLibrary(mine: [], catalog: []))
                })
            }
        case .machineTypes:
            NavigationStack {
                MachineTypeManagementView(fetchLibrary: {
                    try await LoadFailureUITestStub.failOnce(then: MachineTypeLibrary(mine: [], catalog: []))
                })
            }
        case .documents:
            NavigationStack {
                UserDocumentsView(fetchDocuments: { try await LoadFailureUITestStub.failOnce(then: [UserDocument]()) })
            }
        case .injuries:
            MyInjuriesView(fetchInjuries: { try await LoadFailureUITestStub.failOnce(then: [Injury]()) })
        case .injuryDetail:
            NavigationStack {
                InjuryDetailView(
                    injury: Injury(id: "fixture-injury", name: "Fixture Knee", bodyPart: "knee",
                                   injuryType: "strain", notes: "", createdAt: "2026-01-01T00:00:00Z"),
                    fetchPainHistory: { _ in try await LoadFailureUITestStub.failOnce(then: [ExercisePainLogWithExercise]()) },
                    onDeleted: {}
                )
            }
        case .addMarketExercise:
            AddMarketExerciseView(
                fetchLists: {
                    try await LoadFailureUITestStub.failOnce(then: EquipmentLists(
                        resistanceTypes: [ResistanceType(id: "fixture-weight", name: "weight", label: "Weight", sortOrder: 1, isActive: true)],
                        weightTypes: [WeightType(id: "fixture-barbell", name: "barbell", label: "Barbell", sortOrder: 1, isActive: true)],
                        bandTypes: [], machineTypes: []
                    ))
                },
                onAdded: { _ in }
            )
        }
    }
}

extension FitnessGoal {
    static let uiTestFixture = try! JSONDecoder().decode(FitnessGoal.self, from: Data(#"""
    {"id": "fixture-goal", "title": "Fixture Goal", "category": "custom",
     "target_date": "2027-01-01", "notes": null, "status": "active"}
    """#.utf8))
}

extension WorkoutDetail {
    static let uiTestFixture = try! JSONDecoder().decode(WorkoutDetail.self, from: Data(#"""
    {"id": "fixture-workout", "name": "Test Workout", "workout_type": "personal",
     "default_session_mode": "appLeads", "default_rest_duration": 60, "edit_permission": "none",
     "setup_duration": 0, "exercise_count": 0, "root_id": "fixture-root", "version": 1,
     "sections": [], "exercises": [], "supersets": []}
    """#.utf8))
}

extension Gym {
    static let uiTestFixture = Gym(
        id: "fixture-gym", name: "Fixture Gym", address: "1 Test Street", notes: nil,
        city: nil, region: nil, country: nil, catalogStatus: nil, catalogNote: nil, userID: nil,
        createdAt: "2026-01-01T00:00:00Z", updatedAt: "2026-01-01T00:00:00Z"
    )
}

extension WorkoutHistorySummary {
    static let uiTestFixture = WorkoutHistorySummary(
        id: "log-15", workoutID: "w-04", workoutName: "Upper Body", workoutVersion: 1, exerciseNames: ["Bench Press"],
        date: "2026-01-02T09:30:00.000Z", durationSeconds: 3000, sessionMode: "appLeads", notes: nil, setCount: 18,
        createdAt: "2026-01-02T10:20:00.000Z"
    )
}

extension WorkoutLogDetail {
    static let uiTestFixture = WorkoutLogDetail(
        id: "log-01", workoutID: "w-01", workoutName: "Push Day A", date: "2025-12-01T09:00:00.000Z",
        durationSeconds: 3600, sessionMode: "appLeads", notes: nil, sets: [], exerciseNotes: [],
        createdAt: "2025-12-01T10:00:00.000Z"
    )
}

/// Every size and mode of `PoseFigureView`, for QA without catalog data.
private struct PoseFigureUITestHost: View {
    private struct Item: Identifiable {
        let name: String
        let pose: Pose
        var id: String { name }
    }

    private let items = [Item(name: "Back Squat", pose: .uiTestBackSquat), Item(name: "Hip Hinge", pose: .uiTestHipHinge)]

    var body: some View {
        List {
            ForEach(items) { item in
                Section(item.name) {
                    HStack(spacing: 16) {
                        ForEach([24, 40] as [CGFloat], id: \.self) { side in
                            PoseFigureView(pose: item.pose)
                                .frame(width: side, height: side)
                                .accessibilityElement()
                                .accessibilityLabel("\(item.name) icon, \(Int(side)) points")
                        }
                        Text(item.name)
                    }
                    TurnablePoseFigure(pose: item.pose, name: item.name)
                        .frame(height: 200)
                }
            }
            // Room to scroll on any screen, for the vertical-drag test.
            Section { Color.clear.frame(height: 1000) }
        }
    }
}

extension Pose {
    static let uiTestBackSquat = try! JSONDecoder().decode(Pose.self, from: Data(#"""
    {"v": 1, "load": true, "trace": ["load", "hip"], "frames": [
      {"a": [80.0, 145.0], "e": [73.2, 57.8], "h": [80.0, 26.0], "hl": [75.0, 150.0], "k": [80.0, 111.0],
       "load": [77.0, 36.0], "p": [80.0, 77.0], "s": [80.0, 39.0], "t": [92.0, 150.0], "w": [79.7, 39.9]},
      {"a": [80.0, 145.0], "e": [72.1, 96.8], "h": [90.4, 69.7], "hl": [75.0, 150.0], "k": [97.0, 115.6],
       "load": [81.9, 78.5], "p": [63.1, 112.6], "s": [84.9, 81.5], "t": [92.0, 150.0], "w": [86.6, 84.6]}
    ]}
    """#.utf8))

    /// A movement's figure: the pattern alone, no load, tracing the hip.
    static let uiTestHipHinge = try! JSONDecoder().decode(Pose.self, from: Data(#"""
    {"v": 1, "load": false, "trace": ["hip"], "frames": [
      {"a": [80.0, 145.0], "e": [79.3, 59.0], "h": [80.0, 26.0], "hl": [75.0, 150.0], "k": [80.0, 111.0],
       "p": [80.0, 77.0], "s": [80.0, 39.0], "t": [92.0, 150.0], "w": [79.3, 78.0]},
      {"a": [80.0, 145.0], "e": [92.4, 105.7], "h": [108.8, 81.7], "hl": [75.0, 150.0], "k": [84.7, 111.3],
       "p": [58.7, 89.5], "s": [96.5, 86.2], "t": [92.0, 150.0], "w": [89.7, 124.5]}
    ]}
    """#.utf8))
}
