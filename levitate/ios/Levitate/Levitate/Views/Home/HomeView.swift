import SwiftUI
import AuthKit

struct HomeView: View {
    @EnvironmentObject var userSession: UserSession

    @State private var plan = LoadState<WeekPlan>()
    /// The hero card's summary line, by row id; empty on any load failure.
    @State private var summaries: [String: PlannedWorkoutSummary] = [:]
    /// Together sessions the user was invited to, and a join opened from one.
    @StateObject private var togetherInvites = TogetherInvitesModel()
    @State private var togetherTarget: TogetherJoinTarget?
    @State private var showJoinWorkout = false
    @State private var selectedScheduledWorkout: ScheduledWorkout?
    @State private var selectedQueuedWorkout: QueuedWorkout?
    @State private var showFreeForm = false
    // Start on the hero or a Today row: the workout being fetched, the session it
    // opened, and the workout to open in its detail screen for Combine.
    @State private var startingWorkoutID: String?
    @State private var homeSession: HomeSession?
    @State private var combineStart: ScheduledWorkout?
    // The week's queue and combine selection, moved from the old Schedule tab's
    // This Week view.
    @State private var showAddSheet = false
    @State private var itemToAssign: QueuedWorkout?
    /// The This Week entry whose days are being edited.
    @State private var itemToEdit: QueuedWorkout?
    @State private var selection = WorkoutMultiSelection()
    @State private var combinedSession: WorkoutSessionLaunch?
    // The session the app was closed in the middle of, read from its
    // saved draft; a new start waits on "Discard your unfinished workout?".
    @State private var unfinished: WorkoutDraft?
    @State private var resumedSession: ResumedSession?
    @State private var showDiscardUnfinished = false
    @State private var pendingStart: PendingSessionStart?
    @State private var combineError: String?
    @State private var removeError: Error?
    @State private var repeatError: Error?
    @State private var skipError: Error?
    // The weekly bodyweight prompt. Hidden until the entries
    // load, and on any failure, so it can never block or delay Home.
    @State private var lastBodyweightAt: Date?
    @State private var bodyweightLoaded = false
    @State private var showLogBodyweight = false
    @AppStorage(BodyweightPrompt.dismissedAtKey) private var bodyweightPromptDismissedAt = 0.0
    // AMRAP checkpoint reminders; hidden on any load failure.
    @State private var checkpointSlots: [CheckpointSlot] = []
    @State private var showCheckpoints = false
    @AppStorage(CheckpointReminder.offerDismissedAtKey) private var checkpointOfferDismissedAt = 0.0
    // The open or active deload; hidden on any load failure.
    @State private var deload: Deload?
    @State private var isDecidingDeload = false
    // Pain-substitution suggestions; hidden on any load failure.
    @State private var painSuggestions: [PainSuggestion] = []
    @State private var dismissedPainSuggestions: Set<String> = []
    // The schedule suggestion; hidden on any load failure.
    @State private var scheduleSuggestion: ScheduleSuggestion?
    @AppStorage(ScheduleSuggestion.dismissedAtKey) private var scheduleSuggestionDismissedAt = 0.0
    // The newest published studies; hidden when there are none
    // or on any load failure.
    @State private var latestStudies: [Study] = []
    /// The newest feed posts for the Friends card; for everyone.
    @State private var friendsPosts: [ActivityPost] = []
    /// Set while this visit may show its tip, decided once Home is on screen;
    /// the tip itself waits for the cards above This Week, which move the
    /// button it points at. New on every visit, so each one offers the tip afresh.
    @State private var tipVisit: UUID?
    /// The loads that decide where This Week sits have all answered.
    @State private var cardsLoaded = false
    /// The cards are in: the tip is finding room under its button.
    @State private var placesTip = false
    @State private var tipSpace = TipSpace()
    /// Blank space under Home's last section, so a short Home can scroll far enough.
    @State private var tipScrollRoom: CGFloat = 0
    @State private var thisWeekTip: HomeThisWeekTip?
    /// How many times this visit has asked for the tip's popover.
    @State private var tipAttempt = 0
    /// The popover last asked for came up.
    @State private var tipAppeared = false
    /// The height of the tip with its arrow, and some to spare.
    @ScaledMetric(relativeTo: .subheadline) private var tipRoom: CGFloat = 160
    /// The getting started checklist; nil until its first load answers, and
    /// while a dismissal is on its way.
    @State private var gettingStarted: GettingStarted?
    @State private var showAddActivity = false
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize
    @Environment(\.accessibilityReduceMotion) private var reduceMotion
    @Environment(\.scenePhase) private var scenePhase
    @Environment(AppNavigation.self) private var navigation: AppNavigation?
    private let fetchPlan: () async throws -> WeekPlan
    private let fetchSummaries: () async throws -> [String: PlannedWorkoutSummary]
    private let fetchDetail: (String) async throws -> WorkoutDetail
    private let fetchLogs: () async throws -> [WorkoutLogSummary]
    private let deleteQueued: (String) async throws -> Void
    /// Saves a queued workout's new repeat setting and returns the server's copy.
    private let updateQueued: (QueuedWorkout) async throws -> QueuedWorkout
    /// Skips one pinned weekday of a queued workout and returns the server's copy.
    private let skipQueuedDay: (String, Int) async throws -> QueuedWorkout
    /// Nil leaves the getting started card out.
    private let fetchGettingStarted: (() async throws -> GettingStarted)?
    private let dismissGettingStarted: () async throws -> GettingStarted

    init(fetchPlan: @escaping () async throws -> WeekPlan = WeekPlan.fetch,
         fetchSummaries: @escaping () async throws -> [String: PlannedWorkoutSummary] = PlannedWorkoutSummary.fetchToday,
         fetchDetail: @escaping (String) async throws -> WorkoutDetail = { try await APIClient.shared.fetchWorkoutDetail(id: $0) },
         fetchLogs: @escaping () async throws -> [WorkoutLogSummary] = { try await APIClient.shared.fetchWorkoutLogs() },
         deleteQueued: @escaping (String) async throws -> Void = { try await APIClient.shared.deleteQueuedWorkout(id: $0) },
         updateQueued: @escaping (QueuedWorkout) async throws -> QueuedWorkout = {
             try await APIClient.shared.updateQueuedWorkout(
                 id: $0.id, repeatWeekly: $0.repeatWeekly, timesPerWeek: $0.timesPerWeek,
                 sortOrder: $0.sortOrder, notes: $0.notes
             )
         },
         skipQueuedDay: @escaping (String, Int) async throws -> QueuedWorkout = {
             try await APIClient.shared.skipQueuedWorkoutDay(id: $0, weekday: $1)
         },
         fetchGettingStarted: (() async throws -> GettingStarted)? = { try await APIClient.shared.fetchGettingStarted() },
         dismissGettingStarted: @escaping () async throws -> GettingStarted = { try await APIClient.shared.dismissGettingStarted() }) {
        self.fetchPlan = fetchPlan
        self.fetchSummaries = fetchSummaries
        self.fetchDetail = fetchDetail
        self.fetchLogs = fetchLogs
        self.deleteQueued = deleteQueued
        self.updateQueued = updateQueued
        self.skipQueuedDay = skipQueuedDay
        self.fetchGettingStarted = fetchGettingStarted
        self.dismissGettingStarted = dismissGettingStarted
    }

