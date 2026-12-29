import SwiftUI
import AuthKit

// Represents either a standalone exercise or a superset group within a section.
private enum SectionItem: Identifiable {
    case exercise(WorkoutExercise)
    case superset(Superset, [WorkoutExercise])

    var id: String {
        switch self {
        case .exercise(let e): return "ex-\(e.id)"
        case .superset(let s, _): return "ss-\(s.id)"
        }
    }
}

// Identifies which rest timer the user tapped for editing.
private enum RestTimerEditTarget: Identifiable {
    case exercise(WorkoutExercise, defaultRest: Int)

    var id: String {
        switch self {
        case .exercise(let e, _): return "ex-\(e.id)"
        }
    }

    var currentSeconds: Int {
        switch self {
        case .exercise(let e, let def): return e.restDuration ?? def
        }
    }
}

struct WorkoutDetailView: View {
    @Environment(\.dismiss) private var dismiss
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize
    // Scales the Scheduled rows' icon column with Dynamic Type so the icon
    // never spills into its label at accessibility sizes.
    @ScaledMetric(relativeTo: .body) private var scheduledIconWidth: CGFloat = 20
    @EnvironmentObject var userSession: UserSession
    @Environment(AppNavigation.self) private var navigation: AppNavigation?

    /// At accessibility sizes an exercise name squeezed beside its type capsules,
    /// a superset name beside its capsules and buttons, and the Details mode
    /// beside its rest values all wrap mid-word or collide, so each row puts
    /// those parts on lines of their own.
    static func stacksRowParts(at size: DynamicTypeSize) -> Bool {
        size.isAccessibilitySize
    }

    /// The navigation bar keeps its title to one line, which cuts a workout's name
    /// to "QA 17 Worko…" at accessibility sizes, so the page opens with the name
    /// there and the bar leaves it out.
    static func showsNameInPage(at size: DynamicTypeSize) -> Bool {
        size.isAccessibilitySize
    }

    /// The Exercise Rest sheet's fixed height clips its field and footer at
    /// accessibility sizes, so it opens full height there.
    static func restSheetDetents(at size: DynamicTypeSize) -> Set<PresentationDetent> {
        size.isAccessibilitySize ? [.large] : [.height(260)]
    }

    /// At accessibility sizes the Start Workout confirmation dialog opens as a
    /// small popover over the tall Start button, with room for about one choice
    /// and the last one never fully on screen, so the choices open in a
    /// full-height sheet there instead.
    static func startChoicesUseSheet(at size: DynamicTypeSize) -> Bool {
        size.isAccessibilitySize
    }

    enum StartChoice: String, CaseIterable {
        case youLead, appLeads, combine

        /// `lastUsed` is the mode remembered for the workout; it reads
        /// "(Last Used)" in place of "(Default)".
        func title(defaultMode: String, lastUsed: StartChoice? = nil) -> String {
            let name: String
            switch self {
            case .youLead: name = "You Lead"
            case .appLeads: name = "App Leads"
            case .combine: name = "Combine with Other Workout"
            }
            if self == lastUsed { return "\(name) (Last Used)" }
            if rawValue == defaultMode { return "\(name) (Default)" }
            return name
        }

        /// Every choice, the preselected one first.
        static func ordered(preselected: StartChoice) -> [StartChoice] {
            [preselected] + allCases.filter { $0 != preselected }
        }
    }

    // Display info available before the detail loads.
    private let initialWorkout: Workout?
    private let initialName: String
    private let loadWorkoutId: String
    /// Non-nil when opened from a scheduled instance (Home / Schedule). Drives the
    /// schedule header, completion state, and links the session to the scheduled day.
    private let scheduledWorkout: ScheduledWorkout?
    private let onUpdated: (Workout) -> Void
    private let onDeleted: (String) -> Void  // passes rootId
    /// The workout was archived: it leaves the library (passes rootId). Not a delete.
    private let onArchived: (String) -> Void
    private let reportContext: ContentReportContext?
    /// Started once the detail loads — Combine picked from Home's Start.
    private let autoStart: StartChoice?

    /// Opened from My Routines / Coach — a workout the user owns or manages.
    init(workout: Workout,
         reportContext: ContentReportContext? = nil,
         onUpdated: @escaping (Workout) -> Void,
         onDeleted: @escaping (String) -> Void,
         onArchived: @escaping (String) -> Void = { _ in }) {
        self.initialWorkout = workout
        self.initialName = workout.name
        self.loadWorkoutId = workout.id
        self.scheduledWorkout = nil
        self.reportContext = reportContext
        self.autoStart = nil
        self.onUpdated = onUpdated
        self.onDeleted = onDeleted
        self.onArchived = onArchived
    }

    /// Opened from Home / Schedule — a scheduled instance of a workout. Editing is
    /// still gated on ownership (editPermission), exactly as in My Routines.
    init(scheduledWorkout: ScheduledWorkout, reportContext: ContentReportContext? = nil,
         autoStart: StartChoice? = nil) {
        self.autoStart = autoStart
        self.initialWorkout = nil
        self.initialName = scheduledWorkout.workoutName.isEmpty ? "Workout" : scheduledWorkout.workoutName
        self.loadWorkoutId = scheduledWorkout.workoutId ?? ""
        self.scheduledWorkout = scheduledWorkout
        if let reportContext {
            self.reportContext = reportContext
        } else if let coachUserId = scheduledWorkout.coachUserId,
                  let relationshipId = scheduledWorkout.coachClientRelationshipId,
                  let workoutId = scheduledWorkout.workoutId {
            self.reportContext = ContentReportContext(
                reportedUserId: coachUserId,
                relationshipId: relationshipId,
                contentType: "workout",
                contentId: workoutId,
                userName: scheduledWorkout.coachName ?? "Coach"
            )
        } else {
            self.reportContext = nil
        }
        self.onUpdated = { _ in }
        self.onDeleted = { _ in }
        self.onArchived = { _ in }
    }

    /// Opened by workout id with no schedule context (e.g. a queued workout on Home).
    /// Loads the detail; editing stays gated on ownership (editPermission).
    init(workoutId: String, workoutName: String, reportContext: ContentReportContext? = nil) {
        self.initialWorkout = nil
        self.initialName = workoutName.isEmpty ? "Workout" : workoutName
        self.loadWorkoutId = workoutId
        self.scheduledWorkout = nil
        self.reportContext = reportContext
        self.autoStart = nil
        self.onUpdated = { _ in }
        self.onDeleted = { _ in }
        self.onArchived = { _ in }
    }

    private var currentWorkoutId: String { detail?.id ?? loadWorkoutId }

    // Permission + display derived from the loaded detail, falling back to the initial
    // workout (owned) before load. Scheduled entries carry no initial workout, so they
    // render read-only until the detail (and its real edit_permission) arrives.
    private var editPermission: String { detail?.editPermission ?? initialWorkout?.editPermission ?? "skipOnly" }
    // edit_permission is the author's setting; a workout added from the
    // Marketplace carries "full" but isn't the user's. Before the detail
    // loads, the owned initial workout (My Routines) still counts.
    private var canEdit: Bool {
        editPermission == "full" && (detail?.isOwned(by: userSession.profile?.id) ?? true)
    }
    private var displayName: String { detail?.name ?? initialName }
    /// Only the loaded page shows the name itself; until then the bar keeps it.
    private var removedBarItem: ToolbarDefaultItemKind? {
        detail != nil && Self.showsNameInPage(at: dynamicTypeSize) ? .title : nil
    }
    private var sessionDefaultMode: String { detail?.defaultSessionMode ?? initialWorkout?.defaultSessionMode ?? "youLead" }
    private var detailRootId: String { detail?.rootId ?? initialWorkout?.rootId ?? "" }
    private var lastUsedChoice: StartChoice? { SessionModeMemory.lastUsed(rootId: detailRootId) }
    private var startChoices: [StartChoice] {
        StartChoice.ordered(preselected: SessionModeMemory.choice(rootId: detailRootId, defaultMode: sessionDefaultMode))
    }

    /// A full Workout value (needed by the session views) built from the loaded detail.
    private var builtWorkout: Workout? {
        guard let d = detail else { return initialWorkout }
        return Workout(
            id: d.id, name: d.name, workoutType: d.workoutType,
            defaultSessionMode: d.defaultSessionMode, defaultRestDuration: d.defaultRestDuration,
            setupDuration: d.setupDuration, editPermission: d.editPermission, notes: d.notes,
            sportId: d.sportId, sportName: d.sportName, exerciseCount: d.exerciseCount,
            rootId: d.rootId, version: d.version, createdAt: "", updatedAt: ""
        )
    }

    @State private var detail: WorkoutDetail?
    @State private var completionLog: WorkoutLogSummary?
    @State private var selectedLog: WorkoutLogSummary?
    @State private var isLoading = false
    @State private var sectionContentsDeleted = false
    @State private var showAddExercise = false
    @State private var showEditWorkout = false
    @State private var showDeleteConfirm = false
    @State private var archiveRequest: ArchiveRequest?
    @State private var restoreError: Error?
    @State private var removeExerciseError: Error?
    @State private var removeGroupError: Error?
    /// Groups whose delete is still running, so a second tap doesn't fail on
    /// one that is already gone.
    @State private var removingGroupIDs: Set<String> = []
    @State private var exerciseToEdit: WorkoutExercise?
    @State private var sessionLaunch: WorkoutSessionLaunch?
    @State private var showModeSelection = false
    @State private var didAutoStart = false
    @State private var showModeSheet = false
    @State private var pendingStartChoice: StartChoice?
    /// "Work Out Together" picked in the start choices sheet, opened on dismiss.
    @State private var pendingTogether = false
    /// The together lobby this workout hosts.
    @State private var showTogether = false
    /// A saved session the app was closed in the middle of. The start
    /// choices say that starting discards it, and starting does.
    @State private var hasUnfinishedWorkout = false
    @State private var showCombinePicker = false
    @State private var combineError: String?
    @State private var supersetToAddExercise: Superset?
    @State private var isCloning = false
    @State private var cloneSuccess = false
    @State private var cloneError: String?
    @State private var showHistory = false
    @State private var showVersions = false
    @State private var showSchedule = false
    @State private var showAddToQueue = false
    @State private var showSendToFriend = false
    @State private var showPrependWarmupConfirm = false
    @State private var prependWarmupError: String?
    @State private var isReordering = false
    /// This visit may show the Start Workout tip, decided as the screen appears.
    @State private var startTipVisit = false
    @State private var showSupersetBuilder = false
    @State private var supersetBuilderSelection = SupersetBuilderSelection()
    @State private var supersetActionError: String?

    @State private var restEditTarget: RestTimerEditTarget?
    @State private var supersetToEdit: Superset?
    @State private var showFlagSheet = false
    @State private var flagSuccess = false
    @State private var showAdaptiveConfirm = false
    @State private var isSavingAdaptive = false
    @State private var adaptiveError: String?
    @State private var replacedVersionID: String?
    @State private var showVersionReplaced = false
    @State private var adaptiveCopyCreated = false
    // Engine suggestions on a workout that is not opted in.
    @State private var suggestions: [EngineSuggestion] = []
    /// The workout's movements, for the combined muscle diagram.
    @State private var movements: [Movement] = []

