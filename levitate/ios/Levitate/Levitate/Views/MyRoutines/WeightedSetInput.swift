import SwiftUI
import AuthKit
import UIKit

private struct BigStepButton: View {
    let systemImage: String
    let action: () -> Void
    var body: some View {
        Button(action: action) {
            Image(systemName: systemImage)
                .font(.title3.weight(.bold))
                .frame(width: 44, height: 52)
                .background(Color(.tertiarySystemFill), in: RoundedRectangle(cornerRadius: 10))
        }
        .buttonStyle(.plain)
        .foregroundStyle(Color.Theme.accent)
    }
}

/// Shared weighted-set input row(s): "reps @ weight <unit>", used identically
/// by You-Lead and App-Leads. Bilateral = one row; unilateral = an L and an R row.
/// Reps in reserve sits under the inputs in each screen's `RIRSegmentedControl` rows.
struct WeightedSetInput: View {
    @Binding var input: ExerciseInput
    let isUnilateral: Bool
    let weightUnit: String
    /// The weight steppers' increment (`SetQuickFill.weightStep`).
    let weightStep: Double
    var repsPlaceholder: String = "Reps"
    /// Bar weight types get a plate calculator behind the unit label.
    var weightType: String? = nil
    let exerciseID: String
    var focus: FocusState<SetInputFocus?>.Binding
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize
    @ScaledMetric(relativeTo: .caption) private var sideLabelWidth: CGFloat = 14
    @State private var showPlates = false
    @State private var platesField: SetInputFocus.Field = .weight

    /// Accessibility sizes leave too little width for the fields on one line, so
    /// each row stacks reps, then "@ weight unit".
    static func stacksFields(at size: DynamicTypeSize) -> Bool {
        size.isAccessibilitySize
    }

    var body: some View {
        VStack(spacing: 6) {
            if isUnilateral {
                row("L", reps: $input.leftRow(.reps), weight: $input.leftRow(.weight), fields: (.reps, .weight))
                row("R", reps: $input.rightRow(.reps), weight: $input.rightRow(.weight),
                    fields: (.repsRight, .weightRight))
            } else {
                row(nil, reps: $input.repsText, weight: $input.weightText, fields: (.reps, .weight))
            }
            loadVisual
        }
        .sheet(isPresented: $showPlates) {
            PlateCalculatorSheet(weightText: platesField == .weightRight ? $input.rightRow(.weight)
                                    : isUnilateral ? $input.leftRow(.weight) : $input.weightText,
                                 unit: weightUnit, weightType: weightType)
        }
    }

    /// What to pick up for the typed weight, following the field as it changes.
    @ViewBuilder
    private var loadVisual: some View {
        let sides: [(label: String?, text: String, field: SetInputFocus.Field)] = isUnilateral
            ? [("L", $input.leftRow(.weight).wrappedValue, .weight), ("R", $input.rightRow(.weight).wrappedValue, .weightRight)]
            : [(nil, input.weightText, .weight)]
        let loads = sides.compactMap { side in
            Double(side.text).flatMap { $0 > 0 ? (label: side.label, weight: $0, field: side.field) : nil }
        }
        if !loads.isEmpty {
            switch LoadVisualKind(weightType: weightType) {
            case .bar:
                // Both sides at one weight need one bar.
                let bars = Set(loads.map(\.weight)).count == 1 ? Array(loads.prefix(1)) : loads
                ForEach(bars, id: \.field) { load in
                    Button {
                        platesField = load.field
                        showPlates = true
                    } label: {
                        HStack(spacing: 8) {
                            if bars.count > 1 { sideLabel(load.label) }
                            BarLoadVisual(target: load.weight, unit: weightUnit, weightType: weightType)
                        }
                        .contentShape(Rectangle())
                    }
                    .buttonStyle(.plain)
                    .accessibilityHint("Opens the plate calculator")
                    .accessibilityIdentifier(load.field == .weight ? "barLoadVisual" : "barLoadRightVisual")
                }
                .padding(.top, 4)
            case .dumbbells:
                // One dumbbell per weight field: each side's own when they're
                // logged apart, else a single one carrying the whole weight.
                DumbbellLoadVisual(hands: loads.enumerated().map { .init(id: $0.offset, label: $0.element.label, weight: $0.element.weight) },
                                   unit: weightUnit)
                    .padding(.top, 4)
            case nil:
                EmptyView()
            }
        }
    }

