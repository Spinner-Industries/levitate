import SwiftUI
import AuthKit
import UIKit

// MARK: - Main View

struct WorkoutModeView: View {
    /// The toolbar holds Cancel and the bug button, the elapsed timer and four trailing controls; past the
    /// default size the trailing group covers the timer. Like system bar
    /// buttons, they stay at this size and offer the large content viewer instead.
    static let toolbarTypeSizeLimit: DynamicTypeSize = .large

    let workout: Workout
    var sections: [WorkoutSection] = [.freeFormMain]
    let initialExercises: [WorkoutExercise]
    var initialSupersets: [Superset] = []
    var scheduledWorkoutID: String? = nil
    var scheduledWorkoutIDsByWorkoutID: [String: String] = [:]
    /// A saved session to pick up where it was.
    var resuming: WorkoutDraft? = nil

    var onFinished: () -> Void

    @Environment(\.dismiss) private var dismiss
    // Global weight-unit preference (set in Settings); logs use this rather than
    // a per-screen picker.
    @AppStorage("weightUnit") private var weightUnit = "lb"

    @State private var sessionExercises: [WorkoutExercise] = []
    @State private var sessionSections: [WorkoutSection] = []
    @State private var sourceWorkoutIDs: [String] = []
    @State private var knownPersistedExerciseIDs: Set<String> = []
    @State private var correctionBaseline = WorkoutExerciseCorrectionBaseline()
    @State private var logs: [String: [LoggedSet]] = [:]
    @State private var inputState: [String: ExerciseInput] = [:]
    @State private var exerciseNotes: [String: String] = [:]
    @State private var recentSetsMap: [String: [SetLog]] = [:]
    @State private var recordsMap: [String: ExerciseRecords] = [:]
    @State private var recordTracker = PersonalRecordTracker()
    @State private var personalBestAwardLimiter = PersonalBestAwardLimiter()
    @State private var activePersonalBest: PersonalRecordEvent?
    /// The set logged last; drives its check's bounce and the set haptic.
    @State private var latestLoggedSetID: UUID?
    @Environment(\.accessibilityReduceMotion) private var reduceMotion
    /// The session's history preload, held so an exercise added while it's
    /// still in flight can wait for recent sets before seeding its inputs.
    @State private var recentSetsLoad: Task<Void, Never>?
    @State private var elapsedSeconds: Int = 0
    /// When the session began, for the saved draft.
    @State private var startedAt = Date()
    @State private var gymId: String? = UserDefaults.standard.string(forKey: "lastGymId")
	@State private var gymInventory: GymInventory?
	@State private var selectedGymName: String?
	@State private var catalogExercises: [String: Exercise] = [:]
    @State private var showGymPicker = false
    @State private var sessionNotes: String = ""
    @State private var showNotes = false
    @State private var showCancelConfirm = false
    @State private var showFinishConfirm = false
    /// The whole-session effort rating from the finish sheet; nil when skipped.
    @State private var sessionRPE: Int?
    /// The optional pre-session check-in; its answers stay nil when skipped.
    @AppStorage(ReadinessCheckIn.enabledKey) private var readinessCheckInEnabled = true
    @State private var readiness = ReadinessCheckIn()
    @State private var showReadinessCheckIn = false
    @State private var finishRequested = false
    @State private var isSaving = false
    @State private var showCompletion = false
    @State private var savedLog: WorkoutLog?
    /// Successful per-workout saves retained across retries after a partial
    /// failure, by `WorkoutLogGroup.savedLogKey`; kept in the draft too, so a
    /// retry after Resume skips them as well.
    @State private var savedLogsByWorkoutID: [String: WorkoutLog] = [:]
    /// Each log's client id by `WorkoutLogGroup.savedLogKey`, kept across
    /// retries so a save that committed before timing out is not stored twice.
    @State private var clientLogIDsByWorkoutID: [String: String] = [:]
    @State private var showAddExercise = false
    @State private var showAddWorkout = false
    @State private var workoutAdditionError: String?
    @State private var saveError: String?

    // "Keep these exercises?" prompt shown after the log saves
    @State private var pendingNewExercises: [WorkoutExercise] = []
    @State private var showKeepExercisesPrompt = false
    @State private var newWorkoutName: String = ""
    @State private var isKeepingExercises = false
    @State private var keepExercisesError: String?
    /// Survives a failed attempt so a retry adds to the workout we already
    /// created rather than creating a second one.
    @State private var createdFreeFormWorkoutID: String?
    /// Exercises already accepted by the server, so a retry after a partial
    /// failure resumes rather than adding the earlier ones a second time.
    @State private var keptExerciseIDs: Set<String> = []
    @State private var backgroundedAt: Date?
    @State private var sessionInjuries: [Injury] = []
    @State private var painLogExercise: WorkoutExercise? = nil
    @State private var flaggingExercise: WorkoutExercise? = nil
    /// The family slot "Add equipment version…" was tapped on.
    @State private var addVersionSlot: WorkoutExercise? = nil
    /// A tier 1–2 slot whose Change picker is open.
    @State private var slotToChange: WorkoutExercise? = nil
    /// Per slot, the suggestions Shuffle has shown this round.
    @State private var shuffleShown: [String: [String]] = [:]
    @State private var shufflingSlotID: String? = nil
    @State private var slotNotice: String? = nil
    @State private var showPainLoggedToast = false
    @State private var selectedMovements: [String: String] = [:]  // exerciseID -> chosen movement name
    @State private var alternativeSides: [String: Laterality] = [:]  // exerciseID -> sides set on its linked alternative

    // Superset state
    @State private var sessionSupersets: [Superset] = []
    @State private var skippedSupersets: Set<String> = []
    @State private var selectedChoiceExerciseIDs: [String: String] = [:]
    @State private var skippedExerciseIDs: Set<String> = []
    @State private var skippedSectionIDs: Set<String> = []
    /// Cards the user expanded or collapsed by hand, keyed by "card-<exerciseID>";
    /// they win over the default of expanding only the current row.
    @State private var manualExpansionOverrides: [String: Bool] = [:]
    /// Exercises whose Details disclosure is open, for the rest of the session.
    @State private var expandedDetails: Set<String> = []
    /// The row picked in the side-by-side layout's exercise column; nil follows the current row.
    @State private var sideBySideRowID: String?
    /// The section running in App Leads from its header's play button.
    @State private var playingSection: WorkoutSection?
    /// The first row of the next section with sets to log, scrolled to once
    /// the section's App Leads run closes.
    @State private var rowAfterSectionPlay: String?
    /// Set when the screen disappeared under a section's App Leads run, so
    /// coming back keeps the Live Activity rather than starting another.
    @State private var hiddenBySectionPlay = false
    /// The startup work has run. The task re-runs when the screen comes back
    /// from under a section's App Leads run; only the clock restarts then.
    @State private var sessionStarted = false
    /// The Guided section whose "Guided section" card is showing.
    @State private var guidedCard: WorkoutSection?
    @State private var guidedCountdown = 3
    /// Guided sections whose card was shown, at most once each per session.
    @State private var offeredGuidedSectionIDs: Set<String> = []

    // Rest timer
    @State private var isResting = false
    @State private var restTimeRemaining = 0
    @State private var restTotalSeconds = 0
    @State private var restTask: Task<Void, Never>? = nil
    @State private var editingRestExercise: WorkoutExercise? = nil
    /// A superset rest being edited for this session.
    @State private var editingGroupRest: GroupRestEdit? = nil
    /// −15 s / +15 s taps, kept for the rest of the session.
    @State private var restAdjustments = SessionRestAdjustments()
    /// The setup countdowns (by rest id) that have run this session.
    @State private var startedGroupSetups: Set<String> = []
    /// Sets whose left side a group run a side at a time logged and whose
    /// right side is still to come.
    @State private var awaitingRightSetIDs: Set<UUID> = []
    @AppStorage(RestNotifications.enabledKey) private var restNotificationsEnabled = true
    @ObservedObject private var restNotifications = RestNotifications.shared
    /// Counts rests that ran to their end on screen, for the success haptic.
    @State private var restsEnded = 0

    // Exercise countdown timer (single active timer at a time)
    @State private var activeTimerExerciseID: String? = nil
    @State private var timerSecondsRemaining = 0
    @State private var exerciseTimerTask: Task<Void, Never>? = nil
    @State private var exerciseTimerEndDate: Date? = nil
    /// The seconds the running countdown started from: the field's, or the target.
    @State private var exerciseTimerTarget: Int? = nil
    // Set instead of the end date when the exercise has no target: the timer counts up.
    @State private var exerciseTimerStartDate: Date? = nil
    @State private var timerSecondsCounted = 0
    /// The side the exercise timer is running for, on a unilateral exercise.
    @State private var activeTimerSide: TimedSide? = nil
    /// Sides already timed toward each unilateral exercise's next set.
    @State private var sideTimedSets: [String: SideTimedSet] = [:]

    // Rest timer per-exercise tracking
    @State private var restTimerEndDate: Date? = nil
    @State private var restingForExerciseID: String? = nil

    /// The logging field with the keyboard, so Done can put it away.
    @FocusState private var focusedInput: SetInputFocus?

    @Environment(\.scenePhase) private var scenePhase
    @Environment(\.horizontalSizeClass) private var horizontalSizeClass
    @Environment(\.verticalSizeClass) private var verticalSizeClass
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize

    private var isSideBySide: Bool {
        SessionLayout.isSideBySide(horizontal: horizontalSizeClass, vertical: verticalSizeClass,
                                   typeSize: dynamicTypeSize)
    }

    var body: some View {
        screenContent.diagnosticsScreen("WorkoutMode")
            .onAppear {
                if hiddenBySectionPlay {
                    hiddenBySectionPlay = false
                    WorkoutLiveActivity.shared.update(liveActivityState)
                } else {
                    WorkoutLiveActivity.shared.start(workoutName: workout.name, state: liveActivityState)
                }
            }
            // While a section runs in App Leads, it shows the Live Activity.
            .onChange(of: liveActivityState) { _, state in
                if playingSection == nil { WorkoutLiveActivity.shared.update(state) }
            }
            .onChange(of: showCompletion) { _, shown in if shown { WorkoutLiveActivity.shared.end() } }
            .onDisappear {
                // A section's App Leads run is still this session.
                if playingSection != nil { hiddenBySectionPlay = true } else { WorkoutLiveActivity.shared.end() }
            }
    }

    @ViewBuilder private var screenContent: some View {
        if showCompletion, let log = savedLog {
            WorkoutCompletionView(
                workoutName: workout.name,
                durationSeconds: log.durationSeconds,
                setCount: totalSetsLogged,
                work: sessionExercises.flatMap { MusclesWorked.work(for: $0, sets: logs[$0.id] ?? []) },
                badges: EarnedBadge.union(savedLogsByWorkoutID.sorted { $0.key < $1.key }.map(\.value)),
                summary: SessionSummary.make(
                    exercises: sessionExercises,
                    planned: sessionExercises.filter { knownPersistedExerciseIDs.contains($0.id) },
                    supersets: sessionSupersets, logs: logs, weightUnit: weightUnit),
                // A combined session has no single last run to compare with.
                workoutRootID: sourceWorkoutIDs.count > 1 ? nil : workout.rootId,
                savedLogIDs: Set(savedLogsByWorkoutID.values.map(\.id)),
                records: recordTracker.recordExerciseNames
            ) {
                onFinished()
                dismiss()
            }
        } else {
            ZStack {
                NavigationStack { workoutContent }
                if let personalBest = activePersonalBest {
                    VStack {
                        PersonalBestBanner(event: personalBest) {
                            dismissPersonalBest(personalBest)
                        }
                        Spacer()
                    }
                    .transition(.move(edge: .top).combined(with: .opacity))
                }
                if let section = guidedCard {
                    VStack {
                        Spacer()
                        guidedSectionCard(section)
                    }
                    .transition(.move(edge: .bottom).combined(with: .opacity))
                }
                if showPainLoggedToast {
                    VStack {
                        Spacer()
                        Text("Pain logged")
                            .font(.subheadline.bold())
                            .padding(.horizontal, 20)
                            .padding(.vertical, 12)
                            .background(.ultraThinMaterial)
                            .clipShape(Capsule())
                            .padding(.bottom, 32)
                    }
                    .transition(.opacity)
                }
            }
            .animation(.easeInOut(duration: 0.25), value: showPainLoggedToast)
            .animation(.easeInOut(duration: 0.25), value: guidedCard?.id)
            // A Guided section the athlete has reached offers itself once.
            .task(id: guidedSectionDue) {
                guard let id = guidedSectionDue, let section = sessionSections.first(where: { $0.id == id }) else { return }
                offeredGuidedSectionIDs.insert(id)
                guidedCard = section
            }
            .task(id: guidedCard?.id) {
                guard guidedCard != nil else { return }
                guidedCountdown = 3
                while guidedCountdown > 0 {
                    try? await Task.sleep(for: .seconds(1))
                    guard !Task.isCancelled, guidedCard != nil else { return }
                    guidedCountdown -= 1
                }
                startGuidedSection()
            }
            .animation(Celebration.bannerAnimation(reduceMotion: reduceMotion), value: activePersonalBest?.id)
            .sensoryFeedback(.success, trigger: latestLoggedSetID)
            .sensoryFeedback(.impact(weight: .light), trigger: restTimeRemaining) { _, remaining in
                RestHaptics.ticks(remaining: remaining, isResting: isResting)
            }
            .sensoryFeedback(.success, trigger: restsEnded)
            // A section's App Leads run asks for itself; the list presenting
            // the reason under it would close the run.
            .restNotificationPermissionAlert(restNotifications, presents: playingSection == nil)
        }
    }