    /// Section items — standalone exercises and supersets interleaved in one
    /// order, so a superset can sit anywhere among the exercises rather than
    /// always trailing them.
    ///
    /// A superset takes the position of its lowest-sorted member. That keeps
    /// exercises and groups in a single ordering space, which is what lets the
    /// existing `reorderExercises` endpoint persist the whole arrangement —
    /// `Superset.sortOrder` has no reorder endpoint behind it and is not used
    /// for placement here.
    private var itemsBySection: [(WorkoutSection, [SectionItem])] {
        let sections = WorkoutSection.ordered(detail?.sections ?? [])
        let exercises = detail?.exercises ?? []
        let supersets = detail?.supersets ?? []

        return sections.compactMap { section in
            var positioned: [(Int, SectionItem)] = exercises
                .filter {
                    WorkoutSection.selectedID(in: sections, sectionId: $0.sectionId, legacyName: $0.section) == section.id
                        && $0.supersetId == nil
                }
                .map { ($0.sortOrder, SectionItem.exercise($0)) }

            for superset in supersets where WorkoutSection.selectedID(
                in: sections, sectionId: superset.sectionId, legacyName: superset.section
            ) == section.id {
                let members = exercises
                    .filter { $0.supersetId == superset.id }
                    .sorted { $0.sortOrder < $1.sortOrder }
                // A memberless superset has no position to derive; park it at
                // the end rather than dropping it from the list entirely.
                positioned.append((members.first?.sortOrder ?? Int.max,
                                   SectionItem.superset(superset, members)))
            }

            let items = positioned.sorted { $0.0 < $1.0 }.map { $0.1 }
            return items.isEmpty ? nil : (section, items)
        }
    }

    var body: some View {
        screenContent.diagnosticsScreen("WorkoutDetail")
    }

    @ViewBuilder private var screenContent: some View {
        navigationContent
            .sheet(isPresented: $showAddExercise, onDismiss: reloadReplacedVersion) {
                SlotDrillDownView(workoutId: currentWorkoutId, sections: detail?.sections ?? [],
                                  onWorkoutReplaced: workoutReplaced) { exercise in
                    detail?.exercises.append(exercise)
                    if let guideUserID { FirstWorkoutGuide.exerciseAdded(rootID: detailRootId, for: guideUserID) }
                    // A slot's options and preselected exercise come only with the detail.
                    if exercise.isSlot { Task { await load(id: currentWorkoutId) } }
                }
            }
            .sheet(isPresented: $showSupersetBuilder, onDismiss: reloadReplacedVersion) {
                SupersetBuilderSheet(
                    workoutId: currentWorkoutId,
                    sections: detail?.sections ?? [],
                    exercises: detail?.exercises ?? [],
                    initialSelection: supersetBuilderSelection,
                    onWorkoutReplaced: workoutReplaced
                ) { updated in
                    detail = updated
                }
            }
            .sheet(item: $supersetToAddExercise, onDismiss: reloadReplacedVersion) { superset in
                SlotDrillDownView(
                    workoutId: currentWorkoutId,
                    sections: detail?.sections ?? [],
                    supersetId: superset.id,
                    lockedSection: superset.section,
                    lockedSectionId: superset.sectionId,
                    onWorkoutReplaced: workoutReplaced
                ) { exercise in
                    detail?.exercises.append(exercise)
                    if exercise.isSlot { Task { await load(id: currentWorkoutId) } }
                }
            }
            .sheet(item: $exerciseToEdit, onDismiss: reloadReplacedVersion) { exercise in
                let groupKind = exercise.supersetId.flatMap { id in
                    detail?.supersets.first { $0.id == id }?.groupKind
                }
                if exercise.isSlot {
                    MovementSlotEditorView(workoutId: currentWorkoutId, existing: exercise,
                                           sections: detail?.sections ?? [],
                                           onRemoveFromGroup: { assign(exercise, toSupersetId: nil) },
                                           onWorkoutReplaced: workoutReplaced) { updated in
                        if let i = detail?.exercises.firstIndex(where: { $0.id == updated.id }) {
                            detail?.exercises[i] = updated
                        }
                        Task { await load(id: currentWorkoutId) }
                    }
                } else {
                    EditWorkoutExerciseView(workoutId: currentWorkoutId, exercise: exercise,
                                            sections: detail?.sections ?? [], groupKind: groupKind,
                                            onRemoveFromGroup: { assign(exercise, toSupersetId: nil) },
                                            onWorkoutReplaced: workoutReplaced) { updated in
                        if let i = detail?.exercises.firstIndex(where: { $0.id == updated.id }) {
                            detail?.exercises[i] = updated
                        }
                    }
                }
            }
            .sheet(isPresented: $showSchedule) {
                ScheduleWorkoutSheet(workoutId: currentWorkoutId, workoutName: displayName, onScheduled: { scheduled in
                    if FirstWorkoutGuide.isThisWeek(scheduled) { guidePutOnThisWeek() }
                })
            }
            .sheet(item: $selectedLog) { log in
                WorkoutLogDetailView(logID: log.id, title: log.workoutName)
            }
            .sheet(isPresented: $showAddToQueue) {
                AddQueuedWorkoutSheet(onSaved: { _ in guidePutOnThisWeek() }, preselectedWorkout: builtWorkout)
            }
            .fullScreenCover(isPresented: $showTogether) {
                if let detail {
                    NavigationStack {
                        TogetherLobbyView(role: .host(detail)) { showTogether = false }
                    }
                }
            }
            .sheet(isPresented: $showSendToFriend) {
                if let ownID = userSession.profile?.id {
                    SendWorkoutSheet(workoutID: currentWorkoutId, workoutName: displayName, ownID: ownID)
                }
            }
            .sheet(isPresented: $showCombinePicker) {
                CombinedWorkoutPickerSheet(excludedWorkoutIDs: [currentWorkoutId]) { selected in
                    combine(with: selected)
                }
            }
            .sheet(isPresented: $showEditWorkout, onDismiss: editWorkoutDismissed) { editWorkoutSheet }
            .sheet(item: $restEditTarget, onDismiss: reloadReplacedVersion) { target in
                RestTimerEditSheet(
                    target: target,
                    workoutId: currentWorkoutId,
                    onWorkoutReplaced: workoutReplaced
                ) { updatedExercise in
                    if let e = updatedExercise,
                       let i = detail?.exercises.firstIndex(where: { $0.id == e.id }) {
                        detail?.exercises[i].restDuration = e.restDuration
                    }
                }
            }
            .sheet(item: $supersetToEdit, onDismiss: reloadReplacedVersion) { superset in
                let members = (detail?.exercises ?? [])
                    .filter { $0.supersetId == superset.id }
                    .sorted { $0.sortOrder < $1.sortOrder }
                SupersetSettingsSheet(
                    superset: superset,
                    workoutId: currentWorkoutId,
                    sections: detail?.sections ?? [],
                    members: members,
                    onReorder: { newOrder in reorderSupersetMembers(superset, newOrder: newOrder) },
                    onRemoveMember: { exercise in try await saveAssignment(exercise, toSupersetId: nil) },
                    onWorkoutReplaced: workoutReplaced
                ) { updated in
                    if let i = detail?.supersets.firstIndex(where: { $0.id == updated.id }) {
                        detail?.supersets[i] = updated
                    }
                }
            }
            .sheet(isPresented: $showFlagSheet) {
                if let sw = scheduledWorkout {
                    FlagWorkoutSheet(scheduledWorkout: sw) { _ in flagSuccess = true }
                }
            }
            .fullScreenCover(item: $sessionLaunch) { workoutModeContent($0) }
            .confirmationDialog("Delete \"\(displayName)\"?", isPresented: $showDeleteConfirm, titleVisibility: .visible) {
                Button("Delete", role: .destructive) {
                    Task {
                        try? await APIClient.shared.deleteWorkout(id: currentWorkoutId)
                        await MainActor.run { onDeleted(detailRootId); dismiss() }
                    }
                }
            }
            .archiveWorkoutFlow($archiveRequest) { _ in
                onArchived(detailRootId)
                dismiss()
            }
            .errorAlert("Couldn't Restore Workout", error: $restoreError)
            .errorAlert("Couldn't Remove Exercise", error: $removeExerciseError)
            .errorAlert("Couldn't Remove Group", error: $removeGroupError)
            .confirmationDialog("Prepend Rotator Cuff Warm-Up?", isPresented: $showPrependWarmupConfirm, titleVisibility: .visible) {
                Button("Prepend Warm-Up") { prependWarmup() }
                Button("Cancel", role: .cancel) {}
            } message: {
                Text("Adds External Rotation × 15, Internal Rotation × 15, Scapular Wall Slide × 12, and Bird Dog × 10 to the start of your warmup section.")
            }
            .alert("Cloned to Train", isPresented: $cloneSuccess) {
                Button("OK", role: .cancel) {}
            } message: {
                Text("A copy of \"\(displayName)\" has been added to your routines.")
            }
            .alert("Workout Updated", isPresented: $showVersionReplaced) {
                Button("OK", role: .cancel) {}
            } message: {
                Text(WorkoutVersionResolver.replacedMessage)
            }
            .alert("Could Not Clone", isPresented: Binding(get: { cloneError != nil }, set: { if !$0 { cloneError = nil } })) {
                Button("OK", role: .cancel) {}
            } message: { Text(cloneError ?? "") }
            .alert("Action Failed", isPresented: Binding(get: { supersetActionError != nil }, set: { if !$0 { supersetActionError = nil } })) {
                Button("OK", role: .cancel) {}
            } message: { Text(supersetActionError ?? "") }
            .alert("Could Not Combine Workouts", isPresented: Binding(get: { combineError != nil }, set: { if !$0 { combineError = nil } })) {
                Button("OK", role: .cancel) {}
            } message: { Text(combineError ?? "") }
            .alert("Could Not Add Warm-Up", isPresented: Binding(get: { prependWarmupError != nil }, set: { if !$0 { prependWarmupError = nil } })) {
                Button("OK", role: .cancel) {}
            } message: { Text(prependWarmupError ?? "") }
            .confirmationDialog("Make This Workout Adaptive?", isPresented: $showAdaptiveConfirm, titleVisibility: .visible) {
                Button("Make Adaptive") { saveAdaptive(true, confirmDivergence: true) }
                Button("Cancel", role: .cancel) {}
            } message: {
                if let detail { Text(AdaptiveOptIn.confirmationMessage(detail)) }
            }
            .alert("Adaptive Copy Created", isPresented: $adaptiveCopyCreated) {
                Button("OK", role: .cancel) {}
            } message: {
                Text("Your adaptive copy is in Train. The trainer's workout is unchanged.")
            }
            .alert("Could Not Update", isPresented: Binding(get: { adaptiveError != nil }, set: { if !$0 { adaptiveError = nil } })) {
                Button("OK", role: .cancel) {}
            } message: { Text(adaptiveError ?? "") }
            .alert("Report Submitted", isPresented: $flagSuccess) {
                Button("OK", role: .cancel) {}
            } message: {
                Text("Your feedback will be reviewed.")
            }
            .navigationDestination(isPresented: $showHistory) {
                WorkoutSessionHistoryView(workoutId: currentWorkoutId, workoutName: displayName)
            }
            .navigationDestination(isPresented: $showVersions) {
                WorkoutVersionHistoryView(workoutId: currentWorkoutId) { newId in
                    Task { await load(id: newId) }
                }
            }
    }

