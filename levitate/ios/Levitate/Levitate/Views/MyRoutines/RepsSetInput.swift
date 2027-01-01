import SwiftUI

/// Shared reps input row(s) of a set logged without a weight (bodyweight or a
/// band), used identically by You-Lead and App-Leads: an L and an R row when the
/// exercise logs each side, one row otherwise.
struct RepsSetInput: View {
    @Binding var input: ExerciseInput
    let isUnilateral: Bool
    var repsPlaceholder: String = "Reps"
    let exerciseID: String
    var focus: FocusState<SetInputFocus?>.Binding
    @Environment(\.dynamicTypeSize) private var dynamicTypeSize

    var body: some View {
        if isUnilateral {
            VStack(spacing: 6) {
                row("L", reps: $input.leftRow(.reps), field: .reps)
                row("R", reps: $input.rightRow(.reps), field: .repsRight)
            }
        } else {
            row(nil, reps: $input.repsText, field: .reps)
        }
    }

    /// The big field, as on a weighted set. Accessibility sizes leave it too
    /// little width, so they keep a small field, with each side's stepper below it.
    @ViewBuilder
    private func row(_ side: String?, reps: Binding<String>, field: SetInputFocus.Field) -> some View {
        if !SessionLayout.stacksControls(typeSize: dynamicTypeSize) {
            HStack(spacing: 12) {
                if let side { SideLabel(side) }
                BigSetField(text: reps, noun: "reps", step: Double(SetQuickFill.repsStep), side: side,
                            keyboard: .numberPad, placeholder: repsPlaceholder,
                            identifier: identifier(field), focus: focus, focusKey: focusKey(field)) {
                    Text("reps").foregroundStyle(.secondary)
                }
            }
        } else if let side {
            VStack(alignment: .leading, spacing: 6) {
                HStack(spacing: 8) {
                    SideLabel(side)
                    smallField(reps, field: field)
                    Text("reps").foregroundStyle(.secondary).fixedSize()
                }
                QuickStepper(text: reps, noun: "reps", step: Double(SetQuickFill.repsStep), side: side)
            }
        } else {
            HStack(spacing: 8) {
                smallField(reps, field: field)
                QuickStepper(text: reps, noun: "reps", step: Double(SetQuickFill.repsStep))
            }
        }
    }

    private func smallField(_ reps: Binding<String>, field: SetInputFocus.Field) -> some View {
        TextField(repsPlaceholder, text: reps)
            .keyboardType(.numberPad)
            .textFieldStyle(.roundedBorder)
            .focused(focus, equals: focusKey(field))
            .accessibilityIdentifier(identifier(field))
    }

    private func focusKey(_ field: SetInputFocus.Field) -> SetInputFocus {
        SetInputFocus(exerciseID: exerciseID, field: field)
    }

    private func identifier(_ field: SetInputFocus.Field) -> String {
        field == .repsRight ? "repsRightField" : "repsField"
    }
}
