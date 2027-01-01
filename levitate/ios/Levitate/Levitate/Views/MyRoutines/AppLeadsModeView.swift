import SwiftUI
import AuthKit
import AVKit

private func cardioModalityLabel(_ modality: String) -> String {
    let options: [(String, String)] = [
        ("any", "Any"), ("run", "Run"), ("bike", "Bike"),
        ("row", "Row"), ("ski", "Ski Erg"), ("jump_rope", "Jump Rope"),
    ]
    return options.first { $0.0 == modality }?.1 ?? modality.capitalized
}

struct AppLeadsModeView: View {
    let workout: Workout
    var sections: [WorkoutSection] = []
    let initialExercises: [WorkoutExercise]
    let initialSupersets: [Superset]
    var scheduledWorkoutID: String? = nil
    /// A saved session to pick up where it was.
    var resuming: WorkoutDraft? = nil
    /// Runs one section of a You Lead session instead of the whole workout:
    /// `initialExercises` and `initialSupersets` are that section's.
    var embedded: AppLeadsEmbedding? = nil
    /// A together session to follow: its step and rest come
    /// from the group's clock. Whole-session App Leads only; nil runs solo.
    var together: TogetherLaunch? = nil
    var onFinished: () -> Void

    @Environment(\.dismiss) private var dismiss
    @EnvironmentObject private var userSession: UserSession

    private var policy: AppLeadsSessionPolicy { AppLeadsSessionPolicy(embedded: embedded != nil) }
    @State private var handedBack = false

    @State private var slots: [WorkoutSlot] = []
    /// Following a together session: the client, its task, whether
    /// this phone still follows the group, and where each step is in `slots`.
    @State private var togetherClient: TogetherSessionClient?
    @State private var togetherTask: Task<Void, Never>?
    @State private var togetherLink = TogetherLink.following
    @State private var togetherPositions: [TogetherStepPosition] = []
    /// Partners' record sets already celebrated, and the one on show.
    @State private var togetherSeenRecords: Set<UUID> = []
    @State private var togetherRecordsPrimed = false
    @State private var togetherRecord: TogetherSetEvent?
    @State private var skipState: GuidedWorkoutSkipState? = nil
    @State private var selectedChoices: [String: String] = [:]
    @State private var lastSkippedIndex: Int? = nil
    @State private var currentSlotIndex = 0
    /// The family slot "Add equipment version…" was tapped on.
    @State private var addVersionSlot: WorkoutExercise? = nil
    /// A tier 1–2 slot whose Change picker is open, and per slot the
    /// suggestion Shuffle last returned and what this round has shown.
    @State private var slotToChange: WorkoutExercise? = nil
    @State private var shuffledSuggestion: [String: String] = [:]
    @State private var shuffleShown: [String: [String]] = [:]
    @State private var shufflingSlotID: String? = nil
    /// The latest sets per exercise, for a picked slot's weight pre-fill.
    @State private var recentSetsMap: [String: [SetLog]] = [:]
    /// The record snapshot, the session's running bests and the card on show,
    /// as in You Lead mode.
    @State private var recordsMap: [String: ExerciseRecords] = [:]
    @State private var recordTracker = PersonalRecordTracker()
    @State private var personalBestAwardLimiter = PersonalBestAwardLimiter()
    @State private var activePersonalBest: PersonalRecordEvent?
    /// The set logged last; drives its check's bounce and the set haptic.
    @State private var latestLoggedSetID: UUID?
    @Environment(\.accessibilityReduceMotion) private var reduceMotion
    @State private var slotNotice: String? = nil
    @State private var currentMemberIndex = 0   // position within a superset
    @State private var currentRound = 1         // 1-indexed round within a superset
    /// On the right pass of a group run a side at a time.
    @State private var isRightPass = false
    /// Sets whose left side a group run a side at a time logged and whose
    /// right is still to come — the same state You Lead keeps, handed
    /// in and back out when this run is embedded.
    @State private var awaitingRightSetIDs: Set<UUID> = []
    @State private var posePreviewExercise: WorkoutExercise?
    // Global weight-unit preference (set in Settings) — logs use this instead of
    // a per-screen picker.
    @AppStorage("weightUnit") private var weightUnit = "lb"
    @State private var logs: [String: [LoggedSet]] = [:]
    @State private var inputState: [String: ExerciseInput] = [:]
    /// The logging field with the keyboard, so Done can put it away.
    /// Log Set sits in the action bar, which rides above the keyboard on its own.
    /// Done lives in that bar too, not in a `.keyboard` toolbar: the toolbar's
    /// floating pill isn't counted in the keyboard's safe area when the keyboard
    /// first rises, so it left the bar half under the keys.
    @FocusState private var focusedInput: SetInputFocus?
    @State private var exerciseNotes: [String: String] = [:]
    @State private var elapsedSeconds = 0
    /// When the session began, for the saved draft.
    @State private var startedAt = Date()
    @State private var isResting = false
    @State private var restTimeRemaining = 0
    @State private var restTotalSeconds = 0
    @State private var restTask: Task<Void, Never>? = nil
    /// The running rest's id and saved length, for −15 s / +15 s.
    @State private var restingFor: (id: String, planned: Int)? = nil
    @State private var restAdjustments = SessionRestAdjustments()
    /// The setup countdowns (by rest id) that have run this session.
    @State private var startedGroupSetups: Set<String> = []
    /// Laterality as the session started, so corrections are saved on Finish.
    @State private var correctionBaseline = WorkoutExerciseCorrectionBaseline()
    @AppStorage(RestNotifications.enabledKey) private var restNotificationsEnabled = true
    @ObservedObject private var restNotifications = RestNotifications.shared
    /// When the running, unpaused rest ends — what the notification is set for
    /// and what the countdown resyncs to after the app returns.
    @State private var restEndDate: Date? = nil
    /// Counts rests that ran to their end on screen, for the success haptic.
    @State private var restsEnded = 0
    @State private var sessionNotes: String = ""
    @State private var showNotes = false
    @State private var gymId: String? = UserDefaults.standard.string(forKey: "lastGymId")
	@State private var gymInventory: GymInventory?
	@State private var selectedGymName: String?
	@State private var catalogExercises: [String: Exercise] = [:]
    @State private var showGymPicker = false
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
    @State private var savedLog: WorkoutLog? = nil
    /// The log's client id, kept across retries so a save that committed
    /// before timing out is not stored twice.
    @State private var clientLogID = UUID().uuidString
    @State private var saveError: String? = nil
    @State private var showBandPicker = false
    @State private var bandPickerExerciseId: String = ""

    // Exercise countdown (timer-type exercises)
    @State private var exerciseCountdown = SessionCountdown()
    @State private var exerciseSecondsCounted = 0   // stopwatch for a timed exercise with no target
    @State private var stopwatchStartedAt: Date?
    @State private var isExerciseCounting = false
    @State private var exerciseCountdownTask: Task<Void, Never>? = nil

    // Unilateral timer state
    @State private var isTimingLeftSide = true      // which side is currently counting
    @State private var leftSideElapsed: Int = 0     // left duration stored until right finishes
    @State private var isInterSideRest = false      // rest between left and right sides
    @State private var skipNextCountdownStart = false // prevents onChange(isResting) from cancelling right countdown

    // Pause
    @State private var isPaused = ProcessInfo.processInfo.arguments.contains("--ui-testing-start-paused")

    // Video playback
    @State private var videoPlayer: AVQueuePlayer? = nil
    @State private var playerLooper: AVPlayerLooper? = nil

    // Setup timer
    @State private var isInSetup = false
    @State private var setupCountdown = SessionCountdown()

    // Background compensation
    @State private var backgroundedAt: Date?
    @State private var sessionInjuries: [Injury] = []
    @State private var painLogExercise: WorkoutExercise? = nil
    @State private var flaggingExercise: WorkoutExercise? = nil
    @State private var showPainLoggedToast = false
    // The most recent working set, kept reachable for its one-tap reasons after
    // the session has moved on to another exercise.
    @State private var lastWorkingSet: LoggedSetRef? = nil
    /// The logged set open in the inline editor.
    @State private var editingSetID: UUID?
    /// The first workout tour's user while this session shows its callouts,
    /// and the callouts still to show.
    @State private var tourUserID: UUID?
    @State private var tourCallouts: Set<FirstWorkoutTour.Callout> = []

    @Environment(\.scenePhase) private var scenePhase
    @Environment(\.horizontalSizeClass) private var horizontalSizeClass
    @Environment(\.verticalSizeClass) private var verticalSizeClass
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize
    @ScaledMetric(relativeTo: .caption) private var loggedSetLabelWidth: CGFloat = 42

    private var isSideBySide: Bool {
        SessionLayout.isSideBySide(horizontal: horizontalSizeClass, vertical: verticalSizeClass,
                                   typeSize: dynamicTypeSize)
    }

    // MARK: - Derived State

    /// Setting it runs the exercise countdown from that many seconds.
    private var exerciseSecondsRemaining: Int {
        get { exerciseCountdown.secondsRemaining }
        nonmutating set { exerciseCountdown.start(seconds: newValue, now: Date(), isPaused: isPaused) }
    }

    private var setupSecondsRemaining: Int { setupCountdown.secondsRemaining }

    private var currentSlot: WorkoutSlot? {
        slots.indices.contains(currentSlotIndex) ? slots[currentSlotIndex] : nil
    }

    private var current: WorkoutExercise? {
        guard let slot = currentSlot else { return nil }
        switch slot {
        case .single(let ex):
            return ex
        case .superset(_, let members):
            // A side at a time, the member shows and logs the one side due.
            return members.indices.contains(currentMemberIndex)
                ? GroupSideOrder.exercise(members[currentMemberIndex], on: currentGroupSide) : nil
        case .choice(let group, _):
            return slot.selectedChoice(selectedChoices[group.id])
        }
    }

    /// The side the current superset member is on: its left or right in a
    /// group run a side at a time, else both in turn.
    private var currentGroupSide: GroupSideOrder.Side {
        guard case .superset(let group, let members) = currentSlot, members.indices.contains(currentMemberIndex),
              GroupSideOrder.runsPerSide(group, members: members) else { return .both }
        if isRightPass { return .right }
        return GroupSideOrder.logsEachSide(members[currentMemberIndex]) ? .left : .both
    }

    private var currentGroupStep: GroupSideOrder.Step {
        GroupSideOrder.Step(memberIndex: currentMemberIndex, round: currentRound, side: currentGroupSide)
    }

    /// The member and step after the current one in a group run a side at a
    /// time, or nil at its end or in any other slot.
    private var nextPerSideStep: (exercise: WorkoutExercise, step: GroupSideOrder.Step)? {
        guard case .superset(let group, let members) = currentSlot,
              GroupSideOrder.runsPerSide(group, members: members),
              let next = GroupSideOrder.next(after: currentGroupStep, in: GroupSideOrder.steps(group, members: members)),
              members.indices.contains(next.memberIndex) else { return nil }
        return (members[next.memberIndex], next)
    }

    /// The "Round 2 · Left side" detail for a step of a group run a side at a time.
    private func perSideDetail(_ step: GroupSideOrder.Step, rounds: Int) -> String? {
        let round = max(1, rounds) > 1 ? "Round \(step.round)" : nil
        let parts = [round, step.side.title].compactMap { $0 }
        return parts.isEmpty ? nil : parts.joined(separator: " · ")
    }

    /// The session as the Live Activity shows it.
    private var liveActivityState: WorkoutActivityAttributes.ContentState {
        .session(
            exerciseName: current?.displayName ?? workout.name,
            setsLogged: setsLoggedForCurrent,
            plannedSets: current.flatMap { ExerciseExpansion.plannedSetCount($0, superset: currentSuperset) },
            restEndsAt: isResting ? restEndDate : nil
        )
    }

    private var isInSuperset: Bool {
        if case .superset = currentSlot { return true }
        return false
    }

    private var currentSuperset: Superset? {
        if case .superset(let ss, _) = currentSlot { return ss }
        return nil
    }

    private var currentSupersetMembers: [WorkoutExercise] {
        if case .superset(_, let members) = currentSlot { return members }
        return []
    }

    private var isPickingChoice: Bool {
        if case .choice(let group, _) = currentSlot { return selectedChoices[group.id] == nil }
        return false
    }

    /// A movement or family slot opens on a pick step, like a Choose one group. A slot
    /// with no options runs as it is.
    private var isPickingSlot: Bool {
        guard let ex = current else { return false }
        return ex.needsSlotPick && !(ex.options ?? []).isEmpty
    }

    private var setsLoggedForCurrent: Int {
        guard let ex = current else { return 0 }
        return logs[ex.id]?.count ?? 0
    }

    /// Reps-based "set" exercises log an open-ended number of sets — you advance
    /// to the next exercise manually (the forward arrow), with a rest between
    /// sets. Timed/cardio/distance exercises keep their prescribed-set
    /// auto-advance behaviour.
    private func isOpenEndedSets(_ ex: WorkoutExercise) -> Bool {
        ex.exerciseType == "set"
    }

    private var totalSetsLogged: Int {
        logs.values.reduce(0) { $0 + $1.count }
    }

    private var allDone: Bool { currentSlotIndex >= slots.count }

    /// Whether exercises start on the sides the user chose in earlier sessions.
    /// Not a resumed session or a section played from You Lead, which bring
    /// their own, nor a together session, whose steps the whole group shares.
    private var appliesChosenSides: Bool { resuming == nil && embedded == nil && together == nil }

    /// Following the group: the step and rest are the session's.
    private var isTogether: Bool { togetherClient != nil && togetherLink.isFollowing && embedded == nil }

    /// A host control, or a control everyone has, is the user's to use.
    private var canUseHostControls: Bool { !isTogether || togetherClient?.isHost == true }

    // MARK: - Progress counter (every side is a step)

    /// Total exercise-sides across the whole session — the "of Y" in the header.
    /// A unilateral exercise is two steps (left, right); a bilateral one is a
    /// single step. Rounds don't multiply steps — the round is shown separately
    /// in the superset badge, so the counter stays stable across rounds. A choice
    /// group counts as one step until an option is picked, then as that option's
    /// sides, so picking a unilateral alternate grows the total by one.
    private var totalExerciseSteps: Int {
        skipState?.totalUnits(selectedChoiceIDs: selectedChoices)
            ?? slots.reduce(0) { $0 + $1.guidedUnitCount(selectedChoiceIDs: selectedChoices) }
    }

    /// 1-based index of the side currently in progress — the "X" in the header.
    private var currentExerciseStep: Int {
        guidedExerciseStep(
            slots: slots,
            isSlotActive: { isSlotActive(at: $0) },
            currentSlotIndex: currentSlotIndex,
            currentMemberIndex: currentMemberIndex,
            currentExercise: current,
            selectedChoiceIDs: selectedChoices,
            isOnSecondSide: !isTimingLeftSide || isInterSideRest,
            currentSide: currentGroupSide,
            totalUnits: totalExerciseSteps
        )
    }

    private var totalWorkoutSeconds: Int? {
        AppLeadsSessionDuration.totalSeconds(
            setupDuration: workout.setupDuration,
            defaultRestDuration: workout.defaultRestDuration,
            slots: slots,
            isSlotActive: { isSlotActive(at: $0) },
            selectedChoiceIDs: selectedChoices
        )
    }

    private var plannedElapsedSeconds: Int {
        elapsedSeconds + max(0, workout.setupDuration - setupSecondsRemaining)
    }

    private var workoutTimeRemaining: Int? {
        totalWorkoutSeconds.map { max(0, $0 - plannedElapsedSeconds) }
    }

    /// What to show in the progress header during active exercise —
    /// the next set for the same exercise, or the next exercise on the last set.
    private var upNextInProgress: (name: String, detail: String?) {
        guard let slot = currentSlot else { return ("", nil) }
        switch slot {
        case .single(let ex):
            let logged = logs[ex.id]?.count ?? 0
            if isOpenEndedSets(ex) {
                // No fixed set count — the same exercise continues until you skip.
                return (ex.exerciseName, "Set \(logged + 2)")
            }
            let needed = ex.suggestedSets ?? 0
            // Current set is logged+1; next set would be logged+2.
            if needed > 0 && logged + 2 <= needed {
                return (ex.exerciseName, "Set \(logged + 2) of \(needed)")
            } else {
                return nextActiveExercise(after: currentSlotIndex).map { ($0.exerciseName, nil) } ?? ("", nil)
            }
        case .superset(let ss, let members):
            if GroupSideOrder.runsPerSide(ss, members: members) {
                if let next = nextPerSideStep { return (next.exercise.exerciseName, perSideDetail(next.step, rounds: ss.rounds)) }
                return nextActiveExercise(after: currentSlotIndex).map { ($0.exerciseName, nil) } ?? ("", nil)
            }
            let nextMemberIdx = currentMemberIndex + 1
            let effectiveRounds = max(1, ss.rounds)
            if nextMemberIdx < members.count {
                let next = members[nextMemberIdx]
                let detail = effectiveRounds > 1
                    ? "Round \(currentRound) · \(nextMemberIdx + 1) of \(members.count)"
                    : ss.displayName
                return (next.exerciseName, detail)
            }
            if currentRound < effectiveRounds {
                guard let first = members.first else { return ("", nil) }
                return (first.exerciseName, "Round \(currentRound + 1) of \(effectiveRounds)")
            } else {
                return nextActiveExercise(after: currentSlotIndex).map { ($0.exerciseName, nil) } ?? ("", nil)
            }
        case .choice:
            return nextActiveExercise(after: currentSlotIndex).map { ($0.exerciseName, nil) } ?? ("", nil)
        }
    }

    /// The exercise that will be performed after the current rest period —
    /// used to show its photo in the rest overlay.
    private var upNextExerciseDuringRest: WorkoutExercise? {
        guard let slot = currentSlot else { return nil }
        switch slot {
        case .single(let ex):
            if isOpenEndedSets(ex) { return ex }  // unlimited sets — same exercise
            let logged = logs[ex.id]?.count ?? 0
            let needed = ex.suggestedSets ?? 0
            if needed > 0 && logged < needed {
                return ex  // more sets on the same exercise
            }
            return nextActiveExercise(after: currentSlotIndex)
        case .superset(let ss, let members):
            if GroupSideOrder.runsPerSide(ss, members: members) {
                return nextPerSideStep?.exercise ?? nextActiveExercise(after: currentSlotIndex)
            }
            let nextMemberIdx = currentMemberIndex + 1
            if nextMemberIdx < members.count {
                return members[nextMemberIdx]
            }
            if currentRound < max(1, ss.rounds) {
                return members.first
            }
            return nextActiveExercise(after: currentSlotIndex)
        case .choice:
            return nextActiveExercise(after: currentSlotIndex)
        }
    }