    @ViewBuilder
    private var editWorkoutSheet: some View {
        if let detail {
            EditWorkoutView(
                workoutId: detail.id,
                initialName: detail.name,
                initialSessionMode: detail.defaultSessionMode,
                initialRestDuration: detail.defaultRestDuration,
                initialSetupDuration: detail.setupDuration,
                initialSportId: detail.sportId,
                initialNotes: detail.notes,
                initialSections: detail.sections,
                onSectionsChanged: { sections in
                    self.detail?.sections = sections
                },
                onSectionContentsDeleted: { sectionContentsDeleted = true },
                onWorkoutReplaced: workoutReplaced
            ) { updated in
                // The reload below covers a deleted section's exercises too.
                sectionContentsDeleted = false
                onUpdated(updated)
                // The server creates a new workout version (new UUID) on every metadata
                // edit and copies exercises into it with new exercise IDs.  We must
                // reload so that detail.id and all exercise IDs stay in sync; keeping
                // stale exercise objects would cause every subsequent exercise PUT to 404.
                Task { await load(id: updated.id) }
            }
        }
    }

    @ViewBuilder
    private func workoutModeContent(_ launch: WorkoutSessionLaunch) -> some View {
        if launch.isCombined {
            WorkoutModeView(
                workout: launch.workout,
                sections: launch.sections,
                initialExercises: launch.exercises,
                initialSupersets: launch.supersets,
                scheduledWorkoutID: scheduledWorkout?.id,
                scheduledWorkoutIDsByWorkoutID: launch.scheduledWorkoutIDsByWorkoutID
            ) {
                Task { await reloadAfterSession() }
            }
        } else if launch.mode == "appLeads" {
            AppLeadsModeView(
                workout: launch.workout,
                sections: launch.sections,
                initialExercises: launch.exercises,
                initialSupersets: launch.supersets,
                scheduledWorkoutID: scheduledWorkout?.id
            ) {
                Task { await reloadAfterSession() }
            }
        } else {
            WorkoutModeView(
                workout: launch.workout,
                sections: launch.sections,
                initialExercises: launch.exercises,
                initialSupersets: launch.supersets,
                scheduledWorkoutID: scheduledWorkout?.id
            ) {
                Task { await reloadAfterSession() }
            }
        }
    }

    private var navigationContent: some View {
        Group {
            if isLoading {
                ProgressView().frame(maxWidth: .infinity, maxHeight: .infinity)
            } else if let detail {
                exerciseList(detail)
            } else if scheduledWorkout != nil && loadWorkoutId.isEmpty {
                ContentUnavailableView("No workout linked", systemImage: "exclamationmark.triangle")
            } else {
                ContentUnavailableView("Could not load workout", systemImage: "exclamationmark.triangle")
            }
        }
        .navigationTitle(displayName)
        .bugReportToolbarItem()
        .navigationBarTitleDisplayMode(.inline)
        .toolbar(removing: removedBarItem)
        .safeAreaInset(edge: .top) {
            if let guideUserID {
                FirstWorkoutGuideStrip(userID: guideUserID, workoutRootID: detailRootId)
            }
        }
        .onAppear {
            startTipVisit = autoStart == nil && !isPresenting && ScreenTips.mayShow(tourOnScreen: false)
        }
        .onDisappear { startTipVisit = false }
        // Held back once reordering or a sheet starts, until the next visit.
        .onChange(of: isReordering) { _, reordering in
            if reordering { startTipVisit = false }
        }
        .onChange(of: isPresenting) { _, presenting in
            if presenting { startTipVisit = false }
        }
        .task {
            await load()
            if let autoStart, !didAutoStart, detail?.exercises.isEmpty == false {
                didAutoStart = true
                start(autoStart)
            }
        }
        .safeAreaInset(edge: .bottom) {
            if let detail, !detail.exercises.isEmpty, !(scheduledWorkout != nil && completionLog != nil) {
                Button {
                    WorkoutStartTip.used()
                    hasUnfinishedWorkout = WorkoutDraftStore.shared.load() != nil
                    if Self.startChoicesUseSheet(at: dynamicTypeSize) {
                        showModeSheet = true
                    } else {
                        showModeSelection = true
                    }
                } label: {
                    Label("Start Workout", systemImage: "play.fill")
                        .frame(maxWidth: .infinity)
                        .padding()
                        .background(Color.Theme.accent)
                        .foregroundStyle(Color.Theme.onTint)
                        .clipShape(RoundedRectangle(cornerRadius: 14))
                        .padding(.horizontal)
                        .padding(.bottom, 8)
                }
                .screenTip(startTip, arrowEdge: .bottom)
                .confirmationDialog("Start Workout", isPresented: $showModeSelection, titleVisibility: .visible) {
                    // Both session modes are part of the free v1 scope.
                    ForEach(startChoices, id: \.self) { choice in
                        Button(choice.title(defaultMode: sessionDefaultMode, lastUsed: lastUsedChoice)) { start(choice) }
                    }
                    // Hosting runs App Leads only.
                    Button(Self.togetherTitle) { showTogether = true }
                    Button("Cancel", role: .cancel) {}
                } message: {
                    if hasUnfinishedWorkout { Text(Self.discardsUnfinishedMessage) }
                }
            }
        }
        // A session or the combine picker can't present until this sheet is gone,
        // so the choice is applied on dismiss.
        .sheet(isPresented: $showModeSheet, onDismiss: {
            if let choice = pendingStartChoice {
                pendingStartChoice = nil
                start(choice)
            } else if pendingTogether {
                pendingTogether = false
                showTogether = true
            }
        }) {
            startChoicesSheet
        }
        .toolbar {
            ToolbarItem(placement: .topBarTrailing) {
                if isReordering {
                    Button("Done") { isReordering = false }
                        .fontWeight(.semibold)
                } else {
                    HStack {
                        // Structural edits require ownership (edit_permission == "full").
                        if canEdit {
                            Menu {
                                Button(SlotDrillDownCopy.menuItem) { showAddExercise = true }
                                Button("New Group…") {
                                    supersetBuilderSelection = SupersetBuilderSelection()
                                    showSupersetBuilder = true
                                }
                            } label: {
                                Image(systemName: "plus")
                            }
                        }
                        Menu {
                            if canEdit {
                                Button("Edit Workout") { showEditWorkout = true }
                            }
                            Button("View History") { showHistory = true }
                            if detail?.isOwned(by: userSession.profile?.id) == true {
                                Button("Version History") { showVersions = true }
                            }
                            Button("Schedule") { showSchedule = true }
                            Button("Add to This Week") { showAddToQueue = true }
                            Button("Clone to Train") { cloneWorkout() }
                            // To a mutual follow, and never a workout that
                            // was itself sent to the user.
                            if let detail, WorkoutShareRules.canSend(detail) {
                                Button("Send to a Friend") { showSendToFriend = true }
                            }
                            if let reportContext {
                                ContentReportAction(context: reportContext)
                            }
                            if canEdit {
                                Button("Reorder Exercises") { isReordering = true }
                                Button("Prepend Rotator Cuff Warm-Up") { showPrependWarmupConfirm = true }
                                Divider()
                                if detail?.archivedAt != nil {
                                    Button("Restore Workout") { restoreWorkout() }
                                } else if detail?.workoutType == "personalized" {
                                    Button("Archive Workout") {
                                        archiveRequest = ArchiveRequest(id: currentWorkoutId, rootId: detailRootId, name: displayName)
                                    }
                                }
                                Button("Delete Workout", role: .destructive) { showDeleteConfirm = true }
                            }
                            if scheduledWorkout != nil {
                                Divider()
                                Button("Report an Issue") { showFlagSheet = true }
                            }
                        } label: {
                            Image(systemName: "ellipsis.circle")
                        }
                        .accessibilityIdentifier("workoutDetailMenu")
                    }
                }
            }
        }
    }

