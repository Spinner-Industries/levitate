import SwiftUI

/// The inline editor a logged set's row opens into: the values the
/// exercise logs, each side's on an exercise logged side by side. Cancel and Save
/// sit above the fields: below them, a smaller phone's keyboard and its Done bar
/// covered both. Delete is here too, so it's reachable without the swipe; it stays
/// at the bottom, away from where the tap that opened the editor landed.
struct LoggedSetEditor: View {
    let set: LoggedSet
    let exercise: WorkoutExercise
    /// The screen's focus, so its keyboard Done button reaches these fields too.
    var focus: FocusState<SetInputFocus?>.Binding
    let onSave: (ExerciseInput) -> Void
    let onCancel: () -> Void
    let onDelete: () -> Void

    @State private var input: ExerciseInput
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize

    init(set: LoggedSet, exercise: WorkoutExercise, focus: FocusState<SetInputFocus?>.Binding,
         onSave: @escaping (ExerciseInput) -> Void,
         onCancel: @escaping () -> Void,
         onDelete: @escaping () -> Void) {
        self.set = set
        self.exercise = exercise
        self.focus = focus
        self.onSave = onSave
        self.onCancel = onCancel
        self.onDelete = onDelete
        _input = State(initialValue: LoggedSetEditing.input(for: set))
    }

    private var eachSide: Bool { exercise.logsEachSide }
    private var logsWeight: Bool { exercise.logsWeight }

    var body: some View {
        VStack(alignment: .leading, spacing: 10) {
            ViewThatFits(in: .horizontal) {
                HStack(spacing: 8) { closeButtons }
                VStack(spacing: 8) { closeButtons }
            }

            switch exercise.exerciseType {
            case "timer", "cardio":
                side("L", eachSide) { field("Duration (s)", text: $input.durationText, keyboard: .numberPad, .duration, id: "editDurationField") }
                if eachSide {
                    side("R", true) { field("Duration (s)", text: $input.durationRightText, keyboard: .numberPad, .durationRight, id: "editDurationRightField") }
                }
            case "distance":
                side("L", eachSide) { field("Distance", text: $input.distanceText, keyboard: .decimalPad, .distance, id: "editDistanceField") }
                if eachSide {
                    side("R", true) { field("Distance", text: $input.distanceRightText, keyboard: .decimalPad, .distanceRight, id: "editDistanceRightField") }
                }
            default:
                side("L", eachSide) { repsAndWeight(reps: $input.repsText, weight: $input.weightText, right: false) }
                if eachSide {
                    side("R", true) { repsAndWeight(reps: $input.repsRightText, weight: $input.weightRightText, right: true) }
                }
                if logsWeight {
                    Picker("Unit", selection: $input.weightUnit) {
                        Text("lb").tag("lb")
                        Text("kg").tag("kg")
                    }
                    .pickerStyle(.segmented)
                    .accessibilityIdentifier("editUnitPicker")
                }
            }

            HStack {
                if eachSide {
                    Text("L").font(.caption.bold()).foregroundStyle(.secondary)
                    RIRPicker(selection: $input.rir, showsLabel: true, showsExplainer: false)
                    Text("R").font(.caption.bold()).foregroundStyle(.secondary)
                    RIRPicker(selection: $input.rirRight, showsLabel: false, showsExplainer: false)
                } else {
                    RIRPicker(selection: $input.rir, showsExplainer: false)
                }
                Spacer()
            }

            Button(role: .destructive, action: onDelete) {
                Label("Delete", systemImage: "trash")
            }
            .buttonStyle(.bordered)
            .accessibilityIdentifier("editDeleteSet")
        }
        .padding(10)
        .background(Color(.tertiarySystemFill))
        .clipShape(RoundedRectangle(cornerRadius: 8))
    }

    @ViewBuilder
    private var closeButtons: some View {
        Spacer(minLength: 0)
        Button("Cancel", action: onCancel)
            .buttonStyle(.bordered)
            .accessibilityIdentifier("editCancelSet")
        Button("Save") { onSave(input) }
            .buttonStyle(.borderedProminent)
            .accessibilityIdentifier("editSaveSet")
    }

    @ViewBuilder
    private func side<Content: View>(_ label: String, _ shows: Bool, @ViewBuilder content: () -> Content) -> some View {
        HStack(spacing: 8) {
            if shows {
                SideLabel(label)
            }
            content()
        }
    }

    @ViewBuilder
    private func repsAndWeight(reps: Binding<String>, weight: Binding<String>, right: Bool) -> some View {
        let suffix = right ? "Right" : ""
        field("Reps", text: reps, keyboard: .numberPad, right ? .repsRight : .reps, id: "editReps\(suffix)Field")
        if logsWeight {
            Text("@").foregroundStyle(.secondary).fixedSize()
            field("Weight", text: weight, keyboard: .decimalPad, right ? .weightRight : .weight,
                  id: "editWeight\(suffix)Field")
        }
    }

    private func field(_ title: String, text: Binding<String>, keyboard: UIKeyboardType,
                       _ kind: SetInputFocus.Field, id: String) -> some View {
        TextField(SessionLayout.fieldPlaceholder(title, typeSize: dynamicTypeSize), text: text)
            .keyboardType(keyboard)
            .textFieldStyle(.roundedBorder)
            .focused(focus, equals: SetInputFocus(exerciseID: exercise.id, field: kind, setID: set.id))
            .accessibilityLabel(title)
            .accessibilityIdentifier(id)
    }
}

/// A row that slides left to reveal Delete, and deletes outright on a long swipe.
/// The logged sets sit inside one list row, so `swipeActions` can't
/// reach them. VoiceOver gets Delete as an action.
struct SwipeToDeleteRow<Content: View>: View {
    let onDelete: () -> Void
    @ViewBuilder let content: Content

    @State private var offset: CGFloat = 0
    @State private var isRevealed = false
    @State private var width: CGFloat = 0
    @ScaledMetric(relativeTo: .body) private var buttonWidth: CGFloat = 72

    var body: some View {
        content
            .offset(x: offset)
            .background(alignment: .trailing) {
                if offset < 0 {
                    Button(role: .destructive, action: onDelete) {
                        Image(systemName: "trash")
                            .foregroundStyle(Color.Theme.onTint)
                            .frame(width: buttonWidth)
                            .frame(maxHeight: .infinity)
                            .background(Color.Theme.danger)
                    }
                    .buttonStyle(.plain)
                    .accessibilityLabel("Delete")
                    .accessibilityIdentifier("deleteLoggedSet")
                }
            }
            .clipped()
            .onGeometryChange(for: CGFloat.self) { $0.size.width } action: { width = $0 }
            // Simultaneous, and only for a mostly-sideways drag, so the list still scrolls.
            .simultaneousGesture(
                DragGesture(minimumDistance: 20)
                    .onChanged { value in
                        guard abs(value.translation.width) > abs(value.translation.height) else { return }
                        offset = min(0, value.translation.width + (isRevealed ? -buttonWidth : 0))
                    }
                    .onEnded { _ in
                        if width > 0, offset < -width * 0.6 {
                            onDelete()
                            return
                        }
                        withAnimation(.easeOut(duration: 0.2)) {
                            isRevealed = offset < -buttonWidth / 2
                            offset = isRevealed ? -buttonWidth : 0
                        }
                    }
            )
            .accessibilityAction(named: "Delete", onDelete)
    }
}