    /// What to show in the rest overlay — the next set if the same exercise continues,
    /// or the next exercise once all sets are done.
    private var upNextDuringRest: (name: String, detail: String?) {
        guard let slot = currentSlot else { return ("", nil) }
        switch slot {
        case .single(let ex):
            let logged = logs[ex.id]?.count ?? 0
            if isOpenEndedSets(ex) {
                // Unlimited sets — rest leads into the next set of the same exercise.
                return (ex.exerciseName, "Set \(logged + 1)")
            }
            let needed = ex.suggestedSets ?? 0
            if needed > 0 && logged < needed {
                return (ex.exerciseName, "Set \(logged + 1) of \(needed)")
            } else {
                return nextActiveExercise(after: currentSlotIndex).map { ($0.exerciseName, nil) } ?? ("", nil)
            }
        case .superset(let ss, let members):
            if GroupSideOrder.runsPerSide(ss, members: members) {
                if let next = nextPerSideStep { return (next.exercise.exerciseName, perSideDetail(next.step, rounds: ss.rounds)) }
                return nextActiveExercise(after: currentSlotIndex).map { ($0.exerciseName, nil) } ?? ("", nil)
            }
            let nextMemberIdx = currentMemberIndex + 1
            let effectiveRounds = max(1, ss.rounds)
            if nextMemberIdx < members.count {
                let next = members[nextMemberIdx]
                let detail = effectiveRounds > 1
                    ? "Round \(currentRound) · \(nextMemberIdx + 1) of \(members.count)"
                    : ss.displayName
                return (next.exerciseName, detail)
            }
            if currentRound < effectiveRounds {
                guard let first = members.first else { return ("", nil) }
                return (first.exerciseName, "Round \(currentRound + 1) of \(effectiveRounds)")
            } else {
                return nextActiveExercise(after: currentSlotIndex).map { ($0.exerciseName, nil) } ?? ("", nil)
            }
        case .choice:
            return nextActiveExercise(after: currentSlotIndex).map { ($0.exerciseName, nil) } ?? ("", nil)
        }
    }

    // MARK: - Body

    var body: some View {
        // Embedded, the You Lead session owns the Live Activity; this only updates it.
        screenContent.diagnosticsScreen("AppLeadsMode")
            .onAppear {
                if policy.startsAndEndsLiveActivity {
                    WorkoutLiveActivity.shared.start(workoutName: workout.name, state: liveActivityState)
                } else {
                    WorkoutLiveActivity.shared.update(liveActivityState)
                }
            }
            .onChange(of: liveActivityState) { _, state in WorkoutLiveActivity.shared.update(state) }
            .onChange(of: showCompletion) { _, shown in if shown && policy.startsAndEndsLiveActivity { WorkoutLiveActivity.shared.end() } }
            .onDisappear { if policy.startsAndEndsLiveActivity { WorkoutLiveActivity.shared.end() } }
            .onAppear(perform: loadTourCallouts)
            // A rest that ran out took its callout with it.
            .onChange(of: isResting) { _, resting in
                if !resting, let tourUserID,
                   FirstWorkoutTour.state(for: tourUserID)?.seenCallouts.contains(.rest) == true {
                    dismissTourCallout(.rest)
                }
            }
            .onChange(of: totalSetsLogged) { _, _ in returnToListIfSectionDone() }
            .onChange(of: allDone) { _, done in if done { returnToList() } }
            .onChange(of: logs) { _, logs in
                embedded?.onLogsChanged(logs, awaitingRightSetIDs)
                // A right side done fills in a set rather than adding one.
                returnToListIfSectionDone()
            }
    }

    @ViewBuilder private var screenContent: some View {
        if showCompletion, let log = savedLog {
            WorkoutCompletionView(
                workoutName: workout.name,
                durationSeconds: log.durationSeconds,
                setCount: totalSetsLogged,
                work: slots.flatMap(\.members).flatMap { MusclesWorked.work(for: $0, sets: logs[$0.id] ?? []) },
                badges: EarnedBadge.union([log]),
                summary: SessionSummary.make(
                    exercises: slots.flatMap(\.members),
                    planned: slots.flatMap(\.members).filter { member in initialExercises.contains { $0.id == member.id } },
                    supersets: initialSupersets, logs: logs, weightUnit: weightUnit),
                workoutRootID: workout.rootId,
                savedLogIDs: [log.id],
                records: recordTracker.recordExerciseNames,
                togetherSessionID: log.togetherSessionID.flatMap(UUID.init(uuidString:))
            ) {
                onFinished()
                dismiss()
            }
        } else {
            // The session screen is built in four stages, each erased to
            // AnyView. As one chain its ~60 modifiers nested the view type ~60
            // ModifiedContent levels deep, and resolving that type overflowed
            // the 1 MB main-thread stack on device the moment App Leads opened
            // (build 668, EXC_BAD_ACCESS in the stack guard). Keep each stage
            // well short of that when adding modifiers.
            NavigationStack {
                sessionPlayback(sessionLifecycle(sessionPresentations(sessionStage())))
            }
        }
    }

    /// The workout itself: background, content, overlays, haptics and toolbar.
    @inline(never) private func sessionStage() -> AnyView {
        AnyView(
            ZStack {
                // Looping background video — muted, blurred, pauses during rest/setup
                if let player = videoPlayer {
                    LoopingVideoView(player: player)
                        .ignoresSafeArea()
                        .opacity(0.2)
                        .blur(radius: 8)
                        .allowsHitTesting(false)
                }

                if allDone {
                    allDoneContent
                } else if isResting && isSideBySide {
                    HStack(spacing: 0) {
                        ScrollView {
                            restPanel(.column)
                                .padding()
                        }
                        .containerRelativeFrame(.horizontal) { width, _ in min(width * 0.4, 360) }
                        .background(Color(.secondarySystemBackground))
                        Divider()
                        mainContent
                    }
                } else {
                    mainContent
                }

                if isResting && !isSideBySide {
                    restOverlay
                        .transition(.opacity.animation(.easeInOut(duration: 0.2)))
                }

                if isInSetup {
                    setupOverlay
                        .transition(.opacity.animation(.easeInOut(duration: 0.2)))
                }

                if showPainLoggedToast {
                    VStack {
                        Spacer()
                        Text("Pain logged")
                            .font(.subheadline.bold())
                            .padding(.horizontal, 20)
                            .padding(.vertical, 12)
                            .background(.ultraThinMaterial)
                            .clipShape(Capsule()) // capsule: exempt — a toast
                            .padding(.bottom, 100)
                    }
                    .transition(.opacity)
                }

                if let personalBest = activePersonalBest {
                    VStack {
                        PersonalBestBanner(event: personalBest) {
                            dismissPersonalBest(personalBest)
                        }
                        Spacer()
                    }
                    .transition(.move(edge: .top).combined(with: .opacity))
                }

                // A partner's record: smaller than the user's own card.
                if activePersonalBest == nil, let record = togetherRecord, let session = togetherClient?.session {
                    VStack {
                        Label(TogetherSetLines.recordText(record, in: session), systemImage: "trophy.fill")
                            .font(.subheadline.weight(.semibold))
                            .padding(.horizontal, 16)
                            .padding(.vertical, 10)
                            .background(.ultraThinMaterial, in: Capsule()) // capsule: exempt — a toast
                            .accessibilityIdentifier("togetherPartnerRecord")
                        Spacer()
                    }
                    .padding(.top, 8)
                    .transition(reduceMotion ? .opacity : .move(edge: .top).combined(with: .opacity))
                }
            }
            .animation(Celebration.bannerAnimation(reduceMotion: reduceMotion), value: activePersonalBest?.id)
            .sensoryFeedback(.success, trigger: latestLoggedSetID)
            // A fist bump on the user's own set plays the set haptic.
            .sensoryFeedback(.success, trigger: togetherOwnBumps) { old, new in new > old }
            .sensoryFeedback(.impact(weight: .light), trigger: restTimeRemaining) { _, remaining in
                RestHaptics.ticks(remaining: remaining, isResting: isResting)
            }
            .sensoryFeedback(.success, trigger: restsEnded)
            .restNotificationPermissionAlert(restNotifications)
            .animation(.easeInOut(duration: 0.2), value: isResting)
            .animation(.easeInOut(duration: 0.2), value: isInSetup)
            .animation(.easeInOut(duration: 0.25), value: showPainLoggedToast)
            .navigationTitle(workout.name)
            .bugReportToolbarItem()
            .navigationBarTitleDisplayMode(.inline)
            .toolbar { toolbar }
        )
    }