    private var startChoicesSheet: some View {
        NavigationStack {
            List {
                Section {
                    ForEach(startChoices, id: \.self) { choice in
                        Button(choice.title(defaultMode: sessionDefaultMode, lastUsed: lastUsedChoice)) {
                            pendingStartChoice = choice
                            showModeSheet = false
                        }
                    }
                    Button(Self.togetherTitle) {
                        pendingTogether = true
                        showModeSheet = false
                    }
                } footer: {
                    if hasUnfinishedWorkout { Text(Self.discardsUnfinishedMessage) }
                }
            }
            .navigationTitle("Start Workout")
            .bugReportToolbarItem()
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .topBarLeading) {
                    Button("Cancel") { showModeSheet = false }
                }
            }
        }
        .presentationDetents([.large])
    }

    /// The start choice that hosts a together session.
    static let togetherTitle = "Work Out Together"

    static let discardsUnfinishedMessage =
        "You have an unfinished workout. Starting this one discards it and the sets logged in it; to keep them, resume it from Home."

    private func start(_ choice: StartChoice) {
        guard let detail else { return }
        if hasUnfinishedWorkout {
            WorkoutDraftStore.shared.remove()
            hasUnfinishedWorkout = false
        }
        SessionModeMemory.record(choice, rootId: detail.rootId)
        switch choice {
        case .youLead: sessionLaunch = .single(detail, mode: "youLead")
        case .appLeads: sessionLaunch = .single(detail, mode: "appLeads")
        case .combine: showCombinePicker = true
        }
    }

    private func combine(with selected: Workout) {
        guard let detail else { return }
        Task {
            do {
                let selectedDetail: WorkoutDetail
                do {
                    selectedDetail = try await APIClient.shared.fetchWorkoutDetail(id: selected.id)
                } catch {
                    selectedDetail = try await APIClient.shared.fetchMarketplaceWorkoutDetail(id: selected.id)
                }
                await MainActor.run {
                    sessionLaunch = .combined(
                        [detail, selectedDetail],
                        scheduledWorkoutIDsByWorkoutID: scheduledWorkout.map { [detail.id: $0.id] } ?? [:]
                    )
                }
            } catch {
                await MainActor.run {
                    combineError = "The selected workout could not be loaded."
                }
            }
        }
    }

    @ViewBuilder
    private func exerciseList(_ detail: WorkoutDetail) -> some View {
        if detail.exercises.isEmpty && detail.supersets.isEmpty {
            if Self.showsNameInPage(at: dynamicTypeSize) {
                // Scrolls, so a long name can't squeeze the text below it.
                ScrollView {
                    VStack(spacing: 16) {
                        Self.nameHeader(detail.name)
                        noExercisesMessage
                    }
                    .padding()
                }
            } else {
                VStack(spacing: 16) {
                    Spacer()
                    noExercisesMessage
                    Spacer()
                }
                .padding()
            }
        } else {
            List {
                if Self.showsNameInPage(at: dynamicTypeSize) {
                    Section {
                        Self.nameHeader(detail.name)
                            .listRowInsets(EdgeInsets())
                            .listRowBackground(Color.clear)
                    }
                }
                if scheduledWorkout != nil {
                    scheduledSection
                }
                Section {
                    let modeLabel = Label(detail.defaultSessionMode == "appLeads" ? "App Leads" : "You Lead",
                                          systemImage: "figure.run")
                    let durations = HStack(spacing: 12) {
                        if detail.setupDuration > 0 {
                            Text("\(detail.setupDuration)s setup")
                                .foregroundStyle(.secondary)
                        }
                        Text("\(detail.defaultRestDuration)s rest")
                            .foregroundStyle(.secondary)
                    }
                    Group {
                        if Self.stacksRowParts(at: dynamicTypeSize) {
                            VStack(alignment: .leading, spacing: 4) {
                                modeLabel
                                durations
                            }
                        } else {
                            HStack {
                                modeLabel
                                Spacer()
                                durations
                            }
                        }
                    }
                    .font(.subheadline)
                    if let sportName = detail.sportName, !sportName.isEmpty {
                        Label(sportName, systemImage: "medal").font(.subheadline)
                    }
                    if let notes = detail.notes, !notes.isEmpty {
                        Text(notes).font(.subheadline).foregroundStyle(.secondary)
                    }
                    if let reason = detail.engineReason {
                        Label(reason, systemImage: "wand.and.stars")
                            .font(.subheadline)
                            .foregroundStyle(.secondary)
                    }
                } header: { Text("Details") }

                if !EngineSuggestion.showable(suggestions).isEmpty {
                    Section {
                        ForEach(EngineSuggestion.showable(suggestions)) { suggestion in
                            EngineSuggestionRow(suggestion: suggestion) {
                                Task { await load(id: detail.id) }
                            }
                        }
                    } header: {
                        Text("Suggestions")
                    } footer: {
                        Text("Accept to update this workout, edit the value to use your own, or tap × to keep it as it is.")
                    }
                }

                if AdaptiveOptIn.canToggle(detail, userID: userSession.profile?.id) {
                    Section {
                        Toggle(isOn: Binding(get: { detail.adaptiveEnabled }, set: { setAdaptive($0) })) {
                            Label("Adaptive Changes", systemImage: "wand.and.stars")
                        }
                        .font(.subheadline)
                        .disabled(isSavingAdaptive)
                    } footer: {
                        Text(detail.adaptiveEnabled
                             ? "The app may adjust this workout as you train. Every change is saved as a new version."
                             : "The app suggests changes for you to accept, and never changes this workout itself.")
                    }
                }

                ForEach(itemsBySection, id: \.0) { section, items in
                    Section {
                        // One ForEach over the mixed list so .onMove covers
                        // exercises and supersets alike.
                        ForEach(items) { item in
                            switch item {
                            case .exercise(let exercise):
                                standaloneExerciseRow(exercise)
                                    .deleteDisabled(true)
                            case .superset(let superset, let members):
                                supersetGroup(superset, exercises: members)
                                    .deleteDisabled(true)
                            }
                        }
                        .onMove { source, destination in
                            moveSectionItems(source: source, destination: destination,
                                             sectionId: section.id, items: items)
                        }
                    } header: {
                        VStack(alignment: .leading, spacing: 4) {
                            HStack(spacing: 6) {
                                Text(section.name)
                                SectionSessionModeChip(mode: section.sessionMode)
                            }
                            if section.isOptional {
                                optionalHint
                                    .textCase(nil)
                            }
                        }
                    }
                }

                // Last, so the exercises are on screen when the workout opens.
                MuscleDiagramSection(movements: movements)
            }
            .listStyle(.insetGrouped)
            .environment(\.editMode, isReordering ? .constant(.active) : .constant(.inactive))
            .task(id: Movement.workoutMovementIDs(detail.exercises)) {
                let ids = Movement.workoutMovementIDs(detail.exercises)
                movements = Movement.ordered(await MovementCache.shared.movements(ids: Set(ids)), by: ids)
            }
        }
    }

    /// The workout's name in the page, wrapping to as many lines as it needs.
    static func nameHeader(_ name: String) -> some View {
        Text(name)
            .font(.title2.bold())
            .fixedSize(horizontal: false, vertical: true)
            .frame(maxWidth: .infinity, alignment: .leading)
            .accessibilityAddTraits(.isHeader)
            .accessibilityIdentifier("workoutName")
    }

    @ViewBuilder
    private var noExercisesMessage: some View {
        Image(systemName: "plus.circle")
            .resizable().scaledToFit()
            .frame(width: 48, height: 48)
            .foregroundStyle(.secondary)
        Text("No exercises yet")
            .font(.title3.bold())
        Text("Tap + to add your first exercise.")
            .font(.subheadline).foregroundStyle(.secondary)
    }

    // Schedule context header — date, week/day, notes, and completion status. Only
    // shown when opened from Home / Schedule.
    @ViewBuilder
    private var scheduledSection: some View {
        if let sw = scheduledWorkout {
            Section("Scheduled") {
                HStack {
                    Image(systemName: "calendar")
                        .foregroundStyle(.secondary)
                        .frame(width: scheduledIconWidth)
                    Text(sw.formattedDate)
                        .font(.subheadline)
                }

                if let week = sw.weekNumber, let day = sw.dayInWeek {
                    HStack {
                        Image(systemName: "list.number")
                            .foregroundStyle(.secondary)
                            .frame(width: scheduledIconWidth)
                        Text("Week \(week), Day \(day)")
                            .font(.subheadline)
                    }
                }

                if let notes = sw.notes, !notes.isEmpty {
                    Text(notes)
                        .font(.subheadline)
                        .foregroundStyle(.secondary)
                }

                if let log = completionLog {
                    Button { selectedLog = log } label: {
                        HStack(spacing: 10) {
                            Image(systemName: "checkmark.circle.fill")
                                .foregroundStyle(Color.Theme.success)
                                .font(.title3)
                            VStack(alignment: .leading, spacing: 2) {
                                Text("Completed")
                                    .font(.subheadline.weight(.semibold))
                                    .foregroundStyle(.primary)
                                Text(formatDuration(log.durationSeconds) + " · \(log.setCount) sets")
                                    .font(.caption)
                                    .foregroundStyle(.secondary)
                            }
                            Spacer()
                            Image(systemName: "chevron.right")
                                .font(.caption)
                                .foregroundStyle(.tertiary)
                        }
                    }
                }
            }
        }
    }

    private func formatDuration(_ seconds: Int) -> String {
        let h = seconds / 3600
        let m = (seconds % 3600) / 60
        let s = seconds % 60
        if h > 0 { return String(format: "%dh %02dm", h, m) }
        if m > 0 { return String(format: "%dm %02ds", m, s) }
        return "\(s)s"
    }

    // A standalone (non-superset) exercise row with context menu support.
    @ViewBuilder
    private func standaloneExerciseRow(_ exercise: WorkoutExercise) -> some View {
        let defaultRest = detail?.defaultRestDuration ?? 60

        VStack(spacing: 0) {
            Button {
                exerciseToEdit = exercise
            } label: {
                HStack(spacing: 8) {
                    exerciseRow(exercise)
                        .frame(maxWidth: .infinity, alignment: .leading)
                }
                .padding(.vertical, 2)
            }
            .buttonStyle(.plain)
            .contextMenu(menuItems: {
                if canEdit {
                    Button { exerciseToEdit = exercise } label: {
                        Label("Edit", systemImage: "pencil")
                    }
                    Button {
                        presentSupersetBuilder(preselecting: exercise)
                    } label: {
                        Label("New Group…", systemImage: "rectangle.stack.badge.plus")
                    }
                    let supersets = supersets(inSameSectionAs: exercise)
                        .filter { WorkoutGroupAuthoring.canJoin($0, exercise: exercise) }
                    if !supersets.isEmpty {
                        Menu("Add to Group") {
                            ForEach(supersets) { superset in
                                Button(superset.displayName) {
                                    assign(exercise, toSupersetId: superset.id)
                                }
                            }
                        }
                    }
                }
            })

            exerciseVideoLink(exercise)
                .frame(maxWidth: .infinity, alignment: .leading)

            if exercise.isOptional {
                optionalHint
                    .frame(maxWidth: .infinity, alignment: .leading)
            }

            // Rest timer chip shown below the exercise row.
            Button {
                if canEdit {
                    restEditTarget = .exercise(exercise, defaultRest: defaultRest)
                }
            } label: {
                Self.restTimerChipView(
                    seconds: exercise.restDuration ?? defaultRest,
                    label: exercise.restDuration != nil ? nil : "default"
                )
                .frame(maxWidth: .infinity)
                .padding(.vertical, 4)
            }
            .buttonStyle(.plain)
            .disabled(!canEdit)
        }
        .swipeActions(edge: .trailing) {
            if canEdit {
                Button(role: .destructive) { deleteExercise(exercise) } label: {
                    Label("Delete", systemImage: "trash")
                }
            }
        }
    }

    private func resolvedSectionId(for exercise: WorkoutExercise) -> String? {
        WorkoutSection.selectedID(
            in: detail?.sections ?? [],
            sectionId: exercise.sectionId,
            legacyName: exercise.section
        )
    }

    private func supersets(inSameSectionAs exercise: WorkoutExercise) -> [Superset] {
        guard let sectionId = resolvedSectionId(for: exercise) else { return [] }
        return SupersetContextActions.sameSectionSupersets(
            sectionId: sectionId,
            supersets: detail?.supersets ?? [],
            sections: detail?.sections ?? []
        )
    }

    private func presentSupersetBuilder(preselecting exercise: WorkoutExercise) {
        guard let sectionId = resolvedSectionId(for: exercise) else { return }
        supersetBuilderSelection = SupersetBuilderSelection(
            exerciseId: exercise.id,
            sectionId: sectionId
        )
        showSupersetBuilder = true
    }

    private func saveAssignment(_ exercise: WorkoutExercise, toSupersetId supersetId: String?) async throws {
        let updated = try await APIClient.shared.assignExerciseToSuperset(
            workoutId: currentWorkoutId,
            exercise: exercise,
            supersetId: supersetId
        )
        await MainActor.run {
            if let index = detail?.exercises.firstIndex(where: { $0.id == updated.id }),
               let current = detail?.exercises[index] {
                detail?.exercises[index] = current.assigningSuperset(from: updated)
            }
        }
    }

    private func assign(_ exercise: WorkoutExercise, toSupersetId supersetId: String?) {
        Task {
            do {
                try await saveAssignment(exercise, toSupersetId: supersetId)
            } catch {
                await MainActor.run {
                    supersetActionError = supersetId == nil
                        ? "Failed to remove from group. Please try again."
                        : "Failed to add to group. Please try again."
                }
            }
        }
    }

    /// Takes the height its text needs, so at accessibility sizes the chip wraps
    /// where the list row squeezed it to "60s rest (def…".
    static func restTimerChipView(seconds: Int, label: String? = nil) -> some View {
        PillBadge(text: "\(seconds)s rest" + (label.map { " (\($0))" } ?? ""), color: .secondary, systemImage: "timer")
            .lineLimit(nil)
            .fixedSize(horizontal: false, vertical: true)
    }

    private var afterRoundLabel: some View {
        Text("after round")
            .font(.caption2)
            .foregroundStyle(.secondary)
    }

    @ViewBuilder
    private func supersetGroup(_ superset: Superset, exercises: [WorkoutExercise]) -> some View {
        VStack(alignment: .leading, spacing: 0) {

            // ── Header ──────────────────────────────────────────────────────
            // At accessibility sizes the capsules drop below the name, and the
            // + and trash buttons take a line of their own below both: beside
            // them the name is squeezed into a column too narrow for a long
            // word, which then hyphenates ("Super-" / "set").
            // At standard sizes the buttons keep their width and the title
            // takes the rest, stacking its capsules under the name when they
            // don't fit beside it, so nothing runs under the buttons.
            Group {
                if Self.stacksRowParts(at: dynamicTypeSize) {
                    VStack(alignment: .leading, spacing: 6) {
                        supersetHeaderTitle(superset)
                            .frame(maxWidth: .infinity, alignment: .leading)
                        if canEdit {
                            HStack {
                                Spacer()
                                supersetHeaderButtons(superset)
                            }
                        }
                    }
                } else {
                    HStack {
                        supersetHeaderTitle(superset)
                            .layoutPriority(1)
                        Spacer(minLength: 8)
                        if canEdit {
                            supersetHeaderButtons(superset)
                                .fixedSize()
                        }
                    }
                }
            }
            .padding(.horizontal, 12)
            .padding(.vertical, 8)
            .background(Color.Theme.accent.opacity(0.10))

            if superset.groupKind != .choice && superset.sideOrder == .perSide {
                Text(SupersetSideOrder.perSide.title)
                    .font(.caption)
                    .foregroundStyle(.secondary)
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .padding(.horizontal, 12)
                    .padding(.bottom, 8)
                    .background(Color.Theme.accent.opacity(0.10))
                    .accessibilityIdentifier("groupSideOrderLabel")
            }

            // ── Exercise members ─────────────────────────────────────────────
            if exercises.isEmpty {
                Text("No exercises — tap + to add")
                    .font(.caption)
                    .foregroundStyle(.tertiary)
                    .padding(.horizontal, 12)
                    .padding(.vertical, 10)
            } else {
                if superset.setupSec > 0 {
                    // The setup countdown before the first exercise (display only — edit via header).
                    Self.restTimerChipView(seconds: superset.setupSec, label: "setup")
                        .frame(maxWidth: .infinity)
                        .padding(.vertical, 4)
                        .padding(.horizontal, 12)
                        .accessibilityIdentifier("groupSetupChip")
                }
                ForEach(Array(exercises.enumerated()), id: \.element.id) { index, exercise in
                    if index > 0 {
                        // Rest timer between exercises within the superset (display only — edit via header).
                        Self.restTimerChipView(seconds: superset.restBetweenExercisesSec)
                            .frame(maxWidth: .infinity)
                            .padding(.vertical, 4)
                            .padding(.horizontal, 12)
                    }
                    // The whole group is one List row, and List gives a row a
                    // single context menu and swipe action — the first member's.
                    // A Menu per member keeps long-press on the member
                    // that was pressed; tap still edits via primaryAction.
                    if canEdit {
                        Menu {
                            Button { exerciseToEdit = exercise } label: {
                                Label("Edit", systemImage: "pencil")
                            }
                            Button {
                                assign(exercise, toSupersetId: nil)
                            } label: {
                                Label(WorkoutGroupAuthoring.removeFromGroupTitle, systemImage: "rectangle.stack.badge.minus")
                            }
                            Button(role: .destructive) {
                                deleteExercise(exercise)
                            } label: {
                                Label("Delete", systemImage: "trash")
                            }
                        } label: {
                            // A Menu holds its label to one line, which cut a
                            // long member name to "Bench Pres…" at accessibility
                            // sizes; let it wrap like a standalone row.
                            supersetMemberLabel(exercise)
                                .lineLimit(nil)
                                .fixedSize(horizontal: false, vertical: true)
                        } primaryAction: {
                            exerciseToEdit = exercise
                        }
                        .menuStyle(.button)
                        .buttonStyle(.plain)
                    } else {
                        supersetMemberLabel(exercise)
                    }

                    exerciseVideoLink(exercise)
                        .frame(maxWidth: .infinity, alignment: .leading)
                        .padding(.horizontal, 12)
                        .padding(.bottom, 4)

                    if exercise.isOptional && superset.groupKind != .choice {
                        optionalHint
                            .frame(maxWidth: .infinity, alignment: .leading)
                            .padding(.horizontal, 12)
                            .padding(.bottom, 4)
                    }
                }
            }

            // ── Rest after round (display only — edit via header) ────────────
            // Side by side the chip was squeezed to "0s r…" at accessibility
            // sizes, so "after round" drops below it when both can't
            // fit at full width.
            ViewThatFits(in: .horizontal) {
                HStack(spacing: 4) {
                    Self.restTimerChipView(seconds: superset.restAfterRoundSec)
                        .fixedSize()
                    afterRoundLabel
                        .fixedSize()
                }
                VStack(spacing: 2) {
                    Self.restTimerChipView(seconds: superset.restAfterRoundSec)
                    afterRoundLabel
                }
            }
            .frame(maxWidth: .infinity)
            .padding(.vertical, 6)
            .padding(.horizontal, 12)

            // ── Optional affordance ──────────────────────────────────────────
            if superset.isOptional {
                optionalHint
                .padding(.horizontal, 12)
                .padding(.vertical, 6)
            }
        }
        .background(Color.Theme.accent.opacity(0.04))
        .clipShape(RoundedRectangle(cornerRadius: 10))
        .overlay {
            RoundedRectangle(cornerRadius: 10)
                .strokeBorder(Color.Theme.accent.opacity(0.25), lineWidth: 1)
        }
        .listRowInsets(EdgeInsets(top: 6, leading: 16, bottom: 6, trailing: 16))
        .listRowSeparator(.hidden)
    }

    private func supersetHeaderTitle(_ superset: Superset) -> some View {
        Button {
            if canEdit { supersetToEdit = superset }
        } label: {
            if Self.stacksRowParts(at: dynamicTypeSize) {
                VStack(alignment: .leading, spacing: 4) {
                    supersetHeaderName(superset)
                    supersetHeaderCapsules(superset)
                }
            } else {
                // The name and capsules share a line only when both fit at
                // full width; otherwise the capsules move under the name, the
                // way an exercise row's do, rather than squeezing it.
                ViewThatFits(in: .horizontal) {
                    HStack {
                        supersetHeaderName(superset)
                            .fixedSize()
                        supersetHeaderCapsules(superset)
                    }
                    VStack(alignment: .leading, spacing: 4) {
                        supersetHeaderName(superset)
                        ViewThatFits(in: .horizontal) {
                            HStack { supersetHeaderCapsules(superset) }
                            VStack(alignment: .leading, spacing: 4) { supersetHeaderCapsules(superset) }
                        }
                    }
                }
            }
        }
        .buttonStyle(.plain)
        .disabled(!canEdit)
    }

    @ViewBuilder
    private func supersetHeaderButtons(_ superset: Superset) -> some View {
        let joinable = SupersetContextActions.joinableExercises(
            for: superset, exercises: detail?.exercises ?? [], sections: detail?.sections ?? [])
        let plus = Image(systemName: "plus")
            .font(.caption.bold())
            .foregroundStyle(Color.Theme.accent)
        // The "+" adds a new exercise, or brings in one already in the
        // workout; with none to bring in, it goes straight to the add sheet.
        Group {
            if joinable.isEmpty {
                Button { supersetToAddExercise = superset } label: { plus }
            } else {
                Menu {
                    Button { supersetToAddExercise = superset } label: {
                        Label(SupersetContextActions.newExerciseItem, systemImage: "plus")
                    }
                    Section(SupersetContextActions.existingHeader) {
                        ForEach(joinable) { exercise in
                            Button(exercise.displayName) {
                                assign(exercise, toSupersetId: superset.id)
                            }
                        }
                    }
                } label: { plus }
            }
        }
        .buttonStyle(.plain)
        .accessibilityLabel("Add exercise to group")
        .accessibilityIdentifier("supersetAddExerciseButton")
        Button(role: .destructive) {
            deleteSuperset(superset)
        } label: {
            Image(systemName: "trash")
                .font(.caption)
                .foregroundStyle(Color.Theme.danger)
        }
        .buttonStyle(.plain)
        .padding(.leading, 10)
    }

    private func supersetHeaderName(_ superset: Superset) -> some View {
        HStack(alignment: .firstTextBaseline) {
            Image(systemName: superset.groupKind == .choice ? "checklist" : "arrow.triangle.2.circlepath")
                .font(.caption.bold())
                .foregroundStyle(Color.Theme.accent)
            // Wraps onto more lines rather than truncating beside the capsules.
            Text(superset.displayName)
                .font(.caption.bold())
                .foregroundStyle(Color.Theme.accent)
                .lineLimit(nil)
                .multilineTextAlignment(.leading)
                .fixedSize(horizontal: false, vertical: true)
        }
    }

    @ViewBuilder
    private func supersetHeaderCapsules(_ superset: Superset) -> some View {
        if superset.rounds > 1 {
            PillBadge(text: "\(superset.rounds) rounds", color: Color.Theme.accent)
                .fixedSize()
        }
        if superset.isOptional {
            PillBadge(text: "Optional", color: .secondary)
                .fixedSize()
        }
    }

    private func supersetMemberLabel(_ exercise: WorkoutExercise) -> some View {
        HStack(spacing: 10) {
            // Accent bar — visually ties this row to the superset.
            RoundedRectangle(cornerRadius: 2)
                .fill(Color.Theme.accent)
                .frame(width: 3)
                .padding(.vertical, 2)
            exerciseRow(exercise)
        }
        .padding(.horizontal, 12)
        .padding(.vertical, 8)
        .frame(maxWidth: .infinity, alignment: .leading)
        .contentShape(Rectangle())
    }

    private var optionalHint: some View {
        HStack(spacing: 6) {
            Image(systemName: "clock")
                .font(.caption)
            Text("Skip if short on time")
                .font(.caption)
        }
        .foregroundStyle(.secondary)
    }

    /// The shared list row, with the exercise's alternatives, targets and slot
    /// choices below it: the set table needs the row's full width, and a target
    /// is a number to act on, not the row's secondary text.
    private func exerciseRow(_ exercise: WorkoutExercise) -> some View {
        VStack(alignment: .leading, spacing: 3) {
            ListRow(exercise.displayName) {
                exercisePicture(exercise)
            } badges: {
                lateralityIcon(exercise.laterality)
                PillBadge(text: exercise.exerciseTypeLabel, color: Color.Theme.accent)
            }
            if let alternativesTag = exercise.alternativesTag {
                PillBadge(text: alternativesTag, color: .secondary)
                    .fixedSize(horizontal: false, vertical: true)
            }
            if let perSets = exercise.sets, !perSets.isEmpty {
                SuggestedSetsView(sets: perSets, compact: true)
            } else if !exercise.summaryLine.isEmpty {
                Text(exercise.summaryLine).font(Theme.TypeScale.number)
            }
            if exercise.isSlot {
                movementSlotSummary(exercise)
            }
        }
    }

    /// The exercise's photo, else its icon or figure.
    @ViewBuilder
    private func exercisePicture(_ exercise: WorkoutExercise) -> some View {
        if exercise.hasPhoto,
           let url = URL(string: AuthKit.config.apiBaseURL + "/workout-exercises/\(exercise.id)/photo") {
            AuthenticatedAsyncImage(url: url) { image in
                image.resizable().scaledToFill()
            } placeholder: {
                ExerciseIconView(exercise: exercise)
            }
            .frame(width: AvatarSize.listRow.points, height: AvatarSize.listRow.points)
            .clipShape(RoundedRectangle(cornerRadius: Theme.Radius.small))
        } else {
            ExerciseIconView(exercise: exercise)
        }
    }

    /// The same icon the Sides button shows when editing the exercise, read-only.
    private func lateralityIcon(_ laterality: Laterality) -> some View {
        Image(laterality.iconName)
            .resizable()
            .scaledToFit()
            .frame(width: 20, height: 20)
            .foregroundStyle(Color.Theme.accent)
            .accessibilityLabel(laterality.accessibilityLabel)
            .accessibilityIdentifier("exerciseRowLaterality")
    }

    /// A slot's per-equipment loads and how many exercises it hides.
    @ViewBuilder
    private func movementSlotSummary(_ exercise: WorkoutExercise) -> some View {
        if let loads = MovementSlotDisplay.loadsSummary(exercise.sets ?? []) {
            Label(loads, systemImage: "scalemass")
                .font(Theme.TypeScale.number)
        }
        if let hidden = exercise.excludedExerciseIds, !hidden.isEmpty {
            Label(exercise.isFamilySlot ? FamilySlotCopy.hidden(hidden.count)
                  : "\(hidden.count) exercise\(hidden.count == 1 ? "" : "s") hidden", systemImage: "eye.slash")
                .font(.caption)
                .foregroundStyle(.secondary)
        }
    }

    /// The video / "Search on YouTube" link for an exercise. Rendered as a
    /// sibling of the row's edit button (not inside exerciseRow) so the link is
    /// tappable on its own — otherwise the enclosing tap-to-edit button swallows
    /// the tap and just opens the exercise editor (a past bug).
    @ViewBuilder
    private func exerciseVideoLink(_ exercise: WorkoutExercise) -> some View {
        if let videoURL = exercise.videoURL, !videoURL.isEmpty, let url = URL(string: videoURL) {
            Link(destination: url) {
                Label("Watch Video", systemImage: "play.circle")
                    .font(.caption)
                    .foregroundStyle(Color.Theme.accent)
            }
        } else if let url = exercise.youtubeSearchURL {
            Link(destination: url) {
                Label("Search on YouTube", systemImage: "play.rectangle")
                    .font(.caption)
                    .foregroundStyle(Color.Theme.accent)
            }
        }
    }

    /// Reorder a section's rows, where a row is either a standalone exercise or
    /// a whole superset.
    ///
    /// The reorder endpoint assigns sort_order = position for exactly the ids it
    /// receives, so — as with `reorderSupersetMembers` — we send the *entire*
    /// workout's order rather than one section's. Sending a slice would collide
    /// its sort_orders with the sections we left alone.
    private func moveSectionItems(source: IndexSet, destination: Int,
                                  sectionId: String, items: [SectionItem]) {
        var reordered = items
        reordered.move(fromOffsets: source, toOffset: destination)

        // Flatten every section back to a flat exercise order, substituting the
        // section the user just rearranged. Superset members stay contiguous
        // and in their own order, which is what keeps the group together.
        let flatten: ([SectionItem]) -> [WorkoutExercise] = { list in
            list.flatMap { item -> [WorkoutExercise] in
                switch item {
                case .exercise(let e): return [e]
                case .superset(_, let members): return members
                }
            }
        }
        let globally: [WorkoutExercise] = itemsBySection.flatMap { section, sectionItems in
            flatten(section.id == sectionId ? reordered : sectionItems)
        }

        // Optimistic update: reassign sort_order in local state so the list
        // re-renders immediately without waiting for the network round-trip.
        for (newOrder, exercise) in globally.enumerated() {
            if let i = detail?.exercises.firstIndex(where: { $0.id == exercise.id }) {
                detail?.exercises[i].sortOrder = newOrder
            }
        }

        let ids = globally.map(\.id)
        Task {
            let updated = try? await APIClient.shared.reorderExercises(
                workoutId: currentWorkoutId, exerciseIds: ids)
            // Sync server-assigned sort_orders back if the call succeeded.
            if let updated {
                await MainActor.run {
                    for serverExercise in updated {
                        if let i = detail?.exercises.firstIndex(where: { $0.id == serverExercise.id }) {
                            detail?.exercises[i].sortOrder = serverExercise.sortOrder
                        }
                    }
                }
            }
        }
    }

    /// Persist a new order for a superset's members. The reorder endpoint assigns
    /// sort_order = position for exactly the ids it receives, so we send the full
    /// workout order (members dropped back into the slots they occupy) rather than
    /// just the members — otherwise their sort_orders would collide with the other
    /// exercises and move the whole group.
    private func reorderSupersetMembers(_ superset: Superset, newOrder: [WorkoutExercise]) {
        guard let all = detail?.exercises else { return }
        let sectionOrder = Dictionary(uniqueKeysWithValues:
            WorkoutSection.ordered(detail?.sections ?? []).enumerated().map { ($0.element.id, $0.offset) })
        var globally = all.sorted {
            let si = $0.sectionId.flatMap { sectionOrder[$0] } ?? Int.max
            let sj = $1.sectionId.flatMap { sectionOrder[$0] } ?? Int.max
            if si != sj { return si < sj }
            return $0.sortOrder < $1.sortOrder
        }
        let memberIds = Set(newOrder.map(\.id))
        let positions = globally.indices.filter { memberIds.contains(globally[$0].id) }
        guard positions.count == newOrder.count else { return }
        for (k, pos) in positions.enumerated() {
            globally[pos] = newOrder[k]
        }

        // Optimistic update: reassign sort_order locally so the list re-renders
        // immediately without waiting for the network round-trip.
        for (order, ex) in globally.enumerated() {
            if let i = detail?.exercises.firstIndex(where: { $0.id == ex.id }) {
                detail?.exercises[i].sortOrder = order
            }
        }

        let ids = globally.map(\.id)
        Task {
            let updated = try? await APIClient.shared.reorderExercises(
                workoutId: currentWorkoutId, exerciseIds: ids)
            if let updated {
                await MainActor.run {
                    for serverExercise in updated {
                        if let i = detail?.exercises.firstIndex(where: { $0.id == serverExercise.id }) {
                            detail?.exercises[i].sortOrder = serverExercise.sortOrder
                        }
                    }
                }
            }
        }
    }

    /// The exercise goes at once, and comes back where it was if the API
    /// doesn't delete it.
    private func deleteExercise(_ exercise: WorkoutExercise) {
        let workoutId = currentWorkoutId
        guard var remaining = detail?.exercises,
              let removal = WorkoutExerciseRemoval(of: exercise.id, from: &remaining) else { return }
        detail?.exercises = remaining
        Task {
            do {
                try await APIClient.shared.deleteWorkoutExercise(workoutId: workoutId, exerciseId: exercise.id)
            } catch {
                // Another version's exercises have ids of their own.
                if detail?.id == workoutId, var exercises = detail?.exercises {
                    removal.undo(in: &exercises)
                    detail?.exercises = exercises
                }
                if await loadedReplacement(of: workoutId, after: error) { return }
                removeExerciseError = error
            }
        }
    }

    private func deleteSuperset(_ superset: Superset) {
        let workoutId = currentWorkoutId
        guard removingGroupIDs.insert(superset.id).inserted else { return }
        Task {
            defer { removingGroupIDs.remove(superset.id) }
            do {
                try await APIClient.shared.deleteSuperset(workoutId: workoutId, supersetId: superset.id)
                await load()
            } catch {
                if await loadedReplacement(of: workoutId, after: error) { return }
                removeGroupError = error
            }
        }
    }

    /// Whether `error` is a delete refused because a newer version replaced
    /// the workout; if so the newest is loaded, with the notice saying so.
    private func loadedReplacement(of workoutId: String, after error: Error) async -> Bool {
        guard let latest = await APIClient.shared.replacedWorkoutVersion(of: workoutId, after: error) else { return false }
        workoutReplaced(latest)
        reloadReplacedVersion()
        return true
    }

    private func cloneWorkout() {
        isCloning = true
        Task {
            do {
                _ = try await APIClient.shared.cloneWorkout(id: currentWorkoutId)
                await MainActor.run { cloneSuccess = true }
            } catch APIError.conflict(let msg) {
                await MainActor.run { cloneError = msg }
            } catch {
                await MainActor.run { cloneError = "Failed to clone. Please try again." }
            }
            await MainActor.run { isCloning = false }
        }
    }

    private func setAdaptive(_ enabled: Bool) {
        guard let detail else { return }
        WorkoutStartTip.used()
        if AdaptiveOptIn.requiresConfirmation(detail, enabling: enabled) {
            showAdaptiveConfirm = true
        } else {
            saveAdaptive(enabled, confirmDivergence: false)
        }
    }

    private func saveAdaptive(_ enabled: Bool, confirmDivergence: Bool) {
        let previousId = currentWorkoutId
        isSavingAdaptive = true
        Task {
            do {
                let updated = try await APIClient.shared.setWorkoutAdaptive(
                    id: previousId, enabled: enabled, confirmDivergence: confirmDivergence)
                await MainActor.run {
                    detail = updated
                    adaptiveCopyCreated = updated.id != previousId
                }
            } catch APIError.conflict(let msg) {
                await MainActor.run { adaptiveError = msg }
            } catch {
                await MainActor.run { adaptiveError = "Could not change adaptive settings. Please try again." }
            }
            await MainActor.run { isSavingAdaptive = false }
        }
    }

    private func prependWarmup() {
        Task {
            do {
                let updated = try await APIClient.shared.prependRotatorCuffWarmup(workoutId: currentWorkoutId)
                await MainActor.run {
                    detail?.exercises = updated.exercises
                    detail?.supersets = updated.supersets
                }
            } catch {
                await MainActor.run { prependWarmupError = "Could not add warm-up. Please try again." }
            }
        }
    }

    /// An edit sheet hit a version that was replaced while it was open (the
    /// engine writes versions the screen isn't told about). Load the newest
    /// once the sheet has gone, so the notice isn't lost to its dismissal.
    private func workoutReplaced(_ latest: String) {
        replacedVersionID = latest
    }

    /// A section deleted with its exercises leaves this screen's exercise
    /// list out of date; fetch what is left once Edit Workout has closed.
    private func editWorkoutDismissed() {
        let reloadExercises = sectionContentsDeleted && replacedVersionID == nil
        sectionContentsDeleted = false
        reloadReplacedVersion()
        if reloadExercises { Task { await load() } }
    }

    private func reloadReplacedVersion() {
        guard let latest = replacedVersionID else { return }
        replacedVersionID = nil
        showVersionReplaced = true
        Task { await load(id: latest) }
    }

    /// Logging a session can move the workout to a new version (the adaptive
    /// engine), so follow the lineage rather than reloading the pre-session id,
    /// which would show the old prescription and refuse every edit with 409.
    private func reloadAfterSession() async {
        let latest = await WorkoutVersionResolver.latestOrSame(currentWorkoutId) {
            try await APIClient.shared.fetchLatestWorkoutVersionID(workoutId: $0)
        }
        await load(id: latest)
    }

    /// Brings an archived workout back to the library.
    private func restoreWorkout() {
        Task {
            do {
                _ = try await APIClient.shared.unarchiveWorkout(id: currentWorkoutId)
                detail?.archivedAt = nil
            } catch {
                restoreError = error
            }
        }
    }

    /// The tip on Start Workout, which names Adaptive Changes when its switch is
    /// on this screen; nil when the tip may not show now.
    private var startTip: WorkoutStartTip? {
        guard startTipVisit, let detail,
              !ScreenTips.workoutStandsDown(rootID: detailRootId, userID: guideUserID,
                                            opensToStart: autoStart != nil, isReordering: isReordering) else { return nil }
        return WorkoutStartTip(showsAdaptiveChanges: AdaptiveOptIn.canToggle(detail, userID: userSession.profile?.id))
    }

    /// A sheet, dialog, alert or session of this screen's own is up.
    private var isPresenting: Bool {
        let sheets: [Bool] = [showAddExercise, showSupersetBuilder, supersetToAddExercise != nil, exerciseToEdit != nil,
                              showSchedule, selectedLog != nil, showAddToQueue, showSendToFriend, showCombinePicker,
                              showEditWorkout, restEditTarget != nil, supersetToEdit != nil, showFlagSheet, showModeSheet]
        let sessions: [Bool] = [sessionLaunch != nil, showTogether]
        let dialogs: [Bool] = [showModeSelection, showDeleteConfirm, showPrependWarmupConfirm, showAdaptiveConfirm,
                               archiveRequest != nil]
        let alerts: [Bool] = [restoreError != nil, removeExerciseError != nil, removeGroupError != nil,
                              cloneSuccess, showVersionReplaced, cloneError != nil,
                              supersetActionError != nil, combineError != nil, prependWarmupError != nil,
                              adaptiveCopyCreated, adaptiveError != nil, flagSuccess]
        return (sheets + sessions + dialogs + alerts).contains(true)
    }

    /// The user whose first workout guide may be on this workout.
    private var guideUserID: UUID? {
        FirstWorkoutTour.runs() ? userSession.profile?.id : nil
    }

    /// On this week: the guide's last step, which sends the user back to
    /// Home, where the tour card names this workout.
    private func guidePutOnThisWeek() {
        guard let guideUserID, FirstWorkoutGuide.putOnThisWeek(rootID: detailRootId, for: guideUserID) else { return }
        navigation?.selectedTab = .home
    }

    private func load(id: String? = nil) async {
        isLoading = true
        let fetchId = id ?? currentWorkoutId
        if let sw = scheduledWorkout {
            // Scheduled context: also look for a completion log on the same calendar day.
            async let detailFetch = APIClient.shared.fetchWorkoutDetail(id: fetchId)
            async let logsFetch   = APIClient.shared.fetchWorkoutLogs()
            detail = try? await detailFetch
            let logs = (try? await logsFetch) ?? []
            completionLog = sw.completionLog(in: logs)
        } else if SocialUITestStub.isEnabled {
            detail = WorkoutShareUITestStub.shared.detail(id: fetchId)
        } else if OnboardingUITestStub.isEnabled {
            detail = OnboardingUITestStub.shared.workoutDetail(id: fetchId)
        } else {
            detail = try? await APIClient.shared.fetchWorkoutDetail(id: fetchId)
        }
        if let detail, !detail.adaptiveEnabled {
            suggestions = (try? await APIClient.shared.engineSuggestions(workoutId: detail.id)) ?? []
        } else {
            suggestions = []
        }
        isLoading = false
    }
}

