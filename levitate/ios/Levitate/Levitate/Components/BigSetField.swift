import SwiftUI
import UIKit

/// The set logging card's big number: − and + around a filled field, with the
/// unit centred underneath. It takes the width it is given.
struct BigSetField<Unit: View>: View {
    @Binding var text: String
    /// "reps" or "weight": names the field and its buttons for VoiceOver and UI tests.
    let noun: String
    let step: Double
    /// "L" or "R" on a unilateral exercise's rows.
    let side: String?
    let keyboard: UIKeyboardType
    let placeholder: String
    /// The least width the field between the buttons keeps.
    var minFieldWidth: CGFloat = 0
    let identifier: String
    var focus: FocusState<SetInputFocus?>.Binding
    let focusKey: SetInputFocus
    @ViewBuilder let unit: Unit

    var body: some View {
        VStack(spacing: 4) {
            HStack(spacing: 6) {
                QuickStepButton(systemImage: "minus", label: QuickStepper.label("Decrease", noun: noun, side: side),
                                identifier: QuickStepper.identifier("Minus", noun: noun, side: side), isLarge: true) {
                    text = SetQuickFill.stepped(text, by: -step)
                }
                TextField(placeholder, text: $text)
                    .keyboardType(keyboard)
                    .multilineTextAlignment(.center)
                    .font(.title.bold().monospacedDigit())
                    .frame(minWidth: minFieldWidth, maxWidth: .infinity, minHeight: 52)
                    .background(Color(.tertiarySystemFill), in: RoundedRectangle(cornerRadius: 10))
                    .focused(focus, equals: focusKey)
                    .accessibilityLabel(side.map { "\($0 == "L" ? "Left" : "Right") \(noun)" } ?? noun.capitalized)
                    .accessibilityIdentifier(identifier)
                QuickStepButton(systemImage: "plus", label: QuickStepper.label("Increase", noun: noun, side: side),
                                identifier: QuickStepper.identifier("Plus", noun: noun, side: side), isLarge: true) {
                    text = SetQuickFill.stepped(text, by: step)
                }
            }
            unit.font(.subheadline.weight(.semibold))
        }
        .frame(maxWidth: .infinity)
    }
}