    private static let greeting: String = {
        let hour = Calendar.current.component(.hour, from: Date())
        switch hour {
        case 0..<12: return "Good morning"
        case 12..<17: return "Good afternoon"
        default: return "Good evening"
        }
    }()

    private static let thisWeekHeaderID = "thisWeekHeader"

    var body: some View {
        ScrollViewReader { proxy in
            home
                .onScrollPhaseChange { _, phase in
                    if phase == .interacting && tipVisit != nil && tipSpace.hasScrolled { tipSpace.userScrolled = true }
                }
                .background { ScreenDidAppearReader(perform: beginTipVisit) }
                .task(id: tipVisit) { await offerTip() }
                .task(id: tipSpace) { await placeTip(proxy) }
                .task(id: tipAttempt) { await retryTip() }
        }
    }

    private var home: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 20) {
                greetingCard
                if let unfinished {
                    unfinishedWorkoutCard(unfinished)
                }
                LoadStateView(plan, failedTitle: "Couldn't Load Your Week", retry: load) { plan in
                    todaySection(plan)
                } empty: {
                    EmptyView()
                }
                promptStack
                if let week = plan.value {
                    thisWeekSection(week)
                }
                // Independent of the workout feed, so it still shows if that fails.
                HomeFriendsSection(posts: friendsPosts)
                HomeScienceSection(studies: latestStudies)
            }
            .animation(reduceMotion ? nil : .default, value: gettingStarted)
            .padding(.horizontal)
            .padding(.bottom, 24 + tipScrollRoom)
        }
        .background {
            // With the header's, so each visit measures both.
            if placesTip {
                Color.clear
                    .onGeometryChange(for: CGRect.self) { $0.frame(in: .global) } action: { tipSpace.viewport = $0 }
            }
        }
        .navigationTitle("Home")
        .bugReportToolbarItem()
        .navigationBarTitleDisplayMode(Theme.TypeScale.screenTitle)
        .navigationDestination(item: $selectedScheduledWorkout) { sw in
            WorkoutDetailView(scheduledWorkout: sw)
        }
        .navigationDestination(item: $combineStart) { sw in
            WorkoutDetailView(scheduledWorkout: sw, autoStart: .combine)
        }
        .navigationDestination(item: $selectedQueuedWorkout) { q in
            WorkoutDetailView(workoutId: q.workoutId ?? "", workoutName: q.workoutName)
        }
        .onAppear(perform: loadUnfinished)
        .onChange(of: isPresenting) { _, presenting in
            if presenting { endTipVisit() }
        }
        .onChange(of: scenePhase) { _, phase in
            if phase == .active { reloadGettingStarted() }
        }
        .task {
            cardsLoaded = false
            await loadThroughThisWeek()
            if !Task.isCancelled { cardsLoaded = true }
        }
        .task { latestStudies = await HomeScienceSection.load() }
        .task { await loadFriendsPosts() }
        .sheet(item: $togetherTarget) { TogetherFlowView(target: $0) }
        .sheet(isPresented: $showJoinWorkout) { TogetherJoinView() }
        .navigationDestination(isPresented: $showCheckpoints) {
            CheckpointsView()
        }
        .onChange(of: showCheckpoints) { _, showing in
            if !showing { Task { await loadCheckpoints() } }
        }
        .refreshable {
            loadUnfinished()
            await load()
            await loadGettingStarted()
            await loadDeload()
            await loadPainSuggestions()
            await loadScheduleSuggestion()
            latestStudies = await HomeScienceSection.load()
            await loadFriendsPosts()
            await togetherInvites.load()
        }
        .sheet(isPresented: $showLogBodyweight) {
            BodyweightEntrySheet(entry: nil) { saved in
                lastBodyweightAt = [lastBodyweightAt, saved.measuredDate].compactMap { $0 }.max()
            }
        }
        .fullScreenCover(isPresented: $showFreeForm, onDismiss: sessionClosed) {
            WorkoutModeView(
                workout: .freeForm,
                initialExercises: [],
                onFinished: { Task { await load() } }
            )
        }
        .fullScreenCover(item: $homeSession, onDismiss: sessionClosed) { session in
            if session.launch.mode == "appLeads" {
                AppLeadsModeView(
                    workout: session.launch.workout,
                    sections: session.launch.sections,
                    initialExercises: session.launch.exercises,
                    initialSupersets: session.launch.supersets,
                    scheduledWorkoutID: session.scheduledWorkoutID
                ) {
                    Task { await load() }
                }
            } else {
                WorkoutModeView(
                    workout: session.launch.workout,
                    sections: session.launch.sections,
                    initialExercises: session.launch.exercises,
                    initialSupersets: session.launch.supersets,
                    scheduledWorkoutID: session.scheduledWorkoutID
                ) {
                    Task { await load() }
                }
            }
        }
        .fullScreenCover(item: $combinedSession, onDismiss: sessionClosed) { launch in
            WorkoutModeView(
                workout: launch.workout,
                sections: launch.sections,
                initialExercises: launch.exercises,
                initialSupersets: launch.supersets,
                scheduledWorkoutIDsByWorkoutID: launch.scheduledWorkoutIDsByWorkoutID
            ) {
                Task { await load() }
            }
        }
        .fullScreenCover(item: $resumedSession, onDismiss: sessionClosed) { session in
            resumedSessionContent(session.draft)
        }
        .unfinishedWorkoutPrompt($pendingStart)
        .sheet(isPresented: $showAddActivity, onDismiss: reloadGettingStarted) {
            ActivityEditorSheet(activity: nil, sports: []) { _ in }
        }
        .sheet(isPresented: $showAddSheet, onDismiss: reloadGettingStarted) {
            AddQueuedWorkoutSheet { _ in
                Task { await load() }
            }
        }
        .sheet(item: $itemToAssign) { item in
            AssignDaySheet(item: item) {
                Task { await load() }
            }
        }
        .sheet(item: $itemToEdit) { item in
            QueuedWorkoutEditor(item: item) { saved in
                plan.update { $0.replaceQueued(saved) }
            }
        }
        .safeAreaInset(edge: .bottom) {
            if selection.isSelecting {
                Button("Start Combined") { startCombinedSession() }
                    .buttonStyle(.borderedProminent)
                    .disabled(!selection.canStart)
                    .frame(maxWidth: .infinity)
                    .padding()
                    .background(.bar)
            }
        }
        .alert("Could Not Combine Workouts", isPresented: Binding(get: { combineError != nil }, set: { if !$0 { combineError = nil } })) {
            Button("OK", role: .cancel) {}
        } message: { Text(combineError ?? "") }
        .errorAlert("Couldn't Remove Workout", error: $removeError)
        .errorAlert("Couldn't Change Repeat", error: $repeatError)
        .errorAlert("Couldn't Skip Workout", error: $skipError)
        .onDisappear {
            selection.cancel()
            endTipVisit()
        }
    }

    // MARK: - Sections

    @ViewBuilder
    private var greetingCard: some View {
        VStack(alignment: .leading, spacing: 6) {
            if let name = userSession.profile?.name.components(separatedBy: " ").first, !name.isEmpty {
                Text("\(Self.greeting), \(name)!")
                    .font(.title2.bold())
            } else {
                Text("\(Self.greeting)!")
                    .font(.title2.bold())
            }
        }
        .padding(.top, 8)
    }

    /// Every other card, in one stack under the hero so none of them pushes
    /// today's workout down.
    private var promptStack: some View {
        VStack(alignment: .leading, spacing: Theme.Spacing.medium) {
            if let tourUserID, let week = plan.value, let first = FirstWorkoutTour.firstWorkout(in: week) {
                FirstWorkoutTourGate(userID: tourUserID) {
                    firstWorkoutCard(first, userID: tourUserID)
                }
            }
            gettingStartedSection
            TogetherHomeSection(model: togetherInvites,
                                onJoin: { togetherTarget = $0 },
                                onJoinWithCode: { showJoinWorkout = true })
            if let deload {
                deloadCard(deload)
            }
            if let message = scheduleSuggestion?.shownMessage {
                scheduleSuggestionCard(message)
            }
            ForEach(PainSuggestion.visible(painSuggestions, dismissed: dismissedPainSuggestions)) { suggestion in
                painSuggestionCard(suggestion)
            }
            if let reminder = checkpointReminder {
                checkpointCard(reminder)
            }
            if showBodyweightPrompt {
                bodyweightPrompt
            }
        }
    }

    /// The user whose first workout tour Home shows; nil under UI test
    /// launches that leave the tour out.
    private var tourUserID: UUID? {
        FirstWorkoutTour.runs() ? userSession.profile?.id : nil
    }

    /// Home's tip may show for this visit, never beside the tour or over a
    /// sheet; held back, it waits for the next visit.
    private func beginTipVisit() {
        endTipVisit()
        tipSpace = TipSpace()
        tipScrollRoom = 0
        tipAttempt = 0
        if ScreenTips.mayShowOnHome(userID: tourUserID) && !isPresenting { tipVisit = UUID() }
    }

    private func endTipVisit() {
        tipVisit = nil
        placesTip = false
        thisWeekTip = nil
    }

    /// Looks for the tip's place, once the cards are in or have had their
    /// time: Home never scrolls for a tip already dismissed or used.
    private func offerTip() async {
        guard let visit = tipVisit else { return }
        await ScreenTips.wait { cardsLoaded }
        guard await HomeThisWeekTip.isDue(), !Task.isCancelled, tipVisit == visit else { return }
        placesTip = true
    }

    /// Runs again whenever the header moves, so the tip waits for the cards to
    /// settle and for the user to stop scrolling.
    private func placeTip(_ proxy: ScrollViewProxy) async {
        guard placesTip, let placement = tipSpace.placement(room: tipRoom) else { return }
        try? await Task.sleep(for: .milliseconds(400))
        guard placesTip, !Task.isCancelled else { return }
        switch placement {
        case .show:
            placesTip = false
            tipAppeared = false
            tipAttempt += 1
            thisWeekTip = ScreenTips.dropsHomeTip(attempt: tipAttempt) ? nil : HomeThisWeekTip()
        case .scroll(let anchor):
            tipScrollRoom = tipRoom
            // The added space has to be laid out before Home can scroll into it.
            try? await Task.sleep(for: .milliseconds(50))
            guard placesTip, !Task.isCancelled else { return }
            tipSpace.hasScrolled = true
            withAnimation(reduceMotion ? nil : .easeInOut(duration: 0.3)) {
                proxy.scrollTo(Self.thisWeekHeaderID, anchor: anchor)
            }
        }
    }

    /// Setting `thisWeekTip` only asks for the popover: should SwiftUI not
    /// bring it up, nothing says so. One that isn't up within three seconds
    /// is measured for and asked for again, as the next visit would.
    private func retryTip() async {
        guard let visit = tipVisit, ScreenTips.asksAgain(afterAttempt: tipAttempt) else { return }
        await ScreenTips.wait(atMost: .seconds(3)) { tipAppeared }
        guard !tipAppeared, !Task.isCancelled, tipVisit == visit else { return }
        thisWeekTip = nil
        tipSpace.measureAgain()
        placesTip = true
    }

    /// A sheet, dialog or full-screen cover of Home's own is up.
    private var isPresenting: Bool {
        let sessions: [Bool] = [showFreeForm, homeSession != nil, combinedSession != nil,
                                resumedSession != nil, pendingStart != nil]
        let sheets: [Bool] = [togetherTarget != nil, showJoinWorkout, showLogBodyweight, showAddSheet, showAddActivity,
                              itemToAssign != nil, itemToEdit != nil, showDiscardUnfinished]
        let alerts: [Bool] = [combineError != nil, removeError != nil, repeatError != nil, skipError != nil]
        return (sessions + sheets + alerts).contains(true)
    }

    /// "Your first workout": the workout the tour starts on.
    private func firstWorkoutCard(_ first: FirstWorkoutTour.FirstWorkout, userID: UUID) -> some View {
        let actions = Self.promptCardStacks(at: dynamicTypeSize)
            ? AnyLayout(VStackLayout(alignment: .leading, spacing: 8))
            : AnyLayout(HStackLayout())
        return VStack(alignment: .leading, spacing: 10) {
            HStack(alignment: .firstTextBaseline, spacing: 12) {
                Image(systemName: AppIcon.train.systemImage)
                    .font(.title3)
                    .foregroundStyle(Color.Theme.accent)
                    .accessibilityHidden(true)
                VStack(alignment: .leading, spacing: 2) {
                    Text("Your first workout")
                        .font(.subheadline.bold())
                        .accessibilityAddTraits(.isHeader)
                    Text(first.name)
                        .font(.subheadline)
                    Text(first.laterDay.map { "Planned for \($0)." } ?? "The app leads you through it, set by set.")
                        .font(.caption)
                        .foregroundStyle(.secondary)
                }
            }
            actions {
                Button { startFirstWorkout(first) } label: {
                    if startingWorkoutID == first.id {
                        ProgressView()
                    } else {
                        Text(first.laterDay == nil ? "Start your first workout" : "View workout")
                    }
                }
                .buttonStyle(.borderedProminent)
                .disabled(startingWorkoutID != nil || selection.isSelecting)
                .accessibilityIdentifier("tourStartButton")
                Button("Not now") { FirstWorkoutTour.end(for: userID) }
                    .buttonStyle(.bordered)
                    .accessibilityIdentifier("tourNotNowButton")
            }
            .controlSize(.small)
        }
        .padding(12)
        .frame(maxWidth: .infinity, alignment: .leading)
        .cardStyle()
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("firstWorkoutTourCard")
    }

    /// Starts today's workout in App Leads as the hero's Start does; a
    /// later day's opens its detail screen.
    private func startFirstWorkout(_ first: FirstWorkoutTour.FirstWorkout) {
        switch first.source {
        case .scheduled(let workout):
            if first.laterDay == nil {
                start(workout, choice: .appLeads)
            } else {
                selectedScheduledWorkout = workout
            }
        case .queued(let item):
            if first.laterDay == nil {
                startQueued(item, choice: .appLeads)
            } else {
                selectedQueuedWorkout = item
            }
        }
    }

    private var showBodyweightPrompt: Bool {
        bodyweightLoaded && BodyweightPrompt.shouldShow(
            lastMeasuredAt: lastBodyweightAt,
            dismissedAt: BodyweightPrompt.date(fromStored: bodyweightPromptDismissedAt)
        )
    }

    private var bodyweightPrompt: some View {
        promptCard(systemImage: AppIcon.bodyweight.systemImage, dismissLabel: "Not now", onDismiss: {
            bodyweightPromptDismissedAt = BodyweightPrompt.storedValue(for: Date())
        }) {
            Text("Weekly weigh-in")
                .font(.subheadline.bold())
            Text("Optional — log your bodyweight.")
                .font(.caption)
                .foregroundStyle(.secondary)
        } actions: {
            Button("Log") { showLogBodyweight = true }
                .buttonStyle(.borderedProminent)
        }
    }

    /// Accessibility sizes leave the text a sliver between the icon and the
    /// card's buttons, where it breaks mid-word, so the card stacks instead:
    /// icon and ×, then the text, then the buttons, each at full width.
    static func promptCardStacks(at size: DynamicTypeSize) -> Bool {
        size.isAccessibilitySize
    }

    /// The shared layout of Home's prompt cards.
    private func promptCard<Content: View, Actions: View>(
        systemImage: String,
        alignment: VerticalAlignment = .center,
        dismissLabel: String = "Dismiss",
        onDismiss: (() -> Void)? = nil,
        @ViewBuilder content: () -> Content,
        @ViewBuilder actions: () -> Actions
    ) -> some View {
        let icon = Image(systemName: systemImage)
            .font(.title3)
            .foregroundStyle(Color.Theme.accent)
        let text = VStack(alignment: .leading, spacing: 2) { content() }
        let dismiss = onDismiss.map { promptDismissButton(dismissLabel, action: $0) }
        return Group {
            if Self.promptCardStacks(at: dynamicTypeSize) {
                VStack(alignment: .leading, spacing: 8) {
                    HStack(alignment: .top) {
                        icon
                        Spacer(minLength: 12)
                        dismiss
                    }
                    text
                    VStack(alignment: .leading, spacing: 8) { actions() }
                        .controlSize(.small)
                }
            } else {
                HStack(alignment: alignment, spacing: 12) {
                    icon
                    text
                    Spacer()
                    HStack { actions() }
                        .controlSize(.small)
                    dismiss
                }
            }
        }
        .padding(12)
        .frame(maxWidth: .infinity, alignment: .leading)
        .cardStyle()
    }

    /// A prompt card's ×, with a 44-point target.
    private func promptDismissButton(_ label: String, action: @escaping () -> Void) -> some View {
        Button(action: action) {
            Image(systemName: "xmark")
                .font(.caption.bold())
                .foregroundStyle(.secondary)
                .frame(minWidth: 44, minHeight: 44)
                .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .accessibilityLabel(label)
    }

    // MARK: - Getting started

    /// The getting started card waits for the first workout tour to end, so
    /// Home shows one of the two at a time.
    @ViewBuilder
    private var gettingStartedSection: some View {
        if let tourUserID {
            FirstWorkoutTourReader(userID: tourUserID) { tourActive in
                gettingStartedCardIfVisible(tourActive: tourActive)
            }
        } else {
            gettingStartedCardIfVisible(tourActive: false)
        }
    }

    @ViewBuilder
    private func gettingStartedCardIfVisible(tourActive: Bool) -> some View {
        let healthAvailable = AppleHealthSync.shared.status.available
        if let checklist = gettingStarted,
           GettingStarted.isVisible(checklist, tourActive: tourActive, healthAvailable: healthAvailable) {
            gettingStartedCard(checklist.shownSteps(healthAvailable: healthAvailable))
                .transition(.opacity)
        }
    }

    /// "Getting started": a count, a row per step in the API's order, and ×.
    private func gettingStartedCard(_ steps: [GettingStarted.Step]) -> some View {
        let count = "\(steps.filter(\.done).count) of \(steps.count) done"
        let icon = Image(systemName: "checklist")
            .font(.title3)
            .foregroundStyle(Color.Theme.accent)
            .accessibilityHidden(true)
        let header = VStack(alignment: .leading, spacing: 2) {
            Text("Getting started")
                .font(.subheadline.bold())
            Text(count)
                .font(.caption)
                .foregroundStyle(.secondary)
        }
        .accessibilityElement(children: .ignore)
        .accessibilityLabel("Getting started, \(count)")
        .accessibilityAddTraits(.isHeader)
        .accessibilityIdentifier("gettingStartedHeader")
        let dismiss = promptDismissButton("Dismiss getting started", action: dismissGettingStartedCard)
            .accessibilityIdentifier("gettingStartedDismissButton")
        return VStack(alignment: .leading, spacing: 10) {
            if Self.promptCardStacks(at: dynamicTypeSize) {
                HStack(alignment: .top) {
                    icon
                    Spacer(minLength: 12)
                    dismiss
                }
                header
            } else {
                HStack(spacing: 12) {
                    icon
                    header
                    Spacer()
                    dismiss
                }
            }
            ForEach(steps) { step in
                gettingStartedRow(step)
            }
        }
        .padding(12)
        .frame(maxWidth: .infinity, alignment: .leading)
        .cardStyle()
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("gettingStartedCard")
    }

    /// A done row is a filled checkmark and not a button; an open one is an
    /// empty circle and a chevron that opens where the step is done.
    @ViewBuilder
    private func gettingStartedRow(_ step: GettingStarted.Step) -> some View {
        let label = HStack(alignment: .firstTextBaseline, spacing: 10) {
            Image(systemName: step.done ? "checkmark.circle.fill" : "circle")
                .foregroundStyle(step.done ? Color.Theme.accent : Color.secondary)
            VStack(alignment: .leading, spacing: 2) {
                Text(step.key.title)
                    .font(.subheadline)
                    .strikethrough(step.done)
                    .foregroundStyle(step.done ? Color.secondary : Color.primary)
                    .fixedSize(horizontal: false, vertical: true)
                if let hint = step.key.hint, !step.done {
                    Text(hint)
                        .font(.caption)
                        .foregroundStyle(.secondary)
                        .fixedSize(horizontal: false, vertical: true)
                }
            }
            Spacer(minLength: 0)
            if !step.done {
                Image(systemName: "chevron.right")
                    .font(.caption.bold())
                    .foregroundStyle(.tertiary)
            }
        }
        .frame(minHeight: 44)
        .contentShape(Rectangle())
        if step.done {
            label
                .accessibilityElement(children: .ignore)
                .accessibilityLabel(step.key.title)
                .accessibilityValue("done")
                .accessibilityIdentifier("gettingStartedRow-\(step.key.rawValue)")
        } else {
            Button { openGettingStartedStep(step.key) } label: { label }
                .buttonStyle(.plain)
                .accessibilityElement(children: .ignore)
                .accessibilityLabel(step.key.title)
                .accessibilityValue("not done")
                .accessibilityHint(step.key.hint ?? "")
                .accessibilityAddTraits(.isButton)
                .accessibilityIdentifier("gettingStartedRow-\(step.key.rawValue)")
        }
    }

    private func openGettingStartedStep(_ key: GettingStarted.StepKey) {
        switch key {
        case .scheduleWorkout: showAddSheet = true
        case .finishSession: navigation?.showTrainWorkouts()
        case .addActivity: showAddActivity = true
        case .connectIntegration: navigation?.openIntegrations()
        }
    }

    /// Hides the card at once; a failed call brings it back with the next load.
    private func dismissGettingStartedCard() {
        gettingStarted = nil
        Task {
            if let dismissed = try? await dismissGettingStarted() {
                gettingStarted = dismissed
            }
        }
    }

    /// "Workout in progress", in the hero's place: the session the app was
    /// closed in the middle of, with how long ago it started and the sets
    /// logged so far.
    private func unfinishedWorkoutCard(_ draft: WorkoutDraft) -> some View {
        HomeHeroCard(style: .emphasised()) {
            Text("Workout in progress")
                .font(.subheadline.weight(.semibold))
                .foregroundStyle(Color.Theme.accent)
                .accessibilityAddTraits(.isHeader)
            VStack(alignment: .leading, spacing: Theme.Spacing.xSmall) {
                Text(draft.workout.name)
                    .font(.title2.bold())
                TimelineView(.periodic(from: .now, by: 60)) { context in
                    Text(draft.progressSummary(now: context.date))
                        .font(.subheadline)
                        .foregroundStyle(.secondary)
                }
            }
            Button { resumedSession = ResumedSession(draft: draft) } label: {
                Label("Resume", systemImage: "play.fill")
                    .font(.headline)
                    .frame(maxWidth: .infinity)
            }
            .buttonStyle(.borderedProminent)
            .controlSize(.large)
            .accessibilityIdentifier("resumeWorkoutButton")
            Button("Discard", role: .destructive) { showDiscardUnfinished = true }
                .font(.subheadline)
                .buttonStyle(.bordered)
                .accessibilityIdentifier("discardWorkoutButton")
                .confirmationDialog("Discard this workout?", isPresented: $showDiscardUnfinished, titleVisibility: .visible) {
                    Button("Discard Workout", role: .destructive) { discardUnfinished() }
                    Button("Keep It", role: .cancel) {}
                } message: {
                    Text("The sets logged in \(draft.workout.name) won't be saved.")
                }
        }
    }

    @ViewBuilder
    private func resumedSessionContent(_ draft: WorkoutDraft) -> some View {
        if draft.mode == WorkoutDraft.appLeads {
            AppLeadsModeView(
                workout: draft.workout,
                sections: draft.sections,
                initialExercises: draft.restoredPlannedExercises,
                initialSupersets: draft.supersets,
                scheduledWorkoutID: draft.scheduledWorkoutID,
                resuming: draft,
                // A session saved while following a group rejoins it.
                together: draft.togetherSessionID.flatMap(UUID.init(uuidString:)).map {
                    TogetherLaunch(sessionID: $0, ownID: userSession.profile?.id, initial: nil)
                }
            ) {
                Task { await load() }
            }
        } else {
            WorkoutModeView(
                workout: draft.workout,
                sections: draft.sections,
                initialExercises: draft.restoredPlannedExercises,
                initialSupersets: draft.supersets,
                scheduledWorkoutID: draft.scheduledWorkoutID,
                scheduledWorkoutIDsByWorkoutID: draft.scheduledWorkoutIDsByWorkoutID,
                resuming: draft
            ) {
                Task { await load() }
            }
        }
    }

    private func loadUnfinished() {
        unfinished = WorkoutDraftStore.shared.load()
    }

    private func discardUnfinished() {
        WorkoutDraftStore.shared.remove()
        unfinished = nil
    }

    private var checkpointReminder: CheckpointReminder? {
        CheckpointReminder.current(
            checkpointSlots,
            offerDismissedAt: BodyweightPrompt.date(fromStored: checkpointOfferDismissedAt)
        )
    }

    private func checkpointCard(_ reminder: CheckpointReminder) -> some View {
        let title: String
        let detail: String
        switch reminder {
        case .due(let c):
            title = "Checkpoint today"
            detail = "\(c.movementName) at \(c.loadLabel) — first exercise, after your usual warm-up."
        case .taper(let c):
            title = "Checkpoint coming up"
            detail = "\(c.movementName) on \(c.scheduledDate?.formatted(.dateTime.weekday(.wide)) ?? "soon"). Ease off training volume until then."
        case .offered(let slot):
            title = "Time for a checkpoint"
            detail = "Your \(Checkpoints.slotTitle(slot.slot).lowercased()) lift is ready to retest."
        }
        var onDismiss: (() -> Void)?
        if case .offered = reminder {
            onDismiss = { checkpointOfferDismissedAt = BodyweightPrompt.storedValue(for: Date()) }
        }
        return promptCard(systemImage: AppIcon.checkpoints.systemImage, dismissLabel: "Not now", onDismiss: onDismiss) {
            Text(title)
                .font(.subheadline.bold())
            Text(detail)
                .font(.caption)
                .foregroundStyle(.secondary)
        } actions: {
            Button("View") { showCheckpoints = true }
                .buttonStyle(.borderedProminent)
        }
    }

    private func deloadCard(_ deload: Deload) -> some View {
        VStack(alignment: .leading, spacing: 8) {
            HStack(spacing: 12) {
                Image(systemName: "battery.50percent")
                    .font(.title3)
                    .foregroundStyle(Color.Theme.accent)
                VStack(alignment: .leading, spacing: 2) {
                    Text(deload.isActive ? "Deload week" : "Deload suggested: \(deload.signalTitle.lowercased())")
                        .font(.subheadline.bold())
                    if deload.isActive, let end = deload.endDate {
                        Text("Do \(deload.reductionPercent)% fewer working sets until \(end.formatted(.dateTime.weekday(.wide).month().day())). Adaptive workouts are already adjusted.")
                            .font(.caption)
                            .foregroundStyle(.secondary)
                    } else {
                        Text(deload.reason)
                            .font(.caption)
                            .foregroundStyle(.secondary)
                        Text(deload.responseSummary)
                            .font(.caption)
                            .foregroundStyle(.secondary)
                    }
                }
            }
            if deload.isOffered {
                let layout = Self.promptCardStacks(at: dynamicTypeSize)
                    ? AnyLayout(VStackLayout(alignment: .leading, spacing: 8))
                    : AnyLayout(HStackLayout())
                layout {
                    Button("Take a deload") { decideDeload(deload, accept: true) }
                        .buttonStyle(.borderedProminent)
                    Button("Dismiss") { decideDeload(deload, accept: false) }
                        .buttonStyle(.bordered)
                }
                .controlSize(.small)
                .disabled(isDecidingDeload)
            }
        }
        .padding(12)
        .frame(maxWidth: .infinity, alignment: .leading)
        .cardStyle()
    }

    private func decideDeload(_ offer: Deload, accept: Bool) {
        isDecidingDeload = true
        Task {
            let decided: Deload?
            if accept {
                decided = try? await APIClient.shared.acceptDeload(id: offer.id)
            } else {
                decided = try? await APIClient.shared.dismissDeload(id: offer.id)
            }
            await MainActor.run {
                isDecidingDeload = false
                if let decided {
                    deload = Deload.current([decided])
                }
            }
            if decided == nil { await loadDeload() }
        }
    }

    private func scheduleSuggestionCard(_ message: String) -> some View {
        promptCard(systemImage: "calendar.badge.clock", alignment: .top, onDismiss: {
            answerScheduleSuggestion(message, .reject)
        }) {
            Text("Make your plan fit your week")
                .font(.subheadline.bold())
            Text(message)
                .font(.caption)
                .foregroundStyle(.secondary)
        } actions: {
            Button("Got it") { answerScheduleSuggestion(message, .accept) }
                .buttonStyle(.borderedProminent)
        }
    }

    /// Either answer suppresses the next suggestion for 30 days; both are
    /// recorded for the rule's accept and reject rates.
    private func answerScheduleSuggestion(_ message: String, _ decision: SuggestionDecision) {
        scheduleSuggestionDismissedAt = BodyweightPrompt.storedValue(for: Date())
        scheduleSuggestion = nil
        Task {
            try? await APIClient.shared.recordSuggestionDecision(rule: "schedule_reshaping", decision, reason: message)
        }
    }

    private func painSuggestionCard(_ suggestion: PainSuggestion) -> some View {
        promptCard(systemImage: "arrow.triangle.swap", alignment: .top, onDismiss: {
            dismissPainSuggestion(suggestion)
        }) {
            Text(suggestion.title)
                .font(.subheadline.bold())
            Text(suggestion.message)
                .font(.caption)
                .foregroundStyle(.secondary)
        } actions: {
            Button("Swap it") { acceptPainSuggestion(suggestion) }
                .buttonStyle(.borderedProminent)
        }
    }

    private func acceptPainSuggestion(_ suggestion: PainSuggestion) {
        dismissedPainSuggestions.insert(suggestion.id)
        Task {
            if (try? await APIClient.shared.acceptPainSuggestion(id: suggestion.id)) == nil {
                await MainActor.run { _ = dismissedPainSuggestions.remove(suggestion.id) }
            }
        }
    }

    private func dismissPainSuggestion(_ suggestion: PainSuggestion) {
        dismissedPainSuggestions.insert(suggestion.id)
        Task {
            if (try? await APIClient.shared.dismissPainSuggestion(id: suggestion.id)) == nil {
                await MainActor.run { _ = dismissedPainSuggestions.remove(suggestion.id) }
            }
        }
    }

    /// Nothing today, later this week or in the queue: one empty state says so
    /// and points somewhere, rather than an empty line under each section.
    private func isWeekEmpty(_ plan: WeekPlan) -> Bool {
        ScheduleWeek.isWeekEmpty(scheduled: plan.scheduled, queuedCount: plan.queued.count)
    }

    /// The hero card, today's other workouts as rows under it, and Start Free
    /// Form. A workout in progress shows its own card above this.
    private func todaySection(_ plan: WeekPlan) -> some View {
        let today = HomeToday(plan, isResuming: unfinished != nil)
        return VStack(alignment: .leading, spacing: 10) {
            switch today.hero {
            case .inProgress:
                EmptyView()
            case .workout(let item):
                HStack {
                    if selection.isSelecting { selectionButton(for: source(item)) }
                    heroCard(item)
                }
            case .done:
                HomeHeroNote(text: "Done for today.", systemImage: "checkmark.circle.fill", tint: Color.Theme.success)
            case .nothingToday:
                HomeHeroNote(text: "Nothing scheduled for today.", systemImage: "calendar", tint: Color.Theme.accent)
            case .emptyWeek:
                emptyWeek
            }

            ForEach(today.rows) { item in
                HStack {
                    if selection.isSelecting { selectionButton(for: source(item)) }
                    todayRow(item)
                }
                if item.id != today.rows.last?.id {
                    Divider()
                }
            }

            Button { pendingStart = PendingSessionStart.gate { showFreeForm = true } } label: {
                Label("Start Free Form", systemImage: "plus.circle")
                    .frame(maxWidth: .infinity)
            }
            .buttonStyle(.bordered)
            .disabled(selection.isSelecting)
        }
    }

    private func heroCard(_ item: HomeToday.Item) -> some View {
        var onOpen: (() -> Void)?
        var onSkip: (() -> Void)?
        switch item {
        case .scheduled(let workout):
            onOpen = { open(workout) }
        case .pinned(let queued):
            if queued.workoutId != nil { onOpen = { open(queued) } }
            onSkip = { skipToday(queued) }
        }
        return TodayHeroCard(
            item: item,
            summary: summaries[item.id]?.text,
            isStarting: startingWorkoutID == item.id,
            isSelecting: selection.isSelecting,
            onOpen: onOpen,
            onStart: { choice in
                switch item {
                case .scheduled(let workout): start(workout, choice: choice)
                case .pinned(let queued): startQueued(queued, choice: choice)
                }
            },
            onSkip: onSkip
        )
    }

    @ViewBuilder
    private func todayRow(_ item: HomeToday.Item) -> some View {
        switch item {
        case .scheduled(let workout):
            TodayWorkoutRow(
                scheduledWorkout: workout,
                onNavigate: { open(workout) },
                onStart: selection.isSelecting ? nil : { start(workout, choice: $0) },
                isStarting: startingWorkoutID == workout.id
            )
        case .pinned(let queued):
            PinnedWorkoutRow(
                item: queued,
                onOpen: queued.workoutId == nil ? nil : { open(queued) },
                onSkip: selection.isSelecting ? nil : { skipToday(queued) }
            )
        }
    }

    /// A new account's Home: somewhere to go rather than a blank week.
    private var emptyWeek: some View {
        HomeHeroCard {
            Text("Nothing scheduled this week")
                .font(.headline)
                .accessibilityAddTraits(.isHeader)
            Text("Start a program from the Library, or build a workout of your own.")
                .font(.subheadline)
                .foregroundStyle(.secondary)
            if let tourUserID {
                FirstWorkoutTourGate(userID: tourUserID) {
                    Text("Pick a program or build a workout, and the app walks you through your first session.")
                        .font(.subheadline)
                        .foregroundStyle(.secondary)
                        .accessibilityIdentifier("firstWorkoutTourEmptyWeek")
                }
            }
            Button { navigation?.browseLibrary(.progressions) } label: {
                Text("Browse programs").frame(maxWidth: .infinity)
            }
            .buttonStyle(.borderedProminent)
            Button { navigation?.createWorkoutInTrain() } label: {
                Text("Create a workout").frame(maxWidth: .infinity)
            }
            .buttonStyle(.bordered)
        }
    }

    @ViewBuilder
    private func thisWeekSection(_ plan: WeekPlan) -> some View {
        let scheduled = ScheduleWeek.upcoming(plan.scheduled)
        let queuedWorkouts = plan.queued
        let pinnedDays = ScheduleWeek.pinnedDays(plan.queued, includesToday: false)
        VStack(alignment: .leading, spacing: 10) {
            HStack {
                SectionHeader("This Week", systemImage: "checklist")
                Spacer()
                Button(selection.isSelecting ? "Cancel" : "Select") {
                    if selection.isSelecting {
                        selection.cancel()
                    } else {
                        selection.begin()
                    }
                }
                .font(.subheadline)
                .disabled(!ScheduleWeek.hasToDos(scheduled: plan.scheduled, queuedCount: plan.queued.count))
                Button {
                    HomeThisWeekTip.used()
                    showAddSheet = true
                } label: {
                    Image(systemName: "plus")
                }
                .accessibilityLabel("Add to This Week")
                .disabled(selection.isSelecting)
                .homeTipPopover($thisWeekTip) { tipAppeared = true }
            }
            .background {
                // Read only while the tip needs it: it changes on every frame of a scroll.
                if placesTip {
                    Color.clear
                        .onGeometryChange(for: CGRect.self) { $0.frame(in: .global) } action: { tipSpace.header = $0 }
                }
            }
            .id(Self.thisWeekHeaderID)

            if scheduled.isEmpty && queuedWorkouts.isEmpty {
                if !isWeekEmpty(plan) {
                    Text("Nothing else scheduled this week.")
                        .font(.subheadline)
                        .foregroundStyle(.secondary)
                        .padding(.vertical, 4)
                }
            } else {
                ForEach(scheduled) { workout in
                    HStack {
                        if selection.isSelecting { selectionButton(for: source(workout)) }
                        TodayWorkoutRow(scheduledWorkout: workout) { open(workout) }
                    }
                    if workout.id != scheduled.last?.id {
                        Divider()
                    }
                }
                // Each later day's pinned workouts, under that day.
                ForEach(pinnedDays) { day in
                    ForEach(day.items) { item in
                        if !scheduled.isEmpty || day.id != pinnedDays.first?.id || item.id != day.items.first?.id {
                            Divider()
                        }
                        PinnedWorkoutRow(
                            item: item,
                            dayLabel: ScheduleWeek.dayLabel(day),
                            onOpen: item.workoutId == nil || selection.isSelecting ? nil : { selectedQueuedWorkout = item }
                        )
                    }
                }
                if (!scheduled.isEmpty || !pinnedDays.isEmpty) && !queuedWorkouts.isEmpty {
                    Divider()
                }
                ForEach(queuedWorkouts) { item in
                    HStack {
                        if selection.isSelecting { selectionButton(for: source(item)) }
                        QueuedWorkoutRow(
                            item: item,
                            isSelecting: selection.isSelecting,
                            onSelect: { if let source = source(item) { toggle(source) } },
                            onDelete: { remove(item) },
                            onToggleRepeat: { toggleRepeat(item) },
                            onAssign: { itemToAssign = item },
                            onOpen: item.workoutId == nil ? nil : { selectedQueuedWorkout = item },
                            onEdit: {
                                HomeThisWeekTip.used()
                                itemToEdit = item
                            }
                        )
                    }
                    if item.id != queuedWorkouts.last?.id {
                        Divider()
                    }
                }
            }
        }
    }

    // MARK: - Week actions

    /// A scheduled row's tap: picks it while selecting, else opens it.
    private func open(_ workout: ScheduledWorkout) {
        if selection.isSelecting {
            if let source = source(workout) { toggle(source) }
        } else {
            selectedScheduledWorkout = workout
        }
    }

    /// A pinned row's tap on Today: picks it while selecting, else opens it.
    private func open(_ item: QueuedWorkout) {
        if selection.isSelecting {
            if let source = source(item) { toggle(source) }
        } else {
            selectedQueuedWorkout = item
        }
    }

    /// Skips a pinned workout for today only; its other pinned days stay.
    private func skipToday(_ item: QueuedWorkout) {
        let weekday = ScheduleWeek.weekday(Date())
        Task {
            do {
                let updated = try await skipQueuedDay(item.id, weekday)
                plan.update { $0.replaceQueued(updated) }
            } catch {
                skipError = error
            }
        }
    }

    /// Removes the row at once and puts it back if the delete fails.
    private func remove(_ item: QueuedWorkout) {
        var removed: (index: Int, item: QueuedWorkout)?
        plan.update { removed = $0.removeQueued(id: item.id) }
        guard let removed else { return }
        Task {
            do {
                try await deleteQueued(item.id)
            } catch {
                plan.update { $0.restoreQueued(removed) }
                removeError = error
            }
        }
    }

    /// Flips the repeat at once and flips it back if the update fails.
    private func toggleRepeat(_ item: QueuedWorkout) {
        var flipped = item
        flipped.repeatWeekly.toggle()
        plan.update { $0.replaceQueued(flipped) }
        Task {
            do {
                let updated = try await updateQueued(flipped)
                plan.update { $0.replaceQueued(updated) }
            } catch {
                plan.update { $0.replaceQueued(item) }
                repeatError = error
            }
        }
    }

    @ViewBuilder
    private func selectionButton(for source: CombinedQueueSource?) -> some View {
        if let source {
            Button { toggle(source) } label: {
                Image(systemName: selection.isSelected(sourceID: source.id) ? "checkmark.circle.fill" : "circle")
            }
            .buttonStyle(.plain)
            .disabled(!selection.canSelect(sourceID: source.id, workoutID: source.workoutID))
        } else {
            Image(systemName: "circle")
                .foregroundStyle(.tertiary)
        }
    }

    private func source(_ scheduled: ScheduledWorkout) -> CombinedQueueSource? {
        guard let workoutID = scheduled.workoutId else { return nil }
        return CombinedQueueSource(id: "scheduled-\(scheduled.id)", workoutID: workoutID, scheduledWorkoutID: scheduled.id)
    }

    private func source(_ queued: QueuedWorkout) -> CombinedQueueSource? {
        guard let workoutID = queued.workoutId else { return nil }
        return CombinedQueueSource(id: "queued-\(queued.id)", workoutID: workoutID, scheduledWorkoutID: nil)
    }

    private func source(_ item: HomeToday.Item) -> CombinedQueueSource? {
        switch item {
        case .scheduled(let workout): return source(workout)
        case .pinned(let queued): return source(queued)
        }
    }

    private var availableSources: [CombinedQueueSource] {
        let scheduled = plan.value?.scheduled ?? []
        return ScheduleWeek.today(scheduled).compactMap { source($0) }
            + ScheduleWeek.upcoming(scheduled).compactMap { source($0) }
            + (plan.value?.queued ?? []).compactMap { source($0) }
    }

    private func toggle(_ source: CombinedQueueSource) {
        selection.toggle(sourceID: source.id, workoutID: source.workoutID)
    }

    private func startCombinedSession() {
        let selected = availableSources.filter { selection.isSelected(sourceID: $0.id) }
        guard (2...4).contains(selected.count) else { return }
        Task {
            do {
                var details: [WorkoutDetail] = []
                var scheduledIDs: [String: String] = [:]
                for source in selected {
                    let detail = try await fetchDetail(source.workoutID)
                    details.append(detail)
                    if let scheduledWorkoutID = source.scheduledWorkoutID {
                        scheduledIDs[detail.id] = scheduledWorkoutID
                    }
                }
                selection.cancel()
                let launch = WorkoutSessionLaunch.combined(details, scheduledWorkoutIDsByWorkoutID: scheduledIDs)
                pendingStart = PendingSessionStart.gate { combinedSession = launch }
            } catch {
                combineError = "One or more selected workouts could not be loaded."
            }
        }
    }

    // MARK: - Start

    /// Opens the session straight from Home in `picked`, or else the mode last
    /// used for the workout, or else its default. Combine needs a
    /// second workout, so it opens the detail screen's picker. A workout that
    /// won't load, has no exercises, or was already done today opens its detail
    /// screen, which explains why.
    private func start(_ workout: ScheduledWorkout, choice picked: WorkoutDetailView.StartChoice?) {
        guard startingWorkoutID == nil else { return }
        guard let workoutId = workout.workoutId else {
            selectedScheduledWorkout = workout
            return
        }
        startingWorkoutID = workout.id
        Task {
            let detail = try? await fetchDetail(workoutId)
            // Unknown logs count as maybe done: the detail screen checks again.
            let logs = try? await fetchLogs()
            startingWorkoutID = nil
            guard let detail, !detail.exercises.isEmpty,
                  let logs, SessionModeMemory.startsDirectly(workout, logs: logs) else {
                selectedScheduledWorkout = workout
                return
            }
            let choice = picked ?? SessionModeMemory.choice(rootId: detail.rootId, defaultMode: detail.defaultSessionMode)
            switch choice {
            case .youLead, .appLeads:
                SessionModeMemory.record(choice, rootId: detail.rootId)
                let session = HomeSession(launch: .single(detail, mode: choice.rawValue), scheduledWorkoutID: workout.id)
                pendingStart = PendingSessionStart.gate { homeSession = session }
            case .combine:
                pendingStart = PendingSessionStart.gate { combineStart = workout }
            }
        }
    }

    /// Opens a queued workout's session in `picked`, or else as `start` picks
    /// the mode. One that won't load, has no exercises, or was last combined
    /// opens its detail screen.
    private func startQueued(_ item: QueuedWorkout, choice picked: WorkoutDetailView.StartChoice?) {
        guard startingWorkoutID == nil else { return }
        guard let workoutId = item.workoutId else {
            selectedQueuedWorkout = item
            return
        }
        startingWorkoutID = item.id
        Task {
            let detail = try? await fetchDetail(workoutId)
            startingWorkoutID = nil
            guard let detail, !detail.exercises.isEmpty else {
                selectedQueuedWorkout = item
                return
            }
            let choice = picked ?? SessionModeMemory.choice(rootId: detail.rootId, defaultMode: detail.defaultSessionMode)
            guard choice != .combine else {
                selectedQueuedWorkout = item
                return
            }
            SessionModeMemory.record(choice, rootId: detail.rootId)
            let session = HomeSession(launch: .single(detail, mode: choice.rawValue), scheduledWorkoutID: nil)
            pendingStart = PendingSessionStart.gate { homeSession = session }
        }
    }

    // MARK: - Data

    /// Everything that decides where This Week sits; each load that fails
    /// leaves its card out.
    private func loadThroughThisWeek() async {
        async let week: Void = load()
        async let checklist: Void = loadGettingStarted()
        async let invites: Void = togetherInvites.load()
        async let bodyweight: Void = loadBodyweight()
        async let checkpoints: Void = loadCheckpoints()
        async let deloads: Void = loadDeload()
        async let pain: Void = loadPainSuggestions()
        async let schedule: Void = loadScheduleSuggestion()
        _ = await (week, checklist, invites, bodyweight, checkpoints, deloads, pain, schedule)
    }

    /// Nothing shows until the first load answers; a failed load keeps what
    /// was there.
    private func loadGettingStarted() async {
        guard let fetchGettingStarted, let loaded = try? await fetchGettingStarted() else { return }
        gettingStarted = loaded
    }

    private func reloadGettingStarted() {
        Task { await loadGettingStarted() }
    }

    /// A session's cover closed: what it saved may have ticked a step.
    private func sessionClosed() {
        loadUnfinished()
        reloadGettingStarted()
    }

    private func loadFriendsPosts() async {
        friendsPosts = await HomeFriendsSection.load()
    }

    private func load() async {
        async let summaries: Void = loadSummaries()
        await loadPlan()
        await summaries
    }

    /// A failed load keeps the summaries there were.
    private func loadSummaries() async {
        guard let loaded = try? await fetchSummaries() else { return }
        summaries = loaded
    }

    private func loadPlan() async {
        plan.begin()
        do {
            plan.finish(.success(try await fetchPlan()), isEmpty: { _ in false })
        } catch {
            plan.finish(.failure(error), isEmpty: { _ in false })
        }
    }

    private func loadScheduleSuggestion() async {
        let previous = BodyweightPrompt.date(fromStored: scheduleSuggestionDismissedAt)
        guard let suggestion = try? await APIClient.shared.scheduleSuggestion(previousDismissal: previous) else { return }
        scheduleSuggestion = suggestion
    }

    private func loadPainSuggestions() async {
        guard let suggestions = try? await APIClient.shared.listPainSuggestions() else { return }
        painSuggestions = suggestions
    }

    private func loadDeload() async {
        guard let deloads = try? await APIClient.shared.listDeloads() else { return }
        deload = Deload.current(deloads)
    }

    private func loadCheckpoints() async {
        guard let slots = try? await APIClient.shared.listCheckpoints() else { return }
        checkpointSlots = slots
    }

    private func loadBodyweight() async {
        guard let entries = try? await APIClient.shared.listBodyweight() else { return }
        lastBodyweightAt = entries.compactMap(\.measuredDate).max()
        bodyweightLoaded = true
    }
}

/// A saved session reopened from Home's "Workout in progress" hero.
private struct ResumedSession: Identifiable {
    let id = UUID()
    let draft: WorkoutDraft
}

/// A session started from Home, with the scheduled day it completes, if any. Captured
/// whole for `fullScreenCover(item:)`, as `WorkoutSessionLaunch` explains.
private struct HomeSession: Identifiable {
    let launch: WorkoutSessionLaunch
    /// Nil for a queued workout, which completes no scheduled day.
    let scheduledWorkoutID: String?
    var id: UUID { launch.id }
}