// MARK: - Rest Timer Edit Sheet

private struct RestTimerEditSheet: View {
    let target: RestTimerEditTarget
    let workoutId: String
    var onWorkoutReplaced: (String) -> Void
    var onSaved: (WorkoutExercise?) -> Void

    @Environment(\.dismiss) private var dismiss
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize
    @State private var durationText: String
    @State private var isSubmitting = false
    @State private var errorMessage: String?

    init(target: RestTimerEditTarget, workoutId: String, onWorkoutReplaced: @escaping (String) -> Void,
         onSaved: @escaping (WorkoutExercise?) -> Void) {
        self.target = target
        self.workoutId = workoutId
        self.onWorkoutReplaced = onWorkoutReplaced
        self.onSaved = onSaved
        _durationText = State(initialValue: String(target.currentSeconds))
    }

    var body: some View {
        NavigationStack {
            Form {
                Section {
                    TextField("Seconds", text: $durationText)
                        .keyboardType(.numberPad)
                } header: {
                    Text("Rest Duration (seconds)")
                } footer: {
                    switch target {
                    case .exercise(let e, let def):
                        if e.restDuration == nil {
                            Text("Currently using workout default (\(def)s). Enter a value to override.")
                        } else {
                            Text("Enter 0 to use the workout default (\(def)s).")
                        }
                    }
                }
                if let errorMessage {
                    Section { Text(errorMessage).foregroundStyle(Color.Theme.danger) }
                }
            }
            .navigationTitle("Exercise Rest")
            .bugReportToolbarItem()
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .topBarLeading) {
                    Button("Cancel") { dismiss() }
                }
                ToolbarItem(placement: .topBarTrailing) {
                    if isSubmitting {
                        ProgressView()
                    } else {
                        Button("Save") { save() }
                            .disabled(Int(durationText) == nil)
                    }
                }
            }
        }
        .presentationDetents(WorkoutDetailView.restSheetDetents(at: dynamicTypeSize))
    }

    private func save() {
        guard let seconds = Int(durationText), seconds >= 0 else { return }
        isSubmitting = true
        Task {
            do {
                switch target {
                case .exercise(let exercise, _):
                    let updated = try await APIClient.shared.updateWorkoutExercise(
                        workoutId: workoutId,
                        exerciseId: exercise.id,
                        movementId: exercise.movementId,
                        movementName: exercise.movementName,
                        exerciseName: exercise.exerciseName,
                        exerciseType: exercise.exerciseType,
                        section: exercise.section,
                        sectionId: exercise.sectionId,
                        suggestedSets: exercise.suggestedSets,
                        suggestedReps: exercise.suggestedReps,
                        resistanceType: exercise.resistanceType,
                        weightType: exercise.weightType,
                        laterality: exercise.laterality,
                        suggestedDuration: exercise.suggestedDuration,
                        suggestedDistance: exercise.suggestedDistance,
                        distanceUnit: exercise.distanceUnit,
                        restDuration: seconds > 0 ? seconds : nil,
                        interSideRestSec: exercise.interSideRestSec,
                        notes: exercise.notes,
                        supersetId: exercise.supersetId,
                        videoURL: exercise.videoURL,
                        isOptional: exercise.isOptional
                    )
                    await MainActor.run { onSaved(updated); dismiss() }
                }
            } catch {
                if let latest = await APIClient.shared.replacedWorkoutVersion(of: workoutId, after: error) {
                    await MainActor.run { onWorkoutReplaced(latest); dismiss() }
                    return
                }
                await MainActor.run {
                    errorMessage = "Failed to update. Please try again."
                    isSubmitting = false
                }
            }
        }
    }
}