    /// Dialogs, sheets and alerts the session can raise.
    @inline(never) private func sessionPresentations(_ content: AnyView) -> AnyView {
        AnyView(
            content
            .confirmationDialog("End workout?", isPresented: $showCancelConfirm, titleVisibility: .visible) {
                Button("End Without Saving", role: .destructive) {
                    restTask?.cancel()
                    exerciseCountdownTask?.cancel()
                    WorkoutDraftStore.shared.remove()
                    dismiss()
                }
                Button("Cancel", role: .cancel) {}
            }
            .sheet(isPresented: $showFinishConfirm, onDismiss: finishIfRequested) {
                FinishWorkoutSheet(sessionRPE: $sessionRPE) { finishRequested = true }
            }
            .sheet(isPresented: $showReadinessCheckIn) {
                ReadinessCheckInSheet(checkIn: $readiness)
            }
            .alert("Save Failed", isPresented: Binding(
                get: { saveError != nil },
                set: { if !$0 { saveError = nil } }
            )) {
                Button("Try Again") { finish() }
                Button("Cancel", role: .cancel) {}
            } message: {
                Text(saveError ?? "")
            }
            .sheet(isPresented: $showGymPicker) {
                GymPickerSheet(selectedGymId: $gymId)
            }
            .sheet(item: $slotToChange) { slot in
                SlotPickDrillDownView(slot: slot) { option in
                    pickSlotOption(option, for: slot)
                }
            }
            .sheet(item: $addVersionSlot) { slot in
                if let source = FamilySlotVersions.sourceExerciseId(of: slot) {
                    let names = FamilySlotVersions.sheetNames(of: slot)
                    AddEquipmentVersionView(sourceExerciseId: source, exerciseName: names.exercise,
                                            movementName: names.movement) { outcome in
                        let (updated, pick) = FamilySlotVersions.apply(outcome, to: slot)
                        if let pick {
                            pickSlotOption(pick, for: updated)
                        } else {
                            slotNotice = FamilySlotCopy.existingHidden
                        }
                    }
                }
            }
            .alert(FamilySlotCopy.addVersionTitle, isPresented: Binding(
                get: { slotNotice != nil }, set: { if !$0 { slotNotice = nil } }
            )) {
                Button("OK", role: .cancel) {}
            } message: { Text(slotNotice ?? "") }
            .sheet(item: $posePreviewExercise) { exercise in
                if let pose = exercise.pose {
                    PoseFigurePreviewSheet(pose: pose, name: exercise.displayName)
                }
            }
            .sheet(isPresented: $showNotes) {
                SessionNotesSheet(notes: $sessionNotes)
            }
            .sheet(isPresented: $showBandPicker) {
                BandPickerSheet(
                    brand: inputBinding(for: bandPickerExerciseId).bandBrand,
                    color: inputBinding(for: bandPickerExerciseId).bandColor
                )
            }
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
                    isPersistedExercise: initialExercises.contains { $0.id == exercise.id },
                    onLogged: showPainToast
                )
            }
        )
    }

    /// Startup, timers, video, sounds and scene-phase bookkeeping.
    @inline(never) private func sessionLifecycle(_ content: AnyView) -> AnyView {
        AnyView(
            content
            .task {
                // Raised first so the countdown and video started below
                // hold until the check-in closes.
                if policy.asksReadiness, resuming == nil, ReadinessCheckIn.shouldAsk(enabled: readinessCheckInEnabled) { showReadinessCheckIn = true }
                Task { sessionInjuries = (try? await APIClient.shared.listInjuries()) ?? [] }
                Task {
                    let sets = (try? await APIClient.shared.fetchLatestSetsPerExercise(
                        workoutId: workout.id.isEmpty ? nil : workout.id)) ?? []
                    recentSetsMap = RecentSetsMapper.map(sets)
                    primeInputsFromHistory()
                }
                Task {
                    // Records are optional; logging continues without awards.
                    let records = (try? await APIClient.shared.fetchRecords(
                        workoutId: workout.id.isEmpty ? nil : workout.id)) ?? []
                    recordsMap = RecentSetsMapper.recordsMap(records)
                }
    Task { await loadGymAvailability() }
                // Mark setup as active before building slots so that the
                // onChange(of: current?.id) observer doesn't start the
                // exercise countdown while the setup overlay is showing.
                // A resumed session is past its setup.
                let runsSetup = policy.runsSetup && workout.setupDuration > 0 && resuming == nil
                if runsSetup { isInSetup = true }
                let startingExercises = appliesChosenSides
                    ? initialExercises.map { ExerciseSidesStore.shared.applied(to: $0) } : initialExercises
                slots = Self.buildSlots(exercises: startingExercises, supersets: initialSupersets, sections: sections)
                skipState = GuidedWorkoutSkipState(slots: slots, sections: sections)
                for exercise in startingExercises {
                    inputState[exercise.id] = ExerciseInput().normalized(
                        for: exercise.exerciseType,
                        laterality: exercise.laterality,
                        suggestedDuration: exercise.suggestedDuration
                    )
                }
                correctionBaseline.register(startingExercises)
                if let resuming { restore(resuming) }
                if let embedded { startEmbedded(embedded) }
                if let together, embedded == nil { startTogether(together) }
                updateVideoPlayer(urlString: current?.videoURL)
                if showReadinessCheckIn {
                    while showReadinessCheckIn && !Task.isCancelled {
                        try? await Task.sleep(for: .milliseconds(100))
                    }
                    syncVideoPlayback()
                }
                if runsSetup {
                    await runSetupTimer()
                }
                startGroupSetupIfOwed()
                startExerciseCountdownIfNeeded()
                await runTimer()
            }
    .onChange(of: gymId) { _, _ in Task { await loadGymAvailability() } }
            .onChange(of: togetherClient?.session?.version) { _, _ in
                applyTogether()
                noticeTogetherRecords()
            }
            .onChange(of: togetherClient?.isConnected) { _, connected in
                // 20 seconds with neither stream nor polling: train solo.
                if connected == false { togetherLink = togetherLink.losingConnection() }
            }
            // Not once the log is saved: the draft is gone by then.
            .onChange(of: WorkoutDraftStore.encode(currentDraft)) { _, data in
                guard policy.writesDraft, savedLog == nil, let data else { return }
                WorkoutDraftStore.shared.write(data)
            }
            .onChange(of: current?.id) { oldId, newId in
                if let exercise = current {
                    inputState[exercise.id] = (inputState[exercise.id] ?? ExerciseInput()).normalized(
                        for: exercise.exerciseType,
                        laterality: exercise.laterality,
                        suggestedDuration: exercise.suggestedDuration
                    )
                }
                startGroupSetupIfOwed()
                startExerciseCountdownIfNeeded()
                // Chime when advancing to a different exercise (skip the very
                // first firing when oldId is nil, i.e. session start).
                if oldId != nil && newId != nil {
                    WorkoutSoundPlayer.shared.playNewExerciseChime()
                }
            }
            .onChange(of: restTimeRemaining) { _, remaining in
                // 3-2-1 countdown ticks during the final seconds of rest.
                if isResting && remaining > 0 && remaining <= 3 {
                    WorkoutSoundPlayer.shared.playCountdownTick()
                }
            }
            .onChange(of: exerciseSecondsRemaining) { _, remaining in
                // 3-2-1 countdown ticks at the end of a timer exercise.
                if isExerciseCounting && remaining > 0 && remaining <= 3 {
                    WorkoutSoundPlayer.shared.playCountdownTick()
                }
            }
        )
    }

    /// Video, pause and scene-phase handling. Split from sessionLifecycle:
    /// multi-statement closures type-check with the chain around them, and as
    /// one chain the two exceeded the type checker's budget on newer Xcode
    /// ("unable to type-check this expression in reasonable time").
    @inline(never) private func sessionPlayback(_ content: AnyView) -> AnyView {
        AnyView(
            content
            .onChange(of: current?.videoURL) { _, urlString in
                updateVideoPlayer(urlString: urlString)
            }
            .onChange(of: isResting) { _, resting in
                resting ? videoPlayer?.pause() : syncVideoPlayback()
                if !resting {
                    restEndDate = nil
                    restNotifications.cancel()
                    startExerciseCountdownIfNeeded()
                }
            }
            .onChange(of: isPaused) { _, paused in
                paused ? videoPlayer?.pause() : syncVideoPlayback()
                holdCountdowns(paused)
                guard isResting else { return }
                if paused {
                    restEndDate = nil
                    restNotifications.cancel()
                } else {
                    scheduleRestEnd()
                }
            }
            .onChange(of: isInSetup) { _, inSetup in
                inSetup ? videoPlayer?.pause() : syncVideoPlayback()
            }
            .onAppear { UIApplication.shared.isIdleTimerDisabled = true }
            .onDisappear {
                togetherTask?.cancel()
                // Embedded, the list is still on screen and keeps the device awake.
                if embedded == nil { UIApplication.shared.isIdleTimerDisabled = false }
                // A rest handed back to the list keeps its notification.
                if isResting && !handedBack { restNotifications.cancel() }
            }
            .onChange(of: scenePhase) { _, phase in
                switch phase {
                case .background:
                    backgroundedAt = Date()
                case .active:
                    if let bg = backgroundedAt, !isPaused {
                        addTimeAway(since: bg)
                        backgroundedAt = nil
                    }
                    resyncCountdowns()
                    // Resync the rest with the wall clock; the countdown
                    // finishes it on its next tick if it ran out meanwhile.
                    if isResting, !isPaused, let restEndDate {
                        restTimeRemaining = max(0, Int(restEndDate.timeIntervalSinceNow))
                    }
                default:
                    break
                }
            }
        )
    }

    // MARK: - Main Content

    private var mainContent: some View {
        VStack(spacing: 0) {
            ScrollView {
                VStack(alignment: .leading, spacing: 20) {
                    progressHeader
                    if togetherClient != nil && embedded == nil {
                        togetherHeader
                    }
                    if lastWorkingSet.map({ $0.exerciseID != current?.id }) ?? false {
                        lastSetActions
                    }
                    if isPickingChoice {
                        choicePicker
                    } else if isPickingSlot, let ex = current {
                        slotPicker(ex)
                    } else if let ex = current {
                        exerciseCard(ex)
                    }
                    if canReopenChoice, case .choice(let group, _) = currentSlot {
                        Button {
                            reopenChoice()
                        } label: {
                            Label("Pick another option", systemImage: "checklist")
                        }
                        .buttonStyle(.bordered)
                        .accessibilityIdentifier("choice-change-\(group.id)")
                    }
                }
                .padding()
                .padding(.bottom, 80)
            }
            .scrollDismissesKeyboard(.interactively)

            actionBar
                .background(.bar)
        }
    }

    private var progressHeader: some View {
        VStack(alignment: .leading, spacing: 8) {
            if let totalWorkoutSeconds, let workoutTimeRemaining {
                HStack {
                    Spacer()
                    HStack(spacing: 4) {
                        Image(systemName: isPaused ? "pause.fill" : "timer")
                            .font(.caption)
                        Text(formatTime(workoutTimeRemaining))
                            .font(.caption.monospacedDigit().bold())
                            .contentTransition(.numericText())
                            .animation(.default, value: workoutTimeRemaining)
                            .accessibilityIdentifier("workoutTimeRemaining")
                    }
                    .foregroundStyle(isPaused ? Color.Theme.warning : .primary)
                    Spacer()
                }

                ProgressView(
                    value: Double(plannedElapsedSeconds),
                    total: Double(max(totalWorkoutSeconds, 1))
                )
                .tint(Color.Theme.accent)
            }

            let stepLayout = SessionLayout.stacksControls(typeSize: dynamicTypeSize)
                ? AnyLayout(VStackLayout(alignment: .leading, spacing: 4))
                : AnyLayout(HStackLayout())
            stepLayout {
                Text("Exercise \(currentExerciseStep) of \(totalExerciseSteps)")
                    .font(.caption)
                    .foregroundStyle(.secondary)
                    .accessibilityIdentifier("exerciseProgress")
                Spacer()
                HStack(spacing: 4) {
                    Image(systemName: "clock")
                        .font(.caption)
                    Text(formatTime(elapsedSeconds))
                        .font(.caption.monospacedDigit())
                        .accessibilityIdentifier("elapsedTime")
                }
                .foregroundStyle(.secondary)
            }

            // Up next — shows next set for same exercise, or next exercise on last set
            let (upNextName, upNextDetail) = upNextInProgress
            if !upNextName.isEmpty {
                let upNextLayout = SessionLayout.stacksControls(typeSize: dynamicTypeSize)
                    ? AnyLayout(VStackLayout(alignment: .leading, spacing: 2))
                    : AnyLayout(HStackLayout(spacing: 4))
                upNextLayout {
                    Text("Up next:")
                        .font(.caption)
                        .foregroundStyle(.secondary)
                    Text(upNextName)
                        .font(.caption.bold())
                        .foregroundStyle(.secondary)
                        .lineLimit(SessionLayout.previewLineLimit(1, typeSize: dynamicTypeSize))
                    if let detail = upNextDetail {
                        Text("· \(detail)")
                            .font(.caption)
                            .foregroundStyle(.secondary)
                            .lineLimit(SessionLayout.previewLineLimit(1, typeSize: dynamicTypeSize))
                    }
                }
            }
        }
    }

    private func exerciseCard(_ ex: WorkoutExercise) -> some View {
        VStack(alignment: .leading, spacing: 16) {

            // Superset badge
            if isInSuperset, case .superset(let ss, let members) = currentSlot {
                let effectiveRounds = max(1, ss.rounds)
                let badgeLayout = SessionLayout.stacksControls(typeSize: dynamicTypeSize)
                    ? AnyLayout(VStackLayout(alignment: .leading, spacing: 2))
                    : AnyLayout(HStackLayout(spacing: 6))
                badgeLayout {
                    Label(ss.displayName, systemImage: "arrow.triangle.2.circlepath")
                        .font(.caption.bold())
                    if effectiveRounds > 1 {
                        Text("· Round \(currentRound) of \(effectiveRounds), \(currentMemberIndex + 1) of \(members.count)")
                            .font(.caption)
                            .foregroundStyle(.secondary)
                    } else {
                        Text("· \(currentMemberIndex + 1) of \(members.count)")
                            .font(.caption)
                            .foregroundStyle(.secondary)
                    }
                }
                .foregroundStyle(Color.Theme.accent)
            }

            // Name + set counter. At accessibility sizes the name drops below
            // the figure and buttons; beside them it had a column too narrow
            // for one word.
            if SessionLayout.stacksControls(typeSize: dynamicTypeSize) {
                VStack(alignment: .leading, spacing: 8) {
                    HStack(alignment: .top) {
                        PoseFigureCardButton(pose: ex.pose, name: ex.displayName) { posePreviewExercise = ex }
                        Spacer()
                        exerciseHeaderButtons(ex)
                    }
                    exerciseTitleBlock(ex)
                }
            } else {
                HStack(alignment: .top) {
                    PoseFigureCardButton(pose: ex.pose, name: ex.displayName) { posePreviewExercise = ex }
                    exerciseTitleBlock(ex)
                    Spacer()
                    exerciseHeaderButtons(ex)
                }
            }

            // Shared per-set prescription block (see SuggestedSetsView). Hidden for
            // auto-timed exercises, which already show a full-screen countdown.
            if let perSets = ex.sets, !perSets.isEmpty, ex.timedTarget == nil {
                SuggestedSetsView(sets: perSets)
            }

            // Exercise photo — capped at 200pt so the timer/input stays on screen
            if ex.hasPhoto,
               let url = URL(string: AuthKit.config.apiBaseURL + "/workout-exercises/\(ex.id)/photo") {
                AuthenticatedAsyncImage(url: url) { image in
                    image.resizable()
                            .scaledToFit()
                            .frame(maxWidth: .infinity, maxHeight: 200)
                            .clipShape(RoundedRectangle(cornerRadius: 10))
                } placeholder: {
                    Color.secondary.opacity(0.1)
                        .frame(height: 160)
                        .clipShape(RoundedRectangle(cornerRadius: 10))
                        .overlay(ProgressView())
                }
            }

            // Video link
            if let videoURL = ex.videoURL, !videoURL.isEmpty, let url = URL(string: videoURL) {
                Link(destination: url) {
                    Label("Watch Video", systemImage: "play.circle.fill")
                        .frame(maxWidth: .infinity)
                }
                .buttonStyle(.bordered)
                .controlSize(.small)
            } else if let url = ex.youtubeSearchURL {
                Link(destination: url) {
                    Label("Search on YouTube", systemImage: "play.rectangle")
                        .frame(maxWidth: .infinity)
                }
                .buttonStyle(.bordered)
                .controlSize(.small)
            }

            // Coach notes
            if let notes = ex.notes, !notes.isEmpty {
                Text(notes)
                    .font(.subheadline)
                    .foregroundStyle(.secondary)
                    .padding(10)
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .background(Color(.tertiarySystemFill))
                    .clipShape(RoundedRectangle(cornerRadius: 8))
            }

            // Logged sets for this exercise
            if let logged = logs[ex.id], !logged.isEmpty {
                // Tap a set to edit it in place, swipe it away to delete.
                VStack(spacing: 6) {
                    ForEach(Array(logged.enumerated()), id: \.element.id) { i, set in
                        if editingSetID == set.id {
                            LoggedSetEditor(
                                set: set, exercise: ex, focus: $focusedInput,
                                onSave: { input in
                                    editSet(set.id, input: input, for: ex)
                                    editingSetID = nil
                                },
                                onCancel: { editingSetID = nil },
                                onDelete: {
                                    editingSetID = nil
                                    deleteSet(set.id, for: ex)
                                }
                            )
                        } else {
                            SwipeToDeleteRow(onDelete: { deleteSet(set.id, for: ex) }) {
                                loggedSetRow(index: i, set: set, exercise: ex)
                                    .contentShape(Rectangle())
                                    .onTapGesture { editingSetID = set.id }
                                    .background(Color.Theme.surface)
                            }
                        }
                    }
                }
                .padding(10)
                .background(Color.Theme.surface)
                .clipShape(RoundedRectangle(cornerRadius: 8))
            }

            // Input
            Divider()
            if ex.timedTarget == nil {
                HStack {
                    Text("Log set \(setsLoggedForCurrent + 1)")
                        .font(.caption)
                        .foregroundStyle(.secondary)
                    Spacer()
                }
            }
            inputRow(for: ex)

            // Session note for this exercise
            Divider()
            VStack(alignment: .leading, spacing: 4) {
                Label("Session Note", systemImage: "note.text")
                    .font(.caption.bold())
                    .foregroundStyle(.secondary)
                let noteBinding = Binding(
                    get: { exerciseNotes[ex.id] ?? "" },
                    set: { exerciseNotes[ex.id] = $0 }
                )
                let hint = "Pain, feedback, anything"
                let hintAbove = SessionLayout.showsHintAboveField(typeSize: dynamicTypeSize)
                if hintAbove {
                    Text(hint)
                        .font(.subheadline)
                        .foregroundStyle(.secondary)
                        .fixedSize(horizontal: false, vertical: true)
                        .accessibilityIdentifier("sessionNoteHint")
                }
                TextField(hintAbove ? "" : hint, text: noteBinding, axis: .vertical)
                    .font(.subheadline)
                    .lineLimit(2...4)
                    .textFieldStyle(.roundedBorder)
                    .accessibilityLabel("Session Note")
                    .accessibilityIdentifier("sessionNoteField")
                    .focused($focusedInput, equals: SetInputFocus(exerciseID: ex.id, field: .note))
            }

            // Form cues / instructions — kept at the bottom of the card so a long
            // list doesn't push the timer and set inputs off the bottom of the
            // screen mid-set. Reference material, lowest priority while training.
            if let steps = ex.movementInstructions, !steps.isEmpty {
                VStack(alignment: .leading, spacing: 8) {
                    Label("Instructions", systemImage: "list.number")
                        .font(.caption.bold())
                        .foregroundStyle(Color.Theme.accent)
                    ForEach(Array(steps.enumerated()), id: \.offset) { i, step in
                        HStack(alignment: .top, spacing: 8) {
                            Text("\(i + 1).")
                                .font(.subheadline.bold())
                                .foregroundStyle(Color.Theme.accent)
                                .frame(width: 22, alignment: .leading)
                            Text(step)
                                .font(.subheadline)
                                .foregroundStyle(.secondary)
                        }
                    }
                }
                .padding(10)
                .frame(maxWidth: .infinity, alignment: .leading)
                .cardStyle(.tinted(Color.Theme.accent), radius: Theme.Radius.small)
            } else if let movementNotes = ex.movementNotes, !movementNotes.isEmpty {
                VStack(alignment: .leading, spacing: 4) {
                    Label("Form Cues", systemImage: "lightbulb.fill")
                        .font(.caption.bold())
                        .foregroundStyle(Color.Theme.accent)
                    Text(movementNotes)
                        .font(.subheadline)
                        .foregroundStyle(.secondary)
                }
                .padding(10)
                .frame(maxWidth: .infinity, alignment: .leading)
                .cardStyle(.tinted(Color.Theme.accent), radius: Theme.Radius.small)
            }
        }
        .padding()
        .cardStyle()
    }

    private func exerciseTitleBlock(_ ex: WorkoutExercise) -> some View {
        VStack(alignment: .leading, spacing: 4) {
            ExerciseTitle(name: ex.displayName)
            if let gymName = unavailableGymName(for: ex) { GymAvailabilityBadge(gymName: gymName) }

            SectionBadge(
                section: ex.section,
                name: sections.first { $0.id == ex.sectionId }?.name ?? ex.section.capitalized
            )

            let setLabel: String = {
                if isInSuperset, let ss = currentSuperset {
                    return "Round \(currentRound) of \(max(1, ss.rounds))"
                }
                // Open-ended "set" exercises log as many sets as you like —
                // no fixed target; advance with the forward arrow when done.
                if !isOpenEndedSets(ex), let s = ex.suggestedSets {
                    return "Set \(setsLoggedForCurrent + 1) of \(s)"
                }
                return "Set \(setsLoggedForCurrent + 1)"
            }()
            Text(setLabel)
                .font(.subheadline.monospacedDigit())
                .foregroundStyle(Color.Theme.accent)

            if !ex.summaryLine.isEmpty {
                Text(ex.summaryLine)
                    .font(Theme.TypeScale.number)
            }
        }
    }

    @ViewBuilder
    private func exerciseHeaderButtons(_ ex: WorkoutExercise) -> some View {
        if !sessionInjuries.isEmpty {
            Button { painLogExercise = ex } label: {
                Image(systemName: "bolt.heart")
                    .foregroundStyle(.secondary)
            }
            .buttonStyle(.plain)
        }
        if ExerciseFlagging.exerciseId(toFlag: ex) != nil {
            Button { flaggingExercise = ex } label: {
                Image(systemName: "flag")
                    .foregroundStyle(.secondary)
            }
            .buttonStyle(.plain)
            .accessibilityLabel("Flag exercise")
        }
        // Tap to correct a wrong laterality guess, or pin one side.
        LateralityButton(
            laterality: Binding(get: { ex.laterality }, set: { setLaterality($0, for: ex) }),
            allowsSingleSide: true
        )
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

    private var choicePicker: some View {
        Group {
            if case .choice(let group, let options) = currentSlot {
                VStack(alignment: .leading, spacing: 16) {
                    Label(group.displayName, systemImage: "checklist")
                        .font(.title2.bold())
                    Text("Pick one exercise")
                        .font(.subheadline)
                        .foregroundStyle(.secondary)
                    ForEach(options) { option in
                        Button {
                            clearSkipUndo()
                            selectedChoices[group.id] = option.id
                            currentMemberIndex = 0
                            startExerciseCountdownIfNeeded()
                        } label: {
                            HStack {
                                VStack(alignment: .leading, spacing: 4) {
                                    Text(option.slotTitle ?? option.displayName).font(.headline)
                                    if !choicePrescription(option).isEmpty {
                                        Text(choicePrescription(option)).font(Theme.TypeScale.number)
                                    }
                                }
                                Spacer()
                                Image(systemName: "chevron.right")
                            }
                            .padding()
                            .cardStyle()
                        }
                        .buttonStyle(.plain)
                    }
                }
            }
        }
    }

    /// The pick step for a slot: a tier 1–2 slot's suggestion with Shuffle
    /// and Change, or a family slot's equipment with each one's load
    /// and a last row that adds an equipment version, the server's
    /// preselection marked.
    private func slotPicker(_ slot: WorkoutExercise) -> some View {
        VStack(alignment: .leading, spacing: 16) {
            Label(slot.slotSubtitle ?? slot.displayName, systemImage: AppIcon.movement.systemImage)
                .font(.title2.bold())
            Text(slot.isFamilySlot ? FamilySlotCopy.pickPrompt : SlotSuggestionCopy.pickPrompt)
                .font(.subheadline)
                .foregroundStyle(.secondary)
            if SlotSuggestionCard.applies(to: slot) {
                suggestionPick(slot)
            } else if slot.isFamilySlot {
                ForEach(slot.options ?? []) { option in
                    slotOptionRow(option, for: slot)
                }
                Button {
                    addVersionSlot = slot
                } label: {
                    Label(FamilySlotCopy.addVersionRow, systemImage: "plus")
                        .frame(maxWidth: .infinity, alignment: .leading)
                        .padding()
                        .cardStyle()
                }
                .buttonStyle(.plain)
                .accessibilityIdentifier("slot-add-version-\(slot.id)")
            }
        }
    }

    /// A tier 1–2 slot's pick step: the suggestion, to do as is,
    /// with Shuffle for the next one and Change to drill down to any option.
    @ViewBuilder
    private func suggestionPick(_ slot: WorkoutExercise) -> some View {
        if let suggested = SlotSuggestionCard.suggestedOption(for: slot, shuffled: shuffledSuggestion[slot.id]) {
            Button {
                pickSlotOption(suggested, for: slot)
            } label: {
                HStack {
                    VStack(alignment: .leading, spacing: 4) {
                        Text(SlotSuggestionCard.title(of: suggested)).font(.headline)
                        Text(SlotSuggestionCopy.suggested)
                            .font(.subheadline)
                            .foregroundStyle(.secondary)
                    }
                    Spacer()
                    Image(systemName: "chevron.right")
                }
                .padding()
                .cardStyle()
            }
            .buttonStyle(.plain)
            .accessibilityIdentifier("slot-option-\(suggested.exerciseId)")
            Menu {
                ForEach(SlotEquipmentChoices.choices(for: suggested, in: slot)) { option in
                    Button {
                        pickSlotOption(option, for: slot)
                    } label: {
                        Label(MovementSlotPicker.equipmentLabel(option),
                              systemImage: option.exerciseId == suggested.exerciseId ? "checkmark.circle.fill" : "circle")
                    }
                }
                Divider()
                Button {
                    // Copy name and movement from the suggestion on screen,
                    // which a Shuffle may have moved off the preselection.
                    // FamilySlotVersions.sourceExerciseId reads chosen first.
                    addVersionSlot = slot.resolvingSlot(choosing: suggested)
                } label: {
                    Label(FamilySlotCopy.addVersionRow, systemImage: "plus")
                }
            } label: {
                Label("\(SlotSuggestionCopy.equipmentMenu): \(MovementSlotPicker.equipmentLabel(suggested))",
                      systemImage: "dumbbell")
            }
            .accessibilityIdentifier("slot-equipment-\(slot.id)")
            HStack {
                Button {
                    shuffle(slot, current: suggested.exerciseId)
                } label: {
                    Label(SlotSuggestionCopy.shuffle, systemImage: "shuffle")
                }
                .disabled(shufflingSlotID == slot.id || (slot.options?.count ?? 0) < 2)
                .accessibilityIdentifier("slot-shuffle-\(slot.id)")
                Spacer()
                Button {
                    slotToChange = slot
                } label: {
                    Label(SlotSuggestionCopy.change, systemImage: "list.bullet.indent")
                }
                .accessibilityIdentifier("slot-change-\(slot.id)")
            }
            .buttonStyle(.bordered)
        }
    }

    /// Asks the server for the next suggestion, leaving out what this round
    /// has shown, and offers it.
    private func shuffle(_ slot: WorkoutExercise, current: String) {
        let exclude = SlotShuffle.exclude(shown: shuffleShown[slot.id] ?? [], current: current)
        shufflingSlotID = slot.id
        Task {
            let picked = try? await APIClient.shared.suggestSlotExercise(exerciseId: slot.id, exclude: exclude)
            await MainActor.run {
                shufflingSlotID = nil
                guard let picked, slot.options?.contains(where: { $0.exerciseId == picked }) == true else { return }
                shuffleShown[slot.id] = SlotShuffle.shown(afterExcluding: exclude, picked: picked)
                shuffledSuggestion[slot.id] = picked
            }
        }
    }

    private func slotOptionRow(_ option: MovementSlotOption, for slot: WorkoutExercise) -> some View {
        Button {
            pickSlotOption(option, for: slot)
        } label: {
            HStack {
                VStack(alignment: .leading, spacing: 4) {
                    Text(MovementSlotPicker.rowTitle(option, in: slot, setIndex: logs[slot.id]?.count ?? 0)).font(.headline)
                    if option.exerciseId == slot.selectedExerciseId {
                        Text("Last done or suggested")
                            .font(.subheadline)
                            .foregroundStyle(.secondary)
                    }
                }
                Spacer()
                Image(systemName: option.exerciseId == slot.selectedExerciseId ? "checkmark.circle.fill" : "chevron.right")
            }
            .padding()
            .cardStyle()
        }
        .buttonStyle(.plain)
        .accessibilityIdentifier("slot-option-\(option.exerciseId)")
    }

    /// Seeds each exercise's inputs from its last logged set once history
    /// arrives, as You-lead mode's `primeInput` does. The `.task` above seeded
    /// them blank, so until this ran App-leads opened every set empty however
    /// often the exercise had been done. An exercise the user has already
    /// typed into or logged keeps what it has; an unpicked slot is primed by
    /// `pickSlotOption` when it's picked.
    private func primeInputsFromHistory() {
        let exercises = slots.isEmpty ? initialExercises : slots.flatMap(\.members)
        for exercise in exercises where !exercise.needsSlotPick {
            let primed = SessionInputPriming.primed(
                inputState[exercise.id] ?? ExerciseInput(),
                from: SlotSuggestionPrefill.lastLogged(for: exercise, in: recentSetsMap),
                for: exercise, loggedCount: logs[exercise.id]?.count ?? 0, weightUnit: weightUnit
            )
            if let primed { inputState[exercise.id] = primed }
        }
    }

    /// Runs the current slot as `option` for the rest of the session, with the
    /// weight pre-filled from that equipment's load.
    private func pickSlotOption(_ option: MovementSlotOption, for slot: WorkoutExercise) {
        guard slots.indices.contains(currentSlotIndex) else { return }
        clearSkipUndo()
        let resolved = slot.resolvingSlot(choosing: option)
        let picked = together == nil ? ExerciseSidesStore.shared.applied(to: resolved) : resolved
        slots[currentSlotIndex] = slots[currentSlotIndex].replacingMember(picked)
        skipState?.replaceSlot(at: currentSlotIndex, with: slots[currentSlotIndex])
        var input = inputState[picked.id] ?? ExerciseInput(weightUnit: weightUnit)
        input.weightText = MovementSlotPrefill.weightText(
            for: picked, setIndex: logs[picked.id]?.count ?? 0, weightUnit: weightUnit,
            lastLogged: SlotSuggestionPrefill.lastLogged(for: picked, in: recentSetsMap).map(picked.shown)
        )
        input.weightUnit = weightUnit
        if input.repsText.isEmpty, let reps = picked.sets?.first?.repsLo {
            input.repsText = String(reps)
        }
        inputState[picked.id] = input.normalized(
            for: picked.exerciseType,
            laterality: picked.laterality,
            suggestedDuration: picked.suggestedDuration
        )
        startExerciseCountdownIfNeeded()
    }

    @ViewBuilder
    private func loggedSetRow(index i: Int, set: LoggedSet, exercise ex: WorkoutExercise) -> some View {
        if workoutLoggedSetStacksDescription(at: dynamicTypeSize) {
            // The check sits outside the column so the description lines up under "Set N".
            HStack(alignment: .firstTextBaseline, spacing: 6) {
                loggedSetCheck(set)
                VStack(alignment: .leading, spacing: 4) {
                    HStack(spacing: 6) {
                        loggedSetLabel(i)
                        Spacer()
                        loggedSetActions(set, exercise: ex)
                    }
                    loggedSetDescription(set, exercise: ex)
                }
            }
        } else {
            HStack(spacing: 6) {
                loggedSetCheck(set)
                loggedSetLabel(i)
                loggedSetDescription(set, exercise: ex)
                Spacer()
                loggedSetActions(set, exercise: ex)
            }
        }
    }

    private func loggedSetCheck(_ set: LoggedSet) -> some View {
        SetLoggedCheck(bounces: Celebration.bouncesCheck(
            setID: set.id, latestLoggedSetID: latestLoggedSetID, reduceMotion: reduceMotion))
            .font(.caption)
    }

    private func loggedSetLabel(_ i: Int) -> some View {
        Text("Set \(i + 1)")
            .font(.caption.bold())
            .foregroundStyle(.secondary)
            .lineLimit(1)
            .fixedSize()
            .frame(minWidth: loggedSetLabelWidth, alignment: .leading)
            .accessibilityIdentifier("loggedSetLabel")
    }

    private func loggedSetDescription(_ set: LoggedSet, exercise ex: WorkoutExercise) -> some View {
        Text(setDescription(set, exercise: ex))
            .font(.caption)
            .foregroundStyle(.secondary)
            .fixedSize(horizontal: false, vertical: true)
            .accessibilityIdentifier("loggedSetDescription")
            // No button trait: it would turn the text into a button for UI tests and automated QA.
            .accessibilityHint("Edits this set")
    }

    @ViewBuilder
    private func loggedSetActions(_ set: LoggedSet, exercise ex: WorkoutExercise) -> some View {
        if set.asksWhyShort {
            WhyShortChipView(set: set) { reason in
                toggleTerminationReason(reason, for: LoggedSetRef(exerciseID: ex.id, setID: set.id))
            }
        }
        if set.isWorking {
            SetQuickActions(set: set) { reason in
                toggleTerminationReason(reason, for: LoggedSetRef(exerciseID: ex.id, setID: set.id))
            }
        }
    }

    @ViewBuilder
    private func inputRow(for ex: WorkoutExercise) -> some View {
        let input = inputBinding(for: ex.id)
        let isBand = ex.resistanceType == "band"
        let isUnilateral = ex.logsEachSide
        let isTimerWithDuration = ex.timedTarget != nil
        let focusKey = { (field: SetInputFocus.Field) in SetInputFocus(exerciseID: ex.id, field: field) }

        VStack(spacing: 8) {
            if let side = ex.laterality.sideName {
                Text(side)
                    .font(.caption.bold())
                    .foregroundStyle(Color.Theme.accent)
            }
            switch ex.exerciseType {
            case "timer", "cardio":
                if let duration = ex.timedTarget {
                    VStack(spacing: 12) {
                        if ex.exerciseType == "cardio", let cardio = ex.cardio, cardio.modality != "any" {
                            Text(cardioModalityLabel(cardio.modality))
                                .font(.subheadline)
                                .foregroundStyle(.secondary)
                        }
                        if isUnilateral {
                            Text(isTimingLeftSide ? "Left side" : "Right side")
                                .font(.caption.bold())
                                .foregroundStyle(Color.Theme.accent)
                        }
                        Text(formatTime(exerciseSecondsRemaining))
                            .font(.system(size: 64, weight: .bold, design: .monospaced))
                            .contentTransition(.numericText())
                            .animation(.default, value: exerciseSecondsRemaining)
                        ProgressView(
                            value: Double(max(0, duration - exerciseSecondsRemaining)),
                            total: Double(duration)
                        )
                        .tint(Color.Theme.accent)
                    }
                    .frame(maxWidth: .infinity)
                    .padding(.vertical, 8)
                } else {
                    VStack(spacing: 12) {
                        if isExerciseCounting {
                            if isUnilateral {
                                Text(isTimingLeftSide ? "Left side" : "Right side")
                                    .font(.caption.bold())
                                    .foregroundStyle(Color.Theme.accent)
                            }
                            Text(formatTime(exerciseSecondsCounted))
                                .font(.system(size: 64, weight: .bold, design: .monospaced))
                                .contentTransition(.numericText())
                                .animation(.default, value: exerciseSecondsCounted)
                                .accessibilityLabel("Stopwatch")
                                .accessibilityValue(formatTime(exerciseSecondsCounted))
                                .accessibilityIdentifier("stopwatch")
                        }
                        // While the stopwatch runs, the empty field previews the
                        // seconds Log Time will enter, so the box never reads as
                        // something the user has to fill in by hand.
                        let typedDuration = GuidedTimedSet.hasTypedDuration(input.wrappedValue.durationText)
                        HStack(spacing: 8) {
                            TextField(isExerciseCounting ? String(exerciseSecondsCounted)
                                        : SessionLayout.fieldPlaceholder("Duration", typeSize: dynamicTypeSize),
                                      text: input.durationText)
                                .keyboardType(.numberPad)
                                .textFieldStyle(.roundedBorder)
                                .multilineTextAlignment(.center)
                                .accessibilityLabel("Duration in seconds")
                                .accessibilityIdentifier("durationField")
                                .focused($focusedInput, equals: focusKey(.duration))
                            Text("sec")
                                .foregroundStyle(.secondary)
                                .fixedSize()
                                .frame(minWidth: 32)
                        }
                        if isExerciseCounting {
                            Text(typedDuration
                                 ? "Log Set logs the time you typed."
                                 : "Log Time logs the stopwatch. Type a time to log that instead.")
                                .font(.caption)
                                .foregroundStyle(.secondary)
                                .multilineTextAlignment(.center)
                                .accessibilityIdentifier("stopwatchHint")
                        }
                    }
                    .frame(maxWidth: .infinity)
                }
            case "distance":
                if isUnilateral {
                    VStack(spacing: 6) {
                        HStack(spacing: 8) {
                            SideLabel("L")
                            TextField(SessionLayout.fieldPlaceholder("Distance", typeSize: dynamicTypeSize), text: input.distanceText)
                                .keyboardType(.decimalPad)
                                .textFieldStyle(.roundedBorder)
                                .focused($focusedInput, equals: focusKey(.distance))
                                .accessibilityLabel("Distance")
                            Text(ex.distanceUnit ?? "m").foregroundStyle(.secondary).fixedSize().frame(minWidth: 32)
                        }
                        HStack(spacing: 8) {
                            SideLabel("R")
                            TextField(SessionLayout.fieldPlaceholder("Distance", typeSize: dynamicTypeSize), text: input.distanceRightText)
                                .keyboardType(.decimalPad)
                                .textFieldStyle(.roundedBorder)
                                .focused($focusedInput, equals: focusKey(.distanceRight))
                                .accessibilityLabel("Distance")
                            Text(ex.distanceUnit ?? "m").foregroundStyle(.secondary).fixedSize().frame(minWidth: 32)
                        }
                    }
                } else {
                    HStack(spacing: 8) {
                        TextField(SessionLayout.fieldPlaceholder("Distance", typeSize: dynamicTypeSize), text: input.distanceText)
                            .keyboardType(.decimalPad)
                            .textFieldStyle(.roundedBorder)
                            .focused($focusedInput, equals: focusKey(.distance))
                            .accessibilityLabel("Distance")
                        Text(ex.distanceUnit ?? "m")
                            .foregroundStyle(.secondary)
                            .fixedSize()
                            .frame(minWidth: 32)
                    }
                }
            default:
                if isBand {
                    VStack(spacing: 8) {
                        Button {
                            bandPickerExerciseId = ex.id
                            showBandPicker = true
                        } label: {
                            HStack(spacing: 6) {
                                let brand = input.wrappedValue.bandBrand
                                let color = input.wrappedValue.bandColor
                                Circle()
                                    .fill(bandSwatchColor(brand: brand, color: color))
                                    .frame(width: 16, height: 16)
                                Text(color.isEmpty ? "Pick band" : "\(brand) · \(color)")
                                    .font(.subheadline)
                                    .foregroundStyle(.primary)
                                Spacer()
                                Image(systemName: "chevron.down")
                                    .font(.caption2)
                                    .foregroundStyle(.secondary)
                            }
                            .padding(.horizontal, 10)
                            .padding(.vertical, 8)
                            .background(Color(.tertiarySystemFill))
                            .clipShape(RoundedRectangle(cornerRadius: 8))
                        }
                        .buttonStyle(.plain)
                        repsOnlyInput(input, exerciseID: ex.id, isUnilateral: isUnilateral)
                    }
                } else if !ex.logsWeight {
                    repsOnlyInput(input, exerciseID: ex.id, isUnilateral: isUnilateral)
                } else {
                    WeightedSetInput(input: input, isUnilateral: isUnilateral,
                                     weightUnit: weightUnit,
                                     weightStep: SetQuickFill.weightStep(unit: weightUnit, weightType: ex.weightType,
                                                                         pairTotal: ex.showsDumbbellTotal),
                                     repsPlaceholder: ex.suggestedReps.map(String.init) ?? "Reps",
                                     weightType: ex.weightType,
                                     pairTotal: ex.showsDumbbellTotal,
                                     exerciseID: ex.id, focus: $focusedInput)
                }
            }

            // Reps in reserve (optional, 0–5+), always on screen except while a timer
            // runs the set. Cleared after every logged set.
            if !isTimerWithDuration {
                VStack(alignment: .leading, spacing: 6) {
                    RIRExplainer()
                    if isUnilateral {
                        RIRSegmentedControl(selection: input.rir, side: "L")
                        RIRSegmentedControl(selection: input.rirRight, side: "R")
                    } else {
                        RIRSegmentedControl(selection: input.rir)
                    }
                }
            }
        }
    }

    /// The reps fields of a set logged without a weight (bodyweight or a band):
    /// an L and an R row when the exercise logs each side, one row otherwise.
    @ViewBuilder
    private func repsOnlyInput(_ input: Binding<ExerciseInput>, exerciseID: String, isUnilateral: Bool) -> some View {
        let focusKey = { (field: SetInputFocus.Field) in SetInputFocus(exerciseID: exerciseID, field: field) }
        if isUnilateral {
            // At accessibility sizes the stepper drops below each
            // side's field, which beside it had no width left.
            let sideLayout = SessionLayout.stacksControls(typeSize: dynamicTypeSize)
                ? AnyLayout(VStackLayout(alignment: .leading, spacing: 6))
                : AnyLayout(HStackLayout(spacing: 8))
            VStack(spacing: 6) {
                sideLayout {
                    HStack(spacing: 8) {
                        SideLabel("L")
                        TextField("Reps", text: input.leftRow(.reps))
                            .keyboardType(.numberPad)
                            .textFieldStyle(.roundedBorder)
                            .focused($focusedInput, equals: focusKey(.reps))
                            .accessibilityIdentifier("repsField")
                        Text("reps").foregroundStyle(.secondary)
                    }
                    QuickStepper(text: input.leftRow(.reps), noun: "reps",
                                 step: Double(SetQuickFill.repsStep), side: "L")
                }
                sideLayout {
                    HStack(spacing: 8) {
                        SideLabel("R")
                        TextField("Reps", text: input.rightRow(.reps))
                            .keyboardType(.numberPad)
                            .textFieldStyle(.roundedBorder)
                            .focused($focusedInput, equals: focusKey(.repsRight))
                        Text("reps").foregroundStyle(.secondary)
                    }
                    QuickStepper(text: input.rightRow(.reps), noun: "reps",
                                 step: Double(SetQuickFill.repsStep), side: "R")
                }
            }
        } else {
            HStack(spacing: 8) {
                TextField("Reps", text: input.repsText)
                    .keyboardType(.numberPad)
                    .textFieldStyle(.roundedBorder)
                    .focused($focusedInput, equals: focusKey(.reps))
                    .accessibilityIdentifier("repsField")
                QuickStepper(text: input.repsText, noun: "reps", step: Double(SetQuickFill.repsStep))
            }
        }
    }

    private var actionBar: some View {
        let isTimerWithDuration = current?.timedTarget != nil
        let isStopwatchRunning = isExerciseCounting && current?.isTimed == true && !isTimerWithDuration
        let hasAnythingLogged = !logs.values.allSatisfy(\.isEmpty)
        let atStart = currentSlotIndex == 0 && currentMemberIndex == 0 && !hasAnythingLogged
        return VStack(spacing: 0) {
            if !isResting && !isInSetup && !allDone {
                tourCallout(.logSet, "Do the set, then log it here. The app then starts your rest and moves you on.",
                            arrow: .down)
                    .padding(.horizontal)
                    .padding(.top, 8)
            }
            if focusedInput != nil {
                HStack {
                    Spacer()
                    Button("Done") { focusedInput = nil }
                        .fontWeight(.semibold)
                        .accessibilityIdentifier("keyboardDone")
                }
                .padding(.horizontal)
                .padding(.top, 8)
            }
            // Side by side, the rest runs beside the session: nothing moves on
            // until it ends or is skipped.
            Group {
                if skipState?.lastSkipped != nil {
                    Button { unskipLast() } label: {
                        Text("Unskip")
                            .font(.subheadline)
                            .frame(maxWidth: .infinity)
                            .padding(.vertical, 6)
                    }
                    .buttonStyle(.bordered)
                    .tint(.secondary)
                    .padding(.horizontal)
                    .padding(.top, 8)
                    .accessibilityLabel("Unskip")
                }
                if canSkipCurrentSection {
                    Button { skipCurrentSection() } label: {
                        Text("Skip Section").font(.subheadline).frame(maxWidth: .infinity).padding(.vertical, 6)
                    }
                    .buttonStyle(.bordered).tint(.secondary).padding(.horizontal).padding(.top, 8)
                }
                if canSkipCurrentSlot {
                    Button { skipCurrentSlot() } label: {
                        Text(skipCurrentLabel).font(.subheadline).frame(maxWidth: .infinity).padding(.vertical, 6)
                    }
                    .buttonStyle(.bordered).tint(.secondary).padding(.horizontal).padding(.top, 8)
                }
                // The middle action takes its own row on a portrait phone:
                // between three buttons Log Set has no room for its label.
                if isSideBySide {
                    HStack(spacing: 10) {
                        actionBarBack(atStart: atStart)
                        actionBarPause
                        actionBarMiddle(isTimerWithDuration: isTimerWithDuration,
                                        isStopwatchRunning: isStopwatchRunning)
                        actionBarForward
                    }
                    .padding(.horizontal)
                    .padding(.vertical, 12)
                } else {
                    VStack(spacing: 10) {
                        actionBarMiddle(isTimerWithDuration: isTimerWithDuration,
                                        isStopwatchRunning: isStopwatchRunning)
                        HStack(spacing: 10) {
                            actionBarBack(atStart: atStart)
                            actionBarPause
                            actionBarForward
                        }
                    }
                    .padding(.horizontal)
                    .padding(.vertical, 12)
                }
            }
            .disabled(isResting)
        }
    }

    /// An action bar icon: a fixed 48×44 in a row, a full share of the row's
    /// width when the bar stacks.
    private func actionBarIcon(_ systemName: String) -> some View {
        Image(systemName: systemName)
            .font(.title3.bold())
            .frame(minWidth: 48, maxWidth: isSideBySide ? 48 : .infinity, minHeight: 44, maxHeight: isSideBySide ? 44 : nil)
    }

    // ◁ Back
    private func actionBarBack(atStart: Bool) -> some View {
        Button { goBack() } label: {
            actionBarIcon("chevron.left")
        }
        .buttonStyle(.bordered)
        // Together, the group's step is the step: there is no going back.
        .disabled(atStart || isTogether)
        .accessibilityLabel("Previous")
    }

    private var actionBarPause: some View {
        Button { togglePause() } label: {
            actionBarIcon(isPaused ? "play.fill" : "pause.fill")
        }
        .buttonStyle(.bordered)
        .disabled(!canUseHostControls)
        .tint(isPaused ? Color.Theme.success : .primary)
        .accessibilityLabel(isPaused ? "Resume" : "Pause")
    }

    // ▷ Forward / Skip
    private var actionBarForward: some View {
        Button { goForward() } label: {
            actionBarIcon("chevron.right")
        }
        .buttonStyle(.bordered)
        .disabled(allDone || !canUseHostControls)
        .accessibilityLabel("Skip")
    }

    // Middle action — expands to fill remaining space
    @ViewBuilder
    private func actionBarMiddle(isTimerWithDuration: Bool, isStopwatchRunning: Bool) -> some View {
        if isPickingChoice || isPickingSlot {
            Text("Choose an exercise to continue")
                .font(.subheadline)
                .foregroundStyle(.secondary)
                .frame(maxWidth: .infinity)
        } else if isTimerWithDuration {
            LogSetButton(kind: .stopEarly) { stopTimerEarly() }
        } else if isStopwatchRunning {
            // Log Time enters the stopwatch's seconds and logs the set.
            // Once the user types a time instead, it is a plain Log Set
            // of what they typed, and the label says so.
            let typedDuration = current.map {
                GuidedTimedSet.hasTypedDuration(inputState[$0.id]?.durationText ?? "")
            } ?? false
            LogSetButton(kind: typedDuration ? .set : .time) { finishStopwatch() }
                .accessibilityIdentifier(typedDuration ? "logSet" : "logTime")
        } else {
            LogSetButton { logCurrentSet() }
                .accessibilityIdentifier("logSet")
        }
    }

    // MARK: - Rest Overlay

    private var restOverlay: some View {
        ZStack {
            Color(.systemBackground)
                .opacity(0.96)
                .ignoresSafeArea()
                .accessibilityIdentifier("restOverlay")

            // Scrolls once accessibility text sizes make the panel taller than
            // the screen; centered, and still, while it fits.
            ScrollView {
                restPanel(.fullScreen)
                    .padding(.vertical)
                    .frame(maxWidth: .infinity)
            }
            .defaultScrollAnchor(.center, for: .alignment)
            .scrollBounceBehavior(.basedOnSize)
        }
    }

    /// The rest countdown and its controls: over the session when stacked, in a
    /// column beside the inputs when side by side.
    private func restPanel(_ placement: RestTimerPlacement) -> some View {
        RestTimerView(
            title: isInterSideRest ? "Switch Sides" : GroupSetup.isSetupRest(restingFor?.id) ? GroupSetup.title : "Rest",
            remaining: restTimeRemaining,
            total: restTotalSeconds,
            placement: placement,
            isPaused: isPaused,
            skipTitle: isInterSideRest ? "Switch Now" : "Skip Rest",
            canSkip: isInterSideRest || canUseHostControls,
            onTogglePause: {
                dismissTourCallout(.rest)
                togglePause()
            },
            onAdjust: { delta in
                dismissTourCallout(.rest)
                adjustRest(by: delta)
            },
            onSkip: {
                dismissTourCallout(.rest)
                skipRest()
            }
        ) {
            restDetails
        }
    }

    /// What is next, the last set's quick actions and the tour's callout.
    @ViewBuilder
    private var restDetails: some View {
        let (upNextName, upNextDetail): (String, String?) = isInterSideRest
            ? (current?.exerciseName ?? "", "Right side")
            : upNextDuringRest
        if !upNextName.isEmpty {
            VStack(spacing: 10) {
                if !isInterSideRest,
                   let nextEx = upNextExerciseDuringRest,
                   nextEx.hasPhoto,
                   let url = URL(string: AuthKit.config.apiBaseURL
                                 + "/workout-exercises/\(nextEx.id)/photo") {
                    AuthenticatedAsyncImage(url: url) { image in
                        image.resizable().scaledToFill()
                            .frame(width: 110, height: 110)
                            .clipShape(RoundedRectangle(cornerRadius: 14))
                    } placeholder: {
                        Color.clear
                    }
                    .frame(width: 110, height: 110)
                }
                VStack(spacing: 4) {
                    Text("Up next")
                        .font(.caption)
                        .foregroundStyle(.secondary)
                    Text(upNextName)
                        .font(.headline)
                        .multilineTextAlignment(.center)
                    if let detail = upNextDetail {
                        Text(detail)
                            .font(.caption)
                            .foregroundStyle(.secondary)
                    }
                }
            }
            .padding(.horizontal)
        }

        if !isInterSideRest {
            lastSetActions
                .padding(.horizontal)
        }

        if !isInterSideRest && !GroupSetup.isSetupRest(restingFor?.id) {
            tourCallout(.rest, "Rest before your next set. Shorten or lengthen it by 15 seconds, pause it, or skip it.",
                        arrow: .down)
                .padding(.horizontal)
        }
    }

    // MARK: - Setup Overlay

    private var setupOverlay: some View {
        ZStack {
            Color(.systemBackground)
                .opacity(0.96)
                .ignoresSafeArea()

            // Scrolls once accessibility text sizes make it taller than the
            // screen, like the rest overlay.
            ScrollView {
                VStack(spacing: 24) {
                    Text("Get Ready")
                        .font(.title2.bold())

                    Text(formatTime(setupSecondsRemaining))
                        .font(.system(size: 72, weight: .bold, design: .monospaced))
                        .contentTransition(.numericText())
                        .animation(.default, value: setupSecondsRemaining)
                        .foregroundStyle(Color.Theme.accent)

                    if let first = slots.first?.members.first {
                        VStack(spacing: 4) {
                            Text("First up")
                                .font(.caption)
                                .foregroundStyle(.secondary)
                            Text(first.exerciseName)
                                .font(.headline)
                            if !first.summaryLine.isEmpty {
                                Text(first.summaryLine)
                                    .font(Theme.TypeScale.number)
                            }
                        }
                    }

                    Button("Skip") { skipSetup() }
                        .buttonStyle(.bordered)
                        .controlSize(.large)
                }
                .padding()
                .frame(maxWidth: .infinity)
            }
            .defaultScrollAnchor(.center, for: .alignment)
            .scrollBounceBehavior(.basedOnSize)
        }
    }

    // MARK: - All Done Content

    private var allDoneContent: some View {
        VStack(spacing: 12) {
            // Scrolls once large text makes it taller than the screen, so the
            // finish button below stays in reach; centered while it fits.
            ScrollView {
                VStack(spacing: 24) {
                    Image(systemName: "flag.checkered.2.crossed")
                        .font(.system(size: 60))
                        .foregroundStyle(Color.Theme.success)
                    Text("All Exercises Complete")
                        .font(.title2.bold())
                        .multilineTextAlignment(.center)
                    Text(policy.allDoneMessage)
                        .font(.subheadline)
                        .foregroundStyle(.secondary)
                        .multilineTextAlignment(.center)
                    lastSetActions
                        .padding(.horizontal)
                    if skipState?.lastSkipped != nil {
                        Button("Unskip") { unskipLast() }
                            .buttonStyle(.bordered)
                    }
                }
                .frame(maxWidth: .infinity)
            }
            .defaultScrollAnchor(.center, for: .alignment)
            .scrollBounceBehavior(.basedOnSize)
            tourCallout(.finish, "That's every exercise. Tap Finish to save your workout.", arrow: .down)
            finishButton
        }
        .padding()
    }

    /// The toolbar's Finish, full width.
    private var finishButton: some View {
        Button(action: finishTapped) {
            // The style's own label is white, too faint on the dark accent.
            Text(policy.finishTitle)
                .fontWeight(.semibold)
                .foregroundStyle(isSaving ? Color.secondary : Color.Theme.onTint)
                .frame(maxWidth: .infinity)
        }
        .buttonStyle(.borderedProminent)
        .controlSize(.large)
        .disabled(isSaving)
        .accessibilityIdentifier("finishWorkoutButton")
    }

    /// Asks to finish the workout or, embedded, returns to the list.
    private func finishTapped() {
        dismissTourCallout(.finish)
        if embedded != nil { returnToList() } else { showFinishConfirm = true }
    }

    // MARK: - Toolbar

    @ToolbarContentBuilder
    private var toolbar: some ToolbarContent {
        // Embedded, the session's gym, notes and ending belong to the list.
        if embedded == nil {
            ToolbarItem(placement: .topBarLeading) {
                LeaveSessionButton { showCancelConfirm = true }
            }
        }
        ToolbarItem(placement: .topBarTrailing) {
            HStack {
                if embedded == nil {
                    Button { showGymPicker = true } label: {
                        Image(systemName: AppIcon.gym.systemImage)
                    }
                    .accessibilityShowsLargeContentViewer { Label("Gym", systemImage: AppIcon.gym.systemImage) }
                    Button { showNotes = true } label: {
                        Image(systemName: sessionNotes.isEmpty ? "note.text" : "note.text.badge.plus")
                    }
                    .accessibilityShowsLargeContentViewer { Label("Notes", systemImage: "note.text") }
                }
                Button(policy.finishTitle, action: finishTapped)
                    .fontWeight(.semibold)
                    .disabled(isSaving)
                    .accessibilityShowsLargeContentViewer()
            }
            .dynamicTypeSize(...SessionLayout.toolbarTypeSizeLimit)
        }
    }

    // MARK: - Session Logic

    private func isSlotActive(at index: Int) -> Bool {
        guard slots.indices.contains(index) else { return false }
        return skipState?.isActive(slots[index]) ?? true
    }

    private func nextActiveIndex(after index: Int) -> Int {
        var candidate = index + 1
        while slots.indices.contains(candidate), !isSlotActive(at: candidate) { candidate += 1 }
        return candidate
    }

    private func nextActiveExercise(after index: Int) -> WorkoutExercise? {
        let next = nextActiveIndex(after: index)
        guard slots.indices.contains(next) else { return nil }
        if case .choice(let group, let options) = slots[next],
           let selected = selectedChoices[group.id] {
            return options.first { $0.id == selected }
        }
        return slots[next].members.first
    }

    private func advanceToNextActiveSlot() {
        // A group skipped during its setup countdown takes the countdown with it.
        if isResting, GroupSetup.isSetupRest(restingFor?.id) {
            restTask?.cancel()
            restTask = nil
            isResting = false
        }
        withAnimation {
            currentSlotIndex = nextActiveIndex(after: currentSlotIndex)
            currentMemberIndex = 0
            currentRound = 1
            isRightPass = false
        }
    }

    private var isAtStartOfCurrentSlot: Bool {
        currentMemberIndex == 0 && currentRound == 1 && (current.map { (logs[$0.id] ?? []).isEmpty } ?? true)
    }

    private func choicePrescription(_ exercise: WorkoutExercise) -> String {
        var parts: [String] = []
        if let sets = exercise.suggestedSets { parts.append("\(sets) sets") }
        if !exercise.summaryLine.isEmpty { parts.append(exercise.summaryLine) }
        return parts.joined(separator: " · ")
    }

    /// A Choose one option can be changed until its first set is logged.
    private var canReopenChoice: Bool {
        guard case .choice(let group, _) = currentSlot, selectedChoices[group.id] != nil else { return false }
        return isAtStartOfCurrentSlot
    }

    /// Back to the current Choose one group's pick step. A slot option picked
    /// so far loses its exercise; it's picked again if chosen again.
    private func reopenChoice() {
        guard case .choice(let group, _) = currentSlot else { return }
        clearSkipUndo()
        cancelExerciseCountdown()
        slots[currentSlotIndex] = slots[currentSlotIndex].reopeningChoice(originals: initialExercises)
        skipState?.replaceSlot(at: currentSlotIndex, with: slots[currentSlotIndex])
        selectedChoices[group.id] = nil
    }

    private var canSkipCurrentSlot: Bool {
        guard isAtStartOfCurrentSlot, let slot = currentSlot else { return false }
        return slot.isOptional
    }

    private var canSkipCurrentSection: Bool {
        guard isAtStartOfCurrentSlot, let sectionID = currentSlot?.sectionId,
              sections.first(where: { $0.id == sectionID })?.isOptional == true else { return false }
        return !slots[..<currentSlotIndex].contains { $0.sectionId == sectionID }
    }

    private var skipCurrentLabel: String {
        switch currentSlot {
        case .single: return "Skip Exercise"
        case .superset: return "Skip Superset"
        case .choice: return "Skip Choice"
        case nil: return "Skip"
        }
    }

    private func skipCurrentSlot() {
        if isTogether { return skipTogetherSet() }
        guard var state = skipState, state.skipSlot(at: currentSlotIndex) else { return }
        lastSkippedIndex = currentSlotIndex
        skipState = state
        advanceToNextActiveSlot()
    }

    private func skipCurrentSection() {
        if isTogether { return skipTogetherSet() }
        guard var state = skipState, state.skipSection(containingSlotAt: currentSlotIndex) else { return }
        lastSkippedIndex = currentSlotIndex
        skipState = state
        advanceToNextActiveSlot()
    }

    private func unskipLast() {
        guard var state = skipState else { return }
        state.unskipLast()
        skipState = state
        if let index = lastSkippedIndex {
            currentSlotIndex = index
            currentMemberIndex = 0
            currentRound = 1
            isRightPass = false
        }
        lastSkippedIndex = nil
    }

    private func clearSkipUndo() {
        guard var state = skipState else { return }
        state.clearUndo()
        skipState = state
        lastSkippedIndex = nil
    }

    private func inputBinding(for exerciseID: String) -> Binding<ExerciseInput> {
        Binding(
            get: { inputState[exerciseID] ?? ExerciseInput() },
            set: { inputState[exerciseID] = $0 }
        )
    }

    private func logCurrentSet() {
        clearSkipUndo()
        guard let ex = current else { return }
        let input = inputState[ex.id] ?? ExerciseInput()
        let set = input.loggedSet(
            for: ex.exerciseType,
            laterality: ex.laterality,
            weightUnit: weightUnit,
            distanceUnit: ex.distanceUnit,
            suggestedReps: ex.suggestedReps,
            suggestedDuration: ex.suggestedDuration,
            suggestedDistance: ex.suggestedDistance
        )
        appendLog(set, for: ex, side: currentGroupSide)
        // The next set opens on the set just logged, with effort cleared
        // and reps following the prescription only where it changes between
        // the two sets (SessionInputPriming.carriedForward).
        inputState[ex.id] = SessionInputPriming.carriedForward(
            input, for: ex, loggedCount: logs[ex.id]?.count ?? 0, weightUnit: weightUnit)
        advanceAfterSet()
    }

    /// Records a logged set with the prescription it was shown against, so the
    /// snapshot reflects this moment even if the workout is edited later.
    /// In a group run a side at a time `side` is the side just done:
    /// a left is written with its right unentered, so a session ended between
    /// the passes keeps it, and the right fills in that same set.
    /// A right only fills in a set whose left is waiting for it; with none
    /// (the left was skipped) it is logged as a set of its own.
    private func appendLog(_ set: LoggedSet, for exercise: WorkoutExercise, side: GroupSideOrder.Side = .both) {
        dismissTourCallout(.logSet)
        if side == .right, var sets = logs[exercise.id], let left = sets.last, awaitingRightSetIDs.contains(left.id) {
            let done = GroupSideOrder.addingRight(set, to: left)
            sets[sets.count - 1] = done
            logs[exercise.id] = sets
            awaitingRightSetIDs.remove(left.id)
            latestLoggedSetID = done.id
            if let event = recordTracker.revise(done), personalBestAwardLimiter.shouldSurface(isPersonalBest: true) {
                showPersonalBest(event)
            }
            return
        }
        var set = set
        switch side {
        case .left: set = GroupSideOrder.leftSet(set)
        case .right: set = GroupSideOrder.addingRight(set, to: nil)
        case .both: break
        }
        if side == .left { awaitingRightSetIDs.insert(set.id) }
        let setIndex = logs[exercise.id]?.count ?? 0
        set.target = PrescribedTarget.resolve(for: exercise, setIndex: setIndex, weightUnit: set.weightUnit)
        set.isWorking = exercise.isWorkingSet(at: setIndex, sections: sections)
        set.setType = exercise.loggedSetType(at: setIndex, sections: sections)
        set.chosenExerciseID = exercise.chosenExerciseId
        set.chosenName = exercise.slotLoggedName
        if set.isWorking {
            set.terminationReason = set.repOutcome.automaticReason
        }
        logs[exercise.id, default: []].append(set)
        latestLoggedSetID = set.id
        let isRecord = detectPersonalRecords(set, for: exercise)
        postTogetherSet(set, for: exercise, isPR: isRecord)
        guard set.isWorking else { return }
        lastWorkingSet = LoggedSetRef(exerciseID: exercise.id, setID: set.id)
    }

    /// Judges the set against the records; answers whether it set one, which
    /// a together session shares.
    @discardableResult
    private func detectPersonalRecords(_ set: LoggedSet, for exercise: WorkoutExercise) -> Bool {
        if QALaunchToken.isQASession, let held = activePersonalBest {
            // A held card goes when the next set is logged.
            dismissPersonalBest(held)
        }
        let exerciseName = exercise.exerciseName.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
            ? exercise.movementName : exercise.exerciseName
        guard let event = recordTracker.commit(
            set,
            for: exercise,
            loggedMovementName: set.chosenName ?? exercise.movementName,
            exerciseName: set.chosenName ?? exerciseName,
            isFreeForm: workout.id.isEmpty,
            records: recordsMap,
            recentSets: recentSetsMap
        ) else { return false }
        if personalBestAwardLimiter.shouldSurface(isPersonalBest: true) { showPersonalBest(event) }
        return true
    }

    private func showPersonalBest(_ event: PersonalRecordEvent) {
        // No haptic of its own: the set that set the record already played one.
        withAnimation(Celebration.bannerAnimation(reduceMotion: reduceMotion)) { activePersonalBest = event }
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

    /// Saves the inline editor; records are re-judged, and the finish
    /// summary reads `logs`, so it follows.
    private func editSet(_ setID: UUID, input: ExerciseInput, for exercise: WorkoutExercise) {
        guard let sets = logs[exercise.id], let original = sets.first(where: { $0.id == setID }) else { return }
        let edited = LoggedSetEditing.applying(input, to: original, exerciseType: exercise.exerciseType,
                                               laterality: exercise.laterality)
        logs[exercise.id] = LoggedSetEditing.replacing(edited, in: sets)
        if let event = recordTracker.revise(edited), personalBestAwardLimiter.shouldSurface(isPersonalBest: true) {
            showPersonalBest(event)
        }
    }

    private func deleteSet(_ setID: UUID, for exercise: WorkoutExercise) {
        guard let index = logs[exercise.id]?.firstIndex(where: { $0.id == setID }) else { return }
        logs[exercise.id]?.remove(at: index)
        recordTracker.undo(setID: setID)
        awaitingRightSetIDs.remove(setID)
        if lastWorkingSet?.setID == setID { lastWorkingSet = nil }
    }

    private func loggedSet(for ref: LoggedSetRef) -> LoggedSet? {
        logs[ref.exerciseID]?.first { $0.id == ref.setID }
    }

    private func setTerminationReason(_ reason: SetTerminationReason?, for ref: LoggedSetRef) {
        guard let index = logs[ref.exerciseID]?.firstIndex(where: { $0.id == ref.setID }) else { return }
        logs[ref.exerciseID]?[index].terminationReason = reason
    }

    private func toggleTerminationReason(_ reason: SetTerminationReason, for ref: LoggedSetRef) {
        guard let set = loggedSet(for: ref) else { return }
        setTerminationReason(set.toggling(reason), for: ref)
    }

    /// The last working set's one-tap reasons, shown once the session has moved
    /// past it (during rest, on the next exercise, and on the all-done screen).
    @ViewBuilder
    private var lastSetActions: some View {
        if let ref = lastWorkingSet, let set = loggedSet(for: ref),
           let exercise = slots.flatMap(\.members).first(where: { $0.id == ref.exerciseID }) {
            VStack(spacing: 8) {
                HStack(alignment: .firstTextBaseline, spacing: 4) {
                    SetLoggedCheck(bounces: Celebration.bouncesCheck(
                        setID: set.id, latestLoggedSetID: latestLoggedSetID, reduceMotion: reduceMotion))
                        .accessibilityHidden(true)
                    Text("Last set · \(exercise.exerciseName) · \(setDescription(set, exercise: exercise))")
                        .foregroundStyle(.secondary)
                        .multilineTextAlignment(.center)
                }
                .font(.caption)
                HStack(spacing: 12) {
                    if set.asksWhyShort {
                        WhyShortChipView(set: set) { reason in toggleTerminationReason(reason, for: ref) }
                    }
                    ForEach(set.repOutcome.quickActions) { reason in
                        let isSelected = set.terminationReason == reason
                        Button {
                            toggleTerminationReason(reason, for: ref)
                        } label: {
                            Label(reason.label, systemImage: isSelected ? reason.systemImage + ".fill" : reason.systemImage)
                        }
                        .buttonStyle(.bordered)
                        .tint(isSelected ? Color.Theme.accent : .secondary)
                        .accessibilityAddTraits(isSelected ? .isSelected : [])
                    }
                }
            }
            .frame(maxWidth: .infinity)
        }
    }

    private func advanceAfterSet() {
        // Together, the rest starts once everyone has logged: the session says when.
        if isTogether { return }
        guard let slot = currentSlot else { return }
        switch slot {
        case .single(let ex):
            beginRest(duration: ex.restDuration ?? workout.defaultRestDuration, restID: ex.id)
        case .superset(let ss, let members):
            // In the group's order (GroupSideOrder): a side at a time, each
            // pass ends on the after-round rest.
            switch GroupSideOrder.rest(after: currentGroupStep, in: GroupSideOrder.steps(ss, members: members)) {
            case .betweenExercises:
                // Moving to the next member within the current round (or pass)
                beginRest(duration: ss.restBetweenExercisesSec, restID: members[currentMemberIndex].id)
            case .afterRound:
                // More rounds (or the right pass) remain — rest between them
                beginRest(duration: ss.restAfterRoundSec, restID: "afterround-\(ss.id)")
            case .none:
                // Final round complete — advance immediately without rest
                autoAdvance()
            }
        case .choice(let group, let options):
            guard let id = selectedChoices[group.id], let exercise = options.first(where: { $0.id == id }) else { return }
            beginRest(duration: exercise.restDuration ?? workout.defaultRestDuration, restID: exercise.id)
        }
    }

    /// Counts down the current group's setup time before its first
    /// set — the chosen exercise's, in a Choose one group — once a session.
    /// Together, the session's own "Set up" step does it.
    private func startGroupSetupIfOwed() {
        guard !isTogether, !isResting, !isInSetup, !showReadinessCheckIn,
              currentMemberIndex == 0, currentRound == 1, let slot = currentSlot else { return }
        let group: Superset
        switch slot {
        case .single:
            return
        case .superset(let superset, _):
            group = superset
        case .choice(let choice, _):
            guard selectedChoices[choice.id] != nil else { return }
            group = choice
        }
        guard GroupSetup.owedSeconds(for: group, members: slot.members, loggedCounts: logs.mapValues(\.count),
                                     started: startedGroupSetups, isSkipped: false,
                                     adjustments: restAdjustments) != nil else { return }
        startedGroupSetups.insert(GroupSetup.restID(for: group.id))
        beginRest(duration: group.setupSec, restID: GroupSetup.restID(for: group.id))
    }

    private func beginRest(duration planned: Int, restID: String) {
        let duration = restAdjustments.duration(for: restID, planned: planned)
        startRest(remaining: duration, total: duration, restID: restID, planned: planned)
    }

    /// Runs a rest with `remaining` seconds left of `total`; a resumed one
    /// starts part way through.
    private func startRest(remaining: Int, total: Int, restID: String, planned: Int) {
        restingFor = (restID, planned)
        cancelExerciseCountdown()
        isResting = true
        restTimeRemaining = remaining
        restTotalSeconds = total
        restTask?.cancel()
        if !isPaused { scheduleRestEnd() }
        restTask = Task {
            while restTimeRemaining > 0 && !Task.isCancelled {
                try? await Task.sleep(for: .seconds(1))
                guard !Task.isCancelled else { return }
                if !isPaused { await MainActor.run { restTimeRemaining = max(0, restTimeRemaining - 1) } }
            }
            guard !Task.isCancelled else { return }
            await MainActor.run {
                finishRest()
                restsEnded += 1
            }
        }
    }

    /// Sets the running rest's end from what is left of it, and the rest-over
    /// notification with it.
    private func scheduleRestEnd() {
        let endDate = Date().addingTimeInterval(TimeInterval(restTimeRemaining))
        restEndDate = endDate
        Task { await restNotifications.schedule(endDate: endDate, enabled: restNotificationsEnabled) }
    }

    private func beginInterSideRest(duration: Int, for ex: WorkoutExercise) {
        isInterSideRest = true
        beginRest(duration: duration, restID: "interside-\(ex.id)")
    }

    /// −15 s / +15 s on the running rest: changes what is left of it,
    /// and keeps the new length for the remaining rests of its kind this session.
    private func adjustRest(by delta: Int) {
        if isTogether, !isInterSideRest, let togetherClient {
            Task { await togetherClient.adjustRest(by: delta) }
            return
        }
        guard isResting, let restingFor else { return }
        restAdjustments.adjust(restingFor.id, planned: restingFor.planned, by: delta)
        let remaining = SessionRestAdjustments.remaining(restTimeRemaining, movedBy: delta)
        guard remaining > 0 else { return skipRest() }
        restTimeRemaining = remaining
        restTotalSeconds = SessionRestAdjustments.ringTotal(restTotalSeconds, movedBy: delta, remaining: remaining)
        if !isPaused { scheduleRestEnd() }
    }

    /// Rest length when switching from the left to the right side of a unilateral
    /// exercise. An explicit `interSideRestSec` wins; inside a superset it falls
    /// back to the group's between-exercises rest — the user treats L→R like
    /// advancing to the next exercise, not an end-of-set rest — otherwise the
    /// exercise's own rest / the workout default.
    private func interSideRestDuration(for ex: WorkoutExercise) -> Int {
        if let explicit = ex.interSideRestSec { return explicit }
        if isInSuperset, let ss = currentSuperset { return ss.restBetweenExercisesSec }
        return ex.restDuration ?? workout.defaultRestDuration
    }

    private func skipRest() {
        // The host ends the group's rest; the session moves everyone on.
        if isTogether, !isInterSideRest {
            if let togetherClient, togetherClient.isHost { Task { await togetherClient.control(.advance) } }
            return
        }
        restTask?.cancel()
        restTask = nil
        finishRest()
    }

    private func finishRest() {
        if isInterSideRest {
            isInterSideRest = false
            isResting = false
            WorkoutSoundPlayer.shared.playRestComplete()
            skipNextCountdownStart = true
            startRightSideCountdown()
        } else {
            isResting = false
            WorkoutSoundPlayer.shared.playRestComplete()
            // Together, the session moves to the next step. A group's setup
            // countdown leads into its first set, so nothing advances.
            if !isTogether && !GroupSetup.isSetupRest(restingFor?.id) { autoAdvance() }
        }
    }

    private func autoAdvance() {
        guard let slot = currentSlot else { return }

        switch slot {
        case .single(let ex):
            if isOpenEndedSets(ex) {
                // Unlimited sets — stay after each set's rest; advancing to the
                // next exercise is manual (the forward arrow).
                break
            }
            let logged = logs[ex.id]?.count ?? 0
            let needed = ex.suggestedSets ?? 0
            if needed > 0 && logged < needed {
                // More sets remain — stay on this exercise
            } else {
                advanceToNextActiveSlot()
            }

        case .superset(let ss, let members):
            if let next = GroupSideOrder.next(after: currentGroupStep, in: GroupSideOrder.steps(ss, members: members)) {
                // The next member, side or round, in the group's order
                withAnimation {
                    currentMemberIndex = next.memberIndex
                    currentRound = next.round
                    isRightPass = next.side == .right
                }
            } else {
                // All rounds complete — advance to the next slot
                withAnimation {
                    currentSlotIndex = nextActiveIndex(after: currentSlotIndex)
                    currentMemberIndex = 0
                    currentRound = 1
                    isRightPass = false
                }
            }
        case .choice(let group, let options):
            guard let id = selectedChoices[group.id], let exercise = options.first(where: { $0.id == id }) else { return }
            let logged = logs[exercise.id]?.count ?? 0
            let needed = exercise.suggestedSets ?? 0
            if !isOpenEndedSets(exercise), needed > 0, logged < needed { return }
            advanceToNextActiveSlot()
        }
    }

    /// Skips past the entire current superset slot (for optional supersets).
    private func skipSuperset() {
        restTask?.cancel()
        cancelExerciseCountdown()
        isResting = false
        withAnimation {
            currentSlotIndex = nextActiveIndex(after: currentSlotIndex)
            currentMemberIndex = 0
            currentRound = 1
            isRightPass = false
        }
    }

    /// Forward arrow — "I'm done with this exercise." Advances immediately
    /// (no rest), regardless of how many sets were logged. For a single exercise
    /// that means the next exercise; in a superset it advances the member/round.
    private func goForward() {
        if isTogether {
            if let togetherClient, togetherClient.isHost { Task { await togetherClient.control(.skip) } }
            return
        }
        // Forward during a group's setup countdown ends the countdown.
        if isResting, GroupSetup.isSetupRest(restingFor?.id) { return skipRest() }
        clearSkipUndo()
        restTask?.cancel()
        cancelExerciseCountdown()
        isResting = false
        isInterSideRest = false
        skipNextCountdownStart = false
        guard let slot = currentSlot else { return }
        switch slot {
        case .single:
            withAnimation {
                currentSlotIndex = nextActiveIndex(after: currentSlotIndex)
                currentMemberIndex = 0
                currentRound = 1
                isRightPass = false
            }
        case .superset:
            autoAdvance()
        case .choice:
            advanceToNextActiveSlot()
        }
    }

    /// Undo the last logged set and return to it.
    /// If no sets are logged for the current exercise, moves to the previous
    /// superset member and removes its last set, or to the previous exercise
    /// with its sets kept.
    private func goBack() {
        restTask?.cancel()
        cancelExerciseCountdown()
        isResting = false
        isInterSideRest = false
        skipNextCountdownStart = false

        // A group run a side at a time steps back through its own
        // order: to the side before, undoing it.
        if case .superset(let ss, let members) = currentSlot, GroupSideOrder.runsPerSide(ss, members: members),
           let previous = GroupSideOrder.previous(before: currentGroupStep, in: GroupSideOrder.steps(ss, members: members)) {
            withAnimation {
                currentMemberIndex = previous.memberIndex
                currentRound = previous.round
                isRightPass = previous.side == .right
            }
            undoPerSideStep(previous, members: members)
            return
        }

        let step = AppLeadsGoBack.step(
            currentSetCount: setsLoggedForCurrent, isInSuperset: isInSuperset,
            memberIndex: currentMemberIndex, slotIndex: currentSlotIndex
        )
        switch step {
        case .undoCurrent:
            break
        case .previousMember:
            withAnimation { currentMemberIndex -= 1 }
        case .previousSlot:
            withAnimation {
                currentSlotIndex -= 1
                currentMemberIndex = max(0, currentSupersetMembers.count - 1)
                isRightPass = false
                if case .superset(let ss, let members) = currentSlot,
                   GroupSideOrder.runsPerSide(ss, members: members),
                   let last = GroupSideOrder.steps(ss, members: members).last {
                    // A group run a side at a time ends on a right side.
                    currentMemberIndex = last.memberIndex
                    isRightPass = true
                    currentRound = AppLeadsGoBack.roundOnReturn(
                        lastMemberSetCount: logs[members[last.memberIndex].id]?.count ?? 0, rounds: ss.rounds)
                } else if case .superset(let ss, _) = currentSlot {
                    currentRound = AppLeadsGoBack.roundOnReturn(lastMemberSetCount: setsLoggedForCurrent, rounds: ss.rounds)
                } else {
                    currentRound = 1
                    isRightPass = false
                }
            }
        case .nothing:
            break
        }
        if step.undoesSet, let undone = AppLeadsGoBack.undoLastSet(of: current?.id, in: &logs, records: &recordTracker) {
            awaitingRightSetIDs.remove(undone.id)
        }
    }

    /// Undoes one side of a group run a side at a time: a left (or a member
    /// with no sides) takes its set off; a right goes back to unentered, and
    /// the left it was logged with stays. Nothing when that side wasn't logged.
    private func undoPerSideStep(_ step: GroupSideOrder.Step, members: [WorkoutExercise]) {
        guard members.indices.contains(step.memberIndex) else { return }
        let id = members[step.memberIndex].id
        guard let sets = logs[id], sets.count >= step.round, let last = sets.last else { return }
        guard step.side == .right else {
            if let undone = AppLeadsGoBack.undoLastSet(of: id, in: &logs, records: &recordTracker) {
                awaitingRightSetIDs.remove(undone.id)
            }
            return
        }
        guard !awaitingRightSetIDs.contains(last.id), last.isUnilateral else { return }
        let left = GroupSideOrder.removingRight(last)
        logs[id]?[sets.count - 1] = left
        awaitingRightSetIDs.insert(left.id)
        _ = recordTracker.revise(left)
    }

    private func startExerciseCountdownIfNeeded() {
        guard !isInSetup, !showReadinessCheckIn else { return }
        if skipNextCountdownStart {
            skipNextCountdownStart = false
            return
        }
        exerciseCountdownTask?.cancel()
        exerciseCountdownTask = nil
        isExerciseCounting = false

        guard let ex = current, ex.isTimed, !isResting else { return }

        isTimingLeftSide = true
        guard let duration = ex.timedTarget else {
            startStopwatch()
            return
        }
        runExerciseCountdown(from: duration)
    }

    private func startRightSideCountdown() {
        guard let ex = current, ex.isTimed else { return }

        exerciseCountdownTask?.cancel()
        exerciseCountdownTask = nil
        isTimingLeftSide = false
        guard let duration = ex.timedTarget else {
            startStopwatch()
            return
        }
        runExerciseCountdown(from: duration)
    }

    private func runExerciseCountdown(from duration: Int) {
        exerciseSecondsRemaining = duration
        isExerciseCounting = true
        exerciseCountdownTask = Task {
            while exerciseSecondsRemaining > 0 && !Task.isCancelled {
                try? await Task.sleep(for: .seconds(1))
                guard !Task.isCancelled else { return }
                await MainActor.run { exerciseCountdown.tick(now: Date()) }
            }
            guard !Task.isCancelled else { return }
            await MainActor.run { autoLogTimerSet() }
        }
    }

    /// Whether the exercise on screen is counting down, not up.
    private var isExerciseCountingDown: Bool { isExerciseCounting && current?.timedTarget != nil }

    /// Pausing keeps what is left of the running countdown; resuming runs it
    /// from there.
    private func holdCountdowns(_ paused: Bool) {
        let now = Date()
        if isExerciseCountingDown {
            paused ? exerciseCountdown.pause(now: now) : exerciseCountdown.resume(now: now)
        }
        if isInSetup {
            paused ? setupCountdown.pause(now: now) : setupCountdown.resume(now: now)
        }
    }

    /// Resyncs the countdowns with the wall clock when the app returns. An
    /// exercise that ran out meanwhile is logged by its countdown's next tick;
    /// a setup that did is over, without its sound.
    private func resyncCountdowns() {
        let now = Date()
        if isExerciseCountingDown { exerciseCountdown.tick(now: now) }
        // No end date yet while the check-in is still up.
        if isInSetup, setupCountdown.endDate != nil {
            setupCountdown.tick(now: now)
            if setupSecondsRemaining == 0 { isInSetup = false }
        }
    }

    /// Adds the time in the background to the session clock, which starts
    /// after setup, and to a running stopwatch. A countdown that ran out
    /// meanwhile can start the stopwatch just before this runs, so it gets
    /// only the time since it started.
    private func addTimeAway(since backgroundedAt: Date) {
        let now = Date()
        elapsedSeconds += setupCountdown.secondsAfterEnd(from: backgroundedAt, to: now)
        if isExerciseCounting, current?.isTimed == true, current?.timedTarget == nil {
            let countedFrom = max(backgroundedAt, stopwatchStartedAt ?? backgroundedAt)
            exerciseSecondsCounted += max(0, Int(now.timeIntervalSince(countedFrom)))
        }
    }

    /// Counts up for a timed exercise with no target. It never ends on its
    /// own: the user stops it with Log Time. A duration typed for an earlier
    /// set (or entered by the last Log Time) is cleared, so one typed now is
    /// the only thing that is logged in the stopwatch's place.
    private func startStopwatch() {
        if let id = current?.id { inputState[id]?.durationText = "" }
        exerciseSecondsCounted = 0
        stopwatchStartedAt = Date()
        isExerciseCounting = true
        exerciseCountdownTask = Task {
            while !Task.isCancelled {
                try? await Task.sleep(for: .seconds(1))
                guard !Task.isCancelled else { return }
                if !isPaused { await MainActor.run { exerciseSecondsCounted += 1 } }
            }
        }
    }

    /// Log Time on a stopwatch: a duration typed by hand is logged as typed;
    /// otherwise the stopwatch's time is entered into the duration field and
    /// logged, so the field shows what was submitted.
    private func finishStopwatch() {
        guard let ex = current else { return }
        if GuidedTimedSet.hasTypedDuration(inputState[ex.id]?.durationText ?? "") {
            cancelExerciseCountdown()
            logCurrentSet()
        } else {
            inputState[ex.id, default: ExerciseInput()].durationText =
                GuidedTimedSet.durationText(counted: exerciseSecondsCounted)
            stopTimerEarly()
        }
    }

    private func cancelExerciseCountdown() {
        exerciseCountdownTask?.cancel()
        exerciseCountdownTask = nil
        isExerciseCounting = false
    }

    /// Called when the exercise countdown reaches zero — logs the full duration and starts rest.
    private func autoLogTimerSet() {
        guard let ex = current else { return }
        isExerciseCounting = false
        let fullDuration = ex.suggestedDuration ?? 0

        switch GuidedTimedSet.outcome(for: ex, isTimingLeftSide: isTimingLeftSide,
                                      elapsed: fullDuration, leftSideElapsed: leftSideElapsed) {
        case .switchSides(let leftElapsed):
            leftSideElapsed = leftElapsed
            WorkoutSoundPlayer.shared.playRestComplete()
            beginInterSideRest(duration: interSideRestDuration(for: ex), for: ex)
        case .log(let set):
            appendLog(set, for: ex, side: currentGroupSide)
            WorkoutSoundPlayer.shared.playRestComplete()
            advanceAfterSet()
        }
    }

    /// Called when the user taps "Stop Early" (or Log Time on a stopwatch) — logs elapsed time and starts rest.
    private func stopTimerEarly() {
        guard let ex = current else { return }
        let elapsed = GuidedTimedSet.elapsed(target: ex.timedTarget, remaining: exerciseSecondsRemaining,
                                             counted: exerciseSecondsCounted)
        cancelExerciseCountdown()

        switch GuidedTimedSet.outcome(for: ex, isTimingLeftSide: isTimingLeftSide,
                                      elapsed: elapsed, leftSideElapsed: leftSideElapsed) {
        case .switchSides(let leftElapsed):
            leftSideElapsed = leftElapsed
            beginInterSideRest(duration: interSideRestDuration(for: ex), for: ex)
        case .log(let set):
            appendLog(set, for: ex, side: currentGroupSide)
            advanceAfterSet()
        }
    }

    private func runSetupTimer() async {
        await MainActor.run {
            setupCountdown.start(seconds: workout.setupDuration, now: Date(), isPaused: isPaused)
            isInSetup = true
        }
        while setupSecondsRemaining > 0 && !Task.isCancelled {
            try? await Task.sleep(for: .seconds(1))
            guard !Task.isCancelled else { return }
            await MainActor.run { setupCountdown.tick(now: Date()) }
        }
        await MainActor.run {
            // Only when it runs out: skipSetup has already cleared isInSetup.
            // Not late, for one that ran out while the app was away.
            if isInSetup && !Task.isCancelled && !setupCountdown.ranOutAway(now: Date()) {
                WorkoutSoundPlayer.shared.playRestComplete()
            }
            isInSetup = false
        }
    }

    private func skipSetup() {
        setupCountdown.start(seconds: 0, now: Date(), isPaused: isPaused)
        isInSetup = false
    }

    private func runTimer() async {
        while !Task.isCancelled {
            try? await Task.sleep(for: .seconds(1))
            if !isPaused { elapsedSeconds += 1 }
        }
    }

    // MARK: - Video Playback

    /// Loads the video at the given URL into a looping muted background player.
    /// Tears down any existing player first. Passing nil or empty string stops playback.
    private func updateVideoPlayer(urlString: String?) {
        playerLooper = nil
        videoPlayer?.pause()
        videoPlayer = nil

        guard let urlString, !urlString.isEmpty, let url = URL(string: urlString) else { return }

        let item = AVPlayerItem(url: url)
        let player = AVQueuePlayer()
        player.isMuted = true
        // AVPlayerLooper manages seamless looping by copying the template item into the queue.
        let looper = AVPlayerLooper(player: player, templateItem: item)
        playerLooper = looper   // must hold a strong reference or looping stops
        videoPlayer = player
        syncVideoPlayback()
    }

    /// Plays or pauses the background video based on current session state.
    private func syncVideoPlayback() {
        guard let player = videoPlayer else { return }
        if isResting || isPaused || isInSetup || showReadinessCheckIn || allDone {
            player.pause()
        } else {
            player.play()
        }
    }

    /// Correct the current exercise's laterality. The corrected value is
    /// persisted to the workout_exercise when the workout finishes, and kept
    /// for the user's later sessions.
    private func setLaterality(_ laterality: Laterality, for exercise: WorkoutExercise) {
        guard slots.indices.contains(currentSlotIndex) else { return }
        ExerciseSidesStore.shared.choose(laterality, for: exercise)
        switch slots[currentSlotIndex] {
        case .single(var ex):
            ex.laterality = laterality
            slots[currentSlotIndex] = .single(ex)
        case .superset(let ss, var members):
            if let i = members.firstIndex(where: { $0.id == exercise.id }) {
                members[i].laterality = laterality
                slots[currentSlotIndex] = .superset(ss, members)
            }
        case .choice(let group, var options):
            if let i = options.firstIndex(where: { $0.id == exercise.id }) {
                options[i].laterality = laterality
                slots[currentSlotIndex] = .choice(group, options)
            }
        }
    }

    // MARK: - Together

    private func startTogether(_ launch: TogetherLaunch) {
        togetherPositions = TogetherSteps.positions(slots)
        let client = TogetherSessionClient(launch)
        togetherClient = client
        togetherTask = Task { await client.run() }
        applyTogether()
    }

    /// Puts the session's state on screen: its step, and its rest or work
    /// timer from the phase's end on the server's clock, corrected by the
    /// offset, through the same `restEndDate` the notification and the Live
    /// Activity follow.
    private func applyTogether() {
        guard isTogether, let togetherClient else { return }
        switch togetherClient.phase {
        case .lobby, .finished:
            break
        case .work(let step, let endsAt):
            goToTogetherStep(step)
            if isResting && !isInterSideRest {
                restTask?.cancel()
                restTask = nil
                isResting = false
            }
            if isPaused { isPaused = false }
            if let endsAt, isExerciseCounting, current?.timedTarget != nil {
                exerciseSecondsRemaining = TogetherClock.remaining(until: endsAt, now: Date())
            }
        case .rest(let step, let endsAt, let total):
            goToTogetherStep(step)
            if isPaused { isPaused = false }
            runTogetherRest(until: endsAt, total: total, step: step)
        case .paused(let step, let resting, let remaining, let total):
            goToTogetherStep(step)
            isPaused = true
            if resting, let remaining {
                if isResting {
                    restTimeRemaining = remaining
                } else {
                    startRest(remaining: remaining, total: max(total ?? remaining, remaining),
                              restID: "together-\(step)", planned: total ?? remaining)
                }
            }
        case .ended:
            // Abandoned: nothing more will come, so the session is solo now.
            togetherLink = togetherLink.leaving()
            togetherTask?.cancel()
        }
    }

    /// Runs the group's rest to `endsAt` (phone time), unless it already is.
    private func runTogetherRest(until endsAt: Date, total: Int, step: Int) {
        if isResting, !isInterSideRest, let restEndDate, abs(restEndDate.timeIntervalSince(endsAt)) < 0.5 { return }
        let remaining = TogetherClock.remaining(until: endsAt, now: Date())
        isInterSideRest = false
        startRest(remaining: remaining, total: max(total, remaining), restID: "together-\(step)", planned: total)
        restEndDate = endsAt
        Task { await restNotifications.schedule(endDate: endsAt, enabled: restNotificationsEnabled) }
    }

    private func goToTogetherStep(_ step: Int) {
        guard togetherPositions.indices.contains(step) else { return }
        let position = togetherPositions[step]
        guard position.slotIndex != currentSlotIndex || position.memberIndex != currentMemberIndex
                || position.round != currentRound || (position.side == .right) != isRightPass else { return }
        cancelExerciseCountdown()
        withAnimation {
            currentSlotIndex = position.slotIndex
            currentMemberIndex = position.memberIndex
            currentRound = position.round
            isRightPass = position.side == .right
        }
    }

    /// Posts a set to the session as it is logged here.
    /// The set carries the exercise actually done — a swap stays on the
    /// session's step.
    private func postTogetherSet(_ set: LoggedSet, for exercise: WorkoutExercise, isPR: Bool) {
        guard isTogether, let togetherClient, let session = togetherClient.session else { return }
        let body = TogetherSetBody.forLog(set, exercise: exercise, session: session, isPR: isPR)
        Task { await togetherClient.logSet(body) }
    }

    /// Skipping the step together posts `skipped`, so nobody waits on the user;
    /// the session moves everyone on.
    private func skipTogetherSet() {
        guard isTogether, let togetherClient, let step = togetherClient.session?.stepIndex else { return }
        Task { await togetherClient.logSet(.skip(stepIndex: step)) }
    }

    private var togetherOwnBumps: Int {
        guard let togetherClient, let session = togetherClient.session else { return 0 }
        return TogetherSetLines.ownBumpCount(session, ownID: togetherClient.ownID)
    }

    /// A partner's record set gets a small moment of its own; the user's own
    /// records keep the card. Those already in the session when it opened
    /// are not celebrated.
    private func noticeTogetherRecords() {
        guard isTogether, let togetherClient, let session = togetherClient.session else { return }
        let fresh = TogetherSetLines.newRecords(session, ownID: togetherClient.ownID, seen: togetherSeenRecords)
        togetherSeenRecords.formUnion(fresh.map(\.id))
        guard togetherRecordsPrimed else {
            togetherRecordsPrimed = true
            return
        }
        guard let record = fresh.last else { return }
        withAnimation(Celebration.bannerAnimation(reduceMotion: reduceMotion)) { togetherRecord = record }
        if UIAccessibility.isVoiceOverRunning {
            UIAccessibility.post(notification: .announcement, argument: TogetherSetLines.recordText(record, in: session))
        }
        Task {
            try? await Task.sleep(for: .seconds(4))
            await MainActor.run {
                guard togetherRecord?.id == record.id else { return }
                withAnimation { togetherRecord = nil }
            }
        }
    }

    /// Pause and Resume: the host's, for everyone, when together.
    private func togglePause() {
        guard isTogether else { return isPaused.toggle() }
        guard let togetherClient, togetherClient.isHost else { return }
        Task { await togetherClient.control(isPaused ? .resume : .pause) }
    }

    /// Ends the user's part: the session goes on here as an ordinary solo
    /// App Leads session, with everything logged so far.
    private func leaveTogether() {
        guard let togetherClient else { return }
        togetherLink = togetherLink.leaving()
        togetherTask?.cancel()
        Task { await togetherClient.leave() }
    }

    /// Back to the group's step once the connection has returned.
    private func rejoinTogether() {
        guard let togetherClient else { return }
        togetherLink = togetherLink.rejoining(connected: togetherClient.isConnected)
        applyTogether()
    }

    @ViewBuilder private var togetherHeader: some View {
        if let togetherClient {
            if isTogether {
                VStack(alignment: .leading, spacing: 12) {
                    HStack {
                        Label("Training together", systemImage: "person.2.fill")
                            .font(.subheadline.weight(.semibold))
                        Spacer()
                        Button("Leave", action: leaveTogether)
                            .font(.subheadline)
                            .accessibilityIdentifier("togetherLeaveSession")
                    }
                    if case .finished = togetherClient.phase {
                        Text("The group has finished. Tap \(policy.finishTitle) to save your workout.")
                            .font(.subheadline)
                            .accessibilityIdentifier("togetherFinished")
                        finishButton
                    }
                    if case .work(let step, _) = togetherClient.phase, let session = togetherClient.session {
                        togetherPartnerSets(session, step: step)
                        if togetherClient.hasLoggedStep {
                            togetherStrip(TogetherStripEntry.entries(session))
                            let bumpers = TogetherSetLines.ownBumpers(session, ownID: togetherClient.ownID, step: step)
                            if !bumpers.isEmpty {
                                Label("\(ListFormatter.localizedString(byJoining: bumpers)) fist-bumped your set",
                                      systemImage: "hand.raised.fill")
                                    .font(.footnote)
                                    .foregroundStyle(Color.Theme.accent)
                                    .accessibilityIdentifier("togetherOwnBumps")
                            }
                        } else {
                            Button("Skip my set", action: skipTogetherSet)
                                .font(.subheadline)
                                .accessibilityIdentifier("togetherSkipMySet")
                        }
                    }
                    if togetherClient.isHost, case .work = togetherClient.phase {
                        togetherHostControls(paused: false)
                    } else if togetherClient.isHost, case .paused = togetherClient.phase {
                        togetherHostControls(paused: true)
                    }
                    if let failure = togetherClient.failure {
                        Text(failure)
                            .font(.footnote)
                            .foregroundStyle(Color.Theme.danger)
                            .accessibilityIdentifier("togetherSessionError")
                    }
                }
                .padding(12)
                .background(Color.Theme.accent.opacity(0.08), in: RoundedRectangle(cornerRadius: 12, style: .continuous))
                .accessibilityElement(children: .contain)
                .accessibilityIdentifier("togetherHeader")
            } else if togetherLink == .dropped {
                HStack(spacing: 12) {
                    Text(togetherClient.isConnected ? "You're back online." : "You've lost the group and are training solo.")
                        .font(.subheadline)
                    Spacer()
                    Button("Rejoin", action: rejoinTogether)
                        .buttonStyle(.borderedProminent)
                        .disabled(!togetherClient.isConnected)
                        .accessibilityIdentifier("togetherRejoin")
                }
                .padding(12)
                .background(Color.Theme.warning.opacity(0.12), in: RoundedRectangle(cornerRadius: 12, style: .continuous))
                .accessibilityElement(children: .contain)
                .accessibilityIdentifier("togetherRejoinBanner")
            }
        }
    }

    /// Partners' sets on the step, newest first; tapping one fist-bumps it.
    private func togetherPartnerSets(_ session: TogetherSession, step: Int) -> some View {
        let ownID = togetherClient?.ownID
        return VStack(alignment: .leading, spacing: 6) {
            ForEach(TogetherSetLines.partnerSets(session, ownID: ownID, step: step)) { event in
                let bumped = ownID.map { event.bumpedBy.contains($0) } ?? false
                Button {
                    guard !bumped, let togetherClient else { return }
                    Task { await togetherClient.bump(event.id) }
                } label: {
                    HStack(spacing: 6) {
                        Text(TogetherSetLines.line(event, in: session))
                            .font(.footnote)
                            .foregroundStyle(.primary)
                        if event.isPR {
                            Image(systemName: "trophy.fill")
                                .font(.caption)
                                .foregroundStyle(Color.Theme.warning)
                        }
                        Spacer(minLength: 4)
                        Image(systemName: bumped ? "hand.raised.fill" : "hand.raised")
                            .foregroundStyle(bumped ? Color.Theme.accent : .secondary)
                    }
                    // A plain button only hits its drawn parts; without this a
                    // tap on the gap the Spacer leaves (the row's centre, where
                    // an accessibility tap lands) did nothing.
                    .contentShape(Rectangle())
                }
                .buttonStyle(.plain)
                .accessibilityLabel(TogetherSetLines.line(event, in: session) + (bumped ? ", fist-bumped" : ""))
                .accessibilityHint(bumped ? "" : "Fist-bumps the set")
                .accessibilityIdentifier("togetherPartnerSet-\(event.id.uuidString.lowercased())")
            }
        }
    }

    /// Who has logged the step: a check, or "waiting".
    private func togetherStrip(_ entries: [TogetherStripEntry]) -> some View {
        ScrollView(.horizontal, showsIndicators: false) {
            HStack(spacing: 12) {
                ForEach(entries) { entry in
                    HStack(spacing: 6) {
                        ProfileAvatarView(userID: entry.user.id, version: entry.user.avatarUpdatedAt, size: .listRow)
                        Text(entry.user.name)
                            .font(.footnote)
                        if entry.logged {
                            Image(systemName: "checkmark.circle.fill")
                                .foregroundStyle(Color.Theme.success)
                        } else {
                            Text("waiting")
                                .font(.footnote)
                                .foregroundStyle(.secondary)
                        }
                    }
                    .accessibilityElement(children: .ignore)
                    .accessibilityLabel(entry.accessibilityLabel)
                    .accessibilityIdentifier("togetherStripEntry-\(entry.id.uuidString.lowercased())")
                }
            }
        }
        .accessibilityElement(children: .contain)
        .accessibilityIdentifier("togetherStrip")
    }

    private func togetherHostControls(paused: Bool) -> some View {
        HStack(spacing: 10) {
            if !paused {
                Button("Start rest now") {
                    guard let togetherClient else { return }
                    Task { await togetherClient.control(.advance) }
                }
                .accessibilityIdentifier("togetherStartRestNow")
            }
            Button("Skip") {
                guard let togetherClient else { return }
                Task { await togetherClient.control(.skip) }
            }
            .accessibilityIdentifier("togetherSkip")
            Button(paused ? "Resume" : "Pause", action: togglePause)
                .accessibilityIdentifier("togetherPause")
        }
        .buttonStyle(.bordered)
        .font(.subheadline)
    }

    // MARK: - Draft

    /// The session as saved after every change. The slots' members
    /// carry the slot picks made so far.
    private var currentDraft: WorkoutDraft {
        let planned = Set(initialExercises.map(\.id))
        let members = slots.flatMap(\.members)
        // An inter-side rest leads into the right side's countdown, which a
        // resumed session doesn't carry, so it isn't saved.
        let rest = isResting && !isInterSideRest ? restEndDate.map {
            WorkoutDraft.Rest(id: restingFor?.id, endDate: $0,
                              planned: restingFor?.planned ?? restTotalSeconds, total: restTotalSeconds)
        } : nil
        return WorkoutDraft(
            workout: workout,
            sections: sections,
            plannedExercises: members.filter { planned.contains($0.id) },
            supersets: initialSupersets,
            scheduledWorkoutID: scheduledWorkoutID,
            mode: WorkoutDraft.appLeads,
            startedAt: startedAt,
            readiness: readiness,
            addedExercises: members.filter { !planned.contains($0.id) },
            chosenExerciseIDs: WorkoutDraft.chosenExerciseIDs(in: members),
            selectedChoices: selectedChoices,
            logs: logs,
            sessionNotes: sessionNotes,
            exerciseNotes: exerciseNotes,
            restAdjustments: restAdjustments,
            correctionBaseline: correctionBaseline,
            rest: rest,
            guidedPosition: WorkoutDraft.GuidedPosition(
                slotIndex: currentSlotIndex,
                memberIndex: currentMemberIndex,
                round: currentRound,
                skippedSlotIDs: skipState.map { $0.skippedSlotIDs.sorted() } ?? [],
                skippedSectionIDs: skipState.map { $0.skippedSectionIDs.sorted() } ?? [],
                isRightPass: isRightPass ? true : nil
            ),
            togetherSessionID: togetherClient.flatMap { togetherLink.draftSessionID($0.sessionID) },
            startedGroupSetups: startedGroupSetups.isEmpty ? nil : startedGroupSetups.sorted(),
            awaitingRightSetIDs: awaitingRightSetIDs.isEmpty ? nil : awaitingRightSetIDs.map(\.uuidString).sorted()
        )
    }

    /// Picks up a saved session where it was: its sets, notes, picks
    /// and place in the workout, and the session clock and any running rest
    /// resynced from the stored dates. Runs once the slots are built.
    private func restore(_ draft: WorkoutDraft) {
        let now = Date()
        startedAt = draft.startedAt
        elapsedSeconds = draft.elapsedSeconds(now: now)
        readiness = draft.readiness
        correctionBaseline = draft.correctionBaseline
        selectedChoices = draft.selectedChoices
        logs = draft.logs
        exerciseNotes = draft.exerciseNotes
        sessionNotes = draft.sessionNotes
        restAdjustments = draft.restAdjustments
        startedGroupSetups = Set(draft.startedGroupSetups ?? [])
        awaitingRightSetIDs = Set((draft.awaitingRightSetIDs ?? []).compactMap(UUID.init(uuidString:)))
        if let position = draft.guidedPosition {
            skipState?.restoreSkips(slotIDs: Set(position.skippedSlotIDs), sectionIDs: Set(position.skippedSectionIDs))
            currentSlotIndex = min(max(0, position.slotIndex), slots.count)
            currentMemberIndex = max(0, position.memberIndex)
            currentRound = max(1, position.round)
            isRightPass = position.isRightPass ?? false
        }
        if let rest = draft.rest, let id = rest.id, let remaining = draft.remainingRest(now: now) {
            startRest(remaining: remaining, total: max(rest.total, remaining), restID: id, planned: rest.planned)
        }
    }

    // MARK: - Embedded Section

    /// Opens an embedded run on the session's sets so far, at the section's
    /// first unlogged set, with any Choose one group already logged picked.
    private func startEmbedded(_ embedded: AppLeadsEmbedding) {
        logs = embedded.logs
        awaitingRightSetIDs = embedded.awaitingRightSetIDs
        elapsedSeconds = embedded.elapsedSeconds
        selectedChoices = AppLeadsSectionRun.loggedChoices(slots: slots, logs: logs)
        // A left logged in the list resumes on its right pass.
        let start = AppLeadsSectionRun.startPosition(slots: slots, logs: logs, awaitingRight: awaitingRightSetIDs)
        currentSlotIndex = start.slotIndex
        currentMemberIndex = start.memberIndex
        currentRound = start.round
        isRightPass = start.isRightPass
    }

    /// Embedded, hands back once every set of the section is logged — not
    /// while a left is still waiting for its right.
    private func returnToListIfSectionDone() {
        if embedded != nil,
           AppLeadsSectionRun.isComplete(slots: slots, logs: logs, awaitingRight: awaitingRightSetIDs) {
            returnToList()
        }
    }

    /// Hands the sets and any running rest back to the You Lead list, once.
    private func returnToList() {
        guard let embedded, !handedBack else { return }
        handedBack = true
        restTask?.cancel()
        cancelExerciseCountdown()
        let rest = isResting ? restingFor.flatMap { restingFor in
            restEndDate.map { AppLeadsEmbedding.ReturnedRest(id: restingFor.id, endsAt: $0, total: restTotalSeconds) }
        } : nil
        embedded.onReturn(logs, awaitingRightSetIDs, rest, elapsedSeconds)
        dismiss()
    }

    // MARK: - First Workout Tour

    private func loadTourCallouts() {
        guard tourUserID == nil, FirstWorkoutTour.runs(),
              FirstWorkoutTour.sessionShowsCallouts(isEmbedded: embedded != nil, isTogether: together != nil,
                                                    isResumed: resuming != nil, isFreeForm: workout.id.isEmpty),
              let userID = userSession.profile?.id else { return }
        tourUserID = userID
        tourCallouts = FirstWorkoutTour.calloutsToShow(for: userID)
    }

    /// A callout still to show, counted as shown once it appears.
    @ViewBuilder
    private func tourCallout(_ callout: FirstWorkoutTour.Callout, _ text: String, arrow: TourCallout.Arrow) -> some View {
        if let tourUserID, tourCallouts.contains(callout) {
            TourCallout(text: text, arrow: arrow) {
                dismissTourCallout(callout)
            }
            .accessibilityIdentifier("tourCallout-\(callout.rawValue)")
            .onAppear { FirstWorkoutTour.markSeen(callout, for: tourUserID) }
        }
    }

    /// Dismissed by a tap on it or by using the control it points at.
    private func dismissTourCallout(_ callout: FirstWorkoutTour.Callout) {
        guard tourCallouts.contains(callout) else { return }
        withAnimation(reduceMotion ? nil : .easeInOut(duration: 0.2)) {
            _ = tourCallouts.remove(callout)
        }
        if let tourUserID { FirstWorkoutTour.markSeen(callout, for: tourUserID) }
    }

    // MARK: - Finish & Save

    /// Runs once the finish sheet has gone, so the completion screen doesn't
    /// present over a dismissing sheet.
    private func finishIfRequested() {
        guard finishRequested else { return }
        finishRequested = false
        finish()
    }

    /// The together session the log names: one the user took part in and
    /// did not leave.
    private var finishingTogetherSessionID: String? {
        guard embedded == nil, let togetherClient, togetherLink != .left else { return nil }
        return togetherClient.sessionID.uuidString.lowercased()
    }

    private func finish() {
        guard policy.savesWorkoutLog else { return }
        isSaving = true
        let duration = elapsedSeconds
        var allSets: [SetLogInput] = []
        var setNumber = 1
        let persistedIDs = Set(initialExercises.map(\.id))
        let allExercises = slots.flatMap(\.members)
        for ex in allExercises {
            let isBand = ex.resistanceType == "band"
            let exerciseID = persistedIDs.contains(ex.id) ? ex.id : ""
            for logged in logs[ex.id] ?? [] {
                allSets.append(SetLogInput(
                    exerciseID: exerciseID,
                    movementName: logged.chosenName ?? ex.movementName,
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
                        chosen: logged.chosenName, exerciseName: ex.exerciseName, isPersisted: !exerciseID.isEmpty
                    )
                ))
                setNumber += 1
            }
        }
        let noteInputs: [ExerciseNoteInput] = allExercises.compactMap { ex in
            let text = exerciseNotes[ex.id] ?? ""
            guard !text.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty else { return nil }
            let exerciseID = persistedIDs.contains(ex.id) ? ex.id : ""
            return ExerciseNoteInput(exerciseID: exerciseID, movementName: ex.slotLoggedName ?? ex.movementName, notes: text)
        }
        let correctionBaseline = self.correctionBaseline
        let clientLogID = self.clientLogID
        Task {
            // Persist any laterality corrections made during the session (best-effort).
            // A slot's laterality is its picked exercise's, not a correction.
            for ex in allExercises where persistedIDs.contains(ex.id) && !ex.isSlot {
                if correctionBaseline.lateralityChanged(for: ex) {
                    _ = try? await APIClient.shared.updateWorkoutExercise(
                        workoutId: workout.id, exerciseId: ex.id,
                        movementId: ex.movementId, movementName: ex.movementName,
                        exerciseName: ex.exerciseName, exerciseType: ex.exerciseType,
                        section: ex.section, sectionId: ex.sectionId,
                        suggestedSets: ex.suggestedSets,
                        suggestedReps: ex.suggestedReps, resistanceType: ex.resistanceType,
                        weightType: ex.weightType, laterality: ex.laterality,
                        suggestedDuration: ex.suggestedDuration, suggestedDistance: ex.suggestedDistance,
                        distanceUnit: ex.distanceUnit, restDuration: ex.restDuration,
                        interSideRestSec: ex.interSideRestSec, notes: ex.notes,
                        supersetId: ex.supersetId, videoURL: ex.videoURL,
                        isOptional: ex.isOptional)
                }
            }
            do {
                let notesValue = sessionNotes.trimmingCharacters(in: .whitespacesAndNewlines)
                let save: (String?) async throws -> WorkoutLog = { togetherSessionID in
                    if OnboardingUITestStub.isEnabled {
                        return OnboardingUITestStub.shared.saveLog(
                            workoutID: workout.id, scheduledWorkoutID: scheduledWorkoutID, durationSeconds: duration)
                    }
                    return try await APIClient.shared.createWorkoutLog(
                        workoutID: workout.id.isEmpty ? nil : workout.id,
                        scheduledWorkoutID: scheduledWorkoutID,
                        gymId: gymId,
                        durationSeconds: duration,
                        sessionMode: "appLeads",
                        notes: notesValue.isEmpty ? nil : notesValue,
                        sessionRPE: sessionRPE,
                        readiness: readiness,
                        sets: allSets,
                        exerciseNotes: noteInputs,
                        togetherSessionID: togetherSessionID,
                        clientLogID: clientLogID
                    )
                }
                // A session followed with the group ties its log to the
                // others'; if the session refuses it, the log is
                // still the user's own and saves without it.
                let log: WorkoutLog
                if let sessionID = finishingTogetherSessionID {
                    do {
                        log = try await save(sessionID)
                    } catch APIError.httpError(403, _) {
                        log = try await save(nil)
                    }
                } else {
                    log = try await save(nil)
                }
                await MainActor.run {
                    WorkoutDraftStore.shared.remove()
                    savedLog = log
                    showCompletion = true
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

    // MARK: - Helpers

    private func showPainToast() {
        withAnimation { showPainLoggedToast = true }
        Task {
            try? await Task.sleep(for: .seconds(2))
            await MainActor.run { withAnimation { showPainLoggedToast = false } }
        }
    }

    private func setDescription(_ set: LoggedSet, exercise: WorkoutExercise) -> String {
        let isBand = exercise.resistanceType == "band"
        var desc: String
        switch exercise.exerciseType {
        case "timer", "cardio":
            if set.isUnilateral, let dr = set.durationRight {
                let ls = set.durationSeconds.map { "\($0)s" } ?? "—"
                desc = "L \(ls) · R \(dr)s"
            } else {
                desc = set.durationSeconds.map { "\($0)s" } ?? "—"
            }
        case "distance":
            desc = SetSummary.distance(
                set.distance,
                right: set.isUnilateral ? set.distanceRight : nil,
                unit: set.distanceUnit ?? exercise.distanceUnit ?? "m"
            )
        default:
            if isBand {
                let band = set.bandColor.isEmpty ? "—" : set.bandColor
                let reps = set.reps.map { "\($0) reps" } ?? "—"
                desc = "\(band) · \(reps)"
            } else if set.isUnilateral {
                let lParts = unilateralSideLabel(weight: set.weight, reps: set.reps, unit: set.weightUnit)
                let rParts = unilateralSideLabel(weight: set.weightRight, reps: set.repsRight, unit: set.weightUnit)
                desc = "L \(lParts) · R \(rParts)"
            } else {
                desc = SetSummary.describe(reps: set.reps, weight: exercise.logsWeight ? set.weight : nil, unit: set.weightUnit)
            }
        }
        if let side = exercise.laterality.sideTag { desc += " \(side)" }
        if let rir = RepsInReserve.summary(left: set.rir, right: set.rirRight) { desc += " · \(rir)" }
        if let reason = set.terminationReason, reason != .hitTarget { desc += " · \(reason.label)" }
        return desc
    }

    private func unilateralSideLabel(weight: Double?, reps: Int?, unit: String) -> String {
        SetSummary.side(reps: reps, weight: weight, unit: unit)
    }

    private func formatTime(_ seconds: Int) -> String {
        let h = seconds / 3600
        let m = (seconds % 3600) / 60
        let s = seconds % 60
        if h > 0 { return String(format: "%d:%02d:%02d", h, m, s) }
        return String(format: "%d:%02d", m, s)
    }

    // MARK: - Slot Building

    /// Groups exercises into ordered slots, collapsing superset members into a single slot each.
    private static func buildSlots(exercises: [WorkoutExercise], supersets: [Superset], sections: [WorkoutSection]) -> [WorkoutSlot] {
        WorkoutSlot.build(exercises: exercises, supersets: supersets, sections: sections)
    }

    private static func sortedExercises(_ items: [WorkoutExercise], sections: [WorkoutSection]) -> [WorkoutExercise] {
        let order = Dictionary(uniqueKeysWithValues:
            WorkoutSection.ordered(sections).enumerated().map { ($0.element.id, $0.offset) })
        return items.sorted {
            let si = $0.sectionId.flatMap { order[$0] } ?? Int.max
            let sj = $1.sectionId.flatMap { order[$0] } ?? Int.max
            if si != sj { return si < sj }
            return $0.sortOrder < $1.sortOrder
        }
    }
}

// MARK: - Looping Video Background

/// A UIViewRepresentable that renders an AVQueuePlayer via AVPlayerLayer — no playback controls,
/// fills its frame, intended for use as a blurred background.
private struct LoopingVideoView: UIViewRepresentable {
    let player: AVQueuePlayer

    func makeUIView(context: Context) -> PlayerView {
        let view = PlayerView()
        view.player = player
        view.playerLayer.videoGravity = .resizeAspectFill
        return view
    }

    func updateUIView(_ uiView: PlayerView, context: Context) {
        uiView.player = player
    }

    // UIView subclass that uses AVPlayerLayer as its backing layer.
    class PlayerView: UIView {
        override class var layerClass: AnyClass { AVPlayerLayer.self }

        // Guaranteed by layerClass above returning AVPlayerLayer.self.
        var playerLayer: AVPlayerLayer { layer as! AVPlayerLayer }

        var player: AVQueuePlayer? {
            get { playerLayer.player as? AVQueuePlayer }
            set { playerLayer.player = newValue }
        }
    }
}
