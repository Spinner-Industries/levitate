import SwiftUI
import AuthKit
import UIKit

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
    /// Bar weight types get a plate calculator behind the unit label (#2359).
    var weightType: String? = nil
    /// The one field holds a two-dumbbell pair's total
    /// (`WorkoutExercise.showsDumbbellTotal`), drawn as two dumbbells at half each.
    var pairTotal: Bool = false
    let exerciseID: String
    var focus: FocusState<SetInputFocus?>.Binding
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize
    @ScaledMetric(relativeTo: .caption) private var sideLabelWidth: CGFloat = 14
    /// A digit's width in the big fields' font.
    @ScaledMetric(relativeTo: .title) private var digitWidth: CGFloat = 17
    @State private var width: CGFloat = .infinity
    @State private var showPlates = false
    @State private var platesField: SetInputFocus.Field = .weight

    /// Accessibility sizes leave too little width for the fields on one line, so
    /// each row stacks reps, then "@ weight unit".
    static func stacksFields(at size: DynamicTypeSize) -> Bool {
        size.isAccessibilitySize
    }

    /// Whether the big reps and weight fields fit beside each other in `width`
    /// with every digit typed showing; otherwise reps goes above weight. Each
    /// field holds at least two digits of reps and three of weight.
    static func fitsSideBySide(width: CGFloat, reps: [String], weights: [String],
                               digitWidth: CGFloat, leading: CGFloat) -> Bool {
        func digits(_ texts: [String], atLeast minimum: Double) -> Double {
            texts.map { text in text.reduce(0) { $0 + ($1.isNumber ? 1 : 0.5) } }.reduce(minimum, max)
        }
        // Each field's − and +, a little room beside its digits, and the gap between the two.
        let controls: CGFloat = 2 * (2 * 44 + 2 * 6 + bigFieldPadding) + 12
        let text = CGFloat(digits(reps, atLeast: 2) + digits(weights, atLeast: 3)) * digitWidth
        return leading + controls + text <= width
    }

    private static let bigFieldPadding: CGFloat = 8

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
        .onGeometryChange(for: CGFloat.self) { $0.size.width } action: { width = $0 }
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
            Double(side.text).flatMap { $0 > 0 ? TypedLoad(label: side.label, weight: $0, field: side.field) : nil }
        }
        let kind: LoadVisualKind? = pairTotal ? .dumbbells : LoadVisualKind(weightType: weightType)
        if !loads.isEmpty {
            switch kind {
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
                DumbbellLoadVisual(hands: DumbbellLoadVisual.hands(loads.map { (label: $0.label, weight: $0.weight) }, splitsTotal: pairTotal),
                                   unit: weightUnit)
                    .padding(.top, 4)
            case nil:
                EmptyView()
            }
        }
    }

    private struct TypedLoad {
        let label: String?
        let weight: Double
        let field: SetInputFocus.Field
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
            let layout = sideBySide ? AnyLayout(HStackLayout(spacing: 12)) : AnyLayout(VStackLayout(spacing: 8))
            HStack(spacing: 12) {
                sideLabel(label)
                // One layout for both arrangements, so a field keeps its focus
                // when a longer number moves weight under reps.
                layout {
                    bigField(reps, unit: Text("reps").foregroundStyle(.secondary), noun: "reps", step: Double(SetQuickFill.repsStep), side: label,
                             field: fields.reps, keyboard: .numberPad, placeholder: repsPlaceholder)
                    bigField(weight, unit: weightUnitLabel(fields.weight), noun: "weight", step: weightStep, side: label,
                             field: fields.weight, keyboard: .decimalPad, placeholder: "—")
                        .layoutPriority(1)
                }
            }
        }
    }

    private var sideBySide: Bool {
        let reps = isUnilateral ? [input.repsText, input.repsRightText] : [input.repsText]
        let weights = isUnilateral ? [input.weightText, input.weightRightText] : [input.weightText]
        return Self.fitsSideBySide(width: width, reps: reps + [repsPlaceholder], weights: weights,
                                   digitWidth: digitWidth, leading: isUnilateral ? sideLabelWidth + 12 : 0)
    }

    private func bigField(_ text: Binding<String>, unit: some View, noun: String, step: Double, side: String?,
                          field: SetInputFocus.Field, keyboard: UIKeyboardType, placeholder: String) -> some View {
        VStack(spacing: 4) {
            HStack(spacing: 6) {
                QuickStepButton(systemImage: "minus", label: QuickStepper.label("Decrease", noun: noun, side: side),
                                identifier: QuickStepper.identifier("Minus", noun: noun, side: side), isLarge: true) {
                    text.wrappedValue = SetQuickFill.stepped(text.wrappedValue, by: -step)
                }
                TextField(placeholder, text: text)
                    .keyboardType(keyboard)
                    .multilineTextAlignment(.center)
                    .font(.title.bold().monospacedDigit())
                    // Weight takes the room left over, so reps keeps only what its digits need.
                    .frame(minWidth: noun == "reps" ? CGFloat(max(2, text.wrappedValue.count)) * digitWidth + Self.bigFieldPadding : 0,
                           maxWidth: .infinity, minHeight: 52)
                    .background(Color(.tertiarySystemFill), in: RoundedRectangle(cornerRadius: 10))
                    .focused(focus, equals: SetInputFocus(exerciseID: exerciseID, field: field))
                    .accessibilityLabel(side.map { "\($0 == "L" ? "Left" : "Right") \(noun)" } ?? noun.capitalized)
                    .accessibilityIdentifier(Self.fieldIdentifier(field))
                QuickStepButton(systemImage: "plus", label: QuickStepper.label("Increase", noun: noun, side: side),
                                identifier: QuickStepper.identifier("Plus", noun: noun, side: side), isLarge: true) {
                    text.wrappedValue = SetQuickFill.stepped(text.wrappedValue, by: step)
                }
            }
            unit.font(.subheadline.weight(.semibold))
        }
        .frame(maxWidth: .infinity)
    }

    /// The unit under the weight field. For a bar it opens the plate
    /// calculator, as the unit beside the small field does.
    @ViewBuilder
    private func weightUnitLabel(_ field: SetInputFocus.Field) -> some View {
        if PlateMath.applies(to: weightType) {
            Button {
                platesField = field
                showPlates = true
            } label: {
                Text(weightUnit).frame(minWidth: 44, minHeight: 28)
            }
            .buttonStyle(.borderless)
            .accessibilityLabel("Plate calculator")
            .accessibilityIdentifier(field == .weight ? "plateCalculatorButton" : "plateCalculatorRightButton")
        } else {
            Text(weightUnit).foregroundStyle(.secondary)
        }
    }

    private static func fieldIdentifier(_ field: SetInputFocus.Field) -> String {
        switch field {
        case .reps: return "repsField"
        case .repsRight: return "repsRightField"
        case .weightRight: return "weightRightField"
        default: return "weightField"
        }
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