private struct SupersetSettingsSheet: View {
    let superset: Superset
    let workoutId: String
    let sections: [WorkoutSection]
    var onReorder: ([WorkoutExercise]) -> Void
    var onRemoveMember: (WorkoutExercise) async throws -> Void
    var onWorkoutReplaced: (String) -> Void
    var onSaved: (Superset) -> Void

    @Environment(\.dismiss) private var dismiss
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize
    @State private var name: String
    @State private var sectionId: String
    @State private var rounds: Int
    @State private var groupKind: SupersetGroupKind
    @State private var isOptional: Bool
    @State private var restBetweenText: String
    @State private var restAfterText: String
    @State private var setupText: String
    @State private var sideOrder: SupersetSideOrder
    @State private var orderedMembers: [WorkoutExercise]
    @State private var isSubmitting = false
    @State private var errorMessage: String?

    init(superset: Superset, workoutId: String, sections: [WorkoutSection],
         members: [WorkoutExercise],
         onReorder: @escaping ([WorkoutExercise]) -> Void,
         onRemoveMember: @escaping (WorkoutExercise) async throws -> Void,
         onWorkoutReplaced: @escaping (String) -> Void,
         onSaved: @escaping (Superset) -> Void) {
        self.superset = superset
        self.workoutId = workoutId
        self.sections = WorkoutSection.ordered(sections)
        self.onReorder = onReorder
        self.onRemoveMember = onRemoveMember
        self.onWorkoutReplaced = onWorkoutReplaced
        self.onSaved = onSaved
        _name = State(initialValue: superset.name)
        _sectionId = State(initialValue: WorkoutSection.selectedID(
            in: sections, sectionId: superset.sectionId, legacyName: superset.section) ?? "")
        _rounds = State(initialValue: max(1, superset.rounds))
        _groupKind = State(initialValue: superset.groupKind)
        _isOptional = State(initialValue: superset.isOptional)
        _restBetweenText = State(initialValue: String(superset.restBetweenExercisesSec))
        _restAfterText = State(initialValue: String(superset.restAfterRoundSec))
        _setupText = State(initialValue: String(superset.setupSec))
        _sideOrder = State(initialValue: superset.sideOrder)
        _orderedMembers = State(initialValue: members)
    }