    private var workoutContent: some View {
        let currentRowID = currentExpansionRowID
        return ScrollViewReader { proxy in
        VStack(spacing: 0) {
            if isSideBySide {
                sideBySideContent(currentRowID: currentRowID)
            } else {
                List {
                    if orderedSections.isEmpty && workout.canAddRemoveExercises {
                        // Same copy as WorkoutDetailView's empty routine.
                        ContentUnavailableView(
                            "No exercises yet",
                            systemImage: "plus.circle",
                            description: Text("Tap + to add your first exercise.")
                        )
                        .listRowBackground(Color.clear)
                        .listRowSeparator(.hidden)
                        .padding(.top, 60)
                    }

                    ForEach(orderedSections, id: \.self) { section in
                        Section {
                            if skippedSectionIDs.contains(section.id) {
                                Text("Section skipped")
                                    .font(.subheadline)
                                    .foregroundStyle(.tertiary)
                                    .frame(maxWidth: .infinity, alignment: .center)
                                    .listRowSeparator(.hidden)
                            } else {
                                ForEach(sectionRows(for: section), id: \.rowID) { row in
                                    switch row {
                                    case .exerciseCard(let exercise):
                                        exerciseCard(for: exercise, currentRowID: currentRowID)
                                            .listRowBackground(Color.clear)
                                            .listRowSeparator(.hidden)
                                            .listRowInsets(EdgeInsets(top: 8, leading: 16, bottom: 8, trailing: 16))
                                    case .restPane(let duration, let restID):
                                        if !skippedExerciseIDs.contains(restID)
                                            && showsRestPane(restID: restID, currentRowID: currentRowID) {
                                            restPane(duration: duration, restID: restID)
                                                .listRowBackground(Color.clear)
                                                .listRowSeparator(.hidden)
                                                .listRowInsets(EdgeInsets(top: 0, leading: 16, bottom: 8, trailing: 16))
                                                .id("rest-\(restID)")
                                        }
                                    case .supersetGroup(let superset, let members):
                                        supersetGroupView(superset: superset, members: members, currentRowID: currentRowID)
                                            .listRowBackground(Color.clear)
                                            .listRowSeparator(.hidden)
                                            .listRowInsets(EdgeInsets(top: 8, leading: 16, bottom: 8, trailing: 16))
                                    }
                                }
                            }
                        } header: {
                            sectionHeader(section)
                        }
                    }

                    Color.clear.frame(height: 32)
                        .listRowBackground(Color.clear)
                        .listRowSeparator(.hidden)
                }
                .listStyle(.plain)
                .scrollContentBackground(.hidden)
                .scrollDismissesKeyboard(.interactively)
            }
        }
        .safeAreaInset(edge: .top, spacing: 0) {
            let planned = max(1, sessionExercises.reduce(0) {
                $0 + (ExerciseExpansion.plannedSetCount($1, superset: supersetGroup(for: $1)) ?? 0)
            })
            VStack(alignment: .leading, spacing: 4) {
                HStack {
                    Text("\(totalSetsLogged) of \(planned) sets").font(.subheadline.weight(.semibold))
                        .accessibilityIdentifier("sessionSetsProgress")
                    Spacer()
                    Text("^[\(sessionExercises.count) exercise](inflect: true)").font(.subheadline).foregroundStyle(.secondary)
                }
                ProgressView(value: Double(min(totalSetsLogged, planned)), total: Double(planned))
                    .tint(Color.Theme.accent)
            }
            .padding(.horizontal, 20)
            .padding(.vertical, 8)
            .background(.bar)
        }
        .background(Color(.systemGroupedBackground))
        .navigationTitle(workout.name)
        .bugReportToolbarItem()
        .navigationBarTitleDisplayMode(.inline)
        .toolbar {
            ToolbarItem(placement: .topBarLeading) {
                // Dialogs hang off their buttons, not the List: attached to the List,
                // "End workout?" never presented while a free-form session was still
                // empty, so Cancel did nothing.
                // An icon, not "Cancel": with the bug button beside it the text
                // pushed the trailing group over the timer.
                Button { showCancelConfirm = true } label: {
                    Image(systemName: "xmark")
                }
                .foregroundStyle(.secondary)
                .accessibilityLabel("Cancel")
                .dynamicTypeSize(...Self.toolbarTypeSizeLimit)
                .accessibilityShowsLargeContentViewer { Label("Cancel", systemImage: "xmark") }
                .confirmationDialog("End workout?", isPresented: $showCancelConfirm, titleVisibility: .visible) {
                    Button("End Without Saving", role: .destructive) {
                        WorkoutDraftStore.shared.remove()
                        dismiss()
                    }
                    Button("Cancel", role: .cancel) { }
                }
            }
            ToolbarItem(placement: .principal) {
                HStack(spacing: 4) {
                    Image(systemName: "clock")
                        .font(.caption)
                        .foregroundStyle(.secondary)
                    Text(formatTime(elapsedSeconds))
                        .font(.subheadline.monospacedDigit().weight(.semibold))
                        .accessibilityIdentifier("elapsedTime")
                }
                .fixedSize()
                .dynamicTypeSize(...Self.toolbarTypeSizeLimit)
                .accessibilityShowsLargeContentViewer()
            }
            ToolbarItem(placement: .topBarTrailing) {
                HStack {
                    Button { showGymPicker = true } label: {
                        Image(systemName: AppIcon.gym.systemImage)
                    }
                    .accessibilityShowsLargeContentViewer { Label("Gym", systemImage: AppIcon.gym.systemImage) }
                    Button { showNotes = true } label: {
                        Image(systemName: sessionNotes.isEmpty ? "note.text" : "note.text.badge.plus")
                    }
                    .accessibilityShowsLargeContentViewer { Label("Notes", systemImage: "note.text") }
                    Menu {
                        if workout.canAddRemoveExercises {
                            Button("Add Exercise") { showAddExercise = true }
                        }
                        Button("Add Workout") { presentWorkoutPicker() }
                    } label: {
                        Image(systemName: "plus")
                    }
                    .accessibilityShowsLargeContentViewer { Label("Add", systemImage: "plus") }
                    Button("Finish") { showFinishConfirm = true }
                        .fontWeight(.semibold)
                        .disabled(isSaving)
                        .accessibilityShowsLargeContentViewer()
                }
                .dynamicTypeSize(...Self.toolbarTypeSizeLimit)
            }
            ToolbarItemGroup(placement: .keyboard) {
                Spacer()
                Button("Done") { focusedInput = nil }
                    .fontWeight(.semibold)
                    .accessibilityIdentifier("keyboardDone")
            }
        }
        .alert("Save Failed", isPresented: Binding(get: { saveError != nil }, set: { if !$0 { saveError = nil } })) {
            Button("Try Again") { finish() }
            Button("Cancel", role: .cancel) { }
        } message: {
            Text(saveError ?? "")
        }
        .sheet(isPresented: $showFinishConfirm, onDismiss: finishIfRequested) {
            FinishWorkoutSheet(sessionRPE: $sessionRPE) { finishRequested = true }
        }
        .sheet(isPresented: $showReadinessCheckIn) {
            ReadinessCheckInSheet(checkIn: $readiness)
        }
        .sheet(isPresented: $showGymPicker) { GymPickerSheet(selectedGymId: $gymId) }
        .sheet(isPresented: $showNotes) { SessionNotesSheet(notes: $sessionNotes) }
        .sheet(isPresented: $showAddExercise) { exercisePickerSheet }
        .sheet(isPresented: $showAddWorkout) {
            CombinedWorkoutPickerSheet(excludedWorkoutIDs: Set(sourceWorkoutIDs)) { selected in
                addWorkout(selected)
            }
        }
        // onDismiss drives completion so swipe-to-dismiss behaves like "Not Now"
        // rather than stranding the user on the finished session.
        .sheet(isPresented: $showKeepExercisesPrompt, onDismiss: { showCompletion = true }) {
            keepExercisesSheet
        }
        .sheet(item: $slotToChange) { slot in
            SlotPickDrillDownView(slot: slot) { option in
                shuffleShown[slot.id] = nil
                chooseSlotOption(option, for: slot)
            }
        }
        .sheet(item: $addVersionSlot) { slot in
            if let source = FamilySlotVersions.sourceExerciseId(of: slot) {
                let names = FamilySlotVersions.sheetNames(of: slot)
                AddEquipmentVersionView(sourceExerciseId: source, exerciseName: names.exercise,
                                        movementName: names.movement) { outcome in
                    applyEquipmentVersion(outcome, toSlot: slot.id)
                }
            }
        }
        .alert(FamilySlotCopy.addVersionTitle, isPresented: Binding(get: { slotNotice != nil }, set: { if !$0 { slotNotice = nil } })) {
            Button("OK", role: .cancel) {}
        } message: { Text(slotNotice ?? "") }
        .sheet(item: $flaggingExercise) { exercise in
            if let catalogId = ExerciseFlagging.exerciseId(toFlag: exercise) {
                FlagCatalogItemSheet(itemName: exercise.displayName, categories: CatalogFlagCategory.allCases) { category, reason in
                    try await APIClient.shared.flagExercise(id: catalogId, category: category, reason: reason)
                }
            }
        }
        .sheet(item: $painLogExercise) { exercise in
            LogPainSheet(
                exercise: exercise,
                injuries: sessionInjuries,
                isPersistedExercise: knownPersistedExerciseIDs.contains(exercise.id),
                onLogged: showPainToast
            )
        }
        .sheet(item: $editingRestExercise) { exercise in
            RestDurationEditSheet(
                exercise: exercise,
                defaultRestDuration: workout.defaultRestDuration
            ) { newDuration in
                if let i = sessionExercises.firstIndex(where: { $0.id == exercise.id }) {
                    sessionExercises[i].restDuration = newDuration
                }
                restAdjustments.reset(exercise.id)
            }
        }
        .sheet(item: $editingGroupRest) { edit in
            GroupRestEditSheet(edit: edit) { seconds in
                for restID in SessionRest.groupRestIDs(editing: edit.restID, exercises: sessionExercises) {
                    restAdjustments.set(restID, to: seconds)
                }
            }
        }
        .alert("Could Not Add Workout", isPresented: Binding(get: { workoutAdditionError != nil }, set: { if !$0 { workoutAdditionError = nil } })) {
            Button("OK", role: .cancel) {}
        } message: { Text(workoutAdditionError ?? "") }
        .task {
            if !sessionStarted {
                sessionStarted = true
                startSession()
            }
            await runTimer()
        }
		.onChange(of: gymId) { _, _ in Task { await loadGymAvailability() } }
        // Not once the log is saved: the draft is gone by then, and a rest
        // still running out must not bring it back.
        .onChange(of: WorkoutDraftStore.encode(currentDraft)) { _, data in
            guard savedLog == nil, let data else { return }
            WorkoutDraftStore.shared.write(data)
        }
        .onAppear { UIApplication.shared.isIdleTimerDisabled = true }
        .onDisappear {
            guard playingSection == nil else { return }
            UIApplication.shared.isIdleTimerDisabled = false
            if isResting { restNotifications.cancel() }
        }
        .fullScreenCover(item: $playingSection, onDismiss: {
            WorkoutLiveActivity.shared.update(liveActivityState)
            sideBySideRowID = nil
            guard let row = rowAfterSectionPlay else { return }
            rowAfterSectionPlay = nil
            withAnimation { proxy.scrollTo(row, anchor: .top) }
        }) { section in
            let content = sectionPlayContent(section)
            AppLeadsModeView(
                workout: workout,
                sections: sessionSections,
                initialExercises: content.exercises,
                initialSupersets: content.supersets,
                scheduledWorkoutID: scheduledWorkoutID,
                embedded: AppLeadsEmbedding(
                    logs: logs, elapsedSeconds: elapsedSeconds, awaitingRightSetIDs: awaitingRightSetIDs,
                    onLogsChanged: { takeSectionPlayLogs(section, logs: $0, awaitingRight: $1) }
                ) { returned, awaitingRight, rest, runElapsed in
                    returnFromSectionPlay(section, logs: returned, awaitingRight: awaitingRight, rest: rest,
                                          elapsedSeconds: runElapsed)
                },
                onFinished: {}
            )
        }
        // Finishing the current row brings the next one up on the right.
        // A group first in line when the session opens waits on its Start;
        // one reached by finishing the row before it counts down.
        .onChange(of: currentRowID) { oldID, newID in
            sideBySideRowID = nil
            if GroupSetup.startsOnItsOwn(previousRowID: oldID) { startGroupSetupIfOwed(currentRowID: newID) }
        }
        // A group that came up during a rest counts down once the rest is over.
        .onChange(of: isResting) { _, resting in
            if !resting { startGroupSetupIfOwed(currentRowID: currentRowID) }
        }
        .onChange(of: restingForExerciseID) { _, newID in
            if let id = newID {
                withAnimation {
                    proxy.scrollTo("rest-\(id)", anchor: .bottom)
                }
            }
        }
        .onChange(of: focusedInput) { _, focus in
            guard let focus, let target = listRowToScroll(for: focus) else { return }
            // The list only shrinks for the keyboard once it has risen; scrolled
            // sooner, the card lands underneath it.
            Task {
                try? await Task.sleep(for: .milliseconds(350))
                guard focusedInput == focus else { return }
                withAnimation { proxy.scrollTo(target, anchor: .bottom) }
            }
        }
        .onChange(of: scenePhase) { _, phase in
            switch phase {
            case .background:
                backgroundedAt = Date()
            case .active:
                if let bg = backgroundedAt {
                    let elapsed = Int(Date().timeIntervalSince(bg))
                    if elapsed > 0 { elapsedSeconds += elapsed }
                    backgroundedAt = nil
                    // Resync exercise timer with wall clock after returning from background
                    if let startDate = exerciseTimerStartDate {
                        timerSecondsCounted = max(0, Int(Date().timeIntervalSince(startDate)))
                    }
                    if let endDate = exerciseTimerEndDate {
                        let remaining = max(0, Int(endDate.timeIntervalSinceNow))
                        timerSecondsRemaining = remaining
                        if remaining == 0, let id = activeTimerExerciseID,
                           let exercise = sessionExercises.first(where: { $0.id == id }),
                           let duration = exerciseTimerTarget {
                            autoLogTimerSet(for: exercise, fullDuration: duration)
                        }
                    }
                    // Resync rest timer with wall clock after returning from background
                    if let endDate = restTimerEndDate, isResting {
                        let remaining = max(0, Int(endDate.timeIntervalSinceNow))
                        restTimeRemaining = remaining
                        if remaining == 0 { finishRest() }
                    }
                }
            default:
                break
            }
        }
        }
    }

    /// The session's one-time setup: its exercises, history, a resumed
    /// draft and the readiness check-in.
    private func startSession() {
        let sectionOrder = Dictionary(uniqueKeysWithValues:
            WorkoutSection.ordered(sections).enumerated().map { ($0.element.id, $0.offset) })
        sessionSections = sections
        // A movement slot starts on the server's preselected exercise, and each
        // exercise on the sides the user last chose for it. A resumed session
        // already has its sides, except a slot's, which resolving it resets.
        sessionExercises = initialExercises.map {
            let resolved = $0.resolvingSlotSelection()
            return resuming == nil || $0.isSlot ? ExerciseSidesStore.shared.applied(to: resolved) : resolved
        }.sorted {
            let si = $0.sectionId.flatMap { sectionOrder[$0] } ?? Int.max
            let sj = $1.sectionId.flatMap { sectionOrder[$0] } ?? Int.max
            if si != sj { return si < sj }
            return $0.sortOrder < $1.sortOrder
        }
        sessionSupersets = initialSupersets
        knownPersistedExerciseIDs = Set(initialExercises.map(\.id))
        correctionBaseline.register(sessionExercises)
        sourceWorkoutIDs = []
        if !workout.id.isEmpty { sourceWorkoutIDs.append(workout.id) }
        for exercise in initialExercises where !exercise.workoutId.isEmpty
            && !sourceWorkoutIDs.contains(exercise.workoutId) {
            sourceWorkoutIDs.append(exercise.workoutId)
        }
        recentSetsLoad = Task {
            async let recent: Void = loadRecentSets()
            async let best: Void = loadRecords()
            _ = await (recent, best)
        }
        if let resuming { restore(resuming) }
        Task { sessionInjuries = (try? await APIClient.shared.listInjuries()) ?? [] }
        Task { await loadGymAvailability() }
        if resuming == nil, ReadinessCheckIn.shouldAsk(enabled: readinessCheckInEnabled) { showReadinessCheckIn = true }
    }

    /// The edit-workout add flow, adding to this session only: in
    /// the main section, after everything else.
    private var exercisePickerSheet: some View {
        SlotDrillDownView(session: SessionAdd(
            workoutId: workout.id,
            sectionId: sessionSections.first { $0.name.lowercased() == "main" }?.id,
            sortOrder: (sessionExercises.map(\.sortOrder).max() ?? 0) + 1
        )) { added in
            // A slot opens on its first option; Change and Shuffle work as on a planned one.
            let we = ExerciseSidesStore.shared.applied(to: added.resolvingSlotSelection())
            sessionExercises.append(we)
            // Seed it from history too, so an exercise added mid-session opens
            // on the weights/reps it was last logged at rather than blank.
            // Awaiting the session's one history fetch covers an exercise added
            // before it lands; once it has, this resumes immediately.
            let load = recentSetsLoad
            Task {
                await load?.value
                await MainActor.run { primeInput(for: we) }
            }
        }
    }

    private func presentWorkoutPicker() {
        guard sourceWorkoutIDs.count < 4 else {
            workoutAdditionError = "A combined session can include up to four workouts."
            return
        }
        showAddWorkout = true
    }

