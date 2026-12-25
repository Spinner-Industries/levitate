import SwiftUI
import AuthKit
import UIKit

// MARK: - Exercise Card

private let cardioModalityOptions: [(String, String)] = [
    ("any",       "Any"),
    ("run",       "Run"),
    ("bike",      "Bike"),
    ("row",       "Row"),
    ("ski",       "Ski Erg"),
    ("jump_rope", "Jump Rope"),
]

private func cardioModalityLabel(_ modality: String) -> String {
    cardioModalityOptions.first { $0.0 == modality }?.1 ?? modality.capitalized
}

struct ExerciseCard: View {
    let exercise: WorkoutExercise
    let logs: [LoggedSet]
    var latestLoggedSetID: UUID? = nil
    var recentSets: [SetLog] = []
    @Binding var input: ExerciseInput
    var focus: FocusState<SetInputFocus?>.Binding
    @Binding var noteText: String
    @Binding var selectedMovementName: String?
    /// Kept by the session, so a card that collapses and reopens keeps it.
    @Binding var showsDetails: Bool
    var injuries: [Injury] = []
    var canRemove: Bool
    var activeTimerSeconds: Int? = nil
    var onAddSet: () -> Void
    var onDeleteSet: (UUID) -> Void
    var onEditSet: (UUID, ExerciseInput) -> Void = { _, _ in }
    var onRemoveExercise: () -> Void
    /// Nil hides "Remove from Group": the card isn't a member of a superset.
    var onRemoveFromGroup: (() -> Void)? = nil
    var onSetLaterality: (Laterality) -> Void = { _ in }
    var onLogPain: () -> Void = {}
    /// Nil hides "Flag exercise": the row has no catalog exercise to report.
    var onFlag: (() -> Void)? = nil
    var onToggleTermination: (UUID, SetTerminationReason) -> Void = { _, _ in }
    /// The side the running timer is for, on a unilateral exercise.
    var activeTimerSide: TimedSide? = nil
    var onStartTimer: () -> Void = {}
    /// Starts the timer for one side of a unilateral exercise.
    var onStartSideTimer: (TimedSide) -> Void = { _ in }
    var onStopTimerEarly: () -> Void = {}
    var onCollapse: (() -> Void)? = nil
    var onSelectCardioModality: ((String) -> Void)? = nil

    @State private var showBandPicker = false
    @State private var showPosePreview = false
    @State private var showNote = false
    @State private var cardioModality = "any"
    /// The logged set open in the inline editor.
    @State private var editingSetID: UUID?
    @ScaledMetric(relativeTo: .subheadline) private var loggedSetLabelWidth: CGFloat = 52
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize
    @AppStorage("weightUnit") private var weightUnit = "lb"
    @Environment(\.accessibilityReduceMotion) private var reduceMotion

    private var isBand: Bool { exercise.resistanceType == "band" }

    /// Last time's set fills reps and weight, so only set exercises offer it.
    private var quickFills: Bool { ["set", "interval"].contains(exercise.exerciseType) }

    private var repsPlaceholder: String {
        exercise.suggestedReps.map { String($0) } ?? "Reps"
    }

    private func focusKey(_ field: SetInputFocus.Field) -> SetInputFocus {
        SetInputFocus(exerciseID: exercise.id, field: field)
    }

    private var durationPlaceholder: String {
        exercise.suggestedDuration.map { String($0) }
            ?? SessionLayout.fieldPlaceholder("Duration (s)", typeSize: dynamicTypeSize)
    }

    private var distancePlaceholder: String {
        guard let dist = exercise.suggestedDistance else {
            return SessionLayout.fieldPlaceholder("Distance", typeSize: dynamicTypeSize)
        }
        return dist.truncatingRemainder(dividingBy: 1) == 0 ? String(Int(dist)) : String(dist)
    }

    private var displayMovementName: String {
        selectedMovementName.map { exercise.title(switchedTo: $0) } ?? exercise.movementName
    }

    private var reference: ExerciseReference {
        ExerciseReference(exercise: exercise, selectedAlternative: selectedMovementName)
    }