    @ViewBuilder
    private func row(_ label: String?, reps: Binding<String>, weight: Binding<String>,
                     fields: (reps: SetInputFocus.Field, weight: SetInputFocus.Field)) -> some View {
        if Self.stacksFields(at: dynamicTypeSize) {
            VStack(alignment: .leading, spacing: 6) {
                HStack(spacing: 8) {
                    sideLabel(label)
                    repsField(reps, field: fields.reps)
                    QuickStepper(text: reps, noun: "reps", step: Double(SetQuickFill.repsStep), side: label)
                }
                HStack(spacing: 8) {
                    weightFields(weight, field: fields.weight)
                    QuickStepper(text: weight, noun: "weight", step: weightStep, side: label)
                }
            }
        } else {
            HStack(spacing: 12) {
                sideLabel(label)
                bigField(reps, unit: "reps", noun: "reps", step: Double(SetQuickFill.repsStep), side: label,
                         field: fields.reps, keyboard: .numberPad, placeholder: repsPlaceholder)
                bigField(weight, unit: weightUnit, noun: "weight", step: weightStep, side: label,
                         field: fields.weight, keyboard: .decimalPad, placeholder: "—")
            }
        }
    }

    private func bigField(_ text: Binding<String>, unit: String, noun: String, step: Double, side: String?,
                          field: SetInputFocus.Field, keyboard: UIKeyboardType, placeholder: String) -> some View {
        VStack(spacing: 4) {
            HStack(spacing: 6) {
                BigStepButton(systemImage: "minus") { text.wrappedValue = SetQuickFill.stepped(text.wrappedValue, by: -step) }
                TextField(placeholder, text: text)
                    .keyboardType(keyboard)
                    .multilineTextAlignment(.center)
                    .font(.title.bold().monospacedDigit())
                    .frame(minWidth: 0, maxWidth: .infinity, minHeight: 52)
                    .background(Color(.tertiarySystemFill), in: RoundedRectangle(cornerRadius: 10))
                    .focused(focus, equals: SetInputFocus(exerciseID: exerciseID, field: field))
                BigStepButton(systemImage: "plus") { text.wrappedValue = SetQuickFill.stepped(text.wrappedValue, by: step) }
            }
            Text(unit).font(.subheadline.weight(.semibold)).foregroundStyle(.secondary)
        }
        .frame(maxWidth: .infinity)
    }

    @ViewBuilder
    private func sideLabel(_ label: String?) -> some View {
        if let label {
            Text(label).font(.caption.bold()).foregroundStyle(.secondary)
                .fixedSize()
                .frame(minWidth: sideLabelWidth)
        }
    }

    private func repsField(_ reps: Binding<String>, field: SetInputFocus.Field) -> some View {
        TextField(repsPlaceholder, text: reps)
            .keyboardType(.numberPad)
            .textFieldStyle(.roundedBorder)
            .focused(focus, equals: SetInputFocus(exerciseID: exerciseID, field: field))
            .accessibilityIdentifier(field == .reps ? "repsField" : "repsRightField")
    }

    @ViewBuilder
    private func weightFields(_ weight: Binding<String>, field: SetInputFocus.Field) -> some View {
        Text("@").foregroundStyle(.secondary).fixedSize()
        TextField("Weight", text: weight)
            .keyboardType(.decimalPad)
            .textFieldStyle(.roundedBorder)
            .focused(focus, equals: SetInputFocus(exerciseID: exerciseID, field: field))
            .accessibilityIdentifier(field == .weight ? "weightField" : "weightRightField")
        if PlateMath.applies(to: weightType) {
            Button {
                platesField = field
                showPlates = true
            } label: {
                Text(weightUnit).font(.subheadline).fixedSize()
            }
            .buttonStyle(.borderless)
            .accessibilityLabel("Plate calculator")
            .accessibilityIdentifier(field == .weight ? "plateCalculatorButton" : "plateCalculatorRightButton")
        } else {
            Text(weightUnit).font(.subheadline).foregroundStyle(.secondary).fixedSize()
        }
    }
}