    private func addWorkout(_ selected: Workout) {
        switch WorkoutAdditionPolicy.decision(
            existingWorkoutIDs: sourceWorkoutIDs,
            candidateWorkoutID: selected.id
        ) {
        case .duplicate:
            workoutAdditionError = "That workout is already part of this session."
            return
        case .limitReached:
            workoutAdditionError = "A combined session can include up to four workouts."
            return
        case .allowed:
            break
        }

        Task {
            do {
                let added: WorkoutDetail
                do {
                    added = try await APIClient.shared.fetchWorkoutDetail(id: selected.id)
                } catch {
                    added = try await APIClient.shared.fetchMarketplaceWorkoutDetail(id: selected.id)
                }
                let current = WorkoutDetail(
                    id: workout.id,
                    name: workout.name,
                    workoutType: workout.workoutType,
                    defaultSessionMode: workout.defaultSessionMode,
                    defaultRestDuration: workout.defaultRestDuration,
                    editPermission: workout.editPermission,
                    notes: workout.notes,
                    sportId: workout.sportId,
                    sportName: workout.sportName,
                    setupDuration: workout.setupDuration,
                    exerciseCount: sessionExercises.count,
                    rootId: workout.rootId,
                    version: workout.version,
                    createdBy: nil, // only merged for its sections and exercises; ownership is never checked
                    sections: sessionSections,
                    exercises: sessionExercises,
                    supersets: sessionSupersets
                )
                let mergedSections = mergedWorkoutSections([current, added])
                let mergedExercises = mergeWorkouts([current, added])
                let addedIDs = Set(added.exercises.map(\.id))
                await MainActor.run {
                    sessionSections = mergedSections
                    // The sides chosen before, for what joins the session and
                    // for a slot, which resolving it resets.
                    sessionExercises = mergedExercises.map {
                        let resolved = $0.resolvingSlotSelection()
                        return $0.isSlot || addedIDs.contains($0.id)
                            ? ExerciseSidesStore.shared.applied(to: resolved) : resolved
                    }
                    sessionSupersets.append(contentsOf: added.supersets)
                    sourceWorkoutIDs.append(added.id)
                    knownPersistedExerciseIDs.formUnion(addedIDs)
                    correctionBaseline.register(sessionExercises.filter { addedIDs.contains($0.id) })
                }
                let load = recentSetsLoad
                await load?.value
                await MainActor.run {
                    for exercise in sessionExercises where addedIDs.contains(exercise.id) { primeInput(for: exercise) }
                }
            } catch {
                await MainActor.run {
                    workoutAdditionError = "The selected workout could not be loaded."
                }
            }
        }
    }

    // MARK: - Draft

    /// The session as saved after every change.
    private var currentDraft: WorkoutDraft {
        WorkoutDraft(
            workout: workout,
            sections: sessionSections,
            plannedExercises: sessionExercises.filter { knownPersistedExerciseIDs.contains($0.id) },
            supersets: sessionSupersets,
            scheduledWorkoutID: scheduledWorkoutID,
            scheduledWorkoutIDsByWorkoutID: scheduledWorkoutIDsByWorkoutID,
            mode: WorkoutDraft.youLead,
            startedAt: startedAt,
            readiness: readiness,
            addedExercises: sessionExercises.filter { !knownPersistedExerciseIDs.contains($0.id) },
            chosenExerciseIDs: WorkoutDraft.chosenExerciseIDs(in: sessionExercises),
            selectedChoices: selectedChoiceExerciseIDs,
            logs: logs,
            sessionNotes: sessionNotes,
            exerciseNotes: exerciseNotes,
            restAdjustments: restAdjustments,
            correctionBaseline: correctionBaseline,
            rest: isResting ? restTimerEndDate.map {
                WorkoutDraft.Rest(id: restingForExerciseID, endDate: $0, planned: restTotalSeconds, total: restTotalSeconds)
            } : nil,
            guidedSectionsOffered: offeredGuidedSectionIDs.isEmpty ? nil : offeredGuidedSectionIDs.sorted(),
            savedLogs: savedLogsByWorkoutID.isEmpty ? nil : savedLogsByWorkoutID,
            startedGroupSetups: startedGroupSetups.isEmpty ? nil : startedGroupSetups.sorted(),
            awaitingRightSetIDs: awaitingRightSetIDs.isEmpty ? nil : awaitingRightSetIDs.map(\.uuidString).sorted(),
            selectedMovements: selectedMovements.isEmpty ? nil : selectedMovements
        )
    }

    /// Picks up a saved session where it was: its sets, notes and
    /// picks, and the session clock and any running rest resynced from the
    /// stored dates.
    private func restore(_ draft: WorkoutDraft) {
        let now = Date()
        startedAt = draft.startedAt
        elapsedSeconds = draft.elapsedSeconds(now: now)
        readiness = draft.readiness
        sessionExercises += draft.restoredAddedExercises.map {
            $0.isSlot ? ExerciseSidesStore.shared.applied(to: $0.resolvingSlotSelection()) : $0
        }
        correctionBaseline = draft.correctionBaseline
        selectedChoiceExerciseIDs = draft.selectedChoices
        logs = draft.logs
        exerciseNotes = draft.exerciseNotes
        sessionNotes = draft.sessionNotes
        restAdjustments = draft.restAdjustments
        startedGroupSetups = Set(draft.startedGroupSetups ?? [])
        awaitingRightSetIDs = Set((draft.awaitingRightSetIDs ?? []).compactMap(UUID.init(uuidString:)))
        offeredGuidedSectionIDs = Set(draft.guidedSectionsOffered ?? [])
        savedLogsByWorkoutID = draft.savedLogs ?? [:]
        selectedMovements = draft.selectedMovements ?? [:]
        if let rest = draft.rest, let remaining = draft.remainingRest(now: now) {
            isResting = true
            restTimeRemaining = remaining
            restTotalSeconds = max(rest.total, remaining)
            restingForExerciseID = rest.id
            runRestCountdown(until: rest.endDate)
        }
    }

    // MARK: - Timer

    private var totalSetsLogged: Int {
        logs.values.reduce(0) { $0 + $1.count }
    }

    // MARK: - Sections

    private var sessionList: SessionList {
        SessionList(sections: sessionSections, exercises: sessionExercises, supersets: sessionSupersets,
                    defaultRest: workout.defaultRestDuration)
    }

    private var orderedSections: [WorkoutSection] { sessionList.shownSections }

    private typealias ListRow = SessionList.Row

    /// Where a focused field scrolls (`SetInputFocus.listRowToScroll`): its own card's
    /// row, or its group's row when it is the last card the group shows.
    private func listRowToScroll(for focus: SetInputFocus) -> String? {
        guard let exercise = sessionExercises.first(where: { $0.id == focus.exerciseID }) else { return nil }
        guard let superset = supersetGroup(for: exercise) else {
            return focus.listRowToScroll(supersetID: nil, shownMemberIDs: [])
        }
        let memberIDs = sessionExercises.filter { $0.supersetId == superset.id }
            .sorted { $0.sortOrder < $1.sortOrder }
            .map(\.id)
        let shownMemberIDs = superset.groupKind == .choice
            ? [selectedChoiceExerciseID(groupID: superset.id, selectedExerciseIDs: selectedChoiceExerciseIDs,
                                        memberIDs: memberIDs)].compactMap { $0 }
            : memberIDs
        return focus.listRowToScroll(supersetID: superset.id, shownMemberIDs: shownMemberIDs)
    }

    private func sectionRows(for section: WorkoutSection) -> [ListRow] {
        sessionList.rows(for: section)
    }

    // MARK: - Side by side

    private func isExerciseRow(_ row: ListRow) -> Bool {
        if case .restPane = row { return false }
        return true
    }

    /// The exercise rows of every section that isn't skipped, in display order.
    private var sideBySideRows: [ListRow] {
        orderedSections.filter { !skippedSectionIDs.contains($0.id) }
            .flatMap { sectionRows(for: $0) }
            .filter(isExerciseRow)
    }

    /// The exercises listed on the left; the active one's card, logged sets and
    /// rest pane on the right.
    private func sideBySideContent(currentRowID: String?) -> some View {
        let rows = sideBySideRows
        let activeRowID = SessionLayout.activeRowID(selected: sideBySideRowID, current: currentRowID,
                                                    rowIDs: rows.map(\.rowID))
        return HStack(spacing: 0) {
            exerciseColumn(activeRowID: activeRowID)
                .containerRelativeFrame(.horizontal) { width, _ in min(width * 0.36, 340) }
            Divider()
            ScrollView {
                VStack(spacing: 8) {
                    if let row = rows.first(where: { $0.rowID == activeRowID }) {
                        activeRowContent(row, activeRowID: activeRowID)
                    } else if workout.canAddRemoveExercises {
                        ContentUnavailableView(
                            "No exercises yet",
                            systemImage: "plus.circle",
                            description: Text("Tap + to add your first exercise.")
                        )
                        .padding(.top, 60)
                    }
                }
                .padding(16)
            }
            .scrollDismissesKeyboard(.interactively)
            .frame(maxWidth: .infinity)
        }
    }

    private func exerciseColumn(activeRowID: String?) -> some View {
        List {
            ForEach(orderedSections, id: \.self) { section in
                Section {
                    if skippedSectionIDs.contains(section.id) {
                        Text("Section skipped")
                            .font(.subheadline)
                            .foregroundStyle(.tertiary)
                    } else {
                        ForEach(sectionRows(for: section).filter(isExerciseRow), id: \.rowID) { row in
                            exerciseColumnRow(row, isActive: row.rowID == activeRowID)
                        }
                    }
                } header: {
                    sectionHeader(section)
                }
            }
        }
        .listStyle(.plain)
        .scrollContentBackground(.hidden)
    }