    /// Numbered instructions, then movement notes. Styled to match App-Leads
    /// mode's cue block.
    @ViewBuilder
    private var formCues: some View {
        let steps = reference.instructions
        if !steps.isEmpty {
            VStack(alignment: .leading, spacing: 8) {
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
        }
        if let notes = reference.movementNotes {
            Text(notes)
                .font(.subheadline)
                .foregroundStyle(.secondary)
                .padding(10)
                .frame(maxWidth: .infinity, alignment: .leading)
                .cardStyle(.tinted(Color.Theme.accent), radius: Theme.Radius.small)
        }
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 12) {
            // Header
            HStack(alignment: .top) {
                VStack(alignment: .leading, spacing: 2) {
                    Text(exercise.title(switchedTo: selectedMovementName))
                        .font(.title3.bold())
                    Text(setProgressText)
                        .font(.subheadline.weight(.semibold))
                        .foregroundStyle(Color.Theme.accent)
                        .accessibilityIdentifier("setProgress")
                    if let side = exercise.laterality.sideName {
                        Text(side)
                            .font(.caption.bold())
                            .foregroundStyle(Color.Theme.accent)
                    }
                }
                Spacer()
                // A curated video is one tap away beside the name.
                if let link = reference.watchLink, link.isVideo {
                    Link(destination: link.url) {
                        Image(systemName: link.systemImage)
                            .font(.title3)
                            .foregroundStyle(Color.Theme.accent)
                            .frame(width: 44, height: 44)
                    }
                    .accessibilityLabel(link.title)
                    .accessibilityIdentifier("watchVideoButton")
                }
                Menu {
                    Button { showNote = true } label: {
                        Label(noteText.isEmpty ? "Add Note" : "Edit Note", systemImage: "note.text")
                    }
                    if let link = reference.watchLink {
                        Link(destination: link.url) {
                            Label(link.title, systemImage: link.systemImage)
                        }
                    }
                    Button { withAnimation { showsDetails.toggle() } } label: {
                        Label(showsDetails ? "Hide Form Cues" : "Form Cues & Video", systemImage: "info.circle")
                    }
                    if reference.pose != nil {
                        Button { showPosePreview = true } label: {
                            Label("Show Pose", systemImage: "figure.strengthtraining.traditional")
                        }
                    }
                    Picker(selection: Binding(get: { exercise.laterality }, set: { onSetLaterality($0) })) {
                        ForEach(Laterality.allCases, id: \.self) { Text($0.accessibilityLabel).tag($0) }
                    } label: { Label("Sides", systemImage: "arrow.left.and.right") }
                    .pickerStyle(.menu)
                    if !injuries.isEmpty {
                        Button { onLogPain() } label: { Label("Log Pain", systemImage: "bolt.heart") }
                    }
                    if let onFlag {
                        Button { onFlag() } label: {
                            Label("Flag exercise", systemImage: "flag")
                        }
                    }
                    if let onRemoveFromGroup {
                        Button { onRemoveFromGroup() } label: {
                            Label(WorkoutGroupAuthoring.removeFromGroupTitle, systemImage: "rectangle.stack.badge.minus")
                        }
                    }
                    // Away from Add Note: a tap meant for one mustn't fold the card.
                    if let onCollapse {
                        Button { onCollapse() } label: { Label("Collapse", systemImage: "chevron.up") }
                    }
                    if canRemove {
                        Button(role: .destructive) { onRemoveExercise() } label: {
                            Label("Remove Exercise", systemImage: "trash")
                        }
                    }
                } label: {
                    Image(systemName: "ellipsis.circle")
                        .font(.title3)
                        .foregroundStyle(.secondary)
                        .frame(width: 44, height: 44)
                }
                .accessibilityLabel("Exercise actions")
            }

            // Above the target, so the lift is chosen before its numbers are read.
            if let alts = exercise.alternatives, !alts.isEmpty {
                alternativePicker(primaryName: exercise.movementName)
            }
            if let notes = reference.alternativeNotes {
                Text(notes)
                    .font(.subheadline)
                    .foregroundStyle(.secondary)
                    .padding(10)
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .background(Color(.tertiarySystemFill))
                    .clipShape(RoundedRectangle(cornerRadius: 8))
            }

            // Loading / coaching note (sets, RIR ramp, progression cues). Shown
            // here in You-Lead mode too, matching App-Leads — it's the key
            // prescription detail while training, not just when editing.
            if let notes = exercise.notes, !notes.isEmpty {
                Text(notes)
                    .font(.subheadline)
                    .foregroundStyle(.secondary)
                    .padding(10)
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .background(Color(.tertiarySystemFill))
                    .clipShape(RoundedRectangle(cornerRadius: 8))
            }

            targetBlock

            // Logged sets: tap one to edit it in place, swipe it away to delete.
            if !logs.isEmpty {
                Divider()
                ForEach(Array(logs.enumerated()), id: \.element.id) { index, set in
                    if editingSetID == set.id {
                        LoggedSetEditor(
                            set: set, exercise: exercise, focus: focus,
                            onSave: { input in
                                onEditSet(set.id, input)
                                editingSetID = nil
                            },
                            onCancel: { editingSetID = nil },
                            onDelete: {
                                editingSetID = nil
                                onDeleteSet(set.id)
                            }
                        )
                    } else {
                        SwipeToDeleteRow(onDelete: { onDeleteSet(set.id) }) {
                            loggedSetRow(index: index, set: set)
                                .contentShape(Rectangle())
                                .onTapGesture { editingSetID = set.id }
                                .background(Color.Theme.surface)
                        }
                    }
                }
                Divider()
            }

            // Input row
            inputRow

            // Primary action (Log Set / Stop Early). Rest lives in its own pane below.
            let actions = dynamicTypeSize.isAccessibilitySize
                ? AnyLayout(VStackLayout(spacing: 8)) : AnyLayout(HStackLayout(spacing: 8))
            actions {
                Group {
                    if activeTimerSeconds != nil, exercise.timedTarget == nil {
                        Button(action: onStopTimerEarly) {
                            Label("Done", systemImage: "checkmark.circle.fill")
                                .frame(maxWidth: .infinity)
                        }
                        .buttonStyle(.bordered)
                    } else if activeTimerSeconds != nil {
                        Button(action: onStopTimerEarly) {
                            Label("Stop Early", systemImage: "stop.circle.fill")
                                .frame(maxWidth: .infinity)
                        }
                        .buttonStyle(.bordered)
                        .tint(Color.Theme.warning)
                    } else {
                        Button(action: onAddSet) {
                            Text("Log Set \(logs.count + 1)")
                                .font(.title3.bold())
                                .frame(maxWidth: .infinity, minHeight: 44)
                        }
                        .buttonStyle(.borderedProminent)
                        .controlSize(.large)
                        .accessibilityIdentifier("logSetButton")
                    }
                }
            }

            // The note is edited from the ellipsis menu; once written it shows
            // here so it isn't forgotten.
            if !noteText.isEmpty {
                Button { showNote = true } label: {
                    Label(noteText, systemImage: "note.text")
                        .font(.subheadline)
                        .foregroundStyle(.secondary)
                        .lineLimit(SessionLayout.previewLineLimit(2, typeSize: dynamicTypeSize))
                        .frame(maxWidth: .infinity, alignment: .leading)
                }
                .buttonStyle(.plain)
                .accessibilityHint("Edits this exercise's note")
            }

            details
        }
        .padding()
        .cardStyle(.emphasised())
        .sheet(isPresented: $showPosePreview) {
            if let pose = reference.pose {
                PoseFigurePreviewSheet(pose: pose, name: exercise.displayName)
            }
        }
        .sheet(isPresented: $showNote) {
            SessionNotesSheet(notes: $noteText, title: selectedMovementName ?? exercise.displayName)
        }
        .sheet(isPresented: $showBandPicker) {
            BandPickerSheet(brand: $input.bandBrand, color: $input.bandColor)
        }
        .task(id: exercise.id) {
            cardioModality = exercise.cardio?.modality ?? "any"
        }
    }