    private var isValid: Bool {
        Int(restBetweenText) != nil && Int(restAfterText) != nil &&
            Superset.isValidSetupSec(Int(setupText)) &&
            WorkoutGroupAuthoring.canCreate(
                kind: groupKind,
                selectedCount: orderedMembers.count,
                containsOptionalExercise: orderedMembers.contains(where: \.isOptional)
            )
    }

    var body: some View {
        NavigationStack {
            Form {
                Section("Name") {
                    TextField(groupKind.defaultName, text: $name)
                }
                Section("Kind") {
                    Picker("Kind", selection: $groupKind) {
                        Text("Superset").tag(SupersetGroupKind.superset)
                        Text("Choose one").tag(SupersetGroupKind.choice)
                    }
                    .pickerStyle(.segmented)
                }
                Section("Section") {
                    Picker("Section", selection: $sectionId) {
                        ForEach(sections) { section in
                            Text(section.name).tag(section.id)
                        }
                    }
                }
                if groupKind == .superset {
                    Section("Rounds") {
                        Stepper("\(rounds) round\(rounds == 1 ? "" : "s")", value: $rounds, in: 1...99)
                    }
                }
                Section {
                    Toggle("Optional", isOn: $isOptional)
                } footer: {
                    Text("Skip if short on time.")
                }
                Section("Rest (seconds)") {
                    restRow("Between exercises", text: $restBetweenText)
                    restRow("After round", text: $restAfterText)
                }
                Section {
                    restRow("Setup time", text: $setupText)
                } footer: {
                    Text(Superset.setupFooter)
                }
                if GroupSideOrder.offersSideOrder(kind: groupKind, members: orderedMembers) {
                    Section {
                        Picker("Side order", selection: $sideOrder) {
                            ForEach(SupersetSideOrder.allCases, id: \.self) { order in
                                Text(order.title).tag(order)
                            }
                        }
                        .pickerStyle(.inline)
                        .labelsHidden()
                        .accessibilityIdentifier("groupSideOrderPicker")
                    } header: {
                        Text("Side order")
                    } footer: {
                        Text("For exercises done one side at a time. The rest after round runs between the sides.")
                    }
                }
                if orderedMembers.count > 1 {
                    Section {
                        ForEach(orderedMembers) { ex in
                            Text(ex.displayName)
                                .deleteDisabled(!canRemoveMember)
                        }
                        .onMove(perform: moveMember)
                        .onDelete(perform: removeMembers)
                    } header: {
                        HStack {
                            Text("Exercises")
                            Spacer()
                            EditButton().textCase(nil)
                        }
                    } footer: {
                        Text(WorkoutGroupAuthoring.membersFooter(
                            savedKind: superset.groupKind, editedKind: groupKind, memberCount: orderedMembers.count))
                    }
                }
                if let errorMessage {
                    Section { Text(errorMessage).foregroundStyle(Color.Theme.danger) }
                }
                if groupKind == .choice && orderedMembers.contains(where: \.isOptional) {
                    Section {
                        Text("Clear Optional on each exercise before changing this group to Choose one.")
                            .foregroundStyle(Color.Theme.danger)
                    }
                }
            }
            .navigationTitle("Group Settings")
            .bugReportToolbarItem()
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .topBarLeading) {
                    Button("Cancel") { dismiss() }
                }
                ToolbarItem(placement: .topBarTrailing) {
                    if isSubmitting {
                        ProgressView()
                    } else {
                        Button("Save") { save() }
                            .disabled(!isValid)
                    }
                }
            }
        }
    }

    /// A label and its seconds field. At accessibility sizes a 60-point field
    /// clips the digits, so the field takes its own full-width line.
    @ViewBuilder
    private func restRow(_ label: String, text: Binding<String>) -> some View {
        if WorkoutDetailView.stacksRowParts(at: dynamicTypeSize) {
            VStack(alignment: .leading, spacing: 4) {
                Text(label)
                TextField("0", text: text)
                    .keyboardType(.numberPad)
            }
        } else {
            HStack {
                Text(label)
                Spacer()
                TextField("0", text: text)
                    .keyboardType(.numberPad)
                    .multilineTextAlignment(.trailing)
                    .frame(width: 60)
            }
        }
    }

    private func moveMember(from source: IndexSet, to destination: Int) {
        orderedMembers.move(fromOffsets: source, toOffset: destination)
        onReorder(orderedMembers)
    }

    private var canRemoveMember: Bool {
        WorkoutGroupAuthoring.canRemoveMember(
            savedKind: superset.groupKind, editedKind: groupKind, memberCount: orderedMembers.count)
    }

    private func removeMembers(at offsets: IndexSet) {
        guard canRemoveMember else { return }
        let before = orderedMembers
        let removed = offsets.map { orderedMembers[$0] }
        orderedMembers.remove(atOffsets: offsets)
        errorMessage = nil
        Task {
            var removedIds: Set<String> = []
            do {
                for exercise in removed {
                    try await onRemoveMember(exercise)
                    removedIds.insert(exercise.id)
                }
            } catch {
                if let latest = await APIClient.shared.replacedWorkoutVersion(of: workoutId, after: error) {
                    await MainActor.run { onWorkoutReplaced(latest); dismiss() }
                    return
                }
                await MainActor.run {
                    orderedMembers = before.filter { !removedIds.contains($0.id) }
                    errorMessage = "Failed to remove from group. Please try again."
                }
            }
        }
    }

    private func save() {
        guard let restBetween = Int(restBetweenText), restBetween >= 0,
              let restAfter = Int(restAfterText), restAfter >= 0,
              let setup = Int(setupText), Superset.isValidSetupSec(setup) else { return }
        let selectedSection = sections.first { $0.id == sectionId }
        isSubmitting = true
        Task {
            do {
                let updated = try await APIClient.shared.updateSuperset(
                    workoutId: workoutId,
                    supersetId: superset.id,
                    name: name,
                    section: selectedSection?.name ?? superset.section,
                    sectionId: sectionId,
                    groupKind: groupKind,
                    rounds: groupKind == .choice ? 1 : rounds,
                    isOptional: isOptional,
                    restBetweenExercisesSec: restBetween,
                    restAfterRoundSec: restAfter,
                    setupSec: setup,
                    sideOrder: GroupSideOrder.savedSideOrder(sideOrder, kind: groupKind)
                )
                await MainActor.run { onSaved(updated); dismiss() }
            } catch {
                if let latest = await APIClient.shared.replacedWorkoutVersion(of: workoutId, after: error) {
                    await MainActor.run { onWorkoutReplaced(latest); dismiss() }
                    return
                }
                await MainActor.run {
                    errorMessage = "Failed to save. Please try again."
                    isSubmitting = false
                }
            }
        }
    }
}