    private func exerciseColumnRow(_ row: ListRow, isActive: Bool) -> some View {
        let title: String
        let members: [ExerciseExpansion.Candidate.Member]
        switch row {
        case .exerciseCard(let exercise):
            title = shownName(of: exercise)
            members = [expansionMember(exercise, superset: nil)]
        case .supersetGroup(let superset, let groupMembers):
            title = superset.displayName
            members = groupCandidate(superset: superset, members: groupMembers).members
        case .restPane:
            title = ""
            members = []
        }
        let loggedCount = members.reduce(0) { $0 + $1.loggedCount }
        let planned = members.compactMap(\.plannedCount)
        let plannedCount = planned.isEmpty ? nil : planned.reduce(0, +)
        let progress = ExerciseExpansion.progressDescription(loggedCount: loggedCount, plannedCount: plannedCount)

        return Button {
            sideBySideRowID = row.rowID
        } label: {
            HStack(spacing: 8) {
                VStack(alignment: .leading, spacing: 2) {
                    Text(title)
                        .font(.subheadline.bold())
                        .foregroundStyle(.primary)
                    Text(progress)
                        .font(.caption)
                        .foregroundStyle(.secondary)
                }
                Spacer(minLength: 0)
                if plannedCount.map({ loggedCount >= $0 }) ?? false {
                    Image(systemName: "checkmark.circle.fill")
                        .foregroundStyle(Color.Theme.success)
                }
            }
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .listRowBackground(isActive ? Color.Theme.accent.opacity(0.15) : Color.clear)
        .accessibilityElement(children: .ignore)
        .accessibilityLabel("\(title), \(progress)")
        .accessibilityAddTraits(isActive ? [.isButton, .isSelected] : .isButton)
        .accessibilityIdentifier("sessionColumnRow")
    }

    @ViewBuilder
    private func activeRowContent(_ row: ListRow, activeRowID: String?) -> some View {
        switch row {
        case .exerciseCard(let exercise):
            exerciseCard(for: exercise, currentRowID: activeRowID)
                .id(row.rowID)
            if !skippedExerciseIDs.contains(exercise.id) {
                restPane(for: exercise)
                    .id("rest-\(exercise.id)")
            }
        case .supersetGroup(let superset, let members):
            supersetGroupView(superset: superset, members: members, currentRowID: activeRowID)
                .id(row.rowID)
        case .restPane:
            EmptyView()
        }
    }

    // MARK: - Expansion

    /// The row being worked: the first one, in display order, with planned sets
    /// still to log. Free-form sessions have no plan, so every card stays open.
    private var currentExpansionRowID: String? {
        guard !isFreeFormSession else { return nil }
        return sessionList.currentRowID(
            loggedCounts: doneSetCounts,
            selectedChoices: selectedChoiceExerciseIDs,
            skippedExerciseIDs: skippedExerciseIDs,
            skippedSupersetIDs: skippedSupersets,
            skippedSectionIDs: skippedSectionIDs
        )
    }

    /// Sets logged per exercise, less a left side still waiting for its right:
    /// a round of a group run a side at a time is done once both
    /// passes are.
    private var doneSetCounts: [String: Int] {
        logs.mapValues { sets in sets.filter { !awaitingRightSetIDs.contains($0.id) }.count }
    }

    /// The side `exercise` is on in its group: its right once its left is
    /// logged and waiting, its left before that, or both sides together when
    /// the group runs each exercise's sides in turn.
    private func groupSide(of exercise: WorkoutExercise) -> GroupSideOrder.Side {
        guard let superset = supersetGroup(for: exercise) else { return .both }
        let member = sessionExercises.first { $0.id == exercise.id } ?? exercise
        let members = sessionExercises.filter { $0.supersetId == superset.id }.sorted { $0.sortOrder < $1.sortOrder }
        let awaitsRight = logs[exercise.id]?.last.map { awaitingRightSetIDs.contains($0.id) } ?? false
        return GroupSideOrder.side(of: member, group: superset, members: members, awaitsRight: awaitsRight)
    }

    private func expansionMember(_ exercise: WorkoutExercise, superset: Superset?) -> ExerciseExpansion.Candidate.Member {
        ExerciseExpansion.Candidate.Member(
            loggedCount: doneSetCounts[exercise.id] ?? 0,
            plannedCount: ExerciseExpansion.plannedSetCount(exercise, superset: superset)
        )
    }

    private func groupCandidate(superset: Superset, members: [WorkoutExercise]) -> ExerciseExpansion.Candidate {
        ExerciseExpansion.groupCandidate(
            rowID: "ss-\(superset.id)",
            superset: superset,
            members: members,
            loggedCounts: doneSetCounts,
            selectedExerciseID: selectedChoiceExerciseIDs[superset.id],
            skippedMemberIDs: skippedExerciseIDs,
            isSkipped: skippedSupersets.contains(superset.id)
        )
    }

    /// Takes a member out of its group for this session only: it
    /// becomes its own card after the group, keeping the sets logged for it.
    private func removeFromGroup(_ exercise: WorkoutExercise) {
        withAnimation {
            sessionExercises = SessionGrouping.removing(exercise.id, in: sessionExercises)
        }
    }

    private func supersetGroup(for exercise: WorkoutExercise) -> Superset? {
        exercise.supersetId.flatMap { supersetID in sessionSupersets.first { $0.id == supersetID } }
    }

    // MARK: - Live Activity

    /// The session as the Live Activity shows it.
    private var liveActivityState: WorkoutActivityAttributes.ContentState {
        let exercise = liveActivityExercise
        return .session(
            exerciseName: exercise.map(shownName(of:)) ?? workout.name,
            setsLogged: exercise.map { logs[$0.id]?.count ?? 0 } ?? 0,
            plannedSets: exercise.flatMap { ExerciseExpansion.plannedSetCount($0, superset: supersetGroup(for: $0)) },
            restEndsAt: isResting ? restTimerEndDate : nil
        )
    }

    /// The exercise being worked: the current row's, or in a superset the member
    /// with the fewest sets logged. A free-form session has no current row, so
    /// it is the exercise last logged.
    private var liveActivityExercise: WorkoutExercise? {
        guard let rowID = currentExpansionRowID else {
            return sessionExercises.first { exercise in
                logs[exercise.id]?.contains { $0.id == latestLoggedSetID } ?? false
            } ?? sessionExercises.first
        }
        if rowID.hasPrefix("card-") {
            return sessionExercises.first { "card-\($0.id)" == rowID }
        }
        guard let superset = sessionSupersets.first(where: { "ss-\($0.id)" == rowID }) else { return nil }
        let members = sessionExercises.filter { $0.supersetId == superset.id }.sorted { $0.sortOrder < $1.sortOrder }
        if superset.groupKind == .choice {
            let selectedID = selectedChoiceExerciseID(groupID: superset.id, selectedExerciseIDs: selectedChoiceExerciseIDs,
                                                      memberIDs: members.map(\.id))
            return members.first { $0.id == selectedID }
        }
        return members.filter { !skippedExerciseIDs.contains($0.id) }
            .min { (logs[$0.id]?.count ?? 0) < (logs[$1.id]?.count ?? 0) }
    }

    /// A standalone card is its own row; superset members follow their group
    /// (see `supersetGroupView`) and never collapse on their own.
    private func isExpanded(_ exercise: WorkoutExercise, currentRowID: String?) -> Bool {
        guard !isFreeFormSession, !isSideBySide else { return true }
        return ExerciseExpansion.isExpanded(
            rowID: "card-\(exercise.id)",
            currentRowID: currentRowID,
            hasPlannedCount: ExerciseExpansion.plannedSetCount(exercise, superset: nil) != nil,
            overrides: manualExpansionOverrides
        )
    }

    private func isExpanded(_ group: ExerciseExpansion.Candidate, currentRowID: String?) -> Bool {
        guard !isFreeFormSession, !isSideBySide else { return true }
        return ExerciseExpansion.isExpanded(
            rowID: group.rowID,
            currentRowID: currentRowID,
            hasPlannedCount: group.hasPlannedCount,
            overrides: manualExpansionOverrides
        )
    }

    private func setExpanded(_ expanded: Bool, rowID: String) {
        withAnimation(.easeInOut(duration: 0.15)) {
            manualExpansionOverrides[rowID] = expanded
        }
    }

    /// An exercise's rest pane hides with its collapsed card, unless a timer is
    /// running on it.
    private func showsRestPane(restID: String, currentRowID: String?) -> Bool {
        guard let exercise = sessionExercises.first(where: { $0.id == restID }) else { return true }
        return isExpanded(exercise, currentRowID: currentRowID)
            || activeTimerExerciseID == restID
            || (isResting && restingForExerciseID == restID)
    }

    private func collapsedSummaryRow(for exercise: WorkoutExercise) -> some View {
        let loggedCount = logs[exercise.id]?.count ?? 0
        let plannedCount = ExerciseExpansion.plannedSetCount(exercise, superset: nil)
        let target = ExerciseExpansion.targetLabel(exercise, plannedCount: plannedCount,
                                                   includesWeight: selectedMovements[exercise.id] == nil)
        let isFinished = plannedCount.map { loggedCount >= $0 } ?? false
        let progress = ExerciseExpansion.progressDescription(loggedCount: loggedCount, plannedCount: plannedCount)

        return Button {
            setExpanded(true, rowID: "card-\(exercise.id)")
        } label: {
            HStack(spacing: 12) {
                VStack(alignment: .leading, spacing: 2) {
                    Text(shownName(of: exercise))
                        .font(.headline)
                        .foregroundStyle(.primary)
                        .fixedSize(horizontal: false, vertical: true)
                    if let target {
                        Text(target)
                            .font(Theme.TypeScale.number)
                            .foregroundStyle(.primary)
                            .fixedSize(horizontal: false, vertical: true)
                    }
                }
                Spacer(minLength: 0)
                Group {
                    if isFinished {
                        SetLoggedCheck(bounces: justFinished([exercise]))
                    } else if let plannedCount {
                        Text("\(loggedCount)/\(plannedCount)")
                            .font(.subheadline.monospacedDigit())
                            .foregroundStyle(.secondary)
                    } else {
                        Text("\(loggedCount)")
                            .font(.subheadline.monospacedDigit())
                            .foregroundStyle(.secondary)
                    }
                }
                .fixedSize()
                Image(systemName: "chevron.down")
                    .font(.caption.bold())
                    .foregroundStyle(.secondary)
            }
            .padding()
            .frame(maxWidth: .infinity, alignment: .leading)
            .cardStyle()
            .contentShape(RoundedRectangle(cornerRadius: CardStyle.defaultRadius))
        }
        .buttonStyle(.plain)
        .accessibilityElement(children: .ignore)
        .accessibilityLabel([shownName(of: exercise), target, progress].compactMap { $0 }.joined(separator: ", "))
        .accessibilityHint("Expands exercise")
        .accessibilityAddTraits(.isButton)
    }

    private func exerciseCard(
        for exercise: WorkoutExercise,
        currentRowID: String?,
        isGroupMember: Bool = false
    ) -> some View {
        let groupKind = supersetGroup(for: exercise)?.groupKind
        let showsOptionalControls = showsExerciseOptionalControls(
            isOptional: exercise.isOptional,
            groupKind: groupKind
        )
        let isSkipped = skippedExerciseIDs.contains(exercise.id)

        return VStack(alignment: .leading, spacing: 0) {
            if showsOptionalControls {
                optionalSkipHeader(isSkipped: isSkipped) {
                    withAnimation {
                        if isSkipped { skippedExerciseIDs.remove(exercise.id) }
                        else { skippedExerciseIDs.insert(exercise.id) }
                    }
                }
            }

            if isSkipped && showsOptionalControls {
                Text("Exercise skipped")
                    .font(.subheadline)
                    .foregroundStyle(.tertiary)
                    .frame(maxWidth: .infinity, alignment: .center)
                    .padding(.vertical, 16)
            } else if !isGroupMember && !isExpanded(exercise, currentRowID: currentRowID) {
                collapsedSummaryRow(for: exercise)
            } else {
				if let gymName = unavailableGymName(for: exercise) {
					GymAvailabilityBadge(gymName: gymName).padding(.horizontal, 12).padding(.top, 8)
				}
                if exercise.isSlot, let options = exercise.options, !options.isEmpty {
                    Group {
                        if SlotSuggestionCard.applies(to: exercise) {
                            slotSuggestionCard(for: exercise)
                        } else {
                            slotOptionPicker(for: exercise, options: options)
                        }
                    }
                    .padding(.bottom, 8)
                }
                let shown = running(exercise)
                ExerciseCard(
                    exercise: shown,
                    logs: logs[exercise.id] ?? [],
                    latestLoggedSetID: latestLoggedSetID,
                    recentSets: recentSets(for: shown),
                    input: inputBinding(for: exercise.id),
                    focus: $focusedInput,
                    noteText: noteBinding(for: exercise.id),
                    selectedMovementName: selectedMovementBinding(for: exercise.id),
                    showsDetails: detailsBinding(for: exercise.id),
                    injuries: sessionInjuries,
                    canRemove: workout.canAddRemoveExercises,
                    activeTimerSeconds: activeTimerExerciseID == exercise.id
                        ? (exerciseTimerStartDate == nil ? timerSecondsRemaining : timerSecondsCounted)
                        : nil,
                    onAddSet: { addSet(for: shown) },
                    onDeleteSet: { id in deleteSet(for: exercise.id, setID: id) },
                    onEditSet: { id, input in editSet(id, input: input, for: shown) },
                    onRemoveExercise: { removeExercise(exercise) },
                    onRemoveFromGroup: isGroupMember && groupKind != .choice ? { removeFromGroup(exercise) } : nil,
                    onSetLaterality: { setLaterality($0, for: shown) },
                    onLogPain: { painLogExercise = exercise },
                    onFlag: ExerciseFlagging.exerciseId(toFlag: exercise) == nil ? nil : { flaggingExercise = exercise },
                    onToggleTermination: { setID, reason in
                        guard let set = logs[exercise.id]?.first(where: { $0.id == setID }) else { return }
                        setTerminationReason(set.toggling(reason), exerciseID: exercise.id, setID: setID)
                    },
                    activeTimerSide: activeTimerExerciseID == exercise.id ? activeTimerSide : nil,
                    onStartTimer: { startExerciseTimer(for: shown) },
                    onStartSideTimer: { startExerciseTimer(for: shown, side: $0) },
                    onStopTimerEarly: { stopExerciseTimerEarly(for: shown) },
                    onCollapse: isFreeFormSession || isGroupMember || isSideBySide ? nil : { setExpanded(false, rowID: "card-\(exercise.id)") },
                    onSelectCardioModality: exercise.exerciseType == "cardio" ? { modality in
                        Task {
                            let sourceWorkoutID = exercise.workoutId.isEmpty ? workout.id : exercise.workoutId
                            guard !sourceWorkoutID.isEmpty else { return }
                            try? await APIClient.shared.setExerciseCardio(
                                workoutId: sourceWorkoutID,
                                exerciseId: exercise.id,
                                body: WorkoutExerciseCardioBody(modality: modality, notes: nil)
                            )
                        }
                    } : nil
                )
            }
        }
    }

	private func unavailableGymName(for exercise: WorkoutExercise) -> String? {
		guard let inventory = gymInventory, let gymName = selectedGymName,
			  let catalogId = exercise.exerciseCatalogId, let catalogExercise = catalogExercises[catalogId],
			  !inventory.isAvailable(machineTypeId: catalogExercise.machineTypeId, bandTypeId: catalogExercise.bandTypeId, equipmentId: catalogExercise.equipmentId)
		else { return nil }
		return gymName
	}

	private func loadGymAvailability() async {
		guard let gymId else { gymInventory = nil; selectedGymName = nil; catalogExercises = [:]; return }
		do {
			async let inventoryRequest = APIClient.shared.fetchGymInventory(gymId: gymId)
			async let gymsRequest = APIClient.shared.fetchMyGyms()
			async let exercisesRequest = APIClient.shared.fetchExercises()
			let (inventory, gyms, exercises) = try await (inventoryRequest, gymsRequest, exercisesRequest)
			gymInventory = inventory
			selectedGymName = gyms.first { $0.id == gymId }?.name
			catalogExercises = Dictionary(uniqueKeysWithValues: exercises.map { ($0.id, $0) })
		} catch { gymInventory = nil; selectedGymName = nil; catalogExercises = [:] }
	}

    private func sectionHeader(_ section: WorkoutSection) -> some View {
        let isSkipped = skippedSectionIDs.contains(section.id)
        return HStack(spacing: 6) {
            Text(section.name)
            if section.isOptional {
                Text("Optional")
                    .font(.caption)
                    .padding(.horizontal, 6).padding(.vertical, 2)
                    .background(Color.secondary.opacity(0.15))
                    .foregroundStyle(.secondary)
                    .clipShape(Capsule())
            }
            Spacer()
            if sectionHasUnloggedSets(section),
               let style = AppLeadsSectionRun.playButtonStyle(sessionMode: section.sessionMode,
                                                              exercises: sectionPlayContent(section).exercises) {
                Button { playSection(section) } label: {
                    if style == .guided {
                        Label("Guided", systemImage: "play.circle.fill")
                            .font(.caption.weight(.semibold))
                            .textCase(nil)
                    } else {
                        Image(systemName: style == .filled ? "play.circle.fill" : "play.circle")
                            .font(.title3)
                    }
                }
                .buttonStyle(.borderless)
                .foregroundStyle(Color.Theme.accent)
                .accessibilityLabel(style == .guided ? "Play \(section.name) in App Leads, Guided"
                                                     : "Play \(section.name) in App Leads")
                .accessibilityIdentifier("sectionPlay-\(section.id)")
            }
            if section.isOptional {
                Button(isSkipped ? "Unskip" : "Skip") {
                    withAnimation {
                        if isSkipped { skippedSectionIDs.remove(section.id) }
                        else { skippedSectionIDs.insert(section.id) }
                    }
                }
                .font(.caption)
                .buttonStyle(.bordered)
                .controlSize(.mini)
                .tint(isSkipped ? Color.Theme.accent : Color.secondary)
            }
        }
    }

    // MARK: - Play a section

    /// What a section's App Leads run is given: its exercises and groups, less
    /// any skipped in the list.
    private func sectionPlayContent(_ section: WorkoutSection) -> (exercises: [WorkoutExercise], supersets: [Superset]) {
        let ordered = WorkoutSection.ordered(sessionSections)
        let supersets = sessionSupersets.filter {
            WorkoutSection.selectedID(in: ordered, sectionId: $0.sectionId, legacyName: $0.section) == section.id
                && !skippedSupersets.contains($0.id)
        }
        let exercises = sessionExercises.filter { exercise in
            WorkoutSection.selectedID(in: ordered, sectionId: exercise.sectionId, legacyName: exercise.section) == section.id
                && !skippedExerciseIDs.contains(exercise.id)
                && !(exercise.supersetId.map { skippedSupersets.contains($0) } ?? false)
        }
        return (exercises, supersets)
    }

    private func sectionHasUnloggedSets(_ section: WorkoutSection) -> Bool {
        guard !skippedSectionIDs.contains(section.id) else { return false }
        let content = sectionPlayContent(section)
        let slots = WorkoutSlot.build(exercises: content.exercises, supersets: content.supersets, sections: sessionSections)
        return !slots.isEmpty && !AppLeadsSectionRun.isComplete(slots: slots, logs: logs, awaitingRight: awaitingRightSetIDs)
    }

    /// The Guided section reached and not yet offered, while nothing else is
    /// in front of the list.
    private var guidedSectionDue: String? {
        guard guidedCard == nil, playingSection == nil, !showReadinessCheckIn, !showFinishConfirm,
              savedLog == nil, !isSaving else { return nil }
        let states = orderedSections.map { section in
            AppLeadsSectionRun.SectionState(
                id: section.id, sessionMode: section.sessionMode, isOptional: section.isOptional,
                isSkipped: skippedSectionIDs.contains(section.id),
                hasUnloggedSets: sectionHasUnloggedSets(section))
        }
        return AppLeadsSectionRun.guidedSectionToOffer(states, offered: offeredGuidedSectionIDs)
    }

    private func guidedSectionCard(_ section: WorkoutSection) -> some View {
        VStack(alignment: .leading, spacing: 12) {
            Text("Guided section: \(section.name)")
                .font(.headline)
            Text("Starting step by step in \(guidedCountdown)…")
                .font(.subheadline.monospacedDigit())
                .foregroundStyle(.secondary)
                .accessibilityIdentifier("guidedSectionCountdown")
            HStack {
                Button("Stay in list") { guidedCard = nil }
                    .buttonStyle(.bordered)
                Spacer()
                Button("Start now") { startGuidedSection() }
                    .buttonStyle(.borderedProminent)
            }
        }
        .padding()
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(.regularMaterial, in: RoundedRectangle(cornerRadius: 16))
        .padding()
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("guidedSectionCard")
    }

    /// Start now, or the card's countdown running out: the section opens in
    /// App Leads unless there is nothing left in it by then.
    private func startGuidedSection() {
        guard let section = guidedCard else { return }
        guidedCard = nil
        if sectionHasUnloggedSets(section) { playSection(section) }
    }

    /// Hands the section to App Leads, with nothing of the list's left running.
    private func playSection(_ section: WorkoutSection) {
        guidedCard = nil
        focusedInput = nil
        cancelExerciseTimer()
        restTask?.cancel()
        restTask = nil
        restNotifications.cancel()
        isResting = false
        restTimerEndDate = nil
        restingForExerciseID = nil
        playingSection = section
    }

    /// Takes back a section's App Leads run: its sets, the rest it left
    /// running on the same pane and end time, the draft saved, and the next
    /// section with sets to log lined up to scroll to.
    private func returnFromSectionPlay(_ section: WorkoutSection, logs returned: [String: [LoggedSet]],
                                       awaitingRight: Set<UUID>,
                                       rest: AppLeadsEmbedding.ReturnedRest?, elapsedSeconds runElapsed: Int) {
        let exerciseIDs = Set(sectionPlayContent(section).exercises.map(\.id))
        awaitingRightSetIDs = AppLeadsSectionRun.mergingAwaitingRight(
            awaitingRight, into: awaitingRightSetIDs, logs: logs, sectionExerciseIDs: exerciseIDs)
        logs = AppLeadsSectionRun.merging(returned, into: logs, sectionExerciseIDs: exerciseIDs)
        elapsedSeconds = AppLeadsSectionRun.sessionClock(list: elapsedSeconds, run: runElapsed)
        if let rest {
            let remaining = max(0, Int(rest.endsAt.timeIntervalSinceNow))
            if remaining > 0 {
                isResting = true
                restTimeRemaining = remaining
                restTotalSeconds = max(rest.total, remaining)
                restingForExerciseID = AppLeadsSectionRun.listRestID(rest.id)
                if GroupSetup.isSetupRest(rest.id) { startedGroupSetups.insert(rest.id) }
                runRestCountdown(until: rest.endsAt)
            }
        }
        saveDraftNow()
        let sections = orderedSections
        let next = AppLeadsSectionRun.nextSectionID(after: section.id, in: sections.map(\.id)) { id in
            sections.first { $0.id == id }.map(sectionHasUnloggedSets) ?? false
        }
        rowAfterSectionPlay = next
            .flatMap { id in sections.first { $0.id == id } }
            .flatMap { sectionRows(for: $0).first?.rowID }
    }

    /// A section run's sets as they are logged, saved to the draft at once:
    /// the list is off screen, and a crash mid-run would lose them otherwise.
    private func takeSectionPlayLogs(_ section: WorkoutSection, logs returned: [String: [LoggedSet]],
                                     awaitingRight: Set<UUID>) {
        let exerciseIDs = Set(sectionPlayContent(section).exercises.map(\.id))
        awaitingRightSetIDs = AppLeadsSectionRun.mergingAwaitingRight(
            awaitingRight, into: awaitingRightSetIDs, logs: logs, sectionExerciseIDs: exerciseIDs)
        logs = AppLeadsSectionRun.merging(returned, into: logs, sectionExerciseIDs: exerciseIDs)
        saveDraftNow()
    }

    private func saveDraftNow() {
        if savedLog == nil, let data = WorkoutDraftStore.encode(currentDraft) {
            WorkoutDraftStore.shared.write(data)
        }
    }

    private func optionalSkipHeader(isSkipped: Bool, toggle: @escaping () -> Void) -> some View {
        HStack(spacing: 6) {
            Text("Optional")
                .font(.caption)
                .padding(.horizontal, 6).padding(.vertical, 2)
                .background(Color.secondary.opacity(0.15))
                .foregroundStyle(.secondary)
                .clipShape(Capsule())
            Spacer()
            Button(isSkipped ? "Unskip" : "Skip", action: toggle)
                .font(.caption)
                .buttonStyle(.bordered)
                .controlSize(.mini)
                .tint(isSkipped ? Color.Theme.accent : Color.secondary)
        }
        .padding(.horizontal, 12)
        .padding(.vertical, 10)
    }

    private func restSecondsText(_ seconds: Int) -> some View {
        Text("\(seconds)s")
            .font(.title3.monospacedDigit().bold())
            .foregroundStyle(Color.Theme.rest)
            .contentTransition(.numericText())
            .animation(.default, value: seconds)
    }

    private func restPane(for exercise: WorkoutExercise) -> some View {
        restPane(duration: exercise.restDuration ?? workout.defaultRestDuration, restID: exercise.id)
    }

    private func restPane(duration planned: Int, restID: String) -> some View {
        let duration = restAdjustments.duration(for: restID, planned: planned)
        let isActive = isResting && restingForExerciseID == restID
        let isSetup = GroupSetup.isSetupRest(restID)
        let seconds = isActive ? restTimeRemaining : duration
        // The pencil edits an exercise's own rest: a standalone one's, or a
        // Choose one member's, which rests on its own duration too. A
        // superset's rests get a pencil that edits them for the session.
        let standaloneExercise = !isActive
            ? sessionExercises.first(where: { $0.id == restID && SessionRest.restsOnOwnDuration($0, in: sessionSupersets) })
            : nil
        return HStack(spacing: 12) {
            Image(systemName: "timer")
                .foregroundStyle(Color.Theme.rest)
            if isActive || isSetup {
                Text(isSetup ? GroupSetup.title : "Rest")
                    .font(.subheadline.bold())
                    .foregroundStyle(Color.Theme.rest)
            }
            if isActive {
                RestRingView(remaining: seconds, total: restTotalSeconds, lineWidth: 4) {
                    restSecondsText(seconds)
                        .minimumScaleFactor(0.6)
                        .lineLimit(1)
                        .accessibilityIdentifier("restSecondsRemaining")
                }
                .frame(width: 64, height: 64)
            } else {
                restSecondsText(seconds)
            }
            Spacer()
            if isActive {
                VStack(alignment: .trailing, spacing: 6) {
                    HStack(spacing: 6) {
                        Button("−15s") { adjustRest(by: -SessionRestAdjustments.step, planned: planned) }
                            .accessibilityLabel("Subtract 15 seconds")
                            .accessibilityIdentifier("restMinus15Button")
                        Button("+15s") { adjustRest(by: SessionRestAdjustments.step, planned: planned) }
                            .accessibilityLabel("Add 15 seconds")
                            .accessibilityIdentifier("restPlus15Button")
                    }
                    Button("Skip Rest") { skipRest() }
                }
                .buttonStyle(.bordered)
                .controlSize(.small)
                .tint(Color.Theme.rest)
            } else {
                if standaloneExercise != nil {
                    Button {
                        editingRestExercise = standaloneExercise
                    } label: {
                        Image(systemName: "pencil")
                    }
                    .buttonStyle(.borderless)
                    .foregroundStyle(.secondary)
                    .accessibilityLabel("Edit rest duration")
                    .accessibilityIdentifier("editRestDurationButton")
                } else {
                    // A superset's rest: edited for the session.
                    Button {
                        editingGroupRest = GroupRestEdit(restID: restID, planned: planned, current: duration)
                    } label: {
                        Image(systemName: "pencil")
                    }
                    .buttonStyle(.borderless)
                    .foregroundStyle(.secondary)
                    .accessibilityLabel("Edit rest duration")
                    .accessibilityIdentifier("editGroupRestDurationButton")
                }
                Button(isSetup ? "Start" : "Rest") {
                    if activeTimerExerciseID == restID,
                       let exercise = sessionExercises.first(where: { $0.id == restID }) {
                        stopExerciseTimerEarly(for: exercise)
                    } else {
                        beginRest(duration: duration, forExerciseID: restID)
                    }
                }
                .buttonStyle(.bordered)
                .controlSize(.small)
                .tint(Color.Theme.rest)
            }
        }
        .padding(.horizontal)
        .padding(.vertical, 10)
        .cardStyle(isActive ? .emphasised(Color.Theme.rest) : .standard)
    }

    /// The group's setup countdown above its first exercise, while
    /// the group still owes it or it is running.
    @ViewBuilder
    private func groupSetupPane(_ superset: Superset) -> some View {
        let restID = GroupSetup.restID(for: superset.id)
        if (isResting && restingForExerciseID == restID) || owedSetupSeconds(superset) != nil {
            restPane(duration: superset.setupSec, restID: restID)
                .id("rest-\(restID)")
        }
    }

    private func owedSetupSeconds(_ superset: Superset) -> Int? {
        GroupSetup.owedSeconds(
            for: superset,
            members: sessionExercises.filter { $0.supersetId == superset.id },
            loggedCounts: logs.mapValues(\.count),
            started: startedGroupSetups,
            isSkipped: skippedSupersets.contains(superset.id)
                || superset.sectionId.map { skippedSectionIDs.contains($0) } == true,
            adjustments: restAdjustments
        )
    }

    /// Counts down a group's setup time once it is the row being worked,
    /// once a session, and not over a rest or a timed set already running.
    private func startGroupSetupIfOwed(currentRowID: String?) {
        guard let currentRowID, !isResting, activeTimerExerciseID == nil, playingSection == nil,
              let superset = sessionSupersets.first(where: { "ss-\($0.id)" == currentRowID }),
              owedSetupSeconds(superset) != nil else { return }
        beginRest(duration: superset.setupSec, forExerciseID: GroupSetup.restID(for: superset.id))
    }

    /// The group's "+": brings in an exercise already in this session, from
    /// the group's section and in no group. For this session only, like
    /// Add Exercise. Hidden when there is nothing to bring in.
    @ViewBuilder
    private func groupJoinMenu(_ superset: Superset) -> some View {
        let joinable = SupersetContextActions.joinableExercises(
            for: superset, exercises: sessionExercises, sections: sessionSections)
        if !joinable.isEmpty {
            Menu {
                Section(SupersetContextActions.existingHeader) {
                    ForEach(joinable) { exercise in
                        Button(exercise.displayName) {
                            withAnimation {
                                sessionExercises = SessionGrouping.joining(exercise.id, to: superset.id, in: sessionExercises)
                            }
                        }
                    }
                }
            } label: {
                Image(systemName: "plus")
                    .font(.caption.bold())
                    .foregroundStyle(Color.Theme.accent)
                    .padding(.horizontal, 4)
            }
            .accessibilityLabel("Add exercise to group")
            .accessibilityIdentifier("sessionGroupAddExerciseButton")
        }
    }

    @ViewBuilder
    private func supersetGroupView(superset: Superset, members: [WorkoutExercise], currentRowID: String?) -> some View {
        let isSkipped = skippedSupersets.contains(superset.id)
        let doneCounts = doneSetCounts
        let completedRounds = members.isEmpty ? 0 : (members.map { doneCounts[$0.id] ?? 0 }.min() ?? 0)
        let selectedChoiceID = selectedChoiceExerciseID(
            groupID: superset.id,
            selectedExerciseIDs: selectedChoiceExerciseIDs,
            memberIDs: members.map(\.id)
        )
        let selectedChoice = selectedChoiceID.flatMap { id in members.first { $0.id == id } }
        let group = groupCandidate(superset: superset, members: members)
        let groupExpanded = isExpanded(group, currentRowID: currentRowID)
        let afterRoundRestID = "afterround-\(superset.id)"

        VStack(alignment: .leading, spacing: 0) {
            // Header
            HStack(spacing: 6) {
                Image(systemName: superset.groupKind == .choice ? "checklist" : "arrow.triangle.2.circlepath")
                    .font(.caption.bold())
                    .foregroundStyle(Color.Theme.accent)
                Text(superset.displayName)
                    .font(.subheadline.bold())
                    .foregroundStyle(Color.Theme.accent)
                if superset.rounds > 1 {
                    Text("\(min(completedRounds + 1, superset.rounds))/\(superset.rounds)")
                        .font(.caption.bold())
                        .padding(.horizontal, 6).padding(.vertical, 2)
                        .background(Color.Theme.accent.opacity(0.15))
                        .foregroundStyle(Color.Theme.accent)
                        .clipShape(Capsule())
                }
                if superset.isOptional {
                    Text("Optional")
                        .font(.caption)
                        .padding(.horizontal, 6).padding(.vertical, 2)
                        .background(Color.secondary.opacity(0.15))
                        .foregroundStyle(.secondary)
                        .clipShape(Capsule())
                }
                Spacer()
                if superset.isOptional {
                    Button(isSkipped ? "Unskip" : "Skip") {
                        withAnimation {
                            if isSkipped { skippedSupersets.remove(superset.id) }
                            else { skippedSupersets.insert(superset.id) }
                        }
                    }
                    .font(.caption)
                    .buttonStyle(.bordered)
                    .controlSize(.mini)
                    .tint(isSkipped ? Color.Theme.accent : Color.secondary)
                }
                if !isSkipped {
                    groupJoinMenu(superset)
                }
                if !isSkipped && !isFreeFormSession && !isSideBySide {
                    Button {
                        setExpanded(!groupExpanded, rowID: group.rowID)
                    } label: {
                        Image(systemName: groupExpanded ? "chevron.up" : "chevron.down")
                            .font(.caption.bold())
                            .foregroundStyle(.secondary)
                    }
                    .buttonStyle(.plain)
                    .accessibilityLabel(groupExpanded ? "Collapse group" : "Expand group")
                }
            }
            .padding(.horizontal, 12)
            .padding(.vertical, 10)
            .background(Color.Theme.accent.opacity(0.10))
            .contentShape(Rectangle())
            .onTapGesture {
                if !isSkipped && !groupExpanded { setExpanded(true, rowID: group.rowID) }
            }

            if isSkipped {
                Text(superset.groupKind == .choice ? "Choice skipped" : "Superset skipped")
                    .font(.subheadline)
                    .foregroundStyle(.tertiary)
                    .frame(maxWidth: .infinity, alignment: .center)
                    .padding(.vertical, 16)
            } else if !groupExpanded {
                VStack(spacing: 8) {
                    collapsedGroupSummary(superset: superset, members: members, selectedChoice: selectedChoice,
                                          completedRounds: completedRounds, group: group)
                    if isResting && restingForExerciseID == GroupSetup.restID(for: superset.id) {
                        groupSetupPane(superset)
                    } else if activeTimerExerciseID == afterRoundRestID
                        || (isResting && restingForExerciseID == afterRoundRestID) {
                        restPane(duration: superset.restAfterRoundSec, restID: afterRoundRestID)
                            .id("rest-\(afterRoundRestID)")
                    } else if let selectedChoice, superset.groupKind == .choice,
                              isResting && restingForExerciseID == selectedChoice.id {
                        restPane(for: selectedChoice)
                            .id("rest-\(selectedChoice.id)")
                    }
                }
                .padding(12)
            } else if superset.groupKind == .choice, let selectedChoice {
                VStack(spacing: 8) {
                    choiceOptionPicker(
                        superset: superset,
                        members: members,
                        selectedExerciseID: selectedChoice.id
                    )
                    groupSetupPane(superset)
                    exerciseCard(for: selectedChoice, currentRowID: currentRowID, isGroupMember: true)
                    // The chosen exercise rests like a standalone one (SessionRest),
                    // so its pane is its own — editable, and keyed to its id.
                    restPane(for: selectedChoice)
                        .id("rest-\(selectedChoice.id)")
                }
                .padding(12)
            } else {
                VStack(spacing: 8) {
                    groupSetupPane(superset)
                    ForEach(Array(members.enumerated()), id: \.element.id) { index, exercise in
                        // A side at a time, the card asks for the one side due.
                        exerciseCard(for: GroupSideOrder.exercise(exercise, on: groupSide(of: exercise)),
                                     currentRowID: currentRowID, isGroupMember: true)

                        if index < members.count - 1 && !skippedExerciseIDs.contains(exercise.id) {
                            restPane(duration: superset.restBetweenExercisesSec, restID: exercise.id)
                                .id("rest-\(exercise.id)")
                        }
                    }

                    restPane(duration: superset.restAfterRoundSec, restID: "afterround-\(superset.id)")
                        .id("rest-afterround-\(superset.id)")
                }
                .padding(12)
            }
        }
        .cardStyle(.emphasised())
    }

    /// A collapsed group's single line: the members (or the chosen one), and the
    /// round progress or a checkmark once every round is done.
    private func collapsedGroupSummary(
        superset: Superset,
        members: [WorkoutExercise],
        selectedChoice: WorkoutExercise?,
        completedRounds: Int,
        group: ExerciseExpansion.Candidate
    ) -> some View {
        let names = (superset.groupKind == .choice ? selectedChoice.map { [$0] } ?? [] : members)
            .map(\.displayName)
            .joined(separator: " + ")
        let logged: Int
        let planned: Int?
        if superset.groupKind == .choice {
            logged = group.members.first?.loggedCount ?? 0
            planned = group.members.first?.plannedCount
        } else {
            logged = completedRounds
            planned = max(1, superset.rounds)
        }
        let progress = group.isFinished
            ? "Finished"
            : planned.map { "\(logged) of \($0) rounds" } ?? "\(logged) logged"

        return Button {
            setExpanded(true, rowID: group.rowID)
        } label: {
            HStack(spacing: 12) {
                Text(names)
                    .font(.subheadline.bold())
                    .foregroundStyle(.primary)
                    .lineLimit(SessionLayout.previewLineLimit(2, typeSize: dynamicTypeSize))
                Spacer()
                if group.isFinished {
                    SetLoggedCheck(bounces: justFinished(members))
                } else {
                    Text(planned.map { "\(logged)/\($0)" } ?? "\(logged)")
                        .font(.subheadline.monospacedDigit())
                        .foregroundStyle(.secondary)
                }
            }
            .frame(maxWidth: .infinity, alignment: .leading)
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .accessibilityElement(children: .ignore)
        .accessibilityLabel("\(superset.displayName), \(names), \(progress)")
        .accessibilityHint("Expands group")
        .accessibilityAddTraits(.isButton)
    }

    /// Picks which equipment of a family slot to do, each with its load; the
    /// last row adds an equipment version. Tier 1–2 slots use the suggestion
    /// card instead.
    private func slotOptionPicker(for exercise: WorkoutExercise, options: [MovementSlotOption]) -> some View {
        Menu {
            ForEach(options) { option in
                slotOptionButton(option, for: exercise)
            }
            Divider()
            Button {
                addVersionSlot = exercise
            } label: {
                Label(FamilySlotCopy.addVersionRow, systemImage: "plus")
            }
        } label: {
            HStack {
                VStack(alignment: .leading, spacing: 2) {
                    if let subtitle = exercise.slotSubtitle {
                        Text(subtitle)
                            .font(.caption)
                            .foregroundStyle(.secondary)
                    }
                    Text(exercise.displayName)
                        .font(.subheadline.bold())
                }
                Spacer()
                Image(systemName: "chevron.up.chevron.down")
                    .font(.caption)
                    .foregroundStyle(.secondary)
            }
            .padding(10)
            .background(Color(.tertiarySystemFill))
            .clipShape(RoundedRectangle(cornerRadius: 8))
        }
        .buttonStyle(.plain)
        .accessibilityIdentifier("slot-switcher-\(exercise.id)")
    }

    /// A tier 1–2 slot: the suggested exercise and equipment under
    /// the slot's scope, with Shuffle for the next suggestion and Change to
    /// drill down to any option.
    private func slotSuggestionCard(for exercise: WorkoutExercise) -> some View {
        VStack(alignment: .leading, spacing: 8) {
            if let subtitle = SlotSuggestionCard.subtitle(for: exercise) {
                Text(subtitle)
                    .font(.caption)
                    .foregroundStyle(.secondary)
            }
            Text(SlotSuggestionCard.title(for: exercise))
                .font(.subheadline.bold())
            if let current = SlotEquipmentChoices.current(in: exercise) {
                slotEquipmentMenu(current: current, for: exercise)
            }
            HStack {
                Button {
                    shuffle(exercise)
                } label: {
                    Label(SlotSuggestionCopy.shuffle, systemImage: "shuffle")
                }
                .disabled(shufflingSlotID == exercise.id || (exercise.options?.count ?? 0) < 2)
                .accessibilityIdentifier("slot-shuffle-\(exercise.id)")
                Spacer()
                Button {
                    slotToChange = exercise
                } label: {
                    Label(SlotSuggestionCopy.change, systemImage: "list.bullet.indent")
                }
                .accessibilityIdentifier("slot-change-\(exercise.id)")
            }
            .font(.subheadline)
            .buttonStyle(.borderless)
        }
        .padding(10)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(Color(.tertiarySystemFill))
        .clipShape(RoundedRectangle(cornerRadius: 8))
    }

    /// Switches the suggestion card's exercise to another of its equipment
    /// versions, or adds one, like a family slot's picker.
    private func slotEquipmentMenu(current: MovementSlotOption, for exercise: WorkoutExercise) -> some View {
        Menu {
            ForEach(SlotEquipmentChoices.choices(for: current, in: exercise)) { option in
                Button {
                    shuffleShown[exercise.id] = nil
                    chooseSlotOption(option, for: exercise)
                } label: {
                    Label(MovementSlotPicker.equipmentLabel(option),
                          systemImage: option.exerciseId == current.exerciseId ? "checkmark.circle.fill" : "circle")
                }
            }
            Divider()
            Button {
                addVersionSlot = exercise
            } label: {
                Label(FamilySlotCopy.addVersionRow, systemImage: "plus")
            }
        } label: {
            Label("\(SlotSuggestionCopy.equipmentMenu): \(MovementSlotPicker.equipmentLabel(current))",
                  systemImage: "dumbbell")
                .font(.subheadline)
        }
        .accessibilityIdentifier("slot-equipment-\(exercise.id)")
    }

    /// Asks the server for the next suggestion, leaving out what this round
    /// has shown, and runs the slot as it. A slot added mid-session isn't on
    /// the server, so it takes its next option.
    private func shuffle(_ exercise: WorkoutExercise) {
        let exclude = SlotShuffle.exclude(shown: shuffleShown[exercise.id] ?? [], current: exercise.chosenExerciseId)
        let isPersisted = knownPersistedExerciseIDs.contains(exercise.id)
        shufflingSlotID = exercise.id
        Task {
            let picked: String?
            if isPersisted {
                picked = try? await APIClient.shared.suggestSlotExercise(exerciseId: exercise.id, exclude: exclude)
            } else {
                picked = SlotShuffle.localPick(exercise.options ?? [], exclude: exclude)
            }
            await MainActor.run {
                shufflingSlotID = nil
                guard let picked,
                      let current = sessionExercises.first(where: { $0.id == exercise.id }),
                      let option = current.options?.first(where: { $0.exerciseId == picked }) else { return }
                shuffleShown[exercise.id] = SlotShuffle.shown(afterExcluding: exclude, picked: picked)
                chooseSlotOption(option, for: current)
            }
        }
    }

    private func slotOptionButton(_ option: MovementSlotOption, for exercise: WorkoutExercise) -> some View {
        Button {
            chooseSlotOption(option, for: exercise)
        } label: {
            Label(MovementSlotPicker.rowTitle(option, in: exercise, setIndex: logs[exercise.id]?.count ?? 0),
                  systemImage: option.exerciseId == exercise.chosenExerciseId ? "checkmark.circle.fill" : "circle")
        }
    }

    /// Adds the version "Add equipment version…" created to the slot's options
    /// and picks it; on a 409, picks the existing version if the slot offers it.
    private func applyEquipmentVersion(_ outcome: EquipmentVersionOutcome, toSlot slotID: String) {
        guard let i = sessionExercises.firstIndex(where: { $0.id == slotID }) else { return }
        let (updated, pick) = FamilySlotVersions.apply(outcome, to: sessionExercises[i])
        sessionExercises[i] = updated
        if let pick {
            chooseSlotOption(pick, for: updated)
        } else {
            slotNotice = FamilySlotCopy.existingHidden
        }
    }

    /// Runs the slot as `option` from here on, moving the weight pre-fill to
    /// that equipment's load, else the last weight logged for the exercise.
    private func chooseSlotOption(_ option: MovementSlotOption, for exercise: WorkoutExercise) {
        guard let i = sessionExercises.firstIndex(where: { $0.id == exercise.id }) else { return }
        let picked = ExerciseSidesStore.shared.applied(to: sessionExercises[i].resolvingSlot(choosing: option))
        sessionExercises[i] = picked
        correctionBaseline.register([picked])
        var input = inputState[picked.id] ?? ExerciseInput(weightUnit: weightUnit)
        input.weightText = MovementSlotPrefill.weightText(
            for: picked,
            setIndex: logs[picked.id]?.count ?? 0,
            weightUnit: weightUnit,
            lastLogged: recentSets(for: picked).last
        )
        input.weightUnit = weightUnit
        inputState[picked.id] = input.normalized(
            for: picked.exerciseType,
            laterality: picked.laterality,
            suggestedDuration: picked.suggestedDuration
        )
    }

    /// A Choose one option switched away from before any set: a slot goes
    /// back to its preselection, so changing the option discards its pick.
    private func discardSlotPick(_ exercise: WorkoutExercise) {
        guard (logs[exercise.id] ?? []).isEmpty, let option = exercise.preselectedSlotOption,
              option.exerciseId != exercise.chosenExerciseId else { return }
        shuffleShown[exercise.id] = nil
        chooseSlotOption(option, for: exercise)
    }

    private func choiceOptionPicker(
        superset: Superset,
        members: [WorkoutExercise],
        selectedExerciseID: String
    ) -> some View {
        Menu {
            ForEach(members.sorted { $0.sortOrder < $1.sortOrder }) { option in
                Button {
                    if option.id != selectedExerciseID,
                       let previous = members.first(where: { $0.id == selectedExerciseID }) {
                        discardSlotPick(previous)
                    }
                    selectedChoiceExerciseIDs[superset.id] = option.id
                    primeInput(for: option)
                } label: {
                    VStack(alignment: .leading) {
                        Label(
                            option.slotTitle ?? option.exerciseName,
                            systemImage: option.id == selectedExerciseID ? "checkmark.circle.fill" : "circle"
                        )
                        Text(option.summaryLine.isEmpty ? option.exerciseTypeLabel : option.summaryLine)
                            .font(.caption)
                    }
                }
            }
        } label: {
            HStack {
                VStack(alignment: .leading, spacing: 2) {
                    Text("Choose exercise")
                        .font(.caption)
                        .foregroundStyle(.secondary)
                    if let selected = members.first(where: { $0.id == selectedExerciseID }) {
                        Text(selected.slotTitle ?? selected.displayName)
                            .font(.subheadline.bold())
                    }
                }
                Spacer()
                Image(systemName: "chevron.up.chevron.down")
                    .font(.caption)
                    .foregroundStyle(.secondary)
            }
            .padding(10)
            .background(Color(.tertiarySystemFill))
            .clipShape(RoundedRectangle(cornerRadius: 8))
        }
        .buttonStyle(.plain)
        .accessibilityIdentifier("choice-switcher-\(superset.id)")
    }

    private func runTimer() async {
        while !Task.isCancelled {
            try? await Task.sleep(for: .seconds(1))
            elapsedSeconds += 1
        }
    }

    private func formatTime(_ seconds: Int) -> String {
        let h = seconds / 3600
        let m = (seconds % 3600) / 60
        let s = seconds % 60
        if h > 0 { return String(format: "%d:%02d:%02d", h, m, s) }
        return String(format: "%d:%02d", m, s)
    }

    // MARK: - Exercise Management

    private func removeExercise(_ exercise: WorkoutExercise) {
        sessionExercises.removeAll { $0.id == exercise.id }
        logs.removeValue(forKey: exercise.id)
        inputState.removeValue(forKey: exercise.id)
        exerciseNotes.removeValue(forKey: exercise.id)
        selectedMovements.removeValue(forKey: exercise.id)
        alternativeSides.removeValue(forKey: exercise.id)
    }

    // MARK: - Recent Sets

    /// The alternative switched to, else the exercise's own title.
    private func shownName(of exercise: WorkoutExercise) -> String {
        exercise.title(switchedTo: selectedMovements[exercise.id])
    }

    /// The exercise as its card runs it: switched to a linked alternative,
    /// that exercise, on the sides set for it this session (#156) or chosen in
    /// an earlier one. A side a group card is pinned to stays pinned.
    private func running(_ exercise: WorkoutExercise) -> WorkoutExercise {
        guard let alternative = exercise.linkedAlternative(named: selectedMovements[exercise.id]) else { return exercise }
        var linked = exercise.resolvingAlternative(alternative)
        let planned = sessionExercises.first { $0.id == exercise.id }?.laterality ?? exercise.laterality
        if exercise.laterality != planned {
            linked.laterality = exercise.laterality
        } else if let sides = alternativeSides[exercise.id] {
            linked.laterality = sides
        } else {
            linked = ExerciseSidesStore.shared.applied(to: linked)
        }
        return linked
    }

    /// As the card reads them: a two-dumbbell pair's total when it shows one.
    private func recentSets(for exercise: WorkoutExercise) -> [SetLog] {
        if let alternative = selectedMovements[exercise.id] {
            return RecentSetsMapper.sets(forAlternative: alternative, in: recentSetsMap).map(exercise.shown)
        }
        let keys = exerciseLookupKeys(for: exercise)
        return FamilySlotHistory.sets(keys.lazy.compactMap { recentSetsMap[$0] }.first ?? [], for: exercise)
            .map(exercise.shown)
    }

    private func exerciseLookupKeys(for exercise: WorkoutExercise) -> [String] {
        RecentSetsMapper.lookupKeys(
            for: exercise,
            loggedMovementName: loggedName(for: exercise)
        )
    }

    /// A finished row's check bounces when the set just logged finished it.
    private func justFinished(_ exercises: [WorkoutExercise]) -> Bool {
        exercises.contains { exercise in
            logs[exercise.id]?.last.map {
                Celebration.bouncesCheck(setID: $0.id, latestLoggedSetID: latestLoggedSetID, reduceMotion: reduceMotion)
            } ?? false
        }
    }

    private func loggedName(for exercise: WorkoutExercise) -> String {
        loggedMovementName(
            selected: selectedMovements[exercise.id] ?? exercise.slotLoggedName,
            movementName: exercise.movementName,
            exerciseName: exercise.exerciseName,
            isPersisted: knownPersistedExerciseIDs.contains(exercise.id)
        )
    }

    /// Seeds the exercise's inputs from its last logged set (or the workout's
    /// prescription), then normalizes them for the exercise type. Runs both when
    /// history first arrives and when an exercise is added mid-session.
    private func primeInput(for exercise: WorkoutExercise) {
        if inputState[exercise.id] == nil, exercise.chosenExerciseId != nil {
            var input = recentSets(for: exercise).last.map(ExerciseInput.init(from:)) ?? ExerciseInput(weightUnit: weightUnit)
            input.weightText = MovementSlotPrefill.weightText(
                for: exercise, setIndex: logs[exercise.id]?.count ?? 0,
                weightUnit: input.weightUnit, lastLogged: recentSets(for: exercise).last
            )
            if input.repsText.isEmpty, let reps = exercise.sets?.first?.repsLo {
                input.repsText = String(reps)
            }
            inputState[exercise.id] = input
        }
        if inputState[exercise.id] == nil {
            if let lastSet = recentSets(for: exercise).last {
                inputState[exercise.id] = ExerciseInput(from: lastSet)
            } else if let prescription = exercise.sets?.first {
                inputState[exercise.id] = ExerciseInput(
                    repsText: prescription.repsLo.map { String($0) } ?? ""
                )
            }
        }
        inputState[exercise.id] = (inputState[exercise.id] ?? ExerciseInput()).normalized(
            for: exercise.exerciseType,
            laterality: exercise.laterality,
            suggestedDuration: exercise.suggestedDuration
        )
    }

    private func loadRecentSets() async {
        do {
            // A free-form session has no workout id; history is per-user either
            // way, so it still gets the same lookup.
            let sets = try await APIClient.shared.fetchLatestSetsPerExercise(
                workoutId: workout.id.isEmpty ? nil : workout.id
            )
            let map = RecentSetsMapper.map(sets)
            await MainActor.run {
                recentSetsMap = map
                for exercise in sessionExercises {
                    primeInput(for: running(exercise))
                }
            }
        } catch {
            // Recent sets are optional; silently ignore failures
        }
    }

    private func loadRecords() async {
        do {
            let records = try await APIClient.shared.fetchRecords(
                workoutId: workout.id.isEmpty ? nil : workout.id
            )
            let map = RecentSetsMapper.recordsMap(records)
            await MainActor.run { recordsMap = map }
        } catch {
            // Records are optional; logging continues without awards.
        }
    }

    // MARK: - Set Management

    private func inputBinding(for exerciseID: String) -> Binding<ExerciseInput> {
        Binding(
            get: { inputState[exerciseID] ?? ExerciseInput() },
            set: { inputState[exerciseID] = $0 }
        )
    }

    private func noteBinding(for exerciseID: String) -> Binding<String> {
        Binding(
            get: { exerciseNotes[exerciseID] ?? "" },
            set: { exerciseNotes[exerciseID] = $0 }
        )
    }

    private func detailsBinding(for exerciseID: String) -> Binding<Bool> {
        Binding(
            get: { expandedDetails.contains(exerciseID) },
            set: { if $0 { expandedDetails.insert(exerciseID) } else { expandedDetails.remove(exerciseID) } }
        )
    }

    private func selectedMovementBinding(for exerciseID: String) -> Binding<String?> {
        Binding(
            get: { selectedMovements[exerciseID] },
            set: { switchMovement(of: exerciseID, to: $0) }
        )
    }

    /// Switches an exercise to one of its alternatives, or back to itself when
    /// `name` is nil, and re-seeds the inputs so no weight carries over.
    private func switchMovement(of exerciseID: String, to name: String?) {
        guard name != selectedMovements[exerciseID] else { return }
        selectedMovements[exerciseID] = name
        alternativeSides[exerciseID] = nil
        guard let planned = sessionExercises.first(where: { $0.id == exerciseID }) else { return }
        // A linked alternative's own sides shape its inputs.
        let exercise = running(planned)
        if name == nil {
            inputState[exerciseID] = nil
            primeInput(for: exercise)
        } else {
            inputState[exerciseID] = SessionInputPriming.switched(
                to: recentSets(for: exercise), for: exercise,
                loggedCount: logs[exerciseID]?.count ?? 0, weightUnit: weightUnit)
        }
    }

    private func addSet(for exercise: WorkoutExercise) {
        let side = groupSide(of: exercise)
        let input = inputState[exercise.id] ?? ExerciseInput()
        let set = input.loggedSet(
            for: exercise.exerciseType,
            laterality: exercise.laterality,
            weightUnit: weightUnit,
            distanceUnit: exercise.distanceUnit,
            suggestedReps: exercise.suggestedReps,
            suggestedDuration: exercise.suggestedDuration,
            suggestedDistance: exercise.suggestedDistance
        )
        if appendLog(set, for: exercise, side: side) {
            detectPersonalRecords(set, for: exercise)
        }
        clearRIR(for: exercise.id)

        // The next set opens on the set just logged, with effort cleared and
        // reps following the prescription only where it changes between the
        // two sets (SessionInputPriming.carriedForward).
        inputState[exercise.id] = SessionInputPriming.carriedForward(
            input, for: exercise, loggedCount: logs[exercise.id]?.count ?? 0, weightUnit: weightUnit)
        let (restDuration, restID) = supersetRestParams(for: exercise, side: side)
        beginRest(duration: restDuration, forExerciseID: restID)
    }

    /// Records a logged set with the prescription it was shown against, so the
    /// snapshot reflects this moment even if the workout is edited later.
    /// In a group run a side at a time `side` is the side just done:
    /// a left is written with its right unentered and waits for it; a right
    /// fills in the set its left wrote. Answers whether a set was added — a
    /// right side adds none, and judges records on the set it completes.
    @discardableResult
    private func appendLog(_ set: LoggedSet, for exercise: WorkoutExercise, side: GroupSideOrder.Side = .both) -> Bool {
        if side == .right, var sets = logs[exercise.id], let left = sets.last, awaitingRightSetIDs.contains(left.id) {
            let done = GroupSideOrder.addingRight(set, to: left)
            sets[sets.count - 1] = done
            logs[exercise.id] = sets
            awaitingRightSetIDs.remove(left.id)
            latestLoggedSetID = done.id
            if let event = recordTracker.revise(done), personalBestAwardLimiter.shouldSurface(isPersonalBest: true) {
                showPersonalBest(event)
            }
            return false
        }
        var set = side == .left ? GroupSideOrder.leftSet(set) : set
        if side == .left { awaitingRightSetIDs.insert(set.id) }
        let setIndex = logs[exercise.id]?.count ?? 0
        set.target = PrescribedTarget.resolve(for: exercise, setIndex: setIndex, weightUnit: set.weightUnit)
        // The planned weight is for the original exercise, not an alternative.
        if selectedMovements[exercise.id] != nil { set.target?.weight = nil }
        set.isWorking = exercise.isWorkingSet(at: setIndex, sections: sessionSections)
        set.setType = exercise.loggedSetType(at: setIndex, sections: sessionSections)
        set.chosenExerciseID = exercise.chosenExerciseId
            ?? exercise.linkedAlternative(named: selectedMovements[exercise.id])?.exerciseId
        set.chosenName = stampedChosenName(
            selectedAlternative: selectedMovements[exercise.id], slotLoggedName: exercise.slotLoggedName
        )
        if set.isWorking {
            set.terminationReason = set.repOutcome.automaticReason
        }
        logs[exercise.id, default: []].append(set)
        latestLoggedSetID = set.id
        // A set logged by hand also ends any half-timed one. Written only when
        // there is one: an extra state write on every log re-renders the card
        // under the Why short? menu and loses the reason picked from it.
        if sideTimedSets[exercise.id] != nil { sideTimedSets[exercise.id] = nil }
        return true
    }

    private func setTerminationReason(_ reason: SetTerminationReason?, exerciseID: String, setID: UUID) {
        guard let index = logs[exerciseID]?.firstIndex(where: { $0.id == setID }) else { return }
        logs[exerciseID]?[index].terminationReason = reason
    }

    private func detectPersonalRecords(_ set: LoggedSet, for exercise: WorkoutExercise) {
        if QALaunchToken.isQASession, let held = activePersonalBest {
            // A held card goes when the next set is logged.
            dismissPersonalBest(held)
        }
        let loggedName = loggedName(for: exercise)
        let exerciseName = selectedMovements[exercise.id]
            ?? (exercise.exerciseName.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
                ? loggedName : exercise.exerciseName)
        guard let event = recordTracker.commit(
            set,
            for: exercise,
            loggedMovementName: loggedName,
            exerciseName: exerciseName,
            isFreeForm: workout.id.isEmpty,
            isAlternative: selectedMovements[exercise.id] != nil,
            records: recordsMap,
            recentSets: recentSetsMap
        ), personalBestAwardLimiter.shouldSurface(isPersonalBest: true) else { return }
        showPersonalBest(event)
    }

    private func showPersonalBest(_ event: PersonalRecordEvent) {
        // No haptic of its own: the set that set the record already played one.
        withAnimation(Celebration.bannerAnimation(reduceMotion: reduceMotion)) { activePersonalBest = event }
        // The banner never takes focus, so VoiceOver hears it announced and
        // gets longer to act on it.
        let voiceOver = UIAccessibility.isVoiceOverRunning
        if voiceOver {
            UIAccessibility.post(notification: .announcement, argument: event.accessibilityLabel)
        }
        guard let delay = PersonalBestBanner.autoDismissDelay(voiceOver: voiceOver) else { return }
        Task {
            try? await Task.sleep(for: delay)
            await MainActor.run { dismissPersonalBest(event) }
        }
    }

    private func dismissPersonalBest(_ event: PersonalRecordEvent) {
        guard activePersonalBest?.id == event.id else { return }
        withAnimation { activePersonalBest = nil }
    }

    /// Resets the RIR pickers after a set is logged. Effort changes
    /// set to set, so it must never carry over — it's only ever recorded when the
    /// user picks it deliberately for that set. Applies to both sides so a
    /// unilateral exercise doesn't retain a stale left/right rating.
    private func clearRIR(for exerciseID: String) {
        inputState[exerciseID]?.rir = nil
        inputState[exerciseID]?.rirRight = nil
    }

    private func supersetRestParams(for exercise: WorkoutExercise, side: GroupSideOrder.Side = .both) -> (Int, String) {
        let superset = exercise.supersetId.flatMap { id in sessionSupersets.first { $0.id == id } }
        let rest = SessionRest.afterSet(
            for: sessionExercises.first { $0.id == exercise.id } ?? exercise, superset: superset,
            members: superset.map { ss in sessionExercises.filter { $0.supersetId == ss.id } } ?? [],
            defaultRestDuration: workout.defaultRestDuration, side: side)
        return (rest.duration, rest.restID)
    }

    private func deleteSet(for exerciseID: String, setID: UUID) {
        guard let idx = logs[exerciseID]?.firstIndex(where: { $0.id == setID }) else { return }
        logs[exerciseID]?.remove(at: idx)
        recordTracker.undo(setID: setID)
        awaitingRightSetIDs.remove(setID)
    }

    /// Saves the inline editor. The finish summary and the collapsed
    /// row read `logs`, so they follow; records are re-judged.
    private func editSet(_ setID: UUID, input: ExerciseInput, for exercise: WorkoutExercise) {
        guard let sets = logs[exercise.id], let original = sets.first(where: { $0.id == setID }) else { return }
        // The member's own laterality, not a side its card is pinned to,
        // so an edit keeps both sides of the set.
        let laterality = (sessionExercises.first { $0.id == exercise.id }.map { running($0) } ?? exercise).laterality
        let edited = LoggedSetEditing.applying(input, to: original, exerciseType: exercise.exerciseType,
                                               laterality: laterality)
        logs[exercise.id] = LoggedSetEditing.replacing(edited, in: sets)
        if let event = recordTracker.revise(edited), personalBestAwardLimiter.shouldSurface(isPersonalBest: true) {
            showPersonalBest(event)
        }
    }

    // MARK: - Rest Timer

    private func beginRest(duration planned: Int, forExerciseID: String? = nil) {
        let duration = forExerciseID.map { restAdjustments.duration(for: $0, planned: planned) } ?? planned
        guard duration > 0 else { return }
        if let forExerciseID, GroupSetup.isSetupRest(forExerciseID) { startedGroupSetups.insert(forExerciseID) }
        cancelExerciseTimer()
        isResting = true
        restTimeRemaining = duration
        restTotalSeconds = duration
        restingForExerciseID = forExerciseID
        runRestCountdown(until: Date().addingTimeInterval(TimeInterval(duration)))
    }

    /// −15 s / +15 s on the running rest: moves its end date, which the
    /// foreground resync reads, and keeps the new length for this exercise's
    /// remaining sets in the session.
    private func adjustRest(by delta: Int, planned: Int) {
        guard isResting, let restID = restingForExerciseID, let endDate = restTimerEndDate else { return }
        restAdjustments.adjust(restID, planned: planned, by: delta)
        let now = Date()
        let newEndDate = SessionRestAdjustments.endDate(endDate, movedBy: delta, now: now)
        let remaining = max(0, Int(newEndDate.timeIntervalSince(now)))
        guard remaining > 0 else { return skipRest() }
        restTimeRemaining = remaining
        restTotalSeconds = SessionRestAdjustments.ringTotal(restTotalSeconds, movedBy: delta, remaining: remaining)
        runRestCountdown(until: newEndDate)
    }

    private func runRestCountdown(until endDate: Date) {
        restTask?.cancel()
        restTimerEndDate = endDate
        Task { await restNotifications.schedule(endDate: endDate, enabled: restNotificationsEnabled) }
        restTask = Task {
            while !Task.isCancelled {
                try? await Task.sleep(for: .seconds(1))
                guard !Task.isCancelled else { return }
                let remaining = max(0, Int(endDate.timeIntervalSinceNow))
                await MainActor.run { restTimeRemaining = remaining }
                if remaining <= 0 { break }
            }
            guard !Task.isCancelled else { return }
            await MainActor.run {
                finishRest()
                restsEnded += 1
            }
        }
    }

    private func skipRest() {
        restTask?.cancel()
        restTask = nil
        restNotifications.cancel()
        isResting = false
        restTimerEndDate = nil
        restingForExerciseID = nil
        WorkoutSoundPlayer.shared.playRestComplete()
    }

    private func finishRest() {
        restNotifications.cancel()
        isResting = false
        restTimerEndDate = nil
        restingForExerciseID = nil
        WorkoutSoundPlayer.shared.playRestComplete()
    }

    // MARK: - Exercise Timer

    /// `side` is set for one side of a unilateral exercise: its time fills that
    /// side, and the set logs once both sides are timed.
    private func startExerciseTimer(for exercise: WorkoutExercise, side: TimedSide? = nil) {
        guard exercise.isTimed else { return }
        // Cancel any active rest before starting the exercise timer
        restTask?.cancel()
        restTask = nil
        if isResting { restNotifications.cancel() }
        isResting = false
        restTimerEndDate = nil
        restingForExerciseID = nil
        cancelExerciseTimer()
        activeTimerExerciseID = exercise.id
        activeTimerSide = exercise.logsEachSide ? side : nil
        let input = inputState[exercise.id] ?? ExerciseInput()
        guard let duration = input.countdownSeconds(for: exercise, side: activeTimerSide) else {
            startStopwatch()
            return
        }
        exerciseTimerTarget = duration
        timerSecondsRemaining = duration
        let endDate = Date().addingTimeInterval(TimeInterval(duration))
        exerciseTimerEndDate = endDate
        exerciseTimerTask = Task {
            while !Task.isCancelled {
                try? await Task.sleep(for: .seconds(1))
                guard !Task.isCancelled else { return }
                let remaining = max(0, Int(endDate.timeIntervalSinceNow))
                await MainActor.run { timerSecondsRemaining = remaining }
                if remaining <= 0 { break }
            }
            guard !Task.isCancelled else { return }
            await MainActor.run { autoLogTimerSet(for: exercise, fullDuration: duration) }
        }
    }

    /// Counts up from now for a timed exercise with no target. It never ends
    /// on its own: the user stops it, which logs the time counted.
    private func startStopwatch() {
        timerSecondsCounted = 0
        let startDate = Date()
        exerciseTimerStartDate = startDate
        exerciseTimerTask = Task {
            while !Task.isCancelled {
                try? await Task.sleep(for: .seconds(1))
                guard !Task.isCancelled else { return }
                let counted = max(0, Int(Date().timeIntervalSince(startDate)))
                await MainActor.run { timerSecondsCounted = counted }
            }
        }
    }

    private func stopExerciseTimerEarly(for exercise: WorkoutExercise) {
        let remaining = exerciseTimerEndDate.map { max(0, Int($0.timeIntervalSinceNow)) } ?? timerSecondsRemaining
        let counted = exerciseTimerStartDate.map { Int(Date().timeIntervalSince($0)) } ?? timerSecondsCounted
        let elapsed = GuidedTimedSet.elapsed(target: exerciseTimerTarget, remaining: remaining, counted: counted)
        let side = activeTimerSide
        cancelExerciseTimer()
        if let side {
            finishTimedSide(side, seconds: elapsed, for: exercise, endedEarly: true)
            return
        }
        let input = inputState[exercise.id] ?? ExerciseInput()
        let set = LoggedSet(
            reps: nil,
            weight: nil,
            weightUnit: "lb",
            durationSeconds: elapsed,
            distance: nil,
            distanceUnit: nil,
            bandBrand: input.bandBrand,
            bandColor: input.bandColor,
            rir: input.rir,
            rirRight: exercise.logsEachSide ? input.rirRight : nil,
            weightRight: exercise.logsEachSide ? 0 : nil,
            repsRight: exercise.logsEachSide ? 0 : nil,
            durationRight: exercise.logsEachSide ? 0 : nil,
            distanceRight: exercise.logsEachSide ? 0 : nil
        )
        let sideDone = groupSide(of: exercise)
        appendLog(set, for: exercise, side: sideDone)
        clearRIR(for: exercise.id)
        let (restDuration, restID) = supersetRestParams(for: exercise, side: sideDone)
        beginRest(duration: restDuration, forExerciseID: restID)
    }

    private func autoLogTimerSet(for exercise: WorkoutExercise, fullDuration: Int) {
        let side = activeTimerSide
        activeTimerExerciseID = nil
        activeTimerSide = nil
        timerSecondsRemaining = 0
        exerciseTimerEndDate = nil
        exerciseTimerTarget = nil
        if let side {
            finishTimedSide(side, seconds: fullDuration, for: exercise, endedEarly: false)
            return
        }
        let input = inputState[exercise.id] ?? ExerciseInput()
        let set = LoggedSet(
            reps: nil,
            weight: nil,
            weightUnit: "lb",
            durationSeconds: fullDuration,
            distance: nil,
            distanceUnit: nil,
            bandBrand: input.bandBrand,
            bandColor: input.bandColor,
            rir: input.rir,
            rirRight: exercise.logsEachSide ? input.rirRight : nil,
            weightRight: exercise.logsEachSide ? 0 : nil,
            repsRight: exercise.logsEachSide ? 0 : nil,
            durationRight: exercise.logsEachSide ? 0 : nil,
            distanceRight: exercise.logsEachSide ? 0 : nil
        )
        appendLog(set, for: exercise, side: groupSide(of: exercise))
        clearRIR(for: exercise.id)
        WorkoutSoundPlayer.shared.playRestComplete()
    }

    /// One side of a unilateral timed set is done: its seconds fill that side,
    /// and once both sides have a time the set logs. A side that ran to time
    /// chimes; one ended early rests after the set, as a whole set does.
    private func finishTimedSide(_ side: TimedSide, seconds: Int, for exercise: WorkoutExercise, endedEarly: Bool) {
        var input = inputState[exercise.id] ?? ExerciseInput()
        input.recordTimedSide(side, seconds: seconds, endedEarly: endedEarly, for: exercise)
        inputState[exercise.id] = input
        var timed = sideTimedSets[exercise.id] ?? SideTimedSet()
        let set = timed.record(seconds, for: side, input: input)
        sideTimedSets[exercise.id] = timed
        guard let set else {
            if !endedEarly { WorkoutSoundPlayer.shared.playRestComplete() }
            return
        }
        appendLog(set, for: exercise)
        clearRIR(for: exercise.id)
        if endedEarly {
            let (restDuration, restID) = supersetRestParams(for: exercise)
            beginRest(duration: restDuration, forExerciseID: restID)
        } else {
            WorkoutSoundPlayer.shared.playRestComplete()
        }
    }

    private func cancelExerciseTimer() {
        exerciseTimerTask?.cancel()
        exerciseTimerTask = nil
        activeTimerExerciseID = nil
        activeTimerSide = nil
        timerSecondsRemaining = 0
        exerciseTimerEndDate = nil
        exerciseTimerTarget = nil
        exerciseTimerStartDate = nil
        timerSecondsCounted = 0
    }

    // MARK: - Finish

    /// Runs once the finish sheet has gone, so the completion screen doesn't
    /// present over a dismissing sheet.
    private func finishIfRequested() {
        guard finishRequested else { return }
        finishRequested = false
        finish()
    }

    private func finish() {
        isSaving = true
        let duration = elapsedSeconds
        var setsByExerciseID: [String: [SetLogInput]] = [:]
        var nextSetNumberByWorkoutID: [String: Int] = [:]
        let persistedExerciseIDs = knownPersistedExerciseIDs
        for exercise in sessionExercises {
            let isBand = exercise.resistanceType == "band"
            // Exercises added during the session have locally-generated UUIDs that don't
            // exist in workout_exercises. Pass empty string so the backend converts them
            // to NULL via NULLIF($2,'')::uuid, avoiding an FK constraint violation.
            let exerciseID = persistedExerciseIDs.contains(exercise.id) ? exercise.id : ""
            for logged in logs[exercise.id] ?? [] {
                let sourceWorkoutID = exercise.workoutId.isEmpty ? workout.id : exercise.workoutId
                let setNumber = nextSetNumberByWorkoutID[sourceWorkoutID, default: 1]
                setsByExerciseID[exercise.id, default: []].append(SetLogInput(
                    exerciseID: exerciseID,
                    movementName: loggedMovementName(
                        selected: logged.chosenName,
                        movementName: exercise.movementName,
                        exerciseName: exercise.exerciseName,
                        isPersisted: !exerciseID.isEmpty
                    ),
                    setNumber: setNumber,
                    weight: logged.weight,
                    weightUnit: logged.weightUnit,
                    reps: logged.reps,
                    durationSeconds: logged.durationSeconds,
                    distance: logged.distance,
                    distanceUnit: logged.distanceUnit,
                    bandBrand: isBand ? logged.bandBrand : nil,
                    bandColor: isBand ? logged.bandColor : nil,
                    rir: logged.rir,
                    rirRight: logged.rirRight,
                    weightRight: logged.weightRight,
                    repsRight: logged.repsRight,
                    durationRight: logged.durationRight,
                    distanceRight: logged.distanceRight,
                    targetWeight: logged.target?.weight,
                    targetRepsLo: logged.target?.repsLo,
                    targetRepsHi: logged.target?.repsHi,
                    targetRirLo: logged.target?.rirLo,
                    targetRirHi: logged.target?.rirHi,
                    terminationReason: logged.terminationReason?.rawValue,
                    setType: logged.setType,
                    chosenExerciseID: logged.chosenExerciseID,
                    exerciseName: loggedExerciseName(
                        chosen: logged.chosenName,
                        exerciseName: exercise.exerciseName,
                        isPersisted: !exerciseID.isEmpty
                    )
                ))
                nextSetNumberByWorkoutID[sourceWorkoutID] = setNumber + 1
            }
        }
        let noteInputsByExerciseID: [String: ExerciseNoteInput] = Dictionary(uniqueKeysWithValues: sessionExercises.compactMap { exercise in
            let text = exerciseNotes[exercise.id] ?? ""
            guard !text.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty else { return nil }
            let exerciseID = persistedExerciseIDs.contains(exercise.id) ? exercise.id : ""
            let loggedName = loggedMovementName(
                selected: selectedMovements[exercise.id] ?? exercise.slotLoggedName,
                movementName: exercise.movementName,
                exerciseName: exercise.exerciseName,
                isPersisted: !exerciseID.isEmpty
            )
            return (exercise.id, ExerciseNoteInput(exerciseID: exerciseID, movementName: loggedName, notes: text))
        })
        let logGroups = WorkoutLogGrouping.groups(
            primaryWorkoutID: workout.id,
            primaryScheduledWorkoutID: scheduledWorkoutID,
            scheduledWorkoutIDsByWorkoutID: scheduledWorkoutIDsByWorkoutID,
            registeredSourceWorkoutIDs: sourceWorkoutIDs,
            exercises: sessionExercises,
            setsByExerciseID: setsByExerciseID,
            notesByExerciseID: noteInputsByExerciseID
        )
        let correctionBaseline = self.correctionBaseline
        Task {
            // Persist laterality corrections and rest duration changes made during the session
            // (best-effort; never block workout completion on these).
            for ex in sessionExercises where persistedExerciseIDs.contains(ex.id) {
                let sourceWorkoutID = ex.workoutId.isEmpty ? workout.id : ex.workoutId
                guard !sourceWorkoutID.isEmpty else { continue }
                let lateralityChanged = correctionBaseline.lateralityChanged(for: ex)
                let restChanged = correctionBaseline.restDurationChanged(for: ex)
                if lateralityChanged || restChanged {
                    _ = try? await APIClient.shared.updateWorkoutExercise(
                        workoutId: sourceWorkoutID, exerciseId: ex.id,
                        movementId: ex.movementId, movementName: ex.movementName,
                        exerciseName: ex.exerciseName, exerciseType: ex.exerciseType,
                        section: ex.section, sectionId: ex.sectionId,
                        suggestedSets: ex.suggestedSets,
                        suggestedReps: ex.suggestedReps, resistanceType: ex.resistanceType,
                        weightType: ex.weightType, laterality: ex.laterality,
                        suggestedDuration: ex.suggestedDuration, suggestedDistance: ex.suggestedDistance,
                        distanceUnit: ex.distanceUnit, restDuration: ex.restDuration,
                        interSideRestSec: ex.interSideRestSec, notes: ex.notes,
                        supersetId: correctionBaseline.savedSupersetId(for: ex), videoURL: ex.videoURL,
                        isOptional: ex.isOptional)
                }
            }
            do {
                let notesValue = sessionNotes.trimmingCharacters(in: .whitespacesAndNewlines)
                for group in logGroups {
                    guard savedLogsByWorkoutID[group.savedLogKey] == nil else { continue }
                    let clientLogID = clientLogIDsByWorkoutID[group.savedLogKey] ?? UUID().uuidString
                    clientLogIDsByWorkoutID[group.savedLogKey] = clientLogID
                    let log = try await APIClient.shared.createWorkoutLog(
                        workoutID: group.workoutID,
                        scheduledWorkoutID: group.scheduledWorkoutID,
                        gymId: gymId,
                        durationSeconds: duration,
                        sessionMode: "youLead",
                        notes: notesValue.isEmpty ? nil : notesValue,
                        sessionRPE: sessionRPE,
                        readiness: readiness,
                        sets: group.sets,
                        exerciseNotes: group.exerciseNotes,
                        clientLogID: clientLogID
                    )
                    savedLogsByWorkoutID[group.savedLogKey] = log
                    // At once, not on the next render: a kill before the
                    // next group saves must not post this one again on Resume.
                    saveDraftNow()
                }
                await MainActor.run {
                    WorkoutDraftStore.shared.remove()
                    savedLog = logGroups.first.flatMap { savedLogsByWorkoutID[$0.savedLogKey] }
                    // The log is safely stored at this point. Offer to keep any
                    // exercises added mid-session before the completion
                    // screen; declining, or any failure below, still finishes.
                    let added = sessionExercises.filter { !persistedExerciseIDs.contains($0.id) }
                    if !added.isEmpty && (workout.id.isEmpty || workout.canAddRemoveExercises) {
                        pendingNewExercises = added
                        newWorkoutName = defaultNewWorkoutName()
                        showKeepExercisesPrompt = true
                    } else {
                        showCompletion = true
                    }
                }
            } catch {
                await MainActor.run {
                    DiagnosticsLog.shared.recordSyncError("workout_log.save", error: error)
                    isSaving = false
                    saveError = WorkoutSaveFailure.message(for: error)
                }
            }
        }
    }

    // MARK: - Keep session-added exercises

    /// Free-form sessions have no workout behind them, so keeping the exercises
    /// means creating one. Seeded with the date so the field is never empty.
    private func defaultNewWorkoutName() -> String {
        let f = DateFormatter()
        // Locale-aware month/day rather than a hardcoded "MMM d". This string is
        // a name the user reads and edits, so it should follow their locale —
        // pinning en_US_POSIX would stabilise the format but force English
        // month names on everyone.
        f.setLocalizedDateFormatFromTemplate("MMMd")
        return "Workout \(f.string(from: Date()))"
    }

    private var isFreeFormSession: Bool { workout.id.isEmpty }

    private var trimmedNewWorkoutName: String {
        newWorkoutName.trimmingCharacters(in: .whitespacesAndNewlines)
    }

    private var keepExercisesSheet: some View {
        NavigationStack {
            Form {
                if isFreeFormSession {
                    Section {
                        TextField("Workout name", text: $newWorkoutName)
                    } header: {
                        Text("Save as new workout")
                    } footer: {
                        Text("This session isn't part of a saved workout. Name it to keep these exercises for next time.")
                    }
                }

                Section {
                    ForEach(pendingNewExercises) { ex in
                        VStack(alignment: .leading, spacing: 2) {
                            // A slot is kept as itself, not as today's pick.
                            Text(ex.slotTitle ?? ex.exerciseName)
                            if ex.slotTitle == nil, ex.movementName != ex.exerciseName {
                                Text(ex.movementName)
                                    .font(.caption)
                                    .foregroundStyle(.secondary)
                            }
                        }
                    }
                } header: {
                    Text(pendingNewExercises.count == 1 ? "1 exercise added" : "\(pendingNewExercises.count) exercises added")
                }

                if let keepExercisesError {
                    Section {
                        Text(keepExercisesError)
                            .font(.footnote)
                            .foregroundStyle(Color.Theme.danger)
                    }
                }
            }
            .navigationTitle(isFreeFormSession ? "Save Workout?" : "Add to \(workout.name)?")
            .bugReportToolbarItem()
            .navigationBarTitleDisplayMode(.inline)
            .interactiveDismissDisabled(isKeepingExercises)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) {
                    Button("Not Now") { finishWithoutKeeping() }
                        .disabled(isKeepingExercises)
                }
                ToolbarItem(placement: .confirmationAction) {
                    Button(isFreeFormSession ? "Save" : "Add All") {
                        Task { await keepNewExercises() }
                    }
                    .fontWeight(.semibold)
                    .disabled(isKeepingExercises || (isFreeFormSession && trimmedNewWorkoutName.isEmpty))
                }
            }
        }
        .presentationDetents([.medium, .large])
    }