    /// Reference content — the video or YouTube link, instructions and movement
    /// notes — under the inputs once Form Cues & Video is picked from the
    /// ellipsis menu.
    @ViewBuilder
    private var details: some View {
        if showsDetails {
            if let link = reference.watchLink {
                Link(destination: link.url) {
                    Label(link.title, systemImage: link.systemImage)
                        .frame(maxWidth: .infinity)
                }
                .buttonStyle(.bordered)
                .controlSize(.small)
                .accessibilityIdentifier("formCuesWatchLink")
            }
            formCues
        }
    }

    @ViewBuilder
    private func alternativePicker(primaryName: String) -> some View {
        Menu {
            ForEach(Array(exercise.switchOptions(plannedTitle: primaryName).enumerated()), id: \.offset) { _, option in
                Button {
                    selectedMovementName = option.name
                } label: {
                    HStack {
                        Text(option.title)
                        if selectedMovementName == option.name {
                            Image(systemName: "checkmark")
                        }
                    }
                }
            }
        } label: {
            HStack(spacing: 8) {
                Image(systemName: "arrow.left.arrow.right")
                    .font(.subheadline.weight(.semibold))
                    .foregroundStyle(Color.Theme.accent)
                Text(displayMovementName)
                    .font(.subheadline.weight(.semibold))
                    .foregroundStyle(.primary)
                    .multilineTextAlignment(.leading)
                Spacer(minLength: 0)
                Image(systemName: "chevron.up.chevron.down")
                    .font(.caption.weight(.semibold))
                    .foregroundStyle(.secondary)
            }
            .padding(.horizontal, 12)
            .frame(maxWidth: .infinity, minHeight: 44)
            .background(Color(.tertiarySystemFill), in: RoundedRectangle(cornerRadius: 10))
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .accessibilityLabel("Switch exercise")
        .accessibilityValue(displayMovementName)
        .accessibilityIdentifier("alternativePicker")
    }

    // Compact reps-in-reserve selector, sized to sit inline with the reps/weight/duration fields.
    /// Reps in reserve, always on screen under the inputs: one row per side
    /// an exercise logs. Cleared after every logged set (`clearRIR`).
    private var rirControls: some View {
        VStack(alignment: .leading, spacing: 6) {
            RIRExplainer()
            if exercise.logsEachSide {
                RIRSegmentedControl(selection: $input.rir, side: "L")
                RIRSegmentedControl(selection: $input.rirRight, side: "R")
            } else {
                RIRSegmentedControl(selection: $input.rir)
            }
        }
    }

    private var unilateralDistanceRow: some View {
        let unit = exercise.distanceUnit ?? "m"
        return VStack(spacing: 6) {
            HStack(spacing: 8) {
                SideLabel("L")
                TextField(distancePlaceholder, text: $input.distanceText)
                    .keyboardType(.decimalPad)
                    .textFieldStyle(.roundedBorder)
                    .focused(focus, equals: focusKey(.distance))
                    .accessibilityLabel("Distance")
                Text(unit).foregroundStyle(.secondary).fixedSize().frame(minWidth: 32)
            }
            HStack(spacing: 8) {
                SideLabel("R")
                TextField(distancePlaceholder, text: $input.distanceRightText)
                    .keyboardType(.decimalPad)
                    .textFieldStyle(.roundedBorder)
                    .focused(focus, equals: focusKey(.distanceRight))
                    .accessibilityLabel("Distance")
                Text(unit).foregroundStyle(.secondary).fixedSize().frame(minWidth: 32)
            }
        }
    }

    @ViewBuilder
    private func loggedSetRow(index: Int, set: LoggedSet) -> some View {
        if workoutLoggedSetStacksDescription(at: dynamicTypeSize) {
            // The check sits outside the column so the description lines up under "Set N".
            HStack(alignment: .firstTextBaseline) {
                loggedSetCheck(set)
                VStack(alignment: .leading, spacing: 4) {
                    HStack {
                        loggedSetLabel(index)
                        loggedSetSwatch(set)
                        Spacer()
                        loggedSetActions(set)
                    }
                    loggedSetDescription(set)
                }
            }
        } else {
            HStack {
                loggedSetCheck(set)
                loggedSetLabel(index)
                loggedSetDescription(set)
                loggedSetSwatch(set)
                Spacer()
                loggedSetActions(set)
            }
        }
    }

    private func loggedSetCheck(_ set: LoggedSet) -> some View {
        SetLoggedCheck(bounces: Celebration.bouncesCheck(
            setID: set.id, latestLoggedSetID: latestLoggedSetID, reduceMotion: reduceMotion))
            .font(.subheadline)
            .accessibilityHidden(true)
    }

    private func loggedSetLabel(_ index: Int) -> some View {
        Text("Set \(index + 1)")
            .font(.subheadline.bold())
            .lineLimit(1)
            .fixedSize()
            .frame(minWidth: loggedSetLabelWidth, alignment: .leading)
            .accessibilityIdentifier("loggedSetLabel")
    }

    private func loggedSetDescription(_ set: LoggedSet) -> some View {
        Text(setDescription(set))
            .font(.subheadline)
            .foregroundStyle(.secondary)
            .fixedSize(horizontal: false, vertical: true)
            .accessibilityIdentifier("loggedSetDescription")
            // No button trait: it would turn the text into a button for UI tests and automated QA.
            .accessibilityHint("Edits this set")
    }

    @ViewBuilder
    private func loggedSetSwatch(_ set: LoggedSet) -> some View {
        if isBand && !set.bandColor.isEmpty {
            Circle()
                .fill(bandSwatchColor(brand: set.bandBrand, color: set.bandColor))
                .frame(width: 12, height: 12)
        }
    }

    @ViewBuilder
    private func loggedSetActions(_ set: LoggedSet) -> some View {
        if set.asksWhyShort {
            WhyShortChipView(set: set) { reason in onToggleTermination(set.id, reason) }
        }
        if set.isWorking {
            SetQuickActions(set: set) { reason in onToggleTermination(set.id, reason) }
        }
    }

    @ViewBuilder
    private func sideTimerButton(_ side: TimedSide) -> some View {
        if exercise.isTimed {
            Button { onStartSideTimer(side) } label: { Image(systemName: "timer") }
                .buttonStyle(.bordered)
                .accessibilityLabel(side == .left ? "Start Left Timer" : "Start Right Timer")
                .accessibilityIdentifier(side == .left ? "startLeftTimer" : "startRightTimer")
        }
    }

    /// The reps fields of a set logged without a weight (bodyweight or a band):
    /// an L and an R row when the exercise logs each side, one row otherwise.
    @ViewBuilder
    private func repsOnlyInput(isUnilateral: Bool) -> some View {
        if isUnilateral {
            // At accessibility sizes the stepper drops below each side's field,
            // as in App Leads; beside it the target had no width left.
            let sideLayout = SessionLayout.stacksControls(typeSize: dynamicTypeSize)
                ? AnyLayout(VStackLayout(alignment: .leading, spacing: 6))
                : AnyLayout(HStackLayout(spacing: 8))
            VStack(spacing: 6) {
                sideLayout {
                    HStack(spacing: 8) {
                        SideLabel("L")
                        TextField(repsPlaceholder, text: $input.leftRow(.reps))
                            .keyboardType(.numberPad)
                            .textFieldStyle(.roundedBorder)
                            .focused(focus, equals: focusKey(.reps))
                            .accessibilityIdentifier("repsField")
                        Text("reps").foregroundStyle(.secondary).fixedSize()
                    }
                    QuickStepper(text: $input.leftRow(.reps), noun: "reps",
                                 step: Double(SetQuickFill.repsStep), side: "L")
                }
                sideLayout {
                    HStack(spacing: 8) {
                        SideLabel("R")
                        TextField(repsPlaceholder, text: $input.rightRow(.reps))
                            .keyboardType(.numberPad)
                            .textFieldStyle(.roundedBorder)
                            .focused(focus, equals: focusKey(.repsRight))
                        Text("reps").foregroundStyle(.secondary).fixedSize()
                    }
                    QuickStepper(text: $input.rightRow(.reps), noun: "reps",
                                 step: Double(SetQuickFill.repsStep), side: "R")
                }
            }
        } else {
            HStack(spacing: 8) {
                TextField(repsPlaceholder, text: $input.repsText)
                    .keyboardType(.numberPad)
                    .textFieldStyle(.roundedBorder)
                    .focused(focus, equals: focusKey(.reps))
                    .accessibilityIdentifier("repsField")
                QuickStepper(text: $input.repsText, noun: "reps", step: Double(SetQuickFill.repsStep))
            }
        }
    }

    @ViewBuilder
    private var inputRow: some View {
        let isUnilateral = exercise.logsEachSide
        VStack(spacing: 8) {
            switch exercise.exerciseType {
            case "timer":
                if let remaining = activeTimerSeconds {
                    HStack {
                        Image(systemName: "timer")
                            .foregroundStyle(Color.Theme.accent)
                        if let side = activeTimerSide {
                            Text(side.label)
                                .font(.title2.bold())
                                .foregroundStyle(Color.Theme.accent)
                                .accessibilityLabel(side == .left ? "Left side" : "Right side")
                        }
                        Text(timerFormat(remaining))
                            .font(.title2.monospacedDigit().bold())
                            .foregroundStyle(Color.Theme.accent)
                            .contentTransition(.numericText())
                            .animation(.default, value: remaining)
                        Spacer()
                    }
                } else if isUnilateral {
                    // Each side has its own timer: timing one fills its row,
                    // and the set logs once both sides are timed.
                    VStack(spacing: 6) {
                        HStack(spacing: 8) {
                            SideLabel("L")
                            TextField(durationPlaceholder, text: $input.durationText)
                                .keyboardType(.numberPad)
                                .textFieldStyle(.roundedBorder)
                                .focused(focus, equals: focusKey(.duration))
                                .accessibilityLabel("Duration in seconds")
                            Text("s").foregroundStyle(.secondary)
                            sideTimerButton(.left)
                        }
                        HStack(spacing: 8) {
                            SideLabel("R")
                            TextField(durationPlaceholder, text: $input.durationRightText)
                                .keyboardType(.numberPad)
                                .textFieldStyle(.roundedBorder)
                                .focused(focus, equals: focusKey(.durationRight))
                                .accessibilityLabel("Duration in seconds")
                            Text("s").foregroundStyle(.secondary)
                            sideTimerButton(.right)
                        }
                    }
                } else {
                    HStack(spacing: 8) {
                        TextField(durationPlaceholder, text: $input.durationText)
                            .keyboardType(.numberPad)
                            .textFieldStyle(.roundedBorder)
                            .focused(focus, equals: focusKey(.duration))
                            .accessibilityLabel("Duration in seconds")
                        if exercise.isTimed {
                            Button { onStartTimer() } label: {
                                Image(systemName: "timer")
                            }
                            .buttonStyle(.bordered)
                            .accessibilityLabel("Start Timer")
                        }
                    }
                }
            case "cardio":
                VStack(alignment: .leading, spacing: 8) {
                    ScrollView(.horizontal, showsIndicators: false) {
                        HStack(spacing: 8) {
                            ForEach(cardioModalityOptions, id: \.0) { option in
                                Button {
                                    cardioModality = option.0
                                    onSelectCardioModality?(option.0)
                                } label: {
                                    Text(option.1)
                                        .font(.subheadline)
                                        .padding(.horizontal, 12)
                                        .padding(.vertical, 6)
                                        .background(cardioModality == option.0 ? Color.Theme.accent : Color(.tertiarySystemFill))
                                        .foregroundStyle(cardioModality == option.0 ? Color.Theme.onTint : Color.primary)
                                        .clipShape(Capsule())
                                }
                                .buttonStyle(.plain)
                            }
                        }
                        .padding(.vertical, 2)
                    }
                    if let remaining = activeTimerSeconds {
                        HStack {
                            Image(systemName: "timer").foregroundStyle(Color.Theme.accent)
                            Text(timerFormat(remaining))
                                .font(.title2.monospacedDigit().bold())
                                .foregroundStyle(Color.Theme.accent)
                                .contentTransition(.numericText())
                                .animation(.default, value: remaining)
                            Spacer()
                        }
                    } else {
                        HStack(spacing: 8) {
                            TextField(durationPlaceholder, text: $input.durationText)
                                .keyboardType(.numberPad)
                                .textFieldStyle(.roundedBorder)
                                .focused(focus, equals: focusKey(.duration))
                                .accessibilityLabel("Duration in seconds")
                            if exercise.isTimed {
                                Button { onStartTimer() } label: {
                                    Image(systemName: "timer")
                                }
                                .buttonStyle(.bordered)
                                .accessibilityLabel("Start Timer")
                            }
                        }
                    }
                }
            case "distance":
                if isUnilateral {
                    unilateralDistanceRow
                } else {
                    HStack(spacing: 8) {
                        TextField(distancePlaceholder, text: $input.distanceText)
                            .keyboardType(.decimalPad)
                            .textFieldStyle(.roundedBorder)
                            .focused(focus, equals: focusKey(.distance))
                            .accessibilityLabel("Distance")
                        Text(exercise.distanceUnit ?? "m")
                            .foregroundStyle(.secondary)
                            .fixedSize()
                            .frame(minWidth: 32)
                    }
                }
            default: // "set"
                if isBand {
                    // Two lines: the band label, reps, steppers and RIR overrun a phone's width on one.
                    VStack(alignment: .leading, spacing: 8) {
                        Button { showBandPicker = true } label: {
                            HStack(spacing: 6) {
                                Circle()
                                    .fill(bandSwatchColor(brand: input.bandBrand, color: input.bandColor))
                                    .frame(width: 16, height: 16)
                                Text(input.bandColor.isEmpty ? "Pick band" : "\(input.bandBrand) · \(input.bandColor)")
                                    .font(.subheadline)
                                    .foregroundStyle(.primary)
                                Image(systemName: "chevron.down")
                                    .font(.caption2)
                                    .foregroundStyle(.secondary)
                            }
                            .padding(.horizontal, 10)
                            .padding(.vertical, 7)
                            .background(Color(.tertiarySystemFill))
                            .clipShape(RoundedRectangle(cornerRadius: 8))
                        }
                        .buttonStyle(.plain)
                        repsOnlyInput(isUnilateral: isUnilateral)
                    }
                } else if !exercise.logsWeight {
                    repsOnlyInput(isUnilateral: isUnilateral)
                } else {
                    WeightedSetInput(input: $input, isUnilateral: isUnilateral,
                                     weightUnit: weightUnit,
                                     weightStep: SetQuickFill.weightStep(unit: weightUnit, weightType: exercise.weightType,
                                                                         pairTotal: exercise.showsDumbbellTotal),
                                     repsPlaceholder: repsPlaceholder,
                                     weightType: exercise.weightType,
                                     pairTotal: exercise.showsDumbbellTotal,
                                     exerciseID: exercise.id, focus: focus)
                }
            }
            rirControls
        }
    }

    private var setProgressText: String {
        Self.setProgress(loggedCount: logs.count, exercise: exercise)
    }

    /// "Set 2 of 3" for the set about to be logged, "Extra set · 3 planned" past
    /// the plan, or "Set 2" when nothing is planned.
    static func setProgress(loggedCount: Int, exercise: WorkoutExercise) -> String {
        let n = loggedCount + 1
        let rows = exercise.sets ?? []
        guard let planned = rows.isEmpty ? exercise.suggestedSets : rows.count else { return "Set \(n)" }
        return n > planned ? "Extra set · \(planned) planned" : "Set \(n) of \(planned)"
    }

    private var targetText: String {
        Self.target(for: exercise, loggedCount: logs.count, isAlternative: selectedMovementName != nil,
                    lastTime: lastTimeSet, weightUnit: weightUnit)
            ?? simpleSuggestionDescription()
    }

    /// The set about to be logged's target, e.g. "8 reps @ 135 lb"; nil for an
    /// exercise that isn't counted in reps and has no per-set rows. An
    /// alternative has no target of its own: the planned reps stand, and the
    /// weight is what was last lifted on it (`lastTime`), else left out.
    static func target(for exercise: WorkoutExercise, loggedCount: Int, isAlternative: Bool,
                       lastTime: SetLog?, weightUnit: String) -> String? {
        let lastWeight = exercise.logsWeight ? lastTime.flatMap { last in
            last.weight.map { "\(SetSummary.formatWeight($0)) \(last.weightUnit)" }
        } : nil
        if let rows = exercise.sets, rows.indices.contains(loggedCount) {
            let row = rows[loggedCount]
            var parts: [String] = []
            if row.repsLabel != "—" {
                parts.append("\(row.repsLabel) reps")
            } else if let seconds = row.durationSec {
                parts.append("\(seconds)s")
            }
            if isAlternative {
                if let lastWeight { parts.append(lastWeight) }
            } else if let w = row.targetWeight {
                parts.append("\(SetSummary.formatWeight(w)) \(row.targetWeightUnit ?? weightUnit)")
            }
            return parts.isEmpty ? "—" : parts.joined(separator: " @ ")
        }
        guard exercise.exerciseType == "set" else { return nil }
        let reps = exercise.suggestedReps.map { "\($0) reps" } ?? "—"
        return lastWeight.map { "\(reps) @ \($0)" } ?? reps
    }

    /// Last session's set at this position, else its last.
    private var lastTimeSet: SetLog? {
        recentSets.indices.contains(logs.count) ? recentSets[logs.count] : recentSets.last
    }

    private var lastTimeSummary: String {
        let weights = Set(recentSets.map { $0.weight })
        if exercise.exerciseType == "set", exercise.logsWeight, weights.count == 1, let w = recentSets.first?.weight,
           recentSets.allSatisfy({ $0.reps != nil && !$0.isUnilateral }) {
            let reps = recentSets.map { String($0.reps!) }.joined(separator: ", ")
            return "\(reps) reps @ \(SetSummary.formatWeight(w)) \(recentSets[0].weightUnit)"
        }
        return recentSets.map { recentSetDescription($0).components(separatedBy: " · ").first ?? "" }.joined(separator: ", ")
    }

    @ViewBuilder
    private var targetBlock: some View {
        // At accessibility sizes the target gets the card's width under its label.
        let line = dynamicTypeSize.isAccessibilitySize
            ? AnyLayout(VStackLayout(alignment: .leading, spacing: 2)) : AnyLayout(HStackLayout(alignment: .firstTextBaseline))
        VStack(alignment: .leading, spacing: 6) {
            line {
                Text("Target").font(Theme.TypeScale.supporting.weight(.semibold)).foregroundStyle(.secondary)
                Text(targetText)
                    .font(.title2.bold().monospacedDigit())
                    .accessibilityIdentifier("setTarget")
            }
            if !recentSets.isEmpty {
                let line = HStack(spacing: 6) {
                    Text("\(Text("Last time:").font(Theme.TypeScale.supporting).foregroundStyle(.secondary)) \(lastTimeSummary)")
                        .font(Theme.TypeScale.number)
                        .foregroundStyle(.primary)
                        .multilineTextAlignment(.leading)
                        .fixedSize(horizontal: false, vertical: true)
                    if isBand, let set = lastTimeSet, let color = set.bandColor, !color.isEmpty {
                        Circle()
                            .fill(bandSwatchColor(brand: set.bandBrand ?? "Theraband", color: color))
                            .frame(width: 10, height: 10)
                    }
                }
                if quickFills, let set = lastTimeSet {
                    // Tapping it copies last session's set at this position into the inputs.
                    Button { input = SetQuickFill.copying(set, into: input) } label: {
                        line
                            .frame(maxWidth: .infinity, alignment: .leading)
                            .contentShape(Rectangle())
                    }
                    .buttonStyle(.plain)
                    .accessibilityHint("Copies last time's set into the inputs")
                    .accessibilityIdentifier("lastSessionSet")
                } else {
                    line
                        .accessibilityElement(children: .combine)
                        .accessibilityIdentifier("lastTime")
                }
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
    }

    private func simpleSuggestionDescription() -> String {
        switch exercise.exerciseType {
        case "timer":
            return exercise.suggestedDuration.map { "\($0)s" } ?? "—"
        case "distance":
            guard let dist = exercise.suggestedDistance else { return "—" }
            let dStr = dist.truncatingRemainder(dividingBy: 1) == 0 ? String(Int(dist)) : String(dist)
            return "\(dStr) \(exercise.distanceUnit ?? "m")"
        default:
            return exercise.suggestedReps.map { "\($0) reps" } ?? "—"
        }
    }

    private func recentSetDescription(_ set: SetLog) -> String {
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
            if set.isUnilateral, let dr = set.distanceRight {
                let unit = set.distanceUnit ?? exercise.distanceUnit ?? "m"
                let dStr = dr.truncatingRemainder(dividingBy: 1) == 0 ? String(Int(dr)) : String(dr)
                let ls = set.distance.map { d -> String in
                    let s = d.truncatingRemainder(dividingBy: 1) == 0 ? String(Int(d)) : String(d)
                    return "\(s) \(unit)"
                } ?? "—"
                desc = "L \(ls) · R \(dStr) \(unit)"
            } else if let d = set.distance {
                let unit = set.distanceUnit ?? exercise.distanceUnit ?? "m"
                let dStr = d.truncatingRemainder(dividingBy: 1) == 0 ? String(Int(d)) : String(d)
                desc = "\(dStr) \(unit)"
            } else {
                desc = "—"
            }
        default:
            if isBand {
                let band = set.bandColor ?? "—"
                let reps = set.reps.map { "\($0) reps" } ?? "—"
                desc = "\(band) · \(reps)"
            } else if set.isUnilateral {
                let lParts = recentSideLabel(weight: set.weight, reps: set.reps, unit: set.weightUnit)
                let rParts = recentSideLabel(weight: set.weightRight, reps: set.repsRight, unit: set.weightUnit)
                desc = "L \(lParts) · R \(rParts)"
            } else {
                desc = SetSummary.describe(reps: set.reps, weight: exercise.logsWeight ? set.weight : nil, unit: set.weightUnit)
            }
        }
        if let rir = RepsInReserve.summary(left: set.rir, right: set.rirRight) { desc += " · \(rir)" }
        return desc
    }

    private func recentSideLabel(weight: Double?, reps: Int?, unit: String) -> String {
        SetSummary.side(reps: reps, weight: weight, unit: unit)
    }

    private func setDescription(_ set: LoggedSet) -> String {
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
            if set.isUnilateral, let dr = set.distanceRight {
                let unit = set.distanceUnit ?? exercise.distanceUnit ?? "m"
                let ls = set.distance.map { "\($0) \(unit)" } ?? "—"
                desc = "L \(ls) · R \(dr) \(unit)"
            } else if let d = set.distance {
                desc = "\(d) \(set.distanceUnit ?? exercise.distanceUnit ?? "m")"
            } else {
                desc = "—"
            }
        default:
            if isBand {
                let band = set.bandColor.isEmpty ? "—" : set.bandColor
                let reps = set.reps.map { "\($0) reps" } ?? "—"
                desc = "\(band) · \(reps)"
            } else if set.isUnilateral {
                let lParts = sideLabel(weight: set.weight, reps: set.reps, unit: set.weightUnit)
                let rParts = sideLabel(weight: set.weightRight, reps: set.repsRight, unit: set.weightUnit)
                desc = "L \(lParts) · R \(rParts)"
            } else {
                desc = SetSummary.describe(reps: set.reps, weight: exercise.logsWeight ? set.weight : nil, unit: set.weightUnit)
            }
        }
        if let rir = RepsInReserve.summary(left: set.rir, right: set.rirRight) { desc += " · \(rir)" }
        if let reason = set.terminationReason, reason != .hitTarget { desc += " · \(reason.label)" }
        return desc
    }

    private func sideLabel(weight: Double?, reps: Int?, unit: String) -> String {
        SetSummary.side(reps: reps, weight: weight, unit: unit)
    }

    private func timerFormat(_ s: Int) -> String {
        String(format: "%d:%02d", s / 60, s % 60)
    }
}
