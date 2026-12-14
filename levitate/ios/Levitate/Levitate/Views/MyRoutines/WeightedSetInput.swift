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
        }
        .sheet(isPresented: $showPlates) {
            PlateCalculatorSheet(weightText: platesField == .weightRight ? $input.rightRow(.weight)
                                    : isUnilateral ? $input.leftRow(.weight) : $input.weightText,
                                 unit: weightUnit, weightType: weightType)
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
            VStack(alignment: .leading, spacing: 6) {
                HStack(spacing: 8) {
                    sideLabel(label)
                    repsField(reps, field: fields.reps)
                    weightFields(weight, field: fields.weight)
                }
                // The steppers get a line of their own: beside the fields they'd
                // squeeze five controls into a phone's width.
                HStack(spacing: 8) {
                    sideLabel(label).hidden()
                    QuickStepper(text: reps, noun: "reps", step: Double(SetQuickFill.repsStep), side: label)
                    Spacer()
                    QuickStepper(text: weight, noun: "weight", step: weightStep, side: label)
                }
            }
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