    /// Dismissing the sheet is enough — its onDismiss advances to completion.
    private func finishWithoutKeeping() {
        showKeepExercisesPrompt = false
    }

    private func keepNewExercises() async {
        await MainActor.run {
            isKeepingExercises = true
            keepExercisesError = nil
        }
        do {
            // Logging may have moved the workout to a new version (the adaptive
            // engine), and adds to the pre-session version are refused.
            let loggedLatest = savedLogsByWorkoutID.values.first { $0.workoutID == workout.id }?.latestWorkoutID
            var targetWorkoutID = loggedLatest ?? workout.id
            if targetWorkoutID.isEmpty {
                // Only create once. If a previous attempt created the workout
                // but failed partway through the adds, reuse it — otherwise
                // each retry would leave another half-filled workout behind.
                if let alreadyCreated = createdFreeFormWorkoutID {
                    targetWorkoutID = alreadyCreated
                } else {
                    let created = try await APIClient.shared.createWorkout(
                        name: trimmedNewWorkoutName,
                        workoutType: workout.workoutType,
                        defaultSessionMode: "youLead",
                        defaultRestDuration: workout.defaultRestDuration,
                        setupDuration: workout.setupDuration,
                        notes: nil,
                        sportId: workout.sportId
                    )
                    await MainActor.run { createdFreeFormWorkoutID = created.id }
                    targetWorkoutID = created.id
                }
            }
            // Sequential, in session order: the API appends within a section, so
            // this reproduces the order the user saw. Supersets are not carried —
            // an exercise added mid-session always has supersetId == nil.
            for ex in pendingNewExercises where !keptExerciseIDs.contains(ex.id) {
                _ = try await WorkoutVersionResolver.onLatest(
                    &targetWorkoutID,
                    resolve: { try await APIClient.shared.fetchLatestWorkoutVersionID(workoutId: $0) }
                ) { (workoutId: String) -> WorkoutExercise in
                    // A slot added mid-session is kept as the slot.
                    if ex.isSlot {
                        return try await APIClient.shared.addMovementSlot(workoutId: workoutId,
                                                                          body: SessionAdd.keepBody(for: ex))
                    }
                    return try await APIClient.shared.addExerciseToWorkout(
                        workoutId: workoutId,
                        movementId: ex.movementId,
                        movementName: ex.movementName,
                        exerciseName: ex.exerciseName,
                        exerciseType: ex.exerciseType,
                        section: ex.section,
                        suggestedSets: ex.suggestedSets,
                        suggestedReps: ex.suggestedReps,
                        resistanceType: ex.resistanceType,
                        weightType: ex.weightType,
                        laterality: ex.laterality,
                        suggestedDuration: ex.suggestedDuration,
                        suggestedDistance: ex.suggestedDistance,
                        distanceUnit: ex.distanceUnit,
                        restDuration: ex.restDuration,
                        interSideRestSec: ex.interSideRestSec,
                        notes: ex.notes,
                        videoURL: ex.videoURL
                    )
                }
                // `_ =` keeps this closure Void-returning: Set.insert returns a
                // tuple, which single-expression inference would otherwise make
                // MainActor.run's generic result.
                await MainActor.run { _ = keptExerciseIDs.insert(ex.id) }
            }
            await MainActor.run { finishWithoutKeeping() }
        } catch {
            await MainActor.run {
                isKeepingExercises = false
                // Tapping again resumes: the workout is not re-created and
                // exercises already accepted are not re-sent.
                let partial = !keptExerciseIDs.isEmpty || createdFreeFormWorkoutID != nil
                if partial {
                    keepExercisesError = "Only some exercises were saved. Tap again to finish, or Not Now to skip — your workout is already logged either way."
                } else {
                    keepExercisesError = isFreeFormSession
                        ? "Could not save the workout. Your session was logged — you can rebuild it from history."
                        : "Could not add these to \(workout.name). Your workout was logged — you can add them from the workout later."
                }
            }
        }
    }

    /// Sets the sides of an exercise as its card runs it, and keeps them for
    /// the user's later sessions.
    private func setLaterality(_ laterality: Laterality, for exercise: WorkoutExercise) {
        let isLinked = exercise.linkedAlternative(named: selectedMovements[exercise.id]) != nil
        // An unlinked alternative is only a name, so there is no exercise to keep them for.
        if isLinked || selectedMovements[exercise.id] == nil {
            ExerciseSidesStore.shared.choose(laterality, for: exercise)
        }
        // A linked alternative's sides are its own, never the plan's.
        if isLinked {
            alternativeSides[exercise.id] = laterality
            return
        }
        guard let i = sessionExercises.firstIndex(where: { $0.id == exercise.id }) else { return }
        sessionExercises[i].laterality = laterality
    }

    private func showPainToast() {
        withAnimation { showPainLoggedToast = true }
        Task {
            try? await Task.sleep(for: .seconds(2))
            await MainActor.run { withAnimation { showPainLoggedToast = false } }
        }
    }
}
