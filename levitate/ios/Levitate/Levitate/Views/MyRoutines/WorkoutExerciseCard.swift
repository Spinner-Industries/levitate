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
    @State private var infoPage = 0
    /// The logged set open in the inline editor.
    @State private var editingSetID: UUID?
    @ScaledMetric(relativeTo: .caption) private var setLabelWidth: CGFloat = 40
    @ScaledMetric(relativeTo: .subheadline) private var loggedSetLabelWidth: CGFloat = 52
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize
    @AppStorage("weightUnit") private var weightUnit = "lb"
    @Environment(\.accessibilityReduceMotion) private var reduceMotion

    private var isBand: Bool { exercise.resistanceType == "band" }

    private var hasSuggestions: Bool {
        switch exercise.exerciseType {
        case "set":      return exercise.suggestedReps != nil || !(exercise.sets ?? []).isEmpty
        case "timer":    return exercise.suggestedDuration != nil
        case "distance": return exercise.suggestedDistance != nil
        default:         return false
        }
    }

    private var repsPlaceholder: String {
        exercise.suggestedReps.map { String($0) } ?? "Reps"
    }

    private func focusKey(_ field: SetInputFocus.Field) -> SetInputFocus {
        SetInputFocus(exerciseID: exercise.id, field: field)
    }

    /// The Last Session rows fill reps and weight, so only set exercises offer them.
    private var quickFills: Bool { ["set", "interval"].contains(exercise.exerciseType) }

    private var durationPlaceholder: String {
        exercise.suggestedDuration.map { String($0) } ?? "Duration (s)"
    }

    private var distancePlaceholder: String {
        guard let dist = exercise.suggestedDistance else { return "Distance" }
        return dist.truncatingRemainder(dividingBy: 1) == 0 ? String(Int(dist)) : String(dist)
    }

    private var displayMovementName: String {
        selectedMovementName ?? exercise.movementName
    }

    /// Numbered instructions, then movement notes. Styled to match App-Leads
    /// mode's cue block.
    @ViewBuilder
    private var formCues: some View {
        if let steps = exercise.movementInstructions, !steps.isEmpty {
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
        if let notes = exercise.movementNotes, !notes.isEmpty {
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
                    Text(selectedMovementName ?? exercise.displayName)
                        .font(.title3.bold())
                    Text(setProgressText)
                        .font(.subheadline.weight(.semibold))
                        .foregroundStyle(Color.Theme.accent)
                }
                Spacer()
                Menu {
                    Button { withAnimation { showsDetails.toggle() } } label: {
                        Label(showsDetails ? "Hide Form Cues" : "Form Cues & Video", systemImage: "info.circle")
                    }
                    Button { showPosePreview = true } label: {
                        Label("Show Pose", systemImage: "figure.strengthtraining.traditional")
                    }
                    Picker(selection: Binding(get: { exercise.laterality }, set: { onSetLaterality($0) })) {
                        ForEach(Laterality.allCases, id: \.self) { Text($0.rawValue.capitalized).tag($0) }
                    } label: { Label("Sides", systemImage: "arrow.left.and.right") }
                    .pickerStyle(.menu)
                    if !injuries.isEmpty {
                        Button { onLogPain() } label: { Label("Log Pain", systemImage: "bolt.heart") }
                    }
                    if let onCollapse {
                        Button { onCollapse() } label: { Label("Collapse", systemImage: "chevron.up") }
                    }
                    Button { showNote = true } label: {
                        Label(noteText.isEmpty ? "Add Note" : "Edit Note", systemImage: "note.text")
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
                alternativePicker(primaryName: exercise.movementName, alternatives: alts)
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

            // Suggested / Last Session swipeable info block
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
                        .lineLimit(2)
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
            if let pose = exercise.pose {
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
            infoPage = workoutInfoDefaultPage(hasHistory: !recentSets.isEmpty)
        }
        .onChange(of: recentSets.isEmpty) { isEmpty in
            if !isEmpty {
                infoPage = workoutInfoDefaultPage(hasHistory: true)
            }
        }
    }

    /// Reference content — the video or YouTube link, instructions and movement
    /// notes — folded under one disclosure below the inputs.
    @ViewBuilder
    private var details: some View {
        if false { Button {
        } label: {
            HStack(spacing: 4) {
                Image(systemName: "info.circle")
                Text("Details")
                Spacer()
                Image(systemName: showsDetails ? "chevron.up" : "chevron.down")
                    .font(.caption2)
            }
            .font(.caption.bold())
            .foregroundStyle(Color.Theme.accent)
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        }

        if showsDetails {
            // "Watch Video" when a curated video is attached, else a YouTube search by name.
            if let videoURL = exercise.videoURL, !videoURL.isEmpty, let url = URL(string: videoURL) {
                Link(destination: url) {
                    Label("Watch Video", systemImage: "play.circle.fill")
                        .frame(maxWidth: .infinity)
                }
                .buttonStyle(.bordered)
                .controlSize(.small)
            } else if let url = exercise.youtubeSearchURL {
                Link(destination: url) {
                    Label("Search on YouTube", systemImage: "play.rectangle")
                        .frame(maxWidth: .infinity)
                }
                .buttonStyle(.bordered)
                .controlSize(.small)
            }
            formCues
        }
    }

    @ViewBuilder
    private func alternativePicker(primaryName: String, alternatives: [WorkoutExerciseAlternative]) -> some View {
        let allOptions = [primaryName] + alternatives.sorted { $0.sortOrder < $1.sortOrder }.map(\.movementName)
        Menu {
            ForEach(allOptions, id: \.self) { name in
                Button {
                    selectedMovementName = name == primaryName ? nil : name
                } label: {
                    HStack {
                        Text(name)
                        if displayMovementName == name {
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
                Text("L").font(.caption.bold()).foregroundStyle(.secondary).frame(width: 14)
                TextField(distancePlaceholder, text: $input.distanceText)
                    .keyboardType(.decimalPad)
                    .textFieldStyle(.roundedBorder)
                    .focused(focus, equals: focusKey(.distance))
                Text(unit).foregroundStyle(.secondary).frame(width: 32)
            }
            HStack(spacing: 8) {
                Text("R").font(.caption.bold()).foregroundStyle(.secondary).frame(width: 14)
                TextField(distancePlaceholder, text: $input.distanceRightText)
                    .keyboardType(.decimalPad)
                    .textFieldStyle(.roundedBorder)
                    .focused(focus, equals: focusKey(.distanceRight))
                Text(unit).foregroundStyle(.secondary).frame(width: 32)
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
            VStack(spacing: 6) {
                HStack(spacing: 8) {
                    Text("L").font(.caption.bold()).foregroundStyle(.secondary).frame(width: 14)
                    TextField(repsPlaceholder, text: $input.leftRow(.reps))
                        .keyboardType(.numberPad)
                        .textFieldStyle(.roundedBorder)
                        .focused(focus, equals: focusKey(.reps))
                        .accessibilityIdentifier("repsField")
                    Text("reps").foregroundStyle(.secondary)
                    QuickStepper(text: $input.leftRow(.reps), noun: "reps",
                                 step: Double(SetQuickFill.repsStep), side: "L")
                }
                HStack(spacing: 8) {
                    Text("R").font(.caption.bold()).foregroundStyle(.secondary).frame(width: 14)
                    TextField(repsPlaceholder, text: $input.rightRow(.reps))
                        .keyboardType(.numberPad)
                        .textFieldStyle(.roundedBorder)
                        .focused(focus, equals: focusKey(.repsRight))
                    Text("reps").foregroundStyle(.secondary)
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
                            Text("L").font(.caption.bold()).foregroundStyle(.secondary).frame(width: 14)
                            TextField(durationPlaceholder, text: $input.durationText)
                                .keyboardType(.numberPad)
                                .textFieldStyle(.roundedBorder)
                                .focused(focus, equals: focusKey(.duration))
                            Text("s").foregroundStyle(.secondary)
                            sideTimerButton(.left)
                        }
                        HStack(spacing: 8) {
                            Text("R").font(.caption.bold()).foregroundStyle(.secondary).frame(width: 14)
                            TextField(durationPlaceholder, text: $input.durationRightText)
                                .keyboardType(.numberPad)
                                .textFieldStyle(.roundedBorder)
                                .focused(focus, equals: focusKey(.durationRight))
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
                        Text(exercise.distanceUnit ?? "m")
                            .foregroundStyle(.secondary)
                            .frame(width: 32)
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
                                     weightStep: SetQuickFill.weightStep(unit: weightUnit, weightType: exercise.weightType),
                                     repsPlaceholder: repsPlaceholder,
                                     weightType: exercise.weightType,
                                     exerciseID: exercise.id, focus: focus)
                }
            }
            rirControls
        }
    }

    private var plannedSets: Int? {
        if let s = exercise.sets, !s.isEmpty { return s.count }
        return exercise.suggestedSets
    }

    private var setProgressText: String {
        let n = logs.count + 1
        if let planned = plannedSets {
            return n > planned ? "Extra set · \(planned) planned" : "Set \(n) of \(planned)"
        }
        return "Set \(n)"
    }

    private var targetText: String {
        let index = logs.count
        if let s = exercise.sets, index < s.count {
            let p = s[index]
            var parts: [String] = []
            if p.repsLabel != "—" { parts.append("\(p.repsLabel) reps") }
            if selectedMovementName != nil {
                // An alternative has no target of its own: the planned reps
                // stand, the weight is what was last lifted on it.
                if exercise.logsWeight, let last = lastTimeSet, let w = last.weight {
                    parts.append("\(SetSummary.formatWeight(w)) \(last.weightUnit)")
                }
            } else if let w = p.targetWeight {
                parts.append("\(SetSummary.formatWeight(w)) \(p.targetWeightUnit ?? weightUnit)")
            }
            return parts.joined(separator: " @ ")
        }
        switch exercise.exerciseType {
        case "set":
            var t = exercise.suggestedReps.map { "\($0) reps" } ?? "—"
            if exercise.logsWeight, let last = lastTimeSet, let w = last.weight {
                t += " @ \(SetSummary.formatWeight(w)) \(last.weightUnit)"
            }
            return t
        default: return simpleSuggestionDescription()
        }
    }

    /// Last session's set at this position, else its last.
    private var lastTimeSet: SetLog? {
        recentSets.indices.contains(logs.count) ? recentSets[logs.count] : recentSets.last
    }

    private var lastTimeSummary: String {
        let weights = Set(recentSets.map { $0.weight })
        if exercise.exerciseType == "set", weights.count == 1, let w = recentSets.first?.weight,
           recentSets.allSatisfy({ $0.reps != nil }) {
            let reps = recentSets.map { String($0.reps!) }.joined(separator: ", ")
            return "\(reps) reps @ \(SetSummary.formatWeight(w)) \(recentSets[0].weightUnit)"
        }
        return recentSets.map { recentSetDescription($0).components(separatedBy: " · ").first ?? "" }.joined(separator: ", ")
    }

    @ViewBuilder
    private var targetBlock: some View {
        VStack(alignment: .leading, spacing: 6) {
            HStack(alignment: .firstTextBaseline) {
                Text("Target").font(.subheadline.weight(.semibold)).foregroundStyle(.secondary)
                Text(targetText).font(.title2.bold().monospacedDigit())
            }
            if !recentSets.isEmpty {
                Text("Last time: " + lastTimeSummary)
                    .font(.subheadline)
                    .foregroundStyle(.secondary)
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
    }

    @ViewBuilder
    private var infoBlock: some View {
        if hasSuggestions && !recentSets.isEmpty {
            VStack(spacing: 6) {
                // A paged TabView doesn't size to its content, so lay both pages out
                // invisibly and pin the pager to the taller one — that height tracks
                // Dynamic Type, wrapping and the per-set header row on its own.
                ZStack {
                    suggestedSetsSection
                    recentSetsSection
                }
                .hidden()
                .accessibilityHidden(true)
                .overlay {
                    TabView(selection: $infoPage) {
                        suggestedSetsSection
                            .frame(maxHeight: .infinity, alignment: .top)
                            .tag(0)
                        recentSetsSection
                            .frame(maxHeight: .infinity, alignment: .top)
                            .tag(1)
                    }
                    .tabViewStyle(.page(indexDisplayMode: .never))
                }

                HStack(spacing: 4) {
                    Circle()
                        .fill(infoPage == 0 ? Color.primary : Color.secondary.opacity(0.35))
                        .frame(width: 5, height: 5)
                    Circle()
                        .fill(infoPage == 1 ? Color.primary : Color.secondary.opacity(0.35))
                        .frame(width: 5, height: 5)
                }
            }
        } else if hasSuggestions {
            suggestedSetsSection
        } else {
            recentSetsSection
        }
    }

    @ViewBuilder
    private var suggestedSetsSection: some View {
        if let perSets = exercise.sets, !perSets.isEmpty {
            // Shared per-set prescription block (see SuggestedSetsView).
            SuggestedSetsView(sets: perSets)
        } else {
            VStack(alignment: .leading, spacing: 4) {
                Label("Suggested", systemImage: "sparkles")
                    .font(.caption.bold())
                    .foregroundStyle(.secondary)
                ForEach(Array(0..<max(1, exercise.suggestedSets ?? 1)), id: \.self) { i in
                    HStack(spacing: 4) {
                        Text("Set \(i + 1)")
                            .font(.caption.bold())
                            .foregroundStyle(.tertiary)
                            .lineLimit(1)
                            .fixedSize()
                            .frame(minWidth: setLabelWidth, alignment: .leading)
                        Text(simpleSuggestionDescription())
                            .font(.caption)
                            .foregroundStyle(.secondary)
                    }
                }
            }
            .padding(.vertical, 6)
            .padding(.horizontal, 8)
            .frame(maxWidth: .infinity, alignment: .leading)
            .background(Color(.tertiarySystemFill))
            .clipShape(RoundedRectangle(cornerRadius: 8))
        }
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

    @ViewBuilder
    private var recentSetsSection: some View {
        VStack(alignment: .leading, spacing: 4) {
            Label("Last Session", systemImage: "clock.arrow.circlepath")
                .font(.caption.bold())
                .foregroundStyle(.secondary)
            ForEach(Array(recentSets.enumerated()), id: \.offset) { index, set in
                let row = HStack(spacing: 4) {
                    Text("Set \(index + 1)")
                        .font(.caption.bold())
                        .foregroundStyle(.tertiary)
                        .lineLimit(1)
                        .fixedSize()
                        .frame(minWidth: setLabelWidth, alignment: .leading)
                    Text(recentSetDescription(set))
                        .font(.caption)
                        .foregroundStyle(.secondary)
                    if isBand, let color = set.bandColor, !color.isEmpty {
                        Circle()
                            .fill(bandSwatchColor(brand: set.bandBrand ?? "Theraband", color: color))
                            .frame(width: 10, height: 10)
                    }
                }
                if quickFills {
                    // Tapping a row copies it into the inputs, as the Suggested page primes them.
                    Button { input = SetQuickFill.copying(set, into: input) } label: {
                        row
                            .frame(maxWidth: .infinity, alignment: .leading)
                            .contentShape(Rectangle())
                    }
                    .buttonStyle(.plain)
                    .accessibilityHint("Copies this set into the inputs")
                    .accessibilityIdentifier("lastSessionSet")
                } else {
                    row
                }
            }
        }
        .padding(.vertical, 6)
        .padding(.horizontal, 8)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(Color(.tertiarySystemFill))
        .clipShape(RoundedRectangle(cornerRadius: 8))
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