// MARK: - Flag Workout Sheet

private struct FlagWorkoutSheet: View {
    let scheduledWorkout: ScheduledWorkout
    var onFlagged: (ScheduledWorkout) -> Void

    @Environment(\.dismiss) private var dismiss
    @State private var selectedReason: String
    @State private var noteText: String
    @State private var isSubmitting = false
    @State private var errorMessage: String?

    init(scheduledWorkout: ScheduledWorkout, onFlagged: @escaping (ScheduledWorkout) -> Void) {
        self.scheduledWorkout = scheduledWorkout
        self.onFlagged = onFlagged
        _selectedReason = State(initialValue: scheduledWorkout.flagReason ?? "wrong_sets_reps")
        _noteText = State(initialValue: scheduledWorkout.flagNote ?? "")
    }

    private let reasons: [(label: String, value: String)] = [
        ("Wrong sets/reps", "wrong_sets_reps"),
        ("Wrong exercise", "wrong_exercise"),
        ("Missing info", "missing_info"),
        ("Other", "other"),
    ]

    var body: some View {
        NavigationStack {
            Form {
                Section("Issue Type") {
                    Picker("Reason", selection: $selectedReason) {
                        ForEach(reasons, id: \.value) { reason in
                            Text(reason.label).tag(reason.value)
                        }
                    }
                    .pickerStyle(.inline)
                    .labelsHidden()
                }
                Section {
                    TextField("Add a note (optional)", text: $noteText, axis: .vertical)
                        .lineLimit(3...)
                } header: {
                    Text("Note")
                }
                if let msg = errorMessage {
                    Section {
                        Text(msg).foregroundStyle(Color.Theme.danger).font(.subheadline)
                    }
                }
            }
            .navigationTitle("Report an Issue")
            .bugReportToolbarItem()
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) {
                    Button("Cancel") { dismiss() }
                }
                ToolbarItem(placement: .confirmationAction) {
                    if isSubmitting {
                        ProgressView()
                    } else {
                        Button("Submit") { Task { await submit() } }
                    }
                }
            }
        }
    }

    private func submit() async {
        isSubmitting = true
        errorMessage = nil
        let trimmed = noteText.trimmingCharacters(in: .whitespacesAndNewlines)
        let note: String? = trimmed.isEmpty ? nil : trimmed
        do {
            let updated = try await APIClient.shared.flagScheduledWorkout(
                id: scheduledWorkout.id,
                date: scheduledWorkout.date,
                notes: scheduledWorkout.notes,
                flagReason: selectedReason,
                flagNote: note
            )
            await MainActor.run { onFlagged(updated); dismiss() }
        } catch {
            await MainActor.run {
                errorMessage = "Could not submit report. Please try again."
                isSubmitting = false
            }
        }
    }
}

/// Reusable "Suggested" per-set prescription block (Set / Reps / Tempo / RIR),
/// shared by the edit (WorkoutDetailView), You-Lead (WorkoutModeView), and
/// App-Leads (AppLeadsModeView) views so the prescription renders identically and
/// changes in one place. Warm-up sets are tinted orange.
struct SuggestedSetsView: View {
    let sets: [WorkoutExerciseSet]
    /// Compact = just the table (no "Suggested" label / card chrome), for contexts
    /// already inside a card (the plan/edit exercise row). Default shows the full block.
    var compact: Bool = false

    @Environment(\.dynamicTypeSize) private var dynamicTypeSize

    /// The columns are as wide as their values. At accessibility sizes they
    /// don't fit a phone, so each set becomes one wrapping line instead, as it
    /// does at a standard size when a long value makes the table too wide.
    static func usesColumns(at size: DynamicTypeSize) -> Bool {
        !size.isAccessibilitySize
    }

    /// One set as a single line, e.g. "Set 1 · Reps 8–10 · Tempo 3010 · RIR 2 · 135 lb".
    /// Values the set doesn't have are left out.
    static func line(for set: WorkoutExerciseSet, primaryHeader: String) -> String {
        var parts = ["Set \(set.setIndex)"]
        if set.prescriptionLabel != "—" { parts.append("\(primaryHeader) \(set.prescriptionLabel)") }
        if let tempo = set.tempo, !tempo.isEmpty { parts.append("Tempo \(tempo)") }
        if set.rirLabel != "—" { parts.append("RIR \(set.rirLabel)") }
        if let load = set.targetWeightLabel { parts.append(load) }
        if let hint = set.weightHint, !hint.isEmpty { parts.append(hint) }
        return parts.joined(separator: " · ")
    }

    // Header reads "Time" only when the working sets are timed (a timed warmup
    // ahead of rep-based working sets shouldn't relabel the rep cells).
    private var primaryHeader: String {
        let representative = sets.first(where: { $0.setType != "warmup" }) ?? sets.first
        return (representative?.isTimeBased ?? false) ? "Time" : "Reps"
    }

    @ViewBuilder
    private var table: some View {
        VStack(alignment: .leading, spacing: 4) {
            if !compact {
                Label("Suggested", systemImage: "sparkles")
                    .font(Theme.TypeScale.supporting.bold())
                    .foregroundStyle(.secondary)
            }

            if Self.usesColumns(at: dynamicTypeSize) {
                ViewThatFits(in: .horizontal) {
                    columns
                    lines
                }
            } else {
                lines
            }
        }
    }

    private var lines: some View {
        VStack(alignment: .leading, spacing: 4) {
            ForEach(sets) { set in
                Text(Self.line(for: set, primaryHeader: primaryHeader))
                    .font(Theme.TypeScale.number)
                    .foregroundStyle(set.setType == "warmup" ? Color.Theme.warning : Color.primary)
                    .fixedSize(horizontal: false, vertical: true)
            }
        }
    }

    private var columns: some View {
        Grid(alignment: .leading, horizontalSpacing: 12, verticalSpacing: 4) {
            GridRow {
                Text("Set")
                Text(primaryHeader)
                Text("Tempo")
                Text("RIR")
            }
            .font(Theme.TypeScale.supporting.bold())
            .foregroundStyle(.secondary)

            ForEach(sets) { set in
                GridRow {
                    Text("\(set.setIndex)")
                    Text(set.prescriptionLabel)
                    Text(set.tempo ?? "—")
                    Text(set.rirLabel)
                    HStack(spacing: 6) {
                        if let load = set.targetWeightLabel { Text(load) }
                        if let hint = set.weightHint, !hint.isEmpty { Text(hint) }
                    }
                }
                .font(Theme.TypeScale.number)
                .foregroundStyle(set.setType == "warmup" ? Color.Theme.warning : Color.primary)
            }
        }
    }

    var body: some View {
        if compact {
            table.padding(.top, 2)
        } else {
            table
                .padding(8)
                .frame(maxWidth: .infinity, alignment: .leading)
                .background(Color(.tertiarySystemFill))
                .clipShape(RoundedRectangle(cornerRadius: 8))
        }
    }
}
